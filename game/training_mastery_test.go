package game

import (
	"github.com/signal-k/haphazard-martians/engine"
	"strings"
	"testing"
)

func TestTrainingComparisonControlledVariables(t *testing.T) {
	for _, lesson := range trainingLessons[:2] {
		a, b := TrainingTrialFor(lesson.A), TrainingTrialFor(lesson.B)
		al, bl := BuildLevel(a.Level), BuildLevel(b.Level)
		if al.Length != bl.Length || al.Traction != bl.Traction || al.Seed != bl.Seed || len(al.Terrain.H) != len(bl.Terrain.H) {
			t.Fatal("not comparable terrain")
		}
		for i, h := range al.Terrain.H {
			if h != bl.Terrain.H[i] {
				t.Fatal("terrain differs")
			}
		}
		if len(a.Design.Cells) != len(b.Design.Cells) {
			t.Fatal("part counts differ")
		}
		diff := 0
		for _, c := range a.Design.Cells {
			if kind, ok := b.Design.At(c.X, c.Y); !ok || kind != c.K {
				diff++
			}
		}
		if diff != 1 {
			t.Fatalf("%s did not isolate one part: %d changed", lesson.ID, diff)
		}
	}
	a, b := TrainingReferences[0], TrainingReferences[1]
	if b.AccelDistance <= a.AccelDistance || b.Finish >= a.Finish {
		t.Fatal("motor quiz no longer matches actual bench tests")
	}
	aMass, aMotors, aGrip := designLessonStats(TrainingTrials[0].Design)
	bMass, bMotors, bGrip := designLessonStats(TrainingTrials[2].Design)
	if bMass <= aMass || bMotors != aMotors || bGrip <= aGrip || TrainingTrials[2].Design.Cost() <= TrainingTrials[0].Design.Cost() {
		t.Fatal("grip quiz no longer matches part definitions")
	}
}

func TestTrainingMasteryInteractiveFlowRetryAndReload(t *testing.T) {
	h := newHarness(t)
	h.g.Load(SceneMap, nil)
	h.frames(2, engine.Input{})
	h.clickButton("Driving school")
	if h.g.Scene().Name != SceneTraining {
		t.Fatal("school entry")
	}
	h.clickButton("One motor")
	if loadTrainingKnowledge(h.h)["motor-count"] {
		t.Fatal("wrong answer recorded mastery")
	}
	r := &textR{}
	h.g.Draw(r)
	if !strings.Contains(strings.Join(r.texts, " "), "Try again.") {
		t.Fatal("wrong answer feedback missing")
	}
	h.clickButton("Two motors")
	if !loadTrainingKnowledge(h.h)["motor-count"] {
		t.Fatal("correct answer did not persist")
	}
	h.clickButton("Drive A")
	for i := 0; i < 60*60 && h.g.Scene().Name == SceneRun; i++ {
		h.g.Tick(engine.FixedDT, engine.Input{Right: true})
	}
	h.frames(2, engine.Input{})
	if h.g.Scene().Name != SceneResult {
		t.Fatal("drive A did not finish")
	}
	h.clickButton("Compare builds")
	if got := trainingPracticeCount(LoadProgress(h.h), trainingLessons[0]); got != 1 {
		t.Fatalf("expected 1 practical proof, got %d", got)
	}
	h.clickButton("Drive B")
	for i := 0; i < 60*60 && h.g.Scene().Name == SceneRun; i++ {
		h.g.Tick(engine.FixedDT, engine.Input{Right: true})
	}
	h.frames(2, engine.Input{})
	if h.g.Scene().Name != SceneResult {
		t.Fatal("drive B did not finish")
	}
	h.clickButton("Compare builds")
	if got := trainingPracticeCount(LoadProgress(h.h), trainingLessons[0]); got != 2 {
		t.Fatalf("expected two practical proofs, got %d", got)
	}
	h.g.Load(SceneTraining, nil)
	h.frames(2, engine.Input{})
	r = &textR{}
	h.g.Draw(r)
	if !strings.Contains(strings.Join(r.texts, " "), "Lesson practised") {
		t.Fatal("completion not restored")
	}
	p := LoadProgress(h.h)
	if p.DailyCredits != 0 || p.HasPart(KGripMotor) || len(p.Levels) != 0 || len(scrapbookCards(p)) != 0 {
		t.Fatal("quiz created unearned reward")
	}
	h.clickButton("Wheel grip")
	h.clickButton("Standard motor")
	if loadTrainingKnowledge(h.h)["grip-upgrade"] {
		t.Fatal("different quiz falsely completed")
	}
	h.clickButton("Grip motor")
	h.clickButton("Drive A")
	h.clickButton("Abort")
	if !h.button("Wheel grip").Primary {
		t.Fatal("return from shared rover jumped to another lesson")
	}
	if !loadTrainingKnowledge(h.h)["grip-upgrade"] {
		t.Fatal("grip answer failed")
	}
	h.clickButton("All drills")
	if h.button("Drive this rover") == nil {
		t.Fatal("old school drill access lost")
	}
}

func TestTrainingMasteryResponsiveBounds(t *testing.T) {
	original := engine.Overscan
	defer func() { engine.Overscan = original }()
	for _, o := range []engine.Vec2{{}, {Y: 400}, {Y: 750}, {X: 230}} {
		engine.Overscan = o
		h := newHarness(t)
		h.g.Load(SceneTraining, nil)
		h.frames(2, engine.Input{})
		layout := trainingLessonGeometry(o)
		if layout.portrait {
			if layout.cards[1].y <= layout.cards[0].y+layout.cards[0].h {
				t.Fatal("portrait cards overlap")
			}
		} else if layout.cards[1].x <= layout.cards[0].x+layout.cards[0].w {
			t.Fatal("landscape cards overlap")
		}
		rects := []lessonRect{layout.cards[0], layout.cards[1]}
		rects = append(rects, layout.topics[:]...)
		rects = append(rects, layout.answers[:]...)
		rects = append(rects, layout.actions[:]...)
		for i, a := range rects {
			if a.x < -o.X || a.y < -o.Y || a.x+a.w > ScreenW+o.X || a.y+a.h > ScreenH+o.Y {
				t.Fatalf("offscreen %+v at overscan %+v", a, o)
			}
			for _, b := range rects[:i] {
				if a.x < b.x+b.w && a.x+a.w > b.x && a.y < b.y+b.h && a.y+a.h > b.y {
					t.Fatalf("rects overlap %+v and %+v", a, b)
				}
			}
		}
		h.clickButton("Wheel grip")
		h.clickButton("Grip motor")
		if !loadTrainingKnowledge(h.h)["grip-upgrade"] {
			t.Fatal("responsive hit targets not usable")
		}
	}
}

// Use the same text-width estimator as wrapping, but observe the actual scene
// draw calls so no question, feedback or labels extends out of the viewport.
type trainingTextBounds struct {
	nullR
	t *testing.T
	o engine.Vec2
}

func (r *trainingTextBounds) Text(s string, x, y, size float64, _ engine.Color, align engine.Align) {
	w := textW(s, size)
	if align == engine.AlignCenter {
		x -= w / 2
	} else if align == engine.AlignRight {
		x -= w
	}
	if x < -r.o.X-1 || x+w > ScreenW+r.o.X+1 || y < -r.o.Y || y+size > ScreenH+r.o.Y {
		r.t.Errorf("clipped text %q x=%g y=%g width=%g", s, x, y, w)
	}
}
func TestTrainingMasteryRenderedTextBounds(t *testing.T) {
	prior := engine.Overscan
	defer func() { engine.Overscan = prior }()
	for _, o := range []engine.Vec2{{}, {Y: 400}, {Y: 750}} {
		engine.Overscan = o
		h := newHarness(t)
		for i, l := range trainingLessons {
			h.g.Load(SceneTraining, trainingView{Lesson: i})
			h.frames(2, engine.Input{})
			h.g.Draw(&trainingTextBounds{t: t, o: o})
			h.clickButton(l.Options[1-l.Correct])
			h.g.Draw(&trainingTextBounds{t: t, o: o})
			h.clickButton(l.Options[l.Correct])
			h.g.Draw(&trainingTextBounds{t: t, o: o})
		}
	}
}
