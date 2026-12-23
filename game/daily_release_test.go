package game

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/signal-k/haphazard-martians/engine"
)

func TestDailyWeekRoutes(t *testing.T) {
	start := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	hashes := map[uint64]bool{}
	art := map[uint64]bool{}
	for i := 0; i < 7; i++ {
		date := start.AddDate(0, 0, i).Format("2006-01-02")
		t.Run(date, func(t *testing.T) {
			m, ok := DailyMissionFor(date)
			if !ok || m.Level.ID != 139+i || len(m.Level.Features) == 0 || m.Story == "" {
				t.Fatalf("mission %+v", m)
			}
			l := BuildLevel(m.Level)
			hash := TerrainHash(l)
			if hashes[hash] {
				t.Fatal("duplicate course")
			}
			hashes[hash] = true
			for frame := 0; frame < 3; frame++ {
				rec := engine.NewRecorder()
				drawDailyArt(rec, m, frame, 0, 0, 1)
				if art[rec.Hash()] {
					t.Fatal("repeated illustration")
				}
				art[rec.Hash()] = true
			}
			if dailyPayout(m, "2026-12-27") != 0 || dailyPayout(m, date) != dailyBaseCredits+m.Credits || dailyPayout(m, "2027-01-04") != dailyBaseCredits {
				t.Fatal("reward window")
			}
			ses := NewSession(l)
			ses.Design = Design{Cells: []Cell{{4, 1, KFrame}, {5, 1, KMast}, {6, 1, KFrame}, {4, 0, KGripMotor}, {5, 0, KWheel}, {6, 0, KGripMotor}}}
			if i == 1 || i == 5 {
				ses.Design.Set(5, 0, KGripMotor)
			}
			if errs := ses.Problems(); len(errs) > 0 {
				t.Fatal(errs)
			}
			r := NewRun(l, ses.Design)
			r.Speed = DriveSpeed
			for r.Time < 55 && r.Outcome == Running {
				r.Step(engine.FixedDT, 1)
			}
			t.Logf("time %.1f samples %d/%d", r.Time, r.SamplesGot(), len(l.Samples))
			if r.Outcome != Won || r.SamplesGot() != len(l.Samples) {
				t.Errorf("course outcome %v at %.1f", r.Outcome, r.BestX)
			}
		})
	}
}

func TestDailyStockAndLedger(t *testing.T) {
	old := Today
	Today = func() string { return "2026-12-23" }
	t.Cleanup(func() { Today = old })
	h := newHarness(t)
	yesterday, _ := DailyMissionFor("2026-12-22")
	today, _ := DailyMissionFor(Today())
	for i := 0; i < 2; i++ {
		ses := newDailySession(h.h, yesterday)
		ses.Design = Design{Cells: []Cell{{0, 0, KGripMotor}, {0, 1, KMast}}}
		h.g.Load(SceneResult, &ResultArg{Session: ses, Outcome: Won, Stars: 1})
		h.frames(2, engine.Input{})
		next := newDailySession(h.h, today)
		if next.Stock[KGripMotor] != 1 || next.StockValue() != 0 || newDailySession(h.h, yesterday).Stock[KGripMotor] != 0 {
			t.Fatal("stock not isolated")
		}
		next.Design = Design{Cells: []Cell{{0, 0, KGripMotor}, {1, 0, KGripMotor}, {1, 1, KMast}}}
		if next.StockValue() != 6 || next.Budget() != today.Level.Credits+6 || next.Level.PartLimit(KGripMotor) != today.Level.PartLimit(KGripMotor) {
			t.Fatal("overcredited or changed kit")
		}
		next.Design = Design{}
		if next.StockValue() != 0 || LoadProgress(h.h).DailyCredits != dailyBaseCredits {
			t.Fatal("stock converted to currency")
		}
	}
}

func TestDailyPreviewAndReplay(t *testing.T) {
	old := Today
	Today = func() string { return "2026-12-23" }
	t.Cleanup(func() { Today = old })
	for _, date := range []string{"2026-12-22", "2026-12-23"} {
		h := newHarness(t)
		m, _ := DailyMissionFor(date)
		h.g.Load(SceneDaily, dailyCalendarDate(date))
		h.frames(2, engine.Input{})
		bonus := 0
		if date == Today() {
			bonus = m.Reward.Credits
		}
		want := fmt.Sprintf("2 base + %d day bonus = %d credits", bonus, 2+bonus)
		if !strings.Contains(sceneText(h), want) {
			t.Fatal(sceneText(h))
		}
		for i := 0; i < 2; i++ {
			h.g.Load(SceneResult, &ResultArg{Session: newDailySession(h.h, m), Outcome: Won, Stars: 1})
			h.frames(2, engine.Input{})
			if i == 1 {
				want = "Replay +0 credits"
			}
			if !strings.Contains(sceneText(h), want) || LoadProgress(h.h).DailyCredits != bonus+2 {
				t.Fatal(sceneText(h))
			}
		}
	}
}

type bayHeaderProbe struct {
	nullR
	t          *testing.T
	start, end float64
}

func (r *bayHeaderProbe) Text(msg string, x, y, size float64, c engine.Color, a engine.Align) {
	y += engine.Overscan.Y
	if a == engine.AlignLeft && y < 64 && (msg == "Dust Devil" || strings.HasPrefix(msg, "Pick a part")) {
		if x < r.start || x+textW(msg, size) > r.end {
			r.t.Fatalf("header %q outside %.0f..%.0f", msg, r.start, r.end)
		}
	}
	if strings.HasPrefix(msg, "Try:") && y < 108 && engine.Overscan.Y > 128 {
		r.t.Fatal("coaching hidden by header")
	}
}
func TestDailyBuilderControls(t *testing.T) {
	old := engine.Overscan
	t.Cleanup(func() { engine.Overscan = old })
	for _, y := range []float64{0, 760} {
		engine.Overscan = engine.V(0, y)
		h := newHarness(t)
		m, _ := DailyMissionFor("2026-12-23")
		ses := newDailySession(h.h, m)
		h.g.Load(SceneBuild, ses)
		h.frames(2, engine.Input{})
		brief, test := h.button("Mission briefing"), h.button("Test")
		if y > 0 && (brief.H < 86 || test.H < 86 || h.button("GO").H < 86) {
			t.Fatal("small portrait target")
		}
		probe := &bayHeaderProbe{t: t, start: brief.X + brief.W, end: test.X}
		h.g.Draw(probe)
		ses.Last = Cause{What: "Beached", Fix: "Lower the wheels."}
		ses.lastDesign = designKey(ses.Design)
		h.g.Draw(probe)
	}
}

func TestDailyScrapRetainsParts(t *testing.T) {
	h := newHarness(t)
	m, _ := DailyMissionFor("2026-12-22")
	ses := newDailySession(h.h, m)
	ses.Design = StarterDesign()
	before := designKey(ses.Design)
	h.g.Load(SceneResult, &ResultArg{Session: ses, Outcome: Scrapped})
	h.frames(2, engine.Input{})
	if msg := sceneText(h); !strings.Contains(msg, "Retry keeps your design") || strings.Contains(msg, "parts are gone") {
		t.Fatal(msg)
	}
	for _, name := range []string{"Retry daily mission", "Back to Daily Missions"} {
		b := h.button(name)
		if b.W-b.H < textW(name, sizeBody+1) {
			t.Fatal("clipped action", name)
		}
	}
	h.clickButton("Retry daily mission")
	if h.g.Scene().Name != SceneBuild || designKey(ses.Design) != before {
		t.Fatal("scrapping changed the build")
	}
}
