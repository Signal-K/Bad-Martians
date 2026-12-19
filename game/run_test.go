package game

import (
	"math"
	"testing"

	"github.com/signal-k/haphazard-martians/engine"
	"github.com/signal-k/haphazard-martians/physics"
)

func drive(l *Level, d Design, maxT float64) *Run {
	r := NewRun(l, d)
	for r.Time < maxT && r.Outcome == Running {
		r.Step(engine.FixedDT, 1)
	}
	return r
}

func TestStarterFinishesLevel1(t *testing.T) {
	r := drive(GetLevel(1), StarterDesign(), 90)
	t.Logf("outcome=%v t=%.1f x=%.1f samples=%d", r.Outcome, r.Time, r.Rover.Center().X, r.SamplesGot())
	if r.Outcome != Won {
		t.Fatalf("starter should win level 1: %v", r.Outcome.Message())
	}
}

func TestStarterNoTiltCompletesCampaignAndDailyRoute(t *testing.T) {
	for _, l := range []*Level{GetLevel(1), GetLevel(2)} {
		r := drive(l, StarterDesign(), 90)
		if r.Outcome != Won {
			t.Errorf("starter with no commanded tilt should finish campaign %d: %s", l.ID, r.Outcome.Message())
		}
	}
	m, ok := DailyMissionFor("2026-12-19")
	if !ok {
		t.Fatal("daily fixture 2026-12-19 is missing")
	}
	r := drive(BuildLevel(m.Level), referenceDesigns()["tri"], 120)
	if r.Outcome != Won || r.Objectives()&StarFinish == 0 {
		t.Errorf("parts-only tri build should finish daily %s without commanded tilt: outcome=%v objectives=%03b", m.Title, r.Outcome, r.Objectives())
	}
}

// Star objectives are independent: a fast run earns the par star even without
// every sample, and a complete run earns the goal star even over par.
func TestStarsAreIndependent(t *testing.T) {
	newRun := func(samples []bool, tm float64) *Run {
		r := &Run{Level: &Level{LevelDef: LevelDef{Par: 15}}, Outcome: Won, Got: samples, Time: tm}
		return r
	}
	all := []bool{true, true, true}
	if r := newRun(all, 14); r.Stars() != 3 || r.Objectives() != StarFinish|StarGoal|StarPar {
		t.Errorf("fast complete run: %d stars, bits %d", r.Stars(), r.Objectives())
	}
	partial := []bool{true, false, true}
	if r := newRun(partial, 14); r.Stars() != 2 || r.Objectives() != StarFinish|StarPar {
		t.Errorf("fast run with a missing sample: %d stars, bits %d", r.Stars(), r.Objectives())
	}
	if r := newRun(all, 16); r.Stars() != 2 || r.Objectives() != StarFinish|StarGoal {
		t.Errorf("slow complete run: %d stars, bits %d", r.Stars(), r.Objectives())
	}
	if r := newRun(partial, 16); r.Stars() != 1 || r.Objectives() != StarFinish {
		t.Errorf("slow partial run: %d stars, bits %d", r.Stars(), r.Objectives())
	}
	r := newRun(all, 14)
	r.Outcome = Fell
	if r.Stars() != 0 || r.Objectives() != 0 {
		t.Errorf("lost run earned stars: %d bits %d", r.Stars(), r.Objectives())
	}
}

// The mast is the camera, not a hand: a sample touching only the mast is not
// collected, while a sample touching a rover body is.
func TestMastDoesNotCollectSamples(t *testing.T) {
	r := NewRun(GetLevel(1), StarterDesign())
	r.Got = make([]bool, len(r.Level.Samples))
	mast := r.Rover.Mast()
	if mast == nil {
		t.Fatal("starter has no mast")
	}
	r.Level.Samples[0] = mast.Pos.Add(engine.V(0, 1.0))
	r.collectSamples()
	if r.Got[0] {
		t.Fatal("the mast collected a sample")
	}
	r.Level.Samples[0] = r.Rover.Bodies[0].Pos
	r.collectSamples()
	if !r.Got[0] {
		t.Fatal("a non-mast body failed to collect a sample it touched")
	}
}

// The finish belongs to the rover body, not to a mast that reaches ahead.
func TestFinishNeedsTheBodyCentreNotTheMast(t *testing.T) {
	r := &Run{Level: &Level{GoalX: 10}, Rover: &Rover{
		Cells:  []Cell{{0, 0, KWheel}, {1, 0, KMast}},
		Bodies: []*physics.Body{{Pos: engine.V(6, 0), InvMass: 1}, {Pos: engine.V(12, 0), InvMass: 1}},
	}}
	if r.atFinish(r.Rover.Center()) {
		t.Fatal("a mast past the line finished the run before the body centre")
	}
	r.Rover.Bodies[0].Pos = engine.V(10, 0)
	if !r.atFinish(r.Rover.Center()) {
		t.Fatal("the body centre past the line did not finish the run")
	}
}

// Default samples sit within reach of the driving line, so no mission needs a
// tall mast to reach the goal star.
func TestDefaultSamplesAreLow(t *testing.T) {
	defs := append([]LevelDef(nil), LevelDefs...)
	for _, m := range Missions {
		defs = append(defs, m.Level)
	}
	for _, m := range DailyRotations {
		defs = append(defs, m.Level)
	}
	for _, def := range defs {
		if len(def.SamplePoints) > 0 {
			continue
		}
		l := BuildLevel(def)
		for i, sm := range l.Samples {
			if h := sm.Y - l.Terrain.HeightAt(sm.X); h > 1.3+1e-9 {
				t.Errorf("level %d sample %d floats %.1f m above the ground; default samples must be low", def.ID, i+1, h)
			}
		}
	}
}

// A tall starter rover (two frames under the mast) must not earn more stars
// than the low starter just because its mast is higher.
func TestTallMastDoesNotAddAStar(t *testing.T) {
	tall := StarterDesign()
	tall.Set(2, 1, KFrame)
	tall.Set(2, 2, KFrame)
	tall.Set(2, 3, KMast)
	shortRun := drive(GetLevel(1), StarterDesign(), 90)
	tallRun := drive(GetLevel(1), tall, 90)
	if shortRun.Outcome != Won || tallRun.Outcome != Won {
		t.Fatalf("outcomes: starter %v, tall %v", shortRun.Outcome, tallRun.Outcome)
	}
	if tallRun.Objectives()&StarGoal != shortRun.Objectives()&StarGoal {
		t.Errorf("tall rover goal star differs: starter bits %d, tall bits %d", shortRun.Objectives(), tallRun.Objectives())
	}
	if tallRun.Stars() > shortRun.Stars() {
		t.Errorf("tall rover earned more stars: starter %d, tall %d", shortRun.Stars(), tallRun.Stars())
	}
}

func TestStarterIsValid(t *testing.T) {
	d := StarterDesign()
	if e := d.Validate(GetLevel(1).Credits); len(e) != 0 {
		t.Fatal(e)
	}
}

func TestLevelsDeterministic(t *testing.T) {
	a, b := GetLevel(3), GetLevel(3)
	for i := range a.Terrain.H {
		if a.Terrain.H[i] != b.Terrain.H[i] {
			t.Fatal("level generation not deterministic")
		}
	}
}

// A sturdy all-wheel-drive rover that every level must be beatable with.
func referenceDesign() Design {
	return Design{Cells: []Cell{
		{0, 0, KMotor}, {1, 0, KFrame}, {2, 0, KFrame}, {3, 0, KMotor},
		{0, 1, KFrame}, {1, 1, KFrame}, {2, 1, KMast}, {3, 1, KFrame},
	}}
}

// Every campaign level is won by at least one reference rover the player can
// afford on the base budget. Which rover differs by level: some want a short
// low rover, some three or four motors (see TestNoSingleDesignClearsEveryLevel).
func TestEveryLevelBeatable(t *testing.T) {
	for _, def := range LevelDefs {
		won := ""
		for name, d := range referenceDesigns() {
			if clears(def, d) {
				won = name
				break
			}
		}
		if won == "" {
			t.Errorf("level %d (%s): no affordable reference rover wins it", def.ID, def.Name)
		}
	}
}

func TestStarterCannotCoastThroughHardLevels(t *testing.T) {
	if r := drive(GetLevel(4), StarterDesign(), 120); r.Outcome == Won {
		t.Fatal("level 4 should require a better rover than the starter")
	}
}

func TestDesignRules(t *testing.T) {
	d := Design{}
	if len(d.Validate(99)) == 0 {
		t.Fatal("empty design must be invalid")
	}
	d = StarterDesign()
	d.Set(5, 5, KFrame) // floating, disconnected
	if len(d.Validate(99)) == 0 {
		t.Fatal("disconnected part must be invalid")
	}
	d = StarterDesign()
	d.Set(0, 1, KMast) // moves the mast, doesn't add a second
	n := 0
	for _, c := range d.Cells {
		if c.K == KMast {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("expected one mast, got %d", n)
	}
	if len(d.Validate(3)) == 0 {
		t.Fatal("over-budget must be invalid")
	}
}

// Levels must be bit-identical on every platform, or a run recorded on one
// device could not be checked on another. Hash values were taken on amd64 and
// must match under GOOS=js GOARCH=wasm too (see docs/PHYSICS.md); all 23 were
// checked identical on both on 26 Nov 2026 (wasm needs a minimal environment:
// -exec="env -i PATH=$PATH $(go env GOROOT)/lib/wasm/go_js_wasm_exec").
func TestLevelTerrainGolden(t *testing.T) {
	for _, def := range LevelDefs {
		h := TerrainHash(BuildLevel(def))
		t.Logf("level %d terrain %016x", def.ID, h)
		if want, ok := goldenTerrain[def.ID]; ok && want != h {
			t.Errorf("level %d terrain changed: %016x, want %016x", def.ID, h, want)
		}
	}
}

var goldenTerrain = map[int]uint64{
	1: 0xb67c4e8e94c2a439, 2: 0x09949dd96fde6ad0, 3: 0xc8bc62061a4bd331,
	4: 0x92e4b29f90e8f121, 5: 0x59623bb489b88f1a, 6: 0x4788db925cb3ca10,
	7: 0x8241255e5b27327b, 8: 0x17edd20a2d02dbd4, 9: 0x4a4816960508af8e,
	10: 0xf7d1981661f7bf70, 11: 0x69d83337177d062f, 12: 0xed22824d7ed5dc81,
	13: 0x2468007f7fdc2487, 14: 0xc6b5fcea1f662ef3, 15: 0x3b07cfd5efdbe6a0,
	16: 0xdb35bad35f376ef3, 17: 0xc35d3dd0f9223aec, 18: 0xc1847fa32d079479,
	19: 0x2ed8367a4eec2a19, 20: 0xc32e13e96704ea9c, 21: 0x4fecd728526e2ab1,
	22: 0xfc4c39b954e58256, 23: 0x9ac28b3388640e72,
}

// A rover whose motor wheel never touches the ground goes nowhere: after a few
// seconds of trying the Restart offer appears, and scrapping it fails the run
// and costs an expedition the parts.
func TestStuckRoverOffersRestartAndScrapCostsParts(t *testing.T) {
	d := Design{Cells: []Cell{{0, 0, KFrame}, {1, 0, KFrame}, {2, 0, KFrame}, {1, 1, KMotor}, {2, 1, KMast}}}
	if errs := d.Validate(99); len(errs) > 0 {
		t.Fatal(errs)
	}
	r := NewRun(GetLevel(1), d)
	for i := 0; i < 60*3 && !r.IsStuck(); i++ {
		r.Step(1.0/60, 1)
	}
	if r.IsStuck() {
		t.Fatal("stuck offered too early")
	}
	for i := 0; i < 60*3 && !r.IsStuck(); i++ {
		r.Step(1.0/60, 1)
	}
	if !r.IsStuck() || r.Outcome != Running {
		t.Fatalf("want the Restart offer with the run still going, stuck=%v outcome=%v", r.IsStuck(), r.Outcome)
	}
	c0 := r.Rover.Center()
	r.Scrap()
	for i := 0; i < 30; i++ {
		r.Debris(1.0 / 60)
	}
	if r.Outcome != Scrapped || len(r.World.Cons) != 0 {
		t.Fatalf("scrap: outcome %v, %d joints left", r.Outcome, len(r.World.Cons))
	}
	spread := 0.0
	for _, b := range r.Rover.Bodies {
		spread = max(spread, b.Pos.Sub(c0).Len())
	}
	if spread < 2 {
		t.Fatalf("parts did not fly apart: max %.2f m", spread)
	}
	e := NewExpedition()
	before := e.Credits
	e.Finish(false, d, 0, 0, 0)
	if e.Credits != before-d.Cost() {
		t.Fatalf("expedition kept the scrapped parts: %d -> %d", before, e.Credits)
	}
}

// The drive runs the sim DriveSpeed times faster with the same physics substep, so a
// level plays out the same in sim time in far fewer frames.
func TestDriveSpeedKeepsTheLevelButSavesFrames(t *testing.T) {
	play := func(speed float64) (*Run, int) {
		r := NewRun(GetLevel(1), StarterDesign())
		r.Speed = speed
		n := 0
		for r.Outcome == Running && n < 60*120 {
			r.Step(1.0/60, 1)
			n++
		}
		return r, n
	}
	base, n0 := play(0)
	fast, n1 := play(DriveSpeed)
	if base.Outcome != Won || fast.Outcome != Won {
		t.Fatalf("outcomes %v / %v", base.Outcome, fast.Outcome)
	}
	if math.Abs(fast.Time-base.Time) > 1.5 {
		t.Fatalf("sim time drifted: %.1f vs %.1f", base.Time, fast.Time)
	}
	if float64(n1) > float64(n0)/DriveSpeed*1.1 {
		t.Fatalf("not faster: %d frames vs %d", n1, n0)
	}
	if fast.TopSpeed < 1 {
		t.Fatalf("top speed not recorded: %.2f", fast.TopSpeed)
	}
}

// Pushing the stick up rocks the rover nose up; down, nose down. It matters
// most in the air, landing a jump.
func TestLeanTipsTheRover(t *testing.T) {
	tilt := func(lean float64) float64 {
		r := NewRun(GetLevel(1), StarterDesign())
		for _, b := range r.Rover.Bodies { // mid-jump
			b.Pos.Y += 4
			b.Prev.Y += 4
		}
		r.Lean = lean
		for i := 0; i < 30; i++ {
			r.Step(1.0/60, 0)
		}
		return PoseOf(r.Rover).Tilt
	}
	flat, up, down := tilt(0), tilt(1), tilt(-1)
	if !(up > flat+0.05 && down < flat-0.05) {
		t.Fatalf("lean did not tip: down %.3f flat %.3f up %.3f", down, flat, up)
	}
}

// The playtest jumble (motors buried in the frame) must be offered Restart
// within a few seconds, even while the player rocks it with the lean stick.
func TestJumbleIsOfferedRestartQuickly(t *testing.T) {
	jumble := Design{Cells: []Cell{
		{0, 3, KFrame}, {1, 3, KFrame}, {2, 3, KWheel},
		{0, 2, KFrame}, {1, 2, KMotor}, {2, 2, KFrame},
		{0, 1, KFrame}, {1, 1, KMotor}, {2, 1, KFrame}, {3, 1, KMast},
		{0, 0, KWheel}, {1, 0, KFrame}, {2, 0, KFrame},
	}}
	for _, rock := range []bool{false, true} {
		r := NewRun(GetLevel(1), jumble)
		for r.Time < StuckSeconds+2 && !r.IsStuck() {
			if rock {
				r.Lean = 1
				if int(r.Time/0.6)%2 == 1 {
					r.Lean = -1
				}
			}
			r.Step(1.0/60, 1)
		}
		if !r.IsStuck() {
			t.Fatalf("rocking=%v: no Restart offer after %.1fs", rock, r.Time)
		}
		t.Logf("rocking=%v: Restart offered at %.1fs", rock, r.Time)
	}
}

func TestOutcomeNamesTheRover(t *testing.T) {
	if got := Won.MessageFor("Dusty"); got != "Dusty reached the finish!" {
		t.Errorf("won: %q", got)
	}
	if got := Fell.MessageFor(""); got != "Rover was lost in a crevasse." {
		t.Errorf("unnamed: %q", got)
	}
	if Won.Message() != "Navcam reached the finish!" {
		t.Error("analytics wording changed")
	}
}
