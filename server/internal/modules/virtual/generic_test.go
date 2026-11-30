package virtual

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Humbarrt/kicker/server/internal/modules/session"
	"github.com/Humbarrt/kicker/server/internal/protocol"
)

// The virtual generic module over a real session (spec 11 §6): not wired at first, refuses what
// the firmware refuses, and restarts with the capabilities of a stored wiring.
func TestGenericModule(t *testing.T) {
	server, module := net.Pipe()
	t.Cleanup(func() { server.Close(); module.Close() })
	m := GenericModule("G1")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = m.Run(ctx, module) }()
	announces := make(chan *protocol.Announce, 8)
	sess := session.New(server, session.Options{PingInterval: 50 * time.Millisecond, CommandWait: 50 * time.Millisecond,
		OnEvent: func(e session.Event) {
			if a, ok := e.(session.Announced); ok {
				announces <- a.Announce
			}
		}})
	go func() { _ = sess.Run(ctx) }()
	next := func() *protocol.Announce {
		t.Helper()
		select {
		case a := <-announces:
			return a
		case <-time.After(2 * time.Second):
			t.Fatal("no announce")
			return nil
		}
	}
	a := next()
	if a.Wr != 1 || len(a.Caps) != 0 || a.MF != "kicker/generic" || a.HW != GenericBoard {
		t.Fatalf("first announce: %+v", a)
	}
	w, err := sess.Wiring(ctx)
	if err != nil || len(w.C) != 0 {
		t.Fatalf("not wired: %+v %v", w, err)
	}

	// GP16 is the RP2040-Zero's LED: not offered
	bad := protocol.WiringData{C: []protocol.WiringEntry{{Type: "goal_gate", I: "home", Pins: map[string]int{"in": 16}}}}
	if res, err := sess.SetWiring(ctx, bad); err != nil || res.OK || res.Code != protocol.NackBadPin {
		t.Fatalf("GP16: %+v %v", res, err)
	}

	good := protocol.WiringData{C: []protocol.WiringEntry{
		{Type: "goal_gate", I: "home", Pins: map[string]int{"in": 2}},
		{Type: "goal_gate", I: "away", Pins: map[string]int{"in": 3}, O: []byte(`{"level":"high"}`)},
	}}
	if res, err := sess.SetWiring(ctx, good); err != nil || !res.OK {
		t.Fatalf("set: %+v %v", res, err)
	}
	for a = next(); len(a.Caps) == 0; a = next() { // earlier announces (start, hello), then the restart
	}
	if len(a.Caps) != 2 || a.Caps[0].I != "home" || a.Caps[0].C != "goal_sensor" || a.Caps[0].CV != 1 || a.Caps[1].I != "away" {
		t.Fatalf("wired announce: %+v", a.Caps)
	}
	if w, err = sess.Wiring(ctx); err != nil || len(w.C) != 2 || w.C[1].Pins["in"] != 3 {
		t.Fatalf("read back: %+v %v", w, err)
	}
}

// A module without OnWiring answers a wiring question with an error, like a fixed firmware.
func TestNoWiring(t *testing.T) {
	server, module := net.Pipe()
	t.Cleanup(func() { server.Close(); module.Close() })
	m := GoalSensorModule("G2")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = m.Run(ctx, module) }()
	ready := make(chan struct{}, 1)
	sess := session.New(server, session.Options{CommandWait: 50 * time.Millisecond, OnEvent: func(e session.Event) {
		if a, ok := e.(session.Announced); ok && a.Announce.Wr == 0 {
			select {
			case ready <- struct{}{}:
			default:
			}
		}
	}})
	go func() { _ = sess.Run(ctx) }()
	<-ready
	if _, err := sess.Wiring(ctx); err == nil {
		t.Fatal("a fixed firmware has no wiring")
	}
}

// The simulator's LED strip and the example repository's (examples/repository, docs/repositories.md)
// describe the same capability: their schemas must not drift apart.
func TestLEDStripSchemaMatchesExample(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "examples", "repository", "modules", "led-strip", "capabilities", "example.kicker~led_strip@1.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(LEDStripSchema), &b); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Error("examples/repository/…/example.kicker~led_strip@1.schema.json differs from virtual.LEDStripSchema")
	}
}
