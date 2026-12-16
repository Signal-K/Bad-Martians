package game

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/signal-k/haphazard-martians/engine"
)

// editorArg is what the editor opens on and what a playtest returns to, so
// Abort and the result screen come straight back with the edited document.
type editorArg struct {
	Def LevelDef
	Cam engine.Camera

	// KeepState is set for a playtest return so the editor also keeps the
	// current selection, undo history and view toggles.
	KeepState                                        bool
	ShowGrid, ShowMarkers, Snap, Multi, InspectLevel bool
	Selection                                        []editorSel
	Undo, Redo                                       []LevelDef
	HierScroll, PropScroll                           int
}

// returnArg clones the editing state for a fresh editor scene.
func (a *editorArg) returnArg() editorArg {
	if a == nil {
		return editorArg{}
	}
	out := *a
	out.Def = cloneDef(a.Def)
	out.Selection = append([]editorSel(nil), a.Selection...)
	out.Undo, out.Redo = cloneDefs(a.Undo), cloneDefs(a.Redo)
	return out
}

const (
	levelDraftPrefix   = "hm.level_draft_"
	levelDraftIndexKey = "hm.level_drafts"
	editorMaxUndo      = 40

	// Symmetric editor chrome: header, two equal docks, and the landscape
	// between them. Tests and LayoutEditor read the same numbers.
	editorHeaderH  = 64.0
	editorDockW    = 192.0
	editorViewX    = editorDockW
	editorViewY    = editorHeaderH
	editorViewW    = ScreenW - 2*editorDockW
	editorViewH    = ScreenH - editorHeaderH
	editorHierRows = 4
	editorPropRows = 6
	editorOpenRows = 7

	// Floating viewport controls share one geometry for drawing and hit tests.
	editorViewBtnX = 680.0
	editorViewBtnY = 76.0
	editorViewBtnW = 76.0
	editorViewBtnH = 40.0
	editorViewPopX = 384.0
	editorViewPopY = 122.0
	editorViewPopW = 372.0
	editorViewPopH = 64.0
	editorStatusX  = 204.0
	editorStatusY  = 506.0
	editorStatusW  = 552.0
	editorStatusH  = 26.0
)

// editorDefaultZoom frames a shipped level large enough to read the terrain
// while keeping START at the left edge of the viewport. Tests use this helper.
func editorDefaultZoom(length float64) float64 {
	return math.Max(9, math.Min(16, ScreenW/math.Max(20, length)))
}

type editorSel struct {
	Kind  string // "", "gap", "ramp", "feature", "sample"
	Index int
}

type editorClip struct {
	Kind    string
	Ramp    Ramp
	Feature TerrainFeature
	Gap     Gap
	Sample  SamplePoint
}

type editorProp struct {
	Key   string
	Label string
	Kind  string // text, int, float, uint, cycle
	Value string
}

type levelEditorState struct {
	def       LevelDef
	level     *Level
	cam       engine.Camera
	selection []editorSel
	undo      []LevelDef
	redo      []LevelDef
	clipboard []editorClip
	status    string
	hash      string
	problems  []string
	importErr string
	valid     bool

	showFile, showOpen, showValidate, showView bool
	openScroll, hierScroll                     int
	propScroll                                 int
	pendingField                               string
	importing                                  bool
	showGrid, showMarkers                      bool
	multi, snap                                bool
	inspectLevel                               bool

	dragging    bool
	panning     bool
	pressToggle bool
	dragBefore  LevelDef
	dragSel     editorSel
	dragDirty   bool
	last        engine.Vec2
	prevUp      bool
	prevDown    bool
	wheelAcc    float64

	// The buttons whose labels/states change as the document changes.
	hierRows                       []*Button
	propRows                       []*Button
	openRows                       []*Button
	baseButtons                    []*Button // all normal chrome, hidden behind sheets
	btnSave                        *Button
	btnExport                      *Button
	btnPlay                        *Button
	btnUndo                        *Button
	btnRedo                        *Button
	btnCopy                        *Button
	btnPaste                       *Button
	btnDelete                      *Button
	btnMulti                       *Button
	btnView                        *Button
	btnZoomOut, btnZoomIn          *Button
	btnGrid                        *Button
	btnMarkers                     *Button
	btnSnap                        *Button
	btnPropsUp, btnPropsDown       *Button
	btnHierUp, btnHierDown         *Button
	btnNew, btnOpen, btnImport     *Button
	btnCloseFile                   *Button
	btnOpenUp, btnOpenDown         *Button
	btnCloseOpen, btnCloseValidate *Button

	host     engine.Host
	autosave func()
	commit   func(before LevelDef, msg string)
	undoOne  func()
	redoOne  func()
	resetCam func()
}

func cloneDefs(defs []LevelDef) []LevelDef {
	out := make([]LevelDef, len(defs))
	for i, d := range defs {
		out[i] = cloneDef(d)
	}
	return out
}

func cloneDef(d LevelDef) LevelDef {
	c := d
	c.Mix = d.Mix
	if d.Kit != nil {
		c.Kit = make(map[Kind]int, len(d.Kit))
		for k, n := range d.Kit {
			c.Kit[k] = n
		}
	}
	c.Gaps = append([]Gap(nil), d.Gaps...)
	c.Ramps = append([]Ramp(nil), d.Ramps...)
	c.Features = append([]TerrainFeature(nil), d.Features...)
	c.SamplePoints = append([]SamplePoint(nil), d.SamplePoints...)
	return c
}

func safeBuildLevel(def LevelDef) (l *Level) {
	defer func() {
		if recover() != nil {
			l = nil
		}
	}()
	return BuildLevel(def)
}

func draftKeyFor(id int) string { return levelDraftPrefix + strconv.Itoa(id) }

func draftIDs(h engine.Host) []int {
	var ids []int
	if b := h.Load(levelDraftIndexKey); b != nil {
		_ = json.Unmarshal(b, &ids)
	}
	return ids
}

func saveDraft(h engine.Host, def LevelDef) ([]byte, error) {
	b, err := MarshalLevel(def)
	if err != nil {
		return nil, err
	}
	h.Save(draftKeyFor(def.ID), b)
	ids := draftIDs(h)
	found := false
	for _, id := range ids {
		if id == def.ID {
			found = true
		}
	}
	if !found {
		ids = append(ids, def.ID)
	}
	raw, _ := json.Marshal(ids)
	h.Save(levelDraftIndexKey, raw)
	return b, nil
}

func nextDraftID(h engine.Host) int {
	used := map[int]bool{}
	for _, d := range LevelDefs {
		used[d.ID] = true
	}
	for _, m := range Missions {
		used[m.Level.ID] = true
	}
	for _, m := range DailyRotations {
		used[m.Level.ID] = true
	}
	for _, id := range draftIDs(h) {
		used[id] = true
	}
	for id := 900001; ; id++ {
		if !used[id] {
			return id
		}
	}
}

func newEditorLevel(id int) LevelDef {
	d := LevelDef{
		ID: id, Name: "New Level", Blurb: "", Biome: "plains", Length: 100, Seed: 1,
		Credits: 28, Par: 20, Hill: 1, Traction: 1,
		Kit:          map[Kind]int{KFrame: 8, KWheel: 4, KMotor: 3, KMast: 1},
		SamplePoints: []SamplePoint{{At: 0.3, Height: 1.0}, {At: 0.55, Height: 1.2}, {At: 0.8, Height: 1.0}},
	}
	d.Mix[Soil], d.Mix[Bedrock], d.Mix[Sand] = 4, 3, 1
	return d
}

type editorOpenEntry struct {
	Label string
	Def   LevelDef
}

func openEntries(h engine.Host) []editorOpenEntry {
	var out []editorOpenEntry
	for _, id := range draftIDs(h) {
		b := h.Load(draftKeyFor(id))
		if b == nil {
			continue
		}
		d, err := ParseLevel(b)
		if err != nil {
			continue
		}
		out = append(out, editorOpenEntry{Label: fmt.Sprintf("Open draft %d %s", d.ID, d.Name), Def: d})
	}
	for _, d := range LevelDefs {
		out = append(out, editorOpenEntry{Label: fmt.Sprintf("Open level %d %s", d.ID, d.Name), Def: d})
	}
	for _, m := range Missions {
		out = append(out, editorOpenEntry{Label: fmt.Sprintf("Open mission %d %s", m.Level.ID, m.Level.Name), Def: m.Level})
	}
	for _, m := range DailyRotations {
		out = append(out, editorOpenEntry{Label: fmt.Sprintf("Open rotation %d %s", m.Level.ID, m.Level.Name), Def: m.Level})
	}
	return out
}

func levelEditorScene(g *engine.Game, arg any) *engine.Scene {
	st := &levelEditorState{showGrid: true, showMarkers: true, snap: true}
	var back *editorArg
	switch a := arg.(type) {
	case editorArg:
		back = &a
	case *editorArg:
		back = a
	}
	if back != nil && back.Def.ID > 0 {
		st.def = cloneDef(back.Def)
		st.cam = back.Cam
		if back.KeepState {
			st.showGrid, st.showMarkers, st.snap = back.ShowGrid, back.ShowMarkers, back.Snap
			st.multi, st.inspectLevel = back.Multi, back.InspectLevel
			st.selection = append([]editorSel(nil), back.Selection...)
			st.undo, st.redo = cloneDefs(back.Undo), cloneDefs(back.Redo)
			st.hierScroll, st.propScroll = back.HierScroll, back.PropScroll
		}
	} else if len(LevelDefs) > 0 {
		st.def = cloneDef(LevelDefs[0])
	}
	st.status = "Select an item to inspect it, or use the palette to add one"
	if back != nil && back.KeepState {
		st.status = "Back in the editor"
	}
	st.host = g.Host
	s := newScene()

	// A light cream workspace with terracotta accents keeps the editor bright,
	// legible and clearly separate from the game's dark play scenes.
	edPanel := engine.RGB(251, 247, 240)
	edCard := engine.RGB(255, 253, 249)
	edCardHi := engine.RGB(241, 233, 222)
	edLine := engine.RGB(219, 206, 190)
	edLineStrong := engine.RGB(190, 171, 153)
	edControlLine := engine.RGB(152, 130, 111) // 3.4:1 on cream for control edges
	edText := engine.RGB(54, 40, 34)
	edMuted := engine.RGB(125, 106, 94)
	edInkLight := engine.RGB(255, 251, 245)
	edAccent := engine.RGB(222, 101, 54)
	edAccentHi := engine.RGB(186, 77, 37)
	edSage := engine.RGB(84, 124, 96)
	edSageSoft := engine.RGB(222, 236, 224)
	edGood := engine.RGB(50, 126, 82)
	edWarn := engine.RGB(190, 63, 48)
	edGold := engine.RGB(204, 156, 56)
	edLilac := engine.RGB(145, 110, 188)
	edTeal := engine.RGB(50, 148, 142)
	edAmber := engine.RGB(208, 136, 66)
	edSky := engine.RGB(66, 144, 196)
	edShadow := engine.RGB(64, 42, 28)

	// softRect draws a symmetric chamfered card. All editor chrome uses one
	// shape language: warm cards with thin clay borders and small corner cuts.
	softRect := func(r engine.Renderer, x, y, w, h, cut float64, fill, line engine.Color) {
		if cut > w/2 {
			cut = w / 2
		}
		if cut > h/2 {
			cut = h / 2
		}
		pts := []engine.Vec2{
			engine.V(x+cut, y), engine.V(x+w-cut, y), engine.V(x+w, y+cut), engine.V(x+w, y+h-cut),
			engine.V(x+w-cut, y+h), engine.V(x+cut, y+h), engine.V(x, y+h-cut), engine.V(x, y+cut),
		}
		r.Poly(pts, fill)
		if line.A != 0 {
			for i := range pts {
				r.Line(pts[i], pts[(i+1)%len(pts)], 1.5, line)
			}
		}
	}

	viewport := engine.Rect{X: editorViewX, Y: editorViewY, W: editorViewW, H: editorViewH}
	resetCamera := func() {
		st.cam.Zoom = editorDefaultZoom(st.def.Length)
		cx := -2.5 + editorViewW/st.cam.Zoom/2
		cy := 2.0
		if lvl := safeBuildLevel(st.def); lvl != nil {
			st.level = lvl
			cy = lvl.Terrain.HeightAt(cx) + 2
		}
		st.cam.Pos = engine.V(cx+(ScreenW/2-(viewport.X+viewport.W/2))/st.cam.Zoom, cy+((viewport.Y+viewport.H/2)-ScreenH/2)/st.cam.Zoom)
		st.cam.Screen = engine.V(ScreenW, ScreenH)
		s.Cam = st.cam
	}

	// drawButton paints toolbar and list buttons. Active mode toggles use sage;
	// the main action and the selected list row use terracotta.
	drawButton := func(b *Button, r engine.Renderer, text string, toggle bool) {
		fill, line, ink := edCard, edControlLine, edText
		switch {
		case b.Disabled:
			fill, line, ink = edPanel, edLine.Alpha(140), edMuted.Alpha(130)
		case b.Held:
			fill, line, ink = edCardHi, edAccentHi, edText
		case b.Primary && toggle:
			fill, line, ink = edSageSoft, edSage, edText
		case b.Primary:
			fill, line, ink = edAccentHi, edAccentHi, edInkLight
		}
		softRect(r, b.X, b.Y, b.W, b.H, 6, fill, line)
		sz := 12.0
		for sz > 8 && textW(text, sz) > b.W-10 {
			sz -= 0.5
		}
		if textW(text, sz) > b.W-6 {
			text = clip(text, max(1, int((b.W-6)/(sz*0.6))))
		}
		r.Text(text, b.X+b.W/2, b.Y+b.H/2-sz/2-1, sz, ink, engine.AlignCenter)
	}
	drawSmall := func(b *Button, r engine.Renderer, text string) { drawButton(b, r, text, false) }
	edBtnWith := func(x, y, w, h float64, label string, fn func(), custom func(*Button, engine.Renderer)) *Button {
		b := AddButton(s, x, y, w, h, label, fn)
		b.Custom = func(btn *Button, r engine.Renderer) { custom(btn, r) }
		return b
	}
	edBtn := func(x, y, w, h float64, label string, fn func()) *Button {
		return edBtnWith(x, y, w, h, label, fn, func(b *Button, r engine.Renderer) { drawButton(b, r, b.Label, false) })
	}
	edToggleBtn := func(x, y, w, h float64, label string, fn func()) *Button {
		return edBtnWith(x, y, w, h, label, fn, func(b *Button, r engine.Renderer) { drawButton(b, r, b.Label, true) })
	}
	drawPaletteButton := func(b *Button, r engine.Renderer, accent engine.Color) {
		fill, line, ink := edCard, edControlLine, edText
		if b.Held {
			fill, line = edCardHi, edAccentHi
		}
		softRect(r, b.X, b.Y, b.W, b.H, 6, fill, line)
		sz := 12.0
		for sz > 9 && textW(b.Label, sz)+18 > b.W-6 {
			sz -= 0.5
		}
		start := b.X + (b.W-(textW(b.Label, sz)+18))/2
		r.Circle(engine.V(start+4, b.Y+b.H/2), 3.5, accent, true)
		r.Text(b.Label, start+14, b.Y+b.H/2-sz/2-1, sz, ink, engine.AlignLeft)
	}

	drawViewButton := func(b *Button, r engine.Renderer) {
		fill, line, ink := edCard, edControlLine, edText
		if b.Held {
			fill, line, ink = edCardHi, edAccentHi, edText
		} else if b.Primary {
			fill, line, ink = edSageSoft, edSage, edText
		}
		softRect(r, b.X, b.Y, b.W, b.H, 6, fill, line)
		r.Text("View", b.X+b.W/2, b.Y+6, 11.5, ink, engine.AlignCenter)
		// On dots are filled sage; off dots are hollow rings, so state does not
		// depend on colour alone.
		for i, on := range []bool{st.showGrid, st.showMarkers, st.snap} {
			p := engine.V(b.X+b.W/2-11+float64(i)*11, b.Y+27)
			if on {
				r.Circle(p, 3.5, edSage, true)
			} else {
				r.Circle(p, 3.0, edMuted, false)
			}
		}
	}

	// Shared sheet chrome: dimmed backdrop, shadow, paper card, title, hint.
	drawSheet := func(r engine.Renderer, x, y, w, h float64, title, sub string) {
		r.Rect(0, 0, ScreenW, ScreenH, edShadow.Alpha(86), true)
		softRect(r, x+4, y+5, w, h, 12, edShadow.Alpha(28), engine.Color{})
		softRect(r, x, y, w, h, 12, edPanel, edLineStrong)
		r.Text(title, x+20, y+14, 16, edAccentHi, engine.AlignLeft)
		r.Text(sub, x+20, y+34, 10.5, edMuted, engine.AlignLeft)
	}

	// File sheet buttons show a title and a short hint, like a small menu.
	drawFileAction := func(b *Button, r engine.Renderer, title, sub string) {
		fill, line := edCard, edControlLine
		if b.Held {
			fill, line = edCardHi, edAccentHi
		}
		softRect(r, b.X, b.Y, b.W, b.H, 8, fill, line)
		r.Text(title, b.X+16, b.Y+10, 14, edText, engine.AlignLeft)
		r.Text(sub, b.X+16, b.Y+32, 9.5, edMuted, engine.AlignLeft)
	}

	// Inspector property text with key/value columns for property rows.
	drawPropButton := func(b *Button, r engine.Renderer, prop editorProp) {
		fill, line, ink := edCard, edControlLine, edText
		if b.Held {
			fill, line, ink = edCardHi, edAccentHi, edText
		} else if st.pendingField == prop.Key {
			line = edAccentHi
		}
		softRect(r, b.X, b.Y, b.W, b.H, 6, fill, line)
		label := prop.Label + ":"
		val := prop.Value
		sz := 11.0
		for sz > 8 && textW(label, sz) > 78 {
			sz -= 0.5
		}
		r.Text(label, b.X+9, b.Y+10, sz, edMuted, engine.AlignLeft)
		vsz := 12.0
		for vsz > 8 && textW(val, vsz) > b.W-92 {
			vsz -= 0.5
		}
		if textW(val, vsz) > b.W-86 {
			val = clip(val, max(1, int((b.W-86)/(vsz*0.6))))
		}
		r.Text(val, b.X+b.W-9, b.Y+10, vsz, ink, engine.AlignRight)
	}

	// validationSheet builds the Validation rows and sizes the card from them,
	// so drawing and button placement share one geometry source.
	type validateRow struct {
		Text    string
		X       float64
		Size    float64
		Advance float64
		Gap     float64
		Col     engine.Color
	}
	validationSheet := func() (rows []validateRow, cardH, closeY float64) {
		const top = 112.0
		add := func(text string, x, size, advance, gap float64, col engine.Color) {
			rows = append(rows, validateRow{Text: text, X: x, Size: size, Advance: advance, Gap: gap, Col: col})
		}
		if st.importErr != "" {
			ls := wrapText("Import: "+st.importErr, 12.5, 464)
			for i, ln := range ls {
				gap := 0.0
				if i == len(ls)-1 {
					gap = 6
				}
				add(ln, 248, 12.5, 18, gap, edWarn)
			}
		}
		if len(st.problems) == 0 && st.importErr == "" {
			add("Valid. No problems found.", 266, 14, 24, 0, edGood)
			add("Level hash "+st.hash, 266, 12, 16, 0, edMuted)
		}
		for _, p := range st.problems {
			ls := wrapText("• "+p, 12.5, 464)
			for i, ln := range ls {
				gap := 0.0
				if i == len(ls)-1 {
					gap = 4
				}
				add(ln, 248, 12.5, 18, gap, edWarn)
			}
		}
		contentH := 0.0
		for _, row := range rows {
			contentH += row.Advance + row.Gap
		}
		cardH = math.Max(184, math.Min(408, 150+math.Min(contentH, 262)))
		return rows, cardH, top + cardH - 60
	}

	// ---- document operations ----
	var refresh func()
	refresh = func() {
		st.problems = ValidateLevel(st.def)
		st.valid = len(st.problems) == 0
		st.hash = LevelHash(st.def)
		st.level = safeBuildLevel(st.def)
		st.cleanSelection()
		st.cam.Screen = engine.V(ScreenW, ScreenH)
		s.Cam = st.cam
		modal := st.showFile || st.showOpen || st.showValidate
		hasSel := len(st.selection) > 0
		showProps := hasSel || st.inspectLevel
		hier := st.hierarchy()
		maxH := len(hier) - len(st.hierRows)
		st.hierScroll = max(0, min(maxH, st.hierScroll))
		st.btnHierUp.Disabled = st.hierScroll <= 0
		st.btnHierDown.Disabled = st.hierScroll >= maxH
		for i, b := range st.hierRows {
			idx := st.hierScroll + i
			if modal || idx >= len(hier) {
				b.Hidden = true
				continue
			}
			row := hier[idx]
			b.Hidden = false
			b.Label = row.Name
			if row.Sel.Kind == "" {
				b.Primary = st.inspectLevel && !hasSel
			} else {
				b.Primary = st.isSelected(row.Sel)
			}
			b.Custom = func(btn *Button, r engine.Renderer) { drawSmall(btn, r, btn.Label) }
			sel := row.Sel
			b.OnClick = func() { st.clickSelect(sel); refresh() }
		}
		props := st.props()
		maxP := len(props) - len(st.propRows)
		st.propScroll = max(0, min(maxP, st.propScroll))
		for i, b := range st.propRows {
			idx := st.propScroll + i
			if modal || !showProps || idx >= len(props) {
				b.Hidden = true
				continue
			}
			prop := props[idx]
			p := prop
			b.Hidden = false
			b.Label = "Prop " + p.Key
			b.Primary = false
			b.OnClick = func() { st.startProp(p); refresh() }
			b.Custom = func(btn *Button, r engine.Renderer) { drawPropButton(btn, r, p) }
		}
		for _, b := range []*Button{st.btnSave, st.btnExport, st.btnPlay} {
			b.Disabled = !st.valid
		}
		st.btnUndo.Disabled = len(st.undo) == 0
		st.btnRedo.Disabled = len(st.redo) == 0
		st.btnCopy.Disabled = len(st.selection) == 0
		st.btnPaste.Disabled = len(st.clipboard) == 0
		st.btnDelete.Disabled = len(st.selection) == 0
		st.btnMulti.Primary = st.multi
		st.btnView.Primary = st.showView
		st.btnGrid.Primary = st.showGrid
		st.btnMarkers.Primary = st.showMarkers
		st.btnSnap.Primary = st.snap

		// Base chrome hides behind sheets so a dialog is the only thing to read.
		for _, b := range st.baseButtons {
			b.Hidden = modal
		}
		if !modal {
			for _, b := range []*Button{st.btnZoomOut, st.btnZoomIn, st.btnGrid, st.btnMarkers, st.btnSnap} {
				b.Hidden = !st.showView
			}
			st.btnCopy.Hidden = !hasSel
			st.btnPaste.Hidden = !hasSel && len(st.clipboard) == 0
			st.btnDelete.Hidden = !hasSel
			moreProps := showProps && len(props) > len(st.propRows)
			st.btnPropsUp.Hidden = !moreProps
			st.btnPropsDown.Hidden = !moreProps
			st.btnPropsUp.Disabled = st.propScroll <= 0
			st.btnPropsDown.Disabled = st.propScroll >= maxP
		}

		entries := openEntries(g.Host)
		maxO := len(entries) - len(st.openRows)
		st.openScroll = max(0, min(maxO, st.openScroll))
		st.btnOpenUp.Disabled = st.openScroll <= 0
		st.btnOpenDown.Disabled = st.openScroll >= maxO
		for i, b := range st.openRows {
			idx := st.openScroll + i
			if !st.showOpen || idx >= len(entries) {
				b.Hidden = true
				continue
			}
			ent := entries[idx]
			e := ent
			b.Hidden = false
			b.Label = e.Label
			b.Custom = func(btn *Button, r engine.Renderer) { drawSmall(btn, r, btn.Label) }
			b.OnClick = func() {
				st.openDef(cloneDef(e.Def))
				st.showOpen = false
				st.status = "Opened " + e.Def.Name
				resetCamera()
				refresh()
			}
		}
		for _, b := range []*Button{st.btnNew, st.btnOpen, st.btnImport, st.btnExport, st.btnCloseFile} {
			b.Hidden = !st.showFile
		}
		for _, b := range []*Button{st.btnOpenUp, st.btnOpenDown, st.btnCloseOpen, st.btnCloseValidate} {
			b.Hidden = true
		}
		if st.showOpen {
			st.btnOpenUp.Hidden, st.btnOpenDown.Hidden, st.btnCloseOpen.Hidden = false, false, false
		}
		if st.showValidate {
			st.btnCloseValidate.Hidden = false
			_, _, closeY := validationSheet()
			st.btnCloseValidate.Y = closeY
		}
	}

	st.autosave = func() {
		if !st.valid {
			return
		}
		if _, err := saveDraft(g.Host, st.def); err != nil {
			st.status = "Autosave failed: " + err.Error()
		}
	}
	st.commit = func(before LevelDef, msg string) {
		st.importErr = ""
		st.undo = append(st.undo, cloneDef(before))
		if len(st.undo) > editorMaxUndo {
			st.undo = st.undo[len(st.undo)-editorMaxUndo:]
		}
		st.redo = nil
		st.status = msg
		refresh()
		st.autosave()
	}
	st.undoOne = func() {
		if len(st.undo) == 0 {
			return
		}
		st.importErr = ""
		prev := cloneDef(st.def)
		top := st.undo[len(st.undo)-1]
		st.undo = st.undo[:len(st.undo)-1]
		st.redo = append(st.redo, prev)
		st.def = cloneDef(top)
		st.pendingField = ""
		st.status = "Undo"
		refresh()
		st.autosave()
	}
	st.redoOne = func() {
		if len(st.redo) == 0 {
			return
		}
		st.importErr = ""
		prev := cloneDef(st.def)
		top := st.redo[len(st.redo)-1]
		st.redo = st.redo[:len(st.redo)-1]
		st.undo = append(st.undo, prev)
		st.def = cloneDef(top)
		st.pendingField = ""
		st.status = "Redo"
		refresh()
		st.autosave()
	}

	// ---- top bar: Back, File, title, Validate, history, Save, Playtest ----
	base := func(b *Button) *Button {
		st.baseButtons = append(st.baseButtons, b)
		return b
	}
	base(edBtn(14, 12, 64, 40, "Back", func() { g.Load(SceneMap, nil) }))
	base(edBtn(88, 12, 60, 40, "File", func() {
		st.showFile = !st.showFile
		st.showOpen, st.showValidate, st.showView = false, false, false
		refresh()
	}))

	// ---- File sheet actions ----
	fileBtn := func(x, y float64, label, sub string, fn func()) *Button {
		b := edBtnWith(x, y, 188, 56, label, fn, func(btn *Button, r engine.Renderer) {
			drawFileAction(btn, r, label, sub)
		})
		b.Hidden = true
		return b
	}
	st.btnNew = fileBtn(284, 186, "New", "Start a fresh draft", func() {
		d := newEditorLevel(nextDraftID(g.Host))
		before := cloneDef(st.def)
		st.def = d
		st.selection = nil
		st.inspectLevel = false
		st.undo = append(st.undo, before)
		st.redo = nil
		st.showFile, st.showOpen, st.showValidate = false, false, false
		st.status = fmt.Sprintf("New draft %d", d.ID)
		resetCamera()
		refresh()
		st.autosave()
	})
	st.btnOpen = fileBtn(488, 186, "Open", "Saved drafts and levels", func() {
		st.showFile = false
		st.showOpen = true
		st.showValidate, st.showView = false, false
		st.openScroll = 0
		st.status = "Open a saved draft or a shipped level"
		refresh()
	})
	st.btnImport = fileBtn(284, 252, "Import", "Paste level JSON", func() {
		st.showFile = false
		st.pendingField = ""
		st.importing = true
		st.status = "Paste level JSON in the import box"
		g.Host.Emit("import_level", []byte(`{}`))
		refresh()
	})
	st.btnExport = fileBtn(488, 252, "Export", "Download level JSON", func() {
		st.showFile = false
		if !st.valid {
			st.showValidate = true
			st.importErr = ""
			st.status = "Fix validation problems before exporting"
			refresh()
			return
		}
		b, err := MarshalLevel(st.def)
		if err != nil {
			st.status = "Export failed: " + err.Error()
			refresh()
			return
		}
		payload, _ := json.Marshal(map[string]any{
			"filename": fmt.Sprintf("level-%d.json", st.def.ID),
			"body":     string(b),
		})
		g.Host.Emit("export_level", payload)
		st.status = fmt.Sprintf("Exported level %d JSON", st.def.ID)
		refresh()
	})
	st.btnCloseFile = edBtn(410, 338, 140, 40, "Close file", func() {
		st.showFile = false
		refresh()
	})
	st.btnCloseFile.Hidden = true

	base(edBtn(586, 12, 74, 40, "Validate", func() {
		st.showValidate = true
		st.showFile, st.showOpen, st.showView = false, false, false
		st.importErr = ""
		st.problems = ValidateLevel(st.def)
		st.valid = len(st.problems) == 0
		st.status = "Validation panel"
		refresh()
	}))
	st.btnUndo = base(edBtn(670, 12, 56, 40, "Undo", func() { st.undoOne() }))
	st.btnRedo = base(edBtn(736, 12, 56, 40, "Redo", func() { st.redoOne() }))
	st.btnSave = base(edBtn(802, 12, 66, 40, "Save", func() {
		if _, err := saveDraft(g.Host, st.def); err != nil {
			st.status = "Save failed: " + err.Error()
			refresh()
			return
		}
		st.status = fmt.Sprintf("Saved draft %d", st.def.ID)
		refresh()
	}))
	st.btnPlay = base(edBtn(878, 12, 68, 40, "Playtest", func() {
		if !st.valid {
			st.showValidate = true
			st.showFile, st.showOpen, st.showView = false, false, false
			st.importErr = ""
			refresh()
			return
		}
		if _, err := saveDraft(g.Host, st.def); err != nil {
			st.status = "Playtest needs a valid draft: " + err.Error()
			refresh()
			return
		}
		d, errs := PlaytestDesign(st.def)
		if len(errs) > 0 {
			st.status = "No legal rover for this level: " + strings.Join(errs, "; ")
			st.showValidate = true
			st.showFile, st.showOpen, st.showView = false, false, false
			refresh()
			return
		}
		lvl := BuildLevel(cloneDef(st.def))
		ses := NewSession(lvl)
		ses.Design = d
		ses.Name = "Editor playtest"
		ses.Editor = st.playtestArg()
		g.Load(SceneRun, ses)
	}))
	st.btnPlay.Primary = true

	// ---- palette and objects list ----
	palette := []struct {
		label  string
		accent engine.Color
		full   bool
		fn     func()
	}{
		{"+ Ramp", edAccent, false, func() { st.addRamp() }},
		{"+ Gap", edWarn, false, func() { st.addGap() }},
		{"+ Dune", edAmber, false, func() { st.addFeature("dune") }},
		{"+ Crater", edLilac, false, func() { st.addFeature("crater") }},
		{"+ Bank", edTeal, false, func() { st.addFeature("bank") }},
		{"+ Quicksand", edGold, false, func() { st.addFeature("quicksand") }},
		{"+ Sample", edSky, true, func() { st.addSample() }},
	}
	for i, p := range palette {
		p := p
		if p.full {
			base(edBtnWith(8, 92+float64(i/2)*42, 176, 40, p.label, func() {
				p.fn()
				refresh()
			}, func(btn *Button, r engine.Renderer) { drawPaletteButton(btn, r, p.accent) }))
		} else {
			col, row := i%2, i/2
			base(edBtnWith(8+float64(col)*92, 92+float64(row)*42, 84, 40, p.label, func() {
				p.fn()
				refresh()
			}, func(btn *Button, r engine.Renderer) { drawPaletteButton(btn, r, p.accent) }))
		}
	}
	st.btnMulti = base(edToggleBtn(126, 266, 58, 40, "Multi", func() {
		st.multi = !st.multi
		st.status = "Multi-select on"
		if !st.multi {
			st.status = "Multi-select off"
		}
		refresh()
	}))
	for i := 0; i < editorHierRows; i++ {
		b := edBtn(8, 312+float64(i)*42, 176, 40, "Row", nil)
		b.Hidden = true
		st.hierRows = append(st.hierRows, b)
	}
	st.btnHierUp = base(edBtn(8, 488, 84, 40, "List up", func() {
		st.hierScroll = max(0, st.hierScroll-1)
		refresh()
	}))
	st.btnHierDown = base(edBtn(100, 488, 84, 40, "List down", func() {
		st.hierScroll++
		refresh()
	}))

	// ---- View popover ----
	st.btnView = base(edBtnWith(editorViewBtnX, editorViewBtnY, editorViewBtnW, editorViewBtnH, "View", func() {
		st.showView = !st.showView
		refresh()
	}, func(b *Button, r engine.Renderer) { drawViewButton(b, r) }))
	st.btnZoomOut = base(edBtn(394, 134, 68, 40, "Zoom -", func() {
		st.cam.Zoom = math.Max(5, st.cam.Zoom*0.8)
		s.Cam = st.cam
		st.status = fmt.Sprintf("Zoom %.0f px/m", st.cam.Zoom)
		refresh()
	}))
	st.btnZoomIn = base(edBtn(468, 134, 68, 40, "Zoom +", func() {
		st.cam.Zoom = math.Min(70, st.cam.Zoom*1.25)
		s.Cam = st.cam
		st.status = fmt.Sprintf("Zoom %.0f px/m", st.cam.Zoom)
		refresh()
	}))
	st.btnGrid = base(edToggleBtn(542, 134, 56, 40, "Grid", func() {
		st.showGrid = !st.showGrid
		refresh()
	}))
	st.btnMarkers = base(edToggleBtn(604, 134, 76, 40, "Markers", func() {
		st.showMarkers = !st.showMarkers
		refresh()
	}))
	st.btnSnap = base(edToggleBtn(686, 134, 60, 40, "Snap", func() {
		st.snap = !st.snap
		if st.snap {
			st.status = "Snap on: 1 m grid"
		} else {
			st.status = "Snap off"
		}
		refresh()
	}))

	// ---- inspector rows and contextual actions ----
	for i := 0; i < editorPropRows; i++ {
		b := edBtn(776, 136+float64(i)*42, 176, 40, "Prop", nil)
		b.Hidden = true
		st.propRows = append(st.propRows, b)
	}
	st.btnPropsUp = base(edBtn(776, 394, 84, 40, "Props up", func() {
		st.propScroll = max(0, st.propScroll-1)
		refresh()
	}))
	st.btnPropsDown = base(edBtn(868, 394, 84, 40, "Props down", func() {
		st.propScroll++
		refresh()
	}))
	st.btnCopy = base(edBtn(776, 488, 54, 40, "Copy", func() {
		st.copySelection()
		refresh()
	}))
	st.btnPaste = base(edBtn(836, 488, 54, 40, "Paste", func() {
		st.pasteSelection()
		refresh()
	}))
	st.btnDelete = base(edBtn(896, 488, 56, 40, "Delete", func() {
		st.deleteSelection()
		refresh()
	}))

	// ---- Open sheet buttons ----
	for i := 0; i < editorOpenRows; i++ {
		b := edBtn(244, 160+float64(i)*41, 472, 40, "Open row", nil)
		b.Hidden = true
		st.openRows = append(st.openRows, b)
	}
	st.btnOpenUp = edBtn(244, 460, 148, 40, "Open up", func() {
		st.openScroll = max(0, st.openScroll-editorOpenRows)
		refresh()
	})
	st.btnOpenDown = edBtn(402, 460, 148, 40, "Open down", func() {
		st.openScroll += editorOpenRows
		refresh()
	})
	st.btnCloseOpen = edBtn(560, 460, 156, 40, "Close open", func() {
		st.showOpen = false
		if len(st.selection) > 0 {
			st.status = st.selectionStatus()
		} else if st.inspectLevel {
			st.status = "Level properties"
		} else {
			st.status = "Nothing selected"
		}
		refresh()
	})
	st.btnCloseValidate = edBtn(410, 460, 140, 40, "Close validate", func() {
		st.showValidate = false
		st.importErr = ""
		st.status = "Validation closed"
		refresh()
	})
	st.btnCloseOpen.Hidden = true
	st.btnCloseValidate.Hidden = true

	// ---- drawing: world viewport ----
	AddDraw(s, 0, func(cam engine.Camera, r engine.Renderer) {
		body := BodyOf(st.def)
		drawSky(r, cam.Pos.X, body)
		if st.level == nil {
			r.Text("Terrain cannot be built", ScreenW/2, ScreenH/2, sizeBody, colWarn, engine.AlignCenter)
			return
		}
		drawTerrain(r, cam, st.level.Terrain, body)
		if st.showGrid {
			left := cam.ToWorld(engine.V(viewport.X, viewport.Y)).X
			right := cam.ToWorld(engine.V(viewport.X+viewport.W, viewport.Y)).X
			for x := math.Floor(left/5) * 5; x <= right; x += 5 {
				q := cam.ToScreen(engine.V(x, 0))
				r.Line(engine.V(q.X, viewport.Y), engine.V(q.X, viewport.Y+viewport.H), 1, edText.Alpha(20))
			}
		}
		// Start and finish tags sit on the terrain and stay inside the viewport.
		for _, m := range []struct {
			x    float64
			text string
		}{{st.level.StartX, "START"}, {st.level.GoalX, "GOAL"}} {
			h := st.level.Terrain.HeightAt(m.x)
			a := cam.ToScreen(engine.V(m.x, h-2))
			b := cam.ToScreen(engine.V(m.x, h+6))
			// Only draw a tag when its true anchor is on screen; an edge-clamped
			// tag would look like a marker at the wrong world position.
			if a.X < viewport.X+24 || a.X > viewport.X+viewport.W-24 || a.Y < viewport.Y+8 || a.Y > viewport.Y+viewport.H-8 {
				continue
			}
			r.Line(a, b, 2, edText.Alpha(210))
			tx, ty := a.X-24, max(viewport.Y+4, b.Y-24)
			softRect(r, tx, ty, 48, 18, 4, edPanel, edAccent)
			r.Text(m.text, tx+24, ty+3, 10, edText, engine.AlignCenter)
		}
		// gap bands
		for _, g := range st.level.Gaps {
			a := cam.ToScreen(engine.V(g[0], 0))
			b := cam.ToScreen(engine.V(g[1], 0))
			r.Rect(a.X, viewport.Y, math.Max(2, b.X-a.X), viewport.H, edWarn.Alpha(40), true)
			r.Line(engine.V(a.X, viewport.Y), engine.V(a.X, viewport.Y+viewport.H), 2, edWarn.Alpha(170))
			r.Line(engine.V(b.X, viewport.Y), engine.V(b.X, viewport.Y+viewport.H), 2, edWarn.Alpha(170))
		}
		if !st.showMarkers {
			return
		}
		for _, row := range st.hierarchy() {
			if row.Sel.Kind == "" {
				continue
			}
			pos, ok := st.markerPos(row.Sel)
			if !ok {
				continue
			}
			q := cam.ToScreen(pos)
			if q.X < viewport.X-20 || q.X > viewport.X+viewport.W+20 || q.Y < viewport.Y-20 || q.Y > viewport.Y+viewport.H+20 {
				continue
			}
			sel := st.isSelected(row.Sel)
			col := edSky
			switch row.Sel.Kind {
			case "gap":
				col = edWarn
			case "ramp":
				col = edAccentHi
			case "feature":
				switch strings.ToLower(st.def.Features[row.Sel.Index].Type) {
				case "dune":
					col = edAmber
				case "crater":
					col = edLilac
				case "bank":
					col = edTeal
				case "quicksand":
					col = edGold
				default:
					col = edAccentHi
				}
			}
			if sel {
				r.Circle(q, 16, col.Alpha(60), true)
				r.Circle(q, 16, edAccent, false)
			}
			switch row.Sel.Kind {
			case "ramp":
				r.Poly([]engine.Vec2{q.Add(engine.V(0, -9)), q.Add(engine.V(11, 8)), q.Add(engine.V(-11, 8))}, col)
				if sel {
					outline(r, q.X-12, q.Y-10, 24, 20, edAccent)
				}
			case "feature":
				r.Circle(q, 9, col, true)
				r.Circle(q, 9, edInkLight.Alpha(235), false)
			case "gap":
				r.Rect(q.X-9, q.Y-9, 18, 18, col, true)
				r.Rect(q.X-9, q.Y-9, 18, 18, edInkLight.Alpha(235), false)
			case "sample":
				drawStar(r, q.X, q.Y, 10, col)
			}
		}
	})

	// ---- drawing: top bar, docks, and viewport chrome ----
	AddDraw(s, 18, func(_ engine.Camera, r engine.Renderer) {
		// Light chrome: one top bar, equal docks, and the terrain between them.
		r.Rect(0, 0, ScreenW, editorHeaderH, edPanel, true)
		r.Rect(0, editorHeaderH, editorDockW, ScreenH-editorHeaderH, edPanel, true)
		r.Rect(ScreenW-editorDockW, editorHeaderH, editorDockW, ScreenH-editorHeaderH, edPanel, true)
		r.Rect(0, editorHeaderH-1, ScreenW, 1, edLine, true)
		r.Rect(editorDockW-1, editorHeaderH, 1, ScreenH-editorHeaderH, edLine, true)
		r.Rect(ScreenW-editorDockW, editorHeaderH, 1, ScreenH-editorHeaderH, edLine, true)
		// Top bar group separators.
		for _, x := range []float64{166, 665, 797} {
			r.Line(engine.V(x, 16), engine.V(x, 48), 1, edLineStrong.Alpha(150))
		}
		// Title block: one small caption, then the level name and validity dot.
		r.Text("HAPHAZARD MARTIANS  /  LEVEL EDITOR", 180, 13, 8.5, edMuted, engine.AlignLeft)
		statusCol := edGood
		if !st.valid {
			statusCol = edWarn
		}
		r.Circle(engine.V(185, 34), 4.5, statusCol, true)
		title := fmt.Sprintf("%s · #%d", st.def.Name, st.def.ID)
		tsz := 16.5
		for tsz > 10 && textW(title, tsz) > 368 {
			tsz -= 0.5
		}
		if textW(title, tsz) > 370 {
			title = clip(title, max(1, int(370/(tsz*0.6))))
		}
		r.Text(title, 196, 25, tsz, edText, engine.AlignLeft)
		// Dock headings.
		r.Text("ADD", 14, 78, 10, edAccentHi, engine.AlignLeft)
		r.Text("OBJECTS", 14, 281, 10, edAccentHi, engine.AlignLeft)
		r.Text("INSPECTOR", 776, 78, 10, edAccentHi, engine.AlignLeft)
		// Inspector shows either a calm empty state or the selected item.
		if len(st.selection) == 0 && !st.inspectLevel {
			r.Text("Nothing selected", 776, 98, 15, edText, engine.AlignLeft)
			y := 124.0
			for _, ln := range wrapText("Tap an item on the terrain or in Objects to edit its properties.", 11.5, 168) {
				if y > 174 {
					break
				}
				r.Text(ln, 776, y, 11.5, edMuted, engine.AlignLeft)
				y += 16
			}
			softRect(r, 776, 190, 176, 92, 8, edCard, edLine)
			r.Text("QUICK TIPS", 788, 202, 9, edAccentHi, engine.AlignLeft)
			tips := []string{"Drag markers to move.", "Drag ground to pan.", "View: grid, snap, zoom."}
			ty := 220.0
			for _, tip := range tips {
				for _, ln := range wrapText(tip, 10.5, 152) {
					if ty > 268 {
						break
					}
					r.Text(ln, 788, ty, 10.5, edText, engine.AlignLeft)
					ty += 16
				}
			}
		} else {
			obj := st.selName(st.primary())
			if len(st.selection) > 1 {
				obj = fmt.Sprintf("%s (+%d more)", obj, len(st.selection)-1)
			}
			osz := 15.0
			for osz > 9 && textW(obj, osz) > 176 {
				osz -= 0.5
			}
			if textW(obj, osz) > 176 {
				obj = clip(obj, max(1, int(176/(osz*0.6))))
			}
			r.Text(obj, 776, 96, osz, edText, engine.AlignLeft)
			r.Line(engine.V(776, 126), engine.V(952, 126), 1, edLine.Alpha(150))
		}
		// Viewport overlays stay out of sight while a sheet is open.
		if !(st.showFile || st.showOpen || st.showValidate) {
			// Quiet status strip at the bottom of the terrain view.
			sy := editorStatusY + editorStatusH/2
			maxW := editorStatusW - 36
			softRect(r, editorStatusX, editorStatusY, editorStatusW, editorStatusH, 7, edPanel.Alpha(238), edLine)
			r.Circle(engine.V(editorStatusX+13, sy), 3.5, edAccent, true)
			status := st.status
			ssz := 10.5
			for ssz > 8.5 && textW(status, ssz) > maxW-4 {
				ssz -= 0.5
			}
			if textW(status, ssz) > maxW {
				status = clip(status, max(1, int(maxW/(ssz*0.6))))
			}
			r.Text(status, editorStatusX+22, sy-ssz/2-1, ssz, edText, engine.AlignLeft)
			// A compact warning chip appears only when the level has problems.
			if !st.valid {
				msg := fmt.Sprintf("%d problem(s) · open Validate", len(st.problems))
				rw := textW(msg, 10.5) + 38
				softRect(r, editorStatusX, 76, rw, 32, 8, edPanel, edWarn)
				r.Circle(engine.V(editorStatusX+14, 92), 3.5, edWarn, true)
				r.Text(msg, editorStatusX+24, 86, 10.5, edWarn, engine.AlignLeft)
			}
		}
	})

	// ---- drawing: view popover and sheets ----
	AddDraw(s, 19, func(_ engine.Camera, r engine.Renderer) {
		modal := st.showFile || st.showOpen || st.showValidate
		if st.showView && !modal {
			softRect(r, editorViewPopX, editorViewPopY+3, editorViewPopW, editorViewPopH, 10, edShadow.Alpha(26), engine.Color{})
			softRect(r, editorViewPopX, editorViewPopY, editorViewPopW, editorViewPopH, 10, edPanel, edLineStrong)
		}
		if st.showFile {
			drawSheet(r, 260, 118, 440, 290, "FILE", "Start a new level, open a draft, or move level JSON.")
		}
		if st.showValidate {
			rows, cardH, closeY := validationSheet()
			drawSheet(r, 228, 112, 504, cardH, "VALIDATION", fmt.Sprintf("Shared validator · schema %d · physics %d", LevelSchemaVersion, LevelPhysicsVersion))
			const topY = 174.0
			limit := closeY - 24
			fits, y := 0, topY
			for fits < len(rows) {
				row := rows[fits]
				if y+row.Size > limit {
					break
				}
				y += row.Advance + row.Gap
				fits++
			}
			if fits < len(rows) {
				// Reserve the last line for an overflow notice.
				limit -= 18
				fits, y = 0, topY
				for fits < len(rows) {
					row := rows[fits]
					if y+row.Size > limit {
						break
					}
					y += row.Advance + row.Gap
					fits++
				}
			}
			valid := len(st.problems) == 0 && st.importErr == ""
			y = topY
			for i := 0; i < fits; i++ {
				row := rows[i]
				if valid && i == 0 {
					r.Circle(engine.V(254, 182), 4, edGood, true)
				}
				r.Text(row.Text, row.X, y, row.Size, row.Col, engine.AlignLeft)
				y += row.Advance + row.Gap
			}
			if fits < len(rows) {
				r.Text(fmt.Sprintf("+ %d more line(s) hidden · fix these first", len(rows)-fits), 248, y, 11.5, edMuted, engine.AlignLeft)
			}
		}
		if st.showOpen {
			entries := openEntries(g.Host)
			sub := "No saved drafts or shipped levels"
			if len(entries) > 0 {
				start := st.openScroll + 1
				end := min(len(entries), st.openScroll+len(st.openRows))
				sub = fmt.Sprintf("%d levels · rows %d-%d · wheel, arrows or Open up/down", len(entries), start, end)
			}
			drawSheet(r, 228, 112, 504, 408, "OPEN LEVEL OR SAVED DRAFT", sub)
		}
	})

	// ---- pointer and keyboard update ----
	s.OnUpdate = func(float64) {
		in := g.In
		st.cam.Screen = engine.V(ScreenW, ScreenH)
		s.Cam = st.cam
		if in.Replacing {
			if st.importing {
				st.importing = false
				st.doImport(in.Replace)
			} else if st.pendingField != "" {
				st.applyPropText(st.pendingField, in.Replace)
			}
			refresh()
		}
		upEdge := in.Up && !st.prevUp
		downEdge := in.DownKey && !st.prevDown
		st.prevUp, st.prevDown = in.Up, in.DownKey
		if in.Cancel {
			closed := false
			switch {
			case st.showOpen:
				st.showOpen = false
				closed = true
				if len(st.selection) > 0 {
					st.status = st.selectionStatus()
				} else if st.inspectLevel {
					st.status = "Level properties"
				} else {
					st.status = "Nothing selected"
				}
			case st.showFile:
				st.showFile = false
				st.status = "File menu closed"
				closed = true
			case st.showValidate:
				st.showValidate = false
				st.importErr = ""
				st.status = "Validation closed"
				closed = true
			case st.showView:
				st.showView = false
				closed = true
			}
			if closed {
				st.dragging, st.panning = false, false
				refresh()
				return
			}
		}
		if st.showFile || st.showOpen || st.showValidate {
			st.dragging, st.panning = false, false
			changed := false
			if st.showOpen {
				if upEdge {
					st.openScroll = max(0, st.openScroll-1)
					changed = true
				}
				if downEdge {
					st.openScroll++
					changed = true
				}
				if step := wheelRows(&st.wheelAcc, in.Wheel); step != 0 {
					st.openScroll += max(-editorOpenRows, min(editorOpenRows, step))
					changed = true
				}
			}
			if changed {
				refresh()
			}
			return
		}
		if in.Left {
			st.cam.Pos.X -= 5 / st.cam.Zoom
		}
		if in.Right {
			st.cam.Pos.X += 5 / st.cam.Zoom
		}
		if in.Up {
			st.cam.Zoom = math.Min(70, st.cam.Zoom*1.02)
		}
		if in.DownKey {
			st.cam.Zoom = math.Max(5, st.cam.Zoom*0.98)
		}
		if step := wheelRows(&st.wheelAcc, in.Wheel); step != 0 {
			step = max(-editorOpenRows, min(editorOpenRows, step))
			if in.Pointer.X < editorDockW {
				st.hierScroll += step
				refresh()
			} else if in.Pointer.X >= ScreenW-editorDockW {
				st.propScroll += step
				refresh()
			}
		}
		p := in.Pointer
		viewBtn := p.X >= editorViewBtnX && p.X <= editorViewBtnX+editorViewBtnW && p.Y >= editorViewBtnY && p.Y <= editorViewBtnY+editorViewBtnH
		viewPop := st.showView && p.X >= editorViewPopX && p.X <= editorViewPopX+editorViewPopW && p.Y >= editorViewPopY && p.Y <= editorViewPopY+editorViewPopH
		if st.showView && in.Pressed && !viewBtn && !viewPop {
			st.showView = false
			st.dragging, st.panning = false, false
			refresh()
			return
		}
		inView := p.X >= viewport.X && p.X <= viewport.X+viewport.W && p.Y >= viewport.Y && p.Y <= viewport.Y+viewport.H && !viewBtn && !viewPop && p.Y < editorStatusY
		if in.Pressed && inView {
			if hit := st.pick(p, s.Cam); hit.Kind != "" {
				st.pressToggle = false
				if st.multi {
					st.pressToggle = st.isSelected(hit)
					if !st.pressToggle {
						st.selection = append(st.selection, hit)
					}
				} else {
					st.selection = []editorSel{hit}
				}
				st.inspectLevel = false
				st.dragSel = hit
				st.dragBefore = cloneDef(st.def)
				st.dragDirty = false
				st.dragging = true
				st.panning = false
				st.last = p
				st.status = "Dragging " + st.selName(hit)
				refresh()
			} else {
				if !st.multi {
					st.selection = nil
				}
				st.inspectLevel = false
				st.panning = true
				st.dragging = false
				st.last = p
			}
		}
		if in.Down && st.dragging {
			st.dragTo(p)
		} else if in.Down && st.panning {
			d := p.Sub(st.last)
			st.cam.Pos = st.cam.Pos.Add(engine.V(-d.X/st.cam.Zoom, d.Y/st.cam.Zoom))
			st.last = p
		}
		if in.Released {
			if st.dragging && st.dragDirty {
				before := st.dragBefore
				st.undo = append(st.undo, cloneDef(before))
				if len(st.undo) > editorMaxUndo {
					st.undo = st.undo[len(st.undo)-editorMaxUndo:]
				}
				st.redo = nil
				refresh()
				st.autosave()
			} else if st.dragging {
				if st.multi && st.pressToggle {
					st.toggleSelection(st.dragSel)
				}
				if len(st.selection) == 0 {
					st.status = "Nothing selected"
				} else {
					st.status = st.selectionStatus()
				}
				refresh()
			}
			st.dragging, st.panning, st.pressToggle = false, false, false
			st.last = p
		}
	}

	st.resetCam = resetCamera
	// Initialise derived state, hierarchy and inspector rows.
	refresh()
	if st.cam.Zoom == 0 {
		resetCamera()
	} else {
		st.cam.Screen = engine.V(ScreenW, ScreenH)
		s.Cam = st.cam
	}
	return s
}

// ---- state helpers (defined outside the scene closure) ----

// wheelRows turns wheel or touchpad offsets into list rows (about 60px each).
func wheelRows(acc *float64, delta float64) int {
	if delta == 0 {
		return 0
	}
	*acc += delta
	rows := int(*acc / 60)
	if rows != 0 {
		*acc -= float64(rows) * 60
	}
	return rows
}

// playtestArg snapshots the document and editing state for the playtest return.
func (st *levelEditorState) playtestArg() *editorArg {
	return &editorArg{
		Def: cloneDef(st.def), Cam: st.cam, KeepState: true,
		ShowGrid: st.showGrid, ShowMarkers: st.showMarkers, Snap: st.snap,
		Multi: st.multi, InspectLevel: st.inspectLevel,
		Selection: append([]editorSel(nil), st.selection...),
		Undo:      cloneDefs(st.undo), Redo: cloneDefs(st.redo),
		HierScroll: st.hierScroll, PropScroll: st.propScroll,
	}
}

func (st *levelEditorState) cleanSelection() {
	var keep []editorSel
	for _, s := range st.selection {
		if st.selExists(s) {
			keep = append(keep, s)
		}
	}
	st.selection = keep
	if len(keep) > 0 {
		st.inspectLevel = false
	}
}

func (st *levelEditorState) selExists(s editorSel) bool {
	switch s.Kind {
	case "gap":
		return s.Index >= 0 && s.Index < len(st.def.Gaps)
	case "ramp":
		return s.Index >= 0 && s.Index < len(st.def.Ramps)
	case "feature":
		return s.Index >= 0 && s.Index < len(st.def.Features)
	case "sample":
		return s.Index >= 0 && s.Index < len(st.def.SamplePoints)
	case "":
		return true
	}
	return false
}

func (st *levelEditorState) primary() editorSel {
	if len(st.selection) == 0 {
		return editorSel{}
	}
	return st.selection[len(st.selection)-1]
}

func (st *levelEditorState) isSelected(s editorSel) bool {
	for _, x := range st.selection {
		if x == s {
			return true
		}
	}
	return false
}

func (st *levelEditorState) toggleSelection(s editorSel) {
	for i, x := range st.selection {
		if x == s {
			st.selection = append(st.selection[:i], st.selection[i+1:]...)
			return
		}
	}
	st.selection = append(st.selection, s)
}

func (st *levelEditorState) clickSelect(s editorSel) {
	st.importErr = ""
	if s.Kind == "" {
		st.selection = nil
		st.inspectLevel = true
		st.status = "Level properties"
		return
	}
	st.inspectLevel = false
	if st.multi {
		st.toggleSelection(s)
	} else {
		st.selection = []editorSel{s}
	}
	st.status = st.selectionStatus()
}

// selectionStatus names the inspector's primary item and any extra selection.
func (st *levelEditorState) selectionStatus() string {
	if len(st.selection) == 0 {
		return "Nothing selected"
	}
	name := st.selName(st.primary())
	if len(st.selection) > 1 {
		return fmt.Sprintf("Selected %s (+%d more)", name, len(st.selection)-1)
	}
	return "Selected " + name
}

func (st *levelEditorState) selName(s editorSel) string {
	switch s.Kind {
	case "gap":
		return fmt.Sprintf("Gap %d", s.Index+1)
	case "ramp":
		return fmt.Sprintf("Ramp %d", s.Index+1)
	case "feature":
		if s.Index >= 0 && s.Index < len(st.def.Features) {
			return fmt.Sprintf("%s %d", strings.Title(st.def.Features[s.Index].Type), s.Index+1)
		}
	case "sample":
		return fmt.Sprintf("Sample %d", s.Index+1)
	}
	return "Level"
}

type editorHierRow struct {
	Sel  editorSel
	Name string
}

func (st *levelEditorState) hierarchy() []editorHierRow {
	rows := []editorHierRow{{editorSel{}, "Level"}}
	for i, g := range st.def.Gaps {
		rows = append(rows, editorHierRow{editorSel{"gap", i}, fmt.Sprintf("Gap %d (%.0f m)", i+1, g.At*st.def.Length)})
	}
	for i, r := range st.def.Ramps {
		rows = append(rows, editorHierRow{editorSel{"ramp", i}, fmt.Sprintf("Ramp %d (%.0f m)", i+1, r.Foot(st.def.Length))})
	}
	for i, f := range st.def.Features {
		rows = append(rows, editorHierRow{editorSel{"feature", i}, fmt.Sprintf("%s %d (%.0f m)", strings.Title(f.Type), i+1, f.At*st.def.Length)})
	}
	for i, sp := range st.def.SamplePoints {
		rows = append(rows, editorHierRow{editorSel{"sample", i}, fmt.Sprintf("Sample %d (at %.2f)", i+1, sp.At)})
	}
	return rows
}

func (st *levelEditorState) reveal(s editorSel) {
	if s.Kind == "" || len(st.hierRows) == 0 {
		return
	}
	for i, row := range st.hierarchy() {
		if row.Sel != s {
			continue
		}
		if i < st.hierScroll {
			st.hierScroll = i
		} else if i >= st.hierScroll+len(st.hierRows) {
			st.hierScroll = i - len(st.hierRows) + 1
		}
		return
	}
}

func (st *levelEditorState) markerPos(s editorSel) (engine.Vec2, bool) {
	if st.level == nil || !st.selExists(s) {
		return engine.Vec2{}, false
	}
	t := st.level.Terrain
	switch s.Kind {
	case "ramp":
		r := st.def.Ramps[s.Index]
		x := r.Foot(st.def.Length)
		return engine.V(x, t.HeightAt(x)+0.4), true
	case "feature":
		f := st.def.Features[s.Index]
		x := st.def.Length * f.At
		return engine.V(x, t.HeightAt(x)+f.Height+0.4), true
	case "gap":
		g := st.def.Gaps[s.Index]
		x, _ := gapSpan(st.def, g)
		return engine.V(x, t.HeightAt(x-1.0)+0.8), true
	case "sample":
		sp := st.def.SamplePoints[s.Index]
		x := st.def.Length * sp.At
		return engine.V(x, t.HeightAt(x)+sp.Height), true
	}
	return engine.Vec2{}, false
}

func (st *levelEditorState) pick(p engine.Vec2, cam engine.Camera) editorSel {
	if st.level == nil || !st.showMarkers {
		return editorSel{}
	}
	best := 24.0
	hit := editorSel{}
	for _, row := range st.hierarchy() {
		if row.Sel.Kind == "" {
			continue
		}
		pos, ok := st.markerPos(row.Sel)
		if !ok {
			continue
		}
		q := cam.ToScreen(pos)
		d := math.Hypot(q.X-p.X, q.Y-p.Y)
		if d < best {
			best = d
			hit = row.Sel
		}
	}
	return hit
}

func (st *levelEditorState) dragTo(p engine.Vec2) {
	w := st.cam.ToWorld(p)
	if st.dragSel.Kind == "" || st.dragBefore.ID <= 0 {
		return
	}
	var primaryX float64
	switch st.dragSel.Kind {
	case "ramp":
		if st.dragSel.Index >= len(st.dragBefore.Ramps) {
			return
		}
		primaryX = st.dragBefore.Ramps[st.dragSel.Index].Foot(st.dragBefore.Length)
	case "feature":
		if st.dragSel.Index >= len(st.dragBefore.Features) {
			return
		}
		primaryX = st.dragBefore.Length * st.dragBefore.Features[st.dragSel.Index].At
	case "gap":
		if st.dragSel.Index >= len(st.dragBefore.Gaps) {
			return
		}
		primaryX = st.dragBefore.Length * st.dragBefore.Gaps[st.dragSel.Index].At
	case "sample":
		if st.dragSel.Index >= len(st.dragBefore.SamplePoints) {
			return
		}
		primaryX = st.dragBefore.Length * st.dragBefore.SamplePoints[st.dragSel.Index].At
	default:
		return
	}
	target := w.X
	if st.snap {
		target = math.Round(target)
	}
	dx := target - primaryX
	if math.Abs(dx) < 1e-9 && !st.dragDirty {
		return
	}
	st.def = cloneDef(st.dragBefore)
	for _, s := range st.selection {
		switch s.Kind {
		case "ramp":
			if s.Index < len(st.def.Ramps) {
				v := st.dragBefore.Ramps[s.Index]
				v.At = clampAt(st.dragBefore.Length*(v.At+dx/st.dragBefore.Length), st.dragBefore.Length, 0.1, 0.8)
				st.def.Ramps[s.Index] = v
			}
		case "feature":
			if s.Index < len(st.def.Features) {
				v := st.dragBefore.Features[s.Index]
				v.At = clampAt(st.dragBefore.Length*v.At+dx, st.dragBefore.Length, 0.1, 0.9)
				st.def.Features[s.Index] = v
			}
		case "gap":
			if s.Index < len(st.def.Gaps) {
				v := st.dragBefore.Gaps[s.Index]
				v.At = clampAt(st.dragBefore.Length*v.At+dx, st.dragBefore.Length, 0.1, 0.9)
				st.def.Gaps[s.Index] = v
			}
		case "sample":
			if s.Index < len(st.def.SamplePoints) {
				v := st.dragBefore.SamplePoints[s.Index]
				v.At = clampAt(st.dragBefore.Length*v.At+dx, st.dragBefore.Length, 0.1, 0.9)
				st.def.SamplePoints[s.Index] = v
			}
		}
	}
	st.dragDirty = true
	st.problems = ValidateLevel(st.def)
	st.valid = len(st.problems) == 0
	st.hash = LevelHash(st.def)
	st.level = safeBuildLevel(st.def)
	switch st.dragSel.Kind {
	case "ramp":
		if st.dragSel.Index < len(st.def.Ramps) {
			st.status = fmt.Sprintf("%s at %.1f m", st.selName(st.dragSel), st.def.Ramps[st.dragSel.Index].Foot(st.def.Length))
		}
	case "feature":
		if st.dragSel.Index < len(st.def.Features) {
			st.status = fmt.Sprintf("%s at %.1f m", st.selName(st.dragSel), st.def.Features[st.dragSel.Index].At*st.def.Length)
		}
	case "gap":
		if st.dragSel.Index < len(st.def.Gaps) {
			st.status = fmt.Sprintf("%s at %.1f m", st.selName(st.dragSel), st.def.Gaps[st.dragSel.Index].At*st.def.Length)
		}
	case "sample":
		if st.dragSel.Index < len(st.def.SamplePoints) {
			st.status = fmt.Sprintf("%s at %.1f m", st.selName(st.dragSel), st.def.SamplePoints[st.dragSel.Index].At*st.def.Length)
		}
	}
}

func clampAt(x, length, lo, hi float64) float64 {
	if length <= 0 {
		return lo
	}
	at := x / length
	return math.Max(lo, math.Min(hi, at))
}

// ---- property inspector ----

func (st *levelEditorState) props() []editorProp {
	sel := st.primary()
	if sel.Kind == "" {
		d := st.def
		body := d.Body
		if body == "" {
			body = "mars"
		}
		ps := []editorProp{
			{Key: "name", Label: "Name", Kind: "text", Value: d.Name},
			{Key: "biome", Label: "Biome", Kind: "cycle", Value: d.Biome},
			{Key: "body", Label: "Body", Kind: "cycle", Value: body},
			{Key: "credits", Label: "Credits", Kind: "int", Value: strconv.Itoa(d.Credits)},
			{Key: "par", Label: "Par", Kind: "float", Value: fmt.Sprintf("%.1f", d.Par)},
			{Key: "length", Label: "Length", Kind: "float", Value: fmt.Sprintf("%.0f", d.Length)},
			{Key: "hill", Label: "Hill", Kind: "float", Value: fmt.Sprintf("%.1f", d.Hill)},
			{Key: "traction", Label: "Traction", Kind: "float", Value: fmt.Sprintf("%.2f", d.Traction)},
			{Key: "gravity", Label: "Gravity", Kind: "float", Value: fmt.Sprintf("%.1f", d.Gravity)},
			{Key: "seed", Label: "Seed", Kind: "uint", Value: fmt.Sprint(d.Seed)},
			{Key: "stunts", Label: "Stunts req", Kind: "int", Value: strconv.Itoa(d.StuntsRequired)},
			{Key: "max_width", Label: "Max width", Kind: "int", Value: strconv.Itoa(d.MaxWidth)},
			{Key: "max_parts", Label: "Max parts", Kind: "int", Value: strconv.Itoa(d.MaxParts)},
			{Key: "max_motors", Label: "Max motors", Kind: "int", Value: strconv.Itoa(d.MaxMotor)},
			{Key: "blurb", Label: "Blurb", Kind: "text", Value: d.Blurb},
		}
		for _, k := range []Kind{KFrame, KWheel, KMotor, KGripMotor, KMast} {
			ps = append(ps, editorProp{Key: "kit_" + string(k), Label: "Kit " + string(k), Kind: "int", Value: strconv.Itoa(d.Kit[k])})
		}
		if d.Kit == nil {
			for i := range ps {
				if strings.HasPrefix(ps[i].Key, "kit_") {
					ps[i].Value = "open"
					ps[i].Kind = "text"
				}
			}
		}
		return ps
	}
	switch sel.Kind {
	case "ramp":
		if sel.Index < 0 || sel.Index >= len(st.def.Ramps) {
			return nil
		}
		r := st.def.Ramps[sel.Index]
		return []editorProp{
			{Key: "at", Label: "At", Kind: "float", Value: fmt.Sprintf("%.2f", r.At)},
			{Key: "rise", Label: "Rise", Kind: "float", Value: fmt.Sprintf("%.1f", r.Rise)},
			{Key: "run", Label: "Run", Kind: "float", Value: fmt.Sprintf("%.1f", r.Run)},
			{Key: "fall", Label: "Fall", Kind: "float", Value: fmt.Sprintf("%.1f", r.Fall)},
		}
	case "feature":
		if sel.Index < 0 || sel.Index >= len(st.def.Features) {
			return nil
		}
		f := st.def.Features[sel.Index]
		ps := []editorProp{
			{Key: "type", Label: "Type", Kind: "cycle", Value: f.Type},
			{Key: "at", Label: "At", Kind: "float", Value: fmt.Sprintf("%.2f", f.At)},
			{Key: "width", Label: "Width", Kind: "float", Value: fmt.Sprintf("%.1f", f.Width)},
			{Key: "height", Label: "Height", Kind: "float", Value: fmt.Sprintf("%.1f", f.Height)},
		}
		if f.Type == "quicksand" {
			ps = append(ps,
				editorProp{Key: "friction", Label: "Friction", Kind: "float", Value: fmt.Sprintf("%.2f", f.Friction)},
				editorProp{Key: "drag", Label: "Drag", Kind: "float", Value: fmt.Sprintf("%.2f", f.Drag)},
			)
		}
		return ps
	case "gap":
		if sel.Index < 0 || sel.Index >= len(st.def.Gaps) {
			return nil
		}
		g := st.def.Gaps[sel.Index]
		return []editorProp{
			{Key: "at", Label: "At", Kind: "float", Value: fmt.Sprintf("%.2f", g.At)},
			{Key: "width", Label: "Width", Kind: "float", Value: fmt.Sprintf("%.1f", g.Width)},
		}
	case "sample":
		if sel.Index < 0 || sel.Index >= len(st.def.SamplePoints) {
			return nil
		}
		sp := st.def.SamplePoints[sel.Index]
		return []editorProp{
			{Key: "at", Label: "At", Kind: "float", Value: fmt.Sprintf("%.2f", sp.At)},
			{Key: "height", Label: "Height", Kind: "float", Value: fmt.Sprintf("%.1f", sp.Height)},
		}
	}
	return nil
}

func (st *levelEditorState) startProp(p editorProp) {
	st.importErr = ""
	if p.Kind == "cycle" {
		st.cycleProp(p.Key)
		return
	}
	if p.Kind == "text" && strings.HasPrefix(p.Key, "kit_") && st.def.Kit == nil {
		st.cycleProp(p.Key)
		return
	}
	st.pendingField = p.Key
	st.status = "Enter " + p.Label + " in the text box"
	payload, _ := json.Marshal(map[string]any{"title": "Level editor · " + p.Label, "value": p.Value, "max": 120, "theme": "editor"})
	if st.host != nil {
		st.host.Emit("prompt", payload)
	}
}

func (st *levelEditorState) cycleProp(key string) {
	before := cloneDef(st.def)
	sel := st.primary()
	if sel.Kind == "" {
		switch key {
		case "biome":
			idx := 0
			for i, b := range Biomes {
				if b == st.def.Biome {
					idx = i
				}
			}
			st.def.Biome = Biomes[(idx+1)%len(Biomes)]
			st.commit(before, "Biome: "+st.def.Biome)
		case "body":
			ids := []string{"", "mars", "phobos", "deimos", "moon"}
			cur := st.def.Body
			idx := 0
			for i, v := range ids {
				if v == cur {
					idx = i
				}
			}
			st.def.Body = ids[(idx+1)%len(ids)]
			label := st.def.Body
			if label == "" {
				label = "mars"
			}
			st.commit(before, "Body: "+label)
		case "kit_mast", "kit_motor", "kit_grip_motor", "kit_wheel", "kit_frame":
			if st.def.Kit == nil {
				st.def.Kit = map[Kind]int{KFrame: 8, KWheel: 4, KMotor: 3, KMast: 1}
				st.commit(before, "Kit is now fixed")
			}
		}
		return
	}
	if sel.Kind == "feature" && key == "type" && sel.Index < len(st.def.Features) {
		types := []string{"crater", "dune", "bank", "quicksand"}
		f := st.def.Features[sel.Index]
		idx := 0
		for i, t := range types {
			if t == f.Type {
				idx = i
			}
		}
		f.Type = types[(idx+1)%len(types)]
		if f.Type == "quicksand" {
			if f.Friction == 0 {
				f.Friction = 0.38
			}
			if f.Drag == 0 {
				f.Drag = 2.0
			}
		} else {
			f.Friction, f.Drag = 0, 0
		}
		st.def.Features[sel.Index] = f
		st.commit(before, "Feature type: "+f.Type)
	}
}

func (st *levelEditorState) applyPropText(key, raw string) {
	raw = strings.TrimSpace(raw)
	st.pendingField = ""
	before := cloneDef(st.def)
	commit := func(msg string) {
		if reflect.DeepEqual(before, st.def) {
			st.status = "No change"
			return
		}
		st.commit(before, msg)
	}
	sel := st.primary()
	fail := func(kind string) {
		st.status = "Not a valid " + kind
	}
	parseFloat := func() (float64, bool) {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			fail("number")
			return 0, false
		}
		return v, true
	}
	parseInt := func() (int, bool) {
		v, err := strconv.Atoi(raw)
		if err != nil {
			fail("whole number")
			return 0, false
		}
		return v, true
	}
	if sel.Kind == "" {
		d := &st.def
		changed := true
		switch key {
		case "name":
			d.Name = raw
		case "blurb":
			d.Blurb = raw
		case "credits":
			if v, ok := parseInt(); ok {
				d.Credits = v
			} else {
				changed = false
			}
		case "par":
			if v, ok := parseFloat(); ok {
				d.Par = v
			} else {
				changed = false
			}
		case "length":
			if v, ok := parseFloat(); ok {
				d.Length = v
			} else {
				changed = false
			}
		case "hill":
			if v, ok := parseFloat(); ok {
				d.Hill = v
			} else {
				changed = false
			}
		case "traction":
			if v, ok := parseFloat(); ok {
				d.Traction = v
			} else {
				changed = false
			}
		case "gravity":
			if v, ok := parseFloat(); ok {
				d.Gravity = v
			} else {
				changed = false
			}
		case "seed":
			if v, err := strconv.ParseUint(raw, 10, 64); err == nil {
				d.Seed = v
			} else {
				fail("whole number")
				changed = false
			}
		case "stunts":
			if v, ok := parseInt(); ok {
				d.StuntsRequired = v
			} else {
				changed = false
			}
		case "max_width":
			if v, ok := parseInt(); ok {
				d.MaxWidth = v
			} else {
				changed = false
			}
		case "max_parts":
			if v, ok := parseInt(); ok {
				d.MaxParts = v
			} else {
				changed = false
			}
		case "max_motors":
			if v, ok := parseInt(); ok {
				d.MaxMotor = v
			} else {
				changed = false
			}
		default:
			if strings.HasPrefix(key, "kit_") && d.Kit != nil {
				k := Kind(strings.TrimPrefix(key, "kit_"))
				if v, ok := parseInt(); ok {
					d.Kit[k] = v
				} else {
					changed = false
				}
			} else {
				changed = false
			}
		}
		if changed {
			commit(fmt.Sprintf("Set %s to %s", key, raw))
		}
		return
	}
	switch sel.Kind {
	case "ramp":
		if sel.Index >= len(st.def.Ramps) {
			return
		}
		r := &st.def.Ramps[sel.Index]
		switch key {
		case "at":
			if v, ok := parseFloat(); ok {
				r.At = v
			} else {
				return
			}
		case "rise":
			if v, ok := parseFloat(); ok {
				r.Rise = v
			} else {
				return
			}
		case "run":
			if v, ok := parseFloat(); ok {
				r.Run = v
			} else {
				return
			}
		case "fall":
			if v, ok := parseFloat(); ok {
				r.Fall = v
			} else {
				return
			}
		default:
			return
		}
		commit(fmt.Sprintf("Ramp %d %s: %s", sel.Index+1, key, raw))
	case "feature":
		if sel.Index >= len(st.def.Features) {
			return
		}
		f := &st.def.Features[sel.Index]
		switch key {
		case "at":
			if v, ok := parseFloat(); ok {
				f.At = v
			} else {
				return
			}
		case "width":
			if v, ok := parseFloat(); ok {
				f.Width = v
			} else {
				return
			}
		case "height":
			if v, ok := parseFloat(); ok {
				f.Height = v
			} else {
				return
			}
		case "friction":
			if v, ok := parseFloat(); ok {
				f.Friction = v
			} else {
				return
			}
		case "drag":
			if v, ok := parseFloat(); ok {
				f.Drag = v
			} else {
				return
			}
		default:
			return
		}
		commit(fmt.Sprintf("Feature %d %s: %s", sel.Index+1, key, raw))
	case "gap":
		if sel.Index >= len(st.def.Gaps) {
			return
		}
		g := &st.def.Gaps[sel.Index]
		switch key {
		case "at":
			if v, ok := parseFloat(); ok {
				g.At = v
			} else {
				return
			}
		case "width":
			if v, ok := parseFloat(); ok {
				g.Width = v
			} else {
				return
			}
		default:
			return
		}
		commit(fmt.Sprintf("Gap %d %s: %s", sel.Index+1, key, raw))
	case "sample":
		if sel.Index >= len(st.def.SamplePoints) {
			return
		}
		sp := &st.def.SamplePoints[sel.Index]
		switch key {
		case "at":
			if v, ok := parseFloat(); ok {
				sp.At = v
			} else {
				return
			}
		case "height":
			if v, ok := parseFloat(); ok {
				sp.Height = v
			} else {
				return
			}
		default:
			return
		}
		commit(fmt.Sprintf("Sample %d %s: %s", sel.Index+1, key, raw))
	}
}

// ---- clipboard and object actions ----

func (st *levelEditorState) copySelection() {
	if len(st.selection) == 0 {
		st.status = "Nothing selected to copy"
		return
	}
	var clip []editorClip
	for _, s := range st.selection {
		switch s.Kind {
		case "ramp":
			if s.Index >= 0 && s.Index < len(st.def.Ramps) {
				clip = append(clip, editorClip{Kind: "ramp", Ramp: st.def.Ramps[s.Index]})
			}
		case "feature":
			if s.Index >= 0 && s.Index < len(st.def.Features) {
				clip = append(clip, editorClip{Kind: "feature", Feature: st.def.Features[s.Index]})
			}
		case "gap":
			if s.Index >= 0 && s.Index < len(st.def.Gaps) {
				clip = append(clip, editorClip{Kind: "gap", Gap: st.def.Gaps[s.Index]})
			}
		case "sample":
			if s.Index >= 0 && s.Index < len(st.def.SamplePoints) {
				clip = append(clip, editorClip{Kind: "sample", Sample: st.def.SamplePoints[s.Index]})
			}
		}
	}
	st.clipboard = clip
	st.status = fmt.Sprintf("Copied %d object(s)", len(clip))
}

func (st *levelEditorState) pasteSelection() {
	if len(st.clipboard) == 0 {
		st.status = "Clipboard is empty"
		return
	}
	before := cloneDef(st.def)
	var added []editorSel
	for _, c := range st.clipboard {
		switch c.Kind {
		case "ramp":
			if len(st.def.Ramps) < maxRamps {
				v := c.Ramp
				v.At = math.Max(0.1, math.Min(0.8, v.At+0.05))
				st.def.Ramps = append(st.def.Ramps, v)
				added = append(added, editorSel{"ramp", len(st.def.Ramps) - 1})
			}
		case "feature":
			if len(st.def.Features) < maxFeatures {
				v := c.Feature
				v.At = math.Max(0.1, math.Min(0.9, v.At+0.05))
				st.def.Features = append(st.def.Features, v)
				added = append(added, editorSel{"feature", len(st.def.Features) - 1})
			}
		case "gap":
			if len(st.def.Gaps) < maxGaps {
				v := c.Gap
				v.At = math.Max(0.1, math.Min(0.9, v.At+0.05))
				st.def.Gaps = append(st.def.Gaps, v)
				added = append(added, editorSel{"gap", len(st.def.Gaps) - 1})
			}
		case "sample":
			if len(st.def.SamplePoints) < maxSamples {
				v := c.Sample
				v.At = math.Max(0.1, math.Min(0.9, v.At+0.05))
				st.def.SamplePoints = append(st.def.SamplePoints, v)
				added = append(added, editorSel{"sample", len(st.def.SamplePoints) - 1})
			}
		}
	}
	if len(added) == 0 {
		st.status = "No room to paste"
		return
	}
	st.selection = added
	st.inspectLevel = false
	st.reveal(st.primary())
	st.commit(before, fmt.Sprintf("Pasted %d object(s)", len(added)))
}

func (st *levelEditorState) deleteSelection() {
	if len(st.selection) == 0 {
		st.status = "Nothing selected to delete"
		return
	}
	before := cloneDef(st.def)
	removed := 0
	byKind := map[string]map[int]bool{}
	for _, s := range st.selection {
		if s.Kind == "" {
			continue
		}
		if byKind[s.Kind] == nil {
			byKind[s.Kind] = map[int]bool{}
		}
		byKind[s.Kind][s.Index] = true
	}
	for _, i := range sortedDesc(byKind["gap"]) {
		if i >= 0 && i < len(st.def.Gaps) {
			st.def.Gaps = append(st.def.Gaps[:i], st.def.Gaps[i+1:]...)
			removed++
		}
	}
	for _, i := range sortedDesc(byKind["ramp"]) {
		if i >= 0 && i < len(st.def.Ramps) {
			st.def.Ramps = append(st.def.Ramps[:i], st.def.Ramps[i+1:]...)
			removed++
		}
	}
	for _, i := range sortedDesc(byKind["feature"]) {
		if i >= 0 && i < len(st.def.Features) {
			st.def.Features = append(st.def.Features[:i], st.def.Features[i+1:]...)
			removed++
		}
	}
	for _, i := range sortedDesc(byKind["sample"]) {
		if i >= 0 && i < len(st.def.SamplePoints) {
			st.def.SamplePoints = append(st.def.SamplePoints[:i], st.def.SamplePoints[i+1:]...)
			removed++
		}
	}
	st.selection = nil
	st.inspectLevel = false
	if removed == 0 {
		return
	}
	st.commit(before, fmt.Sprintf("Deleted %d object(s)", removed))
}

func sortedDesc(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for i := range m {
		out = append(out, i)
	}
	slices.Sort(out)
	slices.Reverse(out)
	return out
}

// ---- palette actions ----

func rampFits(def LevelDef, rp Ramp) bool {
	if len(def.Ramps) >= maxRamps {
		return false
	}
	if rp.At < 0.1 || rp.At > 0.8 || rp.Rise < 0.3 || rp.Rise > 6 || rp.Run < 2 || rp.Run > 24 ||
		rp.Fall < 0 || rp.Fall > 10 || rp.Angle() > maxRampAngle || rp.End(def.Length) > def.Length-rampClearEnd {
		return false
	}
	for _, o := range def.Ramps {
		if rp.Foot(def.Length) < o.End(def.Length)+rampGap && o.Foot(def.Length) < rp.End(def.Length)+rampGap {
			return false
		}
	}
	for _, g := range def.Gaps {
		x0, x1 := gapSpan(def, g)
		if rp.Foot(def.Length) < x1+levelCourseMargin && x0-levelCourseMargin < rp.End(def.Length) {
			return false
		}
	}
	return true
}

func gapFits(def LevelDef, g Gap) bool {
	if len(def.Gaps) >= maxGaps {
		return false
	}
	x0, x1 := gapSpan(def, g)
	if x0 < levelCourseMargin || x1 > def.Length-levelCourseMargin {
		return false
	}
	for _, o := range def.Gaps {
		ox0, ox1 := gapSpan(def, o)
		if x0 < ox1 && ox0 < x1 {
			return false
		}
	}
	for _, r := range def.Ramps {
		if r.Foot(def.Length) < x1+levelCourseMargin && x0-levelCourseMargin < r.End(def.Length) {
			return false
		}
	}
	return true
}

func (st *levelEditorState) addRamp() {
	if len(st.def.Ramps) >= maxRamps {
		st.status = "At most 4 ramps per level"
		return
	}
	var rp Ramp
	found := false
	for at := 0.15; at <= 0.8 && !found; at += 0.05 {
		cand := Ramp{At: at, Rise: 1.0, Run: 4, Fall: 3}
		if rampFits(st.def, cand) {
			rp, found = cand, true
			break
		}
	}
	if !found {
		st.status = "No room for another ramp"
		return
	}
	before := cloneDef(st.def)
	st.def.Ramps = append(st.def.Ramps, rp)
	st.selection = []editorSel{{"ramp", len(st.def.Ramps) - 1}}
	st.inspectLevel = false
	st.reveal(st.primary())
	st.commit(before, fmt.Sprintf("Added ramp at %.0f m", rp.Foot(st.def.Length)))
}

func (st *levelEditorState) addGap() {
	if len(st.def.Gaps) >= 6 {
		st.status = "At most 6 gaps per level"
		return
	}
	var gp Gap
	found := false
	for at := 0.15; at <= 0.85 && !found; at += 0.05 {
		cand := Gap{At: at, Width: 2.5}
		if gapFits(st.def, cand) {
			gp, found = cand, true
			break
		}
	}
	if !found {
		st.status = "No room for another gap"
		return
	}
	before := cloneDef(st.def)
	st.def.Gaps = append(st.def.Gaps, gp)
	st.selection = []editorSel{{"gap", len(st.def.Gaps) - 1}}
	st.inspectLevel = false
	st.reveal(st.primary())
	st.commit(before, "Added gap")
}

func (st *levelEditorState) addFeature(kind string) {
	if len(st.def.Features) >= maxFeatures {
		st.status = fmt.Sprintf("At most %d terrain features", maxFeatures)
		return
	}
	if _, known := terrainFeatureProfiles[kind]; !known {
		st.status = "Unknown terrain feature"
		return
	}
	f := TerrainFeature{Type: kind, At: 0.5, Width: 12, Height: 1.0}
	if kind == "quicksand" {
		f.Friction, f.Drag = 0.38, 2.0
	}
	before := cloneDef(st.def)
	st.def.Features = append(st.def.Features, f)
	st.selection = []editorSel{{"feature", len(st.def.Features) - 1}}
	st.inspectLevel = false
	st.reveal(st.primary())
	st.commit(before, "Added "+kind)
}

func (st *levelEditorState) addSample() {
	if len(st.def.SamplePoints) >= maxSamples {
		st.status = fmt.Sprintf("At most %d samples", maxSamples)
		return
	}
	at := 0.5
	for _, cand := range []float64{0.5, 0.4, 0.6, 0.3, 0.7, 0.2, 0.8, 0.1, 0.9} {
		free := true
		for _, s := range st.def.SamplePoints {
			if math.Abs(s.At-cand) < 0.04 {
				free = false
			}
		}
		if free {
			at = cand
			break
		}
	}
	before := cloneDef(st.def)
	st.def.SamplePoints = append(st.def.SamplePoints, SamplePoint{At: at, Height: 1.2})
	st.selection = []editorSel{{"sample", len(st.def.SamplePoints) - 1}}
	st.inspectLevel = false
	st.reveal(st.primary())
	st.commit(before, "Added sample")
}

// ---- load/import ----

func (st *levelEditorState) openDef(d LevelDef) {
	st.def = cloneDef(d)
	st.selection = nil
	st.inspectLevel = false
	st.undo = nil
	st.redo = nil
	st.propScroll = 0
	st.hierScroll = 0
	st.pendingField = ""
	st.importing = false
	st.importErr = ""
}

func (st *levelEditorState) doImport(raw string) {
	st.importErr = ""
	if strings.TrimSpace(raw) == "" {
		st.status = "Import cancelled"
		return
	}
	d, err := ParseLevel([]byte(raw))
	if err != nil {
		st.importErr = err.Error()
		st.status = "Import failed"
		st.showValidate = true
		return
	}
	before := cloneDef(st.def)
	st.def = cloneDef(d)
	st.selection = nil
	st.inspectLevel = false
	st.undo = append(st.undo, before)
	st.redo = nil
	st.openScroll, st.hierScroll, st.propScroll = 0, 0, 0
	st.showOpen, st.showValidate = false, false
	st.status = fmt.Sprintf("Imported %s (#%d)", d.Name, d.ID)
	if st.resetCam != nil {
		st.resetCam()
	}
	st.valid = len(ValidateLevel(st.def)) == 0
	if st.valid {
		if _, err := saveDraft(st.host, st.def); err != nil {
			st.status = "Imported, autosave failed: " + err.Error()
		}
	}
}
