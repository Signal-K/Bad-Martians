package game

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/signal-k/haphazard-martians/engine"
)

type ResultArg struct {
	Session    *Session
	Outcome    Outcome
	Stars      int
	Objectives int // StarFinish, StarGoal, StarPar bits; derived from Stars when zero
	Time       float64
	Samples    int
	Total      int
	Score      Score
	Distance   float64 // metres of the course covered
	TopSpeed   float64 // m/s
	MaxAir     float64 // longest jump, seconds
	Stunts     *Stunts // tricks from the drive; shown, not scored
	Damaged    bool    // a frame or the mast hit the ground during the drive
	Ghost      *Ghost  // this run's recording, kept if it is the level's best
	Recorded   bool    // progress saved and run event sent (set on first show)
	Inputs     string  // recorded stick inputs, sent with a win so the server can replay it

	Cause Cause // why a failed run failed

	Salvaged          Kind   // extra part an undamaged finish gave back
	Name              string // the rover that made this run
	AwardedRetries    int
	AwardedUnlocks    []Kind // part keys unlocked by this first clear
	AwardedCredits    int
	DailySalvageAdded bool
}

func isMissionLevel(id int) bool {
	for _, m := range Missions {
		if m.Level.ID == id {
			return true
		}
	}
	return false
}

// sampleResult is the standalone fixture: a won mission with plausible numbers.
func sampleResult(g *engine.Game) *ResultArg {
	l := GetLevel(1)
	ses := NewSessionFor(g.Host, l)
	if len(ses.Design.Cells) == 0 { // bays start empty; the fixture needs a rover
		ses.Design = StarterDesign()
	}
	ses.Name = SuggestName(0)
	return &ResultArg{Salvaged: KMotor, Name: ses.Name, Session: ses, Outcome: Won, Stars: 2, Objectives: StarFinish | StarGoal, Time: l.Par * 1.2, Samples: 2, Total: len(l.Samples),
		Score: ScoreFor(l, true, 2, l.Par*1.2), Recorded: true,
		Distance: l.GoalX - l.StartX, TopSpeed: 4.6, MaxAir: 0.7}
}

func resultScene(g *engine.Game, arg any) *engine.Scene {
	ra := arg.(*ResultArg)
	ses := ra.Session
	if TrainingTrialFor(ses.Level.ID) != nil {
		return trainingResult(g, ra)
	}
	if ses.Lesson > 0 {
		return lessonResult(g, ra)
	}
	lvl := ses.Level
	s := newScene()
	bits := ra.objectiveBits()
	stars := StarCount(bits)

	prog := LoadProgress(g.Host)
	if !ra.Recorded {
		ra.Recorded = true
		if ses.Editor == nil {
			if ra.Outcome == Won {
				cleared := prog.Levels[lvl.ID].Stars > 0
				before := DisclosureTier(prog)
				if cur := prog.Levels[lvl.ID].Best; ra.Ghost.valid() && (cur == 0 || ra.Time < cur || LoadGhost(g.Host, lvl.ID) == nil) {
					SaveGhost(g.Host, lvl.ID, ra.Ghost)
				}
				prog.RecordRun(lvl.ID, stars, bits, ra.Time, ra.Score.Total())
				if after := DisclosureTier(prog); after > before {
					Track(g.Host, EvTierReached, map[string]any{"tier": after, "wins": WonMissions(prog)})
				}
				if ses.DailyDate != "" || isMissionLevel(lvl.ID) {
					m, ok := Mission{}, false
					if ses.DailyDate != "" {
						m, ok = DailyMissionFor(ses.DailyDate)
					} else {
						for _, candidate := range Missions {
							if candidate.Level.ID == lvl.ID {
								m, ok = candidate, true
								break
							}
						}
					}
					if ok && m.Level.ID == lvl.ID && !cleared && !prog.ClaimedMissions[m.Date] && prog.DailyCreditGrants[m.Date] == 0 && prog.DailyCompletions[m.Date].Day == "" {
						if prog.ClaimedMissions == nil {
							prog.ClaimedMissions = map[string]bool{}
						}
						prog.ClaimedMissions[m.Date] = true
						today := Today()
						if today >= m.Date {
							if prog.DailyCompletions == nil {
								prog.DailyCompletions = map[string]DailyClear{}
							}
							if _, exists := prog.DailyCompletions[m.Date]; !exists {
								prog.DailyCompletions[m.Date] = DailyClear{Day: today, At: time.Now().UTC().Format(time.RFC3339Nano)}
							}
						}
						credits := dailyPayout(m, today)
						if today == m.Date {
							prog.FreeRetries += m.FreeRetry
							ra.AwardedRetries = m.FreeRetry
							for _, k := range m.Unlocks {
								if prog.UnlockPart(k) {
									ra.AwardedUnlocks = append(ra.AwardedUnlocks, k)
								}
							}
						}
						if prog.DailyCreditGrants == nil {
							prog.DailyCreditGrants = map[string]int{}
						}
						if _, exists := prog.DailyCreditGrants[m.Date]; !exists {
							prog.DailyCreditGrants[m.Date] = credits
							prog.DailyCredits += credits
							ra.AwardedCredits = credits
						}
						Track(g.Host, EvDailyWon, map[string]any{"date": m.Date, "level": lvl.ID, "stars": stars}) // the first win on this device
					}
				}
				prog.Save(g.Host)
			}
			design := make([]map[string]any, 0, len(ses.Design.Cells))
			for _, c := range ses.Design.Cells {
				design = append(design, map[string]any{"x": c.X, "y": c.Y, "k": string(c.K)})
			}
			inputs := ""
			if ra.Outcome == Won { // only a win is replayed; keep the offline queue small
				inputs = ra.Inputs
			}
			payload, _ := json.Marshal(map[string]any{
				"level": lvl.ID, "inputs": inputs, "won": ra.Outcome == Won, "outcome": ra.Outcome.Message(), "stars": stars,
				"objectives": bits, "rules_version": RunVersionFor(lvl.ID),
				"time": math.Round(ra.Time*10) / 10, "samples": ra.Samples, "score": ra.Score.Total(),
				"cost": ses.Design.Cost(), "design": design, "rover": ses.Name, "damaged": ra.Damaged,
				"distance": math.Round(ra.Distance*10) / 10, "progress": math.Round(ra.Distance/math.Max(1, lvl.GoalX-lvl.StartX)*100) / 100,
				"body": BodyOf(lvl.LevelDef).Key, "par": lvl.Par, "lesson": ses.Lesson, "expedition": ses.Exp != nil,
			})
			g.Host.Emit("run", payload)
			won := ra.Outcome == Won
			ra.Name = ses.Name
			if k, ok := SalvagePart(ses.Design); ok && won && !ra.Damaged && (ses.Exp == nil || ExpeditionSalvage) {
				ra.Salvaged = k
				if ses.DailyDate != "" && ses.Exp == nil {
					if m, ok := DailyMissionFor(ses.DailyDate); ok && m.Level.ID == lvl.ID && prog.DailySalvage[m.Date] == "" {
						if prog.DailySalvage == nil {
							prog.DailySalvage = map[string]Kind{}
						}
						prog.DailySalvage[m.Date] = k
						prog.UnlockPart(k)
						ra.DailySalvageAdded = true
						prog.Save(g.Host)
					}
				}
			}
			if !won { // the rover stays out there; the next one is named after it
				ses.Name = SuccessorName(ses.Name)
			}
			if ses.Exp != nil {
				ses.Exp.Finish(won, ses.Design, ra.Score.Total(), ra.Time, lvl.Par)
				if ses.Exp.Done {
					prog.FreeRetries++
					ra.AwardedRetries++
					prog.Save(g.Host)
				}
				if ra.Salvaged != "" && !ses.Exp.Done {
					ses.Exp.Salvage(ses.Design)
				}
				ses.Exp.Name = ses.Name
				SaveExpedition(g.Host, ses.Exp)
				if ses.Exp.Over() && ses.Exp.Score > prog.BestExpedition {
					prog.BestExpedition = ses.Exp.Score
					prog.Save(g.Host)
				}
			}
		} else {
			ra.Name = ses.Name
		}
	}
	exp := ses.Exp
	best := prog.Levels[lvl.ID].Score
	bestTime := ""
	if t := prog.Levels[lvl.ID].Best; t > 0 {
		bestTime = " · " + fmtTime(t)
	}
	grade := GradeFor(lvl, ra)
	clock := 0.0
	s.OnUpdate = func(dt float64) { clock += dt }
	// tally counts a number up when its row's turn comes in the debrief
	tally := func(row int, v float64) float64 { return v * clamp01((clock-0.2-0.18*float64(row))/0.35) }

	addBackdrop(s)
	AddDraw(s, 2, func(_ engine.Camera, r engine.Renderer) {
		head, col := "Mission complete", colGood
		if ra.Outcome != Won {
			head, col = "Mission failed", colWarn
		}
		if exp != nil && exp.Done {
			head = "Expedition complete"
		} else if exp != nil && exp.Failed {
			head = "Expedition lost"
		}
		r.Text(head, 28, 16, sizeTitle, col, engine.AlignLeft)
		message := ra.Outcome.MessageFor(ra.Name)
		if ses.DailyDate != "" && ra.Outcome == Scrapped {
			message = "Retry keeps your design and parts. No credits spent."
		}
		r.Text(message, 28, 54, sizeBody, colMuted, engine.AlignLeft)
		if ra.AwardedRetries > 0 {
			r.Text(fmt.Sprintf("Earned %d free expedition retry", ra.AwardedRetries), 596, 70, sizeSmall, colGood, engine.AlignLeft)
		}
		if len(ra.AwardedUnlocks) > 0 {
			names := make([]string, 0, len(ra.AwardedUnlocks))
			for _, k := range ra.AwardedUnlocks {
				names = append(names, partName(k))
			}
			r.Text("Unlocked "+strings.Join(names, ", "), 596, 88, sizeSmall, colGood, engine.AlignLeft)
		}
		switch {
		case ra.Salvaged != "" && exp != nil:
			if !exp.Done {
				r.Text(fmt.Sprintf("No damage: salvaged a %s for credits.", partName(ra.Salvaged)), 28, 88, sizeSmall, colGood, engine.AlignLeft)
			}
		case exp != nil:
			// KES-518: no salvage credits inside an expedition; the kept rover is the reward.
		case ra.Salvaged != "" && ses.DailyDate != "":
			if ra.DailySalvageAdded {
				r.Text(fmt.Sprintf("Salvaged 1 %s for other days.", partName(ra.Salvaged)), 28, 88, sizeSmall, colGood, engine.AlignLeft)
			} else if prog.DailySalvage[ses.DailyDate] != "" {
				r.Text(fmt.Sprintf("Already salvaged a %s.", partName(prog.DailySalvage[ses.DailyDate])), 28, 88, sizeSmall, colGood, engine.AlignLeft)
			} else {
				r.Text("No damage: salvage already claimed for this mission.", 28, 88, sizeSmall, colMuted, engine.AlignLeft)
			}
		case ra.Salvaged != "":
			r.Text(fmt.Sprintf("No damage: salvaged a %s for the next mission.", partName(ra.Salvaged)), 28, 88, sizeSmall, colGood, engine.AlignLeft)
		case ra.Outcome == Won:
			r.Text("The rover took damage, so nothing could be salvaged.", 28, 88, sizeSmall, colMuted, engine.AlignLeft)
		}

		if ra.Outcome != Won && !ra.Cause.Empty() {
			drawFailure(r, ra.Cause, 28, 124, 520, 310)
			r.Text(fmt.Sprintf("Covered %.0f m of %.0f m", ra.Distance, lvl.GoalX-lvl.StartX), 56, 400, sizeSmall, colMuted, engine.AlignLeft)
		} else {
			drawPanel(r, 28, 124, 520, 310, "Debrief")
			// the drive in three numbers
			for i, st := range []struct {
				ic Icon
				n  string
				v  string
			}{
				{IconRover, "Distance", fmt.Sprintf("%.0f m", tally(0, ra.Distance))},
				{IconRight, "Top speed", fmt.Sprintf("%.1f m/s", tally(1, ra.TopSpeed))},
				{IconStarIco, "Best jump", fmt.Sprintf("%.1f s", tally(2, ra.MaxAir))},
			} {
				x := 48 + float64(i)*116
				r.Rect(x, 146, 108, 74, colPanel, true)
				drawIcon(r, st.ic, x+18, 164, 18, colMuted)
				r.Text(st.n, x+32, 155, 12, colMuted, engine.AlignLeft)
				r.Text(st.v, x+54, 180, 20, colInk, engine.AlignCenter)
			}
			// the grade, stamped once the tally is done
			gk := clamp01((clock - 1.3) / 0.25)
			r.Rect(404, 146, 124, 74, colPanel, true)
			if gk > 0 {
				gc := grade.Color()
				sz := 52 * (1.6 - 0.6*gk)
				r.Text(grade.Letter, 444, 183-sz/2, sz, gc.Alpha(uint8(255*gk)), engine.AlignCenter)
				drawStars(r, 496, 172, 7, stars)
				r.Text("grade", 496, 190, 12, colMuted, engine.AlignCenter)
			}
			goal := fmt.Sprintf("Goal · samples %d/%d", ra.Samples, ra.Total)
			if lvl.StuntsRequired > 0 {
				goal = fmt.Sprintf("Goal · stunts %d/%d, samples %d/%d", ra.Stunts.Count(), lvl.StuntsRequired, ra.Samples, ra.Total)
			}
			rows := []struct {
				n   string
				v   int
				bit int
			}{{"Finish", ra.Score.Finish, StarFinish}, {goal, ra.Score.Samples, StarGoal},
				{fmt.Sprintf("Par · time %s (par %s)", fmtTime(ra.Time), fmtTime(lvl.Par)), ra.Score.Time, StarPar}}
			for i, row := range rows {
				y := 236 + float64(i)*32
				starCol := colStarOff
				if bits&row.bit != 0 {
					starCol = colStar
				}
				drawStar(r, 43, y+8, 5, starCol)
				r.Text(row.n, 56, y, sizeBody, colInk, engine.AlignLeft)
				r.Text(fmt.Sprintf("+%.0f", tally(3+i, float64(row.v))), 520, y, sizeBody, colInk, engine.AlignRight)
				r.Line(engine.V(56, y+26), engine.V(520, y+26), 1, colMuted.Alpha(90))
			}
			r.Text("Score", 56, 336, 24, colNeon, engine.AlignLeft)
			r.Text(fmt.Sprintf("%.0f", tally(6, float64(ra.Score.Total()))), 520, 336, 24, colNeon, engine.AlignRight)
			rover := ra.roverName()
			parts := fmt.Sprintf("%s build value: %d credits", rover, ses.Design.Cost())
			r.Text(fmt.Sprintf("Best %d%s   ·   %s", best, bestTime, parts), 56, 380, sizeSmall, colMuted, engine.AlignLeft)
			if ra.Stunts != nil && ra.Stunts.Points > 0 {
				r.Text(fmt.Sprintf("Stunts +%d", ra.Stunts.Points), 56, 404, sizeSmall, colChipLt, engine.AlignLeft)
			}
		}

		drawPanel(r, 572, 124, 360, 310, "Rover")
		r.Text(ra.roverName(), 596, 154, 24, colInk, engine.AlignLeft)
		r.Text(fmt.Sprintf("%d parts · build value %d", len(ses.Design.Cells), ses.Design.Cost()),
			596, 194, sizeBody, colMuted, engine.AlignLeft)
		if ses.DailyDate != "" {
			r.Text(fmt.Sprintf("Daily credit balance: %d", prog.DailyCredits), 596, 218, sizeSmall, colNeon, engine.AlignLeft)
			if ra.Outcome == Won {
				r.Text(dailyBreakdown(ra.AwardedCredits), 596, 238, sizeSmall, colGood, engine.AlignLeft)
			}
		}
		if exp != nil && exp.Done {
			r.Text("Expedition complete!", 596, 240, sizeSmall, colGood, engine.AlignLeft)
		} else if exp != nil && exp.Failed {
			r.Text("Not enough credits to continue.", 596, 240, sizeSmall, colWarn, engine.AlignLeft)
		} else if ra.Outcome == Won && ses.DailyDate != "" {
			if ses.StockValue() > 0 {
				r.Text(fmt.Sprintf("From stock: %d build credits", ses.StockValue()), 596, 290, sizeSmall, colGood, engine.AlignLeft)
			}
			r.Text("Credits spent to play: 0", 596, 264, sizeSmall, colMuted, engine.AlignLeft)
		} else if ra.Outcome == Won {
			r.Text("Ready for the next mission.", 596, 240, sizeSmall, colGood, engine.AlignLeft)
		} else {
			r.Text("Build another rover and try again.", 596, 240, sizeSmall, colMuted, engine.AlignLeft)
		}

		if exp != nil {
			msg := fmt.Sprintf("Budget: %d credits · expedition score %d", exp.Credits, exp.Score)
			if exp.Lost > 0 {
				msg = fmt.Sprintf("Lost %d credits · %d remaining", exp.Lost, exp.Credits)
			}
			if exp.ParReward > 0 {
				msg = fmt.Sprintf("Under par: +%d credits · %d available", exp.ParReward, exp.Credits)
			}
			r.Text(msg, 56, 408, sizeSmall, colNeon, engine.AlignLeft)
		}
	})
	if ses.DailyDate == "" {
		addBack(s, func() {
			if ses.Editor != nil {
				g.Load(SceneLevelEditor, ses.Editor.returnArg())
				return
			}
			g.Load(SceneMenu, nil)
		})
	}
	if ses.Editor != nil {
		retry := AddButton(s, 100, 470, 220, 60, "Retry", func() {
			ns := NewSession(ses.Level)
			ns.Design, ns.Name, ns.Editor = ses.Design, ses.Name, ses.Editor
			g.Load(SceneRun, ns)
		})
		retry.Icon, retry.Primary = IconRetry, ra.Outcome != Won
		edit := AddButton(s, 730, 470, 206, 60, "Back to editor", func() {
			g.Load(SceneLevelEditor, ses.Editor.returnArg())
		})
		edit.Primary, edit.Icon = true, IconBack
		return s
	}
	if ses.DailyDate != "" {
		if ra.Outcome == Won && validDailyDesign(ses.Design) {
			save := AddButton(s, 28, 470, 180, 60, "Save rover", nil)
			save.OnClick = func() {
				snapshot, payload := dailyRoverSnapshot(ses)
				if len(payload) > 0 {
					latest := LoadProgress(g.Host)
					if latest.DailyRovers == nil {
						latest.DailyRovers = map[string]savedDailyRover{}
					}
					latest.DailyRovers[ses.DailyDate] = snapshot
					latest.AddRoverCard(ra.card())
					latest.Save(g.Host)
					save.Label = "Rover saved"
				}
			}
			AddButton(s, 222, 470, 190, 60, "Share rover", func() {
				shareRoverCard(g.Host, ra.card())
			})
		}
		if ra.Outcome != Won {
			retry := AddButton(s, 64, 470, 318, 60, "Retry daily mission", func() {
				g.Load(SceneBuild, ses)
			})
			retry.Icon = IconRetry
		}
		back := AddButton(s, 586, 470, 350, 60, "Back to Daily Missions", func() {
			g.Load(SceneDaily, dailyCalendarDate(ses.DailyDate))
		})
		back.Primary, back.Icon = true, IconBack
		return s
	}
	if exp != nil {
		// In an expedition a win moves on; a crash retries with what is left.
		again := AddButton(s, 100, 470, 220, 60, "Retry", func() { ses.Design = Design{}; g.Load(SceneBuild, ses) })
		again.Icon = IconRover
		again.Disabled = ra.Outcome == Won || exp.Over()
		if ra.Outcome != Won && prog.FreeRetries > 0 && exp.Lost > 0 {
			free := AddButton(s, 340, 470, 350, 60, "Use free retry", func() {
				p := LoadProgress(g.Host)
				if p.FreeRetries <= 0 || exp.Lost <= 0 {
					return
				}
				p.FreeRetries--
				p.Save(g.Host)
				exp.Credits += exp.Lost
				exp.Lost, exp.Failed = 0, false
				exp.Rover = Design{Cells: append([]Cell(nil), ses.Design.Cells...)}
				SaveExpedition(g.Host, exp)
				g.Load(SceneBuild, ses)
			})
			free.Icon = IconRetry
		}
		label := "Next mission"
		if exp.Over() {
			label = "Finish"
		}
		next := AddButton(s, 730, 470, 206, 60, label, func() {
			if exp.Over() {
				g.Load(SceneMenu, nil)
				return
			}
			g.Load(SceneTravel, exp)
		})
		next.Primary, next.Icon = true, IconRight
		next.Disabled = ra.Outcome != Won && !exp.Over()
		return s
	}
	retry := AddButton(s, 100, 470, 220, 60, "Retry", func() { g.Load(SceneBuild, ses) })
	retry.Icon, retry.Primary = IconRover, ra.Outcome != Won
	next := AddButton(s, 730, 470, 206, 60, "Next mission", func() {
		n := NewSessionFor(g.Host, GetLevel(lvl.ID+1))
		n.Name, n.Spare = ses.Name, ra.Salvaged // the rover and its salvage go on
		g.Load(SceneBuild, n)
	})
	next.Primary, next.Icon = true, IconRight
	next.Disabled = ra.Outcome != Won || GetLevel(lvl.ID+1) == nil
	return s
}

// objectiveBits returns the earned star objectives, mapping an old-style
// star count when a caller did not supply the bits.
func (ra *ResultArg) objectiveBits() int {
	if ra.Outcome != Won {
		return 0
	}
	if ra.Objectives != 0 {
		return NormalizeObjectives(ra.Objectives)
	}
	if ra.Stars > 0 {
		return LegacyObjectives(ra.Stars)
	}
	return 0
}

// roverName is the rover's name for the debrief.
func (ra *ResultArg) roverName() string {
	if ra.Name == "" {
		return "Rover"
	}
	return ra.Name
}
