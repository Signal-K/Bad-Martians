package game

import (
	"fmt"
	"time"

	"github.com/signal-k/haphazard-martians/engine"
)

// Reconstructed approved Option C: one continuous route of six independent
// terrain dioramas. Landscape uses the authored 960x540 board; portrait turns
// the same route upright, without changing any chapter, progress or unlock.
var (
	mapNight  = engine.RGB(8, 13, 26)
	mapCard   = engine.RGB(41, 26, 25)
	mapEdge   = engine.RGB(100, 65, 46)
	mapAccent = engine.RGB(239, 155, 105)
	mapText   = engine.RGB(255, 241, 224)
	mapRoute  = engine.RGB(202, 156, 114)
	mapDrive  = engine.RGB(137, 64, 41)
	mapLock   = engine.RGB(151, 139, 142)
)

// Active Map C owns the selected world, campaign journey and progress.
// selChapter is the place last picked on the map; -1 picks the one the rover
// is parked at. It outlives the scene so coming back from a route keeps it.
var selChapter = -1

// legPoints samples the curved leg of the journey from a to b.
func legPoints(a, b engine.Vec2) []engine.Vec2 {
	mid := a.Add(b).Mul(0.5)
	d := b.Sub(a)
	ctrl := mid.Add(engine.V(-d.Y, d.X).Mul(0.22))
	const n = 28
	pts := make([]engine.Vec2, n+1)
	for k := 0; k <= n; k++ {
		t := float64(k) / n
		u := 1 - t
		pts[k] = a.Mul(u * u).Add(ctrl.Mul(2 * u * t)).Add(b.Mul(t * t))
	}
	return pts
}

// Both numerator and denominator describe the same authored campaign set.
// Daily/unknown historic records remain fully intact in Progress and sync.
func campaignMapProgress(p *Progress) (stars, won int) {
	for _, d := range LevelDefs {
		lp := p.Levels[d.ID]
		stars += lp.Stars
		if lp.Stars > 0 {
			won++
		}
	}
	return
}

type campaignCLayout struct {
	phone                                     bool
	h, top, bottom, margin                    float64
	centres                                   [6]engine.Vec2 // card top centre; diorama rises above
	scale                                     float64
	daily, school, account, drive, expedition engine.Rect
}

func campaignC() campaignCLayout {
	h := (ScreenH + 2*engine.Overscan.Y) * 390 / ScreenW
	phone := engine.Overscan.X == 0 && h >= 540
	if phone {
		p := campaignCLayout{phone: true, h: h, top: max(44, 390*engine.SafeInsets.Top), bottom: max(34, 390*engine.SafeInsets.Bottom), margin: max(12, 390*max(engine.SafeInsets.Left, engine.SafeInsets.Right)+4)}
		p.drive = engine.Rect{X: 390 - p.margin - 164, Y: p.h - p.bottom - 58, W: 164, H: 48}
		p.expedition = engine.Rect{X: p.margin, Y: p.drive.Y, W: 390 - 2*p.margin - p.drive.W - 8, H: 48}
		avail := 390 - 2*p.margin - 12 - 46
		w := avail / 2
		y := p.top + 50
		p.daily = engine.Rect{X: p.margin, Y: y, W: w, H: 40}
		p.school = engine.Rect{X: p.margin + w + 6, Y: y, W: w, H: 40}
		p.account = engine.Rect{X: 390 - p.margin - 46, Y: y, W: 46, H: 40}
		first := y + 160
		last := p.drive.Y - 59
		step := (last - first) / 5
		p.scale = min(.90, max(.58, step/88*.90))
		for i := 0; i < 6; i++ {
			x := 99.
			if i%2 != 0 {
				x = 291
			}
			p.centres[i] = engine.V(x, last-float64(i)*step)
		}
		return p
	}
	p := campaignCLayout{h: ScreenH, top: 16, margin: 28, scale: 1}
	// Coordinates match the accepted landscape diorama route, not a new grid.
	for i, c := range []engine.Vec2{engine.V(86, 355), engine.V(244, 325), engine.V(403, 294), engine.V(559, 255), engine.V(716, 223), engine.V(873, 195)} {
		p.centres[i] = c
	}
	p.daily = engine.Rect{X: 620, Y: 16, W: 122, H: 49}
	p.school = engine.Rect{X: 750, Y: 16, W: 122, H: 49}
	p.account = engine.Rect{X: 878, Y: 16, W: 63, H: 49}
	p.drive = engine.Rect{X: 744, Y: 462, W: 190, H: 56}
	p.expedition = engine.Rect{X: 28, Y: 462, W: 204, H: 49}
	return p
}
func (p campaignCLayout) canvas(r engine.Renderer) engine.Renderer {
	if p.phone {
		return scaledCanvas{r, 0, -engine.Overscan.Y, ScreenW / 390, ScreenW / 390}
	}
	return r
}
func (p campaignCLayout) virtual(b engine.Rect) engine.Rect {
	if !p.phone {
		return b
	}
	f := ScreenW / 390
	return engine.Rect{X: b.X * f, Y: b.Y*f - engine.Overscan.Y, W: b.W * f, H: b.H * f}
}
func (p campaignCLayout) card(i int) engine.Rect {
	c := p.centres[i]
	w := max(98, textW(Chapters[i].Name, 14)+20)
	if !p.phone {
		w += 4
	}
	return engine.Rect{X: c.X - w/2, Y: c.Y, W: w, H: 39}
}
func (p campaignCLayout) target(i int) engine.Rect {
	b := p.card(i)
	c := p.centres[i]
	w := max(b.W, 140*p.scale)
	return engine.Rect{X: c.X - w/2, Y: b.Y - 103*p.scale, W: w, H: 103*p.scale + b.H}
}
func mapCPaintButton(r engine.Renderer, b engine.Rect, label string, ic Icon, primary, disabled, phone bool) {
	fill, line, ink := mapCard, mapAccent, mapText
	if primary {
		fill = mapDrive
	}
	if disabled {
		fill = engine.RGB(45, 32, 30)
		line = mapEdge
		ink = mapLock
	}
	r.Rect(b.X, b.Y, b.W, b.H, engine.RGB(4, 6, 12), true)
	r.Rect(b.X, b.Y, b.W, b.H-2, fill, true)
	if !phone {
		outline(r, b.X, b.Y, b.W, b.H-2, line)
	}
	if primary {
		drawIcon(r, ic, b.X+29, b.Y+b.H/2, 21, ink)
		r.Text(label, b.X+b.W/2+12, b.Y+(b.H-17)/2, 17, ink, engine.AlignCenter)
		return
	}
	iconX := b.X + 21.0
	textX := b.X + 40.0
	if !phone {
		iconX = b.X + 18
		textX = b.X + 34
	}
	drawIcon(r, ic, iconX, b.Y+b.H/2, 18, ink)
	sz := min(13., (b.X+b.W-textX-7)/textW(label, 1))
	r.Text(label, textX, b.Y+(b.H-sz)/2, sz, ink, engine.AlignLeft)
}
func mapCAccount(r engine.Renderer, b engine.Rect, label string, acct Account, phone bool) {
	r.Rect(b.X, b.Y, b.W, b.H, engine.RGB(4, 6, 12), true)
	r.Rect(b.X, b.Y, b.W, b.H-2, mapCard, true)
	if !phone {
		outline(r, b.X, b.Y, b.W, b.H-2, mapAccent)
	}
	drawIcon(r, IconGear, b.X+b.W/2, b.Y+13, 18, mapText)
	r.Text("Account", b.X+b.W/2, b.Y+25, 10, mapText, engine.AlignCenter)
	// Sign-in recovery is still accessible through Account.
	if label != "Account" && label != "Sign in" && b.W >= 60 {
		r.Text(clip(label, 8), b.X+b.W/2, b.Y+37, 8, mapText, engine.AlignCenter)
	}
	_, good := acct.SyncLine(time.Now())
	dot := colWarn
	if good {
		dot = colGood
	}
	r.Circle(engine.V(b.X+b.W-7, b.Y+6), 3, dot, true)
}
func mapCStars(r engine.Renderer, p campaignCLayout) {
	left, top, right, bottom := 0., 0., 390., p.h
	if !p.phone {
		left, top, right, bottom = viewL(), viewT(), viewR(), viewB()
	}
	r.Rect(left, top, right-left, bottom-top, mapNight, true)
	rg := newRng(50731)
	n := int((right - left) * (bottom - top) / 2600)
	if p.phone {
		n = 190
	}
	for i := 0; i < n; i++ {
		x, y := left+rg.float()*(right-left), top+rg.float()*(bottom-top)
		rad := .4 + .75*rg.float()
		a := uint8(42 + rg.intn(135))
		r.Circle(engine.V(x, y), rad, engine.RGB(197, 218, 235).Alpha(a), true)
	}
}
func mapCMark(r engine.Renderer, c engine.Vec2, locked, selected bool) {
	ink := mapLock
	if selected && !locked {
		ink = mapAccent
	}
	r.Circle(c, 6, mapCard, true)
	r.Circle(c, 6, ink, false)
	if locked {
		r.Rect(c.X-3, c.Y-1, 6, 5, ink, true)
		r.Circle(c.Add(engine.V(0, -2)), 3, ink, false)
		r.Circle(c.Add(engine.V(0, 1)), 1, mapCard, true)
	} else {
		r.Circle(c, 3, ink, true)
		r.Circle(c, 1.6, mapCard, true)
	}
}
func mapCDraw(r0 engine.Renderer, p campaignCLayout, prog *Progress, sel, here int, acct Account, label, expeditionLabel string) {
	r := p.canvas(r0)
	mapCStars(r, p)
	if !p.phone {
		drawMapCHorizon(r)
	}
	// One continuous route behind the dioramas; pale dashes, no extra visual UI.
	for i := 0; i < 5; i++ {
		a, b := p.centres[i].Add(engine.V(0, -43*p.scale)), p.centres[i+1].Add(engine.V(0, -43*p.scale))
		pts := legPoints(a, b)
		driven := Chapters[i+1].Unlocked(prog)
		for k := 0; k+1 < len(pts); k++ {
			if driven || k%2 == 0 {
				col := mapRoute
				if driven {
					col = mapAccent
				}
				r.Line(pts[k], pts[k+1], 2.8*p.scale, col)
			}
		}
	}
	for i := range Chapters {
		c := p.centres[i]
		drawMapCDiorama(r, i, c, p.scale)
		if i == here {
			drawRoverMini(r, Design{Cells: []Cell{{0, 0, KWheel}, {1, 0, KFrame}, {2, 0, KMotor}, {1, 1, KFrame}, {1, 2, KMast}}}, c.X-60*p.scale, c.Y-84*p.scale, 39*p.scale, 46*p.scale)
		}
		b := p.card(i)
		selected := sel == i
		edge := mapEdge
		if selected {
			edge = mapAccent
		}
		r.Rect(b.X, b.Y, b.W, b.H, edge, true)
		r.Rect(b.X+2, b.Y+2, b.W-4, b.H-4, mapCard, true)
		if selected {
			r.Rect(b.X+2, b.Y+2, b.W-4, 2, mapAccent.Alpha(140), true)
		}
		r.Text(Chapters[i].Name, c.X, b.Y+5, 14, mapText, engine.AlignCenter)
		r.Text(fmt.Sprintf("%d/%d", Chapters[i].Done(prog), len(Chapters[i].Levels())), c.X, b.Y+21, 13, mapText, engine.AlignCenter)
		mapCMark(r, engine.V(c.X, b.Y-4), !Chapters[i].Unlocked(prog), selected)
	}
	_, won := campaignMapProgress(prog)
	progress := fmt.Sprintf("%d/%d levels completed", won, len(LevelDefs))
	if p.phone {
		r.Text("Haphazard Martians", p.margin, p.top, 22, mapText, engine.AlignLeft)
		r.Text(progress, p.margin, p.top+24, 13, mapAccent, engine.AlignLeft)
	} else {
		r.Text("Haphazard", p.margin, 20, 28.5, mapText, engine.AlignLeft)
		r.Text("Martians", p.margin, 48, 28.5, mapAccent, engine.AlignLeft)
		r.Text(progress, 480, 28, 18, mapText, engine.AlignCenter)
	}
	mapCPaintButton(r, p.daily, "Daily Missions", IconClock, false, false, p.phone)
	mapCPaintButton(r, p.school, "Driving school", IconRover, false, false, p.phone)
	mapCAccount(r, p.account, label, acct, p.phone)
	// Keep the account recovery wording accessible when not in guest-only review.
	if acct.Sync != SyncDemo && label == "Sign in" {
		r.Text("Sign in", p.account.X+p.account.W/2, p.account.Y+p.account.H-8, 8, mapText, engine.AlignCenter)
	}
	drive := "Drive"
	if !Chapters[sel].Unlocked(prog) {
		drive = "Locked"
	}
	mapCPaintButton(r, p.drive, drive, IconRover, true, !Chapters[sel].Unlocked(prog), p.phone)
	if expeditionLabel != "" {
		mapCPaintButton(r, p.expedition, clip(expeditionLabel, 21), IconRover, false, false, p.phone)
	}
}
func mapScene(g *engine.Game, _ any) *engine.Scene {
	s := newScene()
	prog := LoadProgress(g.Host)
	here := CurrentChapter(prog)
	sel := here
	if selChapter >= 0 && selChapter < len(Chapters) {
		sel = selChapter
	}
	enter := func(i int) {
		if Chapters[i].Unlocked(prog) {
			selChapter = i
			g.Load(SceneMenu, &Chapters[i])
		}
	}
	makeButton := func(label string, fn func()) *Button { return AddButton(s, 0, 0, 1, 1, label, fn).Pin(0, 0) }
	pins := make([]*Button, len(Chapters))
	for i := range Chapters {
		i := i
		pins[i] = makeButton(Chapters[i].Name, func() {
			if sel == i {
				enter(i)
			} else {
				sel, selChapter = i, i
			}
		})
	}
	ent := makeButton("Enter chapter", func() { enter(sel) })
	ent.Primary = true
	dm := makeButton("Daily Missions", func() { g.Load(SceneDaily, nil) })
	school := makeButton("Driving school", func() { openTraining(g, trainingView{}) })
	acct := LoadAccount(g.Host)
	label := "Account"
	switch {
	case acct.Username != "":
		label = acct.Username
	case acct.SignedIn:
		label = "Set username"
	case acct.Sync != SyncDemo:
		label = "Sign in"
	}
	ac := makeButton(clip(label, 18), func() { g.Load(SceneAccount, nil) })
	var ex *Button
	expeditionLabel := ""
	if DisclosureTier(prog) >= TierFull {
		saved := LoadExpedition(g.Host)
		expeditionLabel = fmt.Sprintf("Expedition · %d missions", len(ExpeditionLevels))
		if saved != nil {
			expeditionLabel = "Resume expedition"
		}
		ex = makeButton(expeditionLabel, func() {
			if saved != nil {
				g.Load(SceneBriefing, saved)
			} else {
				g.Load(SceneBriefing, NewExpedition())
			}
		})
	}
	assign := func(b *Button, box engine.Rect, p campaignCLayout) {
		v := p.virtual(box)
		b.X, b.Y, b.W, b.H = v.X, v.Y, v.W, v.H
	}
	var prev campaignCLayout
	place := func() {
		p := campaignC()
		ent.Disabled = !Chapters[sel].Unlocked(prog)
		if p == prev {
			return
		}
		prev = p
		for i, b := range pins {
			assign(b, p.target(i), p)
		}
		assign(ent, p.drive, p)
		ent.Disabled = !Chapters[sel].Unlocked(prog)
		assign(dm, p.daily, p)
		assign(school, p.school, p)
		assign(ac, p.account, p)
		if ex != nil {
			assign(ex, p.expedition, p)
		}
	}
	place()
	s.OnUpdate = func(dt float64) { place() }
	s.DrawOverride = func(r engine.Renderer) bool {
		p := campaignC()
		// The authored targets are real editable objects; preserve edits until
		// the next viewport reflow and draw the route at the same positions.
		f := 1.0
		if p.phone {
			f = ScreenW / 390
		}
		move := func(b *Button, nominal engine.Rect) engine.Vec2 {
			v := p.virtual(nominal)
			return engine.V((b.X-v.X)/f, (b.Y-v.Y)/f)
		}
		for i, b := range pins {
			p.centres[i] = p.centres[i].Add(move(b, p.target(i)))
		}
		shift := func(box *engine.Rect, b *Button) { d := move(b, *box); box.X += d.X; box.Y += d.Y }
		shift(&p.daily, dm)
		shift(&p.school, school)
		shift(&p.account, ac)
		shift(&p.drive, ent)
		if ex != nil {
			shift(&p.expedition, ex)
		}
		mapCDraw(r, p, prog, sel, here, acct, label, expeditionLabel)
		return true
	}
	return s
}
