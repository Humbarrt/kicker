package wiring

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Humbarrt/kicker/server/internal/protocol"
)

type mapSettings map[string][]byte

func (m mapSettings) GetSetting(_ context.Context, key string, v any) (bool, error) {
	b, ok := m[key]
	if !ok {
		return false, nil
	}
	return true, json.Unmarshal(b, v)
}

func (m mapSettings) SetSetting(_ context.Context, key string, v any) error {
	b, err := json.Marshal(v)
	m[key] = b
	return err
}

func TestMemory(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	mem := NewMemory(mapSettings{}, func() time.Time { return now })
	w := protocol.WiringData{C: []protocol.WiringEntry{{Type: "goal_gate", I: "home", Pins: map[string]int{"in": 2}}}}
	if err := mem.Remember(ctx, "G1", w); err != nil {
		t.Fatal(err)
	}
	// seen again later, unchanged (options spelled differently): the date stays
	now = now.Add(72 * time.Hour)
	same := protocol.WiringData{C: []protocol.WiringEntry{{Type: "goal_gate", I: "home", Pins: map[string]int{"in": 2}, O: json.RawMessage(`{}`)}}}
	_ = mem.Remember(ctx, "G1", same)
	// a freshly flashed module reports nothing: ignored
	_ = mem.Remember(ctx, "G1", protocol.WiringData{C: []protocol.WiringEntry{}})
	r, ok, err := mem.Get(ctx, "G1")
	if err != nil || !ok || len(r.C) != 1 || !r.At.Equal(time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("remembered: %+v %v %v", r, ok, err)
	}
	// changed: new date
	w.C[0].Pins["in"] = 3
	_ = mem.Remember(ctx, "G1", w)
	if r, _, _ = mem.Get(ctx, "G1"); r.C[0].Pins["in"] != 3 || !r.At.Equal(now) {
		t.Errorf("changed: %+v", r)
	}
	if _, ok, _ := mem.Get(ctx, "other"); ok {
		t.Error("other module")
	}
	if !Equal(nil, []protocol.WiringEntry{}) || Equal(w.C, nil) {
		t.Error("Equal on empty")
	}
}
