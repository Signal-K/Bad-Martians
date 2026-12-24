package game

import (
	"encoding/json"
	"github.com/signal-k/haphazard-martians/engine"
	"math"
	"testing"
)

func TestTrainingTrialsRealDriveAndReplay(t *testing.T) {
	times := map[int]bool{}
	for _, tr := range TrainingTrials {
		l := BuildLevel(tr.Level)
		if tr.Level.ID < 826 {
			for _, h := range l.Terrain.H {
				if h != 0 {
					t.Fatalf("%s not flat", tr.Title)
				}
			}
		}
		if e := tr.Design.Validate(tr.Level.Credits); len(e) > 0 {
			t.Fatalf("%s illegal: %v", tr.Title, e)
		}
		run := NewRun(l, tr.Design)
		run.Speed = DriveSpeed
		rec := &InputRecorder{}
		for i := 0; i < 4000 && run.Outcome == Running; i++ {
			th, _ := rec.Next(1, 0)
			run.Step(engine.FixedDT, th)
		}
		t.Logf("%s: %v time %.2f speed %.2f scrapes %d dist %.1f", tr.Title, run.Outcome, run.Time, run.TopSpeed, run.Scrapes, run.Progress())
		if run.Outcome != Won {
			t.Errorf("%s failed: %v", tr.Title, run.Diagnose())
			continue
		}
		if tr.Level.ID < 826 {
			times[int(math.Round(run.Time*10))] = true
		}
		raw, _ := json.Marshal(tr.Design.Cells)
		claim := RunClaim{Level: l.ID, Won: true, Stars: run.Stars(), Objectives: run.Objectives(), RulesVersion: TrainingRunVersion, Time: math.Round(run.Time*10) / 10, Samples: run.SamplesGot(), Score: run.Score().Total(), Cost: tr.Design.Cost(), Design: raw, Inputs: rec.Encode()}
		if err := CheckRun(claim); err != "" {
			t.Errorf("%s replay rejected: %s", tr.Title, err)
		}
		claim.Inputs = ""
		if CheckRun(claim) == "" {
			t.Error("forged completion accepted")
		}
	}
	if len(times) < 3 {
		t.Errorf("expected distinguishable real finish times; got %v", times)
	}
}

func TestTrainingPlayerFlowAndNoRepeatReward(t *testing.T) {
	h := newHarness(t)
	h.g.Load(SceneMap, nil)
	h.frames(2, engine.Input{})
	h.clickButton("Driving school")
	if h.g.Scene().Name != SceneTraining {
		t.Fatal("training entry failed")
	}
	h.clickButton("Drive this rover")
	if h.g.Scene().Name != SceneRun {
		t.Fatal("drive entry failed")
	}
	for i := 0; i < 60*60 && h.g.Scene().Name == SceneRun; i++ {
		h.g.Tick(engine.FixedDT, engine.Input{Right: true})
	}
	h.frames(2, engine.Input{})
	if h.g.Scene().Name != SceneResult {
		t.Fatal("course did not finish")
	}
	p := LoadProgress(h.h)
	if p.TrainingCount(false) != 1 || len(p.Levels) != 0 || p.DailyCredits != 0 || p.HasPart(KGripMotor) {
		t.Fatalf("incorrect local award: %+v", p)
	}
	h.clickButton("Drive again")
	for i := 0; i < 60*60 && h.g.Scene().Name == SceneRun; i++ {
		h.g.Tick(engine.FixedDT, engine.Input{Right: true})
	}
	h.frames(2, engine.Input{})
	p = LoadProgress(h.h)
	if p.TrainingCount(false) != 1 {
		t.Fatal("repeat counted twice")
	}
	p.TrainingVerified = map[int]bool{}
	for id := 821; id <= 825; id++ {
		p.TrainingVerified[id] = true
	}
	p.Save(h.h)
	if p.TrainingCount(true) != 5 || !p.HasPart(KGripMotor) || len(scrapbookCards(p)) != 1 {
		t.Fatal("verified certificate must award exactly one preset")
	}
	p.RecordTraining(821, 20, 4)
	if len(scrapbookCards(p)) != 1 || p.DailyCredits != 0 {
		t.Fatal("replay minted rewards")
	}
}
