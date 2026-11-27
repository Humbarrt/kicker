package release

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"

	"github.com/Humbarrt/kicker/server/internal/jsonschema"
)

// The sections spec 11 §2 adds to release.json. They are optional, so format 1 readers that
// don't know them ignore them.

// ModuleInfo describes a module (by its manifest id) for the modules page.
type ModuleInfo struct {
	MF           string   `json:"mf"`
	Name         string   `json:"name"`
	Description  string   `json:"description,omitempty"`
	Docs         string   `json:"docs,omitempty"`         // https link
	Capabilities []string `json:"capabilities,omitempty"` // keys, e.g. goal_sensor@1, acme.led/strip@1
}

// Component is a part the generic firmware can be wired with (spec 11 §6).
type Component struct {
	Type       string          `json:"type"`       // e.g. goal_gate
	FW         string          `json:"fw"`         // the firmware that has it, e.g. kicker-generic
	Capability string          `json:"capability"` // the capability it announces, e.g. goal_sensor@1
	Name       string          `json:"name"`
	Pins       []ComponentPin  `json:"pins"`
	Options    json.RawMessage `json:"options,omitempty"` // schema of its options
}

// ComponentPin is one pin a component needs.
type ComponentPin struct {
	Name string `json:"name"` // e.g. in
	Kind string `json:"kind"` // input, output, pwm, analog
}

// Board lists the pins a board offers for wiring.
type Board struct {
	Name string     `json:"name"`
	Pins []BoardPin `json:"pins"`
}

// BoardPin is a usable pin.
type BoardPin struct {
	GPIO  int      `json:"gpio"`
	Label string   `json:"label"`
	Kinds []string `json:"kinds"`
}

// PinKinds are the kinds of pins a component can need and a board can offer.
var PinKinds = []string{"input", "output", "pwm", "analog"}

var (
	mfPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*/[a-z0-9][a-z0-9_-]*$`)
	namePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

// CompiledCapabilities compiles the capability schemas of the release.
func (m Manifest) CompiledCapabilities() (map[string]*jsonschema.Capability, error) {
	out := map[string]*jsonschema.Capability{}
	for _, key := range sortedKeys(m.Capabilities) {
		c, err := jsonschema.CompileCapability(key, m.Capabilities[key])
		if err != nil {
			return nil, err
		}
		out[key] = c
	}
	return out, nil
}

// ModuleFor returns the description of a module.
func (m Manifest) ModuleFor(mf string) (ModuleInfo, bool) {
	for _, mod := range m.Modules {
		if mod.MF == mf {
			return mod, true
		}
	}
	return ModuleInfo{}, false
}

// validateContents checks modules, capabilities, components and boards.
func (m Manifest) validateContents(bad func(string, ...any) error) error {
	caps, err := m.CompiledCapabilities()
	if err != nil {
		return bad("capabilities: %v", err)
	}
	seen := map[string]bool{}
	for _, mod := range m.Modules {
		if !mfPattern.MatchString(mod.MF) {
			return bad("module %q: mf is vendor/name (lowercase)", mod.MF)
		}
		if seen[mod.MF] {
			return bad("module %q is listed twice", mod.MF)
		}
		seen[mod.MF] = true
		if mod.Name == "" {
			return bad("module %q: no name", mod.MF)
		}
		if mod.Docs != "" && !httpsURL(mod.Docs) {
			return bad("module %q: docs must be an https link", mod.MF)
		}
		for _, key := range mod.Capabilities {
			if err := m.knownCapability(key, caps); err != nil {
				return bad("module %q: %v", mod.MF, err)
			}
		}
	}
	types := map[string]bool{}
	for _, c := range m.Components {
		if !namePattern.MatchString(c.Type) || c.FW == "" || c.Name == "" {
			return bad("component %q: type, fw and name are needed (type in lowercase)", c.Type)
		}
		if types[c.FW+" "+c.Type] {
			return bad("component %q of %s is listed twice", c.Type, c.FW)
		}
		types[c.FW+" "+c.Type] = true
		if err := m.knownCapability(c.Capability, caps); err != nil {
			return bad("component %q: %v", c.Type, err)
		}
		if len(c.Pins) == 0 {
			return bad("component %q: no pins", c.Type)
		}
		pins := map[string]bool{}
		for _, p := range c.Pins {
			if !namePattern.MatchString(p.Name) || pins[p.Name] || !slices.Contains(PinKinds, p.Kind) {
				return bad("component %q: pin %q (unique lowercase names, kind one of %v)", c.Type, p.Name, PinKinds)
			}
			pins[p.Name] = true
		}
		if len(c.Options) > 0 {
			if _, err := jsonschema.Compile(c.Options); err != nil {
				return bad("component %q: options: %v", c.Type, err)
			}
		}
	}
	for _, id := range sortedKeys(m.Boards) {
		b := m.Boards[id]
		if id == "" || b.Name == "" || len(b.Pins) == 0 {
			return bad("board %q: name and pins are needed", id)
		}
		gpios, labels := map[int]bool{}, map[string]bool{}
		for _, p := range b.Pins {
			if p.GPIO < 0 || gpios[p.GPIO] || p.Label == "" || labels[p.Label] || len(p.Kinds) == 0 {
				return bad("board %q: pin %d %q (unique gpio and label, at least one kind)", id, p.GPIO, p.Label)
			}
			for _, k := range p.Kinds {
				if !slices.Contains(PinKinds, k) {
					return bad("board %q: pin %q: unknown kind %q", id, p.Label, k)
				}
			}
			gpios[p.GPIO], labels[p.Label] = true, true
		}
	}
	return nil
}

// knownCapability: a valid key; a third-party capability must have its schema in this release.
func (m Manifest) knownCapability(key string, caps map[string]*jsonschema.Capability) error {
	_, _, third, err := jsonschema.ParseKey(key)
	if err != nil {
		return err
	}
	if third && caps[key] == nil {
		return fmt.Errorf("capability %s has no schema in this release", key)
	}
	return nil
}

func httpsURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != ""
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
