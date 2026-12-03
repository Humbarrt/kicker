// Package virtual implements in-process modules that speak the real protocol from the module
// side (spec 01). They power `kicker serve --sim` and the tests: everything above the
// transport – session, host, engine, UI – is the real code.
package virtual

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/Humbarrt/kicker/server/internal/protocol"
)

// Cap is one capability instance of a virtual module.
type Cap struct {
	Instance string
	ID       string // e.g. "goal_sensor"
	Version  int
	CanWake  bool
	Params   any // static params, e.g. protocol.CoinAcceptorParams{Cap: 2}
}

// CommandFunc answers a command; return nil for ack.
type CommandFunc func(instance, name string, data json.RawMessage) *protocol.Nack

// Module is a virtual module. Configure the exported fields before Run.
type Module struct {
	UID       string
	Manifest  string // mf, e.g. "kicker/goal-sensor"
	FWName    string
	FWVersion string
	Hardware  string
	Update    string // the update method announced (upd); "" = none
	Caps      []Cap
	OnCommand CommandFunc // optional; default acks everything
	OnReady   func()      // optional; called after `ready`, e.g. for the state sync (spec 01 §6)
	// OnWiring makes the module take its wiring from the server (generic firmware, spec 11 §6;
	// announces wr:1): it checks a new wiring and returns the capabilities it gives, or a nack.
	OnWiring func(protocol.WiringData) ([]Cap, *protocol.Nack)
	// Wiring is the stored wiring (set it before Run to start wired, with matching Caps).
	Wiring protocol.WiringData

	mu       sync.Mutex
	w        io.Writer
	start    time.Time
	nextN    uint32
	ready    bool
	adopted  bool
	pending  map[uint32][]byte // events waiting for ack, in order of n
	order    []uint32
	config   map[string]map[string]json.RawMessage
	commands []Received
	asleep   bool
	observe  func(Received) // every cfg, cmd, sleep and wake, after it was handled (Observe)
}

// Observe calls f for every cfg (Name "cfg"), command and sleep / wake (Instance "") the module
// gets, after handling it – the simulated displays pass them on to the browser (spec 12 §3.4).
func (m *Module) Observe(f func(Received)) {
	m.mu.Lock()
	m.observe = f
	m.mu.Unlock()
}

func (m *Module) observed(r Received) {
	m.mu.Lock()
	f := m.observe
	m.mu.Unlock()
	if f != nil {
		f(r)
	}
}

// Flash simulates a firmware update: the module "reboots" with the new version and announces
// itself again (the host sees a reboot, spec 01 §5).
func (m *Module) Flash(version string) {
	m.mu.Lock()
	if version != "" {
		m.FWVersion = version
	}
	m.ready = false
	m.start = time.Now() // the uptime starts again: the host sees a reboot
	m.mu.Unlock()
	m.announce()
}

// Asleep reports whether the module got `sleep` (and no `wake` since).
func (m *Module) Asleep() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.asleep
}

// Received is a command the module got (for the simulator UI and tests).
type Received struct {
	Instance string
	Name     string
	Data     json.RawMessage
}

// GoalSensorModule returns the reference goal sensor: instances "a" and "b".
func GoalSensorModule(uid string) *Module {
	return &Module{
		UID: uid, Manifest: "kicker/goal-sensor", FWName: "kicker-goal-sensor", FWVersion: "0.4.0", Hardware: "virtual", Update: "uf2",
		Caps: []Cap{
			{Instance: "a", ID: "goal_sensor", Version: 1, CanWake: true},
			{Instance: "b", ID: "goal_sensor", Version: 1, CanWake: true},
		},
	}
}

// Run speaks the protocol on conn until ctx ends or conn fails.
func (m *Module) Run(ctx context.Context, conn io.ReadWriter) error {
	m.mu.Lock()
	m.w = conn
	m.start = time.Now()
	m.ready = false
	if m.pending == nil {
		m.pending = map[uint32][]byte{}
		m.config = map[string]map[string]json.RawMessage{}
	}
	m.mu.Unlock()

	m.announce() // once on our own after "boot" (spec 01 §5)

	r := protocol.NewReader(conn)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line, err := r.Next()
		if err != nil {
			return err
		}
		if line.Kind != protocol.LineJSON {
			continue
		}
		msg, _, err := protocol.DecodeFrom(protocol.ServerToModule, line.Data)
		if err != nil {
			var perr *protocol.Error
			if errors.As(err, &perr) {
				m.write(perr.Message())
			}
			continue
		}
		m.handle(msg)
	}
}

func (m *Module) handle(msg protocol.Message) {
	switch v := msg.(type) {
	case *protocol.Hello:
		m.mu.Lock()
		m.ready = false
		m.mu.Unlock()
		m.announce()
	case *protocol.Ready:
		m.mu.Lock()
		m.ready = true
		m.adopted = v.Adopted
		resend := make([][]byte, 0, len(m.order))
		for _, n := range m.order {
			if line, ok := m.pending[n]; ok {
				resend = append(resend, line)
			}
		}
		onReady := m.OnReady
		m.mu.Unlock()
		for _, line := range resend {
			m.writeLine(line)
		}
		if onReady != nil {
			onReady()
		}
	case *protocol.Ping:
		m.write(&protocol.Pong{T: protocol.TPong, ID: v.ID, TS: m.now()})
	case *protocol.Ack:
		if v.N != nil {
			m.mu.Lock()
			delete(m.pending, *v.N)
			m.mu.Unlock()
		}
	case *protocol.Cfg:
		m.mergeConfig(v.I, v.D)
		m.ackID(v.ID)
		m.observed(Received{Instance: v.I, Name: "cfg", Data: v.D})
	case *protocol.Cmd:
		m.mu.Lock()
		m.commands = append(m.commands, Received{Instance: v.I, Name: v.C, Data: v.D})
		handler := m.OnCommand
		m.mu.Unlock()
		if handler != nil {
			if nack := handler(v.I, v.C, v.D); nack != nil {
				nack.T, nack.ID = protocol.TNack, v.ID
				m.write(nack)
				return
			}
		}
		m.ackID(v.ID)
		m.observed(Received{Instance: v.I, Name: v.C, Data: v.D})
	case *protocol.Simple:
		m.mu.Lock()
		switch v.T {
		case protocol.TSleep:
			m.asleep = true
		case protocol.TWake:
			m.asleep = false
		}
		m.mu.Unlock()
		m.ackID(v.ID)
		if v.T == protocol.TSleep || v.T == protocol.TWake {
			m.observed(Received{Name: string(v.T)})
		}
	case *protocol.Identify:
		m.ackID(v.ID)
	case *protocol.Wiring:
		m.handleWiring(v)
	}
}

func (m *Module) handleWiring(v *protocol.Wiring) {
	m.mu.Lock()
	check, current := m.OnWiring, m.Wiring
	m.mu.Unlock()
	if check == nil {
		ref := v.ID
		m.write(&protocol.Err{T: protocol.TErr, Code: protocol.ErrUnknownType, Msg: "this module takes no wiring", Ref: &ref})
		return
	}
	if v.D == nil {
		if current.C == nil {
			current.C = []protocol.WiringEntry{}
		}
		m.write(&protocol.Wiring{T: protocol.TWiring, ID: v.ID, D: &current})
		return
	}
	caps, nack := check(*v.D)
	if nack != nil {
		nack.T, nack.ID = protocol.TNack, v.ID
		m.write(nack)
		return
	}
	m.mu.Lock()
	m.Wiring, m.Caps = *v.D, caps
	m.mu.Unlock()
	m.ackID(v.ID)
	m.Flash("") // stored: the module restarts with the new capabilities
}

// Emit sends an event; before `ready` it is queued (spec 01 §7). data may be nil.
func (m *Module) Emit(instance, event string, data any) error {
	var raw json.RawMessage
	if data != nil {
		b, err := json.Marshal(data)
		if err != nil {
			return err
		}
		raw = b
	}
	m.mu.Lock()
	n := m.nextN
	m.nextN++
	line, err := protocol.Encode(&protocol.Evt{T: protocol.TEvt, I: instance, E: event, N: n, TS: m.nowLocked(), D: raw})
	if err != nil {
		m.mu.Unlock()
		return err
	}
	if m.pending == nil {
		m.pending = map[uint32][]byte{}
	}
	m.pending[n] = line
	m.order = append(m.order, n)
	if len(m.order) > 64 {
		m.order = m.order[len(m.order)-64:]
	}
	ready := m.ready
	m.mu.Unlock()
	if ready {
		m.writeLine(line)
	}
	return nil
}

// Status reports a capability's health.
func (m *Module) Status(instance, status, msg string) {
	m.write(&protocol.Status{T: protocol.TStatus, I: instance, S: status, Msg: msg})
}

// Log sends a log line.
func (m *Module) Log(level, text string) {
	m.write(&protocol.Log{T: protocol.TLog, L: level, M: text})
}

// Ready reports whether the server answered with `ready`; Adopted whether it said adopted.
func (m *Module) Ready() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ready
}

func (m *Module) Adopted() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.adopted
}

// Config returns the merged config of an instance ("" = module level).
func (m *Module) Config(instance string) map[string]json.RawMessage {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]json.RawMessage{}
	for k, v := range m.config[instance] {
		out[k] = v
	}
	return out
}

// Commands returns the commands received so far.
func (m *Module) Commands() []Received {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Received(nil), m.commands...)
}

// Pending returns the number of unacknowledged events.
func (m *Module) Pending() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.pending)
}

// --- helpers --------------------------------------------------------------------------

func (m *Module) announce() {
	m.mu.Lock()
	fw, upd, list, wr := m.FWVersion, m.Update, append([]Cap(nil), m.Caps...), m.OnWiring != nil
	m.mu.Unlock()
	if upd == "" {
		upd = "none"
	}
	wrFlag := 0
	if wr {
		wrFlag = 1
	}
	caps := make([]protocol.CapEntry, 0, len(list))
	for _, c := range list {
		e := protocol.CapEntry{I: c.Instance, C: c.ID, CV: c.Version}
		if c.CanWake {
			e.W = 1
		}
		if c.Params != nil {
			e.P = protocol.MustPayload(c.Params)
		}
		caps = append(caps, e)
	}
	m.write(&protocol.Announce{
		T: protocol.TAnnounce, V: protocol.Version, UID: m.UID, TS: m.now(),
		FW: protocol.Firmware{Name: m.FWName, Ver: fw}, MF: m.Manifest, HW: m.Hardware, Upd: upd,
		Wr: wrFlag, Caps: caps,
	})
}

func (m *Module) mergeConfig(instance string, d json.RawMessage) {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(d, &keys); err != nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.config[instance] == nil {
		m.config[instance] = map[string]json.RawMessage{}
	}
	for k, v := range keys {
		m.config[instance][k] = v
	}
}

func (m *Module) ackID(id uint32) { m.write(&protocol.Ack{T: protocol.TAck, ID: &id}) }

func (m *Module) now() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.nowLocked()
}

func (m *Module) nowLocked() int64 {
	if m.start.IsZero() {
		return 0
	}
	return time.Since(m.start).Microseconds()
}

func (m *Module) write(msg protocol.Message) {
	line, err := protocol.Encode(msg)
	if err != nil {
		panic(fmt.Sprintf("virtual module: %v", err))
	}
	m.writeLine(line)
}

func (m *Module) writeLine(line []byte) {
	m.mu.Lock()
	w := m.w
	m.mu.Unlock()
	if w != nil {
		_, _ = w.Write(line)
	}
}
