package game

import (
	"fmt"
	"math"

	"github.com/signal-k/haphazard-martians/engine"
)

type momentumHint struct {
	active   bool
	slowFor  float64
	clearFor float64
}

func (h *momentumHint) Update(stalled bool, dt float64) bool {
	if stalled {
		h.slowFor += dt
		h.clearFor = 0
		if h.slowFor >= 0.8 {
			h.active = true
		}
	} else {
		h.slowFor = 0
		if h.active {
			h.clearFor += dt
			if h.clearFor >= 0.35 {
				h.active = false
			}
		}
	}
	return h.active
}

func runScene(g *engine.Game, arg any) *engine.Scene {
	ses := arg.(*Session)
	lvl := ses.Level
	s := newScene()
	run := NewRun(lvl, ses.Design)
	run.Speed = DriveSpeed
	s.Cam.Zoom = 38
	s.Cam.Pos = run.Rover.Center()
	endTimer := 0.0
	ghost := LoadGhost(g.Host, lvl.ID)
	rec := NewGhostRecorder(run)
	inputs := &InputRecorder{} // replayed by the server to check a win (MAR-62)
	var warning momentumHint
	var popups []stuntPopup // tricks just landed, floating up from the rover
	reported := false
	flagPresentation := 0.0 // brief visual acknowledgement, never simulated time

	ro := s.Spawn("rover")
	ro.Layer = 5
	ro.Add(run.Rover)

	AddDraw(s, 0, func(cam engine.Camera, r engine.Renderer) {
		drawSky(r, cam.Pos.X, BodyOf(lvl.LevelDef))
		t := lvl.Terrain
		drawTerrain(r, cam, t, BodyOf(lvl.LevelDef))
		if ghost != nil {
			ghost.Draw(r, cam, run.Time)
		}
		roverShadows(r, cam, t, run.Rover)
		gb := cam.ToScreen(engine.V(lvl.GoalX, t.HeightAt(lvl.GoalX)))
		r.Line(gb, gb.Add(engine.V(0, -4*cam.Zoom)), 4, colInk)
		if !lvl.FlagRequired {
			r.Poly([]engine.Vec2{gb.Add(engine.V(2, -4*cam.Zoom)), gb.Add(engine.V(2+1.6*cam.Zoom, -3.5*cam.Zoom)), gb.Add(engine.V(2, -3*cam.Zoom))}, colMars)
		} else {
			r.Circle(gb.Add(engine.V(0, -3*cam.Zoom)), 14, colNeon, false)
		}
		if run.FlagPlanted {
			drawPlantedFlag(r, cam, run)
		}
		for i, sm := range lvl.Samples {
			if run.Got[i] {
				continue
			}
			c := cam.ToScreen(sm)
			bob := 3 * sinf(run.Time*3+float64(i))
			r.Circle(engine.V(c.X, c.Y+bob), 14, colChipLt.Alpha(60), true)
			drawStar(r, c.X, c.Y+bob, 10, colChipLt)
		}
	})
	// HUD: progress, clock, samples, and the live score
	runName := func() string {
		if ses.Name == "" {
			return "Rover"
		}
		return ses.Name
	}
	AddDrawAt(s, 10, 0, -1, func(_ engine.Camera, r engine.Renderer) {
		drawPanel(r, 130, 8, 700, 48, "")
		r.Rect(146, 22, 300, 14, colPanel2, true)
		r.Rect(146, 22, 300*run.Progress(), 14, colNeon, true)
		outline(r, 146, 22, 300, 14, colInk)
		drawIcon(r, IconClock, 474, 29, 22, colInk)
		r.Text(fmtTime(run.Time), 490, 19, sizeBody, colInk, engine.AlignLeft)
		if TrainingTrialFor(lvl.ID) != nil {
			r.Text(fmt.Sprintf("Peak %.1f m/s", run.TopSpeed), 700, 19, sizeSmall, colMuted, engine.AlignLeft)
			r.Text(runName()+" · Reach the flag", 146, 62, sizeSmall, colInk, engine.AlignLeft)
			return
		}
		// Sample progress is not the final Finish/Goal/Par award-star count.
		r.Text(fmt.Sprintf("Samples %d/%d", run.SamplesGot(), len(run.Got)), 645, 21, sizeSmall, colChipLt, engine.AlignCenter)
		r.Text(fmt.Sprintf("Par %s", fmtTime(lvl.Par)), 700, 19, sizeSmall, colMuted, engine.AlignLeft)
		// the rover's name, and whether it is still clean enough to salvage from
		state, sc := "no damage", colGood
		if run.Damaged() {
			state, sc = "scraped", colWarn
		}
		name := runName()
		r.Text(name, 146, 62, sizeSmall, colInk, engine.AlignLeft)
		r.Text(state, 146+textW(name, sizeSmall)+14, 62, sizeSmall, sc, engine.AlignLeft)
		if lvl.StuntsRequired > 0 {
			r.Text(fmt.Sprintf("Stunts %d/%d · +%d", run.Stunts.Count(), lvl.StuntsRequired, run.Stunts.Points), 830, 62, sizeSmall, colChipLt, engine.AlignRight)
		} else if run.Stunts.Points > 0 {
			r.Text(fmt.Sprintf("Stunts +%d", run.Stunts.Points), 830, 62, sizeSmall, colChipLt, engine.AlignRight)
		}
	})
	AddDrawAt(s, 10, -1, -1, func(_ engine.Camera, r engine.Renderer) {
		if run.IsStuck() {
			r.Text("Stuck", 480, 78, sizeSmall, colWarn, engine.AlignCenter)
		} else if run.Outcome == Running && warning.active {
			r.Text("Losing momentum", 480, 78, sizeSmall, colWarn, engine.AlignCenter)
		}
	})
	// stunt callouts float over the rover: clear, brief, out of the way
	AddDraw(s, 9, func(cam engine.Camera, r engine.Renderer) {
		at := cam.ToScreen(run.Rover.Center())
		for i, p := range popups {
			k := p.age / StuntPopupSeconds
			y := at.Y - 64 - 34*float64(i) - 36*k
			col := colChipLt.Alpha(uint8(255 * (1 - k*k)))
			r.Text(p.text, at.X, y, 22, col, engine.AlignCenter)
		}
	})
	// the verdict, over the middle of the world
	AddDraw(s, 10, func(_ engine.Camera, r engine.Renderer) {
		name := runName()
		if run.Outcome != Running && (run.Outcome != Scrapped || endTimer > 1.1) {
			col, head := colGood, "Mission complete"
			if run.Outcome != Won {
				col, head = colWarn, "Mission failed"
			}
			msg := run.Outcome.MessageFor(name)
			if run.Outcome != Won {
				msg = run.Diagnose().What
			}
			lines := wrapText(msg, sizeBody, 560)
			drawPanel(r, ScreenW/2-300, 190, 600, 84+24*float64(len(lines)), "")
			r.Text(head, ScreenW/2, 206, 32, col, engine.AlignCenter)
			for i, ln := range lines {
				r.Text(ln, ScreenW/2, 252+24*float64(i), sizeBody, colInk, engine.AlignCenter)
			}
		}
	})
	abandoned := func(how string) {
		p := sessionProps(ses)
		p["how"], p["progress"], p["time"] = how, math.Round(run.Progress()*100)/100, math.Round(run.Time*10)/10
		Track(g.Host, EvRunAbandoned, p)
	}
	ab := AddButton(s, 24, 10, 90, 44, "Abort", func() {
		if run.Outcome == Running && ses.Preview == nil {
			abandoned("abort")
		}
		ses.NoteFailure(run)
		if ses.Preview != nil {
			resetTakeOnPreview(g, ses)
			return
		}
		if TrainingTrialFor(lvl.ID) != nil {
			returnTraining(g, ses)
			return
		}
		g.Load(SceneBuild, ses)
	})
	ab.Pin(-1, -1).Icon = IconBack
	ab.Label, ab.HideLabel = "Abort", true
	// Photo: snap the world without the HUD, with a caption, to share.
	flash := 0.0
	shots := 0
	cam := AddButton(s, ScreenW-114, 10, 90, 44, "Photo", func() {
		shots++
		g.RequestPhoto(fmt.Sprintf("haphazard-martians-mission-%d-%d.png", lvl.ID, shots))
		flash = 1
	})
	cam.Pin(1, -1).Icon, cam.HideLabel = IconCamera, true
	s.OnPhoto = func(r engine.Renderer) {
		line := fmt.Sprintf("Mission %d · %s · %.0f m", lvl.ID, lvl.Name, run.Progress()*(lvl.GoalX-lvl.StartX))
		if ses.Lesson > 0 {
			line = fmt.Sprintf("Shape school · %s · %.0f m", lvl.Name, run.Progress()*(lvl.GoalX-lvl.StartX))
		}
		if ses.Name != "" {
			line = ses.Name + " · " + line
		}
		w := textW(line, sizeSmall) + 206
		x, y := viewL()+16, viewB()-46
		r.Rect(x, y, w, 32, colTile.Alpha(200), true)
		r.Text("HAPHAZARD MARTIANS", x+12, y+6, 13, colNeon, engine.AlignLeft)
		r.Text(line, x+182, y+5, sizeSmall, colInk, engine.AlignLeft)
	}
	AddDraw(s, 40, func(_ engine.Camera, r engine.Renderer) {
		if flash <= 0 {
			return
		}
		fillView(r, engine.Color{R: 255, G: 255, B: 255, A: uint8(200 * flash * flash)})
	})
	AddDrawAt(s, 40, 1, -1, func(_ engine.Camera, r engine.Renderer) {
		if flash <= 0 {
			return
		}
		if flash < 0.85 {
			msg := "Photo saved"
			w := textW(msg, sizeBody) + 32
			r.Rect(ScreenW-24-w, 64, w, 36, colPanel.Alpha(uint8(240*min(1, flash*3))), true)
			r.Text(msg, ScreenW-24-w/2, 72, sizeBody, colInk.Alpha(uint8(255*min(1, flash*3))), engine.AlignCenter)
		}
	})

	// Stuck: offer to scrap the rover and start again, at the cost of its parts.
	boom := -1.0 // seconds since the rover was scrapped; <0 before
	restart := AddButton(s, ScreenW/2-130, ScreenH-104, 260, 74, "Restart", func() {
		abandoned("restart")
		run.Scrap()
		boom = 0
	}).Pin(0, 1)
	restart.Icon, restart.Primary, restart.Hidden = IconRetry, true, true
	// The drive HUD stays brief; detailed, frozen advice belongs on the result.
	AddDrawAt(s, 15, 0, 1, func(_ engine.Camera, r engine.Renderer) {
		if restart.Hidden {
			return
		}
		p := 0.5 + 0.5*sinf(run.Time*6)
		msg := "Restart keeps your design."
		if TrainingTrialFor(lvl.ID) != nil {
			msg = "Restart costs nothing in training."
		}

		w := textW(msg, sizeSmall) + 28
		r.Rect(ScreenW/2-w/2, ScreenH-142, w, 30, colPanel.Alpha(230), true)
		r.Text(msg, ScreenW/2, ScreenH-137, sizeSmall, colInk, engine.AlignCenter)
		outline(r, restart.X-3-3*p, restart.Y-3-3*p, restart.W+6+6*p, restart.H+6+6*p, colWarn.Alpha(uint8(140+110*p)))
	})
	AddDraw(s, 6, func(cam engine.Camera, r engine.Renderer) { // the blast, in the world
		if boom < 0 || boom > 1.2 {
			return
		}
		c := cam.ToScreen(run.Rover.Center())
		k := boom / 1.2
		rad := (0.6 + 4*k) * cam.Zoom
		r.Circle(c, rad, colWarn.Alpha(uint8(200*(1-k))), true)
		r.Circle(c, rad*0.6, colChipLt.Alpha(uint8(230*(1-k))), true)
		for i := 0; i < 10; i++ {
			a := float64(i) * 0.628
			d := rad * (1.1 + 0.3*float64(i%3))
			r.Line(c.Add(engine.V(cosf(a)*rad*0.7, sinf(a)*rad*0.7)), c.Add(engine.V(cosf(a)*d, sinf(a)*d)), 3, colChipLt.Alpha(uint8(255*(1-k))))
		}
	})
	// The stick: right drives, left reverses, up and down lean the rover.
	// It sits bottom-left, under the left thumb.
	so := s.Spawn("stick")
	so.AX, so.AY = -1, 1
	so.Layer = 20
	stick := &Stick{Home: engine.V(120, ScreenH-112), R: 62, Grab: 150}
	stick.Block = func(p engine.Vec2) bool { // the Restart button takes its own taps
		p = p.Add(so.Offset()).Sub(restart.Offset()) // from the stick's space to the button's
		return !restart.Hidden && p.X >= restart.X && p.X <= restart.X+restart.W && p.Y >= restart.Y && p.Y <= restart.Y+restart.H
	}
	so.Add(stick)
	AddDrawAt(s, 19, -1, 1, func(_ engine.Camera, r engine.Renderer) {
		if !stick.Held() {
			r.Text("drive", stick.Home.X, stick.Home.Y+stick.R+18, 12, colMuted, engine.AlignCenter)
		}
	})

	var flag *Button
	if lvl.FlagRequired {
		flag = AddButton(s, ScreenW-230, ScreenH-115, 206, 66, "Plant flag", func() {
			if run.PlantFlag() {
				inputs.PlantFlag()
				flagPresentation = .9
				flag.Label = "Flag planted"
				flag.Disabled = true
			}
		}).Pin(1, 1)
		flag.Primary = true
		flag.Disabled = true
		AddDrawAt(s, 19, 1, 1, func(_ engine.Camera, r engine.Renderer) {
			msg, col := "Flag loaded · drive to summit", colMuted
			if !run.FlagLoaded && !run.FlagPlanted {
				msg, col = "Flag missing · return to bay", colWarn
			}
			if run.FlagPlanted {
				msg, col = "Flag planted", colGood
			} else if run.CanPlantFlag() {
				msg, col = "At summit · plant flag to continue", colNeon
			}
			r.Text(msg, ScreenW-24, ScreenH-138, sizeSmall, col, engine.AlignRight)
		})
	}
	// tutorial: the last step is learning to drive
	if tut := ses.Tut; tut != nil && !tut.Done {
		clock := 0.0
		o := s.Spawn("tutorial")
		o.Layer = 30
		o.Add(DrawFunc(func(_ engine.Camera, r engine.Renderer) {
			if tut.Done {
				return
			}
			clock += 1.0 / 60
			ov := engine.Overscan
			box := stick.Box()
			box.X, box.Y = box.X-ov.X, box.Y+ov.Y // the stick sits at the bottom-left edge
			drawCoach(r, clock, engine.Rect{X: ScreenW/2 - 190, Y: 76 - ov.Y, W: 380, H: 48},
				"Push the stick right to drive.", box)
		}))
	}

	portraitWas := false
	portraitStick := &Stick{R: 45, Grab: 58}
	var portraitPress engine.Vec2
	portraitDown := false
	s.SkipComponents = func() bool { _, ok := workshop(); return ok && !g.Ed.On }
	s.DrawOverride = func(raw engine.Renderer) bool {
		l, ok := workshop()
		if !ok || g.Ed.On {
			return false
		}
		r := l.canvas(raw)
		pc := workshopRunCamera(l, run)
		y := l.top + 96
		portraitWorld(r, lvl, pc, y, pc.Screen.Y, func(wr engine.Renderer) {
			if ghost != nil {
				ghost.Draw(wr, pc, run.Time)
			}
			roverShadows(wr, pc, lvl.Terrain, run.Rover)
			run.Rover.Draw(nil, pc, wr)
			gb := pc.ToScreen(engine.V(lvl.GoalX, lvl.Terrain.HeightAt(lvl.GoalX)))
			if gb.X <= 390 && gb.X >= 0 {
				wr.Line(gb, gb.Add(engine.V(0, -4*pc.Zoom)), 3, colInk)
				if !lvl.FlagRequired {
					wr.Poly([]engine.Vec2{gb.Add(engine.V(0, -4*pc.Zoom)), gb.Add(engine.V(pc.Zoom*1.6, -3.5*pc.Zoom)), gb.Add(engine.V(0, -3*pc.Zoom))}, colMars)
				} else {
					wr.Circle(gb.Add(engine.V(0, -3*pc.Zoom)), 11, workshopCopper, false)
				}
			}
			if run.FlagPlanted {
				drawPlantedFlag(wr, pc, run)
			}
			for i, sm := range lvl.Samples {
				if !run.Got[i] {
					c := pc.ToScreen(sm)
					drawStar(wr, c.X, c.Y, 10, colChipLt)
				}
			}
			if boom >= 0 && boom <= 1.2 {
				c := pc.ToScreen(run.Rover.Center())
				wr.Circle(c, (.6+4*boom/1.2)*pc.Zoom, colWarn.Alpha(120), true)
			}
			center := pc.ToScreen(run.Rover.Center())
			for i, p := range popups {
				wr.Text(p.text, center.X, center.Y-70-float64(i)*21, 13, colChipLt, engine.AlignCenter)
			}
		})
		if g.Snapping {
			r.Rect(0, 0, 390, l.top+96, workshopBg, true)
			r.Rect(0, l.usable()-147, 390, l.h-(l.usable()-147), workshopBg, true)
			r.Text("HAPHAZARD MARTIANS", l.margin, l.top+10, 16, workshopCopper, engine.AlignLeft)
			r.Text(runName()+" · "+lvl.Name, l.margin, l.top+33, 13, workshopWhite, engine.AlignLeft)
			return true
		}
		workshopRunHUD(r, l, run, ses)
		workshopButton(r, l.retryRun(), "Retry", IconRetry, false, run.Outcome != Running)
		dist := lvl.GoalX - run.Rover.Center().X
		if dist > 0 {
			r.Text(fmt.Sprintf("Finish %.0f m", dist), 390-l.margin-6, y+22, 13, workshopWhite, engine.AlignRight)
			drawIcon(r, IconRight, 390-l.margin-6, y+51, 21, workshopCopper)
		}
		bottom := l.usable() - 147
		r.Rect(0, bottom, 390, l.h-bottom, workshopBg, true)
		workshopStick(r, l, portraitStick)
		if flag != nil {
			status, c, label := "Flag loaded", workshopMuted, "Plant flag"
			if run.CanPlantFlag() {
				status, c = "Flag ready", workshopCopper
			}
			if run.FlagPlanted {
				status, c, label = "Flag planted", colGood, "Flag planted"
			}
			if !run.FlagLoaded && !run.FlagPlanted {
				status, c = "Flag missing", colWarn
			}
			r.Text(status, 195, bottom+8, 13, c, engine.AlignCenter)
			workshopButton(r, l.flag(), label, IconFlag, true, !run.CanPlantFlag())
			if run.CanPlantFlag() {
				r.Text("Then drive to finish", 267, l.usable()-23, 11, workshopMuted, engine.AlignCenter)
			}
		} else if run.IsStuck() {
			workshopButton(r, l.flag(), "Restart", IconRetry, true, false)
			r.Text("Keeps your rover", 267, l.usable()-23, 11, workshopMuted, engine.AlignCenter)
		} else if tut := ses.Tut; tut != nil && !tut.Done {
			workshopText(r, "Push the stick right to drive.", l.margin+145, bottom+35, 210, 15, workshopCopper)
		}
		if run.Outcome != Running && (run.Outcome != Scrapped || endTimer > 1.1) {
			head, c := "Mission complete", colGood
			msg := run.Outcome.MessageFor(runName())
			if run.Outcome != Won {
				head, c = "Mission failed", colWarn
				msg = run.Diagnose().What
			}
			b := engine.Rect{X: l.margin, Y: y + 120, W: 390 - 2*l.margin, H: 105}
			workshopPanel(r, b, workshopBg, workshopEdge)
			r.Text(head, 195, b.Y+12, 23, c, engine.AlignCenter)
			workshopText(r, msg, b.X+12, b.Y+43, b.W-24, 15, workshopWhite)
		}
		if flash > 0 {
			r.Rect(0, 0, 390, l.h, engine.RGB(255, 255, 255).Alpha(uint8(200*flash*flash)), true)
		}
		return true
	}
	portraitControls := func(l workshopLayout) {
		saved := g.In
		p := l.point(saved.Pointer)
		portraitStick.Home = l.pStick()
		g.In.Pointer = p
		if len(saved.Touches) > 0 {
			g.In.Touches = make([]engine.Touch, len(saved.Touches))
			for i, t := range saved.Touches {
				t.Pos = l.point(t.Pos)
				g.In.Touches[i] = t
			}
		}
		portraitStick.Update(so, engine.FixedDT)
		g.In = saved
		if saved.Pressed {
			portraitDown = true
			portraitPress = p
		}
		if saved.Released && portraitDown {
			portraitDown = false
			tap := func(b engine.Rect) bool { return hit(b, p) && hit(b, portraitPress) }
			if tap(l.back()) {
				ab.OnClick()
			}
			if tap(l.cameraRun()) {
				cam.OnClick()
			}
			if tap(l.retryRun()) && run.Outcome == Running {
				restart.OnClick()
			}
			if tap(l.flag()) {
				if flag != nil && run.CanPlantFlag() {
					flag.OnClick()
				} else if flag == nil && run.IsStuck() {
					restart.OnClick()
				}
			}
		}
	}
	s.OnUpdate = func(dt float64) {
		activeStick := stick
		l, portrait := workshop()
		portrait = portrait && !g.Ed.On
		if portrait != portraitWas {
			portraitDown = false
			portraitStick.reset()
			stick.reset()
			portraitWas = portrait
		}
		if portrait {
			portraitControls(l)
			activeStick = portraitStick
		}
		th, lean := activeStick.DriveInput(g.In)
		if flagPresentation > 0 {
			// The world pennant is visible for a brief moment before motion
			// resumes. No simulation/replay tick or mission clock is charged.
			flagPresentation = max(0, flagPresentation-dt)
			if flag != nil {
				flag.Disabled = true
				flag.Label = "Flag planted"
			}
			c := run.Rover.Center()
			target := engine.V(c.X+3, c.Y+1)
			s.Cam.Pos = s.Cam.Pos.Add(target.Sub(s.Cam.Pos).Mul(.12))
			return
		}
		if tut := ses.Tut; tut != nil && !tut.Done && th > 0.5 {
			if tut.Gas += dt; tut.Gas >= tutGasSeconds {
				FinishTutorial(g.Host, tut)
				Track(g.Host, EvTutorialDone, map[string]any{"skipped": false})
			}
		}
		// Waiting for the summit interaction need not fill the run log.
		if !run.CanPlantFlag() {
			th, lean = inputs.Next(th, lean)
		}
		flash = max(0, flash-dt/1.6)
		run.Lean = lean
		run.Step(dt, th)
		if flag != nil {
			flag.Disabled = !run.CanPlantFlag()
			if run.FlagPlanted {
				flag.Label = "Flag planted"
			}
		}
		warning.Update(th != 0 && run.stuckFor > 0, dt)
		rec.Observe(run)
		run.Debris(dt)
		for _, st := range run.Stunts.Take() {
			popups = append(popups, stuntPopup{text: st.Label()})
		}
		keep := popups[:0]
		for _, p := range popups {
			if p.age += dt; p.age < StuntPopupSeconds {
				keep = append(keep, p)
			}
		}
		popups = keep
		if run.Outcome != Running && !reported {
			reported = true
			if run.Stunts.Points > 0 {
				Track(g.Host, EvRunStunts, stuntProps(ses, run.Stunts))
			}
		}
		if boom >= 0 {
			boom += dt
		}
		restart.Hidden = !run.IsStuck()
		c := run.Rover.Center()
		target := engine.V(c.X+3, c.Y+1)
		s.Cam.Pos = s.Cam.Pos.Add(target.Sub(s.Cam.Pos).Mul(0.12))
		if run.Outcome != Running {
			endTimer += dt
			if endTimer > 1.6+map[bool]float64{true: 0.8}[run.Outcome == Scrapped] {
				ses.NoteFailure(run)
				cause := Cause{}
				if run.Outcome != Won {
					cause = run.Diagnose()
				}
				g.Load(SceneResult, &ResultArg{Session: ses, Outcome: run.Outcome, Stars: run.Stars(), Objectives: run.Objectives(), Cause: cause,
					Time: run.Time, Samples: run.SamplesGot(), Total: len(run.Got), Score: run.Score(),
					Distance: run.Progress() * (lvl.GoalX - lvl.StartX), TopSpeed: run.TopSpeed, MaxAir: run.MaxAir, Stunts: run.Stunts,
					Damaged: run.Damaged(), Ghost: rec.Ghost(run.Time), Inputs: inputs.Encode()})
			}
		}
	}
	return s
}

// drawPlantedFlag renders the planted object at its fixed terrain coordinate.
func drawPlantedFlag(r engine.Renderer, cam engine.Camera, run *Run) {
	if !run.FlagPlanted {
		return
	}
	x := run.FlagPlantX
	y := run.Level.Terrain.HeightAt(x)
	b := cam.ToScreen(engine.V(x, y))
	z := cam.Zoom
	if b.X < -z*3 || b.X > cam.Screen.X+z*3 {
		return
	}
	top := b.Add(engine.V(0, -3.1*z))
	r.Line(b, b.Add(engine.V(.55*z, 0)), max(2, z*.10), colIron.Alpha(160))
	r.Line(b, top, max(2, z*.10), colSteelLt)
	r.Poly([]engine.Vec2{top, top.Add(engine.V(1.55*z, .25*z)), top.Add(engine.V(0, .86*z))}, colMars)
	r.Line(top.Add(engine.V(0, .86*z)), top.Add(engine.V(1.55*z, .25*z)), max(1, z*.04), colFloodWarm)
	r.Circle(b, max(2, z*.08), colSteelDk, true)
}
