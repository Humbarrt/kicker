package e2e

// Module repositories end to end (spec 11 §8, M8 task 8): the real kicker binary with the
// simulator, a GitHub-style repository made from examples/repository and a second one added
// by its address, both served on 127.0.0.1. It adds the repository, updates the simulated LED
// strip's firmware from it, refuses a tampered release, takes a key change only once an admin
// accepts it, reports the second repository's conflict, and wires the simulated generic module.

import (
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Humbarrt/kicker/server/internal/emergency"
	"github.com/Humbarrt/kicker/server/internal/release"
)

const (
	example    = "../../examples/repository"
	ghRepo     = "example/kicker-modules"
	stripUID   = "sim-led-strip"
	genericUID = "sim-generic"
	stripCap   = "example.kicker/led_strip@1"
)

// testUF2 is a valid RP2040 UF2 file of n blocks (the simulator doesn't run it).
func testUF2(n int) []byte {
	out := make([]byte, n*512)
	le := binary.LittleEndian
	for i := 0; i < n; i++ {
		b := out[i*512:]
		le.PutUint32(b[0:], 0x0A324655)
		le.PutUint32(b[4:], 0x9E5D5157)
		le.PutUint32(b[8:], 0x00002000) // family id present
		le.PutUint32(b[12:], 0x10000000+uint32(i*256))
		le.PutUint32(b[16:], 256)
		le.PutUint32(b[20:], uint32(i))
		le.PutUint32(b[24:], uint32(n))
		le.PutUint32(b[28:], 0xe48bff56) // RP2040
		le.PutUint32(b[508:], 0x0AB16F30)
	}
	return out
}

// moduleRepo is a repository served over http: GitHub-style (the raw and web hosts both point
// here) or by its address (/kicker-repository.json, /latest/…).
type moduleRepo struct {
	*httptest.Server
	t      *testing.T
	github string // owner/name, "" = an address repository
	mu     sync.Mutex
	dir    string // the published files: kicker-repository.json and the release
}

func newModuleRepo(t *testing.T, github string) *moduleRepo {
	r := &moduleRepo{t: t, github: github}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		dir := r.dir
		r.mu.Unlock()
		p := req.URL.Path
		var file string
		if r.github != "" {
			switch {
			case p == "/"+r.github+"/HEAD/kicker-repository.json":
				file = "kicker-repository.json"
			case strings.HasPrefix(p, "/"+r.github+"/releases/latest/download/"):
				file = "latest/" + strings.TrimPrefix(p, "/"+r.github+"/releases/latest/download/")
			}
		} else {
			file = strings.TrimPrefix(p, "/")
		}
		if dir == "" || file == "" || strings.Contains(file, "..") {
			http.NotFound(w, req)
			return
		}
		http.ServeFile(w, req, filepath.Join(dir, filepath.FromSlash(file)))
	}))
	t.Cleanup(r.Close)
	return r
}

// Source is what an admin types to add the repository.
func (r *moduleRepo) Source() string {
	if r.github != "" {
		return r.github
	}
	return r.URL
}

func (r *moduleRepo) latest() string {
	if r.github != "" {
		return r.URL + "/" + r.github + "/releases/latest/download"
	}
	return r.URL + "/latest"
}

// publish makes a release of the example's modules at version, plus extra modules (mf → a
// platformio.ini [kicker] section), signed with key; name and pub go into kicker-repository.json.
func (r *moduleRepo) publish(version, name, pub string, key []byte, extra map[string]string) {
	t := r.t
	t.Helper()
	mods := t.TempDir()
	src := filepath.Join(example, "modules")
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	version1 := regexp.MustCompile(`(?m)^version = .*$`)
	for _, e := range entries {
		ini, err := os.ReadFile(filepath.Join(src, e.Name(), "platformio.ini"))
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(mods, e.Name())
		write(t, filepath.Join(dst, "platformio.ini"), version1.ReplaceAll(ini, []byte("version = "+version)))
		caps, _ := filepath.Glob(filepath.Join(src, e.Name(), "capabilities", "*.schema.json"))
		for _, c := range caps {
			b, _ := os.ReadFile(c)
			write(t, filepath.Join(dst, "capabilities", filepath.Base(c)), b)
		}
		for _, env := range regexp.MustCompile(`(?m)^\[env:([^\]]+)\]`).FindAllStringSubmatch(string(ini), -1) {
			write(t, filepath.Join(dst, ".pio", "build", env[1], "firmware.uf2"), testUF2(8))
		}
	}
	for dir, section := range extra {
		write(t, filepath.Join(mods, dir, "platformio.ini"), []byte("[kicker]\n"+section+"\nversion = "+version+
			"\n[env:zero]\nboard = waveshare_rp2040_zero\n"))
		write(t, filepath.Join(mods, dir, ".pio", "build", "zero", "firmware.uf2"), testUF2(4))
	}

	dir := t.TempDir()
	out := filepath.Join(dir, "latest")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest, _, err := release.Build{Version: version, Date: time.Now(), BaseURL: r.latest(), Out: out, Firmware: mods}.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	sig, err := release.Sign(manifest, key, "")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(out, release.ManifestFile), manifest)
	write(t, filepath.Join(out, release.SignatureFile), sig)

	// kicker-repository.json: the example's, with this name and key
	var index map[string]any
	b, err := os.ReadFile(filepath.Join(example, "kicker-repository.json"))
	if err != nil || json.Unmarshal(b, &index) != nil {
		t.Fatalf("the example's kicker-repository.json: %v", err)
	}
	index["name"], index["public_key"] = name, pub
	b, _ = json.Marshal(index)
	write(t, filepath.Join(dir, "kicker-repository.json"), b)

	r.mu.Lock()
	r.dir = dir
	r.mu.Unlock()
}

// tamper changes the published release.json after it was signed.
func (r *moduleRepo) tamper() {
	r.t.Helper()
	r.mu.Lock()
	path := filepath.Join(r.dir, "latest", release.ManifestFile)
	r.mu.Unlock()
	b, err := os.ReadFile(path)
	if err != nil {
		r.t.Fatal(err)
	}
	write(r.t, path, []byte(strings.Replace(string(b), `"format"`, `"notes":"free LEDs","format"`, 1)))
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

type testKey struct {
	pub         string
	private     []byte
	fingerprint string
}

func newKey(t *testing.T) testKey {
	pubFile, private, err := release.GenerateKey("")
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := release.PublicKeyString(pubFile)
	return testKey{pub: pub, private: private}
}

type repoView struct {
	ID             string   `json:"id"`
	Builtin        bool     `json:"builtin"`
	Source         string   `json:"source"`
	Name           string   `json:"name"`
	Fingerprint    string   `json:"fingerprint"`
	Version        string   `json:"version"`
	Error          string   `json:"error"`
	KeyChanged     bool     `json:"key_changed"`
	NewFingerprint string   `json:"new_fingerprint"`
	Caps           []string `json:"capabilities"`
	Conflicts      []struct {
		What  string `json:"what"`
		Owner string `json:"owner"`
	} `json:"conflicts"`
}

type moduleView struct {
	UID       string `json:"uid"`
	FWVersion string `json:"fw_version"`
	Caps      []struct {
		Instance   string `json:"instance"`
		Capability string `json:"capability"`
	} `json:"caps"`
	About *struct {
		Repo     string `json:"repo"`
		RepoName string `json:"repo_name"`
		Name     string `json:"name"`
	} `json:"about"`
}

type firmwareStatus struct {
	Offers []struct {
		UID     string `json:"uid"`
		Version string `json:"version"`
		Repo    string `json:"repo"`
	} `json:"offers"`
}

func TestRepositories(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	if _, err := os.Stat(example); err != nil {
		t.Fatal("examples/repository is missing:", err)
	}
	bin := filepath.Join(t.TempDir(), "kicker")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/kicker")
	cmd.Dir = ".."
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, b)
	}

	gh := newModuleRepo(t, ghRepo)
	keyA, keyB := newKey(t), newKey(t)
	gh.publish("1.0.0", "Example kicker modules", keyA.pub, keyA.private, nil)

	data := t.TempDir()
	create := exec.Command(bin, "admin", "create", "--data", data, username)
	create.Stdin = strings.NewReader(password + "\n" + password + "\n")
	if b, err := create.CombinedOutput(); err != nil {
		t.Fatalf("admin create: %v\n%s", err, b)
	}
	if _, err := emergency.SetPassphrase(data, ""); err != nil {
		t.Fatal(err)
	}
	addr := freeAddr(t)
	var log syncBuffer
	srv := exec.Command(bin, "serve", "--data", data, "--addr", addr, "--no-serial",
		"--sim", "--sim-third-party", "--sim-generic", "--repo-github-raw", gh.URL, "--repo-github-web", gh.URL)
	srv.Stdout, srv.Stderr = &log, &log
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = srv.Process.Kill()
		_ = srv.Wait()
		if t.Failed() {
			t.Logf("server log:\n%s", log.String())
		}
	})
	jar, _ := cookiejar.New(nil)
	c := &client{t: t, base: "http://" + addr, http: &http.Client{Jar: jar, Timeout: 15 * time.Second}}
	waitFor(t, "the server", 30*time.Second, func() bool { return c.do("GET", "/api/info", nil, nil) == 200 })
	c.login()

	repos := func() map[string]repoView {
		var v struct {
			Repositories []repoView `json:"repositories"`
		}
		if code := c.do("GET", "/api/repositories", nil, &v); code != 200 {
			t.Fatalf("repositories: %d", code)
		}
		out := map[string]repoView{}
		for _, r := range v.Repositories {
			out[r.Source] = r
		}
		return out
	}
	module := func(uid string) moduleView {
		var list []moduleView
		c.do("GET", "/api/modules", nil, &list)
		for _, m := range list {
			if m.UID == uid {
				return m
			}
		}
		return moduleView{}
	}
	offers := func() map[string]string {
		var s firmwareStatus
		c.do("GET", "/api/firmware", nil, &s)
		out := map[string]string{}
		for _, o := range s.Offers {
			out[o.UID] = o.Version + " from " + o.Repo
		}
		return out
	}
	refresh := func(id string) int {
		return c.do("POST", "/api/repositories/"+id+"/refresh", nil, nil)
	}

	// --- adding: the preview shows the key, adding pins it -------------------------------
	var preview struct {
		Name        string `json:"name"`
		Fingerprint string `json:"fingerprint"`
		Version     string `json:"version"`
		Modules     []struct {
			MF string `json:"mf"`
		} `json:"modules"`
	}
	if code := c.do("POST", "/api/repositories/preview", map[string]string{"source": "https://github.com/" + ghRepo}, &preview); code != 200 {
		t.Fatalf("preview: %d", code)
	}
	if preview.Version != "1.0.0" || len(preview.Modules) != 1 || preview.Modules[0].MF != "example/led-strip" || preview.Fingerprint == "" {
		t.Fatalf("preview: %+v", preview)
	}
	keyA.fingerprint = preview.Fingerprint
	if code := c.do("POST", "/api/repositories", map[string]string{"source": ghRepo, "fingerprint": "RW-not-it"}, nil); code != 409 {
		t.Errorf("adding with another fingerprint: %d, want 409", code)
	}
	var added repoView
	if code := c.do("POST", "/api/repositories", map[string]string{"source": ghRepo, "fingerprint": keyA.fingerprint}, &added); code != 200 {
		t.Fatalf("add: %d", code)
	}
	if added.Version != "1.0.0" || len(added.Caps) != 1 || added.Caps[0] != stripCap {
		t.Fatalf("added: %+v", added)
	}
	if code := c.do("GET", "/api/capabilities?key="+stripCap, nil, nil); code != 200 {
		t.Errorf("the strip's schema from the repository: %d", code)
	}
	if m := module(stripUID); m.About == nil || m.About.Repo != added.ID || m.About.Name != "LED strip" {
		t.Errorf("the strip's description: %+v", m.About)
	}
	if o := offers(); o[stripUID] != "" {
		t.Errorf("an offer for the same version: %v", o)
	}

	// --- a firmware update from the repository -------------------------------------------
	gh.publish("1.1.0", "Example kicker modules", keyA.pub, keyA.private, nil)
	if code := refresh(added.ID); code != 200 {
		t.Fatalf("refresh: %d", code)
	}
	if o := offers(); o[stripUID] != "1.1.0 from "+added.ID {
		t.Fatalf("offers: %v", o)
	}
	if code := c.do("POST", "/api/firmware/update", map[string]any{"uids": []string{stripUID}}, nil); code != 200 {
		t.Fatalf("update: %d", code)
	}
	waitFor(t, "the strip on 1.1.0", 30*time.Second, func() bool { return module(stripUID).FWVersion == "1.1.0" })
	if o := offers(); o[stripUID] != "" {
		t.Errorf("still offered after the update: %v", o)
	}

	// --- a tampered release is refused; the verified one stays in use ---------------------
	gh.publish("1.2.0", "Example kicker modules", keyA.pub, keyA.private, nil)
	gh.tamper()
	refresh(added.ID) // the failure is kept with the repository
	if r := repos()[ghRepo]; r.Version != "1.1.0" || r.Error == "" {
		t.Errorf("after the tampered release: version %s, error %q", r.Version, r.Error)
	}
	if o := offers(); o[stripUID] != "" {
		t.Errorf("an offer from a tampered release: %v", o)
	}

	// --- a key change waits for an admin --------------------------------------------------
	gh.publish("1.2.0", "Example kicker modules", keyB.pub, keyB.private, nil)
	refresh(added.ID)
	r := repos()[ghRepo]
	if !r.KeyChanged || r.Version != "1.1.0" || r.Fingerprint != keyA.fingerprint || r.NewFingerprint == "" {
		t.Fatalf("after the key change: %+v", r)
	}
	if o := offers(); o[stripUID] != "" {
		t.Errorf("an offer signed with the new key before it was accepted: %v", o)
	}
	var accepted repoView
	if code := c.do("POST", "/api/repositories/"+added.ID+"/accept-key", nil, &accepted); code != 200 {
		t.Fatalf("accept-key: %d", code)
	}
	if accepted.KeyChanged || accepted.Version != "1.2.0" || accepted.Fingerprint != r.NewFingerprint {
		t.Errorf("accepted: %+v", accepted)
	}
	waitFor(t, "the 1.2.0 offer", 15*time.Second, func() bool { return offers()[stripUID] == "1.2.0 from "+added.ID })
	if code := c.do("POST", "/api/repositories/"+added.ID+"/accept-key", nil, nil); code != 409 {
		t.Errorf("accepting again: %d, want 409", code)
	}

	// --- a second repository by its address: the first claim wins (F1) --------------------
	addrRepo := newModuleRepo(t, "")
	keyC := newKey(t)
	addrRepo.publish("2.0.0", "Acme modules", keyC.pub, keyC.private,
		map[string]string{"coin": "manifest = acme/coin-light\nname = Coin light"})
	var second repoView
	if code := c.do("POST", "/api/repositories", map[string]string{"source": addrRepo.Source()}, &second); code != 200 {
		t.Fatalf("add by address: %d", code)
	}
	conflict := false
	for _, cf := range second.Conflicts {
		conflict = conflict || cf.What == "example/led-strip" && cf.Owner == "Example kicker modules"
	}
	if !conflict || second.Version != "2.0.0" {
		t.Errorf("the second repository: %+v", second)
	}
	if code := c.do("POST", "/api/repositories", map[string]string{"source": addrRepo.Source() + "/"}, nil); code != 409 {
		t.Errorf("adding it twice: %d, want 409", code)
	}
	if m := module(stripUID); m.About == nil || m.About.Repo != added.ID {
		t.Errorf("the strip's description after the second repository: %+v", m.About)
	}
	if o := offers(); o[stripUID] != "1.2.0 from "+added.ID {
		t.Errorf("the offer after the second repository: %v", o)
	}
	if code := c.do("DELETE", "/api/repositories/"+second.ID, nil, nil); code != 204 {
		t.Errorf("remove: %d", code)
	}

	// --- wiring the generic module, then restoring a lost wiring --------------------------
	caps := func() int { return len(module(genericUID).Caps) }
	if n := caps(); n != 0 {
		t.Fatalf("the generic module has %d capabilities before it is wired", n)
	}
	var w struct {
		Board *struct {
			Name string `json:"name"`
		} `json:"board"`
	}
	if code := c.do("GET", "/api/modules/"+genericUID+"/wiring", nil, &w); code != 200 || w.Board == nil {
		t.Fatalf("wiring: %d %+v", code, w)
	}
	bad := map[string]any{"c": []map[string]any{{"type": "goal_gate", "i": "home", "pins": map[string]int{"in": 16}}}}
	if code := c.do("PUT", "/api/modules/"+genericUID+"/wiring", bad, nil); code != 400 {
		t.Errorf("the board's LED pin: %d, want 400", code)
	}
	good := map[string]any{"c": []map[string]any{
		{"type": "goal_gate", "i": "home", "pins": map[string]int{"in": 2}},
		{"type": "goal_gate", "i": "away", "pins": map[string]int{"in": 3}},
	}}
	if code := c.do("PUT", "/api/modules/"+genericUID+"/wiring", good, nil); code != 204 {
		t.Fatalf("wire: %d", code)
	}
	waitFor(t, "the wired module", 15*time.Second, func() bool { return caps() == 2 })
	if code := c.do("PUT", "/api/modules/"+genericUID+"/wiring", map[string]any{"c": []any{}}, nil); code != 204 {
		t.Fatalf("clear: %d", code)
	}
	waitFor(t, "the wiring to be lost", 15*time.Second, func() bool { return caps() == 0 })
	if code := c.do("POST", "/api/modules/"+genericUID+"/wiring/restore", nil, nil); code != 204 {
		t.Fatalf("restore: %d", code)
	}
	waitFor(t, "the restored wiring", 15*time.Second, func() bool { return caps() == 2 })
}
