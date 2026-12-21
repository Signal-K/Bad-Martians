//go:build hm_editor

package game

import "github.com/signal-k/haphazard-martians/engine"

func editorPlaytest(s *Session) bool { return s != nil && s.Editor != nil }

func returnToEditor(g *engine.Game, s *Session) {
	if editorPlaytest(s) {
		g.Load(SceneLevelEditor, s.Editor.returnArg())
	}
}

func editorResult(g *engine.Game, ra *ResultArg, s *engine.Scene) bool {
	ses := ra.Session
	if !editorPlaytest(ses) {
		return false
	}
	retry := AddButton(s, 100, 470, 220, 60, "Retry", func() {
		ns := NewSession(ses.Level)
		ns.Design, ns.Name, ns.Editor = ses.Design, ses.Name, ses.Editor
		g.Load(SceneRun, ns)
	})
	retry.Icon, retry.Primary = IconRetry, ra.Outcome != Won
	edit := AddButton(s, 730, 470, 206, 60, "Back to editor", func() { returnToEditor(g, ses) })
	edit.Primary, edit.Icon = true, IconBack
	return true
}
