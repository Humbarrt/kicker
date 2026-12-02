package virtual

import (
	"encoding/json"
	"slices"
	"sync"

	"github.com/Humbarrt/kicker/server/internal/protocol"
)

// DisplayAnims are all the standard animations (spec 01 §10): the simulated displays have them all.
var DisplayAnims = []string{"goal_for", "goal_against", "golden_goal", "win", "lose", "draw",
	"shutout_win", "shutout_lose", "kickoff", "wake", "sleep"}

// displayInstance is the instance name of a simulated display.
const displayInstance = "screen"

// Display is a simulated side display (spec 12 §3.4): it keeps what it was sent, like a real
// display, so the simulator (and tests) can show it. The pixels come from the display core in the
// browser (M2 task 5).
type Display struct {
	*Module
	Params protocol.DisplayParams

	mu       sync.Mutex
	state    *protocol.DisplayState
	anim     string
	anims    int // animations received
	onChange func()
}

// NewDisplay makes a simulated display with these params; anims nil = all standard animations.
func NewDisplay(uid string, p protocol.DisplayParams) *Display {
	if p.Anims == nil {
		p.Anims = slices.Clone(DisplayAnims)
	}
	if p.Shape == "" {
		p.Shape = "rect"
	}
	d := &Display{Params: p}
	d.Module = &Module{
		UID: uid, Manifest: "kicker/display", FWName: "kicker-display", FWVersion: "sim", Hardware: "virtual",
		Caps: []Cap{{Instance: displayInstance, ID: "display", Version: 1, Params: p}},
	}
	d.Module.OnCommand = func(instance, name string, data json.RawMessage) *protocol.Nack {
		if instance != displayInstance {
			return nil
		}
		switch name {
		case "state":
			var st protocol.DisplayState
			if err := json.Unmarshal(data, &st); err != nil {
				return &protocol.Nack{Code: protocol.NackBadArgs, Msg: err.Error()}
			}
			d.mu.Lock()
			d.state = &st
			d.mu.Unlock()
		case "anim":
			var a protocol.DisplayAnim
			_ = json.Unmarshal(data, &a)
			if !slices.Contains(d.Params.Anims, a.Name) {
				return &protocol.Nack{Code: protocol.NackUnknownCommand, Msg: "no animation " + a.Name}
			}
			d.mu.Lock()
			d.anim, d.anims = a.Name, d.anims+1
			d.mu.Unlock()
		}
		d.changed()
		return nil
	}
	return d
}

// Instance is the display's capability instance name.
func (d *Display) Instance() string { return displayInstance }

// SimDisplay is the default simulated display: a 128×64 monochrome screen (spec 12 §3.4).
func SimDisplay(uid string) *Display {
	return NewDisplay(uid, protocol.DisplayParams{W: 128, H: 64, Shape: "rect", Px: "mono", Img: 0})
}

// OnChange is called after every state or animation the display gets (not under a lock).
func (d *Display) OnChange(f func()) {
	d.mu.Lock()
	d.onChange = f
	d.mu.Unlock()
}

func (d *Display) changed() {
	d.mu.Lock()
	f := d.onChange
	d.mu.Unlock()
	if f != nil {
		f()
	}
}

// State is the last state the display got; nil = none yet.
func (d *Display) State() *protocol.DisplayState {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.state == nil {
		return nil
	}
	st := *d.state
	return &st
}

// LastAnim is the last animation and how many the display got so far.
func (d *Display) LastAnim() (name string, count int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.anim, d.anims
}

// DisplayConfig is the display config it has (merged from every cfg).
func (d *Display) DisplayConfig() protocol.DisplayConfig {
	var c protocol.DisplayConfig
	raw, _ := json.Marshal(d.Config(displayInstance))
	_ = json.Unmarshal(raw, &c)
	return c
}
