package game

import (
	"fmt"
	"strings"

	"github.com/signal-k/haphazard-martians/engine"
)

// OpenTakeOnPreview opens a validated existing-level document inside the real
// memory-only playtest route. It must run on the game update thread. The caller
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
	ses.Preview = &takeOnPreviewArg{Def: cloneDef(def)}
	g.Load(SceneRun, ses)
	return nil
}

// takeOnPreviewArg carries only a validated definition, not player editor state.
type takeOnPreviewArg struct{ Def LevelDef }

// A TakeOn reset remains in the same isolated, validated playtest.
func resetTakeOnPreview(g *engine.Game, ses *Session) {
	if ses.Preview != nil {
		_ = OpenTakeOnPreview(g, ses.Preview.Def)
	}
}
