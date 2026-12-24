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
	}
}
