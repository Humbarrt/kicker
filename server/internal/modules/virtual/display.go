package virtual

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Humbarrt/kicker/server/internal/protocol"
)

// DisplayAnims are all the standard animations (spec 01 §10): the simulated displays have them all.
var DisplayAnims = []string{"goal_for", "goal_against", "golden_goal", "win", "lose", "draw",
	"shutout_win", "shutout_lose", "kickoff", "wake", "sleep", "comeback"}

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
	pics     map[string][]byte // complete pictures, by hash
	order    []string          // pics, oldest first
	partial  map[string][]byte // pictures arriving in pieces
}

// maxPictures is how many pictures a simulated display keeps (like the flash cache, spec 12 §5).
const maxPictures = 32

// NewDisplay makes a simulated display with these params; anims nil = all standard animations.
func NewDisplay(uid string, p protocol.DisplayParams) *Display {
	if p.Anims == nil {
		p.Anims = slices.Clone(DisplayAnims)
	}
	if p.Shape == "" {
		p.Shape = "rect"
	}
	d := &Display{Params: p, pics: map[string][]byte{}, partial: map[string][]byte{}}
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
			var missing []string
			for _, pl := range st.Pl {
				if pl.Img != nil && d.pics[*pl.Img] == nil && !slices.Contains(missing, *pl.Img) {
					missing = append(missing, *pl.Img)
				}
			}
			d.mu.Unlock()
			for _, h := range missing {
				go func() { _ = d.Emit(displayInstance, "img_missing", protocol.DisplayImgMissing{H: h}) }()
			}
		case "img":
			var piece protocol.DisplayImg
			_ = json.Unmarshal(data, &piece)
			raw, err := base64.StdEncoding.DecodeString(piece.Data)
			size := d.Params.Img * d.Params.Img * 2
			if err != nil || piece.O < 0 || piece.O+len(raw) > size {
				return &protocol.Nack{Code: protocol.NackBadArgs, Msg: "bad piece"}
			}
			d.mu.Lock()
			buf := d.partial[piece.H]
			if buf == nil {
				buf = make([]byte, size)
				d.partial[piece.H] = buf
			}
			copy(buf[piece.O:], raw)
			d.mu.Unlock()
			return nil
		case "img_end":
			var end protocol.DisplayImgEnd
			_ = json.Unmarshal(data, &end)
			d.mu.Lock()
			buf := d.partial[end.H]
			delete(d.partial, end.H)
			ok := buf != nil && crc32.ChecksumIEEE(buf) == end.CRC32
			if ok {
				d.pics[end.H] = buf
				d.order = append(d.order, end.H)
				if len(d.order) > maxPictures {
					delete(d.pics, d.order[0])
					d.order = d.order[1:]
				}
			}
			d.mu.Unlock()
			if !ok {
				return &protocol.Nack{Code: protocol.NackBadArgs, Msg: "picture incomplete or damaged"}
			}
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

// Picture is a picture the display has (RGB565 big-endian), nil if it hasn't.
func (d *Display) Picture(hash string) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.pics[hash])
}

// Pictures are the hashes of the pictures the display has, oldest first.
func (d *Display) Pictures() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.order)
}

// DisplayConfig is the display config it has (merged from every cfg).
func (d *Display) DisplayConfig() protocol.DisplayConfig {
	var c protocol.DisplayConfig
	raw, _ := json.Marshal(d.Config(displayInstance))
	_ = json.Unmarshal(raw, &c)
	return c
}

// ParseDisplay reads a simulated display's screen: "WIDTHxHEIGHT" (color, 64 px pictures) or
// "WIDTHxHEIGHT:mono" (no pictures), e.g. "320x240" or "128x32:mono".
func ParseDisplay(s string) (protocol.DisplayParams, error) {
	size, format, _ := strings.Cut(s, ":")
	ws, hs, ok := strings.Cut(size, "x")
	w, werr := strconv.Atoi(ws)
	h, herr := strconv.Atoi(hs)
	if !ok || werr != nil || herr != nil || w < 16 || h < 16 || w > 2048 || h > 2048 {
		return protocol.DisplayParams{}, fmt.Errorf("%q: want WIDTHxHEIGHT[:mono], e.g. 320x240", s)
	}
	p := protocol.DisplayParams{W: w, H: h, Shape: "rect", Px: "rgb565", Img: 64}
	switch format {
	case "", "rgb565":
	case "mono":
		p.Px, p.Img = "mono", 0
	default:
		return protocol.DisplayParams{}, fmt.Errorf("%q: unknown format %q (mono or rgb565)", s, format)
	}
	return p, nil
}
