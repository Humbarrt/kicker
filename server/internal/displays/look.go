package displays

import (
	"context"
	"fmt"
)

// Look is how the displays show things, for all of them (spec 12 §3.1): which scores.
type Look struct {
	// Score: "both" (own and opponent's) or "own" (only this side's score).
	Score string `json:"score"`
}

// SettingLook is where the look is stored.
const SettingLook = "display_look"

// DefaultLook shows both scores.
func DefaultLook() Look { return Look{Score: "both"} }

// Look returns the displays' look.
func (s *Service) Look(ctx context.Context) (Look, error) {
	s.mu.Lock()
	l := s.look
	s.mu.Unlock()
	if l != nil {
		return *l, nil
	}
	v := DefaultLook()
	if _, err := s.opts.Settings.GetSetting(ctx, SettingLook, &v); err != nil {
		return DefaultLook(), err
	}
	s.mu.Lock()
	s.look = &v
	s.mu.Unlock()
	return v, nil
}

// SetLook stores the look; the displays get it right away.
func (s *Service) SetLook(ctx context.Context, l Look) error {
	if l.Score != "both" && l.Score != "own" {
		return fmt.Errorf("%w: score %q", ErrInvalidTexts, l.Score)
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
