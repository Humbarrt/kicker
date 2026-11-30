package wiring

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/Humbarrt/kicker/server/internal/protocol"
)

// MemorySetting is the setting that holds every module's remembered wiring (backed up with the
// database).
const MemorySetting = "module_wirings"

// Remembered is the last wiring the server saw on a module.
type Remembered struct {
	C  []protocol.WiringEntry `json:"c"`
	At time.Time              `json:"at"`
}

// Settings is the part of the store the memory needs.
type Settings interface {
	GetSetting(ctx context.Context, key string, v any) (bool, error)
	SetSetting(ctx context.Context, key string, v any) error
}

// Memory keeps a copy of each generic module's wiring (by uid), so a module that lost it – flashed
// again, or swapped for a new board – gets it back with one click (spec 11 §6). The module's own
// copy is the one that counts; an empty wiring is never remembered, so a freshly flashed module
// doesn't overwrite the copy it needs.
type Memory struct {
	store Settings
	now   func() time.Time
	mu    sync.Mutex
}

// NewMemory makes the memory (now nil = time.Now).
func NewMemory(store Settings, now func() time.Time) *Memory {
	if now == nil {
		now = time.Now
	}
	return &Memory{store: store, now: now}
}

func (m *Memory) load(ctx context.Context) (map[string]Remembered, error) {
	all := map[string]Remembered{}
	if _, err := m.store.GetSetting(ctx, MemorySetting, &all); err != nil {
		return nil, err
	}
	if all == nil {
		all = map[string]Remembered{}
	}
	return all, nil
}

// Remember keeps a module's wiring (an empty one is ignored). The time only changes when the
// wiring does, so "the wiring from 27 Nov" means when it was set, not when it was last seen.
func (m *Memory) Remember(ctx context.Context, uid string, w protocol.WiringData) error {
	if len(w.C) == 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	all, err := m.load(ctx)
	if err != nil {
		return err
	}
	if old, ok := all[uid]; ok && Equal(old.C, w.C) {
		return nil
	}
	all[uid] = Remembered{C: w.C, At: m.now().UTC()}
	return m.store.SetSetting(ctx, MemorySetting, all)
}

// Get returns a module's remembered wiring.
func (m *Memory) Get(ctx context.Context, uid string) (Remembered, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	all, err := m.load(ctx)
	if err != nil {
		return Remembered{}, false, err
	}
	r, ok := all[uid]
	return r, ok, nil
}

// Equal compares two wirings entry by entry (options as JSON text, normalized).
func Equal(a, b []protocol.WiringEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.Type != y.Type || x.I != y.I || len(x.Pins) != len(y.Pins) || !sameJSON(x.O, y.O) {
			return false
		}
		for k, v := range x.Pins {
			if y.Pins[k] != v {
				return false
			}
		}
	}
	return true
}

// sameJSON: equal JSON values; missing, null and {} options are the same (no options).
func sameJSON(a, b json.RawMessage) bool {
	norm := func(r json.RawMessage) string {
		var v any
		if len(r) == 0 || json.Unmarshal(r, &v) != nil || v == nil {
			return "{}"
		}
		out, _ := json.Marshal(v) // map keys sorted
		return string(out)
	}
	return norm(a) == norm(b)
}
