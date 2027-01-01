//go:build js && wasm

// Command wasm is the browser build: Ebitengine on a canvas, with storage and
// events bridged to web/host.js (localStorage + PocketBase).
package main

import (
	"strconv"
	"syscall/js"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/signal-k/haphazard-martians/client"
	"github.com/signal-k/haphazard-martians/engine"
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

func (g *firstFrameGame) Layout(w, h int) (int, int) {
	// Read actual browser safe-area env values; normalized by CSS viewport width.
	if w > 0 {
		v := js.Global().Get("document").Call("getElementById", "hm-safe-insets")
		if !v.IsNull() {
			st := js.Global().Call("getComputedStyle", v)
			get := func(k string) float64 {
				n := js.Global().Call("parseFloat", st.Get(k)).Float()
				if n >= 0 {
					return n / float64(w)
				}
				return 0
			}
			engine.SafeInsets.Top = get("paddingTop")
			engine.SafeInsets.Bottom = get("paddingBottom")
			engine.SafeInsets.Left = get("paddingLeft")
			engine.SafeInsets.Right = get("paddingRight")
		}
	}
	return g.App.Layout(w, h)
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
	// Capture the actual canvas primary-pointer edges before browser frame
	// polling can coalesce a quick tap or shift the drag origin. Never intercept
	// browser default events, secondary fingers or HTML account/dialog controls.
	document := js.Global().Get("document")
	var primary int
	var active bool
	var canvas js.Value
	forward := func(kind string, e js.Value) {
		rect := canvas.Call("getBoundingClientRect")
		w, h := rect.Get("width").Float(), rect.Get("height").Float()
		if w <= 0 || h <= 0 {
			return
		}
		app.BrowserPointer(kind, (e.Get("clientX").Float()-rect.Get("left").Float())/w, (e.Get("clientY").Float()-rect.Get("top").Float())/h)
	}
	document.Call("addEventListener", "pointerdown", js.FuncOf(func(_ js.Value, args []js.Value) any {
		e := args[0]
		t := e.Get("target")
		if active || !e.Get("isPrimary").Bool() || t.Get("tagName").String() != "CANVAS" || e.Get("button").Int() != 0 {
			return nil
		}
		canvas = t
		active = true
		primary = e.Get("pointerId").Int()
		forward("down", e)
		return nil
	}), true)
	for _, k := range []string{"pointermove", "pointerup", "pointercancel"} {
		kind := k
		document.Call("addEventListener", kind, js.FuncOf(func(_ js.Value, args []js.Value) any {
			e := args[0]
			if !active {
				// Mouse hover still previews the currently selected part.
				t := e.Get("target")
				if kind == "pointermove" && e.Get("isPrimary").Bool() && t.Get("tagName").String() == "CANVAS" && e.Get("pointerType").String() == "mouse" {
					canvas = t
					forward("move", e)
				}
				return nil
			}
			if e.Get("pointerId").Int() != primary {
				return nil
			}
			switch kind {
			case "pointermove":
				forward("move", e)
			case "pointerup":
				forward("up", e)
				active = false
			case "pointercancel":
				forward("cancel", e)
				active = false
			}
			return nil
		}), true)
	}
	js.Global().Call("addEventListener", "blur", js.FuncOf(func(js.Value, []js.Value) any {
		if active {
			app.BrowserPointer("cancel", -1, -1)
			active = false
		}
		return nil
	}))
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
