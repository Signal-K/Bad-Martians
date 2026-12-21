//go:build js && wasm && !hm_editor

package main

import (
	"syscall/js"

	"github.com/signal-k/haphazard-martians/client"
)

func installInspectorBridge(js.Value, *client.App) {}
