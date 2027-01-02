package main

// Generate honest fixture claims with the current game's deterministic replay
// primitives. This avoids baking obsolete controls/terrain/scoring into the
// PocketBase smoke test. The actual HTTP hook must independently accept them.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"

	"github.com/signal-k/haphazard-martians/engine"
	"github.com/signal-k/haphazard-martians/game"
)

func claim(level, delay int, throttle float64) (game.RunClaim, bool) {
	l := game.GetLevel(level)
	d := game.StarterDesign()
	r := game.NewRun(l, d)
	r.Speed = game.DriveSpeed
	rec := &game.InputRecorder{}
	for i := 0; i < 60*130 && r.Outcome == game.Running; i++ {
		th := throttle
		if i < delay {
			th = 0
		}
		th, lean := rec.Next(th, 0)
		r.Lean = lean
		r.Step(engine.FixedDT, th)
	}
	if r.Outcome != game.Won {
		return game.RunClaim{}, false
	}
	var cells []map[string]any
	for _, c := range d.Cells {
		cells = append(cells, map[string]any{"x": c.X, "y": c.Y, "k": string(c.K)})
	}
	b, err := json.Marshal(cells)
	if err != nil {
		panic(err)
	}
	c := game.RunClaim{Level: level, Won: true, Stars: r.Stars(), Objectives: r.Objectives(), RulesVersion: game.RunVersionFor(level), Samples: r.SamplesGot(), Score: r.Score().Total(), Cost: d.Cost(), Time: math.Round(r.Time*10) / 10, Design: b, Inputs: rec.Encode()}
	if why := game.CheckRun(c); why != "" {
		panic(fmt.Sprintf("generated honest fixture failed replay: %s", why))
	}
	return c, true
}

func main() {
	// Keep both level-2 objective masks equal, but scores distinctly different
	// so a lower real win cannot lower the leaderboard or fake a higher score.
	// Variation is deterministic; if current content cannot supply such a pair,
	// fail rather than skip or weaken the backend assertion.
	var candidates []game.RunClaim
	for _, throttle := range []float64{1, 0.9, 0.8} {
		for _, delay := range []int{0, 30, 60, 120, 240} {
			if c, ok := claim(2, delay, throttle); ok {
				candidates = append(candidates, c)
			}
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].Score > candidates[j].Score })
	for _, a := range candidates {
		for _, b := range candidates {
			if a.Objectives == b.Objectives && a.Samples == b.Samples && a.Score-b.Score > 5 {
				if err := json.NewEncoder(os.Stdout).Encode([]game.RunClaim{a, b}); err != nil {
					panic(err)
				}
				return
			}
		}
	}
	panic("could not generate two honest level-2 wins with equal objectives and distinct scores")
}
