package game

import (
	"testing"

	"github.com/signal-k/haphazard-martians/engine"
)

func reopenPlayer(h engine.Host) *engine.Game {
	g := engine.NewGame(ScreenW, ScreenH, h)
	Setup(g)
	StartPlayer(g)
	g.Tick(engine.FixedDT, engine.Input{})
	return g
}

func TestLifecycleFirstOpenIsOneTimeEvenWithoutWin(t *testing.T) {
	h := engine.NewMemHost()
	if g := reopenPlayer(h); g.Scene().Name != SceneBuild {
		t.Fatalf("fresh route: %s", g.Scene().Name)
	}
	if g := reopenPlayer(h); g.Scene().Name != SceneMap {
		t.Fatalf("returning route: %s", g.Scene().Name)
	}
	if TutorialDone(h) {
		t.Fatal("startup must not mark tutorial done")
	}
	n := 0
	for _, e := range h.Events {
		if e.Name == "track" && string(e.Payload) == "{\"event\":\"hm_first_open\",\"props\":{\"route\":\"bay\"}}" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("first event count %d", n)
	}
}

func TestLifecycleTrainingCheckpointAndSafeReturn(t *testing.T) {
	h := engine.NewMemHost()
	g := reopenPlayer(h)
	openTraining(g, trainingView{Lesson: 1})
	answerTrainingQuestion(h, trainingLessons[1], trainingLessons[1].Correct)
	openTrainingTrial(g, trainingComparisonSession(trainingLessons[1].A, 1))
	g = reopenPlayer(h)
	if g.Scene().Name != SceneTraining || loadCheckpoint(h).Lesson != 1 || !loadTrainingKnowledge(h)[trainingLessons[1].ID] {
		t.Fatal("a trial in flight must reopen its saved lesson with quiz intact")
	}
	p := LoadProgress(h)
	p.RecordTraining(821, 15, 7)
	p.Save(h)
	returnTraining(g, trainingComparisonSession(821, 1))
	g = reopenPlayer(h)
	if g.Scene().Name != SceneTraining || loadCheckpoint(h).Lesson != 1 || LoadProgress(h).TrainingCount(false) != 1 {
		t.Fatal("completed trial must preserve lesson and result")
	}
	leaveTraining(g)
	if g = reopenPlayer(h); g.Scene().Name != SceneMap {
		t.Fatal("map exit must replace training checkpoint")
	}
	if TutorialDone(h) {
		t.Fatal("training must not silently finish tutorial")
	}
}

func TestLifecycleLegacyProgressAndPendingAccount(t *testing.T) {
	for _, signedIn := range []bool{false, true} {
		h := engine.NewMemHost()
		if signedIn {
			h.Save("account", []byte("{\"signed_in\":true,\"sync\":\"syncing\"}"))
		} else {
			p := LoadProgress(h)
			p.RecordTraining(821, 15, 7)
			p.Save(h)
		}
		if g := reopenPlayer(h); g.Scene().Name != SceneMap {
			t.Fatalf("legacy/late restore reopened first-run Bay: %s", g.Scene().Name)
		}
		if signedIn && loadCheckpoint(h).Started {
			t.Fatal("pending account must not overwrite its remote checkpoint with a default")
		}
	}
}
