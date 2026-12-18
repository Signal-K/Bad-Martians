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

// Reward is what a mission pays out on completion.
type Reward struct {
	Credits   int    `json:"credits"`
	FreeRetry int    `json:"free_retry"`
	Unlocks   []Kind `json:"unlocks,omitempty"` // part keys unlocked on first clear
}

func validateReward(r Reward) error {
	if r.Credits < 0 || r.FreeRetry < 0 || r.Credits > 50 || r.FreeRetry > 5 {
		return fmt.Errorf("reward out of range: %+v", r)
	}
	if len(r.Unlocks) > 2 {
		return fmt.Errorf("reward unlocks at most 2 parts: %+v", r.Unlocks)
	}
	seen := map[Kind]bool{}
	for _, k := range r.Unlocks {
		if _, ok := PartOf(k); !ok {
			return fmt.Errorf("reward unlocks unknown part %q", k)
		}
		if k == KMast {
			return fmt.Errorf("reward cannot unlock the mast: every rover carries one")
		}
		if seen[k] {
			return fmt.Errorf("reward unlocks %s twice", k)
		}
		seen[k] = true
	}
	return nil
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

func missionIsAuthored(date string) bool { _, ok := MissionFor(date); return ok }

type missionFile struct {
	Date   string        `json:"date"`
	Title  string        `json:"title"`
	Story  string        `json:"story"`
	Reward Reward        `json:"reward"`
	Level  levelDocument `json:"level"`
}

type dailyRotationFile struct {
	Slot   int           `json:"slot"`
	Title  string        `json:"title"`
	Story  string        `json:"story"`
	Reward Reward        `json:"reward,omitempty"`
	Level  levelDocument `json:"level"`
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
	if err := validateReward(f.Reward); err != nil {
		return Mission{}, err
	}
	def, err := f.Level.levelDef()
	if err != nil {
		return Mission{}, fmt.Errorf("level: %w", err)
	}
	if errs := ValidateLevel(def); len(errs) > 0 {
		return Mission{}, fmt.Errorf("level: %s", strings.Join(errs, "; "))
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
		if err := validateReward(f.Reward); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		def, err := f.Level.levelDef()
		if err != nil {
			return nil, fmt.Errorf("%s level: %w", name, err)
		}
		if errs := ValidateLevel(def); len(errs) > 0 {
			return nil, fmt.Errorf("%s level: %s", name, strings.Join(errs, "; "))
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
