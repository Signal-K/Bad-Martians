package game

import (
	"fmt"
	"math"
	"sort"

	"github.com/signal-k/haphazard-martians/engine"
	"github.com/signal-k/haphazard-martians/physics"
)

type Kind string

const (
	KFrame       Kind = "frame"
	KWheel       Kind = "wheel"
	KMotor       Kind = "motor"
	KGripMotor   Kind = "grip_motor"
	KFlagPayload Kind = "flag_payload"
	KMast        Kind = "mast" // the Navcam mast: every rover must carry exactly one
)

type PartDef struct {
	Kind   Kind
	Name   string
	Cost   int
	Radius float64
	Mass   float64
	Grip   float64 // body friction factor: how well the part holds the ground
	Wheel  bool
	Motor  bool
	Color  engine.Color
	// Does is the part's job in a few words, printed on its bay tile.
	Does string
	// Guide is two short lines for the parts guide; the first one also shows
	// in the bay's status line when the part is picked.
	Guide [2]string
}

var Parts = []PartDef{
	{Kind: KFrame, Name: "Frame", Cost: 1, Radius: 0.3, Mass: 1.0, Grip: 0.4, Color: engine.RGB(214, 214, 220), Does: "Joins parts",
		Guide: [2]string{"Light. It joins the other parts into one rover.", "It slides instead of rolling, so keep it off the ground."}},
	{Kind: KWheel, Name: "Free wheel", Cost: 2, Radius: 0.5, Mass: 1.0, Grip: 1.0, Wheel: true, Color: engine.RGB(60, 60, 70), Does: "Rolls, no power",
		Guide: [2]string{"Rolls over the ground but cannot push the rover.", "Carries weight and stops the frame dragging."}},
	{Kind: KMotor, Name: "Motor wheel", Cost: 4, Radius: 0.5, Mass: 1.4, Grip: 1.0, Wheel: true, Motor: true, Color: engine.RGB(236, 120, 60), Does: "Powered: drives",
		Guide: [2]string{"A powered wheel that pushes the rover forward.", "Every rover needs a motor. More motors climb steeper hills."}},
	{Kind: KMast, Name: "Navcam mast", Cost: 2, Radius: 0.3, Mass: 1.5, Grip: 0.4, Color: engine.RGB(90, 170, 230), Does: "Camera, need 1",
		Guide: [2]string{"The camera that reads the terrain. Every rover needs one.", "Stand it on top, where it will not scrape the ground."}},
	{Kind: KGripMotor, Name: "Grip motor", Cost: 6, Radius: 0.5, Mass: 1.7, Grip: 1.5, Wheel: true, Motor: true, Color: engine.RGB(110, 190, 150), Does: "More grip",
		Guide: [2]string{"A heavier motor wheel with more grip on loose ground.", "Weighs more than a standard motor wheel."}},
}

// StatLine is the compact numeric summary for a parts guide row: cost, mass,
// radius, grip and drive limit. Keep it within 70 characters so it fits the
// guide at sizeSmall.
func (p PartDef) StatLine() string {
	drive := "no drive"
	if p.Motor {
		drive = fmt.Sprintf("%.0f rad/s, top %.1f m/s", physics.MaxOmega, physics.MaxOmega*p.Radius)
	}
	return fmt.Sprintf("mass %.1f · radius %.2f m · grip %.2f · %s", p.Mass, p.Radius, p.Grip, drive)
}

// Mission payload is separate from standard rover components. The rack remains
// after its lightweight flag is transferred into the world.
const emptyFlagRackMass = 0.3

var flagPayloadPart = PartDef{Kind: KFlagPayload, Name: "Flag payload", Cost: 0, Radius: 0.25, Mass: 0.8, Grip: 0.4, Color: engine.RGB(246, 148, 76), Does: "Mount on frame", Guide: [2]string{"Mount the flag payload directly above a frame.", "The rover carries it to the summit, where you plant it."}}

func PartOf(k Kind) (PartDef, bool) {
	if k == KFlagPayload {
		return flagPayloadPart, true
	}
	for _, p := range Parts {
		if p.Kind == k {
			return p, true
		}
	}
	return PartDef{}, false
}

const (
	GridW = 12
	GridH = 5
)

type Cell struct {
	X, Y int
	K    Kind
}

// Design is a rover blueprint: parts on a grid, +Y up, 1 m pitch.
type Design struct {
	Cells []Cell `json:"cells"`
}

func (d *Design) At(x, y int) (Kind, bool) {
	for _, c := range d.Cells {
		if c.X == x && c.Y == y {
			return c.K, true
		}
	}
	return "", false
}

// Set places (or with k=="" removes) a part. Only one mast is allowed: placing
// another moves it.
func (d *Design) Set(x, y int, k Kind) {
	out := d.Cells[:0:0]
	for _, c := range d.Cells {
		if c.X == x && c.Y == y {
			continue
		}
		if (k == KMast || k == KFlagPayload) && c.K == k {
			continue
		}
		out = append(out, c)
	}
	if k != "" {
		out = append(out, Cell{x, y, k})
	}
	d.Cells = out
}

func (d *Design) Cost() int {
	t := 0
	for _, c := range d.Cells {
		if p, ok := PartOf(c.K); ok {
			t += p.Cost
		}
	}
	return t
}

// Validate returns player-facing problems; empty means launchable.
func (d *Design) Validate(budget int) []string {
	var errs []string
	count := map[Kind]int{}
	seen := map[[2]int]bool{}
	for _, c := range d.Cells {
		if c.X < 0 || c.X >= GridW || c.Y < 0 || c.Y >= GridH {
			errs = append(errs, fmt.Sprintf("Part outside the build grid at %d,%d", c.X, c.Y))
		}
		if _, ok := PartOf(c.K); !ok {
			errs = append(errs, "Unknown part "+string(c.K))
		}
		if seen[[2]int{c.X, c.Y}] {
			errs = append(errs, "Two parts share a cell")
		}
		seen[[2]int{c.X, c.Y}] = true
		count[c.K]++
	}
	if count[KFlagPayload] > 1 {
		errs = append(errs, "Load one flag payload")
	}
	for _, c := range d.Cells {
		if c.K == KFlagPayload {
			below, ok := d.At(c.X, c.Y-1)
			if !ok || below != KFrame || c.Y == 0 {
				errs = append(errs, "Mount the flag payload directly above a frame")
			}
		}
	}
	if count[KMast] != 1 {
		errs = append(errs, "Add one Navcam mast")
	}
	if count[KMotor]+count[KGripMotor] == 0 {
		errs = append(errs, "Add a motor wheel")
	}
	if c := d.Cost(); c > budget {
		errs = append(errs, fmt.Sprintf("Over budget by %d", c-budget))
	}
	if len(d.Cells) > 0 && !d.connected() {
		errs = append(errs, "Parts must all touch each other")
	}
	return errs
}

func (d *Design) connected() bool {
	idx := map[[2]int]bool{}
	for _, c := range d.Cells {
		idx[[2]int{c.X, c.Y}] = true
	}
	start := [2]int{d.Cells[0].X, d.Cells[0].Y}
	seen := map[[2]int]bool{start: true}
	q := [][2]int{start}
	for len(q) > 0 {
		p := q[0]
		q = q[1:]
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				n := [2]int{p[0] + dx, p[1] + dy}
				if idx[n] && !seen[n] {
					seen[n] = true
					q = append(q, n)
				}
			}
		}
	}
	return len(seen) == len(idx)
}

// StarterDesign is a cheap rover that can finish the first level.
func StarterDesign() Design {
	return Design{Cells: []Cell{
		{0, 0, KWheel}, {1, 0, KFrame}, {2, 0, KFrame}, {3, 0, KMotor},
		{1, 1, KFrame}, {2, 1, KMast},
	}}
}

// Rover is the component holding a spawned design's physics bodies.
type Rover struct {
	FlagReleased bool
	Cells        []Cell
	Bodies       []*physics.Body
	Links        [][2]int // pairs of body indices joined by beams
	index        map[[2]int]int
}

// SpawnRover builds physics bodies for d with its lowest point resting just
// above groundY at world x = originX.
func SpawnRover(w *physics.World, d Design, originX, groundY float64) *Rover {
	cells := append([]Cell(nil), d.Cells...)
	sort.Slice(cells, func(i, j int) bool { // stable, order-independent build
		if cells[i].Y != cells[j].Y {
			return cells[i].Y < cells[j].Y
		}
		return cells[i].X < cells[j].X
	})
	r := &Rover{Cells: cells, index: map[[2]int]int{}}
	minBottom := 1e9
	for _, c := range cells {
		p, _ := PartOf(c.K)
		if b := float64(c.Y) - p.Radius; b < minBottom {
			minBottom = b
		}
	}
	groundY = spawnLift(w.Terrain, cells, originX, groundY, minBottom)
	for i, c := range cells {
		p, _ := PartOf(c.K)
		b := &physics.Body{
			Pos:     engine.V(originX+float64(c.X), groundY+0.05+float64(c.Y)-minBottom),
			Radius:  p.Radius,
			InvMass: 1 / p.Mass,
			Wheel:   p.Wheel, Motor: p.Motor,
			Friction: p.Grip,
		}
		w.AddBody(b)
		r.Bodies = append(r.Bodies, b)
		r.index[[2]int{c.X, c.Y}] = i
	}
	for i, c := range cells {
		for _, o := range [][2]int{{1, 0}, {0, 1}, {1, 1}, {-1, 1}} { // each pair once
			if j, ok := r.index[[2]int{c.X + o[0], c.Y + o[1]}]; ok {
				w.Connect(r.Bodies[i], r.Bodies[j], 1)
				r.Links = append(r.Links, [2]int{i, j})
			}
		}
	}
	if w.StructuralStiffness > 0 {
		for i, c := range cells {
			if c.K != KFrame {
				continue
			} // not a motor axle or a mast
			for _, o := range [][2]int{{1, 0}, {0, 1}, {1, 1}, {1, -1}} {
				a, aok := r.index[[2]int{c.X - o[0], c.Y - o[1]}]
				b, bok := r.index[[2]int{c.X + o[0], c.Y + o[1]}]
				if aok && bok {
					w.Bends = append(w.Bends, physics.Bend{A: r.Bodies[a], B: r.Bodies[i], C: r.Bodies[b], Stiffness: w.StructuralStiffness})
				}
			}
		}
	}
	return r
}

// spawnLift raises groundY until no part starts inside the terrain. A wide
// rover on a slope would otherwise spawn with its downhill-side wheels buried,
// and the collision solver would fling it into the air on the first step.
func spawnLift(t *physics.Terrain, cells []Cell, originX, groundY, minBottom float64) float64 {
	if t == nil {
		return groundY
	}
	for _, c := range cells {
		p, _ := PartOf(c.K)
		cx, rel := originX+float64(c.X), float64(c.Y)-minBottom
		for k := -10; k <= 10; k++ {
			dx := p.Radius * float64(k) / 10
			need := t.HeightAt(cx+dx) + math.Sqrt(max(0, p.Radius*p.Radius-dx*dx)) - rel - 0.05
			groundY = max(groundY, need)
		}
	}
	return groundY
}

func (r *Rover) SetThrottle(t float64) {
	for _, b := range r.Bodies {
		if b.Motor {
			b.Throttle = t
		}
	}
}

func (r *Rover) Center() engine.Vec2 { return physics.Center(r.Bodies) }

// Mast returns the Navcam mast body.
func (r *Rover) Mast() *physics.Body {
	for i, c := range r.Cells {
		if c.K == KMast {
			return r.Bodies[i]
		}
	}
	return nil
}

func (r *Rover) FlagBody() *physics.Body {
	for i, c := range r.Cells {
		if c.K == KFlagPayload {
			return r.Bodies[i]
		}
	}
	return nil
}
func (r *Rover) ReleaseFlag() bool {
	b := r.FlagBody()
	if b == nil || r.FlagReleased {
		return false
	}
	b.InvMass = 1 / emptyFlagRackMass
	r.FlagReleased = true
	return true
}
func (r *Rover) Draw(g *engine.GameObject, cam engine.Camera, rd engine.Renderer) {
	z := cam.Zoom
	for _, l := range r.Links {
		drawBeam(rd, cam.ToScreen(r.Bodies[l[0]].Pos), cam.ToScreen(r.Bodies[l[1]].Pos), z)
	}
	for i, b := range r.Bodies {
		if r.Cells[i].K == KFlagPayload && r.FlagReleased {
			drawFlagRack(rd, cam.ToScreen(b.Pos), z, false)
		} else {
			drawPart(rd, r.Cells[i].K, cam.ToScreen(b.Pos), z, b.Angle)
		}
	}
}

// Bounds and MoveBy let the engine editor pick and drag the rover.
func (r *Rover) Bounds(_ *engine.GameObject, cam engine.Camera) (x, y, w, h float64) {
	lo, hi := engine.V(1e18, 1e18), engine.V(-1e18, -1e18)
	for _, b := range r.Bodies {
		p := cam.ToScreen(b.Pos)
		lo.X, lo.Y = min(lo.X, p.X), min(lo.Y, p.Y)
		hi.X, hi.Y = max(hi.X, p.X), max(hi.Y, p.Y)
	}
	pad := 0.5 * cam.Zoom
	return lo.X - pad, lo.Y - pad, hi.X - lo.X + 2*pad, hi.Y - lo.Y + 2*pad
}

func (r *Rover) MoveBy(_ *engine.GameObject, cam engine.Camera, dx, dy float64) {
	for _, b := range r.Bodies {
		d := physics.Vec{X: dx / cam.Zoom, Y: -dy / cam.Zoom}
		b.Pos, b.Prev = b.Pos.Add(d), b.Prev.Add(d) // move Prev too: dragging must not add velocity
	}
}
