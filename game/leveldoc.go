package game

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strings"
)

// The level schema and physics versions travel with every published level so
// an editor, a replay server and a client can reject data they do not share.
const (
	LevelSchemaVersion  = 1
	LevelPhysicsVersion = 1

	levelCourseMargin = 4.0
	maxGaps           = 6
	maxSamples        = 8
	maxFeatures       = 16
)

// levelDocument is the one versioned level document. LevelDef is the normalised
// runtime form that BuildLevel plays and the editor edits.
type levelDocument struct {
	SchemaVersion  int             `json:"schema_version"`
	PhysicsVersion int             `json:"physics_version"`
	ID             int             `json:"id"`
	Name           string          `json:"name"`
	Blurb          string          `json:"blurb,omitempty"`
	Theme          themeDocument   `json:"theme"`
	Rules          rulesDocument   `json:"rules"`
	World          worldDocument   `json:"world"`
	Markers        markersDocument `json:"markers"`
}

type themeDocument struct {
	Body  string `json:"body,omitempty"`
	Biome string `json:"biome"`
}

type rulesDocument struct {
	Credits        int            `json:"credits"`
	Par            float64        `json:"par"`
	PartsKit       map[string]int `json:"parts_kit,omitempty"`
	MaxWidth       int            `json:"max_width,omitempty"`
	MaxParts       int            `json:"max_parts,omitempty"`
	MaxMotors      int            `json:"max_motors,omitempty"`
	StuntsRequired int            `json:"stunts_required,omitempty"`
}

type worldDocument struct {
	Length    float64           `json:"length"`
	Gravity   float64           `json:"gravity,omitempty"`
	Generator generatorDocument `json:"generator"`
	Gaps      []gapDocument     `json:"gaps,omitempty"`
	Features  []featureDocument `json:"features,omitempty"`
	Ramps     []rampDocument    `json:"ramps,omitempty"`
}

type generatorDocument struct {
	Seed     uint64             `json:"seed"`
	Hill     float64            `json:"hill"`
	Traction float64            `json:"traction"`
	Mix      map[string]float64 `json:"mix"`
}

type gapDocument struct {
	At    float64 `json:"at"`
	Width float64 `json:"width"`
}

type featureDocument struct {
	Type     string  `json:"type"`
	At       float64 `json:"at"`
	Width    float64 `json:"width"`
	Height   float64 `json:"height"`
	Friction float64 `json:"friction,omitempty"`
	Drag     float64 `json:"drag,omitempty"`
}

type rampDocument struct {
	At   float64 `json:"at"`
	Rise float64 `json:"rise"`
	Run  float64 `json:"run"`
	Fall float64 `json:"fall,omitempty"`
}

type markersDocument struct {
	Samples []SamplePoint `json:"samples,omitempty"`
}

// ParseLevel decodes and validates one level document. Unknown fields are
// errors, so a typo in a hand-written file is caught rather than ignored.
func ParseLevel(data []byte) (LevelDef, error) {
	var doc levelDocument
	if err := strictJSON(data, &doc); err != nil {
		return LevelDef{}, err
	}
	def, err := doc.levelDef()
	if err != nil {
		return LevelDef{}, err
	}
	if errs := ValidateLevel(def); len(errs) > 0 {
		return LevelDef{}, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return def, nil
}

// MarshalLevel writes the canonical versioned document for a validated level.
func MarshalLevel(def LevelDef) ([]byte, error) {
	if errs := ValidateLevel(def); len(errs) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	b, err := json.MarshalIndent(def.document(), "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// LevelHash is the gameplay hash of a level. Cosmetic identity (id, name and
// blurb) is left out, so renaming a level does not invalidate saved runs.
func LevelHash(def LevelDef) string {
	doc := def.document()
	doc.ID, doc.Name, doc.Blurb = 0, "", ""
	b, _ := json.Marshal(doc)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// TerrainHash fingerprints the built terrain heights. Golden tests and the
// development export command use the same hash.
func TerrainHash(l *Level) uint64 {
	h := fnv.New64a()
	var b [8]byte
	for _, v := range l.Terrain.H {
		binary.LittleEndian.PutUint64(b[:], math.Float64bits(v))
		_, _ = h.Write(b[:])
	}
	return h.Sum64()
}

// gapSpan returns the rounded world span of a gap. BuildLevel, the validator
// and the editor all use it, so they agree on gap positions.
func gapSpan(def LevelDef, g Gap) (x0, x1 float64) {
	x0 = math.Round(def.Length*g.At/terrainDX) * terrainDX
	w := g.Width
	if w <= 0 {
		w = 2.5
	}
	return x0, x0 + w
}

func (doc levelDocument) levelDef() (LevelDef, error) {
	if doc.SchemaVersion == 0 {
		return LevelDef{}, fmt.Errorf("schema_version is required (want %d)", LevelSchemaVersion)
	}
	if doc.SchemaVersion != LevelSchemaVersion {
		return LevelDef{}, fmt.Errorf("schema_version %d is not supported (want %d)", doc.SchemaVersion, LevelSchemaVersion)
	}
	if doc.PhysicsVersion == 0 {
		return LevelDef{}, fmt.Errorf("physics_version is required (want %d)", LevelPhysicsVersion)
	}
	if doc.PhysicsVersion != LevelPhysicsVersion {
		return LevelDef{}, fmt.Errorf("physics_version %d is not supported (want %d)", doc.PhysicsVersion, LevelPhysicsVersion)
	}
	d := LevelDef{
		ID: doc.ID, Name: doc.Name, Blurb: doc.Blurb,
		Biome: doc.Theme.Biome, Body: doc.Theme.Body,
		Length: doc.World.Length, Gravity: doc.World.Gravity,
		Seed: doc.World.Generator.Seed, Hill: doc.World.Generator.Hill,
		Traction: doc.World.Generator.Traction,
		Credits:  doc.Rules.Credits, Par: doc.Rules.Par,
		MaxWidth: doc.Rules.MaxWidth, MaxParts: doc.Rules.MaxParts,
		MaxMotor: doc.Rules.MaxMotors, StuntsRequired: doc.Rules.StuntsRequired,
	}
	if d.Traction == 0 {
		d.Traction = 1
	}
	for k, w := range doc.World.Generator.Mix {
		c, known := ClassFromKey(k)
		if !known {
			return LevelDef{}, fmt.Errorf("level %d: unknown class %q in mix", doc.ID, k)
		}
		d.Mix[c] = w
	}
	if doc.Rules.PartsKit != nil {
		d.Kit = make(map[Kind]int, len(doc.Rules.PartsKit))
		for key, n := range doc.Rules.PartsKit {
			d.Kit[Kind(key)] = n
		}
	}
	for _, g := range doc.World.Gaps {
		d.Gaps = append(d.Gaps, Gap{At: g.At, Width: g.Width})
	}
	for _, r := range doc.World.Ramps {
		d.Ramps = append(d.Ramps, Ramp{At: r.At, Rise: r.Rise, Run: r.Run, Fall: r.Fall})
	}
	for _, f := range doc.World.Features {
		tf := TerrainFeature{Type: f.Type, At: f.At, Width: f.Width, Height: f.Height, Friction: f.Friction, Drag: f.Drag}
		if tf.Type == "quicksand" {
			if tf.Friction == 0 {
				tf.Friction = 0.38
			}
			if tf.Drag == 0 {
				tf.Drag = 2.0
			}
		}
		d.Features = append(d.Features, tf)
	}
	d.SamplePoints = append(d.SamplePoints, doc.Markers.Samples...)
	return d, nil
}

func (d LevelDef) document() levelDocument {
	traction := d.Traction
	if traction == 0 {
		traction = 1
	}
	doc := levelDocument{
		SchemaVersion: LevelSchemaVersion, PhysicsVersion: LevelPhysicsVersion,
		ID: d.ID, Name: d.Name, Blurb: d.Blurb,
		Theme: themeDocument{Body: d.Body, Biome: d.Biome},
		Rules: rulesDocument{
			Credits: d.Credits, Par: d.Par, MaxWidth: d.MaxWidth, MaxParts: d.MaxParts,
			MaxMotors: d.MaxMotor, StuntsRequired: d.StuntsRequired,
		},
		World: worldDocument{
			Length: d.Length, Gravity: d.Gravity,
			Generator: generatorDocument{Seed: d.Seed, Hill: d.Hill, Traction: traction, Mix: map[string]float64{}},
		},
		Markers: markersDocument{Samples: append([]SamplePoint(nil), d.SamplePoints...)},
	}
	for c, w := range d.Mix {
		if w != 0 {
			doc.World.Generator.Mix[Classes[c].Key] = w
		}
	}
	if d.Kit != nil {
		doc.Rules.PartsKit = make(map[string]int, len(d.Kit))
		for k, n := range d.Kit {
			doc.Rules.PartsKit[string(k)] = n
		}
	}
	for _, g := range d.Gaps {
		doc.World.Gaps = append(doc.World.Gaps, gapDocument{At: g.At, Width: g.Width})
	}
	for _, f := range d.Features {
		doc.World.Features = append(doc.World.Features, featureDocument{
			Type: f.Type, At: f.At, Width: f.Width, Height: f.Height, Friction: f.Friction, Drag: f.Drag,
		})
	}
	for _, r := range d.Ramps {
		doc.World.Ramps = append(doc.World.Ramps, rampDocument{At: r.At, Rise: r.Rise, Run: r.Run, Fall: r.Fall})
	}
	return doc
}

// ValidateLevel is the shared level validator. ParseLevel, the editor
// validation panel and the development export command all call it.
func ValidateLevel(def LevelDef) []string {
	var errs []string
	add := func(format string, args ...any) {
		errs = append(errs, fmt.Sprintf("level %d: %s", def.ID, fmt.Sprintf(format, args...)))
	}
	if def.ID <= 0 {
		add("id must be positive")
	}
	if strings.TrimSpace(def.Name) == "" {
		add("name is required")
	}
	if def.Length < 40 || def.Length > 400 {
		add("length %.0f outside 40..400 m", def.Length)
	}
	if def.Credits < 4 || def.Credits > 60 {
		add("credits %d outside 4..60", def.Credits)
	}
	if def.Par <= 0 {
		add("par must be positive")
	}
	if def.Hill < 0 || def.Hill > 8 {
		add("hill %.1f outside 0..8 m", def.Hill)
	}
	if def.Gravity < 0 || def.Gravity > 12 {
		add("gravity %.1f outside 0..12 m/s²", def.Gravity)
	}
	if def.StuntsRequired < 0 || def.StuntsRequired > 12 {
		add("stunts_required %d outside 0..12", def.StuntsRequired)
	}
	if def.MaxWidth < 0 || def.MaxWidth > GridW {
		add("max_width %d outside 0..%d", def.MaxWidth, GridW)
	}
	if def.MaxMotor < 0 || def.MaxMotor > 12 {
		add("max_motors %d outside 0..12", def.MaxMotor)
	}
	if def.MaxParts < 0 || (def.MaxParts > 0 && def.MaxParts < 3) {
		add("max_parts %d must be 0 or at least 3", def.MaxParts)
	}
	if def.Kit != nil {
		for k, n := range def.Kit {
			if _, known := PartOf(k); !known {
				add("unknown part %q in parts_kit", k)
				continue
			}
			if n < 0 || n > 12 {
				add("parts_kit %s %d outside 0..12", k, n)
			}
		}
		if def.Kit[KMast] < 1 {
			add("parts_kit needs 1 mast")
		}
		if def.Kit[KMotor]+def.Kit[KGripMotor] < 1 {
			add("parts_kit needs a motor wheel")
		}
	}
	traction := def.Traction
	if traction == 0 {
		traction = 1
	}
	if traction < 0.3 || traction > 2 {
		add("traction %.2f outside 0.3..2", traction)
	}
	biomeOK := false
	for _, b := range Biomes {
		biomeOK = biomeOK || b == def.Biome
	}
	if !biomeOK {
		add("biome %q not one of %v", def.Biome, Biomes)
	}
	if _, known := Bodies[def.Body]; def.Body != "" && !known {
		add("body %q is not a known world", def.Body)
	}
	total := 0.0
	for c, w := range def.Mix {
		if w < 0 {
			add("negative weight for %q", Classes[c].Key)
		}
		total += w
	}
	if total <= 0 {
		add("mix needs at least one positive weight")
	}

	if len(def.Gaps) > maxGaps {
		add("gaps %d outside 0..%d", len(def.Gaps), maxGaps)
	}
	type span struct {
		i      int
		x0, x1 float64
	}
	var gaps []span
	for i, g := range def.Gaps {
		if g.At < 0.1 || g.At > 0.9 {
			add("gap %d: at %.2f must be between 0.1 and 0.9", i+1, g.At)
		}
		if g.Width < 1 || g.Width > 6 {
			add("gap %d: width %.1f outside 1..6 m", i+1, g.Width)
		}
		x0, x1 := gapSpan(def, g)
		if x0 < levelCourseMargin || x1 > def.Length-levelCourseMargin {
			add("gap %d: outside the course bounds", i+1)
		}
		gaps = append(gaps, span{i: i, x0: x0, x1: x1})
	}
	sort.Slice(gaps, func(i, j int) bool { return gaps[i].x0 < gaps[j].x0 })
	for i := 1; i < len(gaps); i++ {
		if gaps[i].x0 < gaps[i-1].x1 {
			add("gap %d overlaps gap %d", gaps[i].i+1, gaps[i-1].i+1)
		}
	}

	if len(def.SamplePoints) == 0 {
		add("missing objective: needs at least one sample marker")
	}
	if len(def.SamplePoints) > maxSamples {
		add("at most %d samples", maxSamples)
	}
	for i, s := range def.SamplePoints {
		if s.At < 0.1 || s.At > 0.9 {
			add("sample %d: at %.2f must be between 0.1 and 0.9", i+1, s.At)
		}
		if s.Height < 0.2 || s.Height > 6 {
			add("sample %d: height %.1f outside 0.2..6 m", i+1, s.Height)
		}
	}
	if len(def.Features) > maxFeatures {
		add("at most %d terrain features", maxFeatures)
	}
	for i, f := range def.Features {
		if _, known := terrainFeatureProfiles[f.Type]; !known {
			add("feature %d: unknown type %q", i+1, f.Type)
		}
		if f.At < 0.1 || f.At > 0.9 {
			add("feature %d: at %.2f must be between 0.1 and 0.9", i+1, f.At)
		}
		if f.Width < 5 || f.Width > 60 || f.Width > def.Length*0.8 {
			add("feature %d: width %.1f outside 5..min(60, 80%% level length)", i+1, f.Width)
		}
		if f.Height < 0.2 || f.Height > 8 {
			add("feature %d: height %.1f outside 0.2..8 m", i+1, f.Height)
		}
		center, half := def.Length*f.At, f.Width/2
		if center-half < levelCourseMargin || center+half > def.Length-levelCourseMargin {
			add("feature %d: outside the course bounds", i+1)
		}
		if f.Type == "quicksand" {
			friction, drag := f.Friction, f.Drag
			if friction == 0 {
				friction = 0.38
			}
			if drag == 0 {
				drag = 2.0
			}
			if friction < 0.1 || friction > 1.5 || drag < 0.1 || drag > 6 {
				add("feature %d: quicksand friction must be 0.1..1.5 and drag 0.1..6", i+1)
			}
		} else if f.Friction != 0 || f.Drag != 0 {
			add("feature %d: friction and drag can only be set on quicksand", i+1)
		}
	}

	if len(def.Ramps) > maxRamps {
		add("at most %d ramps", maxRamps)
	}
	for i, r := range def.Ramps {
		switch {
		case r.At < 0.1 || r.At > 0.8:
			add("ramp %d: at %.2f must be between 0.1 and 0.8", i+1, r.At)
		case r.Rise < 0.3 || r.Rise > 6:
			add("ramp %d: rise %.2f must be between 0.3 and 6 m", i+1, r.Rise)
		case r.Run < 2 || r.Run > 24:
			add("ramp %d: run %.2f must be between 2 and 24 m", i+1, r.Run)
		case r.Fall < 0 || r.Fall > 10:
			add("ramp %d: fall %.2f must be between 0 and 10 m", i+1, r.Fall)
		case r.Angle() > maxRampAngle:
			add("ramp %d: steeper than 45 degrees", i+1)
		case r.End(def.Length) > def.Length-rampClearEnd:
			add("ramp %d: ends too close to the finish", i+1)
		}
		for j, o := range def.Ramps {
			if j >= i {
				break
			}
			if r.Foot(def.Length) < o.End(def.Length)+rampGap && o.Foot(def.Length) < r.End(def.Length)+rampGap {
				add("ramp %d: overlaps another ramp", i+1)
				break
			}
		}
		for _, g := range gaps {
			if r.Foot(def.Length) < g.x1+4 && g.x0-4 < r.End(def.Length) {
				add("ramp %d: within 4 m of gap %d", i+1, g.i+1)
				break
			}
		}
	}
	if len(errs) == 0 {
		if _, roverErrs := PlaytestDesign(def); len(roverErrs) > 0 {
			add("rules and parts kit cannot build a legal rover within credits: %s", strings.Join(roverErrs, "; "))
		}
	}
	return errs
}

// PlaytestDesign picks a legal rover for a level, from its kit and under its
// budget and lander rules. It lets the editor playtest every level without
// hand-building a rover first.
func PlaytestDesign(def LevelDef) (Design, []string) {
	row := func(ks ...Kind) []Cell {
		var c []Cell
		for i, k := range ks {
			c = append(c, Cell{i, 0, k})
		}
		return c
	}
	with := func(cells []Cell, extra ...Cell) Design {
		return Design{Cells: append(cells, extra...)}
	}
	M, F, W, A := KMotor, KFrame, KWheel, KMast
	candidates := []Design{
		StarterDesign(),
		with(row(M, M), Cell{0, 1, A}),
		with(row(M, F, M), Cell{1, 1, A}),
		with(row(M, F, F, M), Cell{1, 1, A}),
		with(row(M, F, F, F, M), Cell{1, 1, F}, Cell{2, 1, A}),
		with(row(M, F, M, F, M), Cell{1, 1, F}, Cell{2, 1, A}, Cell{3, 1, F}),
		with(row(W, F, F, F, F, F, M), Cell{3, 1, A}),
		with(row(M, F, F, F, F, F, M), Cell{1, 1, F}, Cell{2, 1, F}, Cell{3, 1, A}, Cell{4, 1, F}, Cell{5, 1, F}),
		with(row(W, F, F, F, F, F, M), Cell{1, 1, F}, Cell{2, 1, F}, Cell{3, 1, A}, Cell{4, 1, F}, Cell{5, 1, F}),
		with(row(M, M, F, F, F, F, M, M), Cell{1, 1, F}, Cell{2, 1, F}, Cell{3, 1, F}, Cell{4, 1, A}, Cell{5, 1, F}, Cell{6, 1, F}),
		// Minimal fallbacks: a motor wheel and a mast are enough to build a
		// legal rover when a kit or small budget excludes the larger designs.
		{Cells: []Cell{{0, 0, KMotor}, {0, 1, KMast}}},
		{Cells: []Cell{{0, 0, KGripMotor}, {0, 1, KMast}}},
	}
	var first []string
	for _, d := range candidates {
		errs := d.Validate(def.Credits)
		errs = append(errs, RuleProblems(def, d)...)
		if len(errs) == 0 {
			return d, nil
		}
		if first == nil {
			first = errs
		}
	}
	if len(first) == 0 {
		first = []string{"no legal rover fits this kit"}
	}
	return Design{}, first
}

// cloneDef preserves the authored level and isolates its mutable lists/maps.
func cloneDef(d LevelDef) LevelDef {
	c := d
	c.Mix = d.Mix
	if d.Kit != nil {
		c.Kit = make(map[Kind]int, len(d.Kit))
		for k, n := range d.Kit {
			c.Kit[k] = n
		}
	}
	c.Gaps = append([]Gap(nil), d.Gaps...)
	c.Ramps = append([]Ramp(nil), d.Ramps...)
	c.Features = append([]TerrainFeature(nil), d.Features...)
	c.SamplePoints = append([]SamplePoint(nil), d.SamplePoints...)
	return c
}
