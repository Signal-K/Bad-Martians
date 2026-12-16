package runcheck_test

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"

	"github.com/signal-k/haphazard-martians/engine"
	"github.com/signal-k/haphazard-martians/game"
	_ "github.com/signal-k/haphazard-martians/migrations"
	"github.com/signal-k/haphazard-martians/runcheck"
)

const (
	userID     = "player00000001a"
	goodDesign = `[{"x":0,"y":0,"k":"wheel"},{"x":1,"y":0,"k":"frame"},{"x":2,"y":0,"k":"frame"},{"x":3,"y":0,"k":"motor"},{"x":1,"y":1,"k":"frame"},{"x":2,"y":1,"k":"mast"}]`
)

// drive plays the starter rover through level 1 as the drive scene does and
// returns what the client would record: the inputs and the result.
func drive() (inputs string, tm float64, samples, stars, objectives, rulesVersion, score int) {
	l, d := game.GetLevel(1), game.StarterDesign()
	r := game.NewRun(l, d)
	r.Speed = game.DriveSpeed
	rec := &game.InputRecorder{}
	for i := 0; i < 60*130 && r.Outcome == game.Running; i++ {
		th, lean := rec.Next(1, 0)
		r.Lean = lean
		r.Step(engine.FixedDT, th)
	}
	return rec.Encode(), math.Round(r.Time*10) / 10, r.SamplesGot(), r.Stars(), r.Objectives(), game.RulesVersion, r.Score().Total()
}

func run(score int, inputs string, tm float64, samples, stars, objectives, rulesVersion int) string {
	d := game.StarterDesign()
	return `{"user":"` + userID + `","level":1,"won":true,"stars":` + strconv.Itoa(stars) +
		`,"objectives":` + strconv.Itoa(objectives) + `,"rules_version":` + strconv.Itoa(rulesVersion) +
		`,"time":` + strconv.FormatFloat(tm, 'f', 1, 64) +
		`,"samples":` + strconv.Itoa(samples) + `,"score":` + strconv.Itoa(score) + `,"cost":` + strconv.Itoa(d.Cost()) +
		`,"inputs":"` + inputs + `","design":` + goodDesign + `}`
}

// post sends one run as the player; floodFirst pre-fills that many saved runs this minute.
func post(t *testing.T, name, body string, status int, floodFirst int, want string) {
	headers := map[string]string{}
	(&tests.ApiScenario{
		Name:    name,
		Method:  http.MethodPost,
		URL:     "/api/collections/hm_runs/records",
		Body:    strings.NewReader(body),
		Headers: headers,
		TestAppFactory: func(tb testing.TB) *tests.TestApp {
			app, err := tests.NewTestApp()
			if err != nil {
				tb.Fatal(err)
			}
			runcheck.Register(app)
			users, _ := app.FindCollectionByNameOrId("users")
			u := core.NewRecord(users)
			u.Id = userID
			u.SetEmail("a@example.com")
			u.SetPassword("password12345")
			if err := app.Save(u); err != nil {
				tb.Fatal(err)
			}
			tok, _ := u.NewAuthToken()
			headers["Authorization"] = tok
			runs, _ := app.FindCollectionByNameOrId("hm_runs")
			for i := 0; i < floodFirst; i++ {
				r := core.NewRecord(runs)
				r.Set("user", userID)
				r.Set("level", 1)
				if err := app.Save(r); err != nil {
					tb.Fatal(err)
				}
			}
			return app
		},
		ExpectedStatus:  status,
		ExpectedContent: []string{want},
	}).Test(t)
}

func TestLeaderboardUnionsObjectives(t *testing.T) {
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Cleanup()
	users, _ := app.FindCollectionByNameOrId("users")
	u := core.NewRecord(users)
	u.Id = userID
	u.SetEmail("a@example.com")
	u.SetPassword("password12345")
	if err := app.Save(u); err != nil {
		t.Fatal(err)
	}
	profiles, _ := app.FindCollectionByNameOrId("hm_profiles")
	profile := core.NewRecord(profiles)
	profile.Set("user", userID)
	profile.Set("username", "martian_one")
	if err := app.Save(profile); err != nil {
		t.Fatal(err)
	}
	runs, _ := app.FindCollectionByNameOrId("hm_runs")
	addRun := func(level, stars, objectives, rulesVersion, score int) {
		r := core.NewRecord(runs)
		r.Set("user", userID)
		r.Set("level", level)
		r.Set("won", true)
		r.Set("stars", stars)
		r.Set("objectives", objectives)
		r.Set("rules_version", rulesVersion)
		r.Set("score", score)
		if err := app.Save(r); err != nil {
			t.Fatal(err)
		}
	}
	// Level 1: Finish+Par (5) and Finish+Goal (3) together give all three stars.
	addRun(1, 2, 5, 2, 900)
	addRun(1, 2, 3, 2, 850)
	// Level 2: a legacy coupled-stars run keeps its two stars.
	addRun(2, 2, 0, 0, 700)
	// Level 3: a legacy Finish+Goal run plus a new Finish+Par run give three.
	addRun(3, 2, 0, 0, 100)
	addRun(3, 2, 5, 2, 90)

	records, err := app.FindRecordsByFilter("hm_leaderboard", "", "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("leaderboard rows = %d, want 1", len(records))
	}
	row := records[0]
	if row.GetString("username") != "martian_one" || row.GetInt("score") != 1700 || row.GetInt("stars") != 8 || row.GetInt("missions") != 3 {
		t.Errorf("leaderboard row = %+v (score=%d stars=%d missions=%d), want score=1700 stars=8 missions=3",
			row, row.GetInt("score"), row.GetInt("stars"), row.GetInt("missions"))
	}
}

func TestRunsAreChecked(t *testing.T) {
	in, tm, samples, stars, objectives, rulesVersion, score := drive()
	post(t, "honest run is saved", run(score, in, tm, samples, stars, objectives, rulesVersion), http.StatusOK, 0, `"collectionName":"hm_runs"`)
	post(t, "forged score is refused", run(99999, in, tm, samples, stars, objectives, rulesVersion), http.StatusBadRequest, 0, "Run rejected")
	post(t, "forged objectives are refused", run(score, in, tm, samples, stars, 7, rulesVersion), http.StatusBadRequest, 0, "Run rejected")
	post(t, "old rules are refused", run(score, in, tm, samples, stars, objectives, rulesVersion-1), http.StatusBadRequest, 0, "rules version")
	post(t, "a win with no recorded drive is refused", run(score, "", tm, samples, stars, objectives, rulesVersion), http.StatusBadRequest, 0, "no recorded inputs")
	post(t, "a win the drive does not back up is refused", run(score, "PGQA", tm, samples, stars, objectives, rulesVersion), http.StatusBadRequest, 0, "does not reach the finish")
	post(t, "flooding is refused", run(score, in, tm, samples, stars, objectives, rulesVersion), http.StatusTooManyRequests, runcheck.MaxPerMinute, "Too many runs")
}
