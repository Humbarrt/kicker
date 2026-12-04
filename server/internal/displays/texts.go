package displays

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// The texts of the side displays (spec 01 §10, spec 12 §3.2): the server's translations, which
// admins can override per language.

// TextKeys are the display@1 txt keys, in the order the settings page lists them.
var TextKeys = []string{"waiting", "kickoff_in", "return_ball", "unknown_coin", "golden_goal", "paused",
	"winner", "draw", "comeback", "no_server", "sleeping"}

// Languages the server has display texts for (the kicker's languages).
var Languages = []string{"en", "de"}

// defaults are the translations: the txt keys plus a few names the server uses itself (the
// default side names, the guest player, an unknown coin's player).
var defaults = map[string]map[string]string{
	"en": {
		"waiting": "Waiting for players", "kickoff_in": "Kickoff in", "return_ball": "Put the ball in a goal",
		"unknown_coin": "Unknown coin", "golden_goal": "Golden goal", "paused": "Paused", "winner": "Winner",
		"draw": "Draw", "comeback": "Comeback!", "no_server": "No server", "sleeping": "Sleeping",
		"home": "Home", "away": "Away", "guest": "Guest", "unknown": "?",
	},
	"de": {
		"waiting": "Warte auf Spieler", "kickoff_in": "Anstoß in", "return_ball": "Ball ins Tor legen",
		"unknown_coin": "Unbekannte Münze", "golden_goal": "Golden Goal", "paused": "Pause", "winner": "Sieger",
		"draw": "Unentschieden", "comeback": "Aufholjagd!", "no_server": "Kein Server", "sleeping": "Schläft",
		"home": "Heim", "away": "Gast", "guest": "Gast", "unknown": "?",
	},
}

// SettingTexts is where the overrides are stored: language → key → text.
const SettingTexts = "display_texts"

// MaxTextLength is the longest override, in characters. What fits a display is shown in the
// settings (spec 12 §5: measured by the display core); this only keeps it sane.
const MaxTextLength = 40

// ErrInvalidTexts: an unknown language or key, a text too long, an unknown look.
var ErrInvalidTexts = errors.New("invalid display settings")

// Overrides are admins' texts: language → key → text.
type Overrides map[string]map[string]string

// TextsView is what the settings page shows.
type TextsView struct {
	Languages []string                     `json:"languages"`
	Keys      []string                     `json:"keys"`
	Defaults  map[string]map[string]string `json:"defaults"`  // language → key → translation
	Overrides Overrides                    `json:"overrides"` // language → key → text
	MaxLength int                          `json:"max_length"`
}

func lang(l string) string {
	if _, ok := defaults[l]; ok {
		return l
	}
	return "en"
}

// word is one of the server's own names in a language ("home", "guest", …).
func word(l, key string) string { return defaults[lang(l)][key] }

// texts are the txt config of a language: the translations with the overrides applied.
func texts(l string, o Overrides) map[string]string {
	l = lang(l)
	out := make(map[string]string, len(TextKeys))
	for _, k := range TextKeys {
		out[k] = defaults[l][k]
		if v := o[l][k]; v != "" {
			out[k] = v
		}
	}
	return out
}

// Texts returns the translations and the overrides.
func (s *Service) Texts(ctx context.Context) (TextsView, error) {
	o, err := s.overrides(ctx)
	if err != nil {
		return TextsView{}, err
	}
	v := TextsView{Languages: Languages, Keys: TextKeys, Defaults: map[string]map[string]string{}, Overrides: o,
		MaxLength: MaxTextLength}
	for _, l := range Languages {
		v.Defaults[l] = texts(l, nil)
	}
	return v, nil
}

// SetTexts replaces the overrides; empty texts are dropped (the translation applies again). The
// displays get the new texts right away.
func (s *Service) SetTexts(ctx context.Context, o Overrides) error {
	clean := Overrides{}
	for l, m := range o {
		if !slices.Contains(Languages, l) {
			return fmt.Errorf("%w: language %q", ErrInvalidTexts, l)
		}
		for k, v := range m {
			if !slices.Contains(TextKeys, k) {
				return fmt.Errorf("%w: key %q", ErrInvalidTexts, k)
			}
			v = strings.Join(strings.Fields(v), " ")
			if utf8.RuneCountInString(v) > MaxTextLength {
				return fmt.Errorf("%w: %q is longer than %d characters", ErrInvalidTexts, k, MaxTextLength)
			}
			if v == "" || v == defaults[l][k] {
				continue
			}
			if clean[l] == nil {
				clean[l] = map[string]string{}
			}
			clean[l][k] = v
		}
	}
	if err := s.opts.Settings.SetSetting(ctx, SettingTexts, clean); err != nil {
		return err
	}
	s.mu.Lock()
	s.texts = clean
	s.mu.Unlock()
	s.Kick()
	return nil
}

func (s *Service) overrides(ctx context.Context) (Overrides, error) {
	s.mu.Lock()
	o := s.texts
	s.mu.Unlock()
	if o != nil {
		return o, nil
	}
	o = Overrides{}
	if _, err := s.opts.Settings.GetSetting(ctx, SettingTexts, &o); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.texts = o
	s.mu.Unlock()
	return o, nil
}
