package game

import (
	"fmt"
	"strings"

	"github.com/signal-k/haphazard-martians/engine"
)

// DailyBriefingArg carries the stable calendar entry into the briefing.
type DailyBriefingArg struct{ Mission Mission }

func dailyRuleText(m Mission) string {
	d := m.Level
	if BodyOf(d).Key == "venus" {
		return fmt.Sprintf("Rule: Venus's %.1f m/s² gravity is over twice Mars's. Keep jumps low and landings controlled.", BodyOf(d).Gravity)
	}
	if d.StuntsRequired > 0 {
		return fmt.Sprintf("Rule: land %d stunts before the finish.", d.StuntsRequired)
	}
	for _, f := range d.Features {
		switch f.Type {
		case "quicksand":
			return "Hazard: quicksand slows and grips anything that touches it. Keep powered wheels moving."
		case "crater":
			return "Terrain: shallow crater bowls interrupt the route; carry enough speed to climb out."
		case "bank":
			return "Terrain: banked berms lead into launch ramps. Keep the rover balanced on landing."
		case "dune":
			return "Terrain: soft dunes roll across the route; preserve momentum over each crest."
		}
	}
	if len(d.Ramps) > 0 {
		return "Terrain: launch ramps create jumps; keep the rover balanced for landing."
	}
	if d.Gravity > 0 {
		return fmt.Sprintf("Rule: surface gravity is %.1f m/s², stronger than Mars; short hops and controlled landings matter.", d.Gravity)
	}
	return "Rule: reach the finish with a rover that can handle the local terrain."
}

func dailyBriefingScene(g *engine.Game, arg any) *engine.Scene {
	a, ok := arg.(DailyBriefingArg)
	if !ok || a.Mission.Level.ID == 0 {
		m, _ := DailyMissionFor(Today())
		a.Mission = m
	}
	m := a.Mission
	s := newScene()
	addBackdrop(s)
	AddDrawAt(s, 9, 0, -1, func(_ engine.Camera, r engine.Renderer) {
		r.Text("DAILY MISSION BRIEFING", 28, 13, sizeTitle, colInk, engine.AlignLeft)
		r.Text(fmt.Sprintf("%s · %s", m.Date, m.Title), 28, 51, sizeBody, colMuted, engine.AlignLeft)
	})
	AddDraw(s, 2, func(_ engine.Camera, r engine.Renderer) {
		d := m.Level
		world := BodyOf(d)
		drawPanel(r, 28, 112, 424, 318, "Field report")
		r.Text(clip(d.Name, 32), 52, 145, 22, colInk, engine.AlignLeft)
		r.Text("Location · "+world.Name, 52, 183, sizeBody, colNeon, engine.AlignLeft)
		blurb := strings.TrimSpace(m.Story)
		if blurb == "" {
			blurb = d.Blurb
		}
		for i, line := range wrapText(blurb, sizeBody, 360) {
			r.Text(line, 52, 218+float64(i)*23, sizeBody, colMuted, engine.AlignLeft)
		}
		drawPanel(r, 476, 112, 456, 318, "Mission plan")
		r.Text("Objective", 500, 149, sizeSmall, colNeon, engine.AlignLeft)
		r.Text("Survey the route and reach the finish.", 500, 176, sizeBody, colInk, engine.AlignLeft)
		r.Text("Location", 500, 220, sizeSmall, colNeon, engine.AlignLeft)
		r.Text(fmt.Sprintf("%s · %s terrain", world.Name, strings.ToUpper(d.Biome[:1])+d.Biome[1:]), 500, 247, sizeBody, colInk, engine.AlignLeft)
		r.Text("Rule / hazard", 500, 291, sizeSmall, colNeon, engine.AlignLeft)
		for i, line := range wrapText(dailyRuleText(m), sizeBody, 400) {
			r.Text(line, 500, 318+float64(i)*23, sizeBody, colInk, engine.AlignLeft)
		}
		r.Text(fmt.Sprintf("One mission for %s · no follow-on stage", m.Date), 500, 394, sizeSmall, colMuted, engine.AlignLeft)
	})
	addBack(s, func() { g.Load(SceneDaily, nil) })
	start := AddButton(s, ScreenW-284, 470, 260, 60, "Start Mission", func() {
		session := NewSessionFor(g.Host, BuildLevel(m.Level))
		session.DailyDate = m.Date
		g.Load(SceneBuild, session)
	})
	start.Primary, start.Icon = true, IconRight
	return s
}
