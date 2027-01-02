package game

import (
	"encoding/json"
	"fmt"
	"math/bits"
	"sort"
	"strings"

	"github.com/signal-k/haphazard-martians/engine"
)

// Session is the data that travels between scenes for one attempt at a level.
type Session struct {
	Level              *Level
	Labels             map[int]Class // segment index -> player's review label
	Design             Design
	emitted            map[int]Class     // labels already sent to the host
	Reward             int               // extra parts credits from a mission's reward
	Exp                *Expedition       // set when this attempt is part of an expedition
	Tut                *Tutorial         // first-time guided build and drive; nil when off
	Name               string            // the rover's name, given at launch
	Spare              Kind              // part salvaged on the mission before: its credits add to the budget
	Lesson             int               // 1-based Shape school lesson; 0 outside the school
	TrainingComparison int               // 1-based comparison lesson for return navigation; never changes physics
	Preview            *takeOnPreviewArg // isolated agent-authored TakeOn playtest; not player state
	Stock              map[Kind]int      // reusable daily salvage, loaded from the per-date ledger
	DailyDate          string            // the calendar entry this attempt started from, if any

	// Last is why the last drive failed, shown in the bay with the parts to
	// blame (LastCells) until the player changes the design it was about.
	Last       Cause
	LastCells  []Cell
	lastDesign string
}

// NoteFailure keeps why run failed so the bay can explain it; a win clears it.
func (s *Session) NoteFailure(r *Run) {
	s.Last, s.LastCells, s.lastDesign = Cause{}, nil, ""
	if r.Outcome == Won || (r.Outcome == Running && !r.IsStuck()) {
		return
	}
	s.Last = r.Diagnose()
	for _, i := range s.Last.Culprits {
		s.LastCells = append(s.LastCells, r.Rover.Cells[i])
	}
	s.lastDesign = designKey(s.Design)
}

// LastFailure is the last drive's cause while the design is still the one
// that failed; empty once the player has changed it.
func (s *Session) LastFailure() (Cause, []Cell) {
	if s.Last.Empty() || designKey(s.Design) != s.lastDesign {
		return Cause{}, nil
	}
	return s.Last, s.LastCells
}

func designKey(d Design) string {
	c := append([]Cell(nil), d.Cells...)
	sort.Slice(c, func(i, j int) bool { return c[i].Y*GridW+c[i].X < c[j].Y*GridW+c[j].X })
	return fmt.Sprint(c)
}

func NewSession(l *Level) *Session {
	return &Session{Level: l, Labels: map[int]Class{}, emitted: map[int]Class{}}
}

// NewSessionFor starts a session that remembers the player's earlier reviews of
// this level, so credits earned by reviewing carry into new builds.
func NewSessionFor(h engine.Host, l *Level) *Session {
	s := NewSession(l)
	for seg, c := range LoadProgress(h).Labels[l.ID] {
		s.Labels[seg], s.emitted[seg] = Class(c), Class(c)
	}
	// Every mission's bay starts empty: the player builds the rover. A
	// first-time player is walked through it step by step.
	if l.ID == LevelDefs[0].ID && !TutorialDone(h) {
		s.Tut = &Tutorial{}
	}
	return s
}

// Bonus is the extra parts budget earned by reviewing: +1 per label, +2 more
// when a gold-standard segment is labelled correctly.
func (s *Session) Bonus() int {
	b := 0
	for i, c := range s.Labels {
		b++
		if i >= 0 && i < len(s.Level.Segments) && s.Level.Segments[i].Gold && s.Level.Segments[i].Class == c {
			b += 2
		}
	}
	return b
}

// StockValue covers only matching parts actually fitted. Removing a
// part puts it back in stock and never mints wallet credits.
func (s *Session) StockValue() int {
	total := 0
	for k, n := range s.Stock {
		if p, ok := PartOf(k); ok {
			total += p.Cost * min(n, countPart(s.Design, k))
		}
	}
	return total
}

// Budget is the credits a rover may cost, including the shared expedition budget.
func (s *Session) Budget() int {
	if s.Exp != nil {
		return s.Exp.Credits
	}
	return s.Level.Credits + s.Reward + s.Bonus() + s.SpareCredits() + s.StockValue()
}

// SpareCredits is what the part salvaged on the previous mission is worth.
func (s *Session) SpareCredits() int {
	if s.Spare == "" {
		return 0
	}
	p, _ := PartOf(s.Spare)
	return p.Cost
}

// CanAdd is a placement affordance, not a stock or credit balance. The
// one Navcam is an architectural requirement; all other parts are unlimited.
func (s *Session) CanAdd(k Kind) int {
	if _, ok := PartOf(k); !ok {
		return 0
	}
	return GridW * GridH
}
func (s *Session) Fits() bool { return true }
func (s *Session) Problems() []string {
	errs := s.Design.Validate(int(^uint(0) >> 1))
	return append(errs, PayloadProblems(s.Level, s.Design)...)
}

// PayloadProblems is shared by build/launch and the authoritative replay gate.
func PayloadProblems(l *Level, d Design) []string {
	n := countPart(d, KFlagPayload)
	if l.FlagRequired && n != 1 {
		return []string{"Load the flag payload above a frame"}
	}
	if !l.FlagRequired && n != 0 {
		return []string{"Remove the flag payload: this mission does not need it"}
	}
	return nil
}

// SubmitReview sends the labels like SubmitLabels, then one "review" event
// with every label of the strip, so the host can keep the whole review with
// its photos (named with stamp by the archived review prototype).
func (s *Session) SubmitReview(h engine.Host, stamp string) {
	s.SubmitLabels(h)
	type label struct {
		Segment int     `json:"segment"`
		X0      float64 `json:"x0"`
		X1      float64 `json:"x1"`
		Class   string  `json:"class"`
		Gold    bool    `json:"gold"`
		Correct bool    `json:"correct"`
	}
	labels := []label{}
	for i := range s.Level.Segments {
		c, ok := s.Labels[i]
		if !ok {
			continue
		}
		seg := s.Level.Segments[i]
		labels = append(labels, label{i, seg.X0, seg.X1, c.Info().Key, seg.Gold, seg.Gold && seg.Class == c})
	}
	p, _ := json.Marshal(map[string]any{
		"level": s.Level.ID, "seed": s.Level.Seed, "segments": len(s.Level.Segments),
		"labels": labels, "stamp": stamp,
	})
	h.Emit("review", p)
}

// SubmitLabels sends each new or changed label to the host and remembers the
// labels in the player's progress.
func (s *Session) SubmitLabels(h engine.Host) {
	for i, c := range s.Labels {
		if prev, ok := s.emitted[i]; ok && prev == c {
			continue
		}
		s.emitted[i] = c
		seg := s.Level.Segments[i]
		p, _ := json.Marshal(map[string]any{
			"level": s.Level.ID, "segment": i, "x0": seg.X0, "x1": seg.X1,
			"class": c.Info().Key, "gold": seg.Gold,
			"correct": seg.Gold && seg.Class == c,
		})
		h.Emit("label", p)
	}
	prog := LoadProgress(h)
	if prog.Labels == nil {
		prog.Labels = map[int]map[int]int{}
	}
	m := map[int]int{}
	for i, c := range s.Labels {
		m[i] = int(c)
	}
	prog.Labels[s.Level.ID] = m
	prog.Save(h)
}

// RulesVersion is the current star and objective rules. Older saves are
// migrated when they load: earned stars become equivalent objective bits.
const RulesVersion = 2

// NormalizeObjectives keeps only the three defined objective bits.
func NormalizeObjectives(mask int) int { return mask & (StarFinish | StarGoal | StarPar) }

// StarCount is how many independent star objectives a bit mask earns.
func StarCount(mask int) int { return bits.OnesCount(uint(NormalizeObjectives(mask))) }

type LevelProgress struct {
	Stars      int     `json:"stars"`
	Best       float64 `json:"best"`                 // fastest winning time
	Score      int     `json:"score"`                // best score
	Objectives int     `json:"objectives,omitempty"` // earned StarFinish, StarGoal, StarPar bits
}

// Progress is the player's saved campaign state.
type DailyClear struct {
	Day string `json:"day"`
	At  string `json:"at"`
}

type Progress struct {
	TrainingTrials   map[int]TrainingStats `json:"training_trials,omitempty"`
	TrainingVerified map[int]bool          `json:"training_verified,omitempty"`
	Levels           map[int]LevelProgress `json:"levels"`
	Labels           map[int]map[int]int   `json:"labels"` // level -> segment -> class

	BestExpedition    int                        `json:"best_expedition"`
	Launched          int                        `json:"launched"` // rovers sent out; picks the next suggested name
	FreeRetries       int                        `json:"free_retries,omitempty"`
	DailyCompletions  map[string]DailyClear      `json:"daily_completions,omitempty"`
	ClaimedMissions   map[string]bool            `json:"claimed_missions,omitempty"`
	DailyCredits      int                        `json:"daily_credits,omitempty"`
	Scrapbook         map[string]RoverCard       `json:"scrapbook,omitempty"`
	DailyRovers       map[string]savedDailyRover `json:"daily_rovers,omitempty"`
	DailySalvage      map[string]Kind            `json:"daily_salvage,omitempty"`
	DailyCreditGrants map[string]int             `json:"daily_credit_grants,omitempty"`
	UnlockedParts     []Kind                     `json:"unlocked_parts,omitempty"` // part keys owned, in Parts order
	RulesVersion      int                        `json:"rules_version,omitempty"`
}

const dailyBaseCredits = 2

var starterPartKinds = []Kind{KFrame, KWheel, KMotor, KMast}

// HasPart reports whether the player owns part k. The four starter parts are
// always owned; missions lend other parts through their kits until unlocked.
func (p *Progress) HasPart(k Kind) bool {
	if _, ok := PartOf(k); !ok {
		return false
	}
	for _, base := range starterPartKinds {
		if k == base {
			return true
		}
	}
	if p != nil {
		if k == KGripMotor && p.TrainingCount(true) == TrainingFlatCount {
			return true
		}
		for _, u := range p.UnlockedParts {
			if u == k {
				return true
			}
		}
	}
	return false
}

// UnlockPart records a newly owned part key and reports whether it was new.
func (p *Progress) UnlockPart(k Kind) bool {
	if p == nil || p.HasPart(k) {
		return false
	}
	if _, ok := PartOf(k); !ok {
		return false
	}
	p.UnlockedParts = append(p.UnlockedParts, k)
	return true
}

func (p *Progress) normalizeUnlocked() {
	set := map[Kind]bool{}
	for _, k := range starterPartKinds {
		set[k] = true
	}
	for _, k := range p.UnlockedParts {
		if _, ok := PartOf(k); ok {
			set[k] = true
		}
	}
	p.UnlockedParts = p.UnlockedParts[:0]
	for _, part := range Parts {
		if set[part.Kind] {
			p.UnlockedParts = append(p.UnlockedParts, part.Kind)
		}
	}
}

const progressKey = "hm.progress"

func LoadProgress(h engine.Host) *Progress {
	p := &Progress{Levels: map[int]LevelProgress{}, Labels: map[int]map[int]int{}}
	if b := h.Load(progressKey); b != nil {
		_ = json.Unmarshal(b, p)
		if p.Levels == nil {
			p.Levels = map[int]LevelProgress{}
		}
		if p.Labels == nil {
			p.Labels = map[int]map[int]int{}
		}
	}
	legacy := p.RulesVersion < RulesVersion
	for id, lp := range p.Levels {
		if legacy && lp.Objectives == 0 && lp.Stars > 0 {
			lp.Objectives = LegacyObjectives(lp.Stars)
		}
		lp.Objectives = NormalizeObjectives(lp.Objectives)
		if lp.Objectives > 0 {
			lp.Stars = max(lp.Stars, StarCount(lp.Objectives))
		}
		p.Levels[id] = lp
	}
	if legacy {
		p.RulesVersion = RulesVersion
	}
	p.normalizeUnlocked()
	return p
}

func (p *Progress) Save(h engine.Host) {
	p.RulesVersion = RulesVersion
	b, _ := json.Marshal(p)
	h.Save(progressKey, b)
}

func (p *Progress) Unlocked(id int) bool {
	return id == LevelDefs[0].ID || p.Levels[id-1].Stars >= 1
}

// RecordRun keeps the best objective bits, stars, time and score. Objective
// bits are unioned across attempts, and the saved star count includes every
// objective earned on any attempt.
func (p *Progress) RecordRun(id, stars, objectives int, t float64, score int) {
	cur := p.Levels[id]
	bits := NormalizeObjectives(objectives)
	if cur.Objectives == 0 && cur.Stars > 0 {
		bits |= LegacyObjectives(cur.Stars)
	}
	if bits != 0 {
		cur.Objectives = NormalizeObjectives(cur.Objectives | bits)
		cur.Stars = max(cur.Stars, StarCount(cur.Objectives), stars)
	} else if stars > cur.Stars {
		cur.Stars = stars
	}
	if cur.Stars > 0 && (cur.Best == 0 || t < cur.Best) {
		cur.Best = t
	}
	if score > cur.Score {
		cur.Score = score
	}
	p.Levels[id] = cur
}

// Span is how many grid columns a design covers.
func (d *Design) Span() int {
	if len(d.Cells) == 0 {
		return 0
	}
	lo, hi := GridW, -1
	for _, c := range d.Cells {
		lo, hi = min(lo, c.X), max(hi, c.X)
	}
	return hi - lo + 1
}

// RuleProblems is what breaks a level's lander rules: the bay width, the
// mission kit, the parts it can carry and the motors its power can drive.
func RuleProblems(def LevelDef, d Design) []string {
	var errs []string
	if w := def.BayWidth(); w < GridW {
		for _, c := range d.Cells {
			if c.X >= w {
				errs = append(errs, fmt.Sprintf("The lander bay is only %d columns wide", w))
				break
			}
		}
	}
	if def.Kit != nil {
		for _, p := range Parts {
			n := countPart(d, p.Kind)
			if n == 0 {
				continue
			}
			limit := def.Kit[p.Kind]
			if limit <= 0 {
				errs = append(errs, fmt.Sprintf("%s is not in this lander kit", p.Name))
			} else if n > limit {
				errs = append(errs, fmt.Sprintf("Lander kit has %d %s; this rover has %d", limit, partNoun(p.Kind, limit), n))
			}
		}
	}
	if def.MaxParts > 0 && len(d.Cells) > def.MaxParts {
		errs = append(errs, fmt.Sprintf("The lander carries %d parts; this rover has %d", def.MaxParts, len(d.Cells)))
	}
	if n := motorCount(d); def.MaxMotor > 0 && n > def.MaxMotor {
		errs = append(errs, fmt.Sprintf("Power for %d %s; this rover has %d", def.MaxMotor, partNoun(KMotor, def.MaxMotor), n))
	}
	return errs
}

func countPart(d Design, k Kind) int {
	n := 0
	for _, c := range d.Cells {
		if c.K == k {
			n++
		}
	}
	return n
}

func motorCount(d Design) int {
	n := 0
	for _, c := range d.Cells {
		if p, ok := PartOf(c.K); ok && p.Motor {
			n++
		}
	}
	return n
}

// KitLine is the mission's parts kit for the mission card, or "".
func KitLine(def LevelDef) string {
	if def.Kit == nil {
		return ""
	}
	var p []string
	for _, k := range def.KitParts() {
		n := def.Kit[k]
		p = append(p, fmt.Sprintf("%d %s", n, partNoun(k, n)))
	}
	if len(p) == 0 {
		return ""
	}
	return "Kit: " + strings.Join(p, " · ")
}

// RuleLine is the level's lander rules for the build screen, or "".
func RuleLine(def LevelDef) string {
	var p []string
	if def.MaxParts > 0 {
		p = append(p, fmt.Sprintf("%d parts at most", def.MaxParts))
	}
	if def.MaxMotor > 0 {
		p = append(p, fmt.Sprintf("power for %d %s", def.MaxMotor, partNoun(KMotor, def.MaxMotor)))
	}
	if w := def.BayWidth(); w < GridW {
		p = append(p, fmt.Sprintf("bay %d columns wide", w))
	}
	if len(def.Gaps) > 0 {
		w := def.Gaps[0].Width
		if w <= 0 {
			w = 2.5
		}
		n := "crevasse"
		if len(def.Gaps) > 1 {
			n = "crevasses"
		}
		p = append(p, fmt.Sprintf("%d %s %.1f m wide", len(def.Gaps), n, w))
	}
	if len(p) == 0 {
		return ""
	}
	return "Lander: " + strings.Join(p, " · ")
}
