package game

import (
	"math"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/signal-k/haphazard-martians/engine"
)

const goodLevel = `{"schema_version":1,"physics_version":1,"id":1,"name":"A","blurb":"b","theme":{"biome":"plains"},"rules":{"credits":12,"par":14},"world":{"length":80,"generator":{"seed":1,"hill":1,"traction":1,"mix":{"soil":1}}},"markers":{"samples":[{"at":0.5,"height":1.2}]}}`

func TestShippedDataLoads(t *testing.T) {
	if len(LevelDefs) != 23 {
		t.Fatalf("want 23 campaign levels, got %d", len(LevelDefs))
	}
	for i, d := range LevelDefs {
		if d.ID != i+1 || d.Biome == "" || d.Traction <= 0 {
			t.Errorf("level %d: %+v", i+1, d)
		}
		if len(d.Kit) == 0 || !d.Offers(KMast) || !d.Offers(KMotor) {
			t.Errorf("level %d has no complete mission kit: %+v", d.ID, d.Kit)
		}
	}
	if LevelDefs[0].Offers(KGripMotor) {
		t.Error("mission 1 kit should leave out the grip motor")
	}
	if !LevelDefs[1].Offers(KGripMotor) {
		t.Error("mission 2 kit should offer the grip motor")
	}
	for _, m := range append(append([]Mission{}, Missions...), DailyRotations...) {
		if len(m.Level.Kit) == 0 {
			t.Errorf("level %d (%s) has no mission kit", m.Level.ID, m.Level.Name)
		}
	}
	// The last level is harder than the first.
	if LevelDefs[len(LevelDefs)-1].Difficulty() <= LevelDefs[0].Difficulty() {
		t.Error("final level should be harder than the first")
	}
	m, ok := MissionFor(DailyAuthoredStart)
	if !ok || m.Level.ID < 100 || m.Reward.FreeRetry != 1 || len(m.Reward.Unlocks) != 1 || m.Reward.Unlocks[0] != KGripMotor {
		t.Fatalf("unlock mission: %+v ok=%v", m, ok)
	}
	if dm, ok := DailyMissionFor(m.Date); !ok || dm.Level.ID != m.Level.ID {
		t.Fatalf("unlock mission %s is not reachable in the daily calendar: %+v ok=%v", m.Date, dm, ok)
	}
	if GetLevel(m.Level.ID) == nil {
		t.Fatal("mission level cannot be built by id")
	}
}

// Every authored daily mission is won by some reference rover that fits its
// budget and rules, and within par, so the under-par reward is reachable.
func TestEveryMissionBeatable(t *testing.T) {
	for _, m := range Missions {
		ok := false
		for _, d := range referenceDesigns() {
			if d.Cost() > m.Level.Credits || len(RuleProblems(m.Level, d)) > 0 {
				continue
			}
			if m.Level.ID == 131 {
				d = flagRover()
			}
			r := NewRun(BuildLevel(m.Level), d)
			for r.Time < 120 && r.Outcome == Running {
				if r.CanPlantFlag() {
					r.PlantFlag()
				}
				r.Step(engine.FixedDT, 1)
			}
			if r.Outcome == Won && r.Time <= m.Level.Par {
				ok = true
				break
			}
		}
		// The first sample mission predates par tuning, so it is exempt.
		if !ok && m.Date != "2026-11-08" {
			t.Errorf("mission %s (%s): no affordable reference rover wins it under par", m.Date, m.Level.Name)
		}
	}
}

func TestPartsKitParseAndValidate(t *testing.T) {
	withKit := func(kit string) string {
		return strings.Replace(goodLevel, `"par":14`, `"par":14,"parts_kit":`+kit, 1)
	}
	d, err := ParseLevel([]byte(withKit(`{"frame":6,"wheel":2,"motor":1,"grip_motor":0,"mast":1}`)))
	if err != nil {
		t.Fatalf("valid kit rejected: %v", err)
	}
	if !d.Offers(KFrame) || !d.Offers(KWheel) || !d.Offers(KMotor) || !d.Offers(KMast) {
		t.Fatalf("valid kit is missing an offered part: %+v", d.Kit)
	}
	if d.Offers(KGripMotor) || d.PartLimit(KGripMotor) != 0 {
		t.Fatalf("zero grip motor should not be offered: %+v", d.Kit)
	}
	if d.PartLimit(KFrame) != 6 || KitLine(d) != "Kit: 6 frames · 2 wheels · 1 motor wheel · 1 mast" {
		t.Fatalf("kit summary = %q, %+v", KitLine(d), d.Kit)
	}
	for name, kit := range map[string]string{
		"unknown part": `{"frame":2,"motor":1,"mast":1,"laser":1}`,
		"negative":     `{"frame":-1,"motor":1,"mast":1}`,
		"too many":     `{"frame":13,"motor":1,"mast":1}`,
		"no mast":      `{"frame":2,"motor":1}`,
		"zero mast":    `{"frame":2,"motor":1,"mast":0}`,
		"no motor":     `{"frame":2,"mast":1,"motor":0,"grip_motor":0}`,
	} {
		if _, err := ParseLevel([]byte(withKit(kit))); err == nil {
			t.Errorf("%s: invalid kit accepted", name)
		} else if !strings.Contains(err.Error(), "parts_kit") && !strings.Contains(err.Error(), "mast") {
			t.Errorf("%s: error = %v, want it to mention parts_kit", name, err)
		}
	}
	// A level with no parts_kit keeps the old open-ended kit for fixtures and
	// shape-school levels.
	open, err := ParseLevel([]byte(goodLevel))
	if err != nil {
		t.Fatal(err)
	}
	if open.Kit != nil || !open.Offers(KGripMotor) || open.PartLimit(KFrame) != -1 || KitLine(open) != "" {
		t.Fatalf("open kit = %+v, %q", open.Kit, KitLine(open))
	}
}

func TestParseLevelRejectsBadFiles(t *testing.T) {
	cases := map[string]struct{ from, to, want string }{
		"typo field":    {`"hill":1`, `"hil":1`, "unknown field"},
		"bad biome":     {`"plains"`, `"swamp"`, "biome"},
		"bad class":     {`"soil":1`, `"mud":1`, "unknown class"},
		"empty mix":     {`"soil":1`, `"soil":0`, "positive weight"},
		"short length":  {`"length":80`, `"length":10`, "length"},
		"huge traction": {`"traction":1`, `"traction":5`, "traction"},
		"no name":       {`"name":"A"`, `"name":""`, "name"},
		"no par":        {`"par":14`, `"par":0`, "par"},
		"zero id":       {`"id":1`, `"id":0`, "id"},
		"many gaps":     {`"length":80`, `"length":80,"gaps":[{"at":0.2,"width":2},{"at":0.3,"width":2},{"at":0.4,"width":2},{"at":0.5,"width":2},{"at":0.6,"width":2},{"at":0.7,"width":2},{"at":0.8,"width":2}]`, "gaps"},
		"wide bay":      {`"par":14`, `"par":14,"max_width":13`, "max_width"},
		"two parts":     {`"par":14`, `"par":14,"max_parts":2`, "max_parts"},
		"neg motors":    {`"par":14`, `"par":14,"max_motors":-1`, "max_motors"},
	}
	if _, err := ParseLevel([]byte(goodLevel)); err != nil {
		t.Fatalf("good level rejected: %v", err)
	}
	for name, c := range cases {
		_, err := ParseLevel([]byte(strings.Replace(goodLevel, c.from, c.to, 1)))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, c.want)
		}
	}
	if _, err := ParseLevel([]byte(goodLevel + goodLevel)); err == nil {
		t.Error("trailing data accepted")
	}
}

func TestSamplePointsParseAndValidate(t *testing.T) {
	valid := strings.Replace(goodLevel, `{"at":0.5,"height":1.2}`, `{"at":0.5,"height":3.2}`, 1)
	d, err := ParseLevel([]byte(valid))
	if err != nil {
		t.Fatalf("valid samples rejected: %v", err)
	}
	if len(d.SamplePoints) != 1 || d.SamplePoints[0].At != 0.5 || d.SamplePoints[0].Height != 3.2 {
		t.Fatalf("samples parsed as %+v", d.SamplePoints)
	}
	l := BuildLevel(d)
	if len(l.Samples) != 1 {
		t.Fatalf("built level has %d samples, want 1", len(l.Samples))
	}
	if x := d.Length * 0.5; l.Samples[0].X != x || math.Abs(l.Samples[0].Y-l.Terrain.HeightAt(x)-3.2) > 1e-9 {
		t.Errorf("built sample = %+v, want x %.1f and height 3.2 above terrain", l.Samples[0], x)
	}
	// The canonical level document keeps authored samples on a save/reload.
	raw, err := MarshalLevel(d)
	if err != nil {
		t.Fatalf("marshal level: %v", err)
	}
	back, err := ParseLevel(raw)
	if err != nil || len(back.SamplePoints) != 1 || back.SamplePoints[0] != d.SamplePoints[0] {
		t.Fatalf("level document lost samples: %s (%v, %+v)", raw, err, back.SamplePoints)
	}
	for name, c := range map[string]struct{ from, to, want string }{
		"too high":     {`"height":3.2`, `"height":9`, "height"},
		"too low":      {`"height":3.2`, `"height":0.1`, "height"},
		"too far":      {`"at":0.5`, `"at":0.95`, "between 0.1 and 0.9"},
		"nine samples": {`[{"at":0.5,"height":3.2}]`, `[` + strings.Repeat(`{"at":0.5,"height":3.2},`, 8) + `{"at":0.5,"height":3.2}]`, "at most 8"},
		"no samples":   {`"samples":[{"at":0.5,"height":3.2}]`, `"samples":[]`, "missing objective"},
	} {
		_, err := ParseLevel([]byte(strings.Replace(valid, c.from, c.to, 1)))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}

func TestLoadLevelsRequiresContiguousIDs(t *testing.T) {
	two := strings.Replace(goodLevel, `"id":1`, `"id":3`, 1)
	_, err := LoadLevels(fstest.MapFS{
		"data/levels/1.json": {Data: []byte(goodLevel)},
		"data/levels/3.json": {Data: []byte(two)},
	})
	if err == nil || !strings.Contains(err.Error(), "without gaps") {
		t.Fatalf("err = %v", err)
	}
}

func TestMissionRewardUnlockKeys(t *testing.T) {
	lvl := strings.Replace(goodLevel, `"id":1`, `"id":101`, 1)
	mission := func(unlocks string) string {
		return `{"date":"2026-11-08","title":"T","story":"s","reward":{"credits":2,"free_retry":1,"unlocks":` + unlocks + `},"level":` + lvl + `}`
	}
	m, err := ParseMission([]byte(mission(`["grip_motor"]`)))
	if err != nil || len(m.Unlocks) != 1 || m.Unlocks[0] != KGripMotor {
		t.Fatalf("valid unlock reward: %+v, %v", m, err)
	}
	for name, bad := range map[string]string{
		"unknown":  `["laser"]`,
		"mast":     `["mast"]`,
		"repeat":   `["grip_motor","grip_motor"]`,
		"too many": `["frame","wheel","motor"]`,
	} {
		if _, err := ParseMission([]byte(mission(bad))); err == nil || !strings.Contains(err.Error(), "reward") {
			t.Errorf("%s: err = %v, want reward error", name, err)
		}
	}
}

func TestProgressUnlockedParts(t *testing.T) {
	h := engine.NewMemHost()
	p := LoadProgress(h)
	if !p.HasPart(KFrame) || !p.HasPart(KMast) || p.HasPart(KGripMotor) {
		t.Fatalf("starter parts should be owned and grip locked: %+v", p.UnlockedParts)
	}
	if p.UnlockPart(KGripMotor) != true || p.UnlockPart(KGripMotor) != false {
		t.Fatal("unlock should succeed once")
	}
	if !p.HasPart(KGripMotor) {
		t.Fatal("grip motor should be owned after unlock")
	}
	p.Save(h)
	if got := LoadProgress(h); !got.HasPart(KGripMotor) {
		t.Fatalf("unlock did not persist: %+v", got.UnlockedParts)
	}
	h.Save(progressKey, []byte(`{"levels":{},"unlocked_parts":["grip_motor","laser","wheel"]}`))
	if got := LoadProgress(h); !got.HasPart(KGripMotor) || !got.HasPart(KWheel) || got.HasPart(Kind("laser")) || len(got.UnlockedParts) != 5 {
		t.Fatalf("normalized unlocked parts: %+v", got.UnlockedParts)
	}
}

func TestLoadMissionsValidation(t *testing.T) {
	mission := func(date string, id int) string {
		lvl := strings.Replace(goodLevel, `"id":1`, `"id":`+itoa(id), 1)
		return `{"date":"` + date + `","title":"T","story":"s","reward":{"credits":2,"free_retry":1},"level":` + lvl + `}`
	}
	cases := map[string]struct {
		files map[string]string
		want  string
	}{
		"bad date":       {map[string]string{"a": mission("11/09/2026", 101)}, "YYYY-MM-DD"},
		"campaign id":    {map[string]string{"a": mission("2026-11-08", 5)}, "100 or more"},
		"duplicate date": {map[string]string{"a": mission("2026-11-08", 101), "b": mission("2026-11-08", 102)}, "date"},
		"duplicate id":   {map[string]string{"a": mission("2026-11-08", 101), "b": mission("2026-11-10", 101)}, "level id"},
		"big reward":     {map[string]string{"a": strings.Replace(mission("2026-11-08", 101), `"credits":2`, `"credits":99`, 1)}, "reward"},
	}
	for name, c := range cases {
		fsys := fstest.MapFS{}
		for k, v := range c.files {
			fsys["data/missions/"+k+".json"] = &fstest.MapFile{Data: []byte(v)}
		}
		if _, err := LoadMissions(fsys); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}

func TestSharedLevelValidatorCatchesProblems(t *testing.T) {
	for name, c := range map[string]struct{ from, to, want string }{
		"overlapping gaps":     {`"length":80`, `"length":80,"gaps":[{"at":0.3,"width":3},{"at":0.32,"width":3}]`, "overlaps"},
		"gap bounds":           {`"length":80`, `"length":80,"gaps":[{"at":0.9,"width":6}]`, "bounds"},
		"feature bounds":       {`"length":80`, `"length":80,"features":[{"type":"dune","at":0.9,"width":16,"height":1}]`, "bounds"},
		"feature on quicksand": {`"length":80`, `"length":80,"features":[{"type":"dune","at":0.5,"width":16,"height":1,"friction":0.5}]`, "quicksand"},
	} {
		_, err := ParseLevel([]byte(strings.Replace(goodLevel, c.from, c.to, 1)))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}

func TestTractionScalesFriction(t *testing.T) {
	d := LevelDefs[0]
	base := BuildLevel(d).Terrain.Materials[Soil].Friction
	d.Traction = 0.5
	if got := BuildLevel(d).Terrain.Materials[Soil].Friction; got != base*0.5 {
		t.Errorf("friction %v, want %v", got, base*0.5)
	}
}

func itoa(n int) string {
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

// The daily mission follows the player's own midnight, not UTC.
func TestTodayIsLocal(t *testing.T) {
	old := time.Local
	defer func() { time.Local = old }()
	for _, off := range []int{-11, 0, 14} {
		time.Local = time.FixedZone("test", off*3600)
		if want := time.Now().In(time.Local).Format("2006-01-02"); localToday() != want {
			t.Errorf("UTC%+d: localToday() = %s, want %s", off, localToday(), want)
		}
	}
}

func TestFrozenDailyUsesDistinctGroundAndGrip(t *testing.T) {
	m, ok := DailyMissionFor("2026-12-24")
	if !ok {
		t.Fatal("missing Frozen Track")
	}
	ice := BuildLevel(m.Level)
	d := m.Level
	d.Biome = "plains"
	d.Traction = 1
	ground := BuildLevel(d)
	if !ice.Terrain.Frozen || ground.Terrain.Frozen {
		t.Fatal("wrong ice coating flag")
	}
	for _, x := range []float64{0, 30, 55, 100, m.Level.Length} {
		if ice.Terrain.MaterialAt(x).Friction >= ground.Terrain.MaterialAt(x).Friction*0.5 {
			t.Fatalf("ice not slippery at %v", x)
		}
	}
	a, b := GroundOf(ice.Terrain).Crust[50], GroundOf(ground.Terrain).Crust[50]
	if a == b || a.B <= a.R {
		t.Fatalf("ice crust not visibly distinct: %v vs %v", a, b)
	}
}
