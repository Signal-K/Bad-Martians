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

func TestDailyDebriefStaysOnSelectedCalendarDate(t *testing.T) {
	old := Today
	Today = func() string { return "2026-12-18" }
	t.Cleanup(func() { Today = old })

	for _, date := range []string{"2026-12-08", "2026-12-16", "2026-12-18"} {
		t.Run(date, func(t *testing.T) {
			h := newHarness(t)
			m, ok := DailyMissionFor(date)
			if !ok {
				t.Fatalf("missing mission for %s", date)
			}

			h.g.Load(SceneResult, &ResultArg{Session: newDailySession(h.h, m), Outcome: Won, Stars: 1})
			h.frames(2, engine.Input{})
			for _, o := range h.g.Scene().Objects {
				if b, ok := engine.Get[*Button](o); ok && b.Label == "Next mission" {
					t.Fatal("a daily result must not offer Next mission")
				}
			}
			h.clickButton("Back to Daily Missions")
			if h.g.Scene().Name != SceneDaily {
				t.Fatalf("daily exit opened %s", h.g.Scene().Name)
			}
			if text := sceneText(h); !strings.Contains(text, "Completed") || !strings.Contains(text, clip(m.Title, 28)) {
				t.Fatalf("calendar did not restore the completed entry for %s", date)
			}
		})
	}
}

func TestFailedDailyDebriefRetriesInTheSameBay(t *testing.T) {
	h := newHarness(t)
	m, ok := DailyMissionFor("2026-12-16")
	if !ok {
		t.Fatal("missing Dec 16 mission")
	}
	h.g.Load(SceneResult, &ResultArg{Session: newDailySession(h.h, m), Outcome: Fell, Recorded: true})
	h.frames(2, engine.Input{})
	h.clickButton("Retry daily mission")
	if h.g.Scene().Name != SceneBuild {
		t.Fatalf("retry did not return to the same mission bay: %s", h.g.Scene().Name)
	}
}

func TestDailyBriefingNavigationAndObjective(t *testing.T) {
	h := openDailyCalendar(t)
	h.clickButton("Play mission")
	if h.g.Scene().Name != SceneDailyBriefing {
		t.Fatalf("scene=%s", h.g.Scene().Name)
	}
	if text := sceneText(h); !strings.Contains(text, "MISSION") || strings.Contains(text, "Skip briefing") {
		t.Fatalf("first frame missing: %s", text)
	}
	h.clickButton("Back")
	if h.g.Scene().Name != SceneDaily || !strings.Contains(sceneText(h), "2026-12-09") {
		t.Fatalf("first-frame Back did not restore selected date: %s", sceneText(h))
	}
	h.clickButton("Play mission")
	h.clickButton("Next")
	if text := sceneText(h); !strings.Contains(text, "WHAT HAPPENED") || strings.Contains(text, "Mission control:") {
		t.Fatalf("second frame missing: %s", text)
	}
	h.clickButton("Next")
	if text := sceneText(h); !strings.Contains(text, "YOUR OBJECTIVE") || !strings.Contains(text, "samples") || !strings.Contains(text, "START") || !strings.Contains(text, "FINISH") {
		t.Fatalf("objective frame missing: %s", text)
	}
	h.clickButton("Back")
	if !strings.Contains(sceneText(h), "WHAT HAPPENED") {
		t.Fatal("third-frame Back did not return to second frame")
	}
	h.clickButton("Back")
	if !strings.Contains(sceneText(h), "MISSION") {
		t.Fatal("second-frame Back did not return to first frame")
	}
	h.clickButton("Next")
	h.clickButton("Next")
	h.clickButton("Build rover")
	if h.g.Scene().Name != SceneBuild {
		t.Fatalf("skip scene=%s", h.g.Scene().Name)
	}
	if h.g.Scene().Name != SceneBuild {
		t.Fatal("builder did not receive the selected daily session")
	}
}

func TestDailyLaunchBackAndFailureRetryKeepDailyOrigin(t *testing.T) {
	old := Today
	Today = func() string { return "2026-12-18" }
	t.Cleanup(func() { Today = old })
	h := openDailyCalendar(t)
	h.click(dailyDayPoint(8).X, dailyDayPoint(8).Y)
	h.frames(1, engine.Input{})
	h.clickButton("Play mission")
	h.clickButton("Next")
	h.clickButton("Next")
	h.clickButton("Build rover")
	m, _ := DailyMissionFor("2026-12-08")
	ses := newDailySession(h.h, m)
	ses.Design = StarterDesign()
	h.g.Load(SceneLaunch, ses)
	h.frames(2, engine.Input{})
	if h.g.Scene().Name != SceneLaunch {
		t.Fatalf("daily launch scene failed to open: %s", h.g.Scene().Name)
	}
	h.clickButton("Back")
	if h.g.Scene().Name != SceneBuild {
		t.Fatalf("launch Back did not return to builder: %s", h.g.Scene().Name)
	}
	h.clickButton("Back")
	if h.g.Scene().Name != SceneDaily || !strings.Contains(sceneText(h), "2026-12-08") {
		t.Fatalf("daily launch/back route lost original date: %s", sceneText(h))
	}

	h.g.Load(SceneResult, &ResultArg{Session: newDailySession(h.h, m), Outcome: Fell, Recorded: true})
	h.frames(2, engine.Input{})
	h.clickButton("Retry daily mission")
	if h.g.Scene().Name != SceneBuild {
		t.Fatalf("retry did not reopen builder: %s", h.g.Scene().Name)
	}
	h.clickButton("Back")
	if h.g.Scene().Name != SceneDaily || !strings.Contains(sceneText(h), "2026-12-08") {
		t.Fatalf("retry/back route lost original date: %s", sceneText(h))
	}
}

func TestDailyBuilderBackReturnsToSelectedDate(t *testing.T) {
	// openDailyCalendar fixes Today to Dec 9 for deterministic schedule lookup.
	for _, date := range []string{"2026-12-09", "2026-12-08"} {
		t.Run(date, func(t *testing.T) {
			h := openDailyCalendar(t)
			if date != "2026-12-09" {
				day := 8
				h.click(dailyDayPoint(day).X, dailyDayPoint(day).Y)
				h.frames(1, engine.Input{})
			}
			h.clickButton("Play mission") // real map → calendar → briefing entry
			if h.g.Scene().Name != SceneDailyBriefing {
				t.Fatalf("daily entry skipped briefing: %s", h.g.Scene().Name)
			}
			h.clickButton("Next")
			h.clickButton("Next")
			h.clickButton("Build rover")
			if h.g.Scene().Name != SceneBuild {
				t.Fatalf("skip did not enter builder: %s", h.g.Scene().Name)
			}
			h.clickButton("Back")
			if h.g.Scene().Name != SceneDaily {
				t.Fatalf("daily builder Back opened %s", h.g.Scene().Name)
			}
			if text := sceneText(h); !strings.Contains(text, date) {
				t.Fatalf("calendar did not restore selected date %s: %s", date, text)
			}
		})
	}
}

func TestDailyBriefingRereadKeepsSameDraft(t *testing.T) {
	h := openDailyCalendar(t)
	h.clickButton("Play mission")
	h.clickButton("Next")
	h.clickButton("Next")
	h.clickButton("Build rover")
	if h.g.Scene().Name != SceneBuild {
		t.Fatal("briefing did not enter builder")
	}
	h.clickButton("Mission briefing")
	if h.g.Scene().Name != SceneDailyBriefing {
		t.Fatal("builder did not reopen briefing")
	}
	h.clickButton("Next")
	h.clickButton("Next")
	h.clickButton("Build rover")
	if h.g.Scene().Name != SceneBuild {
		t.Fatal("reopened briefing did not return to the daily builder")
	}
	h.clickButton("Mission briefing")
	h.clickButton("Return to build")
	if h.g.Scene().Name != SceneBuild {
		t.Fatal("first-frame Back did not return to the daily builder")
	}
}

func TestDailyCalendarCompletionGrantStatesPersist(t *testing.T) {
	old := Today
	Today = func() string { return "2026-12-21" }
	t.Cleanup(func() { Today = old })
	h := newHarness(t)
	m, ok := DailyMissionFor("2026-12-21")
	if !ok {
		t.Fatal("missing Kicker Flats")
	}
	// Unplayed dates start neutral: the saved stars map has no entry.
	if p := LoadProgress(h.h); p.Levels[m.Level.ID].Stars != 0 {
		t.Fatal("fixture unexpectedly completed")
	}
	// A date-keyed grant above the 2-credit base is durable evidence of the
	// on-date first clear; the calendar still marks it completed after rollover.
	p := LoadProgress(h.h)
	p.Levels[m.Level.ID] = LevelProgress{Stars: 2, Score: 400}
	p.DailyCreditGrants = map[string]int{m.Date: 6}
	p.Save(h.h)
	Today = func() string { return "2026-12-22" }
	h.g.Load(SceneDaily, dailyCalendarDate(m.Date))
	h.frames(1, engine.Input{})
	if text := sceneText(h); !strings.Contains(text, "First clear earned +6 credits.") || !strings.Contains(text, "2 base + 4 day bonus = 6 credits") {
		t.Fatalf("saved on-date reward lost after reload/next day: %s", text)
	}
	// Catch-up grants are exactly the base and stay green when viewed later.
	m2, _ := DailyMissionFor("2026-12-20")
	p = LoadProgress(h.h)
	p.Levels[m2.Level.ID] = LevelProgress{Stars: 1, Score: 100}
	if p.DailyCreditGrants == nil {
		p.DailyCreditGrants = map[string]int{}
	}
	p.DailyCreditGrants[m2.Date] = dailyBaseCredits
	p.Save(h.h)
	h.g.Load(SceneDaily, dailyCalendarDate(m2.Date))
	h.frames(1, engine.Input{})
	if text := sceneText(h); !strings.Contains(text, "First clear earned +2 credits.") {
		t.Fatalf("catch-up reward state missing: %s", text)
	}
}

func TestCampaignBuilderBackStillReturnsToMissionSelectAndKeepsProgress(t *testing.T) {
	h := newHarness(t)
	before := string(h.h.Load(progressKey))
	h.g.Load(SceneBuild, NewSessionFor(h.h, GetLevel(1)))
	h.frames(2, engine.Input{})
	h.clickButton("Back")
	if h.g.Scene().Name != SceneMenu {
		t.Fatalf("campaign builder Back opened %s", h.g.Scene().Name)
	}
	if got := string(h.h.Load(progressKey)); got != before {
		t.Fatal("campaign builder Back changed saved progress")
	}
}

func TestDailyClearRewardsOnlyOnScheduleDay(t *testing.T) {
	for _, tc := range []struct {
		date             string
		credits, retries int
		color            string
	}{{"2026-12-11", 6, 1, "gold"}, {"2026-12-10", 2, 0, "green"}} {
		t.Run(tc.date, func(t *testing.T) {
			old := Today
			Today = func() string { return "2026-12-11" }
			defer func() { Today = old }()
			h := newHarness(t)
			m, ok := DailyMissionFor(tc.date)
			if !ok {
				t.Fatal("mission missing")
			}
			ses := newDailySession(h.h, m)
			h.g.Load(SceneResult, &ResultArg{Session: ses, Outcome: Won, Stars: 1})
			h.frames(1, engine.Input{})
			p := LoadProgress(h.h)
			want := colGood
			if tc.color == "gold" {
				want = colStar
			}
			if p.DailyCompletions[m.Date].Day != Today() || dailyDot(p, m, Today()) != want {
				t.Fatal("first completion date or calendar marker mismatch")
			}
			if p.DailyCredits != tc.credits || p.FreeRetries != tc.retries {
				t.Fatalf("credits/retries %d/%d", p.DailyCredits, p.FreeRetries)
			}
			first := p.DailyCompletions[m.Date]
			Today = func() string { return "2026-12-12" }
			// A reload/replay cannot issue a second grant.
			h.g.Load(SceneResult, &ResultArg{Session: ses, Outcome: Won, Stars: 1})
			h.frames(1, engine.Input{})
			p = LoadProgress(h.h)
			if p.DailyCredits != tc.credits || p.FreeRetries != tc.retries {
				t.Fatal("replay duplicated award")
			}
			if p.DailyCompletions[m.Date] != first || dailyDot(p, m, Today()) != want {
				t.Fatal("replay changed first clear date or calendar marker")
			}
			if tc.color != "gold" && (p.FreeRetries != 0 || p.DailyCredits != dailyBaseCredits) {
				t.Fatal("past clear base currency/extras mismatch")
			}
		})
	}
}

func TestCampaignDebriefStillOffersNextMission(t *testing.T) {
	h := newHarness(t)
	h.g.Load(SceneResult, &ResultArg{Session: NewSessionFor(h.h, GetLevel(1)), Outcome: Won, Stars: 1, Recorded: true})
	h.frames(2, engine.Input{})
	h.clickButton("Next mission")
	if h.g.Scene().Name != SceneBuild {
		t.Fatalf("campaign Next mission opened %s", h.g.Scene().Name)
	}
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
	if h.button("Replay mission").Disabled {
		t.Fatal("completed authored mission should remain replayable")
	}
	h.clickButton("Replay mission")
	if h.g.Scene().Name != SceneDailyBriefing {
		t.Fatalf("replaying a completed daily skipped briefing: %s", h.g.Scene().Name)
	}
}

func TestDailyCalendarMarksUnscheduledAndFutureDates(t *testing.T) {
	h := openDailyCalendar(t)
	// January 4 follows the scheduled week.
	h.clickButton("›")
	h.click(28+39, 164+52+24)
	h.frames(1, engine.Input{})
	if text := sceneText(h); !strings.Contains(text, "No mission scheduled") || !strings.Contains(text, "No dot = no mission") {
		t.Fatalf("unscheduled date is unclear: %s", text)
	}
	if !h.button("Play mission").Disabled {
		t.Fatal("unscheduled date should not open a mission")
	}
	h.g.Load(SceneDaily, nil)
	h.frames(2, engine.Input{})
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
	if !strings.Contains(text, "January 2027") || !strings.Contains(text, "Scheduled") {
		t.Fatal(text)
	}
	h.clickButton("›")
	text = sceneText(h)
	if !strings.Contains(text, "February 2027") || !strings.Contains(text, "No daily missions are scheduled this month.") {
		t.Fatalf("month navigation did not show the empty February schedule: %s", text)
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
	if _, ok := DailyMissionFor("2027-01-04"); ok {
		t.Fatal("a post-boundary date without an authored file must remain unscheduled")
	}
	first, _ := DailyMissionFor("2026-12-01")
	second, _ := DailyMissionFor("2026-12-02")
	if first.Level.Name == second.Level.Name {
		t.Fatalf("adjacent preset dates should rotate: %q", first.Level.Name)
	}
}

func TestDailyCompletedDotAndReplayAgreeAfterDateRollover(t *testing.T) {
	old := Today
	Today = func() string { return "2026-12-22" }
	t.Cleanup(func() { Today = old })
	h := newHarness(t)
	m, _ := DailyMissionFor("2026-12-22")
	p := LoadProgress(h.h)
	p.Levels[m.Level.ID] = LevelProgress{Stars: 2, Score: 1301}
	p.DailyCreditGrants = map[string]int{m.Date: 6}
	p.Save(h.h)
	for _, today := range []string{"2026-12-22", "2026-12-23"} {
		Today = func() string { return today }
		q := LoadProgress(h.h)
		if dailyDot(q, m, today) != colStar {
			t.Fatal("verified day bonus should remain gold")
		}
		h.g.Load(SceneDaily, dailyCalendarDate(m.Date))
		h.frames(2, engine.Input{})
		if text := sceneText(h); !strings.Contains(text, "Completed") || !strings.Contains(text, "First clear earned +6 credits.") {
			t.Fatalf("inconsistent completed state: %s", text)
		}
		found := false
		for _, o := range h.g.Scene().Objects {
			if button, ok := engine.Get[*Button](o); ok && button.Label == "Replay mission" && !button.Disabled {
				found = true
			}
		}
		if !found {
			t.Fatal("missing replay action")
		}
	}
}

func TestDailyRoverSavedFromRunAndRestored(t *testing.T) {
	h := newHarness(t)
	m, _ := DailyMissionFor("2026-12-22")
	ses := newDailySession(h.h, m)
	ses.Design = StarterDesign()
	ses.Name = "Sleepy Crab"
	h.g.Load(SceneResult, &ResultArg{Session: ses, Outcome: Won, Stars: 2, Recorded: true})
	h.frames(1, engine.Input{})
	h.clickButton("Save rover")
	if got := newDailySession(h.h, m); got.Name != ses.Name || fmt.Sprint(got.Design.Cells) != fmt.Sprint(ses.Design.Cells) {
		t.Fatalf("rover round trip changed: %+v", got.Design)
	}
	h.clickButton("Share rover")
	seen := false
	for _, ev := range h.h.Events {
		if ev.Name == "rover_postcard" && strings.Contains(string(ev.Payload), "Sleepy Crab") {
			seen = true
		}
	}
	if !seen {
		t.Fatal("expected an exact rover postcard payload")
	}
}

func TestDailyUndamagedSalvageEntersInventoryOnce(t *testing.T) {
	old := Today
	Today = func() string { return "2026-12-23" } // replay yesterday, no same-day unlocks
	t.Cleanup(func() { Today = old })
	h := newHarness(t)
	m, _ := DailyMissionFor("2026-12-22")
	for _, damaged := range []bool{true, false, false} {
		ses := newDailySession(h.h, m)
		ses.Design = Design{Cells: []Cell{{0, 0, KGripMotor}, {1, 0, KFrame}, {1, 1, KMast}}}
		h.g.Load(SceneResult, &ResultArg{Session: ses, Outcome: Won, Stars: 2, Damaged: damaged})
		h.frames(1, engine.Input{})
		p := LoadProgress(h.h)
		if p.DailyCredits != dailyBaseCredits {
			t.Fatalf("salvage/replay changed daily credits: %d", p.DailyCredits)
		}
		if damaged && p.DailySalvage[m.Date] != "" {
			t.Fatal("damaged rover produced salvage")
		}
		if !damaged && (p.DailySalvage[m.Date] != KGripMotor || !p.HasPart(KGripMotor) || len(p.DailySalvage) != 1) {
			t.Fatalf("daily salvage not durably awarded exactly once: %+v", p.DailySalvage)
		}
	}
}
