package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/signal-k/haphazard-martians/engine"
)

func TestResultDisplaysActualValuesOnFirstFrame(t *testing.T) {
	old := engine.Overscan
	defer func() { engine.Overscan = old }()
	l := GetLevel(2)
	score := ScoreFor(l, true, 3, 18.3)
	for _, portrait := range []bool{false, true} {
		engine.Overscan = engine.V(0, 0)
		if portrait {
			engine.Overscan = engine.V(0, 768)
		}
		h := newHarness(t)
		ses := NewSessionFor(h.h, l)
		ses.Design = StarterDesign()
		ra := &ResultArg{Session: ses, Recorded: true, Outcome: Won, Name: "Test rover",
			Objectives: StarFinish | StarGoal, Stars: 2, Distance: 100, Time: 18.3,
			Samples: 3, Total: 3, Score: score, TopSpeed: 7.6, MaxAir: 0.3}
		h.g.Load(SceneResult, ra)
		h.frames(1, engine.Input{})
		immediate := sceneText(h)
		h.frames(120, engine.Input{})
		settled := sceneText(h)
		if immediate != settled {
			t.Fatalf("result changed after display, portrait=%t\n%s\n%s", portrait, immediate, settled)
		}
		for _, value := range []string{fmt.Sprint(score.Total()), GradeFor(l, ra).Letter} {
			if !strings.Contains(immediate, value) {
				t.Fatalf("missing actual value %q: %s", value, immediate)
			}
		}
		if !portrait {
			for _, value := range []string{"100 m", fmt.Sprintf("+%d", score.Finish), fmt.Sprintf("+%d", score.Samples), fmt.Sprintf("+%d", score.Time)} {
				if !strings.Contains(immediate, value) {
					t.Fatalf("missing immediate value %q: %s", value, immediate)
				}
			}
		}
	}
}

func TestRunHUDLabelsSampleCountNotAwardStars(t *testing.T) {
	old := engine.Overscan
	defer func() { engine.Overscan = old }()
	for _, portrait := range []bool{false, true} {
		engine.Overscan = engine.V(0, 0)
		if portrait {
			engine.Overscan = engine.V(0, 768)
		}
		h := newHarness(t)
		ses := NewSessionFor(h.h, GetLevel(2))
		ses.Design = StarterDesign()
		h.g.Load(SceneRun, ses)
		h.frames(1, engine.Input{})
		got := strings.ToLower(sceneText(h))
		if !strings.Contains(got, "samples 0/3") && !strings.Contains(got, "0/3 samples") {
			t.Fatalf("no labeled sample count, portrait=%t: %s", portrait, got)
		}
	}
}

func TestBlankCampaignBayRetainsMissionObjective(t *testing.T) {
	old := engine.Overscan
	defer func() { engine.Overscan = old }()
	for _, portrait := range []bool{false, true} {
		engine.Overscan = engine.V(0, 0)
		if portrait {
			engine.Overscan = engine.V(0, 768)
		}
		h := newHarness(t)
		ses := NewSessionFor(h.h, GetLevel(2))
		h.g.Load(SceneBuild, ses)
		h.frames(1, engine.Input{})
		got := sceneText(h)
		for _, want := range []string{"Rolling Plains", "100m", "3 samples", "par 18s"} {
			if !strings.Contains(got, want) {
				t.Fatalf("missing %q portrait=%t: %s", want, portrait, got)
			}
		}
	}
}
