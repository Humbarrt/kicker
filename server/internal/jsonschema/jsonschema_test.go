package jsonschema

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Humbarrt/kicker/server/internal/protocol"
)

func TestCompileRefusesUnknownKeywords(t *testing.T) {
	for _, tc := range []struct{ schema, want string }{
		{`{"type":"string","pattern":"^a"}`, `unsupported keyword "pattern"`},
		{`{"properties":{"x":{"oneOf":[]}}}`, `schema at /properties/x: unsupported keyword "oneOf"`},
		{`{"type":"strng"}`, `unknown type "strng"`},
		{`{"minimum":"1"}`, `minimum: must be a number`},
		{`{"maxItems":-1}`, `maxItems: must be a non-negative integer`},
		{`{"enum":[]}`, `enum: must be a non-empty list`},
		{`[]`, `must be an object`},
	} {
		_, err := Compile([]byte(tc.schema))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", tc.schema, err, tc.want)
		}
	}
}

func TestValidate(t *testing.T) {
	s := MustCompile(`{"type":"object","required":["n"],"properties":{
		"n":{"type":"integer","minimum":0,"maximum":10},
		"c":{"type":"string","enum":["red","blue"]},
		"k":{"const":1},
		"l":{"type":"array","items":{"type":["string","null"]},"minItems":1,"maxItems":2},
		"o":{"type":"object","additionalProperties":false,"properties":{"a":{"type":"boolean"}}},
		"m":{"type":"object","additionalProperties":{"type":"number"}}}}`)
	for _, tc := range []struct{ in, err, warn string }{
		{`{"n":3}`, "", ""},
		{`{"n":3.0}`, "", ""},
		{`{"n":3.5}`, "field n: must be integer", ""},
		{`{"n":11}`, "field n: must be at most 10", ""},
		{`{"n":-1}`, "field n: must be at least 0", ""},
		{`{}`, "missing field n", ""},
		{`{"n":1,"c":"green"}`, `field c: must be one of "red", "blue"`, ""},
		{`{"n":1,"k":1.0}`, "", ""},
		{`{"n":1,"k":2}`, "field k: must be 1", ""},
		{`{"n":1,"l":[]}`, "field l: needs at least 1 items", ""},
		{`{"n":1,"l":["a",null,"b"]}`, "field l: allows at most 2 items", ""},
		{`{"n":1,"l":[1]}`, "field l[0]: must be string or null", ""},
		{`{"n":1,"o":{"a":true,"b":1}}`, "unknown field o.b", ""},
		{`{"n":1,"m":{"x":1.5,"y":"no"}}`, "field m.y: must be number", ""},
		{`{"n":1,"zz":1}`, "", "unknown field zz"},
		{`"x"`, "must be object", ""},
		{`{"n":1} x`, "not valid JSON", ""},
	} {
		warns, err := s.Validate([]byte(tc.in))
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != tc.err {
			t.Errorf("%s: error %q, want %q", tc.in, got, tc.err)
		}
		if strings.Join(warns, ";") != tc.warn {
			t.Errorf("%s: warnings %q, want %q", tc.in, warns, tc.warn)
		}
	}
}

func TestParseKey(t *testing.T) {
	for _, tc := range []struct {
		key   string
		third bool
		ok    bool
	}{
		{"goal_sensor@1", false, true},
		{"acme.led/strip@2", true, true},
		{"acme-labs.kicker-mods/strip_rgb@10", true, true},
		{"goal_sensor", false, false},
		{"goal_sensor@0", false, false},
		{"goal_sensor@01", false, false},
		{"Goal@1", false, false},
		{"acme/strip@1", false, false},
		{"acme.led/Strip@1", false, false},
	} {
		_, _, third, err := ParseKey(tc.key)
		if (err == nil) != tc.ok || (tc.ok && third != tc.third) {
			t.Errorf("%s: third %v err %v", tc.key, third, err)
		}
	}
}

// Every catalog capability's generated schema compiles, and the validator agrees with the
// protocol decoder on what is valid and what warns.
func TestCatalogAgreesWithDecoder(t *testing.T) {
	caps := map[string]*Capability{}
	for _, c := range protocol.Catalog {
		raw, err := protocol.MarshalSchema(protocol.CapabilitySchema(c))
		if err != nil {
			t.Fatal(err)
		}
		cc, err := CompileCapability(c.Key(), raw)
		if err != nil {
			t.Fatalf("%s: %v", c.Key(), err)
		}
		if len(cc.Events) != len(c.Events) || len(cc.Commands) != len(c.Commands) || (cc.Config != nil) != (c.Config != nil) {
			t.Errorf("%s: parts differ", c.Key())
		}
		if strings.Join(cc.Roles, ",") != strings.Join(c.Roles, ",") {
			t.Errorf("%s: roles %v", c.Key(), cc.Roles)
		}
		caps[c.Key()] = cc
	}
	for _, tc := range []struct{ key, part, d string }{
		{"goal_sensor@1", "config", `{"lockout_ms":500}`},
		{"goal_sensor@1", "config", `{"lockout_ms":-1}`},
		{"goal_sensor@1", "config", `{"lockout_ms":"x"}`},
		{"goal_sensor@1", "config", `{"lockout_ms":5,"extra":1}`},
		{"display@1", "command.brightness", `{"v":50}`},
		{"display@1", "command.brightness", `{"v":101}`},
		{"display@1", "command.brightness", `{}`},
		{"display@1", "command.state", `{"ph":"playing","s":[1,2],"pl":[],"clk":null}`},
		{"display@1", "command.state", `{"ph":"warming","s":[1,2],"pl":[]}`},
		{"display@1", "command.state", `{"ph":"playing","s":[1],"pl":[]}`},
		{"display@1", "command.state", `{"ph":"playing","s":[1,2],"pl":[{"n":"A","col":"#fff","img":null,"x":1}]}`},
		{"display@1", "command.img_end", `{"h":"a","crc32":4294967296}`},
		{"coin_acceptor@1", "event.inserted", `{}`},
	} {
		c, _ := protocol.Lookup(strings.Split(tc.key, "@")[0], 1)
		var wantWarn []string
		var wantErr error
		kind, name, _ := strings.Cut(tc.part, ".")
		switch kind {
		case "config":
			_, wantWarn, wantErr = c.DecodeConfig(json.RawMessage(tc.d))
		case "command":
			_, wantWarn, wantErr = c.DecodeCommand(name, json.RawMessage(tc.d))
		case "event":
			_, wantWarn, wantErr = c.DecodeEvent(name, json.RawMessage(tc.d))
		}
		warns, err := caps[tc.key].ValidatePart(tc.part, []byte(tc.d))
		if (err == nil) != (wantErr == nil) {
			t.Errorf("%s %s %s: validator %v, decoder %v", tc.key, tc.part, tc.d, err, wantErr)
		}
		if strings.Join(warns, ";") != strings.Join(wantWarn, ";") {
			t.Errorf("%s %s %s: warnings %q, decoder %q", tc.key, tc.part, tc.d, warns, wantWarn)
		}
	}
}

func TestCompileCapability(t *testing.T) {
	good := `{"title":"acme.led/strip@1","description":"An LED strip.","$defs":{
		"config":{"type":"object","properties":{"count":{"type":"integer","minimum":1}}},
		"event.overheat":{"description":"no data"},
		"command.color":{"type":"object","required":["col"],"properties":{"col":{"type":"string"}}}}}`
	c, err := CompileCapability("acme.led/strip@1", []byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if c.ID != "acme.led/strip" || c.Version != 1 || c.Events["overheat"] != nil || c.Commands["color"] == nil {
		t.Fatalf("%+v", c)
	}
	if _, err := c.ValidatePart("command.color", []byte(`{}`)); err == nil || err.Error() != "missing field col" {
		t.Errorf("command: %v", err)
	}
	if _, err := c.ValidatePart("command.blink", nil); err == nil {
		t.Error("unknown command accepted")
	}
	if w, err := c.ValidatePart("event.overheat", []byte(`{"t":1}`)); err != nil || len(w) != 1 {
		t.Errorf("no-data event: %v %v", w, err)
	}
	if w, err := c.ValidatePart("params", []byte(`{"a":1}`)); err != nil || len(w) != 1 {
		t.Errorf("params: %v %v", w, err)
	}
	for _, tc := range []struct{ key, doc, want string }{
		{"acme.led/strip@1", `{"title":"acme.led/strip@2"}`, "title is"},
		{"acme.led/strip@1", `{"$defs":{"state":{}}}`, "parts are params"},
		{"acme.led/strip@1", `{"$defs":{"event.Hot":{}}}`, "names are lowercase"},
		{"acme.led/strip@1", `{"$defs":{"config":{"format":"x"}}}`, `schema at /$defs/config: unsupported keyword "format"`},
		{"acme.led/strip@1", `{"allOf":[]}`, "unsupported top-level keyword"},
		{"strip", `{}`, "needs @version"},
	} {
		_, err := CompileCapability(tc.key, []byte(tc.doc))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", tc.doc, err, tc.want)
		}
	}
}
