package game

import (
	"fmt"

	"github.com/signal-k/haphazard-martians/engine"
)

type dailyBriefingArg struct {
	Mission Mission
	Frame   int
	Draft   *Session // set when rereading the briefing from an in-progress build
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
	m := a.Mission
	s := newScene()
	addBackdrop(s)
	labels := [3]string{"MISSION", "WHAT HAPPENED", "YOUR OBJECTIVE"}
	level := BuildLevel(m.Level)
	AddDraw(s, 2, func(_ engine.Camera, r engine.Renderer) {
		r.Text("DAILY MISSION BRIEFING", 28, 18, sizeTitle, colInk, engine.AlignLeft)
		r.Text(m.Date, 932, 18, 20, colNeon, engine.AlignRight)
		drawPanel(r, 42, 90, 876, 334, labels[a.Frame])
		r.Text(fmt.Sprintf("%d / 3", a.Frame+1), 874, 375, 20, colMuted, engine.AlignRight)
		if a.Frame < 2 {
			drawDailyArt(r, m, a.Frame, 68, 127, 1.12)
			r.Text(m.Title, 493, 129, 26, colInk, engine.AlignLeft)
			caption := m.Level.Blurb
			if a.Frame == 1 {
				caption = m.Story
			}
			for i, t := range wrapText(caption, 20, 391) {
				r.Text(t, 493, 180+float64(i)*26, 20, colInk, engine.AlignLeft)
			}
			r.Text(fmt.Sprintf("%s  /  %.0f m", m.Level.Biome, m.Level.Length), 70, 376, 19, colNeon, engine.AlignLeft)
		} else {
			drawDailyArt(r, m, 2, 68, 114, .55)
			for i, t := range wrapText(dailyObjective(m.Level), 20, 560) {
				r.Text(t, 290, 117+float64(i)*25, 20, colInk, engine.AlignLeft)
			}
			drawDailyMissionProfile(r, m.Level)
			stats := fmt.Sprintf("COURSE  %.0f m     SAMPLES  %d", m.Level.Length, len(level.Samples))
			if m.Level.Par > 0 {
				stats += fmt.Sprintf("     PAR  %.0f s · optional time bonus", m.Level.Par)
			}
			r.Text(stats, 76, 379, 17, colInk, engine.AlignLeft)
		}
	})
	advance := func() {
		if a.Frame < 2 {
			g.Load(SceneDailyBriefing, dailyBriefingArg{Mission: m, Frame: a.Frame + 1, Draft: a.Draft})
		} else {
			draft := a.Draft
			if draft == nil {
				draft = newDailySession(g.Host, m)
			}
			g.Load(SceneBuild, draft)
		}
	}
	next := "Next"
	if a.Frame == 2 {
		next = "Build rover"
	}
	b := AddButton(s, 650, 454, 240, 58, next, advance)
	b.Primary = true
	backLabel := "Back"
	if a.Frame == 0 && a.Draft != nil {
		backLabel = "Return to build"
	}
	AddButton(s, 390, 454, 220, 58, backLabel, func() {
		if a.Frame > 0 {
			g.Load(SceneDailyBriefing, dailyBriefingArg{Mission: m, Frame: a.Frame - 1, Draft: a.Draft})
		} else if a.Draft != nil {
			g.Load(SceneBuild, a.Draft)
		} else {
			g.Load(SceneDaily, dailyCalendarDate(m.Date))
		}
	})
	return s
}

// drawDailyMissionProfile uses the resolved, playable level terrain and markers.
// Its silhouette is sampled from BuildLevel rather than illustrative stock art.
func drawDailyMissionProfile(r engine.Renderer, def LevelDef) {
	l := BuildLevel(def)
	const x, y, w, h = 126.0, 258.0, 690.0, 94.0
	lo, hi := l.Terrain.H[0], l.Terrain.H[0]
	for _, v := range l.Terrain.H {
		if v < lo {
			lo = v
		}
		if v > hi {
			hi = v
		}
	}
	if hi-lo < 1 {
		hi = lo + 1
	}
	px := func(wx float64) float64 { return x + wx/def.Length*w }
	py := func(wh float64) float64 { return y + h - 12 - (wh-lo)/(hi-lo)*(h-24) }
	pts := []engine.Vec2{engine.V(x, y+h)}
	for i, v := range l.Terrain.H {
		wx := l.Terrain.X0 + float64(i)*l.Terrain.DX
		if wx >= 0 && wx <= def.Length {
			pts = append(pts, engine.V(px(wx), py(v)))
		}
	}
	pts = append(pts, engine.V(x+w, y+h))
	r.Poly(pts, colNeon.Alpha(115))
	for _, sample := range l.Samples {
		r.Circle(engine.V(px(sample.X), py(sample.Y)), 4, colStar, true)
	}
	goalX := px(l.GoalX)
	r.Line(engine.V(goalX, y+2), engine.V(goalX, y+h), 2, colGood)
	r.Line(engine.V(x, y+h), engine.V(x+w, y+h), 1, colMuted)
	r.Text("START", x, y+h+3, 10, colMuted, engine.AlignLeft)
	r.Text(fmt.Sprintf("FINISH · %.0f m", def.Length), x+w, y+h+3, 10, colGood, engine.AlignRight)
}

func dailyObjective(d LevelDef) string {
	n := len(BuildLevel(d).Samples)
	if d.ID == 131 {
		return fmt.Sprintf("Mount a flag payload above a frame. Drive to the summit marker, tap Plant flag, then reach the finish. Collect %d samples for the survey star.", n)
	}
	goal := fmt.Sprintf("Reach the finish. Collect %d samples for the survey star.", n)
	if d.StuntsRequired > 0 {
		return fmt.Sprintf("Reach the finish with %d stunts. Collect %d samples.", d.StuntsRequired, n)
	}

	return goal
}
