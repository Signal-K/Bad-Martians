package game

import (
	"fmt"
	"math"
	"sync"

	takeon "github.com/Signal-K/takeon-go"
	"github.com/signal-k/haphazard-martians/engine"
	"github.com/signal-k/haphazard-martians/physics"
)

// Segment is a stretch of terrain with one AI4Mars class. Gold segments have
// known ground truth and are used to score (and calibrate) labellers; the rest
// are collected for crowd consensus.
type Segment struct {
	X0, X1 float64
	Class  Class
	Gold   bool
}

type LevelDef struct {
	ID       int
	Name     string
	Blurb    string
	Biome    string
	Body     string  // "mars" (or empty), "phobos", "deimos" or "moon" (KES-490)
	Gravity  float64 // optional per-level surface gravity override, m/s²
	Length   float64
	Seed     uint64
	Credits  int     // base parts budget
	Par      float64 // seconds for the time star
	Hill     float64 // hill amplitude (m)
	Traction float64 // multiplies every class's friction; 1 is as labelled
	Mix      [NumClasses]float64

	// Rules that ask for a particular kind of rover. Zero means no rule.
	Gaps           int     // crevasses across the course: a short rover drops in
	GapWidth       float64 // metres; 2.5 when Gaps is set and this is zero
	MaxWidth       int     // columns of the bay the lander can carry: a long rover will not fit
	MaxParts       int     // parts the lander can carry
	MaxMotor       int     // motor wheels the lander's power can drive
	StuntsRequired int     // countable landed stunts required before the finish can win

	// Ramps are launch ramps for stunts, added after every other terrain
	// feature so a level without them is unchanged (see Ramp).
	Ramps    []Ramp
	Features []TerrainFeature
}

// TerrainFeature is a reusable terrain-engine profile placed by level data.
// At is the feature center as a fraction of the level length; Width and Height
// are metres. Type selects a validated profile from terrainFeatureProfiles.
type TerrainFeature struct {
	Type     string
	At       float64
	Width    float64
	Height   float64
	Friction float64
	Drag     float64
}

// terrainFeatureProfiles is the reusable terrain-engine vocabulary. Profiles
// are deterministic functions over the feature's normalized [-1,1] span;
// levels choose and place these types through validated JSON data.
var terrainFeatureProfiles = map[string]func(float64, float64) float64{
	"crater": func(t, depth float64) float64 {
		u := math.Abs(t)
		bowl := -depth * (1 - smooth(u))
		rim := depth * 0.16 * bump((u-0.86)*7)
		return bowl + rim
	},
	"dune": func(t, height float64) float64 {
		u := math.Abs(t)
		return height * (1 - smooth(u)) * (1 - 0.12*t)
	},
	"bank": func(t, height float64) float64 {
		// A quick uphill approach and longer downhill shoulder make a
		// traversable berm instead of another symmetric dune.
		if t < 0 {
			return height * (1 - smooth(math.Abs(t))) * 0.94
		}
		return height * (1 - smooth(t)) * (1 + 0.28*t)
	},
	"quicksand": func(t, depth float64) float64 {
		return -depth * (1 - smooth(math.Abs(t)))
	},
}

// Ramp is a launch ramp: the ground climbs Rise metres over Run metres from a
// foot at At (a fraction of the level's length), stays level for a moment at the
// lip, then falls back to the ground over Fall metres, so a rover that arrives
// with speed leaves the ground at the ramp's angle and lands on the way down.
// It is added on top of the ground that is there, hills and all.
type Ramp struct {
	At   float64 // foot of the ramp, as a fraction of the level length
	Rise float64 // metres gained by the lip
	Run  float64 // metres from foot to lip
	Fall float64 // metres from lip back down to the ground; 0 means DefaultRampFall
}

// DefaultRampFall is the landing slope's length when a ramp does not set one.
const DefaultRampFall = 3.0

// Foot, Lip and End are the ramp's x positions on a level of the given length.
func (r Ramp) Foot(length float64) float64 { return math.Round(length*r.At/terrainDX) * terrainDX }
func (r Ramp) Lip(length float64) float64  { return r.Foot(length) + r.Run }
func (r Ramp) End(length float64) float64  { return r.Lip(length) + r.fall() }
func (r Ramp) fall() float64 {
	if r.Fall > 0 {
		return r.Fall
	}
	return DefaultRampFall
}

// Angle is the launch angle in radians.
func (r Ramp) Angle() float64 { return math.Atan2(r.Rise, r.Run) }

// rampProfile is how far up the ramp (0..1) a point t of the way along it
// stands: a rounded foot that turns into a straight slope, so the launch angle
// is constant. Products are wrapped in float64() so no platform fuses them.
func rampProfile(t float64) float64 {
	const a = 0.2 // share of the ramp that is the rounded foot
	const s = 1 / (1 - a/2)
	if t < a {
		return float64(float64(s*t) * t / (2 * a))
	}
	return float64(s*a/2) + float64(s*(t-a))
}

// BayWidth is how many grid columns the rover may use.
func (d LevelDef) BayWidth() int {
	if d.MaxWidth > 0 && d.MaxWidth < GridW {
		return d.MaxWidth
	}
	return GridW
}

type Level struct {
	LevelDef
	Terrain  *physics.Terrain
	Segments []Segment
	Samples  []engine.Vec2
	StartX   float64
	GoalX    float64
	Gaps     [][2]float64 // crevasse spans, x0..x1
}

const (
	terrainDX  = 0.5
	terrainPad = 12.0
)

type takeonProfileKey struct {
	seed               uint64
	body               string
	roughness, craters uint64
}

var takeonProfiles sync.Map // takeonProfileKey → []float64

// takeonHeightProfile samples a central transect from TakeOn's canonical
// voxel terrain and scales it to this side-scrolling course's hill amplitude.
func takeonHeightProfile(def LevelDef) []float64 {
	bodyID := def.Body
	if bodyID != "moon" && bodyID != "mars" {
		bodyID = "mars"
	}
	body, err := takeon.GetBody(bodyID)
	if err != nil {
		return nil
	}
	configured := *body
	configured.Terrain.Roughness = math.Max(0.1, math.Min(0.95, 0.2+def.Hill*0.09))
	configured.Terrain.Craters = 0
	switch def.Biome {
	case "crater":
		configured.Terrain.Craters = 5
	case "boulders":
		configured.Terrain.Craters = 2
	case "ice":
		configured.Terrain.Craters = 1
	}
	key := takeonProfileKey{seed: def.Seed, body: bodyID, roughness: math.Float64bits(configured.Terrain.Roughness), craters: math.Float64bits(configured.Terrain.Craters)}
	if cached, ok := takeonProfiles.Load(key); ok {
		return cached.([]float64)
	}
	world, err := takeon.GenerateTerrain(&configured, int64(def.Seed))
	if err != nil {
		return nil
	}
	row := world.Size / 2
	profile := make([]float64, world.Size)
	lo, hi := math.Inf(1), math.Inf(-1)
	for x := range profile {
		profile[x] = float64(world.Height(x, row))
		lo = math.Min(lo, profile[x])
		hi = math.Max(hi, profile[x])
	}
	if hi > lo {
		mid := (hi + lo) / 2
		for i := range profile {
			profile[i] = (profile[i] - mid) / (hi - lo) * 2 * def.Hill
		}
	}
	actual, _ := takeonProfiles.LoadOrStore(key, profile)
	return actual.([]float64)
}

// bump is a Gaussian-like hill (about exp(-d²)) built from multiplications
// only. math.Exp has a different implementation on amd64 than on wasm, which
// made the same level differ in its last bits between platforms; this does not.
// The explicit float64 conversion stops fused multiply-add on arm64.
func bump(d float64) float64 {
	u := 1 - float64(d*d)/8
	if u <= 0 {
		return 0
	}
	u = float64(u * u)
	u = float64(u * u)
	return float64(u * u)
}

func smooth(t float64) float64 {
	t = math.Max(0, math.Min(1, t))
	return t * t * (3 - 2*t)
}

// BuildLevel deterministically generates a level from its definition.
func BuildLevel(def LevelDef) *Level {
	r := newRng(def.Seed)
	L := &Level{LevelDef: def, StartX: 0, GoalX: def.Length}

	// Segments: 8 stretches, first/last safe.
	const nSeg = 8
	cuts := make([]float64, nSeg+1)
	cuts[0], cuts[nSeg] = -terrainPad, def.Length+terrainPad
	span := def.Length + 2*terrainPad
	for i := 1; i < nSeg; i++ {
		base := -terrainPad + span*float64(i)/nSeg
		cuts[i] = math.Round((base+r.rangef(-3, 3))/terrainDX) * terrainDX
	}
	total := 0.0
	for _, m := range def.Mix {
		total += m
	}
	prev := Class(255)
	for i := 0; i < nSeg; i++ {
		var c Class
		switch {
		case i == 0:
			c = Soil
		case i == nSeg-1:
			c = Bedrock
		default:
			for tries := 0; ; tries++ {
				x := r.float() * total
				for k, m := range def.Mix {
					if x < m {
						c = Class(k)
						break
					}
					x -= m
				}
				if c != prev || tries > 8 {
					break
				}
			}
		}
		prev = c
		L.Segments = append(L.Segments, Segment{X0: cuts[i], X1: cuts[i+1], Class: c, Gold: i%3 == 1})
	}

	// Heightfield.
	n := int(span/terrainDX) + 1
	h := make([]float64, n)
	profile := takeonHeightProfile(def)
	for i := range h {
		x := -terrainPad + float64(i)*terrainDX
		courseX := math.Max(0, math.Min(def.Length, x))
		envelope := smooth((x-12)/22) * (1 - smooth((x-(def.Length-18))/14))
		if len(profile) > 1 {
			at := courseX / def.Length * float64(len(profile)-1)
			lo := int(at)
			hi := min(len(profile)-1, lo+1)
			f := at - float64(lo)
			h[i] = envelope * (profile[lo]*(1-f) + profile[hi]*f)
		}
	}
	// Class-specific micro-relief, added on top (never in the safe ends).
	for _, s := range L.Segments {
		switch s.Class {
		case Sand:
			for i := range h {
				x := -terrainPad + float64(i)*terrainDX
				if x > s.X0 && x < s.X1 {
					edge := math.Min(x-s.X0, s.X1-x)
					h[i] += 0.12 * math.Sin(x*1.1) * smooth(edge/3)
				}
			}
		case BigRock:
			for x := s.X0 + 3; x < s.X1-3; x += r.rangef(3, 5.5) {
				ph, pw := r.rangef(0.3, 0.7), r.rangef(0.6, 1.1)
				for i := range h {
					xx := -terrainPad + float64(i)*terrainDX
					d := (xx - x) / pw
					h[i] += ph * bump(d)
				}
			}
		}
	}
	// Reusable, data-driven surface profiles are composed after the seeded base
	// terrain. Existing levels without Features retain their exact heightfield.
	for _, feature := range def.Features {
		profile := terrainFeatureProfiles[feature.Type]
		center := def.Length * feature.At
		half := feature.Width / 2
		for i := range h {
			x := -terrainPad + float64(i)*terrainDX
			if math.Abs(x-center) > half {
				continue
			}
			u := math.Abs(x-center) / half
			h[i] += profile(u, feature.Height)
		}
	}

	// Crevasses: evenly spaced, after all random draws so they never shift the
	// rest of the level. The floor is far below the rim, so a rover that drops
	// in is lost.
	if def.Gaps > 0 {
		w := def.GapWidth
		if w <= 0 {
			w = 2.5
		}
		for k := 0; k < def.Gaps; k++ {
			x0 := math.Round(def.Length*(0.25+0.55*float64(k)/math.Max(1, float64(def.Gaps-1)))/terrainDX) * terrainDX
			if def.Gaps == 1 {
				x0 = math.Round(def.Length*0.5/terrainDX) * terrainDX
			}
			x1 := x0 + w
			rim := 0.0
			for i := range h {
				x := -terrainPad + float64(i)*terrainDX
				if x > x0-terrainDX/2 && x < x0+terrainDX/2 {
					rim = h[i]
				}
			}
			for i := range h { // a flat shelf each side, blended into the hills
				x := -terrainPad + float64(i)*terrainDX
				d := math.Max(x0-x, x-x1)
				switch {
				case x > x0 && x < x1:
					h[i] = rim - 30
				case d < 10:
					k := 1 - smooth((d-6)/4)
					h[i] = h[i]*(1-k) + rim*k
				}
			}
			L.Gaps = append(L.Gaps, [2]float64{x0, x1})
		}
	}

	// Launch ramps go last, on top of everything else, so adding one never
	// moves any other feature of the level.
	for _, rp := range def.Ramps {
		x0, x1, x2 := rp.Foot(def.Length), rp.Lip(def.Length), rp.End(def.Length)
		for i := range h {
			x := -terrainPad + float64(i)*terrainDX
			switch {
			case x > x0 && x <= x1:
				h[i] += float64(rp.Rise * rampProfile((x-x0)/rp.Run))
			case x > x1 && x < x2:
				h[i] += float64(rp.Rise * (1 - smooth((x-x1)/rp.fall())))
			}
		}
	}

	seg := make([]uint8, n-1)
	for i := range seg {
		x := -terrainPad + (float64(i)+0.5)*terrainDX
		for _, s := range L.Segments {
			if x >= s.X0 && x < s.X1 {
				seg[i] = uint8(s.Class)
			}
		}
	}
	mats := make([]physics.Material, NumClasses)
	for i := range mats {
		mats[i] = Classes[i].Mat
		if def.Traction > 0 {
			mats[i].Friction *= def.Traction
		}
	}
	var zones []physics.MaterialZone
	for _, feature := range def.Features {
		if feature.Type != "quicksand" {
			continue
		}
		zones = append(zones, physics.MaterialZone{
			X0:       def.Length*feature.At - feature.Width/2,
			X1:       def.Length*feature.At + feature.Width/2,
			Material: physics.Material{Friction: feature.Friction * def.Traction, Drag: feature.Drag},
		})
	}
	L.Terrain = &physics.Terrain{X0: -terrainPad, DX: terrainDX, H: h, Seg: seg, Materials: mats, Zones: zones}

	// Samples hang at different heights: the high one rewards a taller rover.
	for i, f := range []float64{0.3, 0.55, 0.8} {
		x := def.Length * f
		L.Samples = append(L.Samples, engine.V(x, L.Terrain.HeightAt(x)+[]float64{1.4, 3.2, 1.4}[i]))
	}
	return L
}

func GetLevel(id int) *Level {
	for _, d := range LevelDefs {
		if d.ID == id {
			return BuildLevel(d)
		}
	}
	for _, m := range Missions {
		if m.Level.ID == id {
			return BuildLevel(m.Level)
		}
	}
	if id >= 100_000_000 {
		date := fmt.Sprintf("%08d", id-100_000_000)
		if len(date) == 8 {
			date = date[:4] + "-" + date[4:6] + "-" + date[6:]
			if m, ok := DailyMissionFor(date); ok && m.Level.ID == id {
				return BuildLevel(m.Level)
			}
		}
	}
	return nil
}

// SegmentAt returns the index of the segment containing x.
func (l *Level) SegmentAt(x float64) int {
	for i, s := range l.Segments {
		if x >= s.X0 && x < s.X1 {
			return i
		}
	}
	return len(l.Segments) - 1
}

// TerrainClassAt includes localized material features such as quicksand while
// leaving the broader review segments intact.
func (l *Level) TerrainClassAt(x float64) Class {
	for _, feature := range l.Features {
		if feature.Type == "quicksand" && math.Abs(x-l.Length*feature.At) <= feature.Width/2 {
			return Sand
		}
	}
	return l.Segments[l.SegmentAt(x)].Class
}

// InGap reports whether x is over a crevasse.
func (l *Level) InGap(x float64) bool {
	for _, g := range l.Gaps {
		if x > g[0] && x < g[1] {
			return true
		}
	}
	return false
}
