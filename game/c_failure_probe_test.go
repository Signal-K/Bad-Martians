package game

import "testing"

// The observed retry route is a genuine physics challenge, not a forced timer
// or fabricated failure. A long single-motor design stalls; a compact twin
// motor rover clears exactly the same level through the normal input sim.
func TestCFailureDesignAndImprovedRover(t *testing.T) {
	l := GetLevel(1)
	ds := referenceDesigns()
	first := drive(l, ds["longw"], 120)
	if first.Outcome == Won || first.Progress() > .25 {
		t.Fatal("expected long single motor to stall")
	}
	second := drive(l, ds["low"], 120)
	if second.Outcome != Won {
		t.Fatal("compact twin motor failed")
	}
}
