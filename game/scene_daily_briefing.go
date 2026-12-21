package game

import (
	"fmt"
	"strings"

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
	frames := [3]string{m.Title, m.Story, dailyObjective(m.Level)}
	labels := [3]string{"MISSION", "WHAT HAPPENED", "YOUR OBJECTIVE"}
	AddDraw(s, 2, func(_ engine.Camera, r engine.Renderer) {
		r.Text("DAILY MISSION BRIEFING", 28, 18, sizeTitle, colInk, engine.AlignLeft)
		r.Text(m.Date, 932, 18, sizeSmall, colNeon, engine.AlignRight)
		drawPanel(r, 90, 88, 780, 330, labels[a.Frame])
		wrap := func(text string, maxChars int) []string {
			words := strings.Fields(text)
			var out []string
			line := ""
			for _, word := range words {
				if line != "" && len(line)+1+len(word) > maxChars {
					out = append(out, line)
					line = word
				} else if line == "" {
					line = word
				} else {
					line += " " + word
				}
			}
			if line != "" {
				out = append(out, line)
			}
			return out
		}
		r.Text("SITE · "+m.Level.Name, 126, 132, sizeSmall, colNeon, engine.AlignLeft)
		for i, line := range wrap(frames[a.Frame], 61) {
			r.Text(line, 126, 166+float64(i)*27, sizeBody, colInk, engine.AlignLeft)
		}
		if a.Frame == 2 {
			drawDailyMissionProfile(r, m.Level)
			l := BuildLevel(m.Level)
			r.Rect(126, 366, 690, 32, colPanel2, true)
			stats := fmt.Sprintf("COURSE  %.0f m     SAMPLES  %d", m.Level.Length, len(l.Samples))
			if m.Level.Par > 0 {
				stats += fmt.Sprintf("     PAR  %.0f s · optional time bonus", m.Level.Par)
			}
			r.Text(stats, 140, 374, sizeSmall, colInk, engine.AlignLeft)
		}
		r.Text(fmt.Sprintf("%d / 3", a.Frame+1), 840, 385, sizeSmall, colMuted, engine.AlignRight)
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
	return fmt.Sprintf("Build a rover for the %s terrain. Collect %d samples and reach the finish.", d.Biome, n)
}
