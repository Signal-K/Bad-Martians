package game

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/signal-k/haphazard-martians/engine"
)

// RoverCard stores the exact build, not an account identity or device location.
// The thumbnail is rendered from Design so there is no lossy image or sync bloat.
type RoverCard struct {
	Version int     `json:"version"`
	Date    string  `json:"date"`
	SavedOn string  `json:"saved_on,omitempty"`
	Name    string  `json:"name"`
	Mission string  `json:"mission"`
	Body    string  `json:"body"`
	Design  Design  `json:"design"`
	Score   int     `json:"score"`
	Stars   int     `json:"stars"`
	Time    float64 `json:"time"`
}

func (ra *ResultArg) card() RoverCard {
	ses := ra.Session
	name := ses.Name
	if name == "" {
		name = ra.roverName()
	}
	c := RoverCard{Version: 1, Date: ses.DailyDate, SavedOn: Today(), Name: name, Mission: ses.Level.Name, Body: BodyOf(ses.Level.LevelDef).Name,
		Design: Design{Cells: append([]Cell(nil), ses.Design.Cells...)}, Score: ra.Score.Total(), Stars: StarCount(ra.objectiveBits()), Time: ra.Time}
	if m, ok := DailyMissionFor(c.Date); ok {
		c.Mission = m.Title
	}
	return c
}

func cardKey(c RoverCard) string {
	cells := append([]Cell(nil), c.Design.Cells...)
	sort.Slice(cells, func(i, j int) bool {
		if cells[i].Y != cells[j].Y {
			return cells[i].Y < cells[j].Y
		}
		return cells[i].X < cells[j].X
	})
	b, _ := json.Marshal(struct {
		Date, Name string
		Cells      []Cell
	}{c.Date, c.Name, cells})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func (p *Progress) AddRoverCard(c RoverCard) {
	if c.Version != 1 || !validDailyDesign(c.Design) {
		return
	}
	if p.Scrapbook == nil {
		p.Scrapbook = map[string]RoverCard{}
	}
	c.Design = Design{Cells: append([]Cell(nil), c.Design.Cells...)}
	k := cardKey(c)
	if _, found := p.Scrapbook[k]; !found {
		p.Scrapbook[k] = c
	}
}

func scrapbookCards(p *Progress) []RoverCard {
	cards := map[string]RoverCard{}
	if p.TrainingCount(true) == TrainingFlatCount {
		c := RoverCard{Version: 1, Name: "Certified grip rover", Mission: "Rover driving school", Body: "Mars", Design: gripTrainingDesign()}
		cards[cardKey(c)] = c
	}
	for _, c := range p.Scrapbook {
		if c.Version == 1 && validDailyDesign(c.Design) {
			cards[cardKey(c)] = c
		}
	}
	// Old saved blueprints remain visible, with unknown result metadata.
	for date, r := range p.DailyRovers {
		if r.Version != 1 || !validDailyDesign(r.Design) {
			continue
		}
		c := RoverCard{Version: 1, Date: date, Name: r.Name, Design: r.Design}
		if m, ok := DailyMissionFor(date); ok {
			c.Mission = m.Title
			c.Body = BodyOf(m.Level).Name
		}
		k := cardKey(c)
		if _, found := cards[k]; !found {
			cards[k] = c
		}
	}
	out := make([]RoverCard, 0, len(cards))
	for _, c := range cards {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date > out[j].Date
		}
		return cardKey(out[i]) < cardKey(out[j])
	})
	return out
}
func shareRoverCard(h engine.Host, c RoverCard) {
	if !validDailyDesign(c.Design) {
		return
	}
	b, err := json.Marshal(c)
	if err == nil {
		h.Emit("rover_postcard", b)
	}
}
func presetProblems(s *Session, c RoverCard) []string {
	if !validDailyDesign(c.Design) {
		return []string{"Invalid saved blueprint"}
	}
	// Loading a preset is editing, not launching. Missing or unnecessary
	// mission cargo can be changed in the bay, without mutating the saved card.
	return c.Design.Validate(int(^uint(0) >> 1))
}
func applyRoverPreset(s *Session, c RoverCard) bool {
	if len(presetProblems(s, c)) > 0 {
		return false
	}
	s.Design = Design{Cells: append([]Cell(nil), c.Design.Cells...)}
	s.Name = c.Name
	return true
}

func drawRoverMini(r engine.Renderer, d Design, x, y, w, h float64) {
	if len(d.Cells) == 0 {
		return
	}
	loX, hiX, loY, hiY := GridW, 0, GridH, 0
	for _, c := range d.Cells {
		loX = min(loX, c.X)
		hiX = max(hiX, c.X)
		loY = min(loY, c.Y)
		hiY = max(hiY, c.Y)
	}
	z := min(w/float64(hiX-loX+2), h/float64(hiY-loY+2))
	pt := func(c Cell) engine.Vec2 {
		return engine.V(x+w/2+(float64(c.X)-float64(loX+hiX)/2)*z, y+h/2-(float64(c.Y)-float64(loY+hiY)/2)*z)
	}
	for _, c := range d.Cells {
		for _, o := range [][2]int{{1, 0}, {0, 1}, {1, 1}, {-1, 1}} {
			if k, ok := d.At(c.X+o[0], c.Y+o[1]); ok {
				drawBeam(r, pt(c), pt(Cell{c.X + o[0], c.Y + o[1], k}), z)
			}
		}
	}
	for _, c := range d.Cells {
		drawPart(r, c.K, pt(c), z, 0)
	}
}
func scrapbookScene(g *engine.Game, arg any) *engine.Scene {
	s := newScene()
	addBackdrop(s)
	m, ok := arg.(Mission)
	available := ok && m.Date != "" && m.Date <= Today()
	var target *Session
	if available {
		target = newDailySession(g.Host, m)
	}
	cards := scrapbookCards(LoadProgress(g.Host))
	addTitle(s, "ROVER SCRAPBOOK", "Your saved rover builds")
	i := 0
	addBack(s, func() {
		if available {
			g.Load(SceneDaily, dailyCalendarDate(m.Date))
		} else {
			g.Load(SceneDaily, nil)
		}
	})
	if len(cards) == 0 {
		AddDraw(s, 2, func(_ engine.Camera, r engine.Renderer) {
			r.Text("Save a rover after a daily mission to start your scrapbook.", 480, 240, sizeBody, colMuted, engine.AlignCenter)
		})
		return s
	}
	AddDraw(s, 2, func(_ engine.Camera, r engine.Renderer) {
		c := cards[i]
		drawPanel(r, 138, 98, 330, 344, "")
		r.Rect(154, 140, 298, 188, colSpace, true)
		drawRoverMini(r, c.Design, 162, 148, 282, 172)
		r.Text(clip(c.Name, 23), 156, 110, 22, colInk, engine.AlignLeft)
		r.Text(clip(c.Mission, 28), 156, 346, sizeBody, colInk, engine.AlignLeft)
		r.Text(c.Body+" · "+c.Date, 156, 380, sizeSmall, colMuted, engine.AlignLeft)
		r.Text(fmt.Sprintf("%d parts", len(c.Design.Cells)), 156, 410, sizeSmall, colNeon, engine.AlignLeft)
		r.Text(fmt.Sprintf("%d / %d", i+1, len(cards)), 292, 480, sizeSmall, colInk, engine.AlignCenter)
		drawPanel(r, 492, 98, 424, 344, "Preset")
		if !available {
			r.Text("Choose an open daily mission first.", 516, 159, sizeBody, colMuted, engine.AlignLeft)
			return
		}
		r.Text(clip(m.Title, 30), 516, 158, 24, colInk, engine.AlignLeft)
		errs := presetProblems(target, c)
		if len(errs) == 0 {
			payload := PayloadProblems(target.Level, c.Design)
			if len(payload) > 0 {
				r.Text("Edit cargo in the bay before launch.", 516, 205, sizeSmall, colWarn, engine.AlignLeft)
				r.Text(clip(payload[0], 46), 516, 236, 13, colMuted, engine.AlignLeft)
			} else {
				r.Text("This build fits the selected mission.", 516, 205, sizeSmall, colGood, engine.AlignLeft)
			}
		} else {
			r.Text("This build does not fit:", 516, 205, sizeSmall, colWarn, engine.AlignLeft)
			for j, e := range errs {
				if j == 4 {
					break
				}
				r.Text(clip(e, 46), 516, 236+float64(j)*24, 13, colMuted, engine.AlignLeft)
			}
		}
	})
	AddButton(s, 142, 470, 54, 60, "‹", func() { i = (i + len(cards) - 1) % len(cards) })
	AddButton(s, 390, 470, 54, 60, "›", func() { i = (i + 1) % len(cards) })
	AddButton(s, 502, 370, 192, 52, "Share postcard", func() { shareRoverCard(g.Host, cards[i]) })
	use := AddButton(s, 708, 370, 196, 52, "Use preset", func() {
		if target != nil && applyRoverPreset(target, cards[i]) {
			g.Load(SceneBuild, target)
		}
	})
	use.Primary = true
	s.OnUpdate = func(float64) { use.Disabled = target == nil || len(presetProblems(target, cards[i])) > 0 }
	use.Disabled = target == nil || len(presetProblems(target, cards[i])) > 0
	return s
}
