// Package wiring knows the generic firmware's boards and components (spec 11 §6) and checks a
// wiring by the same rules as the firmware, so the server can refuse a wrong one before a module
// does (and the virtual generic module behaves like a real one).
//
// The tables come from firmware/boards.json and firmware/components.json: `go generate ./...`
// writes them into spec_gen.go here and into the firmware library (kicker/Generated.h).
package wiring

//go:generate go run ./gen

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/Humbarrt/kicker/server/internal/jsonschema"
	"github.com/Humbarrt/kicker/server/internal/protocol"
	"github.com/Humbarrt/kicker/server/internal/release"
)

// Generic is the generic firmware: its manifest id and firmware name.
const (
	GenericManifest = "kicker/generic"
	GenericFirmware = "kicker-generic"
)

// Error is a wiring that doesn't fit, with the nack code a module would answer.
type Error struct {
	Code protocol.NackCode
	Msg  string
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Msg }

func fail(code protocol.NackCode, format string, a ...any) *Error {
	return &Error{Code: code, Msg: fmt.Sprintf(format, a...)}
}

var instanceName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,15}$`)

// MaxEntries is how many components one module can be wired with.
const MaxEntries = protocol.MaxCapabilities

// Check checks a wiring against components (those of firmware fw) and a board, like the firmware
// does (Wiring::check). It returns nil or an *Error.
func Check(w protocol.WiringData, components []release.Component, fw string, board release.Board) error {
	if len(w.C) > MaxEntries {
		return fail(protocol.NackTooMany, "%d components, at most %d", len(w.C), MaxEntries)
	}
	byType := map[string]release.Component{}
	for _, c := range components {
		if c.FW == fw {
			byType[c.Type] = c
		}
	}
	pins := map[int]release.BoardPin{}
	for _, p := range board.Pins {
		pins[p.GPIO] = p
	}
	used := map[int]bool{}
	names := map[string]bool{}
	for _, e := range w.C {
		c, ok := byType[e.Type]
		if !ok {
			return fail(protocol.NackUnknownComponent, "%s", e.Type)
		}
		if !instanceName.MatchString(e.I) {
			return fail(protocol.NackBadArgs, "%s: instance names are a-z, 0-9 and _, start with a letter, at most 16 long", e.I)
		}
		if names[e.I] {
			return fail(protocol.NackBadArgs, "%s is used twice", e.I)
		}
		names[e.I] = true
		for name := range e.Pins {
			if !slices.ContainsFunc(c.Pins, func(p release.ComponentPin) bool { return p.Name == name }) {
				return fail(protocol.NackBadPin, "%s: %s has no pin %s", e.I, c.Type, name)
			}
		}
		for _, want := range c.Pins {
			gpio, ok := e.Pins[want.Name]
			if !ok {
				return fail(protocol.NackBadPin, "%s: pin %s is missing", e.I, want.Name)
			}
			bp, ok := pins[gpio]
			if !ok {
				return fail(protocol.NackBadPin, "%s.%s: GPIO %d isn't usable on this board", e.I, want.Name, gpio)
			}
			if !slices.Contains(bp.Kinds, want.Kind) {
				return fail(protocol.NackBadPin, "%s.%s: %s can't be %s", e.I, want.Name, bp.Label, kindName(want.Kind))
			}
			if used[gpio] {
				return fail(protocol.NackPinInUse, "%s.%s: %s is already used", e.I, want.Name, bp.Label)
			}
			used[gpio] = true
		}
		if len(c.Options) > 0 {
			s, err := jsonschema.Compile(c.Options)
			if err != nil {
				return fail(protocol.NackBadOption, "%s: %v", e.I, err)
			}
			o := e.O
			if len(o) == 0 || string(o) == "null" {
				o = json.RawMessage(`{}`)
			}
			if _, err := s.Validate(o); err != nil {
				return fail(protocol.NackBadOption, "%s: %v", e.I, err)
			}
		}
	}
	return nil
}

func kindName(kind string) string {
	switch kind {
	case "input":
		return "an input"
	case "output":
		return "an output"
	case "pwm":
		return "a PWM output"
	case "analog":
		return "an analog input"
	}
	return kind
}

// Capabilities are what a module wired with w announces: instance → capability key.
func Capabilities(w protocol.WiringData, components []release.Component, fw string) map[string]string {
	out := map[string]string{}
	for _, e := range w.C {
		for _, c := range components {
			if c.FW == fw && c.Type == e.Type {
				out[e.I] = c.Capability
			}
		}
	}
	return out
}

// Component returns a component of the generic firmware from the built-in tables.
func Component(typ string) (release.Component, bool) {
	i := slices.IndexFunc(Components, func(c release.Component) bool { return c.Type == typ && c.FW == GenericFirmware })
	if i < 0 {
		return release.Component{}, false
	}
	return Components[i], true
}

// SplitKey splits a capability key into id and version (goal_sensor@1 → goal_sensor, 1).
func SplitKey(key string) (string, int) {
	id, v, _ := strings.Cut(key, "@")
	n := 0
	fmt.Sscan(v, &n)
	return id, n
}
