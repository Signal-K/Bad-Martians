package game

import (
	"math"

	"github.com/signal-k/haphazard-martians/engine"
	"github.com/signal-k/haphazard-martians/physics"
)

type Outcome int

const (
	Running Outcome = iota
	Won
	Fell
	Stuck
	TimedOut
	Scrapped
)

// Message is the outcome in fixed words, for analytics and logs. Keep these
// strings stable: dashboards group runs by them.
func (o Outcome) Message() string {
	return [...]string{"", "Navcam reached the finish!", "Rover lost in a crevasse.", "Rover is stuck.", "Out of time.", "Rover scrapped. Its parts are gone."}[o]
}

// MessageFor is the outcome as the player reads it, naming their rover.
func (o Outcome) MessageFor(name string) string {
	if name == "" {
		name = "Rover"
	}
	return [...]string{"", name + " reached the finish!", name + " was lost in a crevasse.", name + " is stuck.", "Out of time.", name + " was scrapped. Its parts are gone."}[o]
}

const (
	sampleRadius = 0.9
	// StuckSeconds without progress, while trying to drive, before the player is
	// offered the Restart button. Nothing ends the run for being stuck: the
	// player decides, and may still wriggle free.
	StuckSeconds = 4.0
	maxSeconds   = 120.0
)

// Run is the headless rules of one attempt: it owns the physics world and
// decides win/lose, so scenes and tests share it.
type Run struct {
	Level    *Level
	World    *physics.World
	Rover    *Rover
	Time     float64
	Got      []bool
	BestX    float64
	stuckFor float64
	lastC    engine.Vec2 // rover centre on the previous step
	Outcome  Outcome

	// Lean in [-1,1] tips the rover: + rocks it nose up, - nose down. The
	// player sets it from the stick's vertical axis before each Step.
	Lean float64
	// Speed scales simulated time per Step (DriveSpeed in the drive scene).
	// Substeps scale with it, so the physics takes the same small steps and
	// every level plays out as tuned, only quicker.
	Speed float64

	// stats for the debrief
	TopSpeed float64 // m/s
	MaxAir   float64 // longest time with every body off the ground, s
	air      float64

	// Scrapes counts the times a part that is not a wheel (frame or mast) hit
	// the ground. A run with none is undamaged, and an undamaged finish
	// salvages a part for the next mission.
	Scrapes  int
	scraping []bool

	// Stunts watches for flips, wheelies and airtime (stunts.go). Its points
	// are shown to the player and are not part of Score().
	Stunts *Stunts

	// for Diagnose: the rover's built shape, its length, its speed at each
	// crevasse edge, and the cause frozen when the run failed
	built             []engine.Vec2
	length            float64
	wheelbase, height float64
	bottom            int // lowest grid row of the design
	gapSpeed          []float64
	cause             Cause
}

// DriveSpeed is how much faster than real time the drive scene runs the sim.
const DriveSpeed = 2.25

// physH is the physics substep the levels were tuned with.
const physH = engine.FixedDT / 10

const (
	leanAccel = 10.0 // rad/s² of lean at full stick
	leanSpin  = 2.6  // rad/s: leaning stops adding spin past this
	// With a wheel on the ground the rover pivots on it, and spin about the
	// centre of mass becomes a hop when that wheel is pushed into the ground
	// (2.6 rad/s lifted it ~1.5 m, and leaning through the landing pumped it
	// again). Rolling a wheelie needs far less.
	leanSpinGround = 0.9
	liftoffRise    = 1.0 // m/s of climb that means the rover has left the ground
	groundedGap    = 0.4 // m of clearance still counted as on the ground
)

func NewRun(l *Level, d Design) *Run {
	w := NewWorldFor(l.LevelDef)
	w.Terrain = l.Terrain
	x := l.StartX + 2
	r := &Run{Level: l, World: w, Got: make([]bool, len(l.Samples))}
	r.Rover = SpawnRover(w, d, x, l.Terrain.HeightAt(x))
	r.scraping = make([]bool, len(r.Rover.Bodies))
	r.Stunts = NewStunts(r.Rover)
	r.lastC = r.Rover.Center()
	r.BestX = r.lastC.X
	r.measure()
	return r
}

// IsStuck reports whether the rover has made no progress for StuckSeconds of
// trying, which is when the Restart button appears.
func (r *Run) IsStuck() bool { return r.Outcome == Running && r.stuckFor >= StuckSeconds }

// Scrap blows the rover up: every joint breaks and the parts fly apart. The
// attempt fails, so an expedition loses the parts the rover was built from.
func (r *Run) Scrap() {
	if r.Outcome != Running {
		return
	}
	r.cause = r.diagnose() // read the pose before it flies apart
	r.Outcome = Scrapped
	c := r.Rover.Center()
	r.World.Cons = r.World.Cons[:0]
	r.Rover.Links = nil
	rg := newRng(uint64(len(r.Rover.Bodies))*977 + uint64(r.Time*60))
	h := physH
	for _, b := range r.Rover.Bodies {
		d := b.Pos.Sub(c)
		if l := d.Len(); l > 1e-6 {
			d = d.Mul(1 / l)
		} else {
			d = physics.V(0, 1)
		}
		v := d.Mul(rg.rangef(5, 9)).Add(physics.V(rg.rangef(-1.5, 1.5), rg.rangef(4, 7)))
		b.Prev = b.Pos.Sub(v.Mul(h))
		if b.Wheel {
			b.Omega = rg.rangef(-20, 20)
		}
	}
}

// Debris keeps the wreck flying after the rover is scrapped.
func (r *Run) Debris(dt float64) {
	if r.Outcome == Scrapped {
		if r.Speed > 0 {
			dt *= r.Speed
		}
		r.World.Step(dt)
	}
}

// lean spins the whole rover about its centre of mass, as a driver shifting
// their weight would, up to a spin rate so it cannot be flung around.
func (r *Run) lean(dt float64) {
	if r.Lean == 0 {
		return
	}
	bs := r.Rover.Bodies
	c := physics.Center(bs)
	h := r.World.SubstepDT(dt)
	var l, inertia, climbing, mass float64
	for _, b := range bs {
		m := 1 / b.InvMass
		d, v := b.Pos.Sub(c), b.Vel(h)
		climbing += m * v.Y
		mass += m
		l += m * (d.X*v.Y - d.Y*v.X)
		inertia += m * d.Dot(d)
	}
	if inertia < 1e-6 {
		return
	}
	climbing /= mass
	grounded := false
	for _, b := range bs {
		// OnGround flickers while a rover rests (gravity lifts it off between
		// substeps), so count anything within a hand's breadth of the surface.
		if b.OnGround || b.Pos.Y-b.Radius-r.World.Terrain.HeightAt(b.Pos.X) < groundedGap {
			grounded = true
			break
		}
	}
	if grounded && climbing > liftoffRise {
		grounded = false // leaving the ground at a ramp lip: that is air
	}
	limit := leanSpin
	if grounded {
		limit = leanSpinGround
	}
	if w := l / inertia; w*r.Lean > limit {
		return
	}
	k := r.Lean * leanAccel * dt
	if grounded { // half strength with a wheel down: easier to balance
		k /= 2
	}
	for _, b := range bs {
		d := b.Pos.Sub(c)
		dv := engine.V(-d.Y, d.X).Mul(k)
		b.Prev = b.Prev.Sub(dv.Mul(h))
	}
}

// stats records the top speed and the longest jump.
func (r *Run) stats(dt float64) {
	if v := r.Rover.Center().Sub(r.lastC).Len() / dt; v > r.TopSpeed && v < 40 {
		r.TopSpeed = v
	}
	for _, b := range r.Rover.Bodies {
		if b.OnGround {
			r.air = 0
			return
		}
	}
	r.air += dt
	r.MaxAir = max(r.MaxAir, r.air)
}

func (r *Run) SamplesGot() int {
	n := 0
	for _, g := range r.Got {
		if g {
			n++
		}
	}
	return n
}

// Step advances one fixed step with throttle in [-1,1].
func (r *Run) Step(dt, throttle float64) {
	if r.Outcome != Running {
		return
	}
	if r.Speed > 0 {
		dt *= r.Speed
		r.World.Substeps = max(1, int(math.Round(dt/physH)))
	}
	r.Time += dt
	r.Rover.SetThrottle(throttle)
	r.lean(dt)
	r.World.Step(dt)
	r.stats(dt)
	r.Stunts.Update(r.Rover, dt)
	r.watchGaps((r.Rover.Center().X - r.lastC.X) / dt)
	for i, b := range r.Rover.Bodies {
		hit := b.OnGround && !b.Wheel
		if hit && !r.scraping[i] {
			r.Scrapes++
		}
		r.scraping[i] = hit
	}

	for i, s := range r.Level.Samples {
		if r.Got[i] {
			continue
		}
		for _, b := range r.Rover.Bodies {
			if b.Pos.Sub(s).Len() < sampleRadius+b.Radius {
				r.Got[i] = true
				break
			}
		}
	}

	c := r.Rover.Center()
	if m := r.Rover.Mast(); m != nil && m.Pos.X >= r.Level.GoalX {
		if r.Level.StuntsRequired == 0 || r.Stunts.Count() >= r.Level.StuntsRequired {
			r.Outcome = Won
			return
		}
	}
	if r.inCrevasse(c) || c.Y < r.Level.Terrain.HeightAt(c.X)-12 {
		r.Outcome = Fell
		r.cause = r.diagnose()
		return
	}
	if c.X > r.BestX+0.5 {
		r.BestX, r.stuckFor = c.X, 0
	} else if throttle != 0 && c.Sub(r.lastC).Len() < 1.5*dt { // trying, but barely moving
		r.stuckFor += dt
	}
	r.lastC = c
	if r.Time > maxSeconds {
		r.Outcome = TimedOut
		r.cause = r.diagnose()
	}
}

// inCrevasse reports whether the rover has dropped well below the rim of a
// crevasse it is over.
func (r *Run) inCrevasse(c engine.Vec2) bool {
	for _, g := range r.Level.Gaps {
		if c.X > g[0]-1 && c.X < g[1]+1 && c.Y < r.Level.Terrain.HeightAt(g[0]-terrainDX)-3 {
			return true
		}
	}
	return false
}

// Damaged reports whether any part other than a wheel touched the ground.
func (r *Run) Damaged() bool { return r.Scrapes > 0 }

// Stars: 1 finish, 2 all samples, 3 under par time (needs all prior).
func (r *Run) Stars() int {
	if r.Outcome != Won {
		return 0
	}
	s := 1
	if r.SamplesGot() == len(r.Got) {
		s++
		if r.Time <= r.Level.Par {
			s++
		}
	}
	return s
}

func (r *Run) Progress() float64 {
	span := r.Level.GoalX - r.Level.StartX
	return math.Max(0, math.Min(1, (r.Rover.Center().X-r.Level.StartX)/span))
}
