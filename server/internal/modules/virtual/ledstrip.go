package virtual

import (
	"encoding/json"
	"strings"

	"github.com/Humbarrt/kicker/server/internal/protocol"
)

// A third-party module for the simulator and tests (spec 11 §5): an LED strip by "example" with
// its own capability. No repository describes it unless one is added with LEDStripSchema.
const (
	LEDStripManifest   = "example/led-strip"
	LEDStripCapability = "example.kicker/led_strip"
)

// LEDStripSchema is the capability's schema, as a repository would ship it.
const LEDStripSchema = `{
  "title": "example.kicker/led_strip@1",
  "description": "An LED strip along the table's edge.",
  "$defs": {
    "params": {"type": "object", "properties": {"leds": {"type": "integer", "minimum": 1, "description": "number of LEDs"}}},
    "config": {"type": "object", "additionalProperties": false, "properties": {
      "brightness": {"type": "integer", "minimum": 0, "maximum": 100, "title": "Brightness", "description": "in percent"},
      "effect": {"enum": ["solid", "pulse", "rainbow"], "title": "Goal effect"},
      "mirror": {"type": "boolean", "title": "Mirror the sides"}}},
    "event.changed": {"type": "object", "required": ["col"], "properties": {"col": {"type": "string"}}},
    "event.overheat": {"description": "no data"},
    "command.color": {"type": "object", "required": ["col"], "properties": {
      "col": {"type": "string", "title": "Color", "description": "#rrggbb"},
      "fade_ms": {"type": "integer", "minimum": 0, "maximum": 5000, "title": "Fade (ms)"}}},
    "command.off": {"description": "no data"}
  }
}`

// LEDStripModule returns the LED strip: instance "strip". A `color` command changes its color:
// it reports the color as its status and as a `changed` event; `off` turns it off.
func LEDStripModule(uid string) *Module {
	m := &Module{
		UID: uid, Manifest: LEDStripManifest, FWName: "example-led-strip", FWVersion: "1.0.0",
		// the board and update method of examples/repository's rp2040-zero build: its releases
		// offer the simulated strip firmware updates (spec 11 §8)
		Hardware: GenericBoard, Update: "uf2",
		Caps: []Cap{{Instance: "strip", ID: LEDStripCapability, Version: 1, Params: map[string]int{"leds": 60}}},
	}
	m.OnCommand = func(instance, name string, data json.RawMessage) *protocol.Nack {
		switch name {
		case "color":
			var d struct {
				Col string `json:"col"`
			}
			if json.Unmarshal(data, &d) != nil || !strings.HasPrefix(d.Col, "#") {
				return &protocol.Nack{T: protocol.TNack, Code: protocol.NackBadArgs, Msg: "colors are #rrggbb"}
			}
			go func() {
				m.Status(instance, "ok", "color "+d.Col)
				_ = m.Emit(instance, "changed", map[string]string{"col": d.Col})
			}()
		case "off":
			go m.Status(instance, "ok", "off")
		default:
			return &protocol.Nack{T: protocol.TNack, Code: protocol.NackUnknownCommand, Msg: name}
		}
		return nil
	}
	return m
}
