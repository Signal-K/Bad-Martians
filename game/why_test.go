package game

import (
	"strings"
	"testing"

	"github.com/signal-k/haphazard-martians/engine"
)

// driveUntilStopped drives at full throttle until the run ends or the Restart
// offer appears.
func driveUntilStopped(l *Level, d Design) *Run {
	r := NewRun(l, d)
	for r.Time < 120 && r.Outcome == Running && !r.IsStuck() {
		r.Step(1.0/60, 1)
	}
	return r
}

// Every way a rover stops is named, with the reason and what to change, so a
// failure teaches the player something about the parts.
func TestFailuresExplainWhy(t *testing.T) {
	for _, c := range []struct {
		name  string
		level int
		d     Design
		want  string // in Cause.What
		blame Kind   // a culprit is this kind ("" for none required)
	}{
		{"motor above the frame", 1, Design{Cells: []Cell{{0, 0, KFrame}, {1, 0, KFrame}, {2, 0, KFrame}, {1, 1, KMotor}, {2, 1, KMast}}}, "Beached", KMotor},
		{"motor above free wheels", 1, Design{Cells: []Cell{{0, 0, KWheel}, {1, 0, KFrame}, {2, 0, KWheel}, {1, 1, KMotor}, {2, 1, KMast}}}, "Only free wheels", KMotor},
		{"frame on the ground", 1, Design{Cells: []Cell{{0, 0, KFrame}, {1, 0, KFrame}, {2, 0, KMotor}, {1, 1, KMast}}}, "frame is dragging", KFrame},
		{"tower", 1, Design{Cells: []Cell{{0, 0, KMotor}, {0, 1, KFrame}, {0, 2, KFrame}, {0, 3, KMast}}}, "tipped", ""},
		{"short over a crevasse", 5, StarterDesign(), "crevasse", ""},
		{"one motor in sand", 8, StarterDesign(), "sand", ""},
		{"one motor up a sandy hill", 16, StarterDesign(), "no grip", KMotor},
	} {
		r := driveUntilStopped(GetLevel(c.level), c.d)
		if r.Outcome == Won {
			t.Fatalf("%s: expected a failure on mission %d", c.name, c.level)
		}
		why := r.Diagnose()
		if !strings.Contains(why.What, c.want) || why.Why == "" || why.Fix == "" {
			t.Errorf("%s: got %+v, want What containing %q and a reason and a fix", c.name, why, c.want)
		}
		if c.blame != "" {
			found := false
			for _, i := range why.Culprits {
				found = found || r.Rover.Cells[i].K == c.blame
			}
			if !found {
				t.Errorf("%s: the %s should be marked to blame, culprits %v", c.name, c.blame, why.Culprits)
			}
		}
		// the bay keeps the cause, with the cells to mark, until the rover changes
		ses := NewSession(GetLevel(c.level))
		ses.Design = c.d
		ses.NoteFailure(r)
		if got, cells := ses.LastFailure(); got.What != why.What || len(cells) != len(why.Culprits) {
			t.Errorf("%s: bay lost the cause: %+v %v", c.name, got, cells)
		}
		ses.Design.Set(5, 4, KFrame)
		if got, _ := ses.LastFailure(); !got.Empty() {
			t.Errorf("%s: cause should clear once the rover is changed", c.name)
		}
	}
}

// Scrapping freezes the cause from before the blast, not the flying debris.
func TestScrapKeepsTheCause(t *testing.T) {
	r := driveUntilStopped(GetLevel(1), Design{Cells: []Cell{{0, 0, KFrame}, {1, 0, KFrame}, {2, 0, KFrame}, {1, 1, KMotor}, {2, 1, KMast}}})
	before := r.Diagnose()
	r.Scrap()
	for i := 0; i < 60; i++ {
		r.Debris(1.0 / 60)
	}
	if got := r.Diagnose(); got.What != before.What || strings.Join(got.Contributors, "|") != strings.Join(before.Contributors, "|") {
		t.Fatalf("cause changed after the scrap: %+v -> %+v", before, got)
	}
}

func TestRecentCauseEvidenceCombinesDeduplicatesAndExpires(t *testing.T) {
	r := &Run{Time: 10}
	for i := 0; i < 5; i++ {
		r.causeWindow = append(r.causeWindow,
			causeSample{At: 9.2 + float64(i)*0.05, What: "Frame dragging", Culprits: []int{3}},
			causeSample{At: 9.2 + float64(i)*0.05, What: "Drive wheels slipping", Culprits: []int{7}},
			causeSample{At: 6.8, What: "Navcam mast dragging", Culprits: []int{9}})
	}
	got := r.withRecentContributors(Cause{What: "Rover stopped at a step"})
	if want := []string{"Frame dragging", "Drive wheels slipping"}; strings.Join(got.Contributors, "|") != strings.Join(want, "|") {
		t.Fatalf("contributors %v, want %v", got.Contributors, want)
	}
	if len(got.Culprits) != 2 || got.Culprits[0] != 3 || got.Culprits[1] != 7 {
		t.Fatalf("contributor culprit indices not deduplicated: %v", got.Culprits)
	}
}

func TestRecentCauseEvidenceDoesNotRepeatPrimarySymptom(t *testing.T) {
	r := &Run{Time: 2}
	for i := 0; i < 5; i++ {
		r.causeWindow = append(r.causeWindow, causeSample{At: 1.5, What: "Frame dragging", Culprits: []int{2}})
	}
	got := r.withRecentContributors(Cause{What: "A frame is dragging on the ground."})
	if len(got.Contributors) != 0 {
		t.Fatalf("primary symptom was repeated as a contributor: %v", got.Contributors)
	}
}

func TestMomentumWarningHysteresisAndRecovery(t *testing.T) {
	var h momentumHint
	if h.Update(true, 0.7) {
		t.Fatal("warning appeared before the hold delay")
	}
	if !h.Update(true, 0.11) {
		t.Fatal("persistent low momentum did not show warning")
	}
	if !h.Update(true, 0.5) {
		t.Fatal("warning flickered during persistent low momentum")
	}
	if !h.Update(false, 0.2) || h.Update(false, 0.16) {
		t.Fatal("warning did not clear with recovery hysteresis")
	}
	if h.Update(true, 0.2) {
		t.Fatal("recovery did not reset the early warning timer")
	}
}

func TestRunSceneShowsBriefWarningThenFrozenScrapDebrief(t *testing.T) {
	h := newHarness(t)
	ses := NewSessionFor(h.h, GetLevel(1))
	ses.Design = Design{Cells: []Cell{{0, 0, KFrame}, {1, 0, KFrame}, {2, 0, KFrame}, {1, 1, KMotor}, {2, 1, KMast}}}
	h.g.Load(SceneRun, ses)
	h.frames(2, engine.Input{})
	h.frames(90, engine.Input{Right: true})
	var r textR
	h.g.Draw(&r)
	if !strings.Contains(strings.Join(r.texts, "\n"), "Losing momentum") {
		t.Fatal("persistent stall did not show the short early warning")
	}
	h.frames(96, engine.Input{Right: true})
	r = textR{}
	h.g.Draw(&r)
	stuckText := strings.Join(r.texts, "\n")
	if !strings.Contains(stuckText, "Stuck") || strings.Contains(stuckText, "Why it stopped") || h.button("Restart").Hidden {
		t.Fatal("confirmed stuck state did not leave the existing restart available")
	}
	h.clickButton("Restart")
	h.frames(170, engine.Input{})
	if h.g.Scene().Name != SceneResult {
		t.Fatalf("voluntary scrap did not finish into a debrief: %s", h.g.Scene().Name)
	}
	r = textR{}
	h.g.Draw(&r)
	got := strings.Join(r.texts, "\n")
	if !strings.Contains(got, "Drive debrief") || !strings.Contains(got, "OUTCOME") || !strings.Contains(got, "WHY") || !strings.Contains(got, "TRY NEXT") {
		t.Fatalf("scrap debrief does not separate outcome, cause and next try: %s", got)
	}
}

type positionedText struct {
	nullR
	y     []float64
	lines []string
}

func (r *positionedText) Text(s string, _, y, _ float64, _ engine.Color, _ engine.Align) {
	r.y = append(r.y, y)
	r.lines = append(r.lines, s)
}

func TestFailureDebriefCopyFitsItsPanel(t *testing.T) {
	r := &positionedText{}
	drawFailure(r, Cause{
		What:         "The rover tipped onto its side after losing traction near an uneven stretch.",
		Why:          "Its tall, narrow build raises the centre of mass; slipping motor wheels could not recover its balance while the frame dragged over rough ground.",
		Fix:          "Build it lower and longer, put wheels at both ends of the bottom row, and leave off parts the rover does not need.",
		Contributors: []string{"Frame dragging", "Navcam mast dragging", "Drive wheels slipping"},
	}, 28, 124, 520, 310)
	for _, y := range r.y {
		if y > 124+310 {
			t.Fatalf("debrief text at y=%.1f exceeds the panel bottom", y)
		}
	}
	if !strings.Contains(strings.Join(r.lines, "\n"), "TRY NEXT") {
		t.Fatal("compact debrief lost its build advice")
	}
}
