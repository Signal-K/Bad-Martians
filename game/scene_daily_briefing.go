package game

import (
	"fmt"
	"strings"

	"github.com/signal-k/haphazard-martians/engine"
)

type dailyBriefingArg struct {
	Mission Mission
	Frame   int
}

type dailyBriefingCopy struct {
	Location, Incident            string
	DispatchSpeaker, DispatchLine string
	IncidentSpeaker, IncidentLine string
	DispatchArt, IncidentArt      string
}

func isRescueBriefing(m Mission) bool {
	return m.Date == "2026-12-11" && m.Title == "Rescue" && m.Level.ID == 122
}

func dailyBriefingContent(m Mission) dailyBriefingCopy {
	d := m.Level
	body := BodyOf(d).Name
	biome := strings.ToLower(d.Biome)
	if biome == "" {
		biome = "terrain"
	}
	b := dailyBriefingCopy{Location: body + " · " + biome + " traverse"}
	switch {
	case isRescueBriefing(m):
		b.Location = "Mars · boulder field"
		b.Incident = "A survey rover has rolled against a boulder. Its distress signal is still live."
		b.DispatchSpeaker, b.DispatchLine = "RESCUE CONTROL", "Rover crew, we’ve picked up a distress signal in the boulder field."
		b.IncidentSpeaker, b.IncidentLine = "RESCUE CONTROL", "The rover is overturned. Tow it home across the marked rocky traverse."
		b.DispatchArt, b.IncidentArt = "rescue_dispatch", "rescue_incident"
	case d.Biome == "ice" || d.Traction < 0.8:
		b.Incident = "Low grip and broken ice make this traverse easy to lose. Keep the rover steady over the marked line."
		b.DispatchSpeaker, b.DispatchLine = "SURFACE CONTROL", fmt.Sprintf("Rover crew, %s is ready on the %s traverse.", m.Title, biome)
		b.IncidentSpeaker, b.IncidentLine = "ROVER CREW", "Copy. We’ll ease onto the slick sections and keep the wheels planted."
		b.DispatchArt, b.IncidentArt = "ice_dispatch", "ice_incident"
	case d.StuntsRequired > 0 || len(d.Ramps) > 0:
		b.Incident = "A marked launch ramp breaks up the course. Carry enough speed to clear it, then land under control."
		b.DispatchSpeaker, b.DispatchLine = "FLIGHT CONTROL", fmt.Sprintf("Rover crew, %s is ready. Ramp telemetry is in the course profile.", m.Title)
		b.IncidentSpeaker, b.IncidentLine = "ROVER CREW", "Copy. We’ll take the ramp cleanly and settle the rover before the finish."
		b.DispatchArt, b.IncidentArt = "stunt_dispatch", "stunt_incident"
	case len(d.Gaps) > 0:
		b.Incident = "A deep cut crosses the route. Keep the chassis stable from rim to rim."
		b.DispatchSpeaker, b.DispatchLine = "GEOLOGY CONTROL", fmt.Sprintf("Rover crew, %s is ready. Deep cuts are marked on the profile.", m.Title)
		b.IncidentSpeaker, b.IncidentLine = "ROVER CREW", "Copy. We’ll bridge each marked cut from firm ground."
		b.DispatchArt, b.IncidentArt = "gully_dispatch", "gully_incident"
	default:
		b.Incident = "The science team has marked samples along the traverse. Follow the profile and bring the rover to the finish."
		b.DispatchSpeaker, b.DispatchLine = "MISSION CONTROL", fmt.Sprintf("Rover crew, %s is ready on the %s survey route.", m.Title, biome)
		b.IncidentSpeaker, b.IncidentLine = "SCIENCE CONTROL", "Samples are marked along the route. We’ll confirm each reading as you pass."
		b.DispatchArt, b.IncidentArt = "survey_dispatch", "survey_incident"
	}
	return b
}

func dailyBriefingScene(g *engine.Game, arg any) *engine.Scene {
	a, ok := arg.(dailyBriefingArg)
	if !ok {
		m, found := arg.(Mission)
		if !found {
			m, _ = DailyMissionFor(Today())
		}
		a.Mission = m
	}
	a.Frame = max(0, min(2, a.Frame))
	m := a.Mission
	d := m.Level
	resolved := BuildLevel(d)
	copy := dailyBriefingContent(m)
	s := newScene()
	addBackdrop(s)
	portrait := engine.DisplayScale > 0 && engine.DisplayScale < 0.65
	textScale := 1.0
	if portrait {
		textScale = 1 / engine.DisplayScale
	}
	AddDrawAt(s, 9, 0, -1, func(_ engine.Camera, r engine.Renderer) {
		titleScale := textScale
		dateY := 48.0
		if portrait {
			titleScale = 1.5
			dateY = 90
		}
		r.Text("DAILY MISSION BRIEFING", 28, 12, sizeTitle*titleScale, colInk, engine.AlignLeft)
		r.Text(fmt.Sprintf("%s · %s", m.Date, m.Title), 28, dateY, sizeBody*textScale, colMuted, engine.AlignLeft)
	})
	AddDraw(s, 2, func(_ engine.Camera, r engine.Renderer) {
		if portrait {
			drawPortraitDailyBriefing(r, a.Frame, m, d, resolved, copy, textScale)
			return
		}
		const panelX, panelY, panelW, panelH = 28.0, 82.0, 904.0, 362.0
		const artX, artY, artW, artH = 62.0, 146.0, 360.0, 222.0
		label := [3]string{"MISSION DISPATCH", "WHAT HAPPENED", "YOUR ROUTE & OBJECTIVE"}[a.Frame]
		drawPanel(r, panelX, panelY, panelW, panelH, label)
		switch a.Frame {
		case 0:
			drawBriefingArt(r, copy.DispatchArt, artX, artY, artW, artH)
			r.Text("MISSION", 456, 145, sizeSmall, colNeon, engine.AlignLeft)
			drawWrappedText(r, m.Title, 456, 171, 430, 26, 22, colInk)
			r.Text("LOCATION", 456, 221, sizeSmall, colNeon, engine.AlignLeft)
			drawWrappedText(r, copy.Location, 456, 247, 430, 22, 16, colInk)
			drawBriefingRadio(r, 456, 293, 430, copy.DispatchSpeaker, copy.DispatchLine)
			r.Text("Illustration · story setting", 456, 382, 12, colMuted, engine.AlignLeft)
		case 1:
			drawBriefingArt(r, copy.IncidentArt, artX, artY, artW, artH)
			r.Text("INCIDENT", 456, 145, sizeSmall, colNeon, engine.AlignLeft)
			drawWrappedText(r, copy.Incident, 456, 174, 430, 22, 15, colInk)
			drawBriefingRadio(r, 456, 286, 430, copy.IncidentSpeaker, copy.IncidentLine)
			r.Text("Story illustration · not the playable route", 456, 382, 12, colMuted, engine.AlignLeft)
		case 2:
			r.Text("PLAYABLE TERRAIN PROFILE", 58, 118, 13, colNeon, engine.AlignLeft)
			drawDailyMissionProfile(r, resolved, 58, 145, 844, 168)
			r.Text(dailyObjective(resolved), 58, 326, 16, colInk, engine.AlignLeft)
			r.Text(dailyTerrainCue(resolved), 58, 355, 13, colChipLt, engine.AlignLeft)
			r.Text(dailyRestrictions(d), 58, 393, 12, colMuted, engine.AlignLeft)
		}
		r.Text(fmt.Sprintf("%d / 3", a.Frame+1), 888, 425, sizeSmall, colMuted, engine.AlignRight)
	})
	advance := func() {
		if a.Frame < 2 {
			g.Load(SceneDailyBriefing, dailyBriefingArg{Mission: m, Frame: a.Frame + 1})
		} else {
			g.Load(SceneBuild, newDailySession(g.Host, m))
		}
	}
	buttonY := ScreenH - 76
	next := "Next"
	if a.Frame == 2 {
		next = "Build rover"
	}
	if portrait {
		back := responsiveBriefingButton(s, 70, ScreenH-80-2*76, next, func() { advance() }, textScale, true, IconNone)
		_ = back
		responsiveBriefingButton(s, 70, ScreenH-80-76, "Skip to rover bay", func() { g.Load(SceneBuild, newDailySession(g.Host, m)) }, textScale, false, IconNone)
		responsiveBriefingButton(s, 70, ScreenH-80, "Back to calendar", func() { g.Load(SceneDaily, dailyCalendarDate(m.Date)) }, textScale, false, IconBack)
		return s
	}
	b := AddButton(s, ScreenW-286, buttonY, 250, 56, next, advance)
	b.Primary = true
	AddButton(s, ScreenW-552, buttonY, 246, 56, "Skip to rover bay", func() { g.Load(SceneBuild, newDailySession(g.Host, m)) })
	back := AddButton(s, 24, buttonY, 240, 56, "Back to calendar", func() { g.Load(SceneDaily, dailyCalendarDate(m.Date)) })
	back.Icon = IconBack
	return s
}

func drawPortraitDailyBriefing(r engine.Renderer, frame int, m Mission, d LevelDef, resolved *Level, copy dailyBriefingCopy, k float64) {
	py := func(y float64) float64 { return y + 68 }
	panelY, panelH := 150.0, 710.0
	label := [3]string{"MISSION DISPATCH", "WHAT HAPPENED", "YOUR ROUTE & OBJECTIVE"}[frame]
	drawPanel(r, 28, panelY, 904, panelH, label)
	text := func(value string, x, y, size float64, c engine.Color, align engine.Align) {
		r.Text(value, x, y, size*k, c, align)
	}
	switch frame {
	case 0:
		drawBriefingArt(r, copy.DispatchArt, 64, py(135), 832, 220)
		text("MISSION", 66, py(385), sizeSmall, colNeon, engine.AlignLeft)
		drawWrappedText(r, m.Title, 66, py(410), 820, 32*k, 22*k, colInk)
		text("LOCATION", 66, py(466), sizeSmall, colNeon, engine.AlignLeft)
		drawWrappedText(r, copy.Location, 66, py(490), 820, 25*k, 16*k, colInk)
		drawPortraitBriefingRadio(r, 64, py(536), 832, 145, copy.DispatchSpeaker, copy.DispatchLine, k)
		text("Illustration · story setting", 66, py(708), 12, colMuted, engine.AlignLeft)
	case 1:
		drawBriefingArt(r, copy.IncidentArt, 64, py(135), 832, 220)
		text("INCIDENT", 66, py(385), sizeSmall, colNeon, engine.AlignLeft)
		drawWrappedText(r, copy.Incident, 66, py(410), 820, 32*k, 12*k, colInk)
		drawPortraitBriefingRadio(r, 64, py(538), 832, 145, copy.IncidentSpeaker, copy.IncidentLine, k)
		text("Story illustration · not the playable route", 66, py(708), 12, colMuted, engine.AlignLeft)
	case 2:
		text("PLAYABLE TERRAIN PROFILE", 58, py(128), 13, colNeon, engine.AlignLeft)
		drawDailyMissionProfile(r, resolved, 58, py(158), 844, 330)
		drawWrappedText(r, dailyObjective(resolved), 58, py(518), 844, 26*k, 10*k, colInk)
		drawWrappedText(r, dailyTerrainCueCompact(resolved), 58, py(630), 844, 24*k, 11*k, colChipLt)
		drawWrappedText(r, dailyRestrictions(d), 58, py(730), 844, 24*k, 11*k, colMuted)
	}
	text(fmt.Sprintf("%d / 3", frame+1), 888, py(755), sizeSmall, colMuted, engine.AlignRight)
}

func drawPortraitBriefingRadio(r engine.Renderer, x, y, w, h float64, speaker, line string, k float64) {
	r.Rect(x, y, w, h, colSpace.Alpha(235), true)
	outline(r, x, y, w, h, colNeon.Alpha(125))
	r.Text("RADIO · "+speaker, x+18, y+12, 12*k, colNeon, engine.AlignLeft)
	drawWrappedText(r, line, x+18, y+44, w-36, 20*k, 13*k, colInk)
}

func responsiveBriefingButton(s *engine.Scene, x, y float64, label string, onClick func(), k float64, primary bool, icon Icon) *Button {
	b := AddButton(s, x, y, 820, 64, label, onClick).Pin(0, 1)
	b.Icon, b.Primary = icon, primary
	b.Custom = func(b *Button, r engine.Renderer) {
		fill, line, ink := colTile.Alpha(235), colInk, colInk
		if b.Primary {
			fill, ink = colNeon, colTile
		}
		if b.Held {
			fill, ink = colInk, colTile
		}
		r.Rect(b.X, b.Y, b.W, b.H, fill, true)
		outline(r, b.X, b.Y, b.W, b.H, line)
		if b.Icon != IconNone {
			drawIcon(r, b.Icon, b.X+36, b.Y+b.H/2, 34, ink)
			r.Text(b.Label, b.X+72+(b.W-72)/2, b.Y+b.H/2-sizeBody*k/2-2, sizeBody*k, ink, engine.AlignCenter)
		} else {
			r.Text(b.Label, b.X+b.W/2, b.Y+b.H/2-sizeBody*k/2-2, sizeBody*k, ink, engine.AlignCenter)
		}
	}
	return b
}

func drawBriefingArt(r engine.Renderer, name string, x, y, w, h float64) {
	r.Rect(x, y, w, h, colSpace.Alpha(225), true)
	outline(r, x, y, w, h, colInk.Alpha(120))
	r.Sprite(name, x+4, y+4, w-8, h-8)
}

func drawBriefingRadio(r engine.Renderer, x, y, w float64, speaker, line string) {
	r.Rect(x, y, w, 74, colSpace.Alpha(235), true)
	outline(r, x, y, w, 74, colNeon.Alpha(125))
	r.Text("RADIO · "+speaker, x+12, y+8, 12, colNeon, engine.AlignLeft)
	drawWrappedText(r, line, x+12, y+32, w-24, 17, 13, colInk)
}

func drawWrappedText(r engine.Renderer, text string, x, y, maxW, step, size float64, c engine.Color) {
	words := strings.Fields(text)
	line := ""
	lineNo := 0
	maxChars := max(12, int(maxW/(size*0.62)))
	for _, word := range words {
		if line != "" && len(line)+1+len(word) > maxChars {
			r.Text(line, x, y+float64(lineNo)*step, size, c, engine.AlignLeft)
			lineNo++
			line = word
		} else if line == "" {
			line = word
		} else {
			line += " " + word
		}
	}
	if line != "" {
		r.Text(line, x, y+float64(lineNo)*step, size, c, engine.AlignLeft)
	}
}

func dailyObjective(l *Level) string {
	text := "WIN · Reach the finish."
	if l.StuntsRequired > 0 {
		text = fmt.Sprintf("WIN · Reach the finish and land %d stunt(s).", l.StuntsRequired)
	}
	if n := len(l.Samples); n > 0 {
		text += fmt.Sprintf(" GOAL STAR · Collect all %d samples.", n)
	}
	return text
}

func dailyTerrainCue(l *Level) string {
	switch {
	case len(l.Gaps) > 0:
		return fmt.Sprintf("TERRAIN CUE · %d marked gap(s); bridge from firm rim to rim.", len(l.Gaps))
	case l.StuntsRequired > 0 || len(l.Ramps) > 0:
		return fmt.Sprintf("TERRAIN CUE · %d marked ramp(s); land under control.", len(l.Ramps))
	case l.Traction < 1:
		return fmt.Sprintf("TERRAIN CUE · reduced grip (%.1fx); use steady throttle.", l.Traction)
	case len(l.Features) > 0:
		return fmt.Sprintf("TERRAIN CUE · marked %s feature; see its position on the profile.", strings.ToUpper(l.Features[0].Type))
	default:
		return fmt.Sprintf("TERRAIN CUE · %s terrain over %.0f m; samples are shown as stars.", strings.ToUpper(l.Biome), l.Length)
	}
}

func dailyTerrainCueCompact(l *Level) string {
	switch {
	case len(l.Gaps) > 0:
		return fmt.Sprintf("TERRAIN CUE · %d marked gaps; bridge rim to rim.", len(l.Gaps))
	case l.StuntsRequired > 0 || len(l.Ramps) > 0:
		return fmt.Sprintf("TERRAIN CUE · %d marked ramps; land under control.", len(l.Ramps))
	case l.Traction < 1:
		return fmt.Sprintf("TERRAIN CUE · %.1fx grip; use steady throttle.", l.Traction)
	case len(l.Features) > 0:
		return fmt.Sprintf("TERRAIN CUE · marked %s feature; see the profile.", strings.ToUpper(l.Features[0].Type))
	default:
		return fmt.Sprintf("TERRAIN CUE · %s, %.0f m; stars mark samples.", strings.ToUpper(l.Biome), l.Length)
	}
}

func dailyRestrictions(d LevelDef) string {
	rules := []string{fmt.Sprintf("%d build credits", d.Credits)}
	if len(d.Kit) > 0 {
		rules = append(rules, fmt.Sprintf("%d part types in kit", len(d.Kit)))
	}
	if d.MaxWidth > 0 {
		rules = append(rules, fmt.Sprintf("max width %d", d.MaxWidth))
	}
	if d.MaxParts > 0 {
		rules = append(rules, fmt.Sprintf("max %d parts", d.MaxParts))
	}
	if d.MaxMotor > 0 {
		rules = append(rules, fmt.Sprintf("max %d motor wheels", d.MaxMotor))
	}
	return "BUILD LIMITS · " + strings.Join(rules, " · ")
}

func drawDailyMissionProfile(r engine.Renderer, l *Level, x, y, w, h float64) {
	r.Rect(x, y, w, h, colSpace.Alpha(220), true)
	outline(r, x, y, w, h, colInk.Alpha(105))
	lo, hi := 0.0, 0.0
	first := true
	for i, height := range l.Terrain.H {
		wx := l.Terrain.X0 + float64(i)*l.Terrain.DX
		if wx < l.StartX || wx > l.GoalX || l.InGap(wx) {
			continue
		}
		if first {
			lo, hi, first = height, height, false
		} else {
			lo, hi = min(lo, height), max(hi, height)
		}
	}
	if first || hi-lo < 0.1 {
		lo, hi = -1, 1
	}
	px := func(wx float64) float64 { return x + (wx-l.StartX)/(l.GoalX-l.StartX)*w }
	py := func(height float64) float64 { return y + h - 18 - (height-lo)/(hi-lo)*(h-38) }
	for i := 0; i+1 < len(l.Terrain.H); i++ {
		wx := l.Terrain.X0 + float64(i)*l.Terrain.DX
		next := wx + l.Terrain.DX
		mid := (wx + next) / 2
		if wx < l.StartX || next > l.GoalX || l.InGap(mid) {
			continue
		}
		r.Line(engine.V(px(wx), py(l.Terrain.H[i])), engine.V(px(next), py(l.Terrain.H[i+1])), 3, Classes[l.TerrainClassAt(mid)].Color)
	}
	for i, gap := range l.Gaps {
		x0, x1 := max(l.StartX, gap[0]), min(l.GoalX, gap[1])
		if x1 <= x0 {
			continue
		}
		r.Rect(px(x0), y+8, px(x1)-px(x0), h-18, colSpace.Alpha(230), true)
		r.Line(engine.V(px(x0), y+6), engine.V(px(x0), y+h-8), 2, colWarn)
		r.Line(engine.V(px(x1), y+6), engine.V(px(x1), y+h-8), 2, colWarn)
		if i == 0 {
			r.Text("GAP", (px(x0)+px(x1))/2, y+10, 10, colWarn, engine.AlignCenter)
		}
	}
	for i, sm := range l.Samples {
		r.Circle(engine.V(px(sm.X), py(sm.Y)), 5, colStar, true)
		if i == 0 {
			r.Text("SAMPLES", px(sm.X), y+h-18, 9, colStar, engine.AlignCenter)
		}
	}
	for _, f := range l.Features {
		at := l.Length * f.At
		r.Line(engine.V(px(at), y+12), engine.V(px(at), y+h-14), 1, colNeon.Alpha(150))
		r.Circle(engine.V(px(at), y+14), 4, colNeon, true)
	}
	for _, ramp := range l.Ramps {
		at := ramp.At * l.Length
		r.Line(engine.V(px(at), y+8), engine.V(px(at), y+h-10), 2, colWarn)
		r.Text("RAMP", px(at), y+8, 9, colWarn, engine.AlignCenter)
	}
	start, finish := px(l.StartX), px(l.GoalX)
	r.Line(engine.V(start, y+6), engine.V(start, y+h-8), 2, colGood)
	r.Line(engine.V(finish, y+6), engine.V(finish, y+h-8), 2, colStar)
	r.Text("START", start+4, y+3, 9, colGood, engine.AlignLeft)
	r.Text("FINISH", finish-4, y+3, 9, colStar, engine.AlignRight)
}
