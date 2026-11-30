package main

import (
	"bytes"
	"context"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Humbarrt/kicker/server/internal/modules/session"
	"github.com/Humbarrt/kicker/server/internal/modules/virtual"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) take() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.b.String()
	s.b.Reset()
	return out
}

// `wiring` in kicker monitor (spec 11 §6), against the virtual generic module.
func TestMonitorWiring(t *testing.T) {
	server, module := net.Pipe()
	t.Cleanup(func() { server.Close(); module.Close() })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = virtual.GenericModule("G1").Run(ctx, module) }()
	ready := make(chan struct{}, 4)
	sess := session.New(server, session.Options{CommandWait: 50 * time.Millisecond, OnEvent: func(e session.Event) {
		if _, ok := e.(session.Announced); ok {
			select {
			case ready <- struct{}{}:
			default:
			}
		}
	}})
	go func() { _ = sess.Run(ctx) }()
	<-ready
	buf := &syncBuffer{}
	out := &printer{w: buf}

	runCommand(ctx, sess, "wiring", out)
	if got := buf.take(); !strings.Contains(got, "not wired yet") {
		t.Errorf("empty: %q", got)
	}
	runCommand(ctx, sess, `wiring {"c":[{"type":"goal_gate","i":"a","pins":{"in":2},"o":{"level":"high"}}]}`, out)
	if got := buf.take(); !strings.Contains(got, "stored – the module restarts") {
		t.Errorf("set: %q", got)
	}
	runCommand(ctx, sess, "wiring", out)
	if got := buf.take(); !strings.Contains(got, `a: goal_gate in=GP2 {"level":"high"}`) {
		t.Errorf("show: %q", got)
	}
	runCommand(ctx, sess, `wiring {"c":[{"type":"goal_gate","i":"a","pins":{"in":16}}]}`, out)
	if got := buf.take(); !strings.Contains(got, "nack bad_pin") {
		t.Errorf("refused: %q", got)
	}
	runCommand(ctx, sess, `wiring {"c":[{"type":"goal_gate","i":"a","pin":{"in":2}}]}`, out)
	if got := buf.take(); !strings.Contains(got, "usage: wiring") {
		t.Errorf("typo: %q", got)
	}
}
