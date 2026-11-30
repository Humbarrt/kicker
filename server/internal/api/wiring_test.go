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
	"github.com/Humbarrt/kicker/server/internal/modules/virtual"
	"github.com/Humbarrt/kicker/server/internal/protocol"
	"github.com/Humbarrt/kicker/server/internal/store"
	"github.com/Humbarrt/kicker/server/internal/webui"
	"github.com/Humbarrt/kicker/server/internal/wiring"
)

// The wiring editor's routes (spec 11 §6) against a real host with the virtual generic module:
// read, refuse, set (the module restarts wired), remember, restore after the wiring was lost.
func TestWiringRoutes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "kicker.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	as := newAuth(t, st)
	admin := makeAccount(t, as, "anna", auth.GroupAdmin, auth.StatusApproved)

	memory := wiring.NewMemory(st, nil)
	host, err := modules.New(modules.Options{
		Virtual: []*virtual.Module{virtual.GenericModule("G1"), virtual.GoalSensorModule("S1")},
		OnWiring: func(uid string, w protocol.WiringData) {
			_ = memory.Remember(context.Background(), uid, w)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = host.Run(ctx) }()
	srv := httptest.NewServer(NewRouter(Options{Auth: as, Modules: host, Wirings: memory, UI: webui.HandlerFS(fstest.MapFS{})}))
	defer srv.Close()

	do := func(method, path, body string) (int, map[string]any) {
		t.Helper()
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+admin)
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
	caps := func() int {
		for _, m := range host.Modules() {
			if m.UID == "G1" && m.Online {
				return len(m.Caps)
			}
		}
		return -1
	}
	eventually := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatal("timed out:", what)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	eventually("online", func() bool { return caps() == 0 })
	if m, _ := (Options{Modules: host}).moduleInfo("G1"); !m.Wireable {
		t.Fatal("the generic module is wireable")
	}

	code, v := do("GET", "/api/modules/G1/wiring", "")
	if code != 200 || v["wiring"] == nil || v["remembered"] != nil || v["board"] == nil {
		t.Fatalf("read: %d %v", code, v)
	}
	comps, _ := v["components"].([]any)
	if len(comps) != 1 || comps[0].(map[string]any)["type"] != "goal_gate" {
		t.Errorf("components: %v", comps)
	}
	if code, v := do("GET", "/api/modules/S1/wiring", ""); code != 409 || v["code"] != "not_wireable" {
		t.Errorf("a fixed firmware: %d %v", code, v)
	}
	if code, _ := do("GET", "/api/modules/nope/wiring", ""); code != 404 {
		t.Errorf("unknown: %d", code)
	}

	// refused by the server's check (GP16 is the RP2040-Zero's LED), before the module sees it
	if code, v := do("PUT", "/api/modules/G1/wiring", `{"c":[{"type":"goal_gate","i":"home","pins":{"in":16}}]}`); code != 400 || v["code"] != "bad_pin" {
		t.Errorf("bad pin: %d %v", code, v)
	}
	good := `{"c":[{"type":"goal_gate","i":"home","pins":{"in":2}},{"type":"goal_gate","i":"away","pins":{"in":3},"o":{"level":"high"}}]}`
	if code, v := do("PUT", "/api/modules/G1/wiring", good); code != 204 {
		t.Fatalf("set: %d %v", code, v)
	}
	eventually("wired", func() bool { return caps() == 2 })
	_, v = do("GET", "/api/modules/G1/wiring", "")
	rem, _ := v["remembered"].(map[string]any)
	if rc, _ := rem["c"].([]any); len(rc) != 2 || rem["at"] == nil {
		t.Fatalf("remembered: %v", v["remembered"])
	}

	// the wiring is lost (here: cleared) – the remembered copy stays and restores it
	if code, _ := do("PUT", "/api/modules/G1/wiring", `{"c":[]}`); code != 204 {
		t.Fatal("clear")
	}
	eventually("cleared", func() bool { return caps() == 0 })
	_, v = do("GET", "/api/modules/G1/wiring", "")
	if w := v["wiring"].(map[string]any)["c"].([]any); len(w) != 0 {
		t.Errorf("cleared: %v", w)
	}
	if rc := v["remembered"].(map[string]any)["c"].([]any); len(rc) != 2 {
		t.Errorf("an empty wiring must not overwrite the remembered one: %v", rc)
	}
	if code, v := do("POST", "/api/modules/G1/wiring/restore", ""); code != 204 {
		t.Fatalf("restore: %d %v", code, v)
	}
	eventually("restored", func() bool { return caps() == 2 })
	if code, _ := do("POST", "/api/modules/S1/wiring/restore", ""); code != 404 {
		t.Errorf("nothing remembered: %d", code)
	}

	log, _ := st.AuditLog(ctx, 20)
	var actions []string
	for _, e := range log {
		if strings.HasPrefix(e.Action, "module_wiring") {
			actions = append(actions, e.Action+" "+e.Details)
		}
	}
	all := strings.Join(actions, "\n")
	if len(actions) != 3 || !strings.Contains(all, "module_wiring_restored away: goal_gate in=3; home: goal_gate in=2") && !strings.Contains(all, "module_wiring_restored home: goal_gate in=2; away: goal_gate in=3") {
		t.Errorf("audit:\n%s", all)
	}
}
