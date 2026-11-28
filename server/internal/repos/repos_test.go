package repos

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Humbarrt/kicker/server/internal/release"
	"github.com/Humbarrt/kicker/server/internal/store"
)

func TestParseSource(t *testing.T) {
	for _, tc := range []struct{ in, kind, source, err string }{
		{"acme/kicker-modules", "github", "acme/kicker-modules", ""},
		{" acme/kicker-modules ", "github", "acme/kicker-modules", ""},
		{"https://github.com/acme/kicker-modules", "github", "acme/kicker-modules", ""},
		{"https://github.com/acme/kicker-modules.git", "github", "acme/kicker-modules", ""},
		{"https://github.com/acme/kicker-modules/", "github", "acme/kicker-modules", ""},
		{"https://github.com/acme/kicker-modules/tree/main", "", "", "must point to the repository"},
		{"https://example.org/kicker/", "url", "https://example.org/kicker", ""},
		{"http://192.168.1.20:8000", "url", "http://192.168.1.20:8000", ""},
		{"http://laptop.local/builds", "url", "http://laptop.local/builds", ""},
		{"http://localhost:9000", "url", "http://localhost:9000", ""},
		{"http://[fe80::1]:9000", "url", "http://[fe80::1]:9000", ""},
		{"http://example.org/kicker", "", "", "only allowed in the local network"},
		{"http://8.8.8.8/kicker", "", "", "only allowed in the local network"},
		{"ftp://example.org", "", "", "enter a GitHub"},
		{"https://user:pw@example.org", "", "", "enter a GitHub"},
		{"https://example.org/?a=1", "", "", "enter a GitHub"},
		{"acme", "", "", "enter a GitHub"},
		{"acme/../x", "", "", "enter a GitHub"},
	} {
		src, err := ParseSource(tc.in)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("%q: got %v, want %q", tc.in, err, tc.err)
			}
			continue
		}
		if err != nil || string(src.Kind) != tc.kind || src.Source != tc.source {
			t.Errorf("%q: got %+v %v", tc.in, src, err)
		}
	}
	gh := Source{Kind: KindGitHub, Source: "acme/m"}
	if gh.IndexURL(DefaultHosts) != "https://raw.githubusercontent.com/acme/m/HEAD/kicker-repository.json" ||
		gh.ReleaseURL(DefaultHosts, "release.json") != "https://github.com/acme/m/releases/latest/download/release.json" {
		t.Error("github urls")
	}
	u := Source{Kind: KindURL, Source: "https://x.org/k"}
	if u.IndexURL(DefaultHosts) != "https://x.org/k/kicker-repository.json" || u.ReleaseURL(DefaultHosts, "release.json.minisig") != "https://x.org/k/latest/release.json.minisig" {
		t.Error("url urls")
	}
}

// --- a fake repository host --------------------------------------------------------------------

type key struct{ pub, priv []byte }

func newKey(t *testing.T) key {
	pub, priv, err := release.GenerateKey("")
	if err != nil {
		t.Fatal(err)
	}
	return key{pub, priv}
}

func (k key) line(t *testing.T) string {
	s, err := release.PublicKeyString(k.pub)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// host serves repositories: GitHub-style under /raw and /web, address-style under /r/<name>.
type host struct {
	t     *testing.T
	mu    sync.Mutex
	files map[string][]byte
	srv   *httptest.Server
	hits  map[string]int
}

func newHost(t *testing.T) *host {
	h := &host{t: t, files: map[string][]byte{}, hits: map[string]int{}}
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.hits[r.URL.Path]++
		data, ok := h.files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(h.srv.Close)
	return h
}

func (h *host) set(path string, data []byte) {
	h.mu.Lock()
	h.files[path] = data
	h.mu.Unlock()
}

type repoFiles struct {
	index, release string // paths
}

func ghFiles(name string) repoFiles {
	return repoFiles{"/raw/" + name + "/HEAD/kicker-repository.json", "/web/" + name + "/releases/latest/download/"}
}

func urlFiles(name string) repoFiles {
	return repoFiles{"/r/" + name + "/kicker-repository.json", "/r/" + name + "/latest/"}
}

func (h *host) publishIndex(f repoFiles, name string, k key) {
	ix, _ := json.Marshal(Index{Format: 1, Name: name, Author: "Acme Ltd", Description: "LED strips", Homepage: "https://acme.example", PublicKey: k.line(h.t)})
	h.set(f.index, ix)
}

func (h *host) publishRelease(f repoFiles, k key, m release.Manifest) {
	data, err := json.Marshal(m)
	if err != nil {
		h.t.Fatal(err)
	}
	sig, err := release.Sign(data, k.priv, "")
	if err != nil {
		h.t.Fatal(err)
	}
	h.set(f.release+"release.json", data)
	h.set(f.release+"release.json.minisig", sig)
}

func manifest(version string, mf string, caps ...string) release.Manifest {
	m := release.Manifest{Format: release.Format, Version: version, Date: time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC),
		Server: []release.Server{}, Firmware: []release.Firmware{
			{Asset: release.Asset{Name: "fw.uf2", URL: "https://x/fw.uf2", SHA256: strings.Repeat("ab", 32), Size: 10}, MF: mf, HW: "rpipicow", FW: strings.ReplaceAll(mf, "/", "-"), FWVer: version, Upd: "uf2"},
		},
		Modules:      []release.ModuleInfo{{MF: mf, Name: "LED strip", Description: "Lights up.", Capabilities: caps}},
		Capabilities: map[string]json.RawMessage{}}
	for _, c := range caps {
		if strings.Contains(c, "/") {
			m.Capabilities[c] = json.RawMessage(`{"$defs":{"command.color":{"type":"object","properties":{"col":{"type":"string"}}}}}`)
		}
	}
	return m
}

type builtin struct{ m *release.Manifest }

func (b *builtin) CurrentRelease(context.Context) (*release.Manifest, error) { return b.m, nil }
func (b *builtin) LoadCurrentRelease(context.Context, bool) error            { return nil }

type fixture struct {
	*Service
	h   *host
	now time.Time
}

func newFixture(t *testing.T) *fixture {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "kicker.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	h := newHost(t)
	own := manifest("0.7.0", "kicker/goal-sensor", "goal_sensor@1")
	own.Capabilities["goal_sensor@1"] = json.RawMessage(`{"$defs":{"event.goal":{"description":"no data"}}}`)
	f := &fixture{h: h, now: time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)}
	f.Service = New(Options{Store: st, Builtin: &builtin{&own}, BuiltinSource: "Humbarrt/kicker", Version: "0.7.0",
		Hosts: Hosts{Raw: h.srv.URL + "/raw", Web: h.srv.URL + "/web"}, Now: func() time.Time { return f.now }})
	return f
}

func (f *fixture) urlSource(name string) string { return f.h.srv.URL + "/r/" + name }

func TestAddPreviewAndClaims(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	acme := newKey(t)
	f.h.publishIndex(ghFiles("acme/mods"), "Acme modules", acme)
	f.h.publishRelease(ghFiles("acme/mods"), acme, manifest("0.3.0", "acme/led-strip", "acme.led/strip@1", "goal_sensor@1"))

	p, err := f.Preview(ctx, "acme/mods")
	if err != nil {
		t.Fatal(err)
	}
	fp, _ := release.KeyID(acme.line(t))
	if p.Name != "Acme modules" || p.Author != "Acme Ltd" || p.Fingerprint != fp || p.Version != "0.3.0" || len(p.Modules) != 1 || len(p.Conflicts) != 0 {
		t.Fatalf("preview: %+v", p)
	}
	if _, err := f.Add(ctx, "acme/mods", "0000000000000000", "anna"); !errors.Is(err, ErrKeyMismatch) {
		t.Fatalf("wrong fingerprint: %v", err)
	}
	r, err := f.Add(ctx, "acme/mods", strings.ToLower(fp), "anna")
	if err != nil {
		t.Fatal(err)
	}
	if r.Version != "0.3.0" || r.AddedBy != "anna" || r.Fingerprint != fp || r.Kind != KindGitHub || len(r.Caps) != 1 {
		t.Fatalf("added: %+v", r)
	}
	if _, err := f.Add(ctx, "https://github.com/ACME/mods", "", "anna"); !errors.Is(err, ErrExists) {
		t.Errorf("twice: %v", err)
	}
	if _, err := f.Preview(ctx, "Humbarrt/kicker"); !errors.Is(err, ErrBuiltin) {
		t.Errorf("builtin: %v", err)
	}

	// a second repository, by address, claiming the same module and capability: the first wins
	other := newKey(t)
	f.h.publishIndex(urlFiles("other"), "Other", other)
	f.h.publishRelease(urlFiles("other"), other, manifest("1.0.0", "acme/led-strip", "acme.led/strip@1"))
	p, err = f.Preview(ctx, f.urlSource("other"))
	if err != nil || len(p.Conflicts) != 2 {
		t.Fatalf("preview conflicts: %+v %v", p.Conflicts, err)
	}
	if _, err := f.Add(ctx, f.urlSource("other")+"/", "", "ben"); err != nil {
		t.Fatal(err)
	}
	list, err := f.List(ctx)
	if err != nil || len(list) != 3 || list[0].ID != BuiltinID || list[1].Name != "Acme modules" || list[2].Name != "Other" {
		t.Fatalf("list: %+v %v", list, err)
	}
	if len(list[2].Conflicts) != 2 || list[2].Conflicts[0].Owner != "Acme modules" || len(list[1].Conflicts) != 0 {
		t.Errorf("conflicts: %+v / %+v", list[1].Conflicts, list[2].Conflicts)
	}
	snap, _ := f.Snapshot(ctx)
	if e, info, ok := snap.Module("acme/led-strip"); !ok || e.Name != "Acme modules" || info.Name != "LED strip" {
		t.Errorf("module owner: %v %+v", e, info)
	}
	if e, _, ok := snap.Module("kicker/goal-sensor"); !ok || !e.Builtin {
		t.Error("builtin module")
	}
	if e, _, ok := snap.Module("kicker/display"); !ok || !e.Builtin {
		t.Error("kicker/ modules belong to kicker's own repository even when its release doesn't list them")
	}
	if _, _, ok := snap.Module("nobody/thing"); ok {
		t.Error("unclaimed module")
	}
	if c, e, ok := snap.Capability("acme.led/strip@1"); !ok || e.Name != "Acme modules" || c.Commands["color"] == nil {
		t.Error("capability owner")
	}
	if _, e, ok := snap.Capability("goal_sensor@1"); !ok || !e.Builtin {
		t.Error("catalog capability")
	}

	// removing the first hands the claims to the second
	if _, err := f.Remove(ctx, list[1].ID); err != nil {
		t.Fatal(err)
	}
	snap, _ = f.Snapshot(ctx)
	if e, _, ok := snap.Module("acme/led-strip"); !ok || e.Name != "Other" {
		t.Error("after remove")
	}
	if _, err := f.Remove(ctx, BuiltinID); !errors.Is(err, ErrBuiltin) {
		t.Errorf("remove builtin: %v", err)
	}
}

func TestRefuses(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	k := newKey(t)

	// no index
	if _, err := f.Preview(ctx, "acme/none"); err == nil || !strings.Contains(err.Error(), "is this a kicker repository") {
		t.Errorf("no index: %v", err)
	}
	// no release yet
	f.h.publishIndex(urlFiles("a"), "A", k)
	if _, err := f.Preview(ctx, f.urlSource("a")); err == nil || !strings.Contains(err.Error(), "no release") {
		t.Errorf("no release: %v", err)
	}
	// signed with another key
	f.h.publishRelease(urlFiles("a"), newKey(t), manifest("1.0.0", "a/m"))
	if _, err := f.Preview(ctx, f.urlSource("a")); err == nil || !strings.Contains(err.Error(), "isn't signed with the repository's key") {
		t.Errorf("other key: %v", err)
	}
	// tampered after signing
	f.h.publishRelease(urlFiles("a"), k, manifest("1.0.0", "a/m"))
	f.h.mu.Lock()
	f.h.files["/r/a/latest/release.json"] = []byte(strings.Replace(string(f.h.files["/r/a/latest/release.json"]), "Lights up.", "Lights up!", 1))
	f.h.mu.Unlock()
	if _, err := f.Preview(ctx, f.urlSource("a")); err == nil || !strings.Contains(err.Error(), "isn't signed") {
		t.Errorf("tampered: %v", err)
	}
	// redefines a catalog capability
	m := manifest("1.0.0", "a/m", "goal_sensor@1")
	m.Capabilities["goal_sensor@1"] = json.RawMessage(`{}`)
	f.h.publishRelease(urlFiles("a"), k, m)
	if _, err := f.Preview(ctx, f.urlSource("a")); err == nil || !strings.Contains(err.Error(), "redefines the catalog capability goal_sensor@1") {
		t.Errorf("catalog: %v", err)
	}
	// claims one of the kicker project's modules
	f.h.publishRelease(urlFiles("a"), k, manifest("1.0.0", "kicker/goal-sensor"))
	if _, err := f.Preview(ctx, f.urlSource("a")); err == nil || !strings.Contains(err.Error(), "belong to the kicker project") {
		t.Errorf("kicker/ module: %v", err)
	}
	// a bad index
	f.h.set("/r/b/kicker-repository.json", []byte(`{"format":1,"name":"B","author":"x","public_key":"nope"}`))
	if _, err := f.Preview(ctx, f.urlSource("b")); err == nil || !strings.Contains(err.Error(), "not a minisign public key") {
		t.Errorf("bad key: %v", err)
	}
}

func TestRefreshKeyChangeAndMinServer(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	k := newKey(t)
	files := urlFiles("acme")
	f.h.publishIndex(files, "Acme", k)
	f.h.publishRelease(files, k, manifest("1.0.0", "acme/m", "acme.led/strip@1"))
	r, err := f.Add(ctx, f.urlSource("acme"), "", "anna")
	if err != nil {
		t.Fatal(err)
	}

	// a newer release
	f.h.publishRelease(files, k, manifest("1.1.0", "acme/m", "acme.led/strip@1"))
	if r, err = f.Refresh(ctx, r.ID); err != nil || r.Version != "1.1.0" || r.Error != "" {
		t.Fatalf("refresh: %+v %v", r, err)
	}
	// an older one is refused, the one in use stays
	f.h.publishRelease(files, k, manifest("1.0.0", "acme/m", "acme.led/strip@1"))
	if r, _ = f.Refresh(ctx, r.ID); r.Version != "1.1.0" || !strings.Contains(r.Error, "older than the one in use") {
		t.Errorf("downgrade: %+v", r)
	}
	// one that needs a newer server
	m := manifest("2.0.0", "acme/m", "acme.led/strip@1")
	m.MinServer = "0.9.0"
	f.h.publishRelease(files, k, m)
	if r, _ = f.Refresh(ctx, r.ID); r.Version != "1.1.0" || r.NeedsServer != "0.9.0" || r.NeedsFor != "2.0.0" || r.Error != "" {
		t.Errorf("min_server: %+v", r)
	}
	// unreachable: the release in use stays, the error shows
	f.h.mu.Lock()
	delete(f.h.files, files.index)
	f.h.mu.Unlock()
	if r, _ = f.Refresh(ctx, r.ID); r.Version != "1.1.0" || r.Error == "" {
		t.Errorf("unreachable: %+v", r)
	}

	// key change: blocked, nothing new is read
	k2 := newKey(t)
	f.h.publishIndex(files, "Acme", k2)
	f.h.publishRelease(files, k2, manifest("3.0.0", "acme/m", "acme.led/strip@1"))
	r, _ = f.Refresh(ctx, r.ID)
	fp2, _ := release.KeyID(k2.line(t))
	if !r.KeyChanged || r.NewFingerprint != fp2 || r.Version != "1.1.0" {
		t.Fatalf("key change: %+v", r)
	}
	snap, _ := f.Snapshot(ctx)
	if e, _, _ := snap.Module("acme/m"); e == nil || e.Trusted {
		t.Error("a repository with a changed key must not be trusted")
	}
	// accepting reads the release with the new key
	r, old, nw, err := f.AcceptKey(ctx, r.ID)
	if err != nil || r.KeyChanged || r.Version != "3.0.0" || r.Fingerprint != fp2 || nw != fp2 || old == nw {
		t.Fatalf("accept: %+v %s %s %v", r, old, nw, err)
	}
	if _, _, _, err := f.AcceptKey(ctx, r.ID); !errors.Is(err, ErrNoKeyChange) {
		t.Errorf("accept twice: %v", err)
	}
}

func TestDailyRefresh(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	auto := false
	f.o.AutoRefresh = func(context.Context) bool { return auto }
	k := newKey(t)
	files := urlFiles("acme")
	f.h.publishIndex(files, "Acme", k)
	f.h.publishRelease(files, k, manifest("1.0.0", "acme/m"))
	if _, err := f.Add(ctx, f.urlSource("acme"), "", "anna"); err != nil {
		t.Fatal(err)
	}
	f.h.publishRelease(files, k, manifest("1.1.0", "acme/m"))
	hits := func() int { f.h.mu.Lock(); defer f.h.mu.Unlock(); return f.h.hits[files.index] }
	before := hits()
	f.now = f.now.Add(25 * time.Hour)
	f.tick(ctx) // the update check is off: nothing
	if hits() != before {
		t.Fatal("refreshed with the update check off")
	}
	auto = true
	f.tick(ctx)
	f.tick(ctx) // once a day
	if hits() != before+1 {
		t.Fatalf("hits %d, want %d", hits(), before+1)
	}
	list, _ := f.List(ctx)
	if list[1].Version != "1.1.0" {
		t.Errorf("daily refresh: %+v", list[1])
	}
}

func TestStoredReleaseIsVerifiedOnRead(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	k := newKey(t)
	files := urlFiles("acme")
	f.h.publishIndex(files, "Acme", k)
	f.h.publishRelease(files, k, manifest("1.0.0", "acme/m"))
	if _, err := f.Add(ctx, f.urlSource("acme"), "", "anna"); err != nil {
		t.Fatal(err)
	}
	// someone edits the stored release in the database
	list, _ := f.load(ctx)
	list[0].Manifest = strings.Replace(list[0].Manifest, "Lights up.", "Evil.", 1)
	if err := f.save(ctx, list); err != nil {
		t.Fatal(err)
	}
	repos, _ := f.List(ctx)
	snap, _ := f.Snapshot(ctx)
	if _, _, ok := snap.Module("acme/m"); ok || !strings.Contains(repos[1].Error, "doesn't verify") {
		t.Errorf("tampered store: %+v", repos[1])
	}
}
