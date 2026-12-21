//go:build hm_editor

package client

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/signal-k/haphazard-martians/engine"
)

func readInspectorKeys(in *engine.Input) {
	in.ToggleEdit = inpututil.IsKeyJustPressed(ebiten.KeyF1) || inpututil.IsKeyJustPressed(ebiten.KeyBackquote)
	in.Pause = inpututil.IsKeyJustPressed(ebiten.KeyP)
	in.Step = inpututil.IsKeyJustPressed(ebiten.KeyPeriod)
	in.Delete = inpututil.IsKeyJustPressed(ebiten.KeyDelete) || inpututil.IsKeyJustPressed(ebiten.KeyBackspace)
}

func applyInspectorRequest(a *App, mode int, in *engine.Input) {
	switch mode {
	case 1:
		a.G.SetEditor(true)
	case 2:
		a.G.SetEditor(false)
	case 3:
		in.ToggleEdit = true
	}
}
