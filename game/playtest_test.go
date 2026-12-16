package game

import (
	"reflect"
	"testing"
)

// Every campaign level, authored daily mission and rotation map appears in the
// campaign balance sweep with its own source label and non-nil level.
func TestCampaignBalanceCoversEveryLevel(t *testing.T) {
	levels := CampaignLevels()
	if want := len(LevelDefs) + len(Missions) + len(DailyRotations); len(levels) != want {
		t.Fatalf("campaign levels %d, want %d", len(levels), want)
	}
	seen := map[string]bool{}
	sources := map[string]int{}
	for _, pl := range levels {
		if pl.Level == nil || pl.Source == "" {
			t.Fatalf("incomplete playtest level: %+v", pl)
		}
		key := pl.Source + ":" + pl.Level.Name
		if seen[key] {
			t.Fatalf("duplicate playtest level %s", key)
		}
		seen[key] = true
	}
	reports := CampaignBalance([]Design{StarterDesign()})
	if len(reports) != len(levels) {
		t.Fatalf("reports %d, want %d", len(reports), len(levels))
	}
	for i, r := range reports {
		if r.Level.ID != levels[i].Level.ID || r.Level.Name != levels[i].Level.Name || r.Source != levels[i].Source {
			t.Fatalf("report %d does not match level: %+v", i, r)
		}
		if r.Winners > r.Legal || r.UnderPar > r.Winners {
			t.Fatalf("%s: impossible report %+v", r.Source, r)
		}
		sources[r.Source]++
	}
	if sources["campaign"] != len(LevelDefs) {
		t.Errorf("campaign reports %d, want %d", sources["campaign"], len(LevelDefs))
	}
	if reports[0].Winners == 0 {
		t.Fatal("starter should win campaign level 1 in the balance report")
	}
}

// The playtest harness must stay deterministic and play by the real rules.
func TestPlaytestIsDeterministicAndFollowsTheRules(t *testing.T) {
	pool := GenerateDesigns(8, 3)
	if len(pool) != 8 {
		t.Fatalf("pool %d", len(pool))
	}
	for _, d := range pool {
		if len(d.Validate(1<<30)) != 0 {
			t.Fatalf("invalid design %s", d.Key())
		}
	}
	lab := NewLab(ExpeditionLevels, pool)
	a := lab.Play(ShippedEconomy(), 20, 7)
	b := NewLab(ExpeditionLevels, GenerateDesigns(8, 3)).Play(ShippedEconomy(), 20, 7)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("not deterministic:\n%+v\n%+v", a, b)
	}
	for kind, tl := range a {
		failed := tl.FailedAt[0] + tl.FailedAt[1] + tl.FailedAt[2]
		if tl.Runs != 20 || tl.Completed+failed != tl.Runs {
			t.Fatalf("%s tally does not add up: %+v", kind, tl)
		}
	}
	// No par reward and no salvage: a winner can never end with more than it started.
	flat := Economy{StartingCredits: 20}
	for i := uint64(0); i < 10; i++ {
		r := lab.PlayExpedition(Tinkerer, flat, i)
		if r.ParAwards != 0 || r.SalvageCredits != 0 || r.Exp.Credits > 20 {
			t.Fatalf("flat economy leaked credits: %+v %v", r.Exp, r.Log)
		}
	}
}
