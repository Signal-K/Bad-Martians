package runcheck_test

import (
	"encoding/json"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/signal-k/haphazard-martians/engine"
	"github.com/signal-k/haphazard-martians/game"
	"math"
	"net/http"
	"testing"
)

func realTrainingClaim(id int) (map[string]any, game.RunClaim) {
	tr := game.TrainingTrialFor(id)
	r := game.NewRun(game.GetLevel(id), tr.Design)
	r.Speed = game.DriveSpeed
	rec := &game.InputRecorder{}
	for i := 0; i < 4000 && r.Outcome == game.Running; i++ {
		th, _ := rec.Next(1, 0)
		r.Step(engine.FixedDT, th)
	}
	raw, _ := json.Marshal(tr.Design.Cells)
	c := game.RunClaim{Level: id, Won: r.Outcome == game.Won, Stars: r.Stars(), Objectives: r.Objectives(), RulesVersion: game.TrainingRunVersion, Time: math.Round(r.Time*10) / 10, Samples: r.SamplesGot(), Score: r.Score().Total(), Cost: tr.Design.Cost(), Design: raw, Inputs: rec.Encode()}
	return map[string]any{"user": userID, "level": id, "won": c.Won, "stars": c.Stars, "objectives": c.Objectives, "rules_version": c.RulesVersion, "time": c.Time, "samples": c.Samples, "score": c.Score, "cost": c.Cost, "design": json.RawMessage(raw), "inputs": c.Inputs}, c
}
func TestTrainingReplayAcceptedAndAwardExactlyOnce(t *testing.T) {
	data, _ := realTrainingClaim(821)
	body, _ := json.Marshal(data)
	post(t, "verified real training run", string(body), http.StatusOK, 0, `"collectionName":"hm_runs"`)
	data["inputs"] = ""
	body, _ = json.Marshal(data)
	post(t, "forged training run", string(body), http.StatusBadRequest, 0, "Run rejected")
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Cleanup()
	users, _ := app.FindCollectionByNameOrId("users")
	u := core.NewRecord(users)
	u.Id = userID
	u.SetEmail("training@example.com")
	u.SetPassword("password12345")
	if err = app.Save(u); err != nil {
		t.Fatal(err)
	}
	profiles, _ := app.FindCollectionByNameOrId("hm_profiles")
	p := core.NewRecord(profiles)
	p.Set("user", userID)
	p.Set("username", "certified")
	if err = app.Save(p); err != nil {
		t.Fatal(err)
	}
	runs, _ := app.FindCollectionByNameOrId("hm_runs")
	var add = func(id int) {
		data, c := realTrainingClaim(id)
		if why := game.CheckRun(c); why != "" {
			t.Fatal(why)
		}
		r := core.NewRecord(runs)
		for k, v := range data {
			r.Set(k, v)
		}
		if err = app.Save(r); err != nil {
			t.Fatal(err)
		}
	}
	for id := 821; id <= 824; id++ {
		add(id)
	}
	add(821)
	add(826)
	get := func() *core.Record {
		rs, e := app.FindRecordsByFilter("hm_training_progress", "", "", 10, 0)
		if e != nil || len(rs) != 1 {
			t.Fatalf("training view: %v %+v", e, rs)
		}
		return rs[0]
	}
	if row := get(); row.GetInt("trials") != 5 || row.GetInt("grip_unlocked") != 0 {
		t.Fatal("duplicate/extra lesson incorrectly awarded")
	}
	add(825)
	add(825)
	if row := get(); row.GetInt("trials") != 6 || row.GetInt("grip_unlocked") != 1 {
		t.Fatal("exactly one distinct award expected")
	}
	if rs, e := app.FindRecordsByFilter("hm_leaderboard", "", "", 10, 0); e != nil || len(rs) != 0 {
		t.Fatal("training contaminated public leaderboard")
	}
}
