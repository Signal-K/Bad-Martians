//go:build !hm_editor

package game

import "github.com/signal-k/haphazard-martians/engine"

func editorPlaytest(*Session) bool                              { return false }
func returnToEditor(*engine.Game, *Session)                     {}
func editorResult(*engine.Game, *ResultArg, *engine.Scene) bool { return false }
