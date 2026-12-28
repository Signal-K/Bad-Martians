package game

import (
	"encoding/json"

	"github.com/signal-k/haphazard-martians/engine"
)

// A checkpoint names a safe destination; a running physics simulation is not
// a durable route. Training attempts resume the lesson, never a half-run.
const lifecycleKey = "hm.lifecycle.v1"

type playerCheckpoint struct {
	Started bool   `json:"started"`
	Route   string `json:"route"`
	Lesson  int    `json:"lesson,omitempty"`
	Trial   int    `json:"trial,omitempty"`
}

func loadCheckpoint(h engine.Host) playerCheckpoint {
	var c playerCheckpoint
	if json.Unmarshal(h.Load(lifecycleKey), &c) != nil {
		return playerCheckpoint{}
	}
	return c
}

func saveCheckpoint(h engine.Host, c playerCheckpoint) {
	c.Started = true
	b, _ := json.Marshal(c)
	h.Save(lifecycleKey, b)
}

// StartPlayer resumes a legitimate checkpoint. Older saves remain returning
// saves, and an authenticated account with delayed restoration starts at Map
// rather than being incorrectly marked as a new guest.
func StartPlayer(g *engine.Game) {
	h := g.Host
	c := loadCheckpoint(h)
	if c.Started {
		switch c.Route {
		case "training-lesson":
			if c.Lesson >= 0 && c.Lesson < len(trainingLessons) {
				g.Load(SceneTraining, trainingView{Lesson: c.Lesson})
				return
			}
		case "training-drill":
			if TrainingTrialFor(c.Trial) != nil {
				g.Load(SceneTraining, trainingView{Drills: true, Trial: c.Trial})
				return
			}
		}
		g.Load(SceneMap, nil)
		return
	}
	if FirstOpen(h) {
		saveCheckpoint(h, playerCheckpoint{Route: "map"})
		Track(h, EvFirstOpen, map[string]any{"route": "bay"})
		g.Load(SceneBuild, FirstMissionSession(h))
		return
	}
	// A restored account with no local checkpoint may still receive one
	// asynchronously. Do not overwrite it by writing a default checkpoint.
	g.Load(SceneMap, nil)
}

func hasReturningProgress(h engine.Host) bool {
	p := LoadProgress(h)
	return WonMissions(p) > 0 || len(p.TrainingTrials) > 0 ||
		len(p.TrainingVerified) > 0 || len(p.DailyCompletions) > 0 ||
		p.Launched > 0 || LoadExpedition(h) != nil || len(loadTrainingKnowledge(h)) > 0
}

// Navigation intents are shared by Back, retry, and result. Save the lesson
// before starting a trial so closing the browser never loses the destination.
func openTraining(g *engine.Game, v trainingView) {
	if v.Drills && TrainingTrialFor(v.Trial) != nil {
		saveCheckpoint(g.Host, playerCheckpoint{Route: "training-drill", Trial: v.Trial})
	} else {
		v.Drills = false
		if v.Lesson < 0 || v.Lesson >= len(trainingLessons) {
			v.Lesson = 0
		}
		saveCheckpoint(g.Host, playerCheckpoint{Route: "training-lesson", Lesson: v.Lesson})
	}
	g.Load(SceneTraining, v)
}

func openTrainingTrial(g *engine.Game, s *Session) {
	if s.TrainingComparison > 0 {
		saveCheckpoint(g.Host, playerCheckpoint{Route: "training-lesson", Lesson: s.TrainingComparison - 1})
	} else {
		saveCheckpoint(g.Host, playerCheckpoint{Route: "training-drill", Trial: s.Level.ID})
	}
	g.Load(SceneRun, s)
}

func returnTraining(g *engine.Game, s *Session) {
	if s.TrainingComparison > 0 {
		openTraining(g, trainingView{Lesson: s.TrainingComparison - 1})
	} else {
		openTraining(g, trainingView{Drills: true, Trial: s.Level.ID})
	}
}

func leaveTraining(g *engine.Game) {
	saveCheckpoint(g.Host, playerCheckpoint{Route: "map"})
	g.Load(SceneMap, nil)
}
