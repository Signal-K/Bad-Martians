package game

import (
	"github.com/signal-k/haphazard-martians/engine"
	"testing"
)

func TestPhoneChapterLayoutAndRoute(t *testing.T) {
	old, oldSafe := engine.Overscan, engine.SafeInsets
	oldSel := selMission
	defer func() { engine.Overscan, engine.SafeInsets = old, oldSafe; selMission = oldSel }()
	for _, sz := range [][2]float64{{390, 844}, {375, 812}, {375, 667}, {430, 932}} {
		engine.Overscan = engine.V(0, (sz[1]*ScreenW/sz[0]-ScreenH)/2)
		engine.SafeInsets.Top = 48 / sz[0]
		engine.SafeInsets.Bottom = 34 / sz[0]
		engine.SafeInsets.Left = 8 / sz[0]
		engine.SafeInsets.Right = 8 / sz[0]
		p, ok := chapterPhone()
		if !ok {
			t.Fatal(sz)
		}
		a, b := p.backBox(), p.buildBox()
		if a.H < 44 || b.H < 44 || a.Y < p.top || b.Y+b.H > p.usable() || p.headerY() > p.briefY() {
			t.Fatalf("unsafe %v %v %v", sz, a, b)
		}
		rt := newRoute(&Chapters[0])
		for i := range rt.defs {
			scr := p.clamp(rt, rt.stopX(i)-p.routeWidth()/2)
			c := p.badge(rt, i, scr)
			if c.Y-22 < p.headerY() || c.Y+22 > p.briefY() {
				t.Fatal("badge outside map", sz, i, c)
			}
		}
		selMission = 0
		h := &harness{t: t, h: engine.NewMemHost()}
		h.g = engine.NewGame(ScreenW, ScreenH, h.h)
		Setup(h.g)
		h.g.Load(SceneMenu, &Chapters[0])
		h.frames(2, engine.Input{})
		unmap := func(v engine.Vec2) engine.Vec2 { return engine.V(v.X*ScreenW/390, v.Y*ScreenW/390-engine.Overscan.Y) }
		tap := func(v engine.Vec2) { v = unmap(v); h.click(v.X, v.Y) }
		// Locked second stop cannot change the initial selection; swiping must not start the build.
		tap(p.badge(rt, 1, 0))
		if selMission != 0 {
			t.Fatal("locked mission selected")
		}
		h.drag(unmap(engine.V(290, p.headerY()+100)), unmap(engine.V(90, p.headerY()+100)))
		if h.g.Scene().Name != SceneMenu {
			t.Fatal("swipe navigated")
		}
		tap(engine.V(b.X+b.W/2, b.Y+b.H/2))
		if h.g.Scene().Name != SceneBuild {
			t.Fatal("Build button failed", sz)
		}
	}
	engine.Overscan = engine.Vec2{}
	if _, ok := chapterPhone(); ok {
		t.Fatal("landscape altered")
	}
}
func TestPortraitBeamSelectAndDrag(t *testing.T) {
	old, oldSafe := engine.Overscan, engine.SafeInsets
	defer func() { engine.Overscan, engine.SafeInsets = old, oldSafe }()
	engine.Overscan = engine.V(0, (844*ScreenW/390-ScreenH)/2)
	engine.SafeInsets.Top = 44. / 390
	engine.SafeInsets.Bottom = 34. / 390
	for _, drag := range []bool{false, true} {
		h := &harness{t: t, h: engine.NewMemHost()}
		h.g = engine.NewGame(ScreenW, ScreenH, h.h)
		Setup(h.g)
		ses := NewSessionFor(h.h, GetLevel(1))
		h.g.Load(SceneBuild, ses)
		h.frames(2, engine.Input{})
		l, _ := workshop()
		unmap := func(p engine.Vec2) engine.Vec2 { return engine.V(p.X*ScreenW/390, p.Y*ScreenW/390-engine.Overscan.Y) }
		b := l.payload()
		b.W = (b.W - 12) / 3
		b.X += 2 * (b.W + 6)
		card := unmap(engine.V(b.X+b.W/2, b.Y+b.H/2))
		center := unmap(l.center(4, 1, 0))
		if drag {
			h.drag(card, center)
		} else {
			h.click(card.X, card.Y)
			h.click(center.X, center.Y)
		}
		for x := 3; x <= 5; x++ {
			if k, ok := ses.Design.At(x, 1); !ok || k != KFrame {
				t.Fatal("beam placement incorrect", drag, x, k)
			}
		}
		if ses.Tut.BuildStep(ses.Design) != tutWheel {
			t.Fatal("tutorial stuck", drag)
		}
		if len(ses.Design.Cells) != 3 {
			t.Fatal("unintended extra part", drag, len(ses.Design.Cells))
		}
	}
}
