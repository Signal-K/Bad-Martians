package game

import (
	"github.com/signal-k/haphazard-martians/engine"
	"testing"
)

func TestWorkshopTouchGeometry(t *testing.T) {
	old, oldSafe := engine.Overscan, engine.SafeInsets
	defer func() { engine.Overscan, engine.SafeInsets = old, oldSafe }()
	for _, size := range [][2]float64{{390, 844}, {375, 812}, {376, 812}, {390, 780}} {
		engine.Overscan = engine.V(0, (size[1]*ScreenW/size[0]-ScreenH)/2)
		engine.SafeInsets.Top = 60 / size[0]
		engine.SafeInsets.Bottom = 44 / size[0]
		engine.SafeInsets.Left = 10 / size[0]
		engine.SafeInsets.Right = 10 / size[0]
		l, ok := workshop()
		if !ok {
			t.Fatal("not portrait", size)
		}
		grid, _ := l.shape()
		boxes := []engine.Rect{l.back(), l.brief(), l.nav(), l.guide(), grid, l.payload(), l.test(), l.goButton()}
		for i := 0; i < 6; i++ {
			boxes = append(boxes, l.tool(i))
		}
		for i, a := range boxes {
			if a.X < l.margin-1 || a.X+a.W > 390-l.margin+1 || a.Y < l.top || a.Y+a.H > l.usable() || a.W < 44 || a.H < 44 {
				t.Fatalf("%v box %d out of bounds: %+v", size, i, a)
			}
			for j, b := range boxes[:i] {
				if a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y {
					t.Fatalf("%v box %d and %d overlap", size, i, j)
				}
			}
		}
		for pan := 0; pan <= 5; pan++ {
			for cx := pan; cx < pan+7; cx++ {
				for cy := 0; cy < 5; cy++ {
					x, y, ok := l.cell(l.center(cx, cy, pan), pan)
					if !ok || x != cx || y != cy {
						t.Fatal("pan touch mapping", pan, cx, cy, x, y)
					}
				}
			}
		}
	}
	engine.Overscan = engine.Vec2{}
	if _, ok := workshop(); ok {
		t.Fatal("landscape unexpectedly activates portrait override")
	}
}

func TestWorkshopFirstMissionThroughTouch(t *testing.T) {
	old, oldSafe := engine.Overscan, engine.SafeInsets
	defer func() { engine.Overscan, engine.SafeInsets = old, oldSafe }()
	engine.Overscan = engine.V(0, (844*ScreenW/390-ScreenH)/2)
	engine.SafeInsets.Top = 0
	engine.SafeInsets.Bottom = 0
	h := &harness{t: t, h: engine.NewMemHost()}
	h.g = engine.NewGame(ScreenW, ScreenH, h.h)
	Setup(h.g)
	ses := NewSessionFor(h.h, GetLevel(1))
	h.g.Load(SceneBuild, ses)
	h.frames(2, engine.Input{})
	if ses.Tut == nil {
		t.Fatal("first play lost tutorial")
	}
	l, _ := workshop()
	unmap := func(p engine.Vec2) engine.Vec2 { return engine.V(p.X*ScreenW/390, p.Y*ScreenW/390-engine.Overscan.Y) }
	mid := func(b engine.Rect) engine.Vec2 { return unmap(engine.V(b.X+b.W/2, b.Y+b.H/2)) }
	tap := func(p engine.Vec2) { h.click(p.X, p.Y) }
	b := l.payload()
	b.W = (b.W - 12) / 3
	b.X += 2 * (b.W + 6)
	h.drag(mid(b), unmap(l.center(4, 1, 0)))
	for _, st := range []struct {
		index, step int
		k           Kind
	}{{1, tutWheel, KWheel}, {2, tutMotor, KMotor}, {4, tutMast, KMast}} {
		if ses.Tut.BuildStep(ses.Design) != st.step {
			t.Fatalf("wrong tutorial step %d want %d", ses.Tut.BuildStep(ses.Design), st.step)
		}
		hint := ses.Tut.hintCells(ses.Design, st.step)[0]
		tap(mid(l.tool(st.index)))
		tap(unmap(l.center(hint[0], hint[1], 0)))
	}
	if errs := ses.Problems(); len(errs) > 0 {
		t.Fatal(errs)
	}
	tap(mid(l.test()))
	if ses.Tut.BuildStep(ses.Design) != tutGo {
		t.Fatal("test drop not registered")
	}
	tap(mid(l.test()))
	tap(mid(l.goButton()))
	if h.g.Scene().Name != SceneLaunch {
		t.Fatal("GO failed")
	}
	tap(unmap(engine.V(195, l.usable()-57)))
	if h.g.Scene().Name != SceneRun {
		t.Fatal("launch failed")
	}
	center := unmap(l.pStick())
	full := unmap(l.pStick().Add(engine.V(54, 0)))
	h.frames(1, engine.Input{Pointer: center, Down: true})
	h.frames(int(tutGasSeconds*60)+5, engine.Input{Pointer: full, Down: true})
	if !ses.Tut.Done {
		t.Fatal("portrait drive did not advance tutorial")
	}
	for i := 0; i < 200 && h.g.Scene().Name == SceneRun; i++ {
		h.frames(30, engine.Input{Pointer: full, Down: true})
	}
	if h.g.Scene().Name != SceneResult {
		t.Fatal("portrait drive never settled")
	}
	h.frames(1, engine.Input{Pointer: full})
	if !TutorialDone(h.h) {
		t.Fatal("tutorial save absent")
	}
	if p := LoadProgress(h.h); p.Levels[1].Stars == 0 {
		t.Fatal("mission 1 not completed")
	}
}

func TestWorkshopPanAndRetryKeepsDesign(t *testing.T) {
	old := engine.Overscan
	defer func() { engine.Overscan = old }()
	engine.Overscan = engine.V(0, (844*ScreenW/390-ScreenH)/2)
	h := newHarness(t)
	ses := NewSession(GetLevel(3))
	ses.Design = StarterDesign()
	h.g.Load(SceneBuild, ses)
	h.frames(2, engine.Input{})
	l, _ := workshop()
	unmap := func(p engine.Vec2) engine.Vec2 { return engine.V(p.X*ScreenW/390, p.Y*ScreenW/390-engine.Overscan.Y) }
	tap := func(p engine.Vec2) { q := unmap(p); h.click(q.X, q.Y) }
	nav := l.nav()
	for i := 0; i < 5; i++ {
		tap(engine.V(nav.X+nav.W-20, nav.Y+22))
	}
	t0 := l.tool(0)
	tap(engine.V(t0.X+t0.W/2, t0.Y+t0.H/2))
	tap(l.center(11, 4, 5))
	if k, ok := ses.Design.At(11, 4); !ok || k != KFrame {
		t.Fatal("far column did not paint")
	}
	// Rotate to landscape without changing the session/blueprint.
	engine.Overscan = engine.Vec2{}
	h.frames(2, engine.Input{})
	if k, ok := ses.Design.At(11, 4); !ok || k != KFrame {
		t.Fatal("rotation lost far column")
	}
	h.clickButton("Erase")
	p := cellCentre(11, 4)
	h.click(p.X, p.Y)
	if _, ok := ses.Design.At(11, 4); ok {
		t.Fatal("landscape erase failed")
	}
	engine.Overscan = engine.V(0, (844*ScreenW/390-ScreenH)/2)
	before := designKey(ses.Design)
	h.g.Load(SceneRun, ses)
	h.frames(2, engine.Input{})
	retry := l.retryRun()
	tap(engine.V(retry.X+retry.W/2, retry.Y+retry.H/2))
	for i := 0; i < 240 && h.g.Scene().Name == SceneRun; i++ {
		h.frames(1, engine.Input{})
	}
	if h.g.Scene().Name != SceneResult {
		t.Fatal("retry did not settle an actual failure")
	}
	if designKey(ses.Design) != before {
		t.Fatal("retry changed blueprint")
	}
	// Actual result Retry button requires the anchored pointer position.
	tap(engine.V(195, l.usable()-113))
	if h.g.Scene().Name != SceneBuild || designKey(ses.Design) != before {
		t.Fatal("retry didn't return exact blueprint")
	}
}
