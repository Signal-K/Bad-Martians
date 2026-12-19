package game

import (
	"testing"

	"github.com/signal-k/haphazard-martians/engine"
)

func TestDesktopEnterTestsThenLaunchesAndMouseBuildStillWorks(t *testing.T) {
	h := newHarness(t)
	ses := NewSessionFor(h.h, GetLevel(1))
	ses.Design = StarterDesign()
	h.g.Load(SceneBuild, ses)
	h.frames(2, engine.Input{})

	// Mouse drag from the parts tray onto the grid still places the part.
	before := len(ses.Design.Cells)
	tray := h.button("Motor wheel")
	h.drag(engine.V(tray.X+tray.W/2, tray.Y+tray.H/2), cellCentre(4, 0))
	if len(ses.Design.Cells) != before+1 {
		t.Fatalf("mouse drag placed %d cells, expected %d", len(ses.Design.Cells), before+1)
	}

	h.frames(1, engine.Input{Enter: true, UIBlocked: true})
	if h.g.Scene().Name != SceneBuild {
		t.Fatal("Enter in a host text field must not activate the builder")
	}
	h.frames(1, engine.Input{Enter: true})
	if h.g.Scene().Name != SceneBuild {
		t.Fatalf("first Enter should test the rover, scene=%s", h.g.Scene().Name)
	}
	h.frames(1, engine.Input{Enter: true})
	if h.g.Scene().Name != SceneLaunch {
		t.Fatalf("second Enter should launch contextually, scene=%s", h.g.Scene().Name)
	}
}

func TestDesktopRetryKeyReturnsToCampaignAndDailyBuild(t *testing.T) {
	for _, daily := range []bool{false, true} {
		t.Run(map[bool]string{false: "campaign", true: "daily"}[daily], func(t *testing.T) {
			h := newHarness(t)
			ses := NewSessionFor(h.h, GetLevel(1))
			if daily {
				m, ok := DailyMissionFor("2026-12-08")
				if !ok {
					t.Fatal("daily fixture missing")
				}
				ses = newDailySession(h.h, m)
			}
			h.g.Load(SceneResult, &ResultArg{Session: ses, Outcome: Fell, Recorded: true})
			h.frames(2, engine.Input{})
			h.frames(1, engine.Input{Retry: true, UIBlocked: true})
			if h.g.Scene().Name != SceneResult {
				t.Fatal("R in a host text field must not activate retry")
			}
			h.frames(1, engine.Input{Retry: true})
			if h.g.Scene().Name != SceneBuild {
				t.Fatalf("R should retry into builder, scene=%s", h.g.Scene().Name)
			}
			if daily && ses.DailyDate != "2026-12-08" {
				t.Fatalf("daily retry lost mission date: %q", ses.DailyDate)
			}
		})
	}
}

func TestDesktopActiveRunRRetriesSameSessionButNotFromHostDialog(t *testing.T) {
	h := newHarness(t)
	ses := NewSessionFor(h.h, GetLevel(1))
	ses.Design = StarterDesign()
	h.g.Load(SceneRun, ses)
	h.frames(2, engine.Input{})
	first := h.g.Scene()
	h.frames(1, engine.Input{Retry: true, UIBlocked: true})
	h.frames(1, engine.Input{})
	if h.g.Scene() != first {
		t.Fatal("R in a host dialog should leave the active drive alone")
	}
	h.frames(1, engine.Input{Retry: true})
	h.frames(1, engine.Input{})
	if h.g.Scene() == first || h.g.Scene().Name != SceneRun {
		t.Fatal("R should restart the active drive")
	}
}
