package game

import (
	"encoding/json"
	"fmt"
	"github.com/signal-k/haphazard-martians/engine"
)

// Comparison questions are local practice, not a server-signed certificate.
// Their key intentionally isn't in the shared account synchronization allowlist.
const trainingKnowledgeKey = "hm.training.knowledge.v1"

type trainingLesson struct {
	ID, Title, Condition, Question string
	A, B                           int
	Options                        [2]string
	Correct                        int
	Why                            string
}

var trainingLessons = []trainingLesson{
	{"motor-count", "Motor count", "One change: spare free wheel becomes a motor.", "Which build gains more distance in the first 3 seconds?", 821, 822,
		[2]string{"One motor", "Two motors"}, 1, "Two driven wheels push. In this flat test they cover 6.5 m vs 2.9 m, at a higher part cost."},
	{"grip-upgrade", "Wheel grip", "One change: swap the driven wheel only.", "On loose ground, which upgrade trades weight and cost for grip?", 821, 823,
		[2]string{"Grip motor", "Standard motor"}, 0, "Grip motor has a 1.5 friction factor vs 1.0, but costs more and is heavier. Flat times alone don't prove slope performance."},
	{"chassis-layout", "Chassis layout", "Two different builds, not a one-part experiment.", "If the route risks tipping, which design keeps the mast closer to the base?", 824, 825,
		[2]string{"High mast", "Wide chassis"}, 1, "The wider braced design has the camera lower. A tall mast lifts mass up; neither flat time proves stability on a slope."},
}

type trainingKnowledge map[string]bool

func loadTrainingKnowledge(h engine.Host) trainingKnowledge {
	result := trainingKnowledge{}
	_ = json.Unmarshal(h.Load(trainingKnowledgeKey), &result)
	if result == nil {
		result = trainingKnowledge{}
	}
	return result
}

func answerTrainingQuestion(h engine.Host, lesson trainingLesson, answer int) bool {
	if answer != lesson.Correct {
		return false
	}
	result := loadTrainingKnowledge(h)
	if result[lesson.ID] {
		return true
	}
	result[lesson.ID] = true
	b, _ := json.Marshal(result)
	h.Save(trainingKnowledgeKey, b)
	return true
}

func trainingPracticeCount(p *Progress, lesson trainingLesson) int {
	n := 0
	for _, id := range []int{lesson.A, lesson.B} {
		if p.TrainingTrials[id].Best > 0 || p.TrainingVerified[id] {
			n++
		}
	}
	return n
}

func designLessonStats(d Design) (mass float64, motors int, maxGrip float64) {
	for _, c := range d.Cells {
		part, ok := PartOf(c.K)
		if !ok {
			continue
		}
		mass += part.Mass
		if part.Motor {
			motors++
			maxGrip = max(maxGrip, part.Grip)
		}
	}
	return
}

type trainingView struct {
	Drills        bool
	Trial, Lesson int
}

func trainingComparisonSession(id, index int) *Session {
	s := TrainingSession(id)
	s.TrainingComparison = index + 1
	return s
}

func trainingReturnView(s *Session) any {
	if s.TrainingComparison > 0 {
		return trainingView{Lesson: s.TrainingComparison - 1}
	}
	return s.Level.ID
}

func trainingScene(g *engine.Game, arg any) *engine.Scene {
	if a, ok := arg.(trainingView); ok {
		if a.Drills {
			return trainingDrillsScene(g, a.Trial)
		}
		return trainingComparisonScene(g, a.Lesson)
	}
	if id, ok := arg.(int); ok {
		// Directly returning from a run should show the relevant comparison,
		// while the optional slope trial retains its original drill view.
		for i, l := range trainingLessons {
			if l.B == id || l.A == id {
				return trainingComparisonScene(g, i)
			}
		}
		return trainingDrillsScene(g, id)
	}
	return trainingComparisonScene(g, 0)
}

type lessonRect struct{ x, y, w, h float64 }
type lessonGeometry struct {
	portrait, tall                                             bool
	top, font, cardTitle, cardMetric, quiz, feedback, progress float64
	topics                                                     [3]lessonRect
	cards                                                      [2]lessonRect
	answers                                                    [2]lessonRect
	actions                                                    [4]lessonRect
}

// Phones in portrait receive stacked cards using the engine's real visible
// overscan. Other displays retain a side-by-side A/B layout. No clipped scroll.
func trainingLessonGeometry(overscan engine.Vec2) lessonGeometry {
	if overscan.Y >= 650 {
		top := -overscan.Y + max(38, (540+2*overscan.Y-1810)/2)
		l := lessonGeometry{portrait: true, tall: true, top: top, font: 32, cardTitle: 44, cardMetric: 32,
			quiz: top + 1206, feedback: top + 1423, progress: top + 1589}
		for i := range l.topics {
			l.topics[i] = lessonRect{24 + float64(i)*306, top + 135, 300, 108}
		}
		l.cards = [2]lessonRect{{24, top + 260, 912, 438}, {24, top + 714, 912, 438}}
		l.answers = [2]lessonRect{{24, top + 1300, 450, 110}, {486, top + 1300, 450, 110}}
		l.actions = [4]lessonRect{{24, top + 1685, 104, 125}, {140, top + 1685, 252, 125}, {404, top + 1685, 252, 125}, {668, top + 1685, 268, 125}}
		return l
	}
	if overscan.Y >= 400 {
		top := -overscan.Y + 38
		l := lessonGeometry{portrait: true, top: top, font: 27, cardTitle: 39, cardMetric: 26,
			quiz: top + 834, feedback: top + 1016, progress: top + 1113}
		for i := range l.topics {
			l.topics[i] = lessonRect{24 + float64(i)*306, top + 113, 300, 82}
		}
		l.cards = [2]lessonRect{{24, top + 208, 912, 300}, {24, top + 520, 912, 300}}
		l.answers = [2]lessonRect{{24, top + 920, 450, 82}, {486, top + 920, 450, 82}}
		l.actions = [4]lessonRect{{24, top + 1174, 100, 100}, {136, top + 1174, 258, 100}, {406, top + 1174, 258, 100}, {676, top + 1174, 260, 100}}
		return l
	}
	l := lessonGeometry{top: 8, font: 17, cardTitle: 23, cardMetric: 17, quiz: 341, feedback: 417, progress: 457}
	for i := range l.topics {
		l.topics[i] = lessonRect{24 + float64(i)*306, 58, 300, 42}
	}
	l.cards = [2]lessonRect{{24, 106, 450, 207}, {486, 106, 450, 207}}
	l.answers = [2]lessonRect{{24, 371, 450, 42}, {486, 371, 450, 42}}
	l.actions = [4]lessonRect{{24, 477, 66, 50}, {102, 477, 270, 50}, {384, 477, 270, 50}, {666, 477, 270, 50}}
	return l
}

func drawLessonCard(r engine.Renderer, rect lessonRect, id int, mark string, l lessonGeometry) {
	tr := TrainingTrialFor(id)
	ref := TrainingReferences[id-TrainingFirstID]
	mass, motors, grip := designLessonStats(tr.Design)
	drawPanel(r, rect.x, rect.y, rect.w, rect.h, "")
	r.Text(mark+" · "+tr.Title, rect.x+16, rect.y+10, l.cardTitle, colInk, engine.AlignLeft)
	if l.tall {
		drawTrainingRover(r, tr.Design, rect.x+184, rect.y+355, 56)
		r.Text(fmt.Sprintf("Cost %d · mass %.1f", tr.Design.Cost(), mass), rect.x+365, rect.y+83, l.cardMetric, colInk, engine.AlignLeft)
		r.Text(fmt.Sprintf("Motors %d · grip %.1f", motors, grip), rect.x+365, rect.y+146, l.cardMetric, colInk, engine.AlignLeft)
		r.Text(fmt.Sprintf("3s drive  %.1f m", ref.AccelDistance), rect.x+365, rect.y+209, l.cardMetric, colGood, engine.AlignLeft)
		r.Text(fmt.Sprintf("2s release  %.1f m", ref.ReleaseDistance), rect.x+365, rect.y+272, l.cardMetric, colGood, engine.AlignLeft)
		r.Text(fmt.Sprintf("Run %.1fs · peak %.1fm/s", ref.Finish, ref.Peak), rect.x+365, rect.y+335, l.cardMetric, colNeon, engine.AlignLeft)
	} else if l.portrait {
		drawTrainingRover(r, tr.Design, rect.x+181, rect.y+253, 43)
		r.Text(fmt.Sprintf("Cost %d · mass %.1f", tr.Design.Cost(), mass), rect.x+370, rect.y+62, l.cardMetric, colInk, engine.AlignLeft)
		r.Text(fmt.Sprintf("%d motor(s) · driven grip %.1f", motors, grip), rect.x+370, rect.y+108, l.cardMetric, colInk, engine.AlignLeft)
		r.Text(fmt.Sprintf("3s drive  %.1f m", ref.AccelDistance), rect.x+370, rect.y+154, l.cardMetric, colGood, engine.AlignLeft)
		r.Text(fmt.Sprintf("2s release  %.1f m", ref.ReleaseDistance), rect.x+370, rect.y+197, l.cardMetric, colGood, engine.AlignLeft)
		r.Text(fmt.Sprintf("Full drive  %.1fs · peak %.1fm/s", ref.Finish, ref.Peak), rect.x+370, rect.y+239, l.cardMetric, colNeon, engine.AlignLeft)
	} else {
		drawTrainingRover(r, tr.Design, rect.x+rect.w/2, rect.y+122, 20)
		r.Text(fmt.Sprintf("Cost %d · mass %.1f · %d motor(s) · grip %.1f", tr.Design.Cost(), mass, motors, grip), rect.x+16, rect.y+124, l.cardMetric, colInk, engine.AlignLeft)
		r.Text(fmt.Sprintf("3s drive %.1fm · 2s release %.1fm", ref.AccelDistance, ref.ReleaseDistance), rect.x+16, rect.y+148, l.cardMetric, colGood, engine.AlignLeft)
		r.Text(fmt.Sprintf("Full drive %.1fs · peak %.1fm/s", ref.Finish, ref.Peak), rect.x+16, rect.y+172, l.cardMetric, colNeon, engine.AlignLeft)
	}
}

func trainingComparisonScene(g *engine.Game, index int) *engine.Scene {
	if index < 0 || index >= len(trainingLessons) {
		index = 0
	}
	lesson := trainingLessons[index]
	s := newScene()
	addBackdrop(s)
	correct := loadTrainingKnowledge(g.Host)[lesson.ID]
	attempted := false
	answerCorrect := false
	topics := [3]*Button{}
	answers := [2]*Button{}
	actions := [4]*Button{}
	for i, topic := range trainingLessons {
		i := i
		topics[i] = AddButton(s, 0, 0, 0, 0, topic.Title, func() { g.Load(SceneTraining, trainingView{Lesson: i}) })
		topics[i].Primary = i == index
	}
	for i, option := range lesson.Options {
		i := i
		answers[i] = AddButton(s, 0, 0, 0, 0, option, func() {
			attempted = true
			answerCorrect = answerTrainingQuestion(g.Host, lesson, i)
			correct = correct || answerCorrect
		})
	}
	actions[0] = AddButton(s, 0, 0, 0, 0, "Back", func() { g.Load(SceneMap, nil) })
	actions[0].Icon, actions[0].HideLabel = IconBack, true
	actions[1] = AddButton(s, 0, 0, 0, 0, "Drive A", func() { g.Load(SceneRun, trainingComparisonSession(lesson.A, index)) })
	actions[2] = AddButton(s, 0, 0, 0, 0, "Drive B", func() { g.Load(SceneRun, trainingComparisonSession(lesson.B, index)) })
	actions[1].Primary = true
	actions[3] = AddButton(s, 0, 0, 0, 0, "All drills", func() { g.Load(SceneTraining, trainingView{Drills: true, Trial: lesson.A}) })
	geom := trainingLessonGeometry(engine.Overscan)
	setRect := func(b *Button, rr lessonRect) {
		b.X, b.Y, b.W, b.H = rr.x, rr.y, rr.w, rr.h
		b.Custom = func(b *Button, r engine.Renderer) {
			if b.HideLabel {
				fill := colTile
				if b.Held {
					fill = colNeon
				}
				r.Rect(b.X, b.Y, b.W, b.H, fill, true)
				outline(r, b.X, b.Y, b.W, b.H, colInk)
				drawIcon(r, b.Icon, b.X+b.W/2, b.Y+b.H/2, min(b.W, b.H)*.55, colInk)
				return
			}
			fill, ink := colTile, colInk
			if b.Held || b.Primary {
				fill, ink = colNeon, colTile
			}
			r.Rect(b.X, b.Y, b.W, b.H, fill, true)
			outline(r, b.X, b.Y, b.W, b.H, colInk)
			sz := geom.font + 2
			r.Text(b.Label, b.X+b.W/2, b.Y+(b.H-sz)/2, sz, ink, engine.AlignCenter)
		}
	}
	layout := func() {
		geom = trainingLessonGeometry(engine.Overscan)
		for i, b := range topics {
			setRect(b, geom.topics[i])
		}
		for i, b := range answers {
			setRect(b, geom.answers[i])
		}
		for i, b := range actions {
			setRect(b, geom.actions[i])
		}
	}
	layout()
	s.OnUpdate = func(float64) {
		if next := trainingLessonGeometry(engine.Overscan); next != geom {
			layout()
		}
	}
	AddDraw(s, 2, func(_ engine.Camera, r engine.Renderer) {
		titleSize := 30.0
		subSize := 15.0
		if geom.portrait {
			titleSize, subSize = 44, 26
		}
		if geom.tall {
			titleSize, subSize = 48, 30
		}
		r.Text("Rover driving school · Compare", 24, geom.top, titleSize, colInk, engine.AlignLeft)
		for i, line := range wrapText("Simulated flat course · same terrain and controls; not real Mars measurements.", subSize, 910) {
			r.Text(line, 24, geom.top+titleSize+1+float64(i)*(subSize+2), subSize, colMuted, engine.AlignLeft)
		}
		drawLessonCard(r, geom.cards[0], lesson.A, "A", geom)
		drawLessonCard(r, geom.cards[1], lesson.B, "B", geom)
		conditionY := geom.cards[1].y + geom.cards[1].h + 3
		if geom.portrait {
			conditionY = geom.quiz - 11
		}
		if geom.tall {
			conditionY = geom.quiz - 39
		} // compact line above question
		conditionSize := geom.font
		if geom.portrait {
			conditionSize = 22
		}
		if geom.tall {
			conditionSize = 28
		}
		r.Text(lesson.Condition, 24, conditionY, conditionSize, colMuted, engine.AlignLeft)
		qY := geom.quiz
		if geom.portrait {
			qY += 22
		}
		if geom.tall {
			qY = geom.quiz
		}
		for i, line := range wrapText(lesson.Question, geom.font+1, 910) {
			r.Text(line, 24, qY+float64(i)*(geom.font+4), geom.font+1, colInk, engine.AlignLeft)
		}
		feedback := "Pick an answer, then drive both builds to put the idea into practice."
		col := colMuted
		if attempted {
			if answerCorrect {
				feedback = "Correct. " + lesson.Why
				col = colGood
			} else {
				feedback = "Try again. " + lesson.Why
				col = colNeon
			}
		} else if correct {
			feedback = "Concept checked on this device. " + lesson.Why
			col = colGood
		}
		for i, line := range wrapText(feedback, geom.font, 910) {
			r.Text(line, 24, geom.feedback+float64(i)*(geom.font+3), geom.font, col, engine.AlignLeft)
		}
		p := LoadProgress(g.Host)
		n := trainingPracticeCount(p, lesson)
		practice := "Concept checked: no"
		if correct {
			practice = "Concept checked: yes"
		}
		if correct && n == 2 {
			practice = "Lesson practised"
		}
		status := fmt.Sprintf("%s · A/B drives %d/2 · School %d/5", practice, n, p.TrainingCount(false))
		for i, line := range wrapText(status, geom.font, 910) {
			r.Text(line, 24, geom.progress+float64(i)*(geom.font+3), geom.font, colGood, engine.AlignLeft)
		}
	})
	return s
}
