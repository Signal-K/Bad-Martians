package game

import (
	"encoding/json"
	"fmt"
	"math"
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
}

const (
	levelDraftPrefix   = "hm.level_draft_"
	levelDraftIndexKey = "hm.level_drafts"
	editorMaxUndo      = 40
)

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

	showOpen, showValidate bool
	openScroll, hierScroll int
	propScroll             int
	pendingField           string
	importing              bool
	showGrid, showMarkers  bool
	multi, snap            bool

	dragging    bool
	panning     bool
	pressToggle bool
	dragBefore  LevelDef
	dragSel     editorSel
	dragDirty   bool
	last        engine.Vec2

	// The buttons whose labels/states change as the document changes.
	hierRows                       []*Button
	propRows                       []*Button
	openRows                       []*Button
	btnSave                        *Button
	btnExport                      *Button
	btnPlay                        *Button
	btnUndo                        *Button
	btnRedo                        *Button
	btnCopy                        *Button
	btnPaste                       *Button
	btnDelete                      *Button
	btnMulti                       *Button
	btnGrid                        *Button
	btnMarkers                     *Button
	btnSnap                        *Button
	btnOpenUp, btnOpenDown         *Button
	btnCloseOpen, btnCloseValidate *Button

	host     engine.Host
	autosave func()
	commit   func(before LevelDef, msg string)
	undoOne  func()
	redoOne  func()
	resetCam func()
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
	if a, ok := arg.(editorArg); ok && a.Def.ID > 0 {
		st.def = cloneDef(a.Def)
		st.cam = a.Cam
	} else if a, ok := arg.(*editorArg); ok && a != nil && a.Def.ID > 0 {
		st.def = cloneDef(a.Def)
		st.cam = a.Cam
	} else if len(LevelDefs) > 0 {
		st.def = cloneDef(LevelDefs[0])
	}
	st.status = "Select an item to inspect it, or use the palette to add one"
	st.host = g.Host
	s := newScene()

	viewport := engine.Rect{X: 184, Y: 100, W: 536, H: 440}
	resetCamera := func() {
		st.cam.Zoom = math.Max(7, math.Min(24, 520/math.Max(20, st.def.Length)))
		cx := st.def.Length * 0.45
		cy := 2.0
		if st.level != nil {
			cy = st.level.Terrain.HeightAt(cx) + 2
		}
		st.cam.Pos = engine.V(cx+(ScreenW/2-(viewport.X+viewport.W/2))/st.cam.Zoom, cy+((viewport.Y+viewport.H/2)-ScreenH/2)/st.cam.Zoom)
		st.cam.Screen = engine.V(ScreenW, ScreenH)
		s.Cam = st.cam
	}
	// Small-button chrome: the accessible label stays on Button.Label; the
	// visual text shrinks to fit the editor dock instead of clipping.
	drawSmall := func(b *Button, r engine.Renderer, text string) {
		fill, line, ink := colTile.Alpha(235), colInk, colInk
		switch {
		case b.Disabled:
			line, ink = colMuted.Alpha(90), colMuted.Alpha(120)
		case b.Held:
			fill, ink = colInk, colTile
		case b.Primary:
			fill, ink = colNeon, colTile
		}
		r.Rect(b.X, b.Y, b.W, b.H, fill, true)
		r.Rect(b.X, b.Y, b.W, b.H, line, false)
		sz := 12.5
		for sz > 8 && textW(text, sz) > b.W-8 {
			sz -= 0.5
		}
		if textW(text, sz) > b.W-4 {
			text = clip(text, max(1, int((b.W-4)/(sz*0.6))))
		}
		r.Text(text, b.X+b.W/2, b.Y+b.H/2-sz/2-1, sz, ink, engine.AlignCenter)
	}
	edBtn := func(x, y, w, h float64, label string, fn func()) *Button {
		b := AddButton(s, x, y, w, h, label, fn)
		b.Custom = func(btn *Button, r engine.Renderer) { drawSmall(btn, r, btn.Label) }
		return b
	}

	// Inspector property text with key/value columns for property rows.
	drawPropButton := func(b *Button, r engine.Renderer, prop editorProp) {
		fill, line, ink := colTile.Alpha(235), colInk.Alpha(160), colInk
		if b.Held {
			fill, ink = colInk, colTile
		}
		if st.pendingField == prop.Key {
			line = colNeon
		}
		r.Rect(b.X, b.Y, b.W, b.H, fill, true)
		r.Rect(b.X, b.Y, b.W, b.H, line, false)
		label := prop.Label + ":"
		val := prop.Value
		sz := 11.5
		for sz > 8 && textW(label, sz) > 78 {
			sz -= 0.5
		}
		r.Text(label, b.X+8, b.Y+11, sz, colMuted, engine.AlignLeft)
		vsz := 12.5
		for vsz > 8 && textW(val, vsz) > b.W-92 {
			vsz -= 0.5
		}
		if textW(val, vsz) > b.W-86 {
			val = clip(val, max(1, int((b.W-86)/(vsz*0.6))))
		}
		r.Text(val, b.X+b.W-8, b.Y+11, vsz, ink, engine.AlignRight)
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
		hier := st.hierarchy()
		maxH := len(hier) - len(st.hierRows)
		st.hierScroll = max(0, min(maxH, st.hierScroll))
		for i, b := range st.hierRows {
			idx := st.hierScroll + i
			if idx >= len(hier) {
				b.Hidden = true
				continue
			}
			row := hier[idx]
			b.Hidden = false
			b.Label = row.Name
			b.Primary = st.isSelected(row.Sel) && row.Sel.Kind != ""
			b.Custom = func(btn *Button, r engine.Renderer) {
				drawSmall(btn, r, btn.Label)
				if st.isSelected(row.Sel) {
					outline(r, btn.X+2, btn.Y+2, btn.W-4, btn.H-4, colChipLt)
				}
			}
			sel := row.Sel
			b.OnClick = func() { st.clickSelect(sel); refresh() }
		}
		props := st.props()
		maxP := len(props) - len(st.propRows)
		st.propScroll = max(0, min(maxP, st.propScroll))
		for i, b := range st.propRows {
			idx := st.propScroll + i
			if idx >= len(props) {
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
		st.btnGrid.Primary = st.showGrid
		st.btnMarkers.Primary = st.showMarkers
		st.btnSnap.Primary = st.snap
		entries := openEntries(g.Host)
		maxO := len(entries) - len(st.openRows)
		st.openScroll = max(0, min(maxO, st.openScroll))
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
		for _, b := range []*Button{st.btnOpenUp, st.btnOpenDown, st.btnCloseOpen, st.btnCloseValidate} {
			b.Hidden = true
		}
		if st.showOpen {
			st.btnOpenUp.Hidden, st.btnOpenDown.Hidden, st.btnCloseOpen.Hidden = false, false, false
		}
		if st.showValidate {
			st.btnCloseValidate.Hidden = false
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

	// ---- top bar buttons ----
	edBtn(8, 6, 54, 40, "Back", func() { g.Load(SceneMap, nil) })
	edBtn(68, 6, 54, 40, "New", func() {
		d := newEditorLevel(nextDraftID(g.Host))
		before := cloneDef(st.def)
		st.def = d
		st.selection = nil
		st.undo = append(st.undo, before)
		st.redo = nil
		st.showOpen, st.showValidate = false, false
		st.status = fmt.Sprintf("New draft %d", d.ID)
		resetCamera()
		refresh()
		st.autosave()
	})
	st.btnSave = edBtn(128, 6, 56, 40, "Save", func() {
		if _, err := saveDraft(g.Host, st.def); err != nil {
			st.status = "Save failed: " + err.Error()
			refresh()
			return
		}
		st.status = fmt.Sprintf("Saved draft %d", st.def.ID)
		refresh()
	})
	edBtn(190, 6, 58, 40, "Open", func() {
		st.showOpen = true
		st.showValidate = false
		st.openScroll = 0
		st.status = "Open a saved draft or a shipped level"
		refresh()
	})
	st.btnExport = edBtn(254, 6, 68, 40, "Export", func() {
		if !st.valid {
			st.showValidate = true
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
	edBtn(328, 6, 68, 40, "Import", func() {
		st.pendingField = ""
		st.importing = true
		st.status = "Paste level JSON in the import box"
		g.Host.Emit("import_level", []byte(`{}`))
		refresh()
	})
	edBtn(402, 6, 78, 40, "Validate", func() {
		st.showValidate = true
		st.showOpen = false
		st.problems = ValidateLevel(st.def)
		st.valid = len(st.problems) == 0
		st.status = "Validation panel"
		refresh()
	})
	st.btnPlay = edBtn(486, 6, 86, 40, "Playtest", func() {
		if !st.valid {
			st.showValidate = true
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
			refresh()
			return
		}
		lvl := BuildLevel(cloneDef(st.def))
		ses := NewSession(lvl)
		ses.Design = d
		ses.Name = "Editor playtest"
		ses.Editor = &editorArg{Def: cloneDef(st.def), Cam: st.cam}
		g.Load(SceneRun, ses)
	})

	// ---- second toolbar row ----
	st.btnUndo = edBtn(184, 52, 58, 40, "Undo", func() { st.undoOne() })
	st.btnRedo = edBtn(248, 52, 58, 40, "Redo", func() { st.redoOne() })
	st.btnMulti = edBtn(312, 52, 60, 40, "Multi", func() {
		st.multi = !st.multi
		st.status = "Multi-select on"
		if !st.multi {
			st.status = "Multi-select off"
		}
		refresh()
	})
	st.btnCopy = edBtn(378, 52, 58, 40, "Copy", func() {
		st.copySelection()
		refresh()
	})
	st.btnPaste = edBtn(442, 52, 58, 40, "Paste", func() {
		st.pasteSelection()
		refresh()
	})
	st.btnDelete = edBtn(506, 52, 64, 40, "Delete", func() {
		st.deleteSelection()
		refresh()
	})
	edBtn(576, 52, 64, 40, "Zoom -", func() {
		st.cam.Zoom = math.Max(5, st.cam.Zoom*0.8)
		s.Cam = st.cam
		st.status = fmt.Sprintf("Zoom %.0f px/m", st.cam.Zoom)
		refresh()
	})
	edBtn(646, 52, 64, 40, "Zoom +", func() {
		st.cam.Zoom = math.Min(70, st.cam.Zoom*1.25)
		s.Cam = st.cam
		st.status = fmt.Sprintf("Zoom %.0f px/m", st.cam.Zoom)
		refresh()
	})
	st.btnGrid = edBtn(716, 52, 58, 40, "Grid", func() {
		st.showGrid = !st.showGrid
		refresh()
	})
	st.btnMarkers = edBtn(780, 52, 70, 40, "Markers", func() {
		st.showMarkers = !st.showMarkers
		refresh()
	})
	st.btnSnap = edBtn(856, 52, 60, 40, "Snap", func() {
		st.snap = !st.snap
		if st.snap {
			st.status = "Snap on: 1 m grid"
		} else {
			st.status = "Snap off"
		}
		refresh()
	})

	// ---- palette and hierarchy buttons ----
	palette := []struct {
		label string
		fn    func()
	}{
		{"+ Ramp", func() { st.addRamp() }},
		{"+ Gap", func() { st.addGap() }},
		{"+ Dune", func() { st.addFeature("dune") }},
		{"+ Crater", func() { st.addFeature("crater") }},
		{"+ Bank", func() { st.addFeature("bank") }},
		{"+ Quicksand", func() { st.addFeature("quicksand") }},
		{"+ Sample", func() { st.addSample() }},
	}
	for i, p := range palette {
		col, row := i%2, i/2
		p := p
		edBtn(8+float64(col)*88, 124+float64(row)*44, 80, 40, p.label, func() {
			p.fn()
			refresh()
		})
	}
	for i := 0; i < 4; i++ {
		b := edBtn(8, 320+float64(i)*40, 168, 40, "Row", nil)
		b.Hidden = true
		st.hierRows = append(st.hierRows, b)
	}
	edBtn(8, 488, 80, 40, "List up", func() {
		st.hierScroll = max(0, st.hierScroll-1)
		refresh()
	})
	edBtn(96, 488, 80, 40, "List down", func() {
		st.hierScroll++
		refresh()
	})

	// ---- inspector scroll buttons ----
	for i := 0; i < 6; i++ {
		b := edBtn(728, 166+float64(i)*40, 224, 40, "Prop", nil)
		b.Hidden = true
		st.propRows = append(st.propRows, b)
	}
	edBtn(728, 412, 108, 40, "Props up", func() {
		st.propScroll = max(0, st.propScroll-1)
		refresh()
	})
	edBtn(844, 412, 108, 40, "Props down", func() {
		st.propScroll++
		refresh()
	})

	// ---- open overlay buttons ----
	for i := 0; i < 7; i++ {
		b := edBtn(200, 136+float64(i)*42, 460, 40, "Open row", nil)
		b.Hidden = true
		st.openRows = append(st.openRows, b)
	}
	st.btnOpenUp = edBtn(192, 478, 150, 40, "Open up", func() {
		st.openScroll = max(0, st.openScroll-1)
		refresh()
	})
	st.btnOpenDown = edBtn(350, 478, 150, 40, "Open down", func() {
		st.openScroll++
		refresh()
	})
	st.btnCloseOpen = edBtn(508, 478, 196, 40, "Close open", func() {
		st.showOpen = false
		refresh()
	})
	st.btnCloseValidate = edBtn(600, 478, 104, 40, "Close validate", func() {
		st.showValidate = false
		refresh()
	})
	st.btnCloseOpen.Hidden = true
	st.btnCloseValidate.Hidden = true
	st.btnCloseValidate.X, st.btnCloseValidate.W = 600, 104
	st.btnCloseValidate.Label = "Close validate"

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
				r.Line(engine.V(q.X, viewport.Y), engine.V(q.X, viewport.Y+viewport.H), 1, colInk.Alpha(26))
			}
		}
		// start and finish markers
		for _, m := range []struct {
			x    float64
			text string
		}{{st.level.StartX, "START"}, {st.level.GoalX, "GOAL"}} {
			h := st.level.Terrain.HeightAt(m.x)
			a := cam.ToScreen(engine.V(m.x, h-2))
			b := cam.ToScreen(engine.V(m.x, h+6))
			r.Line(a, b, 3, colInk.Alpha(180))
			r.Text(m.text, a.X, b.Y-16, 10, colInk.Alpha(210), engine.AlignCenter)
		}
		// gap bands
		for _, g := range st.level.Gaps {
			a := cam.ToScreen(engine.V(g[0], 0))
			b := cam.ToScreen(engine.V(g[1], 0))
			r.Rect(a.X, viewport.Y, math.Max(2, b.X-a.X), viewport.H, colWarn.Alpha(40), true)
			r.Line(engine.V(a.X, viewport.Y), engine.V(a.X, viewport.Y+viewport.H), 2, colWarn.Alpha(180))
			r.Line(engine.V(b.X, viewport.Y), engine.V(b.X, viewport.Y+viewport.H), 2, colWarn.Alpha(180))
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
			col := colChipLt
			switch row.Sel.Kind {
			case "gap":
				col = colWarn
			case "ramp":
				col = colNeon
			case "feature":
				col = colStar
			case "sample":
				col = colChipLt
			}
			if sel {
				r.Circle(q, 16, col.Alpha(60), true)
				r.Circle(q, 16, colNeon, false)
			}
			switch row.Sel.Kind {
			case "ramp":
				r.Poly([]engine.Vec2{q.Add(engine.V(0, -9)), q.Add(engine.V(11, 8)), q.Add(engine.V(-11, 8))}, col)
			case "feature":
				r.Circle(q, 9, col, true)
				r.Circle(q, 9, colInk.Alpha(180), false)
			case "gap":
				r.Rect(q.X-9, q.Y-9, 18, 18, col, true)
				r.Rect(q.X-9, q.Y-9, 18, 18, colInk, false)
			case "sample":
				drawStar(r, q.X, q.Y, 10, col)
			}
		}
	})

	// ---- drawing: dock panels and text ----
	AddDraw(s, 18, func(_ engine.Camera, r engine.Renderer) {
		panel := colTile.Alpha(248)
		r.Rect(0, 0, ScreenW, 100, colPanel.Alpha(252), true)
		r.Rect(0, 100, 184, ScreenH-100, panel, true)
		r.Rect(720, 100, 240, ScreenH-100, panel, true)
		r.Rect(184, 0, 1, ScreenH, colNeon.Alpha(130), true)
		r.Rect(720, 0, 1, ScreenH, colNeon.Alpha(130), true)
		r.Rect(0, 100, ScreenW, 1, colNeon.Alpha(130), true)
		r.Line(engine.V(12, 102), engine.V(948, 102), 1, colNeon.Alpha(100))
		// header identity and live hash
		title := fmt.Sprintf("%s · #%d", st.def.Name, st.def.ID)
		r.Text("HAPHAZARD MARTIANS  /  LEVEL EDITOR", 590, 8, 10, colNeon, engine.AlignLeft)
		r.Text(clip(title, 44), 590, 20, 13, colInk, engine.AlignLeft)
		r.Text(fmt.Sprintf("schema %d · physics %d · hash %s", LevelSchemaVersion, LevelPhysicsVersion, st.hash), 590, 36, 9, colMuted, engine.AlignLeft)
		// palette heading
		r.Text("PALETTE", 10, 108, 11, colNeon, engine.AlignLeft)
		r.Text("HIERARCHY", 10, 304, 11, colNeon, engine.AlignLeft)
		// inspector heading
		r.Text("INSPECTOR", 732, 108, 11, colNeon, engine.AlignLeft)
		obj := "Level"
		if len(st.selection) > 1 {
			obj = fmt.Sprintf("%d objects selected", len(st.selection))
		} else if sel := st.primary(); sel.Kind != "" {
			obj = st.selName(sel)
		}
		r.Text(clip(obj, 30), 732, 124, 15, colInk, engine.AlignLeft)
		if st.valid {
			r.Text("Valid · "+st.hash, 732, 145, 10, colGood, engine.AlignLeft)
		} else {
			r.Text(fmt.Sprintf("%d validation problem(s) · Validate", len(st.problems)), 732, 145, 10, colWarn, engine.AlignLeft)
		}
		if st.importing {
			r.Text("Waiting for level JSON...", 732, 160, 9, colChipLt, engine.AlignLeft)
		}
		// status lines
		lines := wrapText(st.status, 11, 220)
		for i := 0; i < len(lines) && i < 2; i++ {
			r.Text(lines[i], 732, 466+float64(i)*16, 11, colChipLt, engine.AlignLeft)
		}
		// bottom hint for viewport controls
		r.Text("Drag markers (snap 1 m) · drag empty space to pan · arrows pan/zoom", 194, 520, 10, colInk.Alpha(160), engine.AlignLeft)
		if !st.valid {
			r.Rect(190, 106, 528, 24, colWarn.Alpha(35), true)
			r.Text(fmt.Sprintf("%d validation problem(s). Open Validate to inspect them.", len(st.problems)), 200, 111, 11, colWarn, engine.AlignLeft)
		}
	})

	// ---- drawing: validation dialog ----
	AddDraw(s, 19, func(_ engine.Camera, r engine.Renderer) {
		if st.showValidate {
			r.Rect(196, 110, 528, 420, colPanel.Alpha(250), true)
			r.Rect(196, 110, 528, 420, colNeon, false)
			r.Text("VALIDATION", 210, 124, 16, colNeon, engine.AlignLeft)
			r.Text(fmt.Sprintf("Shared validator · schema %d · physics %d", LevelSchemaVersion, LevelPhysicsVersion), 210, 146, 11, colMuted, engine.AlignLeft)
			y := 172.0
			if st.importErr != "" {
				for _, ln := range wrapText("Import: "+st.importErr, 13, 492) {
					r.Text(ln, 210, y, 13, colWarn, engine.AlignLeft)
					y += 18
				}
				y += 6
			}
			if len(st.problems) == 0 && st.importErr == "" {
				r.Text("Valid. No problems found.", 210, y, 14, colGood, engine.AlignLeft)
				y += 22
				r.Text("Level hash "+st.hash, 210, y, 12, colMuted, engine.AlignLeft)
			}
			for _, p := range st.problems {
				for _, ln := range wrapText("• "+p, 13, 492) {
					if y > 460 {
						break
					}
					r.Text(ln, 210, y, 13, colWarn, engine.AlignLeft)
					y += 18
				}
				if y > 460 {
					break
				}
				y += 4
			}
		}
		if st.showOpen {
			r.Rect(188, 104, 524, 430, colPanel.Alpha(252), true)
			r.Rect(188, 104, 524, 430, colNeon, false)
			r.Text("OPEN LEVEL OR SAVED DRAFT", 200, 114, 16, colNeon, engine.AlignLeft)
			entries := openEntries(g.Host)
			r.Text(fmt.Sprintf("%d saved or shipped levels · scroll with Open up/down", len(entries)), 200, 134, 10, colMuted, engine.AlignLeft)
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
		if st.showOpen || st.showValidate {
			st.dragging, st.panning = false, false
			return
		}
		p := in.Pointer
		inView := p.X >= viewport.X && p.X <= viewport.X+viewport.W && p.Y >= viewport.Y && p.Y <= viewport.Y+viewport.H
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
			} else if st.dragging && st.multi && st.pressToggle {
				st.toggleSelection(st.dragSel)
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

func (st *levelEditorState) cleanSelection() {
	var keep []editorSel
	for _, s := range st.selection {
		if st.selExists(s) {
			keep = append(keep, s)
		}
	}
	st.selection = keep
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
		st.status = "Level properties"
		return
	}
	if st.multi {
		st.toggleSelection(s)
	} else {
		st.selection = []editorSel{s}
	}
	st.status = "Selected " + st.selName(s)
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
		if s.Kind != st.dragSel.Kind {
			continue
		}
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
			st.status = fmt.Sprintf("Ramp %d at %.1f m", st.dragSel.Index+1, st.def.Ramps[st.dragSel.Index].Foot(st.def.Length))
		}
	case "feature":
		if st.dragSel.Index < len(st.def.Features) {
			st.status = fmt.Sprintf("Feature at %.1f m", st.def.Features[st.dragSel.Index].At*st.def.Length)
		}
	case "gap":
		if st.dragSel.Index < len(st.def.Gaps) {
			st.status = fmt.Sprintf("Gap at %.1f m", st.def.Gaps[st.dragSel.Index].At*st.def.Length)
		}
	case "sample":
		if st.dragSel.Index < len(st.def.SamplePoints) {
			st.status = fmt.Sprintf("Sample at %.1f m", st.def.SamplePoints[st.dragSel.Index].At*st.def.Length)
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
	payload, _ := json.Marshal(map[string]any{"title": "Level editor · " + p.Label, "value": p.Value, "max": 120})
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
			st.commit(before, fmt.Sprintf("Set %s to %s", key, raw))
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
		st.commit(before, fmt.Sprintf("Ramp %d %s: %s", sel.Index+1, key, raw))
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
		st.commit(before, fmt.Sprintf("Feature %d %s: %s", sel.Index+1, key, raw))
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
		st.commit(before, fmt.Sprintf("Gap %d %s: %s", sel.Index+1, key, raw))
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
		st.commit(before, fmt.Sprintf("Sample %d %s: %s", sel.Index+1, key, raw))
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
	st.commit(before, "Added sample")
}

// ---- load/import ----

func (st *levelEditorState) openDef(d LevelDef) {
	st.def = cloneDef(d)
	st.selection = nil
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
