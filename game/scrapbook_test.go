package game

import (
	"github.com/signal-k/haphazard-martians/engine"
	"testing"
)

func TestScrapbookPersistsDistinctDesignsAndPresets(t *testing.T) {
	h := engine.NewMemHost()
	m, _ := DailyMissionFor("2026-12-22")
	ses := newDailySession(h, m)
	ses.Design = StarterDesign()
	ses.Name = "Crab"
	ra := &ResultArg{Session: ses, Outcome: Won, Stars: 2, Time: 22}
	p := LoadProgress(h)
	p.AddRoverCard(ra.card())
	p.AddRoverCard(ra.card())
	ses.Name = "Crab II"
	p.AddRoverCard(ra.card())
	p.Save(h)
	cards := scrapbookCards(LoadProgress(h))
	if len(cards) != 2 {
		t.Fatalf("saved cards = %d", len(cards))
	}
	nextMission, _ := DailyMissionFor("2026-12-23")
	next := newDailySession(h, nextMission)
	if !applyRoverPreset(next, cards[0]) {
		t.Fatalf("preset does not fit: %v", presetProblems(next, cards[0]))
	}
	next.Design.Cells[0].X += 1
	if next.Design.Cells[0].X == cards[0].Design.Cells[0].X {
		t.Fatal("preset mutated original card")
	}
	invalid := cards[0]
	invalid.Design = Design{Cells: []Cell{{0, 0, KFrame}}}
	if applyRoverPreset(next, invalid) {
		t.Fatal("invalid preset accepted")
	}
}
func TestScrapbookLegacySavedRoverStillVisible(t *testing.T) {
	p := &Progress{DailyRovers: map[string]savedDailyRover{"2026-12-22": {Version: 1, Date: "2026-12-22", Name: "Legacy", Design: StarterDesign()}}}
	cards := scrapbookCards(p)
	if len(cards) != 1 || cards[0].Name != "Legacy" || cards[0].Stars != 0 {
		t.Fatalf("legacy migration incorrect: %+v", cards)
	}
}

func TestScrapbookUIFromDailyResult(t *testing.T) {
	old := Today
	Today = func() string { return "2026-12-24" }
	t.Cleanup(func() { Today = old })
	h := newHarness(t)
	m, _ := DailyMissionFor("2026-12-22")
	session := newDailySession(h.h, m)
	session.Design = StarterDesign()
	session.Name = "Saved rover"
	h.g.Load(SceneResult, &ResultArg{Session: session, Outcome: Won, Stars: 2, Recorded: true})
	h.frames(2, engine.Input{})
	h.clickButton("Save rover")
	h.clickButton("Back to Daily Missions")
	h.clickButton("23") // a different daily mission, not replaying the source date
	h.clickButton("Rover scrapbook")
	if h.g.Scene().Name != SceneScrapbook {
		t.Fatalf("scrapbook inaccessible: %s", h.g.Scene().Name)
	}
	h.clickButton("Share postcard")
	if h.count("rover_postcard") != 1 {
		t.Fatal("scrapbook share not emitted")
	}
	h.clickButton("Use preset")
	if h.g.Scene().Name != SceneBuild {
		t.Fatalf("preset did not reach builder: %s", h.g.Scene().Name)
	}
}
