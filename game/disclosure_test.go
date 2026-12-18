package game

import (
	"strings"
	"testing"

	"github.com/signal-k/haphazard-martians/engine"
)

// sceneWords is how many words a scene draws on its first frames.
func sceneWords(t *testing.T, h *harness, scene string) int {
	t.Helper()
	if !h.g.OpenStandalone(scene) {
		t.Fatalf("no scene %q", scene)
	}
	h.frames(3, engine.Input{})
	r := &textR{}
	h.g.Draw(r)
	return len(strings.Fields(strings.Join(r.texts, " ")))
}

func TestFirstOpenSkipsToBuild(t *testing.T) {
	h := engine.NewMemHost()
	if !FirstOpen(h) {
		t.Fatal("an empty save is a first open")
	}
	g := engine.NewGame(ScreenW, ScreenH, h)
	Setup(g)
	g.Load(SceneBuild, FirstMissionSession(h))
	if FirstMissionSession(h).Tut == nil {
		t.Fatal("the first open must start the tutorial")
	}
	FinishTutorial(h, nil)
	if FirstOpen(h) {
		t.Fatal("a finished tutorial is a returning player")
	}
}

func TestFirstOpenEndsOnFirstWin(t *testing.T) {
	h := engine.NewMemHost()
	p := LoadProgress(h)
	p.RecordRun(LevelDefs[0].ID, 1, LegacyObjectives(1), 30, 100)
	p.Save(h)
	if FirstOpen(h) {
		t.Fatal("a player with a win is not on a first open")
	}
}

func TestDisclosureTiers(t *testing.T) {
	p := &Progress{Levels: map[int]LevelProgress{}}
	for want, wins := range map[int]int{TierFirst: 0, TierLearning: tierLearningWins, TierFull: tierFullWins} {
		p.Levels = map[int]LevelProgress{}
		for _, d := range LevelDefs[:wins] {
			p.Levels[d.ID] = LevelProgress{Stars: 1}
		}
		if got := DisclosureTier(p); got != want {
			t.Errorf("%d wins: tier %d, want %d", wins, got, want)
		}
	}
}

func TestMapKeepsRecoveryAndDailyEntryVisibleBeforeFirstWin(t *testing.T) {
	h := newHarness(t)
	h.g.Load(SceneMap, nil)
	h.frames(2, engine.Input{})
	r := &textR{}
	h.g.Draw(r)
	text := strings.Join(r.texts, "\n")
	for _, shown := range []string{"Daily Missions", "Account", "Sign in"} {
		if !strings.Contains(text, shown) {
			t.Errorf("a new or signed-out player cannot find %q", shown)
		}
	}
	for _, hidden := range []string{"Expedition", "stars", "Travelled"} {
		if strings.Contains(text, hidden) {
			t.Errorf("a new player's map shows %q", hidden)
		}
	}
	if h.button("Daily Missions") == nil || h.button("Sign in") == nil {
		t.Fatal("daily and account recovery controls must exist on the map")
	}
	h.clickButton("Sign in")
	if h.g.Scene().Name != SceneAccount || h.button("Sign in").Disabled {
		t.Fatal("a signed-out player can open the account sign-in screen")
	}

	// A returning player whose cloud progress has just been restored sees the
	// completed campaign map and retains access to both persistent entry points.
	p := LoadProgress(h.h)
	for _, d := range LevelDefs {
		p.RecordRun(d.ID, 1, LegacyObjectives(1), 30, 100)
	}
	p.Save(h.h)
	h.g.Load(SceneMap, nil)
	h.frames(2, engine.Input{})
	if !strings.Contains(sceneText(h), "Daily Missions") || h.button("Sign in") == nil {
		t.Fatal("restored progress should retain daily and account access")
	}
	if CurrentChapter(LoadProgress(h.h)) != len(Chapters)-1 {
		t.Fatal("the restored save should advance the selected chapter")
	}
}

// Playtest feedback: complexity can be approximated by the amount of text a
// player has to read, so each screen gets a word budget. Raise one only on
// purpose, and with a reason in docs/playtest/feedback-2026-11-26.md.
func TestSceneWordBudgets(t *testing.T) {
	budgets := map[string]int{
		SceneMap:      45, // a new player's map: title, one chapter, one button
		SceneBuild:    70, // the first bay, tutorial line included
		SceneLaunch:   60,
		SceneBriefing: 80,
	}
	for scene, max := range budgets {
		h := newHarness(t)
		n := sceneWords(t, h, scene)
		t.Logf("%s: %d words (budget %d)", scene, n, max)
		if n > max {
			t.Errorf("%s draws %d words, over its budget of %d", scene, n, max)
		}
	}
}
