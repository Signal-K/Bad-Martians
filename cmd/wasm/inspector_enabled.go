//go:build js && wasm && hm_editor

package main

import (
	"syscall/js"

	"github.com/signal-k/haphazard-martians/client"
)

func installInspectorBridge(bridge js.Value, app *client.App) {
	if q := js.Global().Get("URLSearchParams").New(js.Global().Get("location").Get("search")).Call("get", "edit"); !q.IsNull() {
		app.Edit("on")
	}
	bridge.Set("edit", js.FuncOf(func(_ js.Value, a []js.Value) any {
		mode := "toggle"
		if len(a) > 0 {
			mode = a[0].String()
		}
		app.Edit(mode)
		return nil
	}))
}
