package auth

import (
	"sync"
	"time"
)

// throttle slows down guessing (spec 03 §6): after 5 failures for a key (an IP address or a
// username), every further attempt has to wait 1 s, 2 s, 4 s, … up to 15 min. A success resets it.
type throttle struct {
	mu   sync.Mutex
	m    map[string]*attempts
	free int // failures without delay
	max  time.Duration
}

type attempts struct {
	failures int
	next     time.Time // no attempt before this
	last     time.Time
}

func newThrottle() *throttle {
	return &throttle{m: map[string]*attempts{}, free: 5, max: 15 * time.Minute}
}

// wait returns how long the caller must still wait before trying again (0 = go ahead).
func (t *throttle) wait(now time.Time, keys ...string) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	var d time.Duration
	for _, k := range keys {
		if a := t.m[k]; a != nil && a.next.After(now) {
			d = max(d, a.next.Sub(now))
		}
	}
	return d
}

// begin starts an attempt: if a key still has to wait, it returns how long (and records
// nothing). Otherwise it counts the attempt as a failure right away, before the password or code
// is checked, so attempts sent at the same time can't all slip through before the first one has
// failed. A success takes it back with reset. burst: a key has just reached the delay threshold,
// worth an audit log entry once the attempt has failed ("login failures in bursts").
func (t *throttle) begin(now time.Time, keys ...string) (wait time.Duration, burst bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, k := range keys {
		if a := t.m[k]; a != nil && a.next.After(now) {
			wait = max(wait, a.next.Sub(now))
		}
	}
	if wait > 0 {
		return wait, false
	}
	return 0, t.record(now, keys...)
}

// fail records a failure without an attempt (tests).
func (t *throttle) fail(now time.Time, keys ...string) (burst bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.record(now, keys...)
}

func (t *throttle) record(now time.Time, keys ...string) (burst bool) {
	t.gc(now)
	for _, k := range keys {
		a := t.m[k]
		if a == nil {
			a = &attempts{}
			t.m[k] = a
		}
		a.failures++
		a.last = now
		if over := a.failures - t.free; over >= 0 {
			d := t.max
			if over < 20 {
				d = min(time.Second<<over, t.max)
			}
			a.next = now.Add(d)
			burst = burst || over == 0
		}
	}
	return burst
}

func (t *throttle) reset(keys ...string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, k := range keys {
		delete(t.m, k)
	}
}

// gc forgets keys that have been quiet for a day.
func (t *throttle) gc(now time.Time) {
	if len(t.m) < 1000 {
		return
	}
	for k, a := range t.m {
		if now.Sub(a.last) > 24*time.Hour {
			delete(t.m, k)
		}
	}
}
