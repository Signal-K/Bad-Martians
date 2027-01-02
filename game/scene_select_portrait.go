package game

import (
	"fmt"
	"math"

	"github.com/signal-k/haphazard-martians/engine"
)

// The existing chapter traverse is the same left-to-right trail, but sized
// from the visible handheld viewport rather than the landscape board.
const chapterRouteScale = .76

type chapterPortrait struct{ workshopLayout }

func chapterPhone() (chapterPortrait, bool) {
	h := (ScreenH + 2*engine.Overscan.Y) * 390 / ScreenW
	if engine.Overscan.X > 0 || h < 540 {
		return chapterPortrait{}, false
	}
	return chapterPortrait{workshopLayout{h: h, top: max(20, 390*engine.SafeInsets.Top), bottom: max(20, 390*engine.SafeInsets.Bottom), margin: max(12, 390*max(engine.SafeInsets.Left, engine.SafeInsets.Right)+4)}}, true
}
func (p chapterPortrait) headerY() float64 { return p.top + 72 }
func (p chapterPortrait) briefY() float64  { return p.usable() - 174 }
func (p chapterPortrait) backBox() engine.Rect {
	return engine.Rect{X: p.margin, Y: p.top + 6, W: 44, H: 44}
}
func (p chapterPortrait) buildBox() engine.Rect {
	return engine.Rect{X: p.margin, Y: p.usable() - 55, W: 390 - 2*p.margin, H: 48}
}
func (p chapterPortrait) routeWidth() float64 { return 390 / chapterRouteScale }
func (p chapterPortrait) clamp(rt route, v float64) float64 {
	return math.Max(0, math.Min(math.Max(0, rt.width()-p.routeWidth()), v))
}
func (p chapterPortrait) routeGround(rt route, x float64) float64 {
	return p.headerY() + (p.briefY()-p.headerY())*.55 + (rt.ground(x)-290)*chapterRouteScale
}
func (p chapterPortrait) badge(rt route, i int, scroll float64) engine.Vec2 {
	x := rt.stopX(i)
	return engine.V((x-scroll)*chapterRouteScale, p.routeGround(rt, x)-38)
}
func (p chapterPortrait) inMap(v engine.Vec2) bool { return v.Y >= p.headerY() && v.Y < p.briefY() }
func drawPhoneChapter(raw engine.Renderer, p chapterPortrait, rt route, prog *Progress, sel, reached int, scroll, clock float64) {
	r := p.canvas(raw)
	// Keep the original sky artwork and geological route; only fit and reflow.
	old := engine.Overscan
	engine.Overscan = engine.Vec2{}
	drawSky(scaledCanvas{r, 0, 0, 390 / ScreenW, p.h / ScreenH}, scroll/40, rt.ch.Sky())
	engine.Overscan = old
	defs := rt.defs
	for x := math.Floor(scroll/4) * 4; x < scroll+p.routeWidth()+4; x += 4 {
		f := (x + 5 - rt.start) / rtStep
		i := int(math.Max(0, math.Min(float64(len(defs)-1), math.Floor(f))))
		j := min(i+1, len(defs)-1)
		col := lerpColor(groundAt(defs[i]), groundAt(defs[j]), smooth((f-float64(i)-.3)/.4))
		a := engine.V((x-scroll)*chapterRouteScale, p.routeGround(rt, x))
		b := engine.V((x+4-scroll)*chapterRouteScale, p.routeGround(rt, x+4))
		r.Poly([]engine.Vec2{a, engine.V(b.X+1, b.Y), engine.V(b.X+1, p.h), engine.V(a.X, p.h)}, col)
		r.Line(a, b, 1.5, shade(col, .22))
	}
	for _, band := range []float64{34, 64} {
		pts := []engine.Vec2{engine.V(-10, p.h)}
		for x := -10.; x <= 400; x += 10 {
			world := x/chapterRouteScale + scroll
			pts = append(pts, engine.V(x, p.routeGround(rt, world)+band*chapterRouteScale+4*math.Sin(world*.023)))
		}
		pts = append(pts, engine.V(400, p.h))
		r.Poly(pts, engine.RGB(40, 14, 10).Alpha(46))
	}
	for i := 0; i < len(defs)-1; i++ {
		a, b := rt.stopX(i), rt.stopX(i+1)
		for x := a; x < b; x += 14 {
			px := (x - scroll) * chapterRouteScale
			if px < -10 || px > 400 {
				continue
			}
			q := math.Min(x+8, b)
			col := colInk.Alpha(90)
			width := 2.
			if i < reached {
				col = colNeon.Alpha(220)
				width = 3
			}
			r.Line(engine.V(px, p.routeGround(rt, x)+6), engine.V((q-scroll)*chapterRouteScale, p.routeGround(rt, q)+6), width, col)
		}
	}
	for i, d := range defs {
		c := p.badge(rt, i, scroll)
		if c.X < -58 || c.X > 448 {
			continue
		}
		gy := p.routeGround(rt, rt.stopX(i))
		locked := !prog.Unlocked(d.ID)
		post, ink, fill, line := colInk, colInk, colTile, colInk
		if locked {
			post, ink, fill, line = colInk.Alpha(110), colInk.Alpha(155), colSpace.Alpha(220), colInk.Alpha(110)
		} else if i == sel {
			fill, ink, line = colNeon, colTile, colNeon
		}
		r.Line(engine.V(c.X, gy+2), engine.V(c.X, c.Y+22), 2, post)
		if i == sel {
			r.Circle(c, 26+2*(.5+.5*math.Sin(clock*4)), colNeon.Alpha(140), false)
		}
		r.Circle(c, 22, fill, true)
		r.Circle(c, 22, line, false)
		r.Circle(c, 21, line, false)
		r.Text(fmt.Sprint(d.ID), c.X, c.Y-10, 19, ink, engine.AlignCenter)
		if locked {
			lc := engine.V(c.X+19, c.Y-17)
			r.Circle(lc.Add(engine.V(0, -3)), 4, colMuted, false)
			r.Rect(lc.X-5, lc.Y-1, 10, 8, colMuted, true)
		} else if prog.Levels[d.ID].Stars > 0 {
			r.Line(c.Add(engine.V(-7, -30)), c.Add(engine.V(-2, -25)), 2, colGood)
			r.Line(c.Add(engine.V(-2, -25)), c.Add(engine.V(8, -34)), 2, colGood)
		}
		// Full name is in the selected brief. Keep labels within their own stop spacing.
		label := workshopTrim(d.Name, 16)
		nw := math.Min(100, textW(label, 11.5)+8)
		r.Rect(c.X-nw/2, gy+16, nw, 20, colSpace.Alpha(180), true)
		r.Text(label, c.X, gy+19, 11.5, colInk, engine.AlignCenter)
	}
	roverX := rt.stopX(sel) + rtBadge + 9
	drawIcon(r, IconRover, (roverX-scroll)*chapterRouteScale, p.routeGround(rt, roverX)-10, 23, colInk)
	// Edge-pinned header and brief sized for actual phone reading/taps.
	r.Rect(0, 0, 390, p.headerY(), colTile.Alpha(245), true)
	r.Rect(0, p.headerY()-1, 390, 1, colInk.Alpha(65), true)
	bb := p.backBox()
	r.Rect(bb.X, bb.Y, bb.W, bb.H, colTile, true)
	outline(r, bb.X, bb.Y, bb.W, bb.H, colInk)
	drawIcon(r, IconBack, bb.X+bb.W/2, bb.Y+bb.H/2, 23, colInk)
	r.Text(workshopTrim(rt.ch.Name, 23), p.margin+54, p.top+7, 20, colInk, engine.AlignLeft)
	r.Text(fmt.Sprintf("%d/%d levels completed", rt.ch.Done(prog), len(defs)), p.margin+54, p.top+34, 13, colMuted, engine.AlignLeft)
	dSel := defs[sel]
	r.Text(fmt.Sprintf("Obstacles %.0f%% · difficulty %.0f%%", 100*dSel.Obstacle(), 100*dSel.Difficulty()), p.margin+54, p.top+50, 11.5, colMuted, engine.AlignLeft)
	y := p.briefY()
	d := defs[sel]
	lp := prog.Levels[d.ID]
	r.Rect(0, y, 390, p.h-y, colTile.Alpha(248), true)
	r.Rect(0, y, 390, 1, colInk.Alpha(65), true)
	r.Text(fmt.Sprintf("Mission %d", d.ID), p.margin, y+10, 12, colNeon, engine.AlignLeft)
	status := "Not completed"
	if lp.Stars > 0 {
		status = "Completed"
		if lp.Score > 0 {
			status = fmt.Sprintf("Best %d", lp.Score)
		}
	}
	r.Text(status, 390-p.margin, y+10, 12, colMuted, engine.AlignRight)
	r.Text(workshopTrim(d.Name, 32), p.margin, y+28, 19, colInk, engine.AlignLeft)
	workshopText(r, d.Blurb, p.margin, y+53, 390-2*p.margin, 13, colMuted)
	r.Text(fmt.Sprintf("%.0f m · par %.0fs · unlimited parts", d.Length, d.Par), p.margin, y+89, 12, colChipLt, engine.AlignLeft)
	bb = p.buildBox()
	r.Rect(bb.X, bb.Y, bb.W, bb.H, colNeon, true)
	outline(r, bb.X, bb.Y, bb.W, bb.H, colInk)
	drawIcon(r, IconRight, bb.X+36, bb.Y+bb.H/2, 23, colTile)
	r.Text("Build rover", bb.X+bb.W/2+12, bb.Y+14, 17, colTile, engine.AlignCenter)
}
