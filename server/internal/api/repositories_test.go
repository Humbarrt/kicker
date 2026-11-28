package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Humbarrt/kicker/server/internal/auth"
	"github.com/Humbarrt/kicker/server/internal/modules"
	"github.com/Humbarrt/kicker/server/internal/release"
	"github.com/Humbarrt/kicker/server/internal/repos"
	"github.com/Humbarrt/kicker/server/internal/store"
	"github.com/Humbarrt/kicker/server/internal/webui"
)

func TestRepositoryRoutes(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "kicker.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	as := newAuth(t, st)
	admin := makeAccount(t, as, "anna", auth.GroupAdmin, auth.StatusApproved)
	member := makeAccount(t, as, "mia", auth.GroupMember, auth.StatusApproved)

	// a repository served by address
	pub, priv, _ := release.GenerateKey("")
	key, _ := release.PublicKeyString(pub)
	fp, _ := release.KeyID(key)
	files := map[string][]byte{}
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if b, ok := files[r.URL.Path]; ok {
			_, _ = w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	defer host.Close()
	files["/acme/kicker-repository.json"] = []byte(`{"format":1,"name":"Acme modules","author":"Acme Ltd","public_key":"` + key + `"}`)
	man, _ := json.Marshal(release.Manifest{Format: 1, Version: "0.3.0", Date: time.Now().UTC(), Server: []release.Server{}, Firmware: []release.Firmware{},
		Modules: []release.ModuleInfo{{MF: "acme/led-strip", Name: "LED strip"}}})
	sig, _ := release.Sign(man, priv, "")
	files["/acme/latest/release.json"], files["/acme/latest/release.json.minisig"] = man, sig

	svc := repos.New(repos.Options{Store: st, Version: "0.7.0"})
	srv := httptest.NewServer(NewRouter(Options{Auth: as, Repos: svc, Modules: repoHost{}, UI: webui.HandlerFS(fstest.MapFS{})}))
	defer srv.Close()
	do := func(token, method, path, body string) (int, map[string]any) {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		return resp.StatusCode, m
	}
	source := `{"source":"` + host.URL + `/acme"}`

	if code, _ := do(member, "GET", "/api/repositories", ""); code != 403 {
		t.Errorf("member: %d", code)
	}
	if code, v := do(admin, "POST", "/api/repositories/preview", `{"source":"http://example.org/x"}`); code != 400 || v["code"] != "plain_http" {
		t.Errorf("bad source: %d %v", code, v)
	}
	if code, v := do(admin, "POST", "/api/repositories/preview", `{"source":"acme"}`); code != 400 || v["code"] != "bad_source" {
		t.Errorf("bad source: %d %v", code, v)
	}
	if code, v := do(admin, "POST", "/api/repositories/preview", `{"source":"`+host.URL+`/none"}`); code != 502 || v["code"] != "fetch_failed" {
		t.Errorf("not a repository: %d %v", code, v)
	}
	code, p := do(admin, "POST", "/api/repositories/preview", source)
	if code != 200 || p["name"] != "Acme modules" || p["fingerprint"] != fp || p["version"] != "0.3.0" {
		t.Fatalf("preview: %d %v", code, p)
	}
	if code, v := do(admin, "POST", "/api/repositories", `{"source":"`+host.URL+`/acme","fingerprint":"0123456789ABCDEF"}`); code != 409 || v["code"] != "key_mismatch" {
		t.Errorf("mismatch: %d %v", code, v)
	}
	code, r := do(admin, "POST", "/api/repositories", `{"source":"`+host.URL+`/acme","fingerprint":"`+fp+`"}`)
	if code != 200 || r["added_by"] != "anna" || r["version"] != "0.3.0" {
		t.Fatalf("add: %d %v", code, r)
	}
	id := r["id"].(string)

	// the modules page: each module with what its repository says about it
	resp, raw := func() (*http.Response, []byte) {
		req, _ := http.NewRequest("GET", srv.URL+"/api/modules", nil)
		req.Header.Set("Authorization", "Bearer "+admin)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, b
	}()
	var mods []ModuleView
	if err := json.Unmarshal(raw, &mods); err != nil || resp.StatusCode != 200 || len(mods) != 3 {
		t.Fatalf("modules: %d %s", resp.StatusCode, raw)
	}
	if a := mods[0].About; a == nil || a.RepoName != "Acme modules" || a.Name != "LED strip" || mods[0].UID != "L1" {
		t.Errorf("described module: %+v", mods[0])
	}
	if a := mods[1].About; a == nil || !a.Builtin {
		t.Errorf("kicker's own module: %+v", mods[1])
	}
	if mods[2].About != nil {
		t.Errorf("a module no repository describes: %+v", mods[2])
	}
	if code, v := do(admin, "POST", "/api/repositories", source); code != 409 || v["code"] != "exists" {
		t.Errorf("twice: %d %v", code, v)
	}
	code, l := do(admin, "GET", "/api/repositories", "")
	list, _ := l["repositories"].([]any)
	if code != 200 || len(list) != 2 || list[0].(map[string]any)["builtin"] != true {
		t.Fatalf("list: %d %v", code, l)
	}
	if code, v := do(admin, "POST", "/api/repositories/"+id+"/refresh", ""); code != 200 || v["error"] != nil {
		t.Errorf("refresh: %d %v", code, v)
	}
	if code, v := do(admin, "POST", "/api/repositories/"+id+"/accept-key", ""); code != 409 || v["code"] != "no_key_change" {
		t.Errorf("accept: %d %v", code, v)
	}
	if code, v := do(admin, "DELETE", "/api/repositories/kicker", ""); code != 409 || v["code"] != "builtin" {
		t.Errorf("remove builtin: %d %v", code, v)
	}
	if code, _ := do(admin, "DELETE", "/api/repositories/"+id, ""); code != 204 {
		t.Errorf("remove: %d", code)
	}
	if code, v := do(admin, "DELETE", "/api/repositories/"+id, ""); code != 404 {
		t.Errorf("remove twice: %d %v", code, v)
	}
	log, _ := st.AuditLog(ctx, 10)
	var actions []string
	for _, e := range log {
		if strings.HasPrefix(e.Action, "repository_") {
			actions = append(actions, e.Action+" "+e.Details)
		}
	}
	if len(actions) != 2 || !strings.Contains(strings.Join(actions, ";"), "repository_added Acme modules, key "+fp) {
		t.Errorf("audit: %v", actions)
	}
}

type repoHost struct{ fakeHost }

func (repoHost) Modules() []modules.ModuleInfo {
	return []modules.ModuleInfo{{UID: "L1", Name: "Strip", Manifest: "acme/led-strip"},
		{UID: "G1", Name: "Goals", Manifest: "kicker/goal-sensor"}, {UID: "X1", Name: "Mystery", Manifest: "nobody/thing"}}
}
