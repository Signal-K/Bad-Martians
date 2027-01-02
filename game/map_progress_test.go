package game

import (
	"github.com/signal-k/haphazard-martians/engine"
	"strings"
	"testing"
)

func TestCampaignMapExcludesDailyWins(t *testing.T) {
	h := newHarness(t)
	p := LoadProgress(h.h)
	for _, d := range LevelDefs {
		p.Levels[d.ID] = LevelProgress{Stars: 3, Objectives: 7, Score: 1200}
	}
	// Exact reported case: campaign 69 stars, 23 wins plus 32/21 dailies.
	for i := 0; i < 21; i++ {
		stars := 1
		if i < 11 {
			stars = 2
		}
		p.Levels[Missions[i].Level.ID] = LevelProgress{Stars: stars, Score: 100}
	}
	p.Save(h.h)
	h.g.Load(SceneMap, nil)
	h.frames(2, engine.Input{})
	got := sceneText(h)
	if !strings.Contains(got, "23/23 levels completed") || strings.Contains(got, "stars") {
		t.Fatalf("bad displayed campaign totals: %s", got)
	}
	if strings.Contains(got, "101/69") || strings.Contains(got, "44/23") || strings.Contains(got, "points") {
		t.Fatalf("mixed or meaningless campaign total: %s", got)
	}
	if saved := LoadProgress(h.h); len(saved.Levels) != 44 {
		t.Fatal("daily achievements lost")
	}
}
func TestMapCountIsDistinctCompletedLevels(t *testing.T) {
	h := newHarness(t)
	p := LoadProgress(h.h)
	p.RecordRun(LevelDefs[0].ID, 3, 7, 10, 1200)
	p.RecordRun(LevelDefs[0].ID, 2, 3, 20, 1100)
	p.RecordRun(Missions[0].Level.ID, 3, 7, 10, 1200)
	p.Save(h.h)
	h.g.Load(SceneMap, nil)
	h.frames(2, engine.Input{})
	got := sceneText(h)
	if !strings.Contains(got, "1/23 levels completed") ||
		!strings.Contains(got, "1/10") || !strings.Contains(got, "0/5") ||
		!strings.Contains(got, "0/1") {
		t.Fatalf("bad per-region or campaign display: %s", got)
	}
	h.g.Load(SceneMenu, &Chapters[0])
	h.frames(2, engine.Input{})
	got = sceneText(h)
	if !strings.Contains(got, "1/10 levels completed") || strings.Contains(got, "stars") {
		t.Fatalf("bad level-selector display: %s", got)
	}
}
