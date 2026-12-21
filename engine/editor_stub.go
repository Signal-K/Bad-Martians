//go:build !hm_editor

package engine

// Editor is an empty placeholder in player builds. The complete inspector and
// its runtime hooks are compiled only for maintainer builds.
type Editor struct{}

func (g *Game) SetEditor(bool)                             {}
func (g *Game) editorSceneChanged()                        {}
func (g *Game) editorTick(float64, Input, bool, bool) bool { return false }
func (g *Game) drawEditorIfActive(Renderer)                {}
