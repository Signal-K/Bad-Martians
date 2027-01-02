package game

import (
	"github.com/signal-k/haphazard-martians/engine"
	"math"
	"testing"
)

func TestCampaignCNativeGridsAndDistinctRender(t *testing.T) {
	if mapCTerrain.Resolution != 17 || len(mapCTerrain.Islands) != 6 {
		t.Fatal("terrain pack missing")
	}
	seen := map[uint64]bool{}
	for i, f := range mapCTerrain.Islands {
		if f.Key != Chapters[i].Key || len(f.RawHeight) != 289 || len(f.Material) != 289 {
			t.Fatal(f.Key)
		}
		n := 0
		for k, h := range f.RawHeight {
			if h >= 0 {
				n++
				if f.Material[k] == 0 {
					t.Fatal("solid has air material", f.Key, k)
				}
			}
		}
		if n < 100 || f.hi <= f.lo {
			t.Fatal("flat or absent native field", f.Key)
		}
		r := engine.NewRecorder()
		drawMapCDiorama(r, i, engine.V(100, 150), 1)
		sum := r.Hash()
		if seen[sum] {
			t.Fatal("duplicate island render")
		}
		seen[sum] = true
	}
}
func TestCampaignCResponsiveControlsAndLocks(t *testing.T) {
	old, oldSafe := engine.Overscan, engine.SafeInsets
	oldSel := selChapter
	defer func() { engine.Overscan, engine.SafeInsets = old, oldSafe; selChapter = oldSel }()
	for _, sz := range [][2]float64{{390, 844}, {375, 812}, {844, 390}, {1024, 768}, {768, 1024}} {
		scale := math.Min(sz[0]/ScreenW, sz[1]/ScreenH)
		engine.Overscan = engine.V((sz[0]/scale-ScreenW)/2, (sz[1]/scale-ScreenH)/2)
		engine.SafeInsets.Top = 20 / sz[0]
		engine.SafeInsets.Bottom = 20 / sz[0]
		engine.SafeInsets.Left = 8 / sz[0]
		engine.SafeInsets.Right = 8 / sz[0]
		p := campaignC()
		boxes := []engine.Rect{p.virtual(p.daily), p.virtual(p.school), p.virtual(p.account), p.virtual(p.drive)}
		for i := 0; i < 6; i++ {
			boxes = append(boxes, p.virtual(p.target(i)))
		}
		for i, a := range boxes {
			if a.X < viewL() || a.X+a.W > viewR() || a.Y < viewT() || a.Y+a.H > viewB() {
				t.Fatal("outside viewport", sz, i, a)
			}
			for j, b := range boxes[:i] {
				if a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y {
					t.Fatal("tap overlap", sz, i, j)
				}
			}
		}
		selChapter = -1
		h := &harness{t: t, h: engine.NewMemHost()}
		h.g = engine.NewGame(ScreenW, ScreenH, h.h)
		Setup(h.g)
		h.g.Load(SceneMap, nil)
		h.frames(2, engine.Input{})
		h.clickButton("The Moon")
		h.clickButton("Enter chapter")
		h.clickButton("The Moon")
		if h.g.Scene().Name != SceneMap || !h.button("Enter chapter").Disabled {
			t.Fatal("locked world entered", sz)
		}
		h.clickButton("Gale Crater")
		h.clickButton("Enter chapter")
		if h.g.Scene().Name != SceneMenu {
			t.Fatal("open Gale failed", sz)
		}
	}
}
func TestPlantedFlagWorldPositionStaysAfterDriving(t *testing.T) {
	l := GetLevel(131)
	r := NewRun(l, flagRover())
	r.Speed = DriveSpeed
	for r.Outcome == Running && !r.CanPlantFlag() {
		r.Step(engine.FixedDT, 1)
	}
	if !r.PlantFlag() {
		t.Fatal("plant failed")
	}
	px := r.FlagPlantX
	if px <= l.GoalX-12 || px > l.GoalX+8 {
		t.Fatal("marker not at summit", px)
	}
	for i := 0; i < 90 && r.Outcome == Running; i++ {
		r.Step(engine.FixedDT, 1)
	}
	if r.FlagPlantX != px || !r.FlagPlanted {
		t.Fatal("marker followed rover")
	}
	for _, cam := range []engine.Camera{{Pos: engine.V(px, l.Terrain.HeightAt(px)+1), Screen: engine.V(390, 500), Zoom: 30}, {Pos: engine.V(px, l.Terrain.HeightAt(px)+1), Screen: engine.V(960, 540), Zoom: 38}} {
		rec := engine.NewRecorder()
		drawPlantedFlag(rec, cam, r)
		r.FlagPlanted = false
		empty := engine.NewRecorder()
		drawPlantedFlag(empty, cam, r)
		r.FlagPlanted = true
		if rec.Hash() == empty.Hash() {
			t.Fatal("flag world art absent")
		}
	}
}
