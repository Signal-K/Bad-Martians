package game

import (
	"encoding/base64"
	"encoding/json"
	"github.com/signal-k/haphazard-martians/engine"
	"math"
	"strings"
	"testing"
)

func flagRover() Design { d := referenceDesigns()["truss6"]; d.Set(1, 1, KFlagPayload); return d }
func TestFlagRequiresExplicitInZoneActionAndReplay(t *testing.T) {
	l := GetLevel(131)
	d := flagRover()
	r := NewRun(l, d)
	r.Speed = DriveSpeed
	rec := &InputRecorder{}
	if r.PlantFlag() {
		t.Fatal("flag placed at start")
	}
	for r.Time < 110 && r.Outcome == Running && !r.CanPlantFlag() {
		th, lean := rec.Next(1, 0)
		r.Lean = lean
		r.Step(engine.FixedDT, th)
	}
	t.Logf("approach x %.2f time %.2f", r.Rover.Center().X, r.Time)
	if !r.CanPlantFlag() {
		t.Fatalf("cannot reach flag zone %v", r.Outcome)
	}
	beforeX, beforeTime := r.Rover.Center().X, r.Time
	for i := 0; i < 120; i++ {
		r.Step(engine.FixedDT, 1)
	}
	if r.Rover.Center().X != beforeX || r.Time != beforeTime || !r.CanPlantFlag() {
		t.Fatal("summit does not wait for action")
	}
	// Crossing the finish alone doesn't win, even if moving beyond the marker.
	if r.atFinish(engine.V(l.GoalX+1, 0)) {
		t.Fatal("unplanted flag won")
	}
	if mass := 1 / r.Rover.FlagBody().InvMass; mass != flagPayloadPart.Mass {
		t.Fatal(mass)
	}
	if !r.PlantFlag() {
		t.Fatal("valid action refused")
	}
	if r.FlagLoaded || !r.Rover.FlagReleased || 1/r.Rover.FlagBody().InvMass != emptyFlagRackMass {
		t.Fatal("payload did not unload")
	}
	rec.PlantFlag()
	if r.PlantFlag() {
		t.Fatal("duplicate flag action")
	}
	for r.Time < 119 && r.Outcome == Running {
		th, lean := rec.Next(1, 0)
		r.Lean = lean
		r.Step(engine.FixedDT, th)
	}
	if r.Outcome != Won || !r.FlagPlanted {
		t.Fatalf("flag run did not win: %v %.2f", r.Outcome, r.Rover.Center().X)
	}
	raw, _ := json.Marshal(d.Cells)
	claim := RunClaim{Level: 131, Won: true, Stars: r.Stars(), Objectives: r.Objectives(), RulesVersion: FlagRunVersion, Samples: r.SamplesGot(), Score: r.Score().Total(), Cost: d.Cost(), Time: math.Round(r.Time*10) / 10, Design: raw, Inputs: rec.Encode()}
	if why := CheckRun(claim); why != "" {
		t.Fatalf("valid action replay rejected: %s", why)
	}
	missing := claim
	plain := referenceDesigns()["tri"]
	missing.Design, _ = json.Marshal(plain.Cells)
	missing.Cost = plain.Cost()
	if why := CheckRun(missing); !strings.Contains(why, "flag payload") {
		t.Fatalf("missing payload accepted: %q", why)
	}
	legacy5 := claim
	legacy5.RulesVersion = 5
	if why := CheckRun(legacy5); why == "" {
		t.Fatal("v5 accepted")
	}
	legacy := claim
	legacy.RulesVersion = RulesVersion
	if why := CheckRun(legacy); !strings.Contains(why, "explicit flag action") {
		t.Fatalf("legacy downgrade accepted: %q", why)
	}
	log, _ := base64.StdEncoding.DecodeString(claim.Inputs)
	var noFlag []byte
	for i := 0; i < len(log); i += 3 {
		if log[i+2] != 101 {
			noFlag = append(noFlag, log[i:i+3]...)
		}
	}
	claim.Inputs = base64.StdEncoding.EncodeToString(noFlag)
	if why := CheckRun(claim); why == "" {
		t.Fatal("missing flag action accepted")
	}
	claim.Inputs = base64.StdEncoding.EncodeToString(append([]byte{1, 0, 101}, log...))
	if why := CheckRun(claim); !strings.Contains(why, "invalid flag action") {
		t.Fatalf("early forged flag: %q", why)
	}
}

func TestUnlimitedPartsEveryMissionAndSavedRetry(t *testing.T) {
	old := Today
	Today = func() string { return "2026-12-31" }
	defer func() { Today = old }()
	for _, id := range []int{1, 3, 6, 7, 15, 131, 142, 145} {
		h := newHarness(t)
		s := NewSession(GetLevel(id))
		if s.Level == nil {
			t.Fatal(id)
		}
		h.g.Load(SceneBuild, s)
		h.frames(2, engine.Input{})
		for _, p := range Parts {
			if h.button(p.Name) == nil {
				t.Fatalf("%d missing %s", id, p.Name)
			}
		}
		// Input uses actual tile and cell positions; the old restricted width
		// and kit are deliberately exceeded.
		h.clickButton("Grip motor")
		for x := 2; x < 8; x++ {
			h.click(bGX+float64(x)*bCell+bCell/2, bGY+float64(GridH-1)*bCell+bCell/2)
		}
		h.clickButton("Navcam mast")
		h.click(bGX+5*bCell+bCell/2, bGY+float64(GridH-2)*bCell+bCell/2)
		if id == 131 {
			h.clickButton("Frame")
			h.click(bGX+5*bCell+bCell/2, bGY+float64(GridH-3)*bCell+bCell/2)
			h.clickButton("Flag payload")
			h.click(bGX+5*bCell+bCell/2, bGY+float64(GridH-4)*bCell+bCell/2)
			// move the mast to adjacent valid cell so payload sits above frame, not mast
		}
		wantCells := 7
		if id == 131 {
			wantCells = 9
		}
		if len(s.Design.Cells) != wantCells || len(s.Problems()) != 0 {
			t.Fatalf("level %d build = %v / %v", id, s.Design.Cells, s.Problems())
		}
		if h.button("GO").Disabled {
			t.Fatalf("level %d doesn't permit launch", id)
		}
		h.clickButton("Erase")
		h.click(bGX+2*bCell+bCell/2, bGY+float64(GridH-1)*bCell+bCell/2)
		h.clickButton("Grip motor")
		h.click(bGX+2*bCell+bCell/2, bGY+float64(GridH-1)*bCell+bCell/2)
		if len(s.Design.Cells) != wantCells || len(s.Problems()) != 0 {
			t.Fatalf("level %d erase/rebuild depleted stock", id)
		}
		h.g.Load(SceneBuild, s)
		h.frames(2, engine.Input{})
		if len(s.Design.Cells) != wantCells || h.button("GO").Disabled {
			t.Fatalf("level %d retry lost design", id)
		}
		text := sceneText(h)
		if strings.Contains(text, "credits") || strings.Contains(text, "in stock") {
			t.Fatalf("legacy economy copy: %s", text)
		}
	}
}

// Exercises the real scene controls, not a direct call to Run.PlantFlag.
// A normal touch release on the action button must enter the replay stream.
func TestFlagDailySceneTouchAction(t *testing.T) {
	h := newHarness(t)
	m, _ := DailyMissionFor("2026-12-20")
	s := newDailySession(h.h, m)
	s.Design = flagRover()
	h.g.Load(SceneRun, s)
	h.frames(2, engine.Input{})
	b := h.button("Plant flag")
	if !b.Disabled {
		t.Fatal("flag enabled at start")
	}
	h.clickButton("Plant flag")
	for i := 0; i < 60*50 && b.Disabled && h.g.Scene().Name == SceneRun; i++ {
		h.g.Tick(engine.FixedDT, engine.Input{Right: true})
	}
	if b.Disabled || h.g.Scene().Name != SceneRun {
		t.Fatal("never reached plant action")
	}
	h.clickButton("Plant flag")
	if b.Label != "Flag planted" {
		t.Fatal("touch did not plant")
	}
	for i := 0; i < 60*50 && h.g.Scene().Name == SceneRun; i++ {
		h.g.Tick(engine.FixedDT, engine.Input{Right: true})
	}
	h.frames(2, engine.Input{})
	if h.g.Scene().Name != SceneResult {
		t.Fatal("flag run did not settle")
	}
	for _, ev := range h.h.Events {
		if ev.Name != "run" {
			continue
		}
		var raw struct {
			RunClaim
			RulesVersion int `json:"rules_version"`
		}
		if json.Unmarshal(ev.Payload, &raw) != nil {
			t.Fatal("invalid run event")
		}
		raw.RunClaim.RulesVersion = raw.RulesVersion
		if !raw.Won {
			t.Fatal("flag run failed")
		}
		if why := CheckRun(raw.RunClaim); why != "" {
			t.Fatal(why)
		}
		return
	}
	t.Fatal("no real run event")
}

func TestFlagPayloadBuildPlacementAndRetryGate(t *testing.T) {
	h := newHarness(t)
	m, _ := DailyMissionFor("2026-12-20")
	s := newDailySession(h.h, m)
	s.Design = referenceDesigns()["truss6"]
	h.g.Load(SceneBuild, s)
	h.frames(2, engine.Input{})
	if !h.button("GO").Disabled || !strings.Contains(sceneText(h), "PAYLOAD") || !strings.Contains(sceneText(h), "Required") {
		t.Fatal("missing payload launch gate")
	}
	h.clickButton("GO")
	if h.g.Scene().Name != SceneBuild {
		t.Fatal("launched without flag")
	}
	h.clickButton("Flag payload")
	h.click(bGX+10*bCell+bCell/2, bGY+float64(GridH-3)*bCell+bCell/2)
	if !h.button("GO").Disabled {
		t.Fatal("floating payload accepted")
	}
	h.click(bGX+2*bCell+bCell/2, bGY+float64(GridH-3)*bCell+bCell/2)
	if h.button("GO").Disabled || countPart(s.Design, KFlagPayload) != 1 {
		t.Fatal("valid payload placement rejected")
	}
	h.clickButton("Erase")
	h.click(bGX+2*bCell+bCell/2, bGY+float64(GridH-3)*bCell+bCell/2)
	if !h.button("GO").Disabled {
		t.Fatal("erased payload still launchable")
	}
	h.clickButton("Flag payload")
	h.click(bGX+2*bCell+bCell/2, bGY+float64(GridH-3)*bCell+bCell/2)
	h.g.Load(SceneBuild, s)
	h.frames(2, engine.Input{})
	if h.button("GO").Disabled || countPart(s.Design, KFlagPayload) != 1 {
		t.Fatal("retry lost payload")
	}
	h.clickButton("GO")
	if h.g.Scene().Name != SceneLaunch {
		t.Fatal("loaded payload did not launch")
	}
	h.clickButton("Send it out")
	if h.g.Scene().Name != SceneRun {
		t.Fatal("send loaded rover failed")
	}
}

func TestFlagPayloadCannotBeInjectedIntoOrdinaryRun(t *testing.T) {
	c := drivenClaim(t)
	d := flagRover()
	c.Design, _ = json.Marshal(d.Cells)
	c.Cost = d.Cost()
	c.RulesVersion = UnlimitedRunVersion
	if why := CheckRun(c); !strings.Contains(why, "does not need it") {
		t.Fatalf("nonflag payload proof accepted: %q", why)
	}
}

func TestSavedRoverPresetCanLoadAndEditMissionCargo(t *testing.T) {
	plain := referenceDesigns()["truss6"]
	card := RoverCard{Version: 1, Design: plain}
	flag := NewSession(GetLevel(131))
	if !applyRoverPreset(flag, card) || len(flag.Problems()) == 0 {
		t.Fatal("legacy preset must load, but cannot launch before adding cargo")
	}
	flag.Design.Set(1, 1, KFlagPayload)
	if len(flag.Problems()) != 0 || countPart(card.Design, KFlagPayload) != 0 {
		t.Fatal("payload edit invalidated or mutated original preset")
	}
	other := NewSession(GetLevel(1))
	loaded := RoverCard{Version: 1, Design: flag.Design}
	if !applyRoverPreset(other, loaded) || len(other.Problems()) == 0 {
		t.Fatal("loaded blueprint cannot silently launch unsupported cargo")
	}
	other.Design.Set(1, 1, "")
	if len(other.Problems()) != 0 || countPart(loaded.Design, KFlagPayload) != 1 {
		t.Fatal("payload removal invalidated or changed saved card")
	}
}

// The cargo slot is spatially separate from the entire ordinary tray, stays
// actionable with portrait overscan, and supports both tap-place and drag.
func TestFlagSeparatePayloadSlotMobile(t *testing.T) {
	old := engine.Overscan
	defer func() { engine.Overscan = old }()
	for _, overscan := range []float64{0, 760} {
		engine.Overscan = engine.V(0, overscan)
		h := newHarness(t)
		m, _ := DailyMissionFor("2026-12-20")
		s := newDailySession(h.h, m)
		s.Design = referenceDesigns()["truss6"]
		h.g.Load(SceneBuild, s)
		h.frames(2, engine.Input{})
		payload := h.button("Flag payload")
		if ((overscan == 0 && payload.X < bGX+bCell*GridW) || (overscan > 0 && payload.Y+payload.H >= bGY)) || payload.Y+payload.H >= bTrayY || payload.Offset().Y != 0 {
			t.Fatalf("cargo overlaps grid/tray: %+v", payload)
		}
		for i, k := range bayToolsFor(s.Level) {
			if k == KFlagPayload {
				t.Fatal("flag still in standard parts tray")
			}
			name := "Erase"
			if p, ok := PartOf(k); ok {
				name = p.Name
			}
			b := h.button(name)
			if b.X != bGuideX+bGuideW+bTileGap+float64(i)*(bTileW+bTileGap) || b.W != bTileW {
				t.Fatal("standard tray is inconsistent")
			}
		}
		if !h.button("GO").Disabled {
			t.Fatal("launch without payload")
		}
		to := engine.V(bGX+2*bCell+bCell/2, bGY+float64(GridH-3)*bCell+bCell/2)
		from := engine.V(payload.X+payload.W/2, payload.Y+payload.H/2)
		if l, portrait := workshop(); portrait {
			p := l.payload()
			unmap := func(v engine.Vec2) engine.Vec2 { return engine.V(v.X*ScreenW/390, v.Y*ScreenW/390-engine.Overscan.Y) }
			from = unmap(engine.V(p.X+p.W/2, p.Y+p.H/2))
			to = unmap(l.center(2, 2, 0))
		}
		h.drag(from, to)
		if k, ok := s.Design.At(2, 2); !ok || k != KFlagPayload || h.button("GO").Disabled {
			t.Fatalf("drag from independent cargo slot failed: %v", s.Design)
		}
		// Reposition from the same slot using separate taps.
		if l, portrait := workshop(); portrait {
			h.click(from.X, from.Y)
			to = l.center(4, 2, 0)
			h.click(to.X*ScreenW/390, to.Y*ScreenW/390-engine.Overscan.Y)
		} else {
			h.clickButton("Flag payload")
			h.click(bGX+4*bCell+bCell/2, to.Y)
		}
		if k, ok := s.Design.At(4, 2); !ok || k != KFlagPayload || countPart(s.Design, KFlagPayload) != 1 || h.button("GO").Disabled {
			t.Fatal("tap mounted cargo does not reposition")
		}
	}
}
