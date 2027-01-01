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
func TestMapMoonsAreDistinctReadableAndWithinMap(t *testing.T) {
	for _, ch := range Chapters {
		if !ch.IsMoon() {
			continue
		}
		rad := moonRad(&ch)
		c := placePos(&ch)
		p := pinPos(&ch)
		if rad < 26 || p.Y-mapPin-4 < 64 || c.X-rad < 0 || c.X+rad > ScreenW || c.Y+rad+40 > mapPanel {
			t.Fatalf("unreadable map body %s: radius %.1f centre %+v pin %+v", ch.Name, rad, c, p)
		}
	}
	// The sphere branch must draw circles without the polygon silhouette
	// used for the smaller irregular Martian moons.
	moon, phobos := engine.NewRecorder(), engine.NewRecorder()
	drawMoon(moon, engine.V(100, 100), moonRad(&Chapters[5]), Bodies["moon"], 4)
	drawMoon(phobos, engine.V(100, 100), moonRad(&Chapters[3]), Bodies["phobos"], 4)
	if moon.Hash() == phobos.Hash() {
		t.Fatal("moon render matches asteroid silhouette")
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
