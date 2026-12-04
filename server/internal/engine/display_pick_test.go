package engine

import "testing"

// The displays of both sides get the same pick for an animation they both play, and another
// pick for the next event (spec 12 §4.3).
func TestAnimationsPick(t *testing.T) {
	g := &Game{}
	out := animations(g, []Event{{Seq: 4, Type: EvGameStarted}})
	if len(out) != 2 {
		t.Fatalf("got %v", out)
	}
	h, a := out[0].(Animate), out[1].(Animate)
	if h.Pick == 0 || h.Pick != a.Pick || h.Name != AnimKickoff {
		t.Errorf("kickoff picks %+v %+v", h, a)
	}
	next := animations(g, []Event{{Seq: 9, Type: EvGameStarted}})[0].(Animate)
	if next.Pick == h.Pick {
		t.Errorf("the next kickoff got the same pick %d", next.Pick)
	}
}
