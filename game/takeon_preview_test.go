package game

import (
	"bytes"
	"testing"

	"github.com/signal-k/haphazard-martians/engine"
)

func TestRetiredLevelEditorRouteLeavesDraftBytesAndStartsMap(t *testing.T) {
	host := engine.NewMemHost()
	index := []byte("[900001]")
	draft := []byte("{\"historical\":\"retained as-is\"}")
	host.Save("hm.level_drafts", index)
	host.Save("hm.level_draft_900001", draft)
	saveCheckpoint(host, playerCheckpoint{Route: "level-editor"})
	g := engine.NewGame(ScreenW, ScreenH, host)
	Setup(g)
	if g.OpenStandalone("level-editor") {
		t.Fatal("retired scene still registered")
	}
	StartPlayer(g)
	g.Tick(engine.FixedDT, engine.Input{})
	if g.Scene().Name != SceneMap {
		t.Fatalf("legacy checkpoint opened %s", g.Scene().Name)
	}
	if !bytes.Equal(host.Load("hm.level_drafts"), index) || !bytes.Equal(host.Load("hm.level_draft_900001"), draft) {
		t.Fatal("retired draft data mutated")
	}
}

func TestTakeOnPreviewResetIsIsolatedFromPlayerProgress(t *testing.T) {
	h := newHarness(t)
	p := LoadProgress(h.h)
	p.RecordRun(1, 2, 3, 30, 950)
	p.Save(h.h)
	before := h.h.Load("hm.progress")
	def := cloneDef(LevelDefs[1])
	if err := OpenTakeOnPreview(h.g, def); err != nil {
		t.Fatal(err)
	}
	h.frames(1, engine.Input{})
	if h.g.Scene().Name != SceneRun {
		t.Fatal("preview did not enter real run")
	}
	h.clickButton("Abort")
	if h.g.Scene().Name != SceneRun {
		t.Fatal("preview abort escaped into removed editor")
	}
	if !bytes.Equal(h.h.Load("hm.progress"), before) {
		t.Fatal("preview altered player progress")
	}
	// Explicit preview result uses the same return state and must not emit/record
	// a campaign win or land on a custom-level editor.
	ses := NewSession(BuildLevel(def))
	ses.Name = "TakeOn preview"
	ses.Design = StarterDesign()
	ses.Preview = &takeOnPreviewArg{Def: def}
	beforeRun := h.count("run")
	h.g.Load(SceneResult, &ResultArg{Session: ses, Outcome: Won, Stars: 2, Objectives: StarFinish | StarGoal, Time: 19, Distance: 100, Samples: 3, Total: 3, Score: ScoreFor(ses.Level, true, 3, 19)})
	h.frames(1, engine.Input{})
	if h.button("Reset preview") == nil {
		t.Fatal("missing preview reset")
	}
	for _, obj := range h.g.Scene().Objects {
		if b, ok := engine.Get[*Button](obj); ok && b.Label == "Next mission" {
			t.Fatal("preview result exposes player progression")
		}
	}
	h.clickButton("Reset preview")
	if h.g.Scene().Name != SceneRun {
		t.Fatal("preview reset did not re-enter isolated run")
	}
	if h.count("run") != beforeRun || !bytes.Equal(h.h.Load("hm.progress"), before) {
		t.Fatal("preview recorded a player outcome")
	}
}
