package displays

import (
	"context"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/Humbarrt/kicker/server/internal/protocol"
)

// Look is how the displays show things (spec 12 §3.1): one for all displays, and optionally an
// own one for a display (its module card).
type Look struct {
	Font   string   `json:"font"`   // pixel | smooth
	Top    []string `json:"top"`    // what the top line shows, by preference (Slots)
	Bottom []string `json:"bottom"` // the same for the bottom line
	Score  string   `json:"score"`  // both (own first) | own
	Alerts string   `json:"alerts"` // bar | plain
	Names  string   `json:"names"`  // together | turns
	Sep    string   `json:"sep"`    // between two names
	Abbrev string   `json:"abbrev"` // names with more words shortened: always | fit | never
	Frame  string   `json:"frame"`  // the side's colour on colour screens: ring | strip | none
	TurnS  int      `json:"turn_s"` // seconds between things that take turns, 1–10
}

// Slots are what a line can show; none ends the list (an empty line).
var Slots = []string{"msg", "clock", "team", "players", "none"}

// SettingLook is the look of all displays; SettingLookOwn the displays' own looks, by
// "uid/instance".
const (
	SettingLook    = "display_look"
	SettingLookOwn = "display_look_own"
)

// MaxSepLength is the longest separator between two names, in characters.
const MaxSepLength = 5

// DefaultLook is the look of spec 12 §3.1.
func DefaultLook() Look {
	return Look{Font: "pixel", Top: []string{"msg", "clock", "team"}, Bottom: []string{"players"}, Score: "both",
		Alerts: "bar", Names: "together", Sep: " & ", Abbrev: "always", Frame: "ring", TurnS: 3}
}

// Validate checks every field.
func (l Look) Validate() error {
	bad := func(f string, v any) error { return fmt.Errorf("%w: look %s %v", ErrInvalidTexts, f, v) }
	switch {
	case l.Font != "pixel" && l.Font != "smooth":
		return bad("font", l.Font)
	case l.Score != "both" && l.Score != "own":
		return bad("score", l.Score)
	case l.Alerts != "bar" && l.Alerts != "plain":
		return bad("alerts", l.Alerts)
	case l.Names != "together" && l.Names != "turns":
		return bad("names", l.Names)
	case l.Abbrev != "always" && l.Abbrev != "fit" && l.Abbrev != "never":
		return bad("abbrev", l.Abbrev)
	case l.Frame != "ring" && l.Frame != "strip" && l.Frame != "none":
		return bad("frame", l.Frame)
	case utf8.RuneCountInString(l.Sep) > MaxSepLength:
		return bad("sep", l.Sep)
	case l.TurnS < 1 || l.TurnS > 10:
		return bad("turn_s", l.TurnS)
	}
	for _, list := range [][]string{l.Top, l.Bottom} {
		if len(list) == 0 || len(list) > len(Slots) {
			return bad("line", list)
		}
		for _, s := range list {
			if !slices.Contains(Slots, s) {
				return bad("line", s)
			}
		}
	}
	return nil
}

func (l Look) protocol() *protocol.DisplayLook {
	return &protocol.DisplayLook{Font: l.Font, Top: l.Top, Bottom: l.Bottom, Score: l.Score, Alerts: l.Alerts,
		Names: l.Names, Sep: l.Sep, Abbrev: l.Abbrev, Frame: l.Frame, TurnS: l.TurnS}
}

// Look returns the look of all displays.
func (s *Service) Look(ctx context.Context) (Look, error) {
	if err := s.loadLooks(ctx); err != nil {
		return DefaultLook(), err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return *s.look, nil
}

// LookOf returns a display's look and whether it is its own.
func (s *Service) LookOf(ctx context.Context, uid, instance string) (Look, bool, error) {
	if err := s.loadLooks(ctx); err != nil {
		return DefaultLook(), false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if l, ok := s.lookOwn[uid+"/"+instance]; ok {
		return l, true, nil
	}
	return *s.look, false, nil
}

// SetLook stores the look of all displays; they get it right away.
func (s *Service) SetLook(ctx context.Context, l Look) error {
	if err := l.Validate(); err != nil {
		return err
	}
	if err := s.loadLooks(ctx); err != nil {
		return err
	}
	if err := s.opts.Settings.SetSetting(ctx, SettingLook, l); err != nil {
		return err
	}
	s.mu.Lock()
	s.look = &l
	s.mu.Unlock()
	s.Kick()
	return nil
}

// SetLookOf gives a display its own look; nil = the look of all displays again.
func (s *Service) SetLookOf(ctx context.Context, uid, instance string, l *Look) error {
	if l != nil {
		if err := l.Validate(); err != nil {
			return err
		}
	}
	if err := s.loadLooks(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	own := make(map[string]Look, len(s.lookOwn)+1)
	for k, v := range s.lookOwn {
		own[k] = v
	}
	s.mu.Unlock()
	if l == nil {
		delete(own, uid+"/"+instance)
	} else {
		own[uid+"/"+instance] = *l
	}
	if err := s.opts.Settings.SetSetting(ctx, SettingLookOwn, own); err != nil {
		return err
	}
	s.mu.Lock()
	s.lookOwn = own
	s.mu.Unlock()
	s.Kick()
	return nil
}

func (s *Service) loadLooks(ctx context.Context) error {
	s.mu.Lock()
	loaded := s.look != nil
	s.mu.Unlock()
	if loaded {
		return nil
	}
	l := DefaultLook()
	if _, err := s.opts.Settings.GetSetting(ctx, SettingLook, &l); err != nil {
		return err
	}
	if l.Validate() != nil { // an older or broken setting: the default
		l = DefaultLook()
	}
	own := map[string]Look{}
	if _, err := s.opts.Settings.GetSetting(ctx, SettingLookOwn, &own); err != nil {
		return err
	}
	for k, o := range own { // stored before a field existed: its default
		if o.Frame == "" {
			o.Frame = DefaultLook().Frame
		}
		if o.Abbrev == "" {
			o.Abbrev = DefaultLook().Abbrev
		}
		own[k] = o
	}
	s.mu.Lock()
	s.look, s.lookOwn = &l, own
	s.mu.Unlock()
	return nil
}
