//go:build js && wasm

package main

import (
	"fmt"
	"sync"
	"syscall/js"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/signal-k/haphazard-martians/client"
	"github.com/signal-k/haphazard-martians/engine"
	"github.com/signal-k/haphazard-martians/game"
)

// No data is read or written, even to ordinary guest localStorage.
type previewHost struct{}

func (previewHost) Load(string) []byte  { return nil }
func (previewHost) Save(string, []byte) {}
func (previewHost) Emit(string, []byte) {}

type draft struct {
	def               game.LevelDef
	levelID, revision string
}
type playtest struct {
	app                           *client.App
	bridge                        js.Value
	mu                            sync.Mutex
	pending, current, drawPending *draft
	ready                         bool
}

func (p *playtest) Update() error {
	p.mu.Lock()
	d := p.pending
	p.pending = nil
	p.mu.Unlock()
	if d != nil {
		if e := game.OpenTakeOnPreview(p.app.G, d.def); e != nil {
			p.bridge.Call("failed", d.levelID, d.revision, e.Error())
		} else {
			p.mu.Lock()
			p.current = d
			p.mu.Unlock()
			p.drawPending = d
		}
	}
	return p.app.Update()
}
func (p *playtest) Draw(s *ebiten.Image) {
	p.app.Draw(s)
	if !p.ready {
		p.ready = true
		p.bridge.Call("ready")
	}
	if d := p.drawPending; d != nil {
		p.drawPending = nil
		l := game.BuildLevel(d.def)
		p.bridge.Call("result", d.levelID, d.revision, game.LevelHash(d.def), fmt.Sprintf("%016x", game.TerrainHash(l)), d.def.Length, len(l.Samples))
	}
}
func (p *playtest) Layout(w, h int) (int, int) {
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
	return p.app.Layout(w, h)
}
func main() {
	bridge := js.Global().Get("takeonHMPreview")
	c, e := newCompiler()
	if e != nil {
		bridge.Call("failed", "", "", "invalid embedded baseline")
		return
	}
	app := client.New(previewHost{}, "")
	p := &playtest{app: app, bridge: bridge}
	bridge.Set("request", js.FuncOf(func(_ js.Value, a []js.Value) any {
		if len(a) != 3 {
			return "invalid request"
		}
		id, rev, raw := a[0].String(), a[1].String(), a[2].String()
		def, e := c.decode(id, c.bundle.BaseRevision, rev, raw)
		if e != nil {
			return e.Error()
		}
		p.mu.Lock()
		p.pending = &draft{def, id, rev}
		p.mu.Unlock()
		return ""
	}))
	bridge.Set("reset", js.FuncOf(func(_ js.Value, a []js.Value) any {
		if len(a) != 2 {
			return "invalid reset"
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.current == nil || p.current.levelID != a[0].String() || p.current.revision != a[1].String() {
			return "no matching validated draft"
		}
		p.pending = p.current
		return ""
	}))
	// Ordinary browser pointer controls, no privileged input injection.
	doc := js.Global().Get("document")
	var primary int
	var active bool
	var canvas js.Value
	forward := func(kind string, e js.Value) {
		rect := canvas.Call("getBoundingClientRect")
		w, h := rect.Get("width").Float(), rect.Get("height").Float()
		if w > 0 && h > 0 {
			app.BrowserPointer(kind, (e.Get("clientX").Float()-rect.Get("left").Float())/w, (e.Get("clientY").Float()-rect.Get("top").Float())/h)
		}
	}
	doc.Call("addEventListener", "pointerdown", js.FuncOf(func(_ js.Value, a []js.Value) any {
		e := a[0]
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
	for _, s := range []string{"pointermove", "pointerup", "pointercancel"} {
		kind := s
		doc.Call("addEventListener", kind, js.FuncOf(func(_ js.Value, a []js.Value) any {
			e := a[0]
			if !active || e.Get("pointerId").Int() != primary {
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
	ebiten.SetWindowTitle("HM TakeOn review preview")
	if e := ebiten.RunGame(p); e != nil {
		bridge.Call("failed", "", "", "preview runtime failed")
	}
}
