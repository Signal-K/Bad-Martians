package game

import (
	"encoding/json"
	"fmt"
	"github.com/signal-k/haphazard-martians/engine"
	"math"
)

// One course, five fixed builds. IDs and designs are immutable replay contracts.
const TrainingRunVersion = 4
const TrainingFirstID = 821
const TrainingFlatCount = 5

type TrainingTrial struct {
	Title, Teach, Use string
	Design            Design
	Level             LevelDef
}

func trainingLevel(id int, title string, ice bool) LevelDef {
	l := LevelDef{ID: id, Name: title, Blurb: "Rover driving school", Biome: "plains", Length: 55, Seed: 2601, Credits: 40, Par: 120, Traction: 1}
	l.Mix[Soil] = 1
	if ice {
		l.Traction = .35
		l.Hill = .25
		l.Features = []TerrainFeature{{Type: "bank", At: .55, Width: 12, Height: 1.2}}
	}
	return l
}
func replaceTrainingPart(k Kind) Design { d := StarterDesign(); d.Set(0, 0, k); return d }
func gripTrainingDesign() Design        { d := StarterDesign(); d.Set(3, 0, KGripMotor); return d }

var TrainingTrials = []TrainingTrial{
	{"One motor", "One driven wheel pushes; the other rolls freely. Fewer motors cost less.", "Try on firm, gentle terrain.", StarterDesign(), trainingLevel(821, "One motor", false)},
	{"Two motors", "Both wheels drive. Extra motor torque costs credits and adds mass.", "Try when a single motor struggles to pull the rover.", replaceTrainingPart(KMotor), trainingLevel(822, "Two motors", false)},
	{"Grip motor", "A grip motor adds traction at contact, but weighs and costs more.", "Try on low-friction courses.", gripTrainingDesign(), trainingLevel(823, "Grip motor", false)},
	{"Wide chassis", "A long straight row can fold at its joints. A second row makes rigid triangles.", "Try across uneven terrain or gaps.", design(Cell{0, 0, KWheel}, Cell{1, 0, KFrame}, Cell{2, 0, KFrame}, Cell{3, 0, KFrame}, Cell{4, 0, KMotor}, Cell{1, 1, KFrame}, Cell{2, 1, KMast}, Cell{3, 1, KFrame}), trainingLevel(824, "Wide chassis", false)},
	{"High mast", "Extra height raises the mast and adds mass high above the wheels.", "Try when high samples matter; be careful with tipping.", design(Cell{0, 0, KWheel}, Cell{1, 0, KFrame}, Cell{2, 0, KFrame}, Cell{3, 0, KMotor}, Cell{1, 1, KFrame}, Cell{2, 1, KFrame}, Cell{2, 2, KFrame}, Cell{2, 3, KMast}), trainingLevel(825, "High mast", false)},
	{"Low-grip slope", "Now take the grip motor onto a slippery bank. Ease off and regain momentum if wheels slip.", "Compare this run to your flat grip-motor run.", gripTrainingDesign(), trainingLevel(826, "Low-grip slope", true)},
}

func TrainingTrialFor(id int) *TrainingTrial {
	if id < TrainingFirstID || id >= TrainingFirstID+len(TrainingTrials) {
		return nil
	}
	return &TrainingTrials[id-TrainingFirstID]
}
func TrainingSession(id int) *Session {
	t := TrainingTrialFor(id)
	s := NewSession(BuildLevel(t.Level))
	s.Design = Design{Cells: append([]Cell(nil), t.Design.Cells...)}
	s.Name = t.Title
	return s
}

type TrainingStats struct {
	Best     float64 `json:"best"`
	TopSpeed float64 `json:"top_speed,omitempty"`
}

func (p *Progress) TrainingCount(verified bool) int {
	n := 0
	for id := TrainingFirstID; id < TrainingFirstID+TrainingFlatCount; id++ {
		if verified {
			if p.TrainingVerified[id] {
				n++
			}
		} else if p.TrainingTrials[id].Best > 0 || p.TrainingVerified[id] {
			n++
		}
	}
	return n
}
func (p *Progress) RecordTraining(id int, seconds, speed float64) {
	if TrainingTrialFor(id) == nil || seconds <= 0 {
		return
	}
	if p.TrainingTrials == nil {
		p.TrainingTrials = map[int]TrainingStats{}
	}
	prev := p.TrainingTrials[id]
	if prev.Best == 0 || seconds < prev.Best {
		prev.Best = seconds
	}
	prev.TopSpeed = max(prev.TopSpeed, speed)
	p.TrainingTrials[id] = prev
}
func drawTrainingRover(r engine.Renderer, d Design, cx, base, z float64) {
	w := 0
	for _, c := range d.Cells {
		w = max(w, c.X+1)
	}
	at := func(x, y int) engine.Vec2 {
		return engine.V(cx-float64(w)*z/2+(float64(x)+.5)*z, base-(float64(y)+.5)*z)
	}
	for _, c := range d.Cells {
		for _, o := range [][2]int{{1, 0}, {0, 1}, {1, 1}, {-1, 1}} {
			if _, ok := d.At(c.X+o[0], c.Y+o[1]); ok {
				drawBeam(r, at(c.X, c.Y), at(c.X+o[0], c.Y+o[1]), z)
			}
		}
	}
	for _, c := range d.Cells {
		drawPart(r, c.K, at(c.X, c.Y), z, 0)
	}
}
func trainingScene(g *engine.Game, arg any) *engine.Scene {
	selected := TrainingFirstID
	if id, ok := arg.(int); ok && TrainingTrialFor(id) != nil {
		selected = id
	}
	p := LoadProgress(g.Host)
	t := TrainingTrialFor(selected)
	s := newScene()
	addBackdrop(s)
	addTitle(s, "Rover driving school", "Five builds · same flat course · hold right, release to brake")
	addBack(s, func() { g.Load(SceneMap, nil) })
	AddDraw(s, 2, func(_ engine.Camera, r engine.Renderer) {
		p = LoadProgress(g.Host)
		r.Text(fmt.Sprintf("Flat trials %d/5", p.TrainingCount(false)), 930, 68, sizeSmall, colGood, engine.AlignRight)
		drawPanel(r, 480, 112, 452, 322, "")
		r.Text(t.Title, 706, 128, sizeTitle, colInk, engine.AlignCenter)
		drawTrainingRover(r, t.Design, 706, 265, 29)
		if st := p.TrainingTrials[selected]; st.Best > 0 {
			r.Text(fmt.Sprintf("Your best %.1fs · peak %.1f m/s", st.Best, st.TopSpeed), 706, 276, sizeSmall, colGood, engine.AlignCenter)
		}
		r.Text(fmt.Sprintf("%d credits · %d parts", t.Design.Cost(), len(t.Design.Cells)), 706, 297, sizeSmall, colMuted, engine.AlignCenter)
		y := 314.0
		for _, line := range wrapText(t.Teach, sizeBody, 414) {
			r.Text(line, 498, y, sizeBody, colInk, engine.AlignLeft)
			y += 23
		}
		for _, line := range wrapText(t.Use, sizeSmall, 414) {
			r.Text(line, 498, y+6, sizeSmall, colNeon, engine.AlignLeft)
			y += 20
		}
		reward := "Finish five flat trials for a certified grip rover preset."
		if p.TrainingCount(false) == 5 {
			reward = "All five complete. Sign in and sync to verify your reward."
		}
		if p.TrainingCount(true) == 5 {
			reward = "Driving school certified · Grip rover in your scrapbook."
		}
		r.Text(reward, 24, 504, sizeSmall, colGood, engine.AlignLeft)
	})
	for i, tr := range TrainingTrials {
		id := tr.Level.ID
		y := 112 + float64(i)*56
		st := p.TrainingTrials[id]
		label := tr.Title
		if st.Best > 0 {
			label += fmt.Sprintf(" · %.1fs", st.Best)
		} else if p.TrainingVerified[id] {
			label += " · complete"
		}
		b := AddButton(s, 24, y, 434, 48, label, func() { g.Load(SceneTraining, id) })
		b.Primary = id == selected
	}
	b := AddButton(s, 688, 451, 244, 56, "Drive this rover", func() { g.Load(SceneRun, TrainingSession(selected)) })
	b.Primary = true
	b.Icon = IconRight
	return s
}
func trainingResult(g *engine.Game, ra *ResultArg) *engine.Scene {
	ses := ra.Session
	id := ses.Level.ID
	t := TrainingTrialFor(id)
	won := ra.Outcome == Won
	if !ra.Recorded {
		ra.Recorded = true
		if won {
			p := LoadProgress(g.Host)
			p.RecordTraining(id, ra.Time, ra.TopSpeed)
			p.Save(g.Host)
			cells := make([]map[string]any, 0, len(ses.Design.Cells))
			for _, c := range ses.Design.Cells {
				cells = append(cells, map[string]any{"x": c.X, "y": c.Y, "k": string(c.K)})
			}
			bits := ra.objectiveBits()
			payload, _ := json.Marshal(map[string]any{"level": id, "won": true, "stars": StarCount(bits), "objectives": bits, "rules_version": TrainingRunVersion, "time": math.Round(ra.Time*10) / 10, "samples": ra.Samples, "score": ra.Score.Total(), "cost": ses.Design.Cost(), "design": cells, "inputs": ra.Inputs})
			g.Host.Emit("run", payload)
		}
	}
	s := newScene()
	addBackdrop(s)
	title := "Try again"
	if won {
		title = "Trial complete"
	}
	addTitle(s, title, t.Title)
	addBack(s, func() { g.Load(SceneTraining, id) })
	AddDraw(s, 2, func(_ engine.Camera, r engine.Renderer) {
		drawPanel(r, 28, 110, 904, 324, "")
		drawTrainingRover(r, ses.Design, 480, 285, 38)
		r.Text(fmt.Sprintf("%.1fs · peak speed %.1f m/s", ra.Time, ra.TopSpeed), 480, 294, sizeTitle, colInk, engine.AlignCenter)
		msg := t.Teach
		if !won {
			msg = "No penalty. " + ra.Cause.What
		}
		for i, line := range wrapText(msg, sizeBody, 840) {
			r.Text(line, 56, 350+float64(i)*24, sizeBody, colInk, engine.AlignLeft)
		}
		r.Text(t.Use, 56, 410, sizeSmall, colNeon, engine.AlignLeft)
	})
	AddButton(s, 28, 464, 250, 56, "Compare builds", func() { g.Load(SceneTraining, id) })
	AddButton(s, 355, 464, 250, 56, "Drive again", func() { g.Load(SceneRun, TrainingSession(id)) })
	next := id + 1
	if TrainingTrialFor(next) == nil {
		next = TrainingFirstID
	}
	b := AddButton(s, 682, 464, 250, 56, "Next trial", func() { g.Load(SceneTraining, next) })
	b.Primary = won
	b.Disabled = !won
	return s
}
