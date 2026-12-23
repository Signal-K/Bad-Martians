//go:build js && wasm

// Command wasm is the browser build: Ebitengine on a canvas, with storage and
// events bridged to web/host.js (localStorage + PocketBase).
package main

import (
	"strconv"
	"syscall/js"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/signal-k/haphazard-martians/client"
	"github.com/signal-k/haphazard-martians/game"
)

type jsHost struct{ bridge js.Value }

func (h jsHost) Load(key string) []byte {
	v := h.bridge.Call("load", key)
	if v.IsNull() || v.IsUndefined() {
		return nil
	}
	return []byte(v.String())
}
func (h jsHost) Save(key string, b []byte)   { h.bridge.Call("save", key, string(b)) }
func (h jsHost) Emit(event string, p []byte) { h.bridge.Call("emit", event, string(p)) }

// Photo hands a PNG to the page, which shares or downloads it.
func (h jsHost) Photo(name string, png []byte) {
	u8 := js.Global().Get("Uint8Array").New(len(png))
	js.CopyBytesToJS(u8, png)
	h.bridge.Call("photo", name, u8)
}

// firstFrameGame dismisses the web loading screen only after drawing.
type firstFrameGame struct {
	*client.App
	bridge js.Value
	ready  bool
}

func (g *firstFrameGame) Draw(screen *ebiten.Image) {
	g.App.Draw(screen)
	if !g.ready {
		g.ready = true
		if f := g.bridge.Get("frameReady"); f.Type() == js.TypeFunction {
			f.Invoke()
		}
	}
}

func main() {
	bridge := js.Global().Get("haphazard")
	ebiten.SetWindowTitle("Haphazard Martians")
	// ?scene=build opens one scene on its own fixture.
	scene := js.Global().Get("URLSearchParams").New(js.Global().Get("location").Get("search")).Call("get", "scene")
	name := ""
	if !scene.IsNull() {
		name = scene.String()
	}
	if lv := js.Global().Get("URLSearchParams").New(js.Global().Get("location").Get("search")).Call("get", "level"); !lv.IsNull() {
		if n, err := strconv.Atoi(lv.String()); err == nil && game.GetLevel(n) != nil {
			game.FixtureLevel = n
		}
	}
	app := client.New(jsHost{bridge}, name)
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
	bridge.Set("refreshProgress", js.FuncOf(func(js.Value, []js.Value) any { app.RefreshProgress(); return nil }))
	bridge.Set("scenes", js.FuncOf(func(js.Value, []js.Value) any { return app.SceneList() }))
	// haphazard.text(s) answers a "prompt" event (the phone text box for the rover name).
	bridge.Set("text", js.FuncOf(func(_ js.Value, a []js.Value) any {
		if len(a) > 0 {
			app.SetText(a[0].String())
		}
		return nil
	}))
	bridge.Set("open", js.FuncOf(func(_ js.Value, a []js.Value) any { app.Open(a[0].String()); return nil }))
	if err := ebiten.RunGame(&firstFrameGame{App: app, bridge: bridge}); err != nil {
		panic(err)
	}
}
