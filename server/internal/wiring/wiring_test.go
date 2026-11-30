package wiring

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Humbarrt/kicker/server/internal/protocol"
	"github.com/Humbarrt/kicker/server/internal/release"
)

// The generated tables must match firmware/boards.json and firmware/components.json. Run
// `go generate ./...` in server/ to update them.
func TestGeneratedUpToDate(t *testing.T) {
	firmware := filepath.Join("..", "..", "..", "firmware")
	src, err := ReadSources(firmware)
	if err != nil {
		t.Skip("firmware folder not found:", err)
	}
	goSrc, err := src.GoSource()
	if err != nil {
		t.Fatal(err)
	}
	h, err := src.Header()
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string][]byte{
		"spec_gen.go": goSrc,
		filepath.Join(firmware, "lib", "KickerModule", "src", "kicker", "Generated.h"): h,
	} {
		got, _ := os.ReadFile(path)
		if !bytes.Equal(got, want) {
			t.Errorf("%s is outdated – run `go generate ./...` in server/", path)
		}
	}
}

func TestTables(t *testing.T) {
	zero, ok := Boards["waveshare_rp2040_zero"]
	if !ok || len(zero.Pins) == 0 {
		t.Fatalf("boards: %v", Boards)
	}
	for _, p := range zero.Pins {
		if p.GPIO == 16 {
			t.Error("GP16 drives the RP2040-Zero's LED")
		}
	}
	if c, ok := Component("goal_gate"); !ok || c.Capability != "goal_sensor@1" || len(c.Pins) != 1 {
		t.Errorf("goal_gate: %+v", c)
	}
}

// The same cases as the firmware's test_check_codes, on a board like its test board.
func TestCheck(t *testing.T) {
	board := release.Board{Name: "Test", Pins: []release.BoardPin{
		{GPIO: 0, Label: "GP0", Kinds: []string{"input", "output", "pwm"}},
		{GPIO: 1, Label: "GP1", Kinds: []string{"input", "output", "pwm"}},
		{GPIO: 2, Label: "GP2", Kinds: []string{"input", "output", "pwm"}},
		{GPIO: 26, Label: "GP26", Kinds: []string{"input", "output", "pwm", "analog"}},
		{GPIO: 30, Label: "GP30", Kinds: []string{"input"}},
	}}
	comps := append([]release.Component{{Type: "led", FW: GenericFirmware, Capability: "vendor.test/led@1", Name: "LED",
		Pins: []release.ComponentPin{{Name: "data", Kind: "output"}, {Name: "clock", Kind: "output"}}}}, Components...)
	for _, tc := range []struct {
		json string
		code protocol.NackCode // "" = ok
		msg  string
	}{
		{`{"c":[]}`, "", ""},
		{`{"c":[{"type":"goal_gate","i":"a","pins":{"in":2}},{"type":"goal_gate","i":"b","pins":{"in":1},"o":{"level":"high"}}]}`, "", ""},
		{`{"c":[{"type":"led","i":"strip","pins":{"data":0,"clock":26}}]}`, "", ""},
		{`{"c":[{"type":"servo","i":"a","pins":{}}]}`, protocol.NackUnknownComponent, ""},
		{`{"c":[{"type":"goal_gate","i":"A","pins":{"in":2}}]}`, protocol.NackBadArgs, ""},
		{`{"c":[{"type":"goal_gate","i":"a","pins":{"in":2}},{"type":"goal_gate","i":"a","pins":{"in":1}}]}`, protocol.NackBadArgs, ""},
		{`{"c":[{"type":"goal_gate","i":"a","pins":{}}]}`, protocol.NackBadPin, ""},
		{`{"c":[{"type":"goal_gate","i":"a","pins":{"in":7}}]}`, protocol.NackBadPin, ""},
		{`{"c":[{"type":"goal_gate","i":"a","pins":{"in":2,"out":3}}]}`, protocol.NackBadPin, ""},
		{`{"c":[{"type":"led","i":"a","pins":{"data":30,"clock":1}}]}`, protocol.NackBadPin, "a.data: GP30 can't be an output"},
		{`{"c":[{"type":"goal_gate","i":"a","pins":{"in":2}},{"type":"goal_gate","i":"b","pins":{"in":2}}]}`, protocol.NackPinInUse, ""},
		{`{"c":[{"type":"goal_gate","i":"a","pins":{"in":2},"o":{"level":"mid"}}]}`, protocol.NackBadOption, ""},
		{`{"c":[{"type":"goal_gate","i":"a","pins":{"in":2},"o":{"glow":1}}]}`, protocol.NackBadOption, ""},
	} {
		var w protocol.WiringData
		if err := json.Unmarshal([]byte(tc.json), &w); err != nil {
			t.Fatal(err)
		}
		err := Check(w, comps, GenericFirmware, board)
		var we *Error
		switch {
		case tc.code == "" && err != nil:
			t.Errorf("%s: %v", tc.json, err)
		case tc.code != "" && (!errors.As(err, &we) || we.Code != tc.code):
			t.Errorf("%s: got %v, want %s", tc.json, err, tc.code)
		case tc.msg != "" && we.Msg != tc.msg:
			t.Errorf("%s: message %q, want %q", tc.json, we.Msg, tc.msg)
		}
	}
	var many protocol.WiringData
	for i := 0; i <= MaxEntries; i++ {
		many.C = append(many.C, protocol.WiringEntry{Type: "goal_gate", I: "g", Pins: map[string]int{"in": 0}})
	}
	var we *Error
	if err := Check(many, comps, GenericFirmware, board); !errors.As(err, &we) || we.Code != protocol.NackTooMany {
		t.Errorf("too many: %v", err)
	}
	caps := Capabilities(protocol.WiringData{C: []protocol.WiringEntry{{Type: "goal_gate", I: "home"}}}, comps, GenericFirmware)
	if caps["home"] != "goal_sensor@1" {
		t.Errorf("capabilities: %v", caps)
	}
}
