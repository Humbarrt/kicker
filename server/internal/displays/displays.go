// Package displays drives the side displays (spec 12 §3): it turns what the engine says each side
// sees into display@1 commands – config (side names, colors, language, texts), state and
// animations – and keeps every display up to date, also after it reconnects.
package displays

import (
	"context"
	"encoding/json"
	"log/slog"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/Humbarrt/kicker/server/internal/engine"
	"github.com/Humbarrt/kicker/server/internal/modules"
	"github.com/Humbarrt/kicker/server/internal/protocol"
)

// Capability is the catalog capability of a side display.
const Capability = "display"

// Host is what the service needs of the module host.
type Host interface {
	Instances(capability string) []modules.Instance
	Send(ctx context.Context, uid, instance, name string, data any) error
	SetConfig(ctx context.Context, uid, instance string, partial json.RawMessage) error
}

// Settings stores the text overrides.
type Settings interface {
	GetSetting(ctx context.Context, key string, v any) (bool, error)
	SetSetting(ctx context.Context, key string, v any) error
}

// Player is what a display shows of a player.
type Player struct {
	Name  string
	Color string // #rrggbb
	Guest bool   // the built-in guest: shown with the translated name
}

// Side is a side's display name and color (D17); an empty name is the translated default.
type Side struct {
	Name  string
	Color string
}

// Options configure the service.
type Options struct {
	Host     Host
	Settings Settings
	// Player looks a player up; ok is false for an unknown id.
	Player func(ctx context.Context, id int64) (p Player, ok bool)
	// Sides are the table's side names and colors (home, away).
	Sides func() (home, away Side)
	// Language is the kicker's language.
	Language func() string
	Logger   *slog.Logger
	Now      func() time.Time
	// Timeout for one command (the session retries within it). Default 3 s.
	Timeout time.Duration
}

// Service keeps the displays up to date. Create with New, then Run.
type Service struct {
	opts Options
	log  *slog.Logger
	kick chan struct{}

	mu    sync.Mutex
	views [2]engine.DisplayView // home, away
	on    bool                  // the table is awake: states are sent
	texts Overrides             // nil until loaded
	inst  map[string]*display   // by uid/instance
}

// display is what one display instance was sent.
type display struct {
	uid, instance string
	side          engine.Side
	gen           uint64 // the module's generation the state was sent in
	sent          *engine.DisplayView
	anim          string // waiting to be sent
	busy          bool   // a worker is sending
	failedAt      time.Time
}

// New creates the service.
func New(opts Options) *Service {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Timeout == 0 {
		opts.Timeout = 3 * time.Second
	}
	if opts.Language == nil {
		opts.Language = func() string { return "en" }
	}
	return &Service{opts: opts, log: opts.Logger.With("component", "displays"), kick: make(chan struct{}, 1),
		inst: map[string]*display{}}
}

// SetViews is what each side's displays show now; on is false while the table sleeps. Called by
// the table after every change: it never blocks.
func (s *Service) SetViews(home, away engine.DisplayView, on bool) {
	s.mu.Lock()
	s.views, s.on = [2]engine.DisplayView{home, away}, on
	s.mu.Unlock()
	s.Kick()
}

// Animate plays an animation on a side's displays (an engine.Animate effect). A display that is
// still busy gets the newest animation only: a new one replaces the running one anyway.
func (s *Service) Animate(a engine.Animate) {
	s.mu.Lock()
	for _, d := range s.inst {
		if d.side == a.Side {
			d.anim = a.Name
		}
	}
	s.mu.Unlock()
	s.Kick()
}

// Kick makes the service check every display: after module changes, settings changes, …
func (s *Service) Kick() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// Run keeps the displays up to date until ctx ends.
func (s *Service) Run(ctx context.Context) {
	retry := time.NewTicker(5 * time.Second) // failed displays are tried again
	defer retry.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.kick:
		case <-retry.C:
		}
		s.reconcile(ctx)
	}
}

// job is what a worker sends to one display, in this order.
type job struct {
	config json.RawMessage // nil = unchanged
	anim   string
	state  *engine.DisplayView // nil = unchanged
	gen    uint64
}

func (s *Service) reconcile(ctx context.Context) {
	lang := s.opts.Language()
	o, err := s.overrides(ctx)
	if err != nil {
		s.log.Error("loading the display texts", "err", err)
	}
	home, away := s.sides(lang)
	now := s.opts.Now()

	seen := map[string]bool{}
	for _, in := range s.opts.Host.Instances(Capability) {
		side := engine.Side(in.Role)
		if !in.Adopted || !side.Valid() {
			continue
		}
		key := in.UID + "/" + in.Instance
		seen[key] = true
		team, opp := home, away
		if side == engine.Away {
			team, opp = away, home
		}
		want := protocol.DisplayConfig{Team: &team, Opp: &opp, Lang: lang, Txt: texts(lang, o)}
		var have protocol.DisplayConfig
		_ = json.Unmarshal(in.Config, &have)

		s.mu.Lock()
		d := s.inst[key]
		if d == nil {
			d = &display{uid: in.UID, instance: in.Instance}
			s.inst[key] = d
		}
		if d.side != side || d.gen != in.Gen {
			d.side, d.gen, d.sent = side, in.Gen, nil // a new role or a new connection: send all again
		}
		if d.busy || (!d.failedAt.IsZero() && now.Sub(d.failedAt) < 4*time.Second) {
			s.mu.Unlock()
			continue
		}
		var j job
		if !reflect.DeepEqual(have, want) {
			j.config, _ = json.Marshal(want)
		}
		if d.anim != "" {
			j.anim, d.anim = anim(d.anim, in.Params), ""
		}
		v := s.views[0]
		if side == engine.Away {
			v = s.views[1]
		}
		if s.on && (d.sent == nil || !d.sent.Equal(v)) {
			j.state = &v
		}
		if !s.on {
			j.anim = "" // asleep: nothing to animate
		}
		j.gen = d.gen
		if j.config == nil && j.anim == "" && j.state == nil {
			s.mu.Unlock()
			continue
		}
		d.busy = true
		s.mu.Unlock()
		go s.work(ctx, key, d, j)
	}
	s.mu.Lock()
	for key, d := range s.inst {
		if !seen[key] && !d.busy {
			delete(s.inst, key) // offline or released: everything is sent again when it's back
		}
	}
	s.mu.Unlock()
}

// work sends one display its job: config first (the texts the state refers to), then the
// animation, then the state – a display applies a state that arrives during an animation when
// the animation ends (spec 12 §4.3).
func (s *Service) work(ctx context.Context, key string, d *display, j job) {
	ok := true
	if j.config != nil {
		cctx, cancel := context.WithTimeout(ctx, s.opts.Timeout)
		if err := s.opts.Host.SetConfig(cctx, d.uid, d.instance, j.config); err != nil {
			s.log.Warn("display config", "display", key, "err", err)
			ok = false
		}
		cancel()
	}
	if ok && j.anim != "" {
		cctx, cancel := context.WithTimeout(ctx, s.opts.Timeout)
		if err := s.opts.Host.Send(cctx, d.uid, d.instance, "anim", protocol.DisplayAnim{Name: j.anim}); err != nil {
			s.log.Warn("display animation", "display", key, "anim", j.anim, "err", err)
		}
		cancel()
	}
	if ok && j.state != nil {
		cctx, cancel := context.WithTimeout(ctx, s.opts.Timeout)
		if err := s.opts.Host.Send(cctx, d.uid, d.instance, "state", s.state(ctx, *j.state)); err != nil {
			s.log.Warn("display state", "display", key, "err", err)
			ok = false
		}
		cancel()
	}
	s.mu.Lock()
	d.busy = false
	if ok {
		d.failedAt = time.Time{}
		if j.state != nil && d.gen == j.gen {
			v := *j.state
			d.sent = &v
		}
	} else {
		d.failedAt = s.opts.Now()
	}
	s.mu.Unlock()
	s.Kick() // something may have changed meanwhile
}

// anim is the animation to send to a display with these params: a missing shutout animation
// becomes win/lose; one it doesn't have at all is dropped ("").
func anim(name string, params any) string {
	p, ok := params.(*protocol.DisplayParams)
	if !ok {
		return ""
	}
	if slices.Contains(p.Anims, name) {
		return name
	}
	fallback := map[string]string{engine.AnimShutoutWin: engine.AnimWin, engine.AnimShutoutLose: engine.AnimLose}[name]
	if fallback != "" && slices.Contains(p.Anims, fallback) {
		return fallback
	}
	return ""
}

func (s *Service) sides(lang string) (home, away protocol.TeamInfo) {
	h, a := Side{}, Side{}
	if s.opts.Sides != nil {
		h, a = s.opts.Sides()
	}
	if h.Name == "" {
		h.Name = word(lang, "home")
	}
	if a.Name == "" {
		a.Name = word(lang, "away")
	}
	return protocol.TeamInfo{Name: h.Name, Col: h.Color}, protocol.TeamInfo{Name: a.Name, Col: a.Color}
}

// unknownColor is an unknown coin's player.
const unknownColor = "#808080"

// state is the display@1 state command for a view.
func (s *Service) state(ctx context.Context, v engine.DisplayView) protocol.DisplayState {
	lang := s.opts.Language()
	st := protocol.DisplayState{Ph: v.Phase, S: v.Score, Pl: []protocol.DisplayPlayer{}, Msg: v.Msg}
	for _, dp := range v.Players {
		pl := protocol.DisplayPlayer{N: word(lang, "unknown"), Col: unknownColor}
		if dp.PlayerID != 0 && s.opts.Player != nil {
			if p, ok := s.opts.Player(ctx, dp.PlayerID); ok {
				pl.N, pl.Col = p.Name, p.Color
				if p.Guest {
					pl.N = word(lang, "guest")
				}
			}
		}
		st.Pl = append(st.Pl, pl)
	}
	if c := v.Clock; c != nil {
		st.Clk = &protocol.DisplayClock{LeftMS: c.LeftAt(s.opts.Now()).Milliseconds(), Run: c.Running}
	}
	return st
}
