package game

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"sort"
	"strings"
	"time"
)

//go:embed data/levels/*.json data/missions/*.json data/daily_rotation/*.json
var dataFS embed.FS

// Biomes are the terrain families a level can declare.
var Biomes = []string{"plains", "dunes", "boulders", "ridge", "crater", "ice"}

type levelFile struct {
	ID             int                  `json:"id"`
	Name           string               `json:"name"`
	Blurb          string               `json:"blurb"`
	Biome          string               `json:"biome"`
	Body           string               `json:"body,omitempty"`
	Gravity        float64              `json:"gravity,omitempty"`
	Length         float64              `json:"length"`
	Seed           uint64               `json:"seed"`
	Credits        int                  `json:"credits"`
	Par            float64              `json:"par"`
	Hill           float64              `json:"hill"`
	Traction       float64              `json:"traction"`
	Mix            map[string]float64   `json:"mix"`
	Gaps           int                  `json:"gaps,omitempty"`
	GapWidth       float64              `json:"gap_width,omitempty"`
	MaxWidth       int                  `json:"max_width,omitempty"`
	MaxParts       int                  `json:"max_parts,omitempty"`
	MaxMotor       int                  `json:"max_motors,omitempty"`
	StuntsRequired int                  `json:"stunts_required,omitempty"`
	Ramps          []rampFile           `json:"ramps,omitempty"`
	Features       []terrainFeatureFile `json:"features,omitempty"`
}

type terrainFeatureFile struct {
	Type     string  `json:"type"`
	At       float64 `json:"at"`
	Width    float64 `json:"width"`
	Height   float64 `json:"height"`
	Friction float64 `json:"friction,omitempty"`
	Drag     float64 `json:"drag,omitempty"`
}

// rampFile is a launch ramp in a level file (see Ramp).
type rampFile struct {
	At   float64 `json:"at"`
	Rise float64 `json:"rise"`
	Run  float64 `json:"run"`
	Fall float64 `json:"fall,omitempty"`
}

// Reward is what a mission pays out on completion.
type Reward struct {
	Credits   int `json:"credits"`
	FreeRetry int `json:"free_retry"`
}

// Mission is a hand-authored level with a date and a reward.
type Mission struct {
	Date  string
	Title string
	Story string
	Reward
	Level LevelDef
}

// DailyAuthoredStart is the first date whose calendar entry must come from a
// hand-authored mission file. Earlier dates use a deterministic rotation of
// five reusable terrain designs; they do not imply a historical completion.
const DailyAuthoredStart = "2026-12-11"

// DailyRotationAnchor makes the five designs land in the requested order for
// Dec 6–10, 2026, and keeps every earlier date deterministic as well.
const DailyRotationAnchor = "2026-12-06"

// DailyMissionFor is the shared calendar/play resolver. Before the authored
// schedule begins, it rotates through five authored terrain missions and gives
// each date its own stable progress ID. From the boundary onward only a real
// authored entry is returned; gaps remain unscheduled.
func DailyMissionFor(date string) (Mission, bool) {
	day, err := time.Parse("2006-01-02", date)
	if err != nil {
		return Mission{}, false
	}
	if date >= DailyAuthoredStart {
		return MissionFor(date)
	}
	anchor, _ := time.Parse("2006-01-02", DailyRotationAnchor)
	idx := int(day.Sub(anchor)/(24*time.Hour)) % len(DailyRotations)
	if idx < 0 {
		idx += len(DailyRotations)
	}
	m := DailyRotations[idx]
	m.Date = date
	// YYYYMMDD-derived IDs keep save records unique by date and stable across
	// reloads while preserving each player's existing daily completion state.
	dateID := 0
	for _, c := range date {
		if c != '-' {
			dateID = dateID*10 + int(c-'0')
		}
	}
	m.Level.ID = dateID + 100_000_000
	return m, true
}

type missionFile struct {
	Date   string    `json:"date"`
	Title  string    `json:"title"`
	Story  string    `json:"story"`
	Reward Reward    `json:"reward"`
	Level  levelFile `json:"level"`
}

type dailyRotationFile struct {
	Slot   int       `json:"slot"`
	Title  string    `json:"title"`
	Story  string    `json:"story"`
	Reward Reward    `json:"reward,omitempty"`
	Level  levelFile `json:"level"`
}

// ParseLevel decodes and validates one level file. Unknown fields are errors,
// so a typo in a hand-written file is caught rather than ignored.
func ParseLevel(data []byte) (LevelDef, error) {
	var f levelFile
	if err := strictJSON(data, &f); err != nil {
		return LevelDef{}, err
	}
	return f.def()
}

// ParseMission decodes and validates one mission file.
func ParseMission(data []byte) (Mission, error) {
	var f missionFile
	if err := strictJSON(data, &f); err != nil {
		return Mission{}, err
	}
	if _, err := time.Parse("2006-01-02", f.Date); err != nil {
		return Mission{}, fmt.Errorf("date %q: want YYYY-MM-DD", f.Date)
	}
	if strings.TrimSpace(f.Title) == "" {
		return Mission{}, fmt.Errorf("title is required")
	}
	if f.Reward.Credits < 0 || f.Reward.FreeRetry < 0 || f.Reward.Credits > 50 || f.Reward.FreeRetry > 5 {
		return Mission{}, fmt.Errorf("reward out of range: %+v", f.Reward)
	}
	def, err := f.Level.def()
	if err != nil {
		return Mission{}, fmt.Errorf("level: %w", err)
	}
	return Mission{Date: f.Date, Title: f.Title, Story: f.Story, Reward: f.Reward, Level: def}, nil
}

func strictJSON(data []byte, v any) error {
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return fmt.Errorf("trailing data after the JSON object")
	}
	return nil
}

func (f levelFile) def() (LevelDef, error) {
	d := LevelDef{ID: f.ID, Name: f.Name, Blurb: f.Blurb, Biome: f.Biome, Body: f.Body, Length: f.Length,
		Seed: f.Seed, Credits: f.Credits, Par: f.Par, Hill: f.Hill, Traction: f.Traction,
		Gaps: f.Gaps, GapWidth: f.GapWidth, MaxWidth: f.MaxWidth, MaxParts: f.MaxParts, MaxMotor: f.MaxMotor,
		Gravity: f.Gravity, StuntsRequired: f.StuntsRequired}
	if err := f.addRamps(&d); err != nil {
		return d, err
	}
	switch {
	case f.ID <= 0:
		return d, fmt.Errorf("id must be positive")
	case strings.TrimSpace(f.Name) == "":
		return d, fmt.Errorf("level %d: name is required", f.ID)
	case f.Length < 40 || f.Length > 400:
		return d, fmt.Errorf("level %d: length %.0f outside 40..400 m", f.ID, f.Length)
	case f.Credits < 4 || f.Credits > 60:
		return d, fmt.Errorf("level %d: credits %d outside 4..60", f.ID, f.Credits)
	case f.Par <= 0:
		return d, fmt.Errorf("level %d: par must be positive", f.ID)
	case f.Hill < 0 || f.Hill > 8:
		return d, fmt.Errorf("level %d: hill %.1f outside 0..8 m", f.ID, f.Hill)
	case f.Gravity < 0 || f.Gravity > 12:
		return d, fmt.Errorf("level %d: gravity %.1f outside 0..12 m/s²", f.ID, f.Gravity)
	case f.StuntsRequired < 0 || f.StuntsRequired > 12:
		return d, fmt.Errorf("level %d: stunts_required %d outside 0..12", f.ID, f.StuntsRequired)
	}
	switch {
	case f.Gaps < 0 || f.Gaps > 6:
		return d, fmt.Errorf("level %d: gaps %d outside 0..6", f.ID, f.Gaps)
	case f.GapWidth < 0 || f.GapWidth > 6:
		return d, fmt.Errorf("level %d: gap_width %.1f outside 0..6 m", f.ID, f.GapWidth)
	case f.MaxWidth < 0 || f.MaxWidth > GridW:
		return d, fmt.Errorf("level %d: max_width %d outside 0..%d", f.ID, f.MaxWidth, GridW)
	case f.MaxMotor < 0 || f.MaxMotor > 12:
		return d, fmt.Errorf("level %d: max_motors %d outside 0..12", f.ID, f.MaxMotor)
	case f.MaxParts < 0 || (f.MaxParts > 0 && f.MaxParts < 3):
		return d, fmt.Errorf("level %d: max_parts %d must be 0 or at least 3", f.ID, f.MaxParts)
	}
	if d.Traction == 0 {
		d.Traction = 1
	}
	if d.Traction < 0.3 || d.Traction > 2 {
		return d, fmt.Errorf("level %d: traction %.2f outside 0.3..2", f.ID, d.Traction)
	}
	ok := false
	for _, b := range Biomes {
		ok = ok || b == f.Biome
	}
	if !ok {
		return d, fmt.Errorf("level %d: biome %q not one of %v", f.ID, f.Biome, Biomes)
	}
	if _, known := Bodies[f.Body]; f.Body != "" && !known {
		return d, fmt.Errorf("level %d: body %q is not a known world", f.ID, f.Body)
	}
	total := 0.0
	for k, w := range f.Mix {
		c, known := ClassFromKey(k)
		if !known {
			return d, fmt.Errorf("level %d: unknown class %q in mix", f.ID, k)
		}
		if w < 0 {
			return d, fmt.Errorf("level %d: negative weight for %q", f.ID, k)
		}
		d.Mix[c] = w
		total += w
	}
	if total <= 0 {
		return d, fmt.Errorf("level %d: mix needs at least one positive weight", f.ID)
	}
	if len(f.Features) > 16 {
		return d, fmt.Errorf("level %d: at most 16 terrain features", f.ID)
	}
	for i, feature := range f.Features {
		if _, known := terrainFeatureProfiles[feature.Type]; !known {
			return d, fmt.Errorf("level %d feature %d: unknown type %q", f.ID, i+1, feature.Type)
		}
		if feature.At < 0.1 || feature.At > 0.9 {
			return d, fmt.Errorf("level %d feature %d: at %.2f must be between 0.1 and 0.9", f.ID, i+1, feature.At)
		}
		if feature.Width < 5 || feature.Width > 60 || feature.Width > f.Length*0.8 {
			return d, fmt.Errorf("level %d feature %d: width %.1f outside 5..min(60, 80%% level length)", f.ID, i+1, feature.Width)
		}
		if feature.Height < 0.2 || feature.Height > 8 {
			return d, fmt.Errorf("level %d feature %d: height %.1f outside 0.2..8 m", f.ID, i+1, feature.Height)
		}
		friction, drag := feature.Friction, feature.Drag
		if feature.Type == "quicksand" {
			if friction == 0 {
				friction = 0.38
			}
			if drag == 0 {
				drag = 2.0
			}
			if friction < 0.1 || friction > 1.5 || drag < 0.1 || drag > 6 {
				return d, fmt.Errorf("level %d feature %d: quicksand friction must be 0.1..1.5 and drag 0.1..6", f.ID, i+1)
			}
		} else if friction != 0 || drag != 0 {
			return d, fmt.Errorf("level %d feature %d: friction and drag can only be set on quicksand", f.ID, i+1)
		}
		d.Features = append(d.Features, TerrainFeature{Type: feature.Type, At: feature.At, Width: feature.Width, Height: feature.Height, Friction: friction, Drag: drag})
	}
	return d, nil
}

// LoadLevels reads every level file in fsys (data/levels), sorted by id, and
// requires ids to run 1..n so progress can index by id.
func LoadLevels(fsys fs.FS) ([]LevelDef, error) {
	names, err := fs.Glob(fsys, "data/levels/*.json")
	if err != nil || len(names) == 0 {
		return nil, fmt.Errorf("no level files found")
	}
	var defs []LevelDef
	for _, n := range names {
		b, err := fs.ReadFile(fsys, n)
		if err != nil {
			return nil, err
		}
		d, err := ParseLevel(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		defs = append(defs, d)
	}
	sort.Slice(defs, func(i, j int) bool { return defs[i].ID < defs[j].ID })
	for i, d := range defs {
		if d.ID != i+1 {
			return nil, fmt.Errorf("level ids must run 1..%d without gaps; found %d at position %d", len(defs), d.ID, i+1)
		}
	}
	return defs, nil
}

// LoadMissions reads every mission file in fsys (data/missions), sorted by
// date. Dates and level ids must be unique, and mission level ids must not
// collide with the campaign (they start at 100).
func LoadMissions(fsys fs.FS) ([]Mission, error) {
	names, _ := fs.Glob(fsys, "data/missions/*.json")
	var ms []Mission
	dates, ids := map[string]string{}, map[int]string{}
	for _, n := range names {
		b, err := fs.ReadFile(fsys, n)
		if err != nil {
			return nil, err
		}
		m, err := ParseMission(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		if m.Level.ID < 100 {
			return nil, fmt.Errorf("%s: mission level id %d must be 100 or more", n, m.Level.ID)
		}
		if p, dup := dates[m.Date]; dup {
			return nil, fmt.Errorf("%s: date %s already used by %s", n, m.Date, p)
		}
		if p, dup := ids[m.Level.ID]; dup {
			return nil, fmt.Errorf("%s: level id %d already used by %s", n, m.Level.ID, p)
		}
		dates[m.Date], ids[m.Level.ID] = n, n
		ms = append(ms, m)
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].Date < ms[j].Date })
	return ms, nil
}

// Today is the player's local date (YYYY-MM-DD) used to pick the daily mission,
// so a new mission starts at midnight where the player is. In the browser,
// Local is the browser's own UTC offset. Tests replace it so scenes stay
// deterministic.
var Today = localToday

func localToday() string { return time.Now().Format("2006-01-02") }

// CurrentMission is today's mission, or the most recent earlier one. When none
// has started yet, ok is false and next is the first upcoming mission, if any.
func CurrentMission() (m Mission, ok bool, next *Mission) {
	today := Today()
	for i, c := range Missions {
		if c.Date <= today {
			m, ok = c, true
		} else if next == nil {
			next = &Missions[i]
		}
	}
	if ok {
		next = nil
	}
	return
}

// MissionFor returns the mission for a date (YYYY-MM-DD), if one is authored.
func MissionFor(date string) (Mission, bool) {
	for _, m := range Missions {
		if m.Date == date {
			return m, true
		}
	}
	return Mission{}, false
}

// Obstacle is the visible obstacle load of a level, 0..1: how much of the
// course is rocky and how steep it is.
func (d LevelDef) Obstacle() float64 {
	total := 0.0
	for _, w := range d.Mix {
		total += w
	}
	rock := d.Mix[BigRock] / total
	sand := d.Mix[Sand] / total
	hill := d.Hill / 4
	if hill > 1 {
		hill = 1
	}
	return 0.4*hill + 0.35*rock + 0.25*sand
}

// Difficulty is the weighted average of obstacle load, length and slipperiness.
func (d LevelDef) Difficulty() float64 {
	length := d.Length / 180
	if length > 1 {
		length = 1
	}
	slip := 2 - d.Traction
	if slip < 0 {
		slip = 0
	}
	if slip > 1 {
		slip = 1
	}
	return 0.6*d.Obstacle() + 0.25*length + 0.15*slip
}

func loadDailyRotation(fsys fs.FS) ([]Mission, error) {
	names, err := fs.Glob(fsys, "data/daily_rotation/*.json")
	if err != nil || len(names) != 5 {
		return nil, fmt.Errorf("daily rotation needs exactly five mission files")
	}
	type slotMission struct {
		slot    int
		mission Mission
	}
	loaded := make([]slotMission, 0, len(names))
	seenSlots, seenIDs := map[int]bool{}, map[int]bool{}
	for _, name := range names {
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		var f dailyRotationFile
		if err := strictJSON(b, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if f.Slot < 1 || f.Slot > 5 || seenSlots[f.Slot] {
			return nil, fmt.Errorf("%s: rotation slot must be unique and from 1 to 5", name)
		}
		if strings.TrimSpace(f.Title) == "" || strings.TrimSpace(f.Story) == "" {
			return nil, fmt.Errorf("%s: title and story are required", name)
		}
		if f.Reward.Credits < 0 || f.Reward.FreeRetry < 0 || f.Reward.Credits > 50 || f.Reward.FreeRetry > 5 {
			return nil, fmt.Errorf("%s: reward out of range: %+v", name, f.Reward)
		}
		def, err := f.Level.def()
		if err != nil {
			return nil, fmt.Errorf("%s level: %w", name, err)
		}
		if def.ID < 200 || seenIDs[def.ID] {
			return nil, fmt.Errorf("%s: daily rotation level ids must be unique and at least 200", name)
		}
		seenSlots[f.Slot], seenIDs[def.ID] = true, true
		loaded = append(loaded, slotMission{slot: f.Slot, mission: Mission{Title: f.Title, Story: f.Story, Reward: f.Reward, Level: def}})
	}
	sort.Slice(loaded, func(i, j int) bool { return loaded[i].slot < loaded[j].slot })
	missions := make([]Mission, len(loaded))
	for i := range loaded {
		missions[i] = loaded[i].mission
	}
	return missions, nil
}

func mustLoad() ([]LevelDef, []Mission, []Mission) {
	defs, err := LoadLevels(dataFS)
	if err != nil {
		panic("levels: " + err.Error())
	}
	ms, err := LoadMissions(dataFS)
	if err != nil {
		panic("missions: " + err.Error())
	}
	rotation, err := loadDailyRotation(dataFS)
	if err != nil {
		panic("daily rotation: " + err.Error())
	}
	return defs, ms, rotation
}

// LevelDefs is the campaign, loaded from data/levels at startup. Missions are
// the dated, hand-authored extras from data/missions.
var LevelDefs, Missions, DailyRotations = mustLoad()

// Ramp limits, so a typo cannot make an impossible or unfair jump.
const (
	maxRamps     = 4
	maxRampAngle = 45 * math.Pi / 180
	rampGap      = 6.0  // metres of ground between two ramps
	rampClearEnd = 10.0 // a ramp's landing ends this far before the finish
)

// addRamps validates the file's ramps and adds them to d.
func (f levelFile) addRamps(d *LevelDef) error {
	if len(f.Ramps) > maxRamps {
		return fmt.Errorf("level %d: at most %d ramps", f.ID, maxRamps)
	}
	for i, r := range f.Ramps {
		rp := Ramp{At: r.At, Rise: r.Rise, Run: r.Run, Fall: r.Fall}
		switch {
		case r.At < 0.1 || r.At > 0.8:
			return fmt.Errorf("level %d ramp %d: at %.2f must be between 0.1 and 0.8", f.ID, i+1, r.At)
		case r.Rise < 0.3 || r.Rise > 6:
			return fmt.Errorf("level %d ramp %d: rise %.2f must be between 0.3 and 6 m", f.ID, i+1, r.Rise)
		case r.Run < 2 || r.Run > 24:
			return fmt.Errorf("level %d ramp %d: run %.2f must be between 2 and 24 m", f.ID, i+1, r.Run)
		case r.Fall < 0 || r.Fall > 10:
			return fmt.Errorf("level %d ramp %d: fall %.2f must be between 0 and 10 m", f.ID, i+1, r.Fall)
		case rp.Angle() > maxRampAngle:
			return fmt.Errorf("level %d ramp %d: steeper than 45 degrees", f.ID, i+1)
		case rp.End(f.Length) > f.Length-rampClearEnd:
			return fmt.Errorf("level %d ramp %d: ends too close to the finish", f.ID, i+1)
		}
		for _, o := range d.Ramps {
			if rp.Foot(f.Length) < o.End(f.Length)+rampGap && o.Foot(f.Length) < rp.End(f.Length)+rampGap {
				return fmt.Errorf("level %d ramp %d: overlaps another ramp", f.ID, i+1)
			}
		}
		d.Ramps = append(d.Ramps, rp)
	}
	return nil
}
