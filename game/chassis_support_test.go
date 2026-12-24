package game

import (
	"github.com/signal-k/haphazard-martians/engine"
	"testing"
)

func TestChassisSupportOnIdenticalFlatTerrain(t *testing.T) {
	l := BuildLevel(trainingLevel(821, "chassis test", false))
	shortBeam := design(Cell{0, 0, KWheel}, Cell{1, 0, KFrame}, Cell{2, 0, KFrame}, Cell{3, 0, KFrame}, Cell{4, 0, KMotor}, Cell{2, 1, KMast})
	longerBeam := design(Cell{0, 0, KWheel}, Cell{1, 0, KFrame}, Cell{2, 0, KFrame}, Cell{3, 0, KFrame}, Cell{4, 0, KFrame}, Cell{5, 0, KMotor}, Cell{2, 1, KMast})
	twoWheel := longFrame(6, true)
	manyWheels := Design{Cells: append([]Cell(nil), twoWheel.Cells...)}
	for x := 1; x <= 6; x++ {
		manyWheels.Set(x, 0, KWheel)
	}
	unbraced := longFrame(6, false)
	for _, case_ := range []struct {
		name    string
		d       Design
		wantWin bool
	}{{"short straight span (3 frames)", shortBeam, false}, {"ordinary straight span (4 frames)", longerBeam, false}, {"braced end-wheel chassis", twoWheel, true}, {"wheel under each cell", manyWheels, true}, {"unsupported straight beam", unbraced, false}} {
		if problems := case_.d.Validate(40); len(problems) != 0 {
			t.Fatalf("%s invalid: %v", case_.name, problems)
		}
		r := NewRun(l, case_.d)
		r.Speed = DriveSpeed
		count := len(r.World.Cons)
		for i := 0; i < 4000 && r.Outcome == Running && !r.IsStuck(); i++ {
			r.Step(engine.FixedDT, 1)
		}
		t.Logf("%s: %.1fs %.1fm/s progress %.2f scrapes %d constraints %d/%d", case_.name, r.Time, r.TopSpeed, r.Progress(), r.Scrapes, len(r.World.Cons), count)
		if len(r.World.Cons) != count {
			t.Errorf("%s lost joints without scrapping", case_.name)
		}
		if (r.Outcome == Won) != case_.wantWin {
			t.Errorf("%s unexpected outcome %d, diagnose %v", case_.name, r.Outcome, r.Diagnose())
		}
	}
}

// The exact 18-credit layout reported by Liam, normalized to nonnegative grid columns.
func reportedChassis() Design {
	return design(Cell{0, 0, KMotor}, Cell{1, 0, KWheel}, Cell{4, 0, KWheel}, Cell{5, 0, KMotor}, Cell{1, 1, KFrame}, Cell{2, 1, KFrame}, Cell{3, 1, KFrame}, Cell{4, 1, KFrame}, Cell{3, 2, KMast})
}
func TestReportedMission8Chassis(t *testing.T) {
	d := reportedChassis()
	if d.Cost() != 18 || len(d.Validate(40)) != 0 {
		t.Fatal("reported design must match player layout")
	}
	for _, l := range []*Level{BuildLevel(trainingLevel(821, "flat", false)), GetLevel(8)} {
		r := NewRun(l, d)
		r.Speed = DriveSpeed
		for i := 0; i < 180 && r.Outcome == Running; i++ {
			r.Step(engine.FixedDT, 0)
		}
		t.Logf("%s settled: center=%+v scrapes=%d", l.Name, r.Rover.Center(), r.Scrapes)
		for i := 0; i < 4000 && r.Outcome == Running && !r.IsStuck(); i++ {
			r.Step(engine.FixedDT, 1)
		}
		t.Logf("%s actual drive: time %.2fs speed %.2fm/s progress %.3f scrapes %d outcome %d cause %+v", l.Name, r.Time, r.TopSpeed, r.Progress(), r.Scrapes, r.Outcome, r.Diagnose())
		if r.Progress() > .10 || r.Scrapes < 1 || !r.hasBentFrame() {
			t.Fatal("legacy reported collapse fixture changed unexpectedly")
		}

	}
}

func TestPrototypeStructuralFrameBend(t *testing.T) {
	d := reportedChassis()
	short := design(Cell{0, 0, KWheel}, Cell{1, 0, KFrame}, Cell{2, 0, KFrame}, Cell{3, 0, KFrame}, Cell{4, 0, KMotor}, Cell{2, 1, KMast})
	long := longFrame(6, false)
	bad := design(Cell{0, 0, KWheel}, Cell{1, 0, KMotor}, Cell{1, 1, KFrame}, Cell{2, 1, KFrame}, Cell{3, 1, KFrame}, Cell{4, 1, KFrame}, Cell{5, 1, KFrame}, Cell{5, 2, KFrame}, Cell{5, 3, KMast})
	gap := trainingLevel(821, "wide gap", false)
	gap.Gaps = []Gap{{At: .55, Width: 8}}
	for _, x := range []struct {
		name  string
		d     Design
		level LevelDef
	}{{"reported flat", d, trainingLevel(821, "flat", false)}, {"reported Dune Sea", d, GetLevel(8).LevelDef}, {"short", short, trainingLevel(821, "flat", false)}, {"long", long, trainingLevel(821, "flat", false)}, {"overloaded nose", bad, trainingLevel(821, "flat", false)}, {"unbridgeable gap", short, gap}} {
		for _, stiff := range []float64{0, .025, .12, .35} {
			l := x.level
			l.StructuralStiffness = stiff
			r := NewRun(BuildLevel(l), x.d)
			r.Speed = DriveSpeed
			for i := 0; i < 180 && r.Outcome == Running; i++ {
				r.Step(engine.FixedDT, 0)
			}
			for i := 0; i < 4000 && r.Outcome == Running && !r.IsStuck(); i++ {
				r.Step(engine.FixedDT, 1)
			}
			t.Logf("%s stiffness %.3f: %.1fs, peak %.2f, progress %.2f, scrapes %d, outcome %v", x.name, stiff, r.Time, r.TopSpeed, r.Progress(), r.Scrapes, r.Outcome)
			if stiff == .12 {
				switch x.name {
				case "reported flat", "short":
					if r.Outcome != Won || r.Scrapes != 0 {
						t.Errorf("%s still folds", x.name)
					}
				case "reported Dune Sea":
					if r.Progress() < .15 || r.Scrapes != 0 {
						t.Error("reported rover still folding")
					}
				case "overloaded nose":
					if r.TopSpeed >= 2 || r.Scrapes == 0 {
						t.Error("heavy overhang became immune to weight")
					}
				case "unbridgeable gap":
					if r.Outcome == Won {
						t.Error("unbridgeable gap became trivial")
					}
				}
			}
		}
	}
}
