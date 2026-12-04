package displays

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Humbarrt/kicker/server/internal/engine"
	"github.com/Humbarrt/kicker/server/internal/modules"
	"github.com/Humbarrt/kicker/server/internal/protocol"
)

type fakeHost struct {
	mu    sync.Mutex
	inst  []modules.Instance
	log   []string // "uid cmd detail"
	fail  bool
	confs map[string]json.RawMessage
}

func (h *fakeHost) Instances(string) []modules.Instance {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]modules.Instance, len(h.inst))
	for i, in := range h.inst {
		in.Config = h.confs[in.UID]
		out[i] = in
	}
	return out
}

func (h *fakeHost) Send(_ context.Context, uid, _, name string, data any) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.fail {
		return errors.New("unplugged")
	}
	b, _ := json.Marshal(data)
	h.log = append(h.log, uid+" "+name+" "+string(b))
	return nil
}

func (h *fakeHost) SetConfig(_ context.Context, uid, _ string, partial json.RawMessage) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.fail {
		return errors.New("unplugged")
	}
	h.confs[uid] = partial
	h.log = append(h.log, uid+" cfg "+string(partial))
	return nil
}

// take returns the commands sent since the last call.
func (h *fakeHost) take() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := h.log
	h.log = nil
	return out
}

func (h *fakeHost) setGen(uid string, gen uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range h.inst {
		if h.inst[i].UID == uid {
			h.inst[i].Gen = gen
		}
	}
}

type memSettings map[string]json.RawMessage

func (m memSettings) GetSetting(_ context.Context, key string, v any) (bool, error) {
	raw, ok := m[key]
	if !ok {
		return false, nil
	}
	return true, json.Unmarshal(raw, v)
}

func (m memSettings) SetSetting(_ context.Context, key string, v any) error {
	raw, err := json.Marshal(v)
	m[key] = raw
	return err
}

func screen(uid, role string, anims ...string) modules.Instance {
	return modules.Instance{UID: uid, Instance: "screen", Role: role, Adopted: true, Gen: 1,
		Params: &protocol.DisplayParams{W: 128, H: 64, Shape: "rect", Px: "mono", Anims: anims}}
}

type rig struct {
	*Service
	host *fakeHost
	now  time.Time
}

func newRig(t *testing.T, insts ...modules.Instance) *rig {
	h := &fakeHost{inst: insts, confs: map[string]json.RawMessage{}}
	r := &rig{host: h, now: time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)}
	r.Service = New(Options{Host: h, Settings: memSettings{},
		Player: func(_ context.Context, id int64) (Player, bool) {
			switch id {
			case 7:
				return Player{Name: "Anna", Color: "#e4572e"}, true
			case 1:
				return Player{Name: "Guest", Color: "#999999", Guest: true}, true
			}
			return Player{}, false
		},
		Sides:    func() (Side, Side) { return Side{Name: "Red", Color: "#c0392b"}, Side{Color: "#2980b9"} },
		Language: func() string { return "de" },
		Now:      func() time.Time { return r.now },
	})
	return r
}

// settle runs the service until it has nothing more to send.
func (r *rig) settle(t *testing.T) []string {
	t.Helper()
	ctx := context.Background()
	var out []string
	for i := 0; i < 50; i++ {
		r.reconcile(ctx)
		time.Sleep(5 * time.Millisecond) // workers
		got := r.host.take()
		r.mu.Lock()
		busy := false
		for _, d := range r.inst {
			busy = busy || d.busy
		}
		r.mu.Unlock()
		if len(got) == 0 && !busy {
			return out
		}
		out = append(out, got...)
	}
	t.Fatal("never settles")
	return nil
}

func has(cmds []string, sub string) bool {
	for _, c := range cmds {
		if strings.Contains(c, sub) {
			return true
		}
	}
	return false
}

func TestConfigStateAndAnimations(t *testing.T) {
	r := newRig(t, screen("d-home", "home", "goal_for", "goal_against", "win", "lose"), screen("d-away", "away"))
	playing := engine.DisplayView{Phase: engine.DisplayPlaying, Score: [2]int{1, 0},
		Players: []engine.DisplayPlayer{{PlayerID: 7}, {PlayerID: 1}}}
	r.SetViews(playing, engine.DisplayView{Phase: engine.DisplayPlaying, Score: [2]int{0, 1},
		Players: []engine.DisplayPlayer{{CoinUID: "04AA"}}}, true)
	got := r.settle(t)

	// config first: side names (the translated default for away), colors, language, texts
	var cfg protocol.DisplayConfig
	for _, c := range got {
		if rest, ok := strings.CutPrefix(c, "d-home cfg "); ok {
			_ = json.Unmarshal([]byte(rest), &cfg)
		}
	}
	if cfg.Team == nil || cfg.Team.Name != "Red" || cfg.Opp.Name != "Gast" || cfg.Lang != "de" || cfg.Txt["waiting"] != "Warte auf Spieler" {
		t.Fatalf("config: %+v", cfg)
	}
	if !has(got, `d-home state {"ph":"playing","s":[1,0],"pl":[{"n":"Anna","col":"#e4572e","img":null},{"n":"Gast"`) {
		t.Errorf("home state: %v", got)
	}
	if !has(got, `d-away state {"ph":"playing","s":[0,1],"pl":[{"n":"?","col":"#808080","img":null}]`) {
		t.Errorf("away state with an unknown coin: %v", got)
	}

	// nothing changed: nothing is sent again
	r.SetViews(playing, engine.DisplayView{Phase: engine.DisplayPlaying, Score: [2]int{0, 1},
		Players: []engine.DisplayPlayer{{CoinUID: "04AA"}}}, true)
	if got := r.settle(t); len(got) != 0 {
		t.Errorf("unchanged views sent again: %v", got)
	}

	// animations: the shutout falls back to win, a display without animations gets none
	r.Animate(engine.Animate{Side: engine.Home, Name: engine.AnimShutoutWin})
	r.Animate(engine.Animate{Side: engine.Away, Name: engine.AnimShutoutLose})
	if got := r.settle(t); len(got) != 1 || got[0] != `d-home anim {"name":"win"}` {
		t.Errorf("animations: %v", got)
	}

	// a reconnect (new generation): the state again, the config is the host's job (stored)
	r.host.setGen("d-home", 2)
	if got := r.settle(t); len(got) != 1 || !strings.HasPrefix(got[0], "d-home state") {
		t.Errorf("after a reconnect: %v", got)
	}

	// asleep: no states, no animations
	r.Animate(engine.Animate{Side: engine.Home, Name: engine.AnimGoalFor})
	r.SetViews(engine.DisplayView{}, engine.DisplayView{}, false)
	if got := r.settle(t); len(got) != 0 {
		t.Errorf("asleep: %v", got)
	}
}

func TestClockAndFailures(t *testing.T) {
	r := newRig(t, screen("d", "home"))
	ends := r.now.Add(90 * time.Second)
	v := engine.DisplayView{Phase: engine.DisplayPlaying, Clock: &engine.DisplayClock{Running: true, EndsAt: ends}}
	r.host.mu.Lock()
	r.host.fail = true
	r.host.mu.Unlock()
	r.SetViews(v, v, true)
	if got := r.settle(t); len(got) != 0 {
		t.Fatalf("sent while unplugged: %v", got)
	}
	r.host.mu.Lock()
	r.host.fail = false
	r.host.mu.Unlock()
	r.now = r.now.Add(5 * time.Second) // tried again after the pause
	got := r.settle(t)
	if !has(got, `"clk":{"left_ms":85000,"run":true}`) {
		t.Errorf("the clock is sent with the time left now: %v", got)
	}
}

func TestTexts(t *testing.T) {
	r := newRig(t, screen("d", "home"))
	ctx := context.Background()
	r.settle(t)
	if err := r.SetTexts(ctx, Overrides{"de": {"waiting": "  Wer  traut sich? ", "paused": "Pause"}}); err != nil {
		t.Fatal(err)
	}
	v, _ := r.Texts(ctx)
	if v.Overrides["de"]["waiting"] != "Wer traut sich?" || v.Overrides["de"]["paused"] != "" {
		t.Errorf("cleaned (spaces, same as the translation): %v", v.Overrides)
	}
	got := r.settle(t)
	if !has(got, `"waiting":"Wer traut sich?"`) {
		t.Errorf("the displays get the new texts: %v", got)
	}
	for _, bad := range []Overrides{{"fr": {"waiting": "x"}}, {"de": {"nope": "x"}}, {"de": {"draw": strings.Repeat("x", 41)}}} {
		if err := r.SetTexts(ctx, bad); !errors.Is(err, ErrInvalidTexts) {
			t.Errorf("%v: %v", bad, err)
		}
	}
	// the look: the default, then one for all displays, then an own one for one display
	if l, _ := r.Look(ctx); l.Score != "both" || l.Sep != " & " || len(l.Top) != 3 {
		t.Errorf("default look: %+v", l)
	}
	l := DefaultLook()
	l.Score, l.Sep, l.Top = "own", " • ", []string{"players", "none"}
	if err := r.SetLook(ctx, l); err != nil {
		t.Fatal(err)
	}
	if got := r.settle(t); !has(got, `"score":"own"`) || !has(got, `"sep":" • "`) || !has(got, `"top":["players","none"]`) {
		t.Errorf("the displays get the look: %v", got)
	}
	own := DefaultLook()
	own.Font = "smooth"
	if err := r.SetLookOf(ctx, "d", "screen", &own); err != nil {
		t.Fatal(err)
	}
	if got, isOwn, _ := r.LookOf(ctx, "d", "screen"); !isOwn || got.Font != "smooth" {
		t.Errorf("own look: %+v %v", got, isOwn)
	}
	if got, isOwn, _ := r.LookOf(ctx, "e", "screen"); isOwn || got.Score != "own" {
		t.Errorf("the other display keeps the look of all: %+v %v", got, isOwn)
	}
	if got := r.settle(t); !has(got, `"font":"smooth"`) {
		t.Errorf("the display gets its own look: %v", got)
	}
	if err := r.SetLookOf(ctx, "d", "screen", nil); err != nil {
		t.Fatal(err)
	}
	if _, isOwn, _ := r.LookOf(ctx, "d", "screen"); isOwn {
		t.Error("own look not removed")
	}
	for _, f := range []func(*Look){
		func(l *Look) { l.Score = "theirs" }, func(l *Look) { l.Font = "comic" }, func(l *Look) { l.Sep = "------" },
		func(l *Look) { l.TurnS = 0 }, func(l *Look) { l.Frame = "rainbow" }, func(l *Look) { l.Abbrev = "sometimes" }, func(l *Look) { l.Top = nil }, func(l *Look) { l.Bottom = []string{"ads"} },
	} {
		bad := DefaultLook()
		f(&bad)
		if err := r.SetLook(ctx, bad); !errors.Is(err, ErrInvalidTexts) {
			t.Errorf("%+v: %v", bad, err)
		}
		if err := r.SetLookOf(ctx, "d", "screen", &bad); !errors.Is(err, ErrInvalidTexts) {
			t.Errorf("own %+v: %v", bad, err)
		}
	}
	if err := r.SetTexts(ctx, Overrides{}); err != nil {
		t.Fatal(err)
	}
	if got := r.settle(t); !has(got, `"waiting":"Warte auf Spieler"`) {
		t.Errorf("back to the translation: %v", got)
	}
}

// Both sides play the same variant of a shared animation: the pick goes along, and falling asleep
// / waking up sends the same pick to every display.
func TestSamePick(t *testing.T) {
	all := []string{"kickoff", "sleep", "wake"}
	r := newRig(t, screen("d1", "home", all...), screen("d2", "away", all...))
	r.SetViews(engine.DisplayView{}, engine.DisplayView{}, true)
	r.settle(t)
	r.Animate(engine.Animate{Side: engine.Home, Name: engine.AnimKickoff, Pick: 7})
	r.Animate(engine.Animate{Side: engine.Away, Name: engine.AnimKickoff, Pick: 7})
	got := r.settle(t)
	if !has(got, `d1 anim {"name":"kickoff","pick":7}`) || !has(got, `d2 anim {"name":"kickoff","pick":7}`) {
		t.Errorf("kickoff: %v", got)
	}
	r.SetViews(engine.DisplayView{}, engine.DisplayView{}, false)
	got = r.settle(t)
	if !has(got, `d1 anim {"name":"sleep","pick":1}`) || !has(got, `d2 anim {"name":"sleep","pick":1}`) {
		t.Errorf("sleep: %v", got)
	}
	r.SetViews(engine.DisplayView{}, engine.DisplayView{}, true)
	got = r.settle(t)
	if !has(got, `d1 anim {"name":"wake","pick":2}`) || !has(got, `d2 anim {"name":"wake","pick":2}`) {
		t.Errorf("wake: %v", got)
	}
}
