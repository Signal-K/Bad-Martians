package game

import (
	"fmt"
	"github.com/signal-k/haphazard-martians/engine"
	"math"
)

// Keep the landscape engine's coordinates and input untouched. Portrait
// scenes adapt their canvas to a 390-unit wide, variable-height viewport.
type workshopLayout struct{ h, top, bottom, margin float64 }

func workshop() (workshopLayout, bool) {
	h := (ScreenH + 2*engine.Overscan.Y) * 390 / ScreenW
	if engine.Overscan.X > 0 || h < 720 {
		return workshopLayout{}, false
	}
	return workshopLayout{h: h, top: max(44, 390*engine.SafeInsets.Top), bottom: max(34, 390*engine.SafeInsets.Bottom), margin: max(12, 390*max(engine.SafeInsets.Left, engine.SafeInsets.Right)+4)}, true
}
func (l workshopLayout) point(p engine.Vec2) engine.Vec2 {
	return engine.V(p.X*390/ScreenW, (p.Y+engine.Overscan.Y)*390/ScreenW)
}
func (l workshopLayout) usable() float64 { return l.h - l.bottom }
func (l workshopLayout) shape() (engine.Rect, float64) {
	// Keep 7 columns visible. Taller screens devote additional height to the bay.
	cell := min((390-2*l.margin-16)/7, (l.payload().Y-l.top-119-20)/5)
	cell = max(24, cell)
	return engine.Rect{X: (390 - 7*cell) / 2, Y: l.top + 119, W: 7 * cell, H: 5 * cell}, cell
}
func (l workshopLayout) nav() engine.Rect {
	return engine.Rect{X: l.margin, Y: l.top + 70, W: 390 - 2*l.margin - 110, H: 44}
}
func (l workshopLayout) guide() engine.Rect {
	return engine.Rect{X: 390 - l.margin - 102, Y: l.top + 70, W: 102, H: 44}
}
func (l workshopLayout) payload() engine.Rect {
	return engine.Rect{X: l.margin, Y: l.usable() - 331, W: 390 - 2*l.margin, H: 64}
}
func (l workshopLayout) tool(i int) engine.Rect {
	w := (390 - 2*l.margin - 12) / 3
	return engine.Rect{X: l.margin + float64(i%3)*(w+6), Y: l.usable() - 259 + float64(i/3)*72, W: w, H: 65}
}
func (l workshopLayout) test() engine.Rect {
	return engine.Rect{X: l.margin, Y: l.usable() - 106, W: 145, H: 91}
}
func (l workshopLayout) goButton() engine.Rect {
	return engine.Rect{X: l.margin + 153, Y: l.usable() - 106, W: 390 - 2*l.margin - 153, H: 91}
}
func (l workshopLayout) back() engine.Rect {
	return engine.Rect{X: l.margin, Y: l.top + 6, W: 44, H: 44}
}
func (l workshopLayout) brief() engine.Rect {
	return engine.Rect{X: 390 - l.margin - 92, Y: l.top + 6, W: 92, H: 44}
}
func (l workshopLayout) pStick() engine.Vec2 { return engine.V(l.margin+68, l.usable()-79) }
func (l workshopLayout) flag() engine.Rect {
	return engine.Rect{X: l.margin + 144, Y: l.usable() - 112, W: 390 - 2*l.margin - 144, H: 78}
}
func (l workshopLayout) retryRun() engine.Rect {
	return engine.Rect{X: l.margin, Y: l.top + 106, W: 99, H: 44}
}
func (l workshopLayout) cameraRun() engine.Rect {
	return engine.Rect{X: 390 - l.margin - 44, Y: l.top + 7, W: 44, H: 44}
}

func hit(b engine.Rect, p engine.Vec2) bool {
	return p.X >= b.X && p.X < b.X+b.W && p.Y >= b.Y && p.Y < b.Y+b.H
}
func (l workshopLayout) cell(p engine.Vec2, pan int) (int, int, bool) {
	b, c := l.shape()
	if !hit(b, p) {
		return 0, 0, false
	}
	return pan + int((p.X-b.X)/c), GridH - 1 - int((p.Y-b.Y)/c), true
}
func (l workshopLayout) center(x, y, pan int) engine.Vec2 {
	b, c := l.shape()
	return engine.V(b.X+(float64(x-pan)+.5)*c, b.Y+(float64(GridH-1-y)+.5)*c)
}

type scaledCanvas struct {
	engine.Renderer
	x, y, sx, sy float64
}

func (r scaledCanvas) pt(p engine.Vec2) engine.Vec2 { return engine.V(r.x+p.X*r.sx, r.y+p.Y*r.sy) }
func (r scaledCanvas) Line(a, b engine.Vec2, w float64, c engine.Color) {
	r.Renderer.Line(r.pt(a), r.pt(b), w*min(r.sx, r.sy), c)
}
func (r scaledCanvas) Circle(p engine.Vec2, rad float64, c engine.Color, f bool) {
	r.Renderer.Circle(r.pt(p), rad*min(r.sx, r.sy), c, f)
}
func (r scaledCanvas) Rect(x, y, w, h float64, c engine.Color, f bool) {
	r.Renderer.Rect(r.x+x*r.sx, r.y+y*r.sy, w*r.sx, h*r.sy, c, f)
}
func (r scaledCanvas) Poly(p []engine.Vec2, c engine.Color) {
	q := make([]engine.Vec2, len(p))
	for i, v := range p {
		q[i] = r.pt(v)
	}
	r.Renderer.Poly(q, c)
}
func (r scaledCanvas) Text(t string, x, y, z float64, c engine.Color, a engine.Align) {
	r.Renderer.Text(t, r.x+x*r.sx, r.y+y*r.sy, z*min(r.sx, r.sy), c, a)
}
func (l workshopLayout) canvas(r engine.Renderer) engine.Renderer {
	return scaledCanvas{r, 0, -engine.Overscan.Y, ScreenW / 390, ScreenW / 390}
}
func portraitWorld(r engine.Renderer, l *Level, cam engine.Camera, top, h float64, draw func(engine.Renderer)) {
	// World helpers assume the landscape art board; compose at the portrait
	// scale then paint chrome over its edges. Restore overscan before returning.
	old := engine.Overscan
	engine.Overscan = engine.Vec2{}
	defer func() { engine.Overscan = old }()
	wr := scaledCanvas{r, 0, top, 1, 1}
	drawSky(scaledCanvas{wr, 0, 0, 390 / ScreenW, h / ScreenH}, cam.Pos.X, BodyOf(l.LevelDef))
	drawTerrain(wr, cam, l.Terrain, BodyOf(l.LevelDef))
	draw(wr)
}

var workshopBg = engine.RGB(43, 25, 25)
var workshopEdge = engine.RGB(138, 91, 65)
var workshopMuted = engine.RGB(216, 193, 172)
var workshopCopper = engine.RGB(239, 154, 92)
var workshopWhite = engine.RGB(247, 246, 244)

func workshopPanel(r engine.Renderer, b engine.Rect, fill, edge engine.Color) {
	// Draw explicit physical-width strokes. Renderer.Rect(false) strokes in
	// legacy virtual pixels; at phone scale those can disappear entirely.
	poly := func(x, y, w, h, rad float64, c engine.Color) {
		points := make([]engine.Vec2, 0, 20)
		for i, corner := range []engine.Vec2{engine.V(x+w-rad, y+rad), engine.V(x+w-rad, y+h-rad), engine.V(x+rad, y+h-rad), engine.V(x+rad, y+rad)} {
			for j := 0; j <= 4; j++ {
				a := -math.Pi/2 + float64(i)*math.Pi/2 + float64(j)*math.Pi/8
				points = append(points, corner.Add(engine.V(rad*math.Cos(a), rad*math.Sin(a))))
			}
		}
		r.Poly(points, c)
	}
	poly(b.X, b.Y, b.W, b.H, 5, edge)
	poly(b.X+1.4, b.Y+1.4, b.W-2.8, b.H-2.8, 3.6, fill)
}
func workshopGuide(r engine.Renderer, b engine.Rect) {
	workshopPanel(r, b, workshopBg, workshopEdge)
	c := engine.V(b.X+b.W/2, b.Y+16)
	r.Circle(c, 10, workshopCopper, true)
	r.Circle(c, 8.6, workshopBg, true)
	r.Text("?", c.X, b.Y+5, 17, workshopCopper, engine.AlignCenter)
	r.Text("Guide", c.X, b.Y+28, 11, workshopWhite, engine.AlignCenter)
}
func workshopButton(r engine.Renderer, b engine.Rect, label string, icon Icon, primary, disabled bool) {
	fill, edge, ink := workshopBg, workshopEdge, workshopWhite
	if primary {
		fill, edge, ink = workshopCopper, workshopCopper, workshopBg
	}
	if disabled {
		fill, edge, ink = engine.RGB(60, 38, 34), workshopEdge.Alpha(110), workshopMuted.Alpha(125)
	}
	workshopPanel(r, b, fill, edge)
	if icon != IconNone {
		x := b.X + 24
		if label == "" {
			x = b.X + b.W/2
		}
		drawIcon(r, icon, x, b.Y+b.H/2, 22, ink)
		if label != "" {
			r.Text(label, b.X+44, b.Y+(b.H-15)/2, 15, ink, engine.AlignLeft)
		}
	} else {
		r.Text(label, b.X+b.W/2, b.Y+(b.H-15)/2, 15, ink, engine.AlignCenter)
	}
}
func workshopTrim(s string, n int) string { return clip(s, n) }
func workshopText(r engine.Renderer, str string, x, y, w, z float64, c engine.Color) {
	for i, ln := range wrapText(str, z, w) {
		if i >= 2 {
			break
		}
		r.Text(ln, x, y+float64(i)*(z+2), z, c, engine.AlignLeft)
	}
}
func workshopGantry(r engine.Renderer, b engine.Rect) {
	x, y, w, h := b.X-5, b.Y-3, b.W+10, b.H+14
	truss(r, engine.V(x, y), engine.V(x+w, y), 13)
	truss(r, engine.V(x, y), engine.V(x, y+h), 11)
	truss(r, engine.V(x+w, y), engine.V(x+w, y+h), 11)
	r.Rect(x-5, y+h-2, w+10, 10, colSteelDk, true)
	r.Line(engine.V(x-5, y+h), engine.V(x+w+5, y+h), 3, colSteelLt)
	for _, p := range []float64{x + 25, x + w - 25} {
		r.Rect(p-8, y+6, 16, 4, colFloodWarm, true)
	}
}
func workshopTool(r engine.Renderer, b engine.Rect, k Kind, selected bool) {
	edge := workshopEdge
	if selected {
		edge = workshopCopper
	}
	workshopPanel(r, b, workshopBg, edge)
	cx := b.X + b.W/2
	if k == "" {
		drawIcon(r, IconErase, cx, b.Y+20, 22, colWarn)
	} else {
		z := 30.
		if k == KMast {
			z = 23
		}
		drawPart(r, k, engine.V(cx, b.Y+27), z, 0)
	}
	label := map[Kind]string{KFrame: "Frame", KWheel: "Free wheel", KMotor: "Motor", KGripMotor: "Grip motor", KMast: "Navcam", "": "Erase"}[k]
	r.Text(label, cx, b.Y+46, 12, workshopWhite, engine.AlignCenter)
}
func workshopCargo(r engine.Renderer, b engine.Rect, d Design, selected bool) {
	edge := workshopCopper
	workshopPanel(r, b, workshopBg, edge)
	drawFlagRack(r, engine.V(b.X+28, b.Y+b.H*.56), 37, true)
	r.Text("PAYLOAD", b.X+57, b.Y+8, 11, workshopCopper, engine.AlignLeft)
	r.Text("Flag", b.X+57, b.Y+27, 17, workshopWhite, engine.AlignLeft)
	status, c := "Required", colWarn
	for _, p := range d.Cells {
		if p.K == KFlagPayload {
			status = "Mount on frame"
			if k, ok := d.At(p.X, p.Y-1); ok && k == KFrame {
				status, c = "Loaded", colGood
			}
		}
	}
	r.Text(status, b.X+b.W-12, b.Y+10, 13, c, engine.AlignRight)
	text := "Tap or drag"
	if selected {
		text = "Place on frame"
	}
	r.Text(text, b.X+b.W-12, b.Y+b.H-24, 11, workshopMuted, engine.AlignRight)
}
func workshopStick(r engine.Renderer, l workshopLayout, s *Stick) {
	c := l.pStick()
	r.Circle(c, 54, engine.RGB(68, 42, 36), true)
	r.Circle(c, 54, workshopEdge, false)
	r.Circle(c.Add(s.visualKnob()), 21, workshopMuted.Alpha(150), true)
	drawIcon(r, IconLeft, c.X-45, c.Y, 18, workshopWhite)
	drawIcon(r, IconRight, c.X+45, c.Y, 18, workshopWhite)
	r.Poly([]engine.Vec2{c.Add(engine.V(0, -48)), c.Add(engine.V(-6, -37)), c.Add(engine.V(6, -37))}, workshopWhite)
	r.Poly([]engine.Vec2{c.Add(engine.V(0, 48)), c.Add(engine.V(-6, 37)), c.Add(engine.V(6, 37))}, workshopWhite)
	r.Text("Drive + lean", c.X, c.Y+59, 11, workshopMuted, engine.AlignCenter)
}
func workshopRunCamera(l workshopLayout, run *Run) engine.Camera {
	c := run.Rover.Center()
	w := 1.
	for _, b := range run.Rover.Bodies {
		w = max(w, 2*math.Abs(b.Pos.X-c.X)+1.2)
	}
	z := min(30, 215/w)
	return engine.Camera{Screen: engine.V(390, l.usable()-147-(l.top+96)), Pos: engine.V(c.X+min(2.1, 64/z), c.Y-1.25), Zoom: z}
}
func workshopRunHUD(r engine.Renderer, l workshopLayout, run *Run, ses *Session) {
	top := l.top
	r.Rect(0, 0, 390, top+96, workshopBg, true)
	workshopButton(r, l.back(), "", IconBack, false, false)
	workshopButton(r, l.cameraRun(), "", IconCamera, false, false)
	title := workshopTrim(run.Level.Name, 16)
	r.Text(title, l.margin+55, top+5, 17, workshopWhite, engine.AlignLeft)
	r.Text(fmt.Sprintf("%.1fs", run.Time), 390-l.margin-56, top+8, 16, workshopWhite, engine.AlignRight)
	x, w := l.margin+55, 390-2*l.margin-112
	r.Rect(x, top+32, w, 9, engine.RGB(68, 42, 36), true)
	r.Rect(x, top+32, w*run.Progress(), 9, workshopCopper, true)
	r.Text(fmt.Sprintf("%.0f / %.0f m", run.Progress()*run.Level.Length, run.Level.Length), x, top+46, 12, workshopMuted, engine.AlignLeft)
	if TrainingTrialFor(run.Level.ID) != nil {
		r.Text(fmt.Sprintf("Peak %.1f m/s", run.TopSpeed), x+w, top+47, 11, workshopMuted, engine.AlignRight)
	} else {
		if len(run.Got) <= 3 {
			for i, g := range run.Got {
				c := colStarOff
				if g {
					c = colStar
				}
				drawStar(r, x+w-96+float64(i)*21, top+57, 8, c)
			}
		} else {
			r.Text(fmt.Sprintf("%d/%d samples", run.SamplesGot(), len(run.Got)), x+w-48, top+47, 11, workshopMuted, engine.AlignRight)
		}
		r.Text(fmt.Sprintf("Par %.0fs", run.Level.Par), x+w, top+47, 11, workshopMuted, engine.AlignRight)
	}
	name := ses.Name
	if name == "" {
		name = "Rover"
	}
	r.Text(workshopTrim(name, 26), l.margin, top+73, 12, workshopWhite, engine.AlignLeft)
	state, c := "No damage", colGood
	if run.Damaged() {
		state, c = "Scraped", colWarn
	}
	r.Text(state, 390-l.margin, top+73, 12, c, engine.AlignRight)
}

// The secondary launch/debrief screens keep the same game callbacks. They
// use the Workshop's safe-area layout rather than the old scaled-down
// landscape controls, so the player doesn't need to rotate to finish.
type workshopAction struct {
	b    *Button
	rect engine.Rect
}

func workshopActions(r engine.Renderer, a []workshopAction) {
	for _, x := range a {
		if !x.b.Hidden {
			icon := x.b.Icon
			label := x.b.Label
			if x.b.HideLabel {
				label = ""
			}
			// Long labels get the full width and no decorative icon.
			if label != "" && textW(label, 15) > x.rect.W-50 {
				icon = IconNone
			}
			workshopButton(r, x.rect, label, icon, x.b.Primary, x.b.Disabled)
		}
	}
}

type workshopTap struct {
	active, portrait bool
	press            engine.Vec2
}

func (t *workshopTap) update(g *engine.Game, l workshopLayout, portrait bool, a []workshopAction) {
	if t.portrait != portrait {
		t.active = false
		t.portrait = portrait
		for _, x := range a {
			x.b.armed = false
		}
	}
	if !portrait {
		return
	}
	p := l.point(g.In.Pointer)
	if g.In.Pressed {
		t.active = true
		t.press = p
	}
	if !g.In.Released || !t.active {
		return
	}
	t.active = false
	for _, x := range a {
		if !x.b.Disabled && !x.b.Hidden && x.b.OnClick != nil && hit(x.rect, p) && hit(x.rect, t.press) {
			x.b.OnClick()
			return
		}
	}
}
func workshopRoverPreview(r engine.Renderer, d Design, c engine.Vec2, maxWidth, maxHeight float64) {
	if len(d.Cells) == 0 {
		return
	}
	loX, hiX, loY, hiY := GridW, 0, GridH, 0
	for _, p := range d.Cells {
		loX = min(loX, p.X)
		hiX = max(hiX, p.X)
		loY = min(loY, p.Y)
		hiY = max(hiY, p.Y)
	}
	z := min(48, min(maxWidth/float64(hiX-loX+1), maxHeight/float64(hiY-loY+2)))
	at := func(x, y int) engine.Vec2 {
		return c.Add(engine.V((float64(x)-float64(loX+hiX)/2)*z, (float64(loY+hiY)/2-float64(y))*z))
	}
	for _, p := range d.Cells {
		for _, o := range [][2]int{{1, 0}, {0, 1}, {1, 1}, {-1, 1}} {
			if _, ok := d.At(p.X+o[0], p.Y+o[1]); ok {
				drawBeam(r, at(p.X, p.Y), at(p.X+o[0], p.Y+o[1]), z)
			}
		}
	}
	for _, p := range d.Cells {
		drawPart(r, p.K, at(p.X, p.Y), z, 0)
	}
}
func installWorkshopResult(g *engine.Game, s *engine.Scene, ra *ResultArg) {
	ses := ra.Session
	lvl := ses.Level
	buttons := func(l workshopLayout) []workshopAction {
		var back *Button
		var bottom []*Button
		for _, o := range s.Objects {
			if b, ok := engine.Get[*Button](o); ok {
				if b.Label == "Back" && b.HideLabel {
					back = b
				} else {
					bottom = append(bottom, b)
				}
			}
		}
		var a []workshopAction
		if back != nil {
			a = append(a, workshopAction{back, l.back()})
		}
		y := l.usable() - 142.
		if len(bottom) == 1 {
			a = append(a, workshopAction{bottom[0], engine.Rect{X: l.margin, Y: y + 58, W: 390 - 2*l.margin, H: 65}})
		} else if len(bottom) == 2 {
			for i, b := range bottom {
				a = append(a, workshopAction{b, engine.Rect{X: l.margin, Y: y + float64(i)*65, W: 390 - 2*l.margin, H: 58}})
			}
		} else {
			w := (390 - 2*l.margin - 8) / 2
			for i, b := range bottom {
				if i == len(bottom)-1 {
					a = append(a, workshopAction{b, engine.Rect{X: l.margin, Y: y + 65, W: 390 - 2*l.margin, H: 58}})
				} else {
					a = append(a, workshopAction{b, engine.Rect{X: l.margin + float64(i)*(w+8), Y: y, W: w, H: 58}})
				}
			}
		}
		return a
	}
	var tap workshopTap
	old := s.OnUpdate
	s.OnUpdate = func(dt float64) {
		if old != nil {
			old(dt)
		}
		l, p := workshop()
		p = p && !g.Ed.On
		tap.update(g, l, p, buttons(l))
	}
	s.SkipComponents = func() bool { _, p := workshop(); return p && !g.Ed.On }
	s.DrawOverride = func(raw engine.Renderer) bool {
		l, p := workshop()
		if !p || g.Ed.On {
			return false
		}
		r := l.canvas(raw)
		r.Rect(0, 0, 390, l.h, workshopBg, true)
		head, col := "Mission complete", colGood
		if ra.Outcome != Won {
			head, col = "Mission failed", colWarn
		}
		if ses.Exp != nil && ses.Exp.Done {
			head = "Expedition complete"
		} else if ses.Exp != nil && ses.Exp.Failed {
			head = "Expedition lost"
		}
		x := l.margin + 54
		if ses.DailyDate != "" {
			x = l.margin
		}
		r.Text(head, x, l.top+8, 22, col, engine.AlignLeft)
		workshopText(r, ra.Outcome.MessageFor(ra.Name), l.margin, l.top+66, 390-2*l.margin, 15, workshopMuted)
		rr := engine.Rect{X: l.margin, Y: l.top + 125, W: 390 - 2*l.margin, H: 210}
		workshopPanel(r, rr, engine.RGB(68, 42, 36), workshopEdge)
		workshopRoverPreview(r, ses.Design, engine.V(195, rr.Y+103), rr.W-40, 135)
		r.Text(workshopTrim(ra.roverName(), 22), 195, rr.Y+178, 16, workshopWhite, engine.AlignCenter)
		y := rr.Y + 224
		if ra.Outcome == Won {
			grade := GradeFor(lvl, ra)
			drawStars(r, 195, y+10, 16, StarCount(ra.objectiveBits()))
			r.Text(fmt.Sprintf("%d", ra.Score.Total()), l.margin+4, y+33, 30, workshopCopper, engine.AlignLeft)
			r.Text("Score", l.margin+4, y+67, 12, workshopMuted, engine.AlignLeft)
			r.Text(grade.Letter, 390-l.margin-4, y+33, 31, grade.Color(), engine.AlignRight)
			r.Text("Grade", 390-l.margin-4, y+67, 12, workshopMuted, engine.AlignRight)
			r.Text(fmt.Sprintf("%.0fm · %.1fs · %d/%d samples", ra.Distance, ra.Time, ra.Samples, ra.Total), 195, y+92, 14, workshopWhite, engine.AlignCenter)
		} else {
			// The diagnosis must be readable in full, not cut off after the first
			// two lines. Fit it above the action row on the smaller safe screen.
			if !ra.Cause.Empty() {
				z := 15.
				available := l.usable() - 142 - y - 47
				for z > 11 && float64(len(wrapText(ra.Cause.What, z, 390-2*l.margin))+len(wrapText(ra.Cause.Fix, z, 390-2*l.margin)))*(z+3)+8 > available {
					z--
				}
				for _, ln := range wrapText(ra.Cause.What, z, 390-2*l.margin) {
					r.Text(ln, l.margin, y, z, colWarn, engine.AlignLeft)
					y += z + 3
				}
				y += 6
				for _, ln := range wrapText(ra.Cause.Fix, z, 390-2*l.margin) {
					r.Text(ln, l.margin, y, z, workshopWhite, engine.AlignLeft)
					y += z + 3
				}
				y += 8
			}
			r.Text(fmt.Sprintf("%.0f / %.0f m · %.1fs", ra.Distance, lvl.GoalX-lvl.StartX, ra.Time), l.margin, y, 13, workshopMuted, engine.AlignLeft)
			r.Text("Retry keeps your design", l.margin, y+20, 13, colGood, engine.AlignLeft)
		}
		workshopActions(r, buttons(l))
		return true
	}
}
