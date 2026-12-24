package game

import (
	"fmt"

	"time"

	"github.com/signal-k/haphazard-martians/engine"
)

// dailyCalendarDate opens the calendar on the mission the player just left.
type dailyCalendarDate string

func dailyCompletion(p *Progress, m Mission) bool {
	return p.Levels[m.Level.ID].Stars > 0 || p.ClaimedMissions[m.Date] || p.DailyCreditGrants[m.Date] > 0 || p.DailyCompletions[m.Date].Day >= m.Date
}

func dailyClearStatus(p *Progress, m Mission) (string, engine.Color) {
	if c := p.DailyCompletions[m.Date]; c.Day == m.Date {
		return "Completed on time", colStar
	} else if c.Day > m.Date {
		return "Completed late", colGood
	}
	// Old saves with a distinct authored day bonus have durable timing evidence.
	if m.Credits > 0 {
		if n := p.DailyCreditGrants[m.Date]; n == dailyBaseCredits+m.Credits {
			return "Completed on time", colStar
		} else if n == dailyBaseCredits {
			return "Completed late", colGood
		}
	}
	return "Completed (date unknown)", colChipLt
}

func dailyDot(p *Progress, m Mission, today string) engine.Color {
	if dailyCompletion(p, m) {
		_, c := dailyClearStatus(p, m)
		return c
	}
	if m.Date > today {
		return colMuted
	}
	return colWarn
}

// Daily credits are granted once. The authored amount is a bonus on
// the scheduled day only. A synced legacy win is already a clear.
func dailyPayout(m Mission, today string) int {
	if m.Date > today {
		return 0
	}
	if m.Date == today {
		return dailyBaseCredits + m.Reward.Credits
	}
	return dailyBaseCredits
}

func dailyBreakdown(total int) string {
	if total <= 0 {
		return "Replay +0 credits"
	}
	if total < dailyBaseCredits {
		return fmt.Sprintf("Saved grant +%d", total)
	}
	return fmt.Sprintf("%d base + %d day bonus = %d credits", dailyBaseCredits, total-dailyBaseCredits, total)
}

func newDailySession(h engine.Host, m Mission) *Session {
	p := LoadProgress(h)
	ses := NewSessionFor(h, BuildLevel(m.Level))
	ses.DailyDate = m.Date
	// Each clean date supplies one reusable part for other dailies. Keep
	// server-validated kit limits and build value separate from funding.
	ses.Stock = map[Kind]int{}
	for date, k := range p.DailySalvage {
		if date != m.Date && k != KMast && m.Level.Offers(k) {
			ses.Stock[k]++
		}
	}
	if saved := p.DailyRovers[m.Date]; saved.Version == 1 && saved.Date == m.Date && validDailyDesign(saved.Design) {
		ses.Design, ses.Name = saved.Design, saved.Name
	}
	return ses
}

// dailyScene shows the deterministic five-map terrain rotation before the authored schedule,
// then only real authored entries.
func dailyScene(g *engine.Game, arg any) *engine.Scene {
	s := newScene()
	prog := LoadProgress(g.Host)
	today := Today()
	month, err := time.Parse("2006-01", today[:7])
	if err != nil {
		month = time.Now()
	}
	if requested, ok := arg.(time.Time); ok {
		month = requested
	}
	selected := month.Format("2006-01") + "-01"
	if month.Format("2006-01") == today[:7] {
		selected = today
	}
	if date, ok := arg.(dailyCalendarDate); ok {
		if day, err := time.Parse("2006-01-02", string(date)); err == nil && string(date) <= today {
			month = day.AddDate(0, 0, 1-day.Day())
			selected = string(date)
		}
	}
	dateAt := func(n int) string { return month.AddDate(0, 0, n).Format("2006-01-02") }
	missionAt := func(date string) (Mission, bool) { return DailyMissionFor(date) }

	AddDraw(s, 0, func(_ engine.Camera, r engine.Renderer) { drawBackdrop(r) })
	AddDrawAt(s, 9, 0, -1, func(_ engine.Camera, r engine.Renderer) {
		r.Text("DAILY MISSIONS", 28, 13, sizeTitle, colInk, engine.AlignLeft)
		r.Text("The schedule and your saved results", 28, 51, sizeBody, colMuted, engine.AlignLeft)
	})

	AddButton(s, 424, 84, 40, 40, "‹", func() {
		g.Load(SceneDaily, month.AddDate(0, -1, 0))
	})
	AddDraw(s, 2, func(_ engine.Camera, r engine.Renderer) {
		r.Text(month.Format("January 2006"), 310, 106, 23, colInk, engine.AlignCenter)
	})
	AddButton(s, 472, 84, 40, 40, "›", func() {
		g.Load(SceneDaily, month.AddDate(0, 1, 0))
	})

	const gx, gy, cw, ch, gap = 28.0, 164.0, 78.0, 48.0, 4.0
	weekdays := []string{"MON", "TUE", "WED", "THU", "FRI", "SAT", "SUN"}
	for col, name := range weekdays {
		col, name := col, name
		AddDraw(s, 2, func(_ engine.Camera, r engine.Renderer) {
			r.Text(name, gx+float64(col)*(cw+gap)+cw/2, gy-20, 11, colMuted, engine.AlignCenter)
		})
	}
	first := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, month.Location())
	offset := (int(first.Weekday()) + 6) % 7 // Monday first
	days := first.AddDate(0, 1, -1).Day()
	monthHasMissions := false
	for d := 1; d <= days; d++ {
		if _, ok := missionAt(dateAt(d - 1)); ok {
			monthHasMissions = true
			break
		}
	}
	for d := 1; d <= days; d++ {
		d := d
		idx := offset + d - 1
		x := gx + float64(idx%7)*(cw+gap)
		y := gy + float64(idx/7)*(ch+gap)
		date := dateAt(d - 1)
		m, scheduled := missionAt(date)
		won := scheduled && dailyCompletion(prog, m)
		b := AddButton(s, x, y, cw, ch, fmt.Sprint(d), func() { selected = date })
		b.Custom = func(b *Button, r engine.Renderer) {
			fill, line, ink := colTile.Alpha(210), colInk.Alpha(75), colInk
			if date == today {
				line = colNeon
			}
			if date == selected {
				fill, line = colNeon.Alpha(65), colNeon
			}
			if scheduled && won {
				_, c := dailyClearStatus(prog, m)
				fill = c.Alpha(52)
			}
			if scheduled && !won && date > today {
				fill = colMuted.Alpha(34)
			}
			if b.Held {
				fill = colInk.Alpha(90)
			}
			r.Rect(b.X, b.Y, b.W, b.H, fill, true)
			outline(r, b.X, b.Y, b.W, b.H, line)
			r.Text(fmt.Sprint(d), b.X+8, b.Y+5, 16, ink, engine.AlignLeft)
			if scheduled {
				dot := dailyDot(prog, m, today)
				r.Circle(engine.V(b.X+b.W-12, b.Y+b.H-12), 4, dot, true)
			}
		}
	}
	if !monthHasMissions {
		AddDraw(s, 3, func(_ engine.Camera, r engine.Renderer) {
			r.Rect(gx, gy, 570, 316, colSpace.Alpha(170), true)
			r.Text("No daily missions are scheduled this month.", gx+285, gy+138, sizeBody, colMuted, engine.AlignCenter)
			r.Text("Dates without a marker have no mission.", gx+285, gy+168, sizeSmall, colMuted, engine.AlignCenter)
		})
	}

	AddDraw(s, 2, func(_ engine.Camera, r engine.Renderer) {
		r.Rect(620, 98, 312, 362, colTile.Alpha(225), true)
		outline(r, 620, 98, 312, 362, colInk.Alpha(90))
		r.Text(selected, 640, 115, sizeSmall, colNeon, engine.AlignLeft)
		m, ok := missionAt(selected)
		r.Text(fmt.Sprintf("Daily credit balance: %d", prog.DailyCredits), 640, 355, sizeSmall, colNeon, engine.AlignLeft)
		switch {
		case !ok:
			r.Text("No mission scheduled", 640, 154, 20, colInk, engine.AlignLeft)
			r.Text("No daily mission is scheduled", 640, 188, sizeSmall, colMuted, engine.AlignLeft)
			r.Text("for this date.", 640, 208, sizeSmall, colMuted, engine.AlignLeft)
		case dailyCompletion(prog, m):
			status, color := dailyClearStatus(prog, m)
			r.Text(status, 640, 154, 19, color, engine.AlignLeft)
			r.Text(clip(m.Title, 28), 640, 190, sizeBody, colInk, engine.AlignLeft)
			r.Text(fmt.Sprintf("%d stars · best score %d", prog.Levels[m.Level.ID].Stars, prog.Levels[m.Level.ID].Score), 640, 220, sizeSmall, colMuted, engine.AlignLeft)
			grant := prog.DailyCreditGrants[m.Date]
			if grant > 0 {
				r.Text(fmt.Sprintf("First clear earned +%d credits.", grant), 640, 254, sizeSmall, colGood, engine.AlignLeft)
				r.Text(dailyBreakdown(grant), 640, 276, 13, colMuted, engine.AlignLeft)
			} else if selected > today {
				r.Text("Replay opens on its date.", 640, 254, sizeSmall, colMuted, engine.AlignLeft)
			} else if selected == today {
				r.Text("Completed · legacy reward details unavailable.", 640, 254, 11, colMuted, engine.AlignLeft)
			} else {
				r.Text("Completed · legacy timing unavailable.", 640, 254, 11, colMuted, engine.AlignLeft)
			}
			if selected <= today {
				r.Text("Replay +0 credits", 640, 302, sizeSmall, colMuted, engine.AlignLeft)
			}
			if k := prog.DailySalvage[m.Date]; k != "" {
				r.Text("+1 "+partName(k)+" for other days", 640, 326, 13, colGood, engine.AlignLeft)
			}
		case selected > today:
			r.Text("Scheduled", 640, 154, 20, colInk, engine.AlignLeft)
			r.Text(clip(m.Title, 28), 640, 188, sizeBody, colInk, engine.AlignLeft)
			r.Text("This mission opens on its date.", 640, 220, sizeSmall, colMuted, engine.AlignLeft)
		default:
			r.Text("Not completed", 640, 154, 20, colWarn, engine.AlignLeft)
			r.Text(clip(m.Title, 28), 640, 190, sizeBody, colInk, engine.AlignLeft)
			r.Text("This scheduled mission is still open.", 640, 220, sizeSmall, colMuted, engine.AlignLeft)
			r.Text("First clear", 640, 254, sizeSmall, colNeon, engine.AlignLeft)
			r.Text(dailyBreakdown(dailyPayout(m, today)), 640, 276, 13, colInk, engine.AlignLeft)
			if selected == today && m.FreeRetry > 0 {
				r.Text(fmt.Sprintf("Expedition retries +%d", m.FreeRetry), 640, 300, 13, colGood, engine.AlignLeft)
			}
		}
	})
	play := AddButton(s, 640, 390, 272, 52, "Play mission", func() {
		m, ok := missionAt(selected)
		if !ok || selected > today {
			return
		}
		Track(g.Host, EvDailyStarted, map[string]any{"date": m.Date, "level": m.Level.ID})
		g.Load(SceneDailyBriefing, dailyBriefingArg{Mission: m})
	})
	play.Primary = true
	AddButton(s, 98, 470, 225, 60, "Rover scrapbook", func() {
		if m, ok := missionAt(selected); ok && selected <= today {
			g.Load(SceneScrapbook, m)
		} else {
			g.Load(SceneScrapbook, nil)
		}
	})
	addBack(s, func() { g.Load(SceneMap, nil) })
	AddDraw(s, 2, func(_ engine.Camera, r engine.Renderer) {
		r.Circle(engine.V(646, 475), 5, colStar, true)
		r.Text("On time", 657, 468, 11, colMuted, engine.AlignLeft)
		r.Circle(engine.V(725, 475), 5, colGood, true)
		r.Text("Late", 736, 468, 11, colMuted, engine.AlignLeft)
		r.Circle(engine.V(789, 475), 5, colWarn, true)
		r.Text("Open", 800, 468, 11, colMuted, engine.AlignLeft)
		r.Circle(engine.V(854, 475), 5, colMuted, true)
		r.Text("Upcoming", 865, 468, 11, colMuted, engine.AlignLeft)
		r.Circle(engine.V(646, 500), 5, colChipLt, true)
		r.Text("Date unknown", 657, 493, 11, colMuted, engine.AlignLeft)
		r.Text("No dot = no mission", 770, 493, 11, colMuted, engine.AlignLeft)
	})
	s.OnUpdate = func(float64) {
		m, ok := missionAt(selected)
		play.Disabled = !ok || selected > today
		play.Label = "Play mission"
		if ok && dailyCompletion(prog, m) && !play.Disabled {
			play.Label = "Replay mission"
		}
	}
	return s
}
