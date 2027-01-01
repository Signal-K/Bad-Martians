package game

import (
	"fmt"
	"strings"

	"github.com/signal-k/haphazard-martians/engine"
)

// OpenTakeOnPreview opens a validated existing-level document inside the real
// editor playtest route. It must run on the game update thread. The caller
// must supply a memory-only Host and a validated, isolated draft.
func OpenTakeOnPreview(g *engine.Game, def LevelDef) error {
	if errs := ValidateLevel(def); len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	design, errs := PlaytestDesign(def)
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	ses := NewSession(BuildLevel(cloneDef(def)))
	ses.Design = design
	ses.Name = "TakeOn preview"
	ses.Editor = &editorArg{Def: cloneDef(def), ExternalPreview: true}
	g.Load(SceneRun, ses)
	return nil
}

// An external preview never opens a second editor. Reset into the same
// validated isolated playtest instead; ordinary in-game editor stays unchanged.
func returnEditorSession(g *engine.Game, ses *Session) {
	if ses.Editor != nil && ses.Editor.ExternalPreview {
		_ = OpenTakeOnPreview(g, ses.Editor.Def)
		return
	}
	g.Load(SceneLevelEditor, ses.Editor.returnArg())
}
