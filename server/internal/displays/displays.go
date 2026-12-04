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
	Name   string
	Color  string // #rrggbb
	Guest  bool   // the built-in guest: shown with the translated name
	Avatar string // the profile picture's hash, "" = none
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
	// Picture reads a stored profile picture (JPEG or PNG) by its hash; nil = no pictures.
	Picture func(avatar string) ([]byte, error)
	Logger  *slog.Logger
	Now     func() time.Time
	// Timeout for one command (the session retries within it). Default 3 s.
	Timeout time.Duration
}

// Service keeps the displays up to date. Create with New, then Run.
type Service struct {
	opts Options
	log  *slog.Logger
	kick chan struct{}

	mu      sync.Mutex
	views   [2]engine.DisplayView // home, away
	on      bool                  // the table is awake: states are sent
	started bool                  // SetViews was called (the first call is no wake-up)
	sleeps  uint32                // sleep / wake pick, counted up
	texts   Overrides             // nil until loaded
	look    *Look                 // nil until loaded
	lookOwn map[string]Look       // displays with an own look, by uid/instance
	inst    map[string]*display   // by uid/instance
	pics    *pictures
}

// display is what one display instance was sent.
type display struct {
	uid, instance string
	side          engine.Side
	gen           uint64 // the module's generation the state was sent in
	sent          *engine.DisplayView
	params        *protocol.DisplayParams
	anim          string   // waiting to be sent
	pick          uint32   // its variant (engine.Animate.Pick)
	missing       []string // pictures the display asked for (img_missing)
	busy          bool     // a worker is sending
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
		inst: map[string]*display{}, pics: newPictures(opts.Picture)}
}

// SetViews is what each side's displays show now; on is false while the table sleeps. Called by
// the table after every change: it never blocks.
func (s *Service) SetViews(home, away engine.DisplayView, on bool) {
	s.mu.Lock()
	if on != s.on && s.started {
		// falling asleep / waking up: the displays play sleep / wake themselves (the module's
		// sleep and wake); this tells them which variant, the same on every display
		s.sleeps++
		for _, d := range s.inst {
			d.anim, d.pick = map[bool]string{false: engine.AnimSleep, true: engine.AnimWake}[on], s.sleeps
		}
	}
	s.views, s.on, s.started = [2]engine.DisplayView{home, away}, on, true
	s.mu.Unlock()
	s.Kick()
}

// Animate plays an animation on a side's displays (an engine.Animate effect). A display that is
// still busy gets the newest animation only: a new one replaces the running one anyway.
func (s *Service) Animate(a engine.Animate) {
	s.mu.Lock()
	for _, d := range s.inst {
		if d.side == a.Side {
			d.anim, d.pick = a.Name, a.Pick
		}
	}
	s.mu.Unlock()
	s.Kick()
}

// ImageMissing is a display's img_missing: it gets the picture in pieces (spec 01 §10).
func (s *Service) ImageMissing(uid, instance, hash string) {
	s.mu.Lock()
	if d := s.inst[uid+"/"+instance]; d != nil && !slices.Contains(d.missing, hash) {
		d.missing = append(d.missing, hash)
	}
	s.mu.Unlock()
	s.Kick()
}

// Refresh sends every display its state again: a player's name, color or picture changed.
func (s *Service) Refresh() {
	s.mu.Lock()
	for _, d := range s.inst {
		d.sent = nil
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
	pick   uint32
	state  *engine.DisplayView // nil = unchanged
	images []string            // pictures to send in pieces
	params *protocol.DisplayParams
	gen    uint64
}

func (s *Service) reconcile(ctx context.Context) {
	lang := s.opts.Language()
	o, err := s.overrides(ctx)
	if err != nil {
		s.log.Error("loading the display texts", "err", err)
	}
	home, away := s.sides(lang)
	if err := s.loadLooks(ctx); err != nil {
		s.log.Error("loading the display looks", "err", err)
	}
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
		look, _, _ := s.LookOf(ctx, in.UID, in.Instance)
		want := protocol.DisplayConfig{Team: &team, Opp: &opp, Lang: lang, Txt: texts(lang, o), Look: look.protocol()}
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
		d.params, _ = in.Params.(*protocol.DisplayParams)
		if d.busy || (!d.failedAt.IsZero() && now.Sub(d.failedAt) < 4*time.Second) {
			s.mu.Unlock()
			continue
		}
		var j job
		if !reflect.DeepEqual(have, want) {
			j.config, _ = json.Marshal(want)
		}
		if d.anim != "" {
			j.anim, j.pick, d.anim = anim(d.anim, in.Params), d.pick, ""
		}
		v := s.views[0]
		if side == engine.Away {
			v = s.views[1]
		}
		if s.on && (d.sent == nil || !d.sent.Equal(v)) {
			j.state = &v
		}
		if !s.on && j.anim != engine.AnimSleep {
			j.anim = "" // asleep: nothing to animate but falling asleep
		}
		j.gen, j.params = d.gen, d.params
		j.images, d.missing = d.missing, nil
		if j.config == nil && j.anim == "" && j.state == nil && len(j.images) == 0 {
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
		if err := s.opts.Host.Send(cctx, d.uid, d.instance, "anim", protocol.DisplayAnim{Name: j.anim, Pick: j.pick}); err != nil {
			s.log.Warn("display animation", "display", key, "anim", j.anim, "err", err)
		}
		cancel()
	}
	if ok && j.state != nil {
		cctx, cancel := context.WithTimeout(ctx, s.opts.Timeout)
		if err := s.opts.Host.Send(cctx, d.uid, d.instance, "state", s.state(ctx, *j.state, j.params)); err != nil {
			s.log.Warn("display state", "display", key, "err", err)
			ok = false
		}
		cancel()
	}
	for _, h := range j.images {
		if ok {
			ok = s.sendPicture(ctx, key, d, h)
		}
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
	fallback := map[string]string{engine.AnimShutoutWin: engine.AnimWin, engine.AnimShutoutLose: engine.AnimLose,
		engine.AnimComeback: engine.AnimGoalFor}[name]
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

// sendPicture sends a picture in pieces; false if the display couldn't take it (tried again with
// its next img_missing). A picture no longer cached is skipped: the display asks again after the
// next state, which converts it again.
func (s *Service) sendPicture(ctx context.Context, key string, d *display, hash string) bool {
	data := s.pics.data(hash)
	if data == nil {
		s.log.Info("a display asked for a picture that isn't cached", "display", key, "picture", hash)
		return true
	}
	pieces, end := Pieces(hash, data)
	send := func(name string, v any) bool {
		cctx, cancel := context.WithTimeout(ctx, s.opts.Timeout)
		defer cancel()
		if err := s.opts.Host.Send(cctx, d.uid, d.instance, name, v); err != nil {
			s.log.Warn("display picture", "display", key, "picture", hash, "err", err)
			return false
		}
		return true
	}
	for _, p := range pieces {
		if !send("img", p) {
			return false
		}
	}
	return send("img_end", end)
}

// wantsPictures: a color display that asked for pictures.
func wantsPictures(p *protocol.DisplayParams) bool {
	return p != nil && p.Img > 0 && p.Px != "mono"
}

// state is the display@1 state command for a view.
func (s *Service) state(ctx context.Context, v engine.DisplayView, params *protocol.DisplayParams) protocol.DisplayState {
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
				if p.Avatar != "" && wantsPictures(params) {
					if h, err := s.pics.get(ctx, p.Avatar, params.Img); err == nil {
						pl.Img = &h
					} else {
						s.log.Warn("converting a picture for the displays", "player", dp.PlayerID, "err", err)
					}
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
