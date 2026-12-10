package game

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/signal-k/haphazard-martians/engine"
)

func TestDailyRotationUsesFiveStableMaps(t *testing.T) {
	want := []string{"High-Mass Plain", "Ramp Circuit", "Crater Country", "Soft-Sand Crossing", "Banked Flightline"}
	for i, name := range want {
		if got := DailyRotations[i].Level.Name; got != name {
			t.Errorf("slot %d = %q, want %q", i+1, got, name)
		}
	}
	for i := 0; i < 5; i++ {
		date := time.Date(2026, 12, 6+i, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		first, ok := DailyMissionFor(date)
		if !ok || first.Level.Name != want[i] {
			t.Fatalf("%s = %+v, want %q", date, first, want[i])
		}
		again, _ := DailyMissionFor(date)
		if first.Level.ID != again.Level.ID || first.Level.Name != again.Level.Name {
			t.Errorf("%s changed on reload: %+v then %+v", date, first.Level, again.Level)
		}
		if got := GetLevel(first.Level.ID); got == nil || got.Name != want[i] {
			t.Errorf("date-specific level %d cannot be loaded by replay validation", first.Level.ID)
		}
	}
}

func TestReusableTerrainFeaturesAndGravity(t *testing.T) {
	for _, m := range DailyRotations {
		l := BuildLevel(m.Level)
		if len(l.Features) == 0 && m.Level.Name != "Ramp Circuit" {
			t.Errorf("%s has no reusable terrain features", m.Level.Name)
		}
	}
	heavy := BuildLevel(DailyRotations[0].Level)
	if got := NewWorldFor(heavy.LevelDef).Gravity.Y; got != -8.87 || BodyOf(heavy.LevelDef).Key != "venus" {
		t.Errorf("high gravity world uses %q at %.2f, want Venus at -8.87", BodyOf(heavy.LevelDef).Key, got)
	}
	soft := BuildLevel(DailyRotations[3].Level)
	x := soft.Length * 0.56
	if got := soft.TerrainClassAt(x); got != Sand {
		t.Fatalf("soft-sand zone should retain the sand label, got %v", got)
	}
	if got := soft.Terrain.MaterialAt(x); got.Drag <= Classes[Sand].Mat.Drag {
		t.Fatalf("soft-sand drag %.2f should exceed regular sand %.2f", got.Drag, Classes[Sand].Mat.Drag)
	}
}

func TestDailyLocationPalettesAreDistinctInGame(t *testing.T) {
	seen := map[engine.Color]string{}
	for _, m := range DailyRotations {
		color := groundAt(m.Level)
		if prior, duplicate := seen[color]; duplicate && prior != m.Level.Biome {
			t.Fatalf("%s and %s biomes share the same surface palette", prior, m.Level.Biome)
		}
		seen[color] = m.Level.Biome
	}
	if len(seen) < 4 {
		t.Fatalf("daily locations should expose four distinct biome palettes, got %d", len(seen))
	}
	if BodyOf(DailyRotations[0].Level).Key == "mars" {
		t.Fatal("high-mass daily location must be visually distinct from Mars")
	}
}

func TestStuntMissionRequiresFourAwards(t *testing.T) {
	d := LevelDef{ID: 1, Name: "flat stunt check", Biome: "plains", Length: 80, Seed: 1,
		Credits: 30, Par: 30, Traction: 1, Mix: LevelDefs[0].Mix, StuntsRequired: 4}
	r := NewRun(BuildLevel(d), StarterDesign())
	r.Speed = DriveSpeed
	for i := 0; i < 60*30 && r.Outcome == Running; i++ {
		r.Step(engine.FixedDT, 0.7)
	}
	if r.BestX < d.Length {
		t.Fatalf("flat objective check did not reach finish line: x %.1f, goal %.1f", r.BestX, d.Length)
	}
	if r.Stunts.Count() >= d.StuntsRequired {
		t.Fatalf("flat drive unexpectedly earned %d required stunts", r.Stunts.Count())
	}
	if r.Outcome == Won {
		t.Fatal("crossing the finish without four stunts should not win")
	}
}

func TestTerrainFeatureValidation(t *testing.T) {
	good := `{"id":1,"name":"features","blurb":"","biome":"plains","length":100,"seed":1,"credits":30,"par":30,"hill":1,"traction":1,"mix":{"soil":1},"features":[{"type":"crater","at":0.5,"width":16,"height":2}]}`
	if _, err := ParseLevel([]byte(good)); err != nil {
		t.Fatalf("valid reusable crater feature rejected: %v", err)
	}
	for _, bad := range []struct{ from, to, want string }{
		{`"type":"crater"`, `"type":"swamp"`, "unknown type"},
		{`"at":0.5`, `"at":0.99`, "between 0.1 and 0.9"},
		{`"width":16`, `"width":70`, "width"},
	} {
		_, err := ParseLevel([]byte(strings.Replace(good, bad.from, bad.to, 1)))
		if err == nil || !strings.Contains(err.Error(), bad.want) {
			t.Errorf("error = %v, want it to mention %q", err, bad.want)
		}
	}
}

func TestDailyRotationPassabilityAcrossBuilds(t *testing.T) {
	stuntPilot := Pilot{Name: "stunt-lean", Drive: func(r *Run) (float64, float64) {
		airborne := true
		for _, b := range r.Rover.Bodies {
			if b.OnGround {
				airborne = false
				break
			}
		}
		if airborne && r.Stunts.Count() < r.Level.StuntsRequired && math.Abs(r.Stunts.spin) < 2*math.Pi*0.97 {
			return 0.7, 1
		}
		return 0.7, 0
	}}
	type passCase struct {
		slot    int
		designs []string
		pilot   Pilot
	}
	cases := []passCase{
		{0, []string{"starter", "mini", "low"}, Pilots[0]},
		{1, []string{"starter", "tri", "mfw"}, stuntPilot},
		{2, []string{"mini", "low", "quad"}, Pilots[1]},
		{3, []string{"mini", "low", "quad"}, Pilots[0]},
		{4, []string{"mini", "low", "quad"}, Pilots[0]},
	}
	for _, c := range cases {
		mission := DailyRotations[c.slot]
		for _, name := range c.designs {
			d := referenceDesigns()[name]
			if errs := d.Validate(mission.Level.Credits); len(errs) > 0 {
				t.Fatalf("%s build %s is not launchable: %v", mission.Level.Name, name, errs)
			}
			if probs := RuleProblems(mission.Level, d); len(probs) > 0 {
				t.Fatalf("%s build %s violates mission rules: %v", mission.Level.Name, name, probs)
			}
			run := NewRun(BuildLevel(mission.Level), d)
			run.Speed = DriveSpeed
			for i := 0; i < 60*120 && run.Outcome == Running; i++ {
				th, lean := c.pilot.Drive(run)
				run.Lean = lean
				run.Step(engine.FixedDT, th)
				if run.IsStuck() {
					run.Scrap()
				}
			}
			if run.Outcome != Won {
				t.Errorf("%s is not passable with %s: %s after %.1fs (stunts %d/%d)", mission.Level.Name, name, run.Outcome.Message(), run.Time, run.Stunts.Count(), mission.Level.StuntsRequired)
			}
			if mission.Level.StuntsRequired > 0 && run.Stunts.Count() < mission.Level.StuntsRequired {
				t.Errorf("%s finished with %d stunts, want at least %d", name, run.Stunts.Count(), mission.Level.StuntsRequired)
			}
		}
	}
}
