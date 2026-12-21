//go:build !hm_editor

package client

import "github.com/signal-k/haphazard-martians/engine"

func readInspectorKeys(*engine.Input)                {}
func applyInspectorRequest(*App, int, *engine.Input) {}
