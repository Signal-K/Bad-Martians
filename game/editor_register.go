//go:build hm_editor

package game

import "github.com/signal-k/haphazard-martians/engine"

var LayoutEditor = engine.Layout{Name: "editor", Regions: map[string]engine.Rect{
	"top":      {X: 0, Y: 0, W: ScreenW, H: editorHeaderH},
	"left":     {X: 0, Y: editorHeaderH, W: editorDockW, H: ScreenH - editorHeaderH},
	"viewport": {X: editorViewX, Y: editorViewY, W: editorViewW, H: editorViewH},
	"right":    {X: editorViewX + editorViewW, Y: editorHeaderH, W: editorDockW, H: ScreenH - editorHeaderH},
}}

func registerMaintainerEditor(g *engine.Game) {
	g.RegisterScene(engine.SceneMeta{
		Name: SceneLevelEditor, Title: "Level editor", Type: engine.TypeSandbox, Layout: LayoutEditor,
		Fixture: func(*engine.Game) any { return nil },
	}, levelEditorScene)
}
