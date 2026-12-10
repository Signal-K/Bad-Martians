package game

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/signal-k/haphazard-martians/engine"
)

func openDailyCalendar(t *testing.T) *harness {
	t.Helper()
	old := Today
	Today = func() string { return "2026-12-09" }
	t.Cleanup(func() { Today = old })
	h := newHarness(t)
	h.unlockAll()
	h.g.Load(SceneMap, nil)
	h.frames(2, engine.Input{})
	h.clickButton("Daily Missions")
	if h.g.Scene().Name != SceneDaily {
		t.Fatalf("Daily Missions entry opened %q", h.g.Scene().Name)
	}
	return h
}

func dailyDayPoint(day int) engine.Vec2 {
	// December 2026 starts on Tuesday; the calendar uses Monday-first weeks.
	idx := 1 + day - 1
	return engine.V(28+float64(idx%7)*82+39, 164+float64(idx/7)*52+24)
}

func sceneText(h *harness) string {
	r := &textR{}
	h.g.Draw(r)
	return strings.Join(r.texts, "\n")
}

func (h *harness) hasButton(label string) bool {
	for _, o := range h.g.Scene().Objects {
		if b, ok := engine.Get[*Button](o); ok && b.Label == label {
			return true
		}
	}
	return false
}

func TestDailyCalendarDistinguishesMissionStatesAndOpensScheduledMission(t *testing.T) {
	h := openDailyCalendar(t)
	// Dec 8 is scheduled and still open; Dec 7 has a saved completion.
	m, ok := DailyMissionFor("2026-12-07")
	if !ok {
		t.Fatal("expected Dec 7 preset mission")
	}
	p := LoadProgress(h.h)
	p.Levels[m.Level.ID] = LevelProgress{Stars: 2, Score: 321}
	p.Save(h.h)

	h.click(dailyDayPoint(8).X, dailyDayPoint(8).Y)
	h.frames(1, engine.Input{})
	if !strings.Contains(sceneText(h), "Not completed") || h.button("Play mission").Disabled {
		t.Fatal("scheduled incomplete mission should be clearly open")
	}
	h.clickButton("Play mission")
	if h.g.Scene().Name != SceneDailyBriefing {
		t.Fatalf("scheduled mission did not open its briefing: %s", h.g.Scene().Name)
	}
	want, _ := DailyMissionFor("2026-12-08")
	if !strings.Contains(sceneText(h), "Objective") || !strings.Contains(sceneText(h), "Location") || !strings.Contains(sceneText(h), "Rule / hazard") {
		t.Fatalf("daily briefing omitted mission plan: %s", sceneText(h))
	}
	h.clickButton("Start Mission")
	if h.g.Scene().Name != SceneBuild {
		t.Fatalf("briefing did not open rover bay: %s", h.g.Scene().Name)
	}
	foundStart := false
	for _, event := range h.h.Events {
		if event.Name == "track" && strings.Contains(string(event.Payload), EvDailyStarted) && strings.Contains(string(event.Payload), fmt.Sprintf("\"level\":%d", want.Level.ID)) {
			foundStart = true
		}
	}
	if !foundStart {
		t.Fatalf("play entry did not start the selected date's stable mission ID %d", want.Level.ID)
	}
	// Return through the calendar entry and inspect the saved completed result.
	h.g.Load(SceneMap, nil)
	h.frames(2, engine.Input{})
	h.clickButton("Daily Missions")
	h.click(dailyDayPoint(7).X, dailyDayPoint(7).Y)
	h.frames(1, engine.Input{})
	text := sceneText(h)
	if !strings.Contains(text, "Completed") || !strings.Contains(text, "2 stars · best score 321") {
		t.Fatalf("saved completion is missing from its date: %s", text)
	}
	if h.button("Play mission").Disabled {
		t.Fatal("completed authored mission should remain replayable")
	}
}

func TestDailyResultReturnsToCalendarAndDoesNotOfferNextMission(t *testing.T) {
	h := openDailyCalendar(t)
	m, _ := DailyMissionFor("2026-12-09")
	ses := NewSessionFor(h.g.Host, BuildLevel(m.Level))
	ses.Design, ses.DailyDate = StarterDesign(), m.Date
	h.g.Load(SceneResult, &ResultArg{Session: ses, Outcome: Fell, DailyDate: m.Date})
	h.frames(2, engine.Input{})
	if h.g.Scene().Name != SceneResult {
		t.Fatal("result scene did not open")
	}
	if h.hasButton("Next mission") {
		t.Fatal("daily result offered a next mission")
	}
	if !h.hasButton("Retry Daily Mission") {
		t.Fatal("failed daily result needs a same-day retry")
	}
	h.clickButton("Retry Daily Mission")
	if h.g.Scene().Name != SceneDailyBriefing {
		t.Fatalf("retry opened %q", h.g.Scene().Name)
	}
	win := &ResultArg{Session: ses, Outcome: Won, Stars: 1, DailyDate: m.Date}
	h.g.Load(SceneResult, win)
	h.frames(2, engine.Input{})
	if LoadProgress(h.h).Levels[m.Level.ID].Stars == 0 {
		t.Fatal("daily completion was not recorded against its date-specific level ID")
	}
	if win.Salvaged != "" {
		t.Fatal("daily mission awarded campaign salvage without a next mission")
	}
	if h.hasButton("Next mission") || h.hasButton("Retry Daily Mission") {
		t.Fatal("completed daily should only return to calendar")
	}
	h.clickButton("Back to Daily Missions")
	if h.g.Scene().Name != SceneDaily {
		t.Fatalf("daily result back opened %q", h.g.Scene().Name)
	}
}

func TestAuthoredDailyMissionGetsBriefingAfterCutoff(t *testing.T) {
	old := Today
	Today = func() string { return DailyAuthoredStart }
	t.Cleanup(func() { Today = old })
	h := newHarness(t)
	h.unlockAll()
	h.g.Load(SceneMap, nil)
	h.frames(2, engine.Input{})
	h.clickButton("Daily Missions")
	m, ok := DailyMissionFor(DailyAuthoredStart)
	if !ok {
		t.Fatal("authored boundary date should have a scheduled mission")
	}
	h.clickButton("Play mission")
	if h.g.Scene().Name != SceneDailyBriefing {
		t.Fatalf("authored date opened %q instead of the daily briefing", h.g.Scene().Name)
	}
	text := sceneText(h)
	if !strings.Contains(text, m.Title) || !strings.Contains(text, "Location") || !strings.Contains(text, "Objective") {
		t.Fatalf("authored briefing omitted its mission context: %s", text)
	}
	h.clickButton("Start Mission")
	if h.g.Scene().Name != SceneBuild {
		t.Fatalf("authored briefing did not start the rover bay: %s", h.g.Scene().Name)
	}
}

func TestDailyCalendarMarksUnscheduledAndFutureDates(t *testing.T) {
	h := openDailyCalendar(t)
	h.click(dailyDayPoint(22).X, dailyDayPoint(22).Y)
	h.frames(1, engine.Input{})
	if text := sceneText(h); !strings.Contains(text, "No mission scheduled") || !strings.Contains(text, "No dot = no mission") {
		t.Fatalf("unscheduled date is unclear: %s", text)
	}
	if !h.button("Play mission").Disabled {
		t.Fatal("unscheduled date should not open a mission")
	}
	h.click(dailyDayPoint(10).X, dailyDayPoint(10).Y)
	h.frames(1, engine.Input{})
	if text := sceneText(h); !strings.Contains(text, "Scheduled") || h.button("Play mission").Disabled == false {
		t.Fatalf("future scheduled mission should be visible but locked: %s", text)
	}
}

func TestDailyCalendarHonorsSavedCompletionForFutureSchedule(t *testing.T) {
	h := openDailyCalendar(t)
	m, ok := DailyMissionFor("2026-12-10")
	if !ok {
		t.Fatal("expected Dec 10 preset mission")
	}
	p := LoadProgress(h.h)
	p.Levels[m.Level.ID] = LevelProgress{Stars: 1, Score: 123}
	p.Save(h.h)
	h.g.Load(SceneDaily, nil)
	h.frames(2, engine.Input{})
	h.click(dailyDayPoint(10).X, dailyDayPoint(10).Y)
	h.frames(1, engine.Input{})
	if text := sceneText(h); !strings.Contains(text, "Completed") || !strings.Contains(text, "Replay opens on its date.") {
		t.Fatalf("future saved completion is inconsistent: %s", text)
	}
	if !h.button("Play mission").Disabled {
		t.Fatal("future mission replay should remain locked until its scheduled date")
	}
}

func TestDailyCalendarEmptyLaunchStateKeepsProgress(t *testing.T) {
	h := openDailyCalendar(t)
	original := Missions
	Missions = nil
	t.Cleanup(func() { Missions = original })
	h.g.Load(SceneDaily, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	h.frames(2, engine.Input{})
	text := sceneText(h)
	if !strings.Contains(text, "No daily missions are scheduled this month.") || !strings.Contains(text, "Dates without a marker have no mission.") {
		t.Fatalf("empty schedule state missing: %s", text)
	}
	if got := LoadProgress(h.h).Levels[LevelDefs[0].ID].Stars; got == 0 {
		t.Fatal("opening an empty calendar changed saved campaign progress")
	}
}

func TestDailyCalendarMonthNavigationShowsRealEmptyMonth(t *testing.T) {
	h := openDailyCalendar(t)
	h.clickButton("›")
	if h.g.Scene().Name != SceneDaily {
		t.Fatalf("next month opened %q", h.g.Scene().Name)
	}
	text := sceneText(h)
	if !strings.Contains(text, "January 2027") || !strings.Contains(text, "No daily missions are scheduled this month.") {
		t.Fatalf("month navigation did not show the empty January schedule: %s", text)
	}
}

func TestDailyMissionBoundaryRotationAndReloadStability(t *testing.T) {
	before, ok := DailyMissionFor("2026-12-10")
	if !ok || before.Title == "" || before.Level.ID < 100_000_000 {
		t.Fatalf("Dec 10 should resolve to a date-specific preset: %+v %v", before, ok)
	}
	again, ok := DailyMissionFor("2026-12-10")
	if !ok || again.Level.ID != before.Level.ID || again.Level.Name != before.Level.Name {
		t.Fatalf("same date changed after re-resolving: %+v then %+v", before, again)
	}
	authored, ok := DailyMissionFor("2026-12-11")
	if !ok || authored.Title != "Rescue" {
		t.Fatalf("Dec 11 must resolve to its authored mission: %+v %v", authored, ok)
	}
	if _, ok := DailyMissionFor("2026-12-22"); ok {
		t.Fatal("a post-boundary date without an authored file must remain unscheduled")
	}
	first, _ := DailyMissionFor("2026-12-01")
	second, _ := DailyMissionFor("2026-12-02")
	if first.Level.Name == second.Level.Name {
		t.Fatalf("adjacent preset dates should rotate: %q", first.Level.Name)
	}
}
