package virtual

import (
	"errors"

	"github.com/Humbarrt/kicker/server/internal/protocol"
	"github.com/Humbarrt/kicker/server/internal/wiring"
)

// GenericBoard is the board the virtual generic module pretends to be, so the wiring editor
// offers its pins.
const GenericBoard = "waveshare_rp2040_zero"

// GenericModule returns a module running the generic firmware (spec 11 §6): not wired at first,
// so it announces no capabilities. A wiring is checked like the real firmware does (same tables,
// same rules); after storing it the module restarts with the matching capabilities.
func GenericModule(uid string) *Module {
	m := &Module{UID: uid, Manifest: wiring.GenericManifest, FWName: wiring.GenericFirmware, FWVersion: "1.0.0",
		Hardware: GenericBoard, Update: "uf2"}
	m.OnWiring = func(w protocol.WiringData) ([]Cap, *protocol.Nack) {
		if err := wiring.Check(w, wiring.Components, wiring.GenericFirmware, wiring.Boards[GenericBoard]); err != nil {
			var we *wiring.Error
			if errors.As(err, &we) {
				return nil, &protocol.Nack{Code: we.Code, Msg: we.Msg}
			}
			return nil, &protocol.Nack{Code: protocol.NackBadArgs, Msg: err.Error()}
		}
		return WiredCaps(w), nil
	}
	return m
}

// WiredCaps are the capabilities a generic module announces for a wiring, in its order.
func WiredCaps(w protocol.WiringData) []Cap {
	keys := wiring.Capabilities(w, wiring.Components, wiring.GenericFirmware)
	caps := make([]Cap, 0, len(w.C))
	for _, e := range w.C {
		id, v := wiring.SplitKey(keys[e.I])
		caps = append(caps, Cap{Instance: e.I, ID: id, Version: v})
	}
	return caps
}
