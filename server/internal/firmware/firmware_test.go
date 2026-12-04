package firmware

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Humbarrt/kicker/server/internal/modules"
	"github.com/Humbarrt/kicker/server/internal/modules/transport"
	"github.com/Humbarrt/kicker/server/internal/modules/virtual"
	"github.com/Humbarrt/kicker/server/internal/release"
)

// makeUF2 builds a UF2 file of n blocks for a family.
func makeUF2(n int, family uint32) []byte {
	out := make([]byte, n*uf2Block)
	for i := 0; i < n; i++ {
		b := out[i*uf2Block:]
		le := binary.LittleEndian
		le.PutUint32(b[0:], uf2Magic0)
		le.PutUint32(b[4:], uf2Magic1)
		le.PutUint32(b[8:], flagFamily)
		le.PutUint32(b[12:], 0x10000000+uint32(i*256))
		le.PutUint32(b[16:], 256)
		le.PutUint32(b[20:], uint32(i))
		le.PutUint32(b[24:], uint32(n))
		le.PutUint32(b[28:], family)
		le.PutUint32(b[508:], uf2MagicEnd)
	}
	return out
}

func TestParseUF2(t *testing.T) {
	u, err := ParseUF2(makeUF2(4, FamilyRP2040))
	if err != nil || u.Blocks != 4 || u.Size != 1024 || u.Chip() != ChipRP2040 {
		t.Fatalf("%+v %v", u, err)
	}
	if u, _ := ParseUF2(makeUF2(2, FamilyRP2350ARMS)); u.Chip() != ChipRP2350 {
		t.Errorf("rp2350: %s", u.Chip())
	}
	bad := makeUF2(3, FamilyRP2040)
	binary.LittleEndian.PutUint32(bad[uf2Block+508:], 0)
	for name, data := range map[string][]byte{
		"empty": nil, "odd size": make([]byte, 100), "magic": bad,
		"mixed": append(makeUF2(1, FamilyRP2040), makeUF2(1, FamilyRP2350ARMS)...),
		"text":  []byte(strings.Repeat("x", 512)),
	} {
		if _, err := ParseUF2(data); !errors.Is(err, ErrUF2) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// --- fakes: a host whose module reboots into a boot drive, and the drives -------------------

type fakeWorld struct {
	mu       sync.Mutex
	mods     map[string]*modules.ModuleInfo
	drives   []Drive
	written  []string
	flashVer string // the version the module comes back with
	noDrive  bool   // the module never shows up as a drive
	chip     string
	rel      *fakeReleases
}

func (w *fakeWorld) Modules() []modules.ModuleInfo {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []modules.ModuleInfo
	for _, m := range w.mods {
		out = append(out, *m)
	}
	return out
}

func (w *fakeWorld) EnterBootloader(_ context.Context, uid string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	m := w.mods[uid]
	m.Online = false
	if !w.noDrive {
		w.drives = append(w.drives, Drive{Name: "sda", Dev: "/dev/sda", USBPath: m.USBPath, Chip: w.chip})
	}
	return nil
}

func (w *fakeWorld) VirtualModule(string) *virtual.Module { return nil }

func (w *fakeWorld) List() []Drive {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]Drive(nil), w.drives...)
}

func (w *fakeWorld) Write(_ context.Context, d Drive, u UF2) error {
	w.mu.Lock()
	w.written = append(w.written, d.Dev)
	w.drives = nil
	w.mu.Unlock()
	go func() {
		time.Sleep(50 * time.Millisecond)
		w.mu.Lock()
		defer w.mu.Unlock()
		for _, m := range w.mods {
			if m.USBPath == d.USBPath {
				m.Online, m.FWVersion, m.ConnectedAt = true, w.flashVer, time.Now()
			}
		}
	}()
	return nil
}

type fakeReleases struct {
	mu      sync.Mutex
	sources []Source
	files   map[string][]byte // by URL
	paths   []string          // where files were downloaded to
}

func (r *fakeReleases) FirmwareSources(context.Context) ([]Source, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Source(nil), r.sources...), nil
}

func (r *fakeReleases) Download(_ context.Context, a release.Asset, path string) error {
	r.mu.Lock()
	r.paths = append(r.paths, path)
	data := r.files[a.URL]
	r.mu.Unlock()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	return a.CheckFile(path)
}

func setup(t *testing.T) (*Service, *fakeWorld) {
	t.Helper()
	w := &fakeWorld{chip: ChipRP2040, flashVer: "0.5.0", mods: map[string]*modules.ModuleInfo{
		"m1": {UID: "m1", Name: "Goals", Online: true, Manifest: "kicker/goal-sensor", Hardware: "waveshare_rp2040_zero", FWVersion: "0.4.0", Update: "uf2", USBPath: "1-1.2", ConnectedAt: time.Now().Add(-time.Hour)},
		"m2": {UID: "m2", Name: "Coins", Online: true, Manifest: "kicker/coin-acceptor", Hardware: "waveshare_rp2040_zero", FWVersion: "0.1.0", Update: "uf2", USBPath: "1-1.3"},
	}}
	// the release, built like CI does
	dir := t.TempDir()
	mod := filepath.Join(dir, "modules", "goal-sensor")
	_ = os.MkdirAll(filepath.Join(mod, ".pio", "build", "zero"), 0o755)
	_ = os.WriteFile(filepath.Join(mod, "platformio.ini"), []byte("[kicker]\nmanifest = kicker/goal-sensor\nname = Goal sensor\nversion = 0.5.0\n[env:zero]\nboard = waveshare_rp2040_zero\n"), 0o644)
	_ = os.WriteFile(filepath.Join(mod, ".pio", "build", "zero", "firmware.uf2"), makeUF2(8, FamilyRP2040), 0o644)
	out := filepath.Join(dir, "dist")
	_ = os.MkdirAll(out, 0o755)
	_, m, err := release.Build{Version: "1.0.0", BaseURL: "http://x", Out: out, Firmware: filepath.Join(dir, "modules"), Date: time.Now()}.Manifest()
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range m.Firmware {
		files[f.URL], _ = os.ReadFile(filepath.Join(out, f.Name))
	}
	w.rel = &fakeReleases{sources: []Source{{Repo: BuiltinRepo, RepoName: "Kicker", Builtin: true, Trusted: true, Manifest: &m}}, files: files}
	s := New(Options{Host: w, Drives: w, Sources: w.rel, Download: w.rel, DataDir: t.TempDir(),
		BootWait: time.Second, BackWait: time.Second, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	return s, w
}

func wait(t *testing.T, s *Service, uid string) Job {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		for _, j := range s.Status(context.Background()).Jobs {
			if j.UID == uid && (j.Step == "done" || j.Step == "failed") {
				return j
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: not finished: %+v", uid, s.Status(context.Background()).Jobs)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestUpdate(t *testing.T) {
	ctx := context.Background()
	s, w := setup(t)
	offers := s.Offers(ctx)
	if len(offers) != 1 || offers[0].UID != "m1" || offers[0].Version != "0.5.0" || s.Count(ctx) != 1 {
		t.Fatalf("offers: %+v", offers)
	}
	if err := s.Update(ctx, []string{"m2"}); !errors.Is(err, ErrNoOffer) {
		t.Errorf("no offer: %v", err)
	}
	busy := true
	s.o.Busy = func() bool { return busy }
	if err := s.Update(ctx, []string{"m1"}); !errors.Is(err, ErrBusy) {
		t.Errorf("during a game: %v", err)
	}
	busy = false
	if err := s.Update(ctx, []string{"m1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(ctx, []string{"m1"}); !errors.Is(err, ErrQueued) && !errors.Is(err, ErrNoOffer) {
		t.Errorf("twice: %v", err)
	}
	j := wait(t, s, "m1")
	if j.Step != "done" || len(w.written) != 1 || j.From != "0.4.0" || j.To != "0.5.0" {
		t.Fatalf("job: %+v written %v", j, w.written)
	}
	if len(s.Offers(ctx)) != 0 {
		t.Error("still offered after the update")
	}
	// the file was kept: a second module of the same kind doesn't download it again
	if _, err := os.Stat(filepath.Join(s.o.DataDir, "firmware", j.File)); err != nil {
		t.Error(err)
	}
}

func TestUpdateFailures(t *testing.T) {
	ctx := context.Background()

	// the boot drive never appears
	s, w := setup(t)
	w.noDrive = true
	_ = s.Update(ctx, []string{"m1"})
	if j := wait(t, s, "m1"); j.Step != "failed" || !strings.Contains(j.Error, "boot drive") {
		t.Errorf("no drive: %+v", j)
	}

	// the module comes back with another version
	s, w = setup(t)
	w.flashVer = "0.4.0"
	_ = s.Update(ctx, []string{"m1"})
	if j := wait(t, s, "m1"); j.Step != "failed" || !strings.Contains(j.Error, "0.4.0") {
		t.Errorf("old version: %+v", j)
	}

	// an RP2350 drive for an RP2040 file: not written, the module stays in its bootloader
	s, w = setup(t)
	w.chip = ChipRP2350
	_ = s.Update(ctx, []string{"m1"})
	j := wait(t, s, "m1")
	if j.Step != "failed" || !strings.Contains(j.Error, "RP2350") || len(w.written) != 0 {
		t.Errorf("wrong chip: %+v", j)
	}
	st := s.Status(ctx)
	if len(st.Drives) != 1 || st.Drives[0].USBPath != "1-1.2" {
		t.Fatalf("the waiting module should be listed: %+v", st.Drives)
	}
	// … and can be flashed with an uploaded file for its chip
	if err := s.FlashDrive(ctx, "sda", "", "own.uf2", makeUF2(2, FamilyRP2350ARMS)); err != nil {
		t.Fatal(err)
	}
	if j := wait(t, s, "drive:sda"); j.Step != "done" || len(w.written) != 1 {
		t.Errorf("flash the drive: %+v", j)
	}
}

func TestUpload(t *testing.T) {
	ctx := context.Background()
	s, w := setup(t)
	if err := s.Upload(ctx, "m2", "x.uf2", []byte("nope")); !errors.Is(err, ErrUF2) {
		t.Errorf("not a uf2: %v", err)
	}
	w.flashVer = "0.1.1-dev"
	if err := s.Upload(ctx, "m2", "coins.uf2", makeUF2(3, FamilyRP2040)); err != nil {
		t.Fatal(err)
	}
	if j := wait(t, s, "m2"); j.Step != "done" || j.File != "coins.uf2" || j.To != "" {
		t.Errorf("upload: %+v", j)
	}
}

// A fake sysfs: a boot drive on USB 1-1.2 and a module's serial port on 1-1.3.
func TestSysfs(t *testing.T) {
	root := t.TempDir()
	old := transport.SysRoot
	transport.SysRoot = root
	t.Cleanup(func() { transport.SysRoot = old })
	mk := func(dir, vid, pid string) string {
		p := filepath.Join(root, "devices/platform/scb/usb1/1-1", dir)
		_ = os.MkdirAll(p, 0o755)
		_ = os.WriteFile(filepath.Join(p, "idVendor"), []byte(vid+"\n"), 0o644)
		_ = os.WriteFile(filepath.Join(p, "idProduct"), []byte(pid+"\n"), 0o644)
		return p
	}
	boot := mk("1-1.2", "2e8a", "0003")
	blk := filepath.Join(boot, "1-1.2:1.0/host0/target0:0:0/0:0:0:0/block/sda")
	_ = os.MkdirAll(blk, 0o755)
	_ = os.MkdirAll(filepath.Join(root, "block"), 0o755)
	_ = os.Symlink(blk, filepath.Join(root, "block", "sda"))
	other := mk("1-1.4", "0781", "5581") // a USB stick: not a boot drive
	_ = os.MkdirAll(filepath.Join(other, "1-1.4:1.0/host1/block/sdb"), 0o755)
	_ = os.Symlink(filepath.Join(other, "1-1.4:1.0/host1/block/sdb"), filepath.Join(root, "block", "sdb"))

	mod := mk("1-1.3", "2e8a", "000a")
	iface := filepath.Join(mod, "1-1.3:1.0")
	_ = os.MkdirAll(iface, 0o755)
	_ = os.MkdirAll(filepath.Join(root, "class/tty/ttyACM0"), 0o755)
	_ = os.Symlink(iface, filepath.Join(root, "class/tty/ttyACM0/device"))

	drives := SysDrives{}.List()
	if len(drives) != 1 || drives[0] != (Drive{Name: "sda", Dev: "/dev/sda", USBPath: "1-1.2", Chip: ChipRP2040}) {
		t.Errorf("drives: %+v", drives)
	}
	if p := transport.USBPath("/dev/ttyACM0"); p != "1-1.3" {
		t.Errorf("usb path: %q", p)
	}
	if p := transport.USBPath("/dev/ttyUSB9"); p != "" {
		t.Errorf("unknown port: %q", p)
	}
}

func TestWriteRaw(t *testing.T) {
	dev := filepath.Join(t.TempDir(), "sda")
	_ = os.WriteFile(dev, nil, 0o600)
	data := makeUF2(100, FamilyRP2040)
	if err := writeRaw(dev, data); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dev); string(got) != string(data) {
		t.Error("written blocks differ")
	}
	_ = os.Chmod(dev, 0o400)
	if os.Getuid() != 0 { // root may write anyway
		if err := writeRaw(dev, data); !errors.Is(err, os.ErrPermission) {
			t.Errorf("read-only: %v", err)
		}
	}
}

// A repository's firmware: offered only by the repository that claims the module first (F1),
// not while its key change waits, and cached in a folder of its own (spec 11 §5).
func TestRepositories(t *testing.T) {
	ctx := context.Background()
	s, w := setup(t)
	uf2 := makeUF2(8, FamilyRP2040)
	sum := sha256.Sum256(uf2)
	fw := func(repo, version string) release.Firmware {
		return release.Firmware{Asset: release.Asset{Name: "coin-" + version + ".uf2", URL: "https://" + repo + "/coin-" + version + ".uf2",
			SHA256: hex.EncodeToString(sum[:]), Size: int64(len(uf2))}, MF: "acme/coin", HW: "waveshare_rp2040_zero",
			FW: "coin", FWVer: version, Upd: "uf2"}
	}
	w.mu.Lock()
	w.mods["m2"].Manifest = "acme/coin" // a third-party module
	w.mu.Unlock()
	acme := &release.Manifest{Version: "0.3.0", Firmware: []release.Firmware{fw("acme", "0.2.0")}}
	other := &release.Manifest{Version: "9.0.0", Firmware: []release.Firmware{fw("other", "9.0.0")}}
	w.rel.mu.Lock()
	w.rel.files["https://acme/coin-0.2.0.uf2"] = uf2
	w.rel.sources = append(w.rel.sources,
		Source{Repo: "a1", RepoName: "Acme", Trusted: true, Manifest: acme},
		Source{Repo: "o1", RepoName: "Other", Trusted: true, Manifest: other})
	w.rel.mu.Unlock()

	offers := map[string]Offer{}
	for _, o := range s.Offers(ctx) {
		offers[o.UID] = o
	}
	if o := offers["m2"]; o.Version != "0.2.0" || o.RepoName != "Acme" || o.Repo != "a1" {
		t.Fatalf("the first repository claiming the module offers it: %+v", offers)
	}
	if o := offers["m1"]; o.RepoName != "Kicker" {
		t.Errorf("kicker's own: %+v", o)
	}
	// a repository can't offer firmware for the kicker project's modules
	if src, ok := owner([]Source{{Repo: "a1", Trusted: true, Manifest: &release.Manifest{Firmware: []release.Firmware{{MF: "kicker/goal-sensor"}}}}}, "kicker/goal-sensor"); ok {
		t.Errorf("kicker/ claimed by %+v", src)
	}
	st := s.Status(ctx)
	repos := map[string]int{}
	for _, f := range st.Files {
		repos[f.RepoName]++
	}
	if repos["Kicker"] != 1 || repos["Acme"] != 1 || repos["Other"] != 1 {
		t.Errorf("files of every trusted repository: %v", repos)
	}

	// updating downloads into the repository's folder and names it in the job
	w.flashVer = "0.2.0"
	if err := s.Update(ctx, []string{"m2"}); err != nil {
		t.Fatal(err)
	}
	if j := wait(t, s, "m2"); j.Step != "done" || j.RepoName != "Acme" {
		t.Fatalf("update: %+v", j)
	}
	if p := w.rel.paths[len(w.rel.paths)-1]; filepath.Base(filepath.Dir(p)) != "a1" {
		t.Errorf("cached in %s", p)
	}

	// a key change: the repository keeps its claim, but nothing is offered or listed from it
	w.rel.mu.Lock()
	w.rel.sources[1].Trusted = false
	acme.Firmware[0] = fw("acme", "0.3.0")
	w.rel.mu.Unlock()
	for _, o := range s.Offers(ctx) {
		if o.UID == "m2" {
			t.Errorf("offered from an untrusted repository: %+v", o)
		}
	}
	if err := s.Update(ctx, []string{"m2"}); !errors.Is(err, ErrNoOffer) {
		t.Errorf("update from an untrusted repository: %v", err)
	}
	for _, f := range s.Status(ctx).Files {
		if f.RepoName == "Acme" {
			t.Error("files of an untrusted repository listed")
		}
	}
}

// macOS: boot drives are mounted volumes; INFO_UF2.TXT names the chip, the file is copied on.
func TestVolumeDrives(t *testing.T) {
	root := t.TempDir()
	mk := func(name, info string) {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if info != "" {
			if err := os.WriteFile(filepath.Join(root, name, "INFO_UF2.TXT"), []byte(info), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	mk("RPI-RP2", "UF2 Bootloader v3.0\nModel: Raspberry Pi RP2\nBoard-ID: RPI-RP2\n")
	mk("RP2350", "UF2 Bootloader v1.0\nModel: Raspberry Pi RP2350\nBoard-ID: RP2350\n")
	mk("Macintosh HD", "")
	got := volumeDrives(root)
	if len(got) != 2 || got[0].Chip != ChipRP2350 || got[1].Chip != ChipRP2040 || got[1].Dev != filepath.Join(root, "RPI-RP2") {
		t.Fatalf("drives: %+v", got)
	}
	if err := copyToVolume(got[1].Dev, []byte("uf2")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "RPI-RP2", "kicker.uf2")); string(b) != "uf2" {
		t.Errorf("copied: %q", b)
	}
}

// Right after the boot drive appears, udev hasn't given it to the kicker group yet: the write is
// tried again until it may (the Pi's first update failed with "mounting /dev/sda1").
func TestRawWriteWaitsForUdev(t *testing.T) {
	tries := 0
	rawWrite = func(dev string, data []byte) error {
		tries++
		if tries < 3 {
			return &fs.PathError{Op: "open", Path: dev, Err: fs.ErrPermission}
		}
		return nil
	}
	defer func() { rawWrite = writeRaw }()
	if err := (SysDrives{}).Write(context.Background(), Drive{Dev: "/dev/sdz"}, UF2{Data: []byte("x")}); err != nil || tries != 3 {
		t.Errorf("err %v after %d tries", err, tries)
	}
}
