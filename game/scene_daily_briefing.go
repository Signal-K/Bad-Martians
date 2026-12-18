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
		drawPanel(r, 90, 88, 780, 330, labels[a.Frame])
		r.Text(m.Date, 112, 124, sizeSmall, colNeon, engine.AlignLeft)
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
		for i, line := range wrap(frames[a.Frame], 61) {
			r.Text(line, 126, 174+float64(i)*27, sizeBody, colInk, engine.AlignLeft)
		}
		if a.Frame == 2 {
			drawDailyMissionProfile(r, m.Level)
		}
		if a.Frame == 1 {
			r.Text("Mission control:", 126, 286, sizeSmall, colNeon, engine.AlignLeft)
			r.Text("“We’ve marked the route. Bring the rover through safely.”", 126, 312, sizeSmall, colMuted, engine.AlignLeft)
		}
		r.Text(fmt.Sprintf("%d / 3", a.Frame+1), 840, 385, sizeSmall, colMuted, engine.AlignRight)
	})
	advance := func() {
		if a.Frame < 2 {
			g.Load(SceneDailyBriefing, dailyBriefingArg{Mission: m, Frame: a.Frame + 1})
		} else {
			g.Load(SceneBuild, newDailySession(g.Host, m))
		}
	}
	next := "Next"
	if a.Frame == 2 {
		next = "Build rover"
	}
	b := AddButton(s, 650, 454, 240, 58, next, advance)
	b.Primary = true
	AddButton(s, 390, 454, 220, 58, "Skip briefing", func() { g.Load(SceneBuild, newDailySession(g.Host, m)) })
	addBack(s, func() { g.Load(SceneDaily, dailyCalendarDate(m.Date)) })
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
	goal := "Reach the finish"
	n := len(d.SamplePoints)
	if n == 0 {
		n = 3
	}
	if n > 0 {
		goal = fmt.Sprintf("Collect %d samples and reach the finish", n)
	}
	return fmt.Sprintf("Build a rover for the %s terrain. %s Course: %.0f metres; finish under par (%.0f seconds) for a bonus.", d.Biome, goal, d.Length, d.Par)
}
