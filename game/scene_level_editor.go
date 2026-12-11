package game

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/signal-k/haphazard-martians/engine"
)

type levelDraft struct {
	ID       int                 `json:"id"`
	Name     string              `json:"name"`
	Biome    string              `json:"biome"`
	Body     string              `json:"body"`
	Length   float64             `json:"length"`
	Seed     uint64              `json:"seed"`
	Hill     float64             `json:"hill"`
	Traction float64             `json:"traction"`
	Credits  int                 `json:"credits"`
	Par      float64             `json:"par"`
	Mix      [NumClasses]float64 `json:"mix"`
	Ramps    []Ramp              `json:"ramps"`
	Features []TerrainFeature    `json:"features"`
	Daily    bool                `json:"daily"`
	Date     string              `json:"date"`
	Title    string              `json:"title"`
}

const levelDraftPrefix = "hm_level_draft_"
const levelDraftIndexKey = "hm_level_drafts"

type levelEditorArg struct {
	Def          LevelDef
	DraftKey     string
	Daily        bool
	Cam          engine.Camera
	SelectedKind string
	Selected     int
}

func levelEditorScene(g *engine.Game, arg any) *engine.Scene {
	def := LevelDefs[0]
	draftKey := ""
	daily := false
	var savedCam engine.Camera
	selectedKind := ""
	selected := -1
	if a, ok := arg.(levelEditorArg); ok {
		def, draftKey, daily, savedCam = a.Def, a.DraftKey, a.Daily, a.Cam
		selectedKind, selected = a.SelectedKind, a.Selected
	}
	ses := NewSessionFor(g.Host, BuildLevel(def))
	ses.Design = StarterDesign()
	ses.Name = "Level preview"
	// This is the exact gameplay scene: same run renderer, camera, rover, HUD,
	// sky, terrain strata, class decoration, samples and goal. Only its update
	// loop is replaced below so the rover remains paused while editing.
	s := runScene(g, ses)
	if savedCam.Zoom > 0 {
		s.Cam.Pos, s.Cam.Zoom = savedCam.Pos, savedCam.Zoom
	} else {
		s.Cam.Zoom *= ScreenW / (ScreenW - 164 - 190)
	}
	reload := func() {
		g.Load(SceneLevelEditor, levelEditorArg{Def: def, DraftKey: draftKey, Daily: daily, Cam: s.Cam, SelectedKind: selectedKind, Selected: selected})
	}
	if o := s.Find("stick"); o != nil {
		o.Active = false
	}
	for _, name := range []string{"btn:Abort", "btn:Photo", "btn:Restart"} {
		if o := s.Find(name); o != nil {
			if b, ok := engine.Get[*Button](o); ok {
				b.Hidden = true
			}
		}
	}
	// Keep campaign templates immutable. First edit creates a local draft copy.
	makeEditable := func() {
		if draftKey != "" {
			return
		}
		def.ID = 900000 + int(time.Now().Unix()%90000)
		draftKey = fmt.Sprintf("%s%d", levelDraftPrefix, def.ID)
	}
	save := func() {
		makeEditable()
		d := levelDraft{ID: def.ID, Name: def.Name, Biome: def.Biome, Body: def.Body, Length: def.Length, Seed: def.Seed, Hill: def.Hill, Traction: def.Traction, Credits: def.Credits, Par: def.Par, Mix: def.Mix, Ramps: def.Ramps, Features: def.Features, Daily: daily, Title: def.Name, Date: Today()}
		raw, _ := json.Marshal(d)
		g.Host.Save(draftKey, raw)
		var ids []int
		_ = json.Unmarshal(g.Host.Load(levelDraftIndexKey), &ids)
		found := false
		for _, id := range ids {
			if id == def.ID {
				found = true
			}
		}
		if !found {
			ids = append(ids, def.ID)
		}
		idx, _ := json.Marshal(ids)
		g.Host.Save(levelDraftIndexKey, idx)
	}
	load := func(d LevelDef, key string, isDaily bool, _ int) {
		g.Load(SceneLevelEditor, levelEditorArg{Def: d, DraftKey: key, Daily: isDaily})
	}
	dragging, pan := false, false
	last := engine.Vec2{}
	status := "Select an item in the hierarchy or click a marker in the game view"
	// The game remains the actual run scene. Editor chrome occupies dedicated
	// dock areas, leaving the centre as a clean gameplay viewport.
	const leftDock, rightDock, topDock = 164.0, 190.0, 48.0
	// Narrow the world camera to the central viewport. Panels below mask the
	// unused portions of the original full-screen render.
	AddDraw(s, 18, func(_ engine.Camera, r engine.Renderer) {
		panel := colTile.Alpha(248)
		r.Rect(0, 0, ScreenW, topDock, colPanel.Alpha(250), true)
		r.Rect(0, topDock, leftDock, ScreenH-topDock, panel, true)
		r.Rect(ScreenW-rightDock, topDock, rightDock, ScreenH-topDock, panel, true)
		r.Rect(leftDock, 0, 1, ScreenH, colNeon.Alpha(130), true)
		r.Rect(ScreenW-rightDock, 0, 1, ScreenH, colNeon.Alpha(130), true)
		r.Rect(0, topDock, ScreenW, 1, colNeon.Alpha(130), true)
		title := def.Name
		if daily {
			title = "DAILY · " + title
		}
		if draftKey == "" {
			title += " · TEMPLATE"
		}
		r.Text("HAPHAZARD MARTIANS  /  SCENE", 12, 8, 9, colNeon, engine.AlignLeft)
		r.Text(clip(title, 24), 12, 23, 13, colInk, engine.AlignLeft)
		// Dock headings and hierarchy tree.
		r.Text("HIERARCHY", 12, 57, 10, colNeon, engine.AlignLeft)
		r.Text("LEVELS", 14, 78, 9, colMuted, engine.AlignLeft)
		for i, d := range LevelDefs {
			y := 92 + float64(i)*16
			if y > 278 {
				break
			}
			c := colMuted
			if d.ID == def.ID {
				c = colChipLt
				r.Rect(4, y-2, leftDock-8, 15, colPanel2, true)
			}
			r.Text(fmt.Sprintf("%02d  %s", i+1, clip(d.Name, 17)), 10, y, 8, c, engine.AlignLeft)
		}
		r.Line(engine.V(8, 284), engine.V(leftDock-8, 284), 1, colMuted.Alpha(100))
		r.Text("GAME OBJECTS", 12, 292, 9, colNeon, engine.AlignLeft)
		rows := []struct {
			k    string
			i    int
			name string
		}{{"terrain", -1, "Terrain"}}
		for i := range def.Ramps {
			rows = append(rows, struct {
				k    string
				i    int
				name string
			}{"ramp", i, fmt.Sprintf("Jump %02d", i+1)})
		}
		for i, f := range def.Features {
			rows = append(rows, struct {
				k    string
				i    int
				name string
			}{"feature", i, fmt.Sprintf("%s %02d", strings.Title(f.Type), i+1)})
		}
		for i, row := range rows {
			y := 309 + float64(i)*17
			if y > 501 {
				break
			}
			c := colMuted
			if row.k == selectedKind && row.i == selected {
				c = colChipLt
				r.Rect(4, y-2, leftDock-8, 16, colPanel2, true)
			}
			r.Text("›  "+clip(row.name, 18), 10, y, 8, c, engine.AlignLeft)
		}
		// Inspector for the selected entity, plus level-wide settings.
		ix := ScreenW - rightDock + 12
		r.Text("INSPECTOR", ix, 57, 10, colNeon, engine.AlignLeft)
		objName := "Level"
		if selectedKind == "terrain" {
			objName = "Terrain"
		}
		if selectedKind == "ramp" && selected >= 0 && selected < len(def.Ramps) {
			objName = fmt.Sprintf("Jump %02d", selected+1)
		}
		if selectedKind == "feature" && selected >= 0 && selected < len(def.Features) {
			objName = fmt.Sprintf("%s %02d", strings.Title(def.Features[selected].Type), selected+1)
		}
		r.Text(objName, ix, 80, 14, colInk, engine.AlignLeft)
		r.Line(engine.V(ix, 98), engine.V(ScreenW-10, 98), 1, colMuted.Alpha(110))
		r.Text("WORLD", ix, 113, 8, colMuted, engine.AlignLeft)
		r.Text(BodyOf(def).Name, ix, 129, 10, colInk, engine.AlignLeft)
		r.Text("TERRAIN", ix, 151, 8, colMuted, engine.AlignLeft)
		r.Text(clip(def.Biome, 20), ix, 167, 10, colInk, engine.AlignLeft)
		r.Text("LENGTH", ix, 189, 8, colMuted, engine.AlignLeft)
		r.Text(fmt.Sprintf("%.0f m", def.Length), ix, 205, 10, colInk, engine.AlignLeft)
		r.Text("−   +", ScreenW-20, 205, 9, colChipLt, engine.AlignRight)
		r.Text("SEED", ix, 227, 8, colMuted, engine.AlignLeft)
		r.Text(fmt.Sprint(def.Seed), ix, 243, 10, colInk, engine.AlignLeft)
		r.Text("−   +", ScreenW-20, 243, 9, colChipLt, engine.AlignRight)
		if selectedKind == "terrain" {
			r.Text("TakeOn generated", ix, 274, 8, colChipLt, engine.AlignLeft)
			r.Text("terrain profile", ix, 288, 8, colMuted, engine.AlignLeft)
		} else if selectedKind == "ramp" && selected >= 0 && selected < len(def.Ramps) {
			v := def.Ramps[selected]
			r.Text(fmt.Sprintf("Position  %.1f m", v.At*def.Length), ix, 274, 8, colInk, engine.AlignLeft)
			r.Text(fmt.Sprintf("Rise  %.1f m", v.Rise), ix, 291, 8, colInk, engine.AlignLeft)
			r.Text(fmt.Sprintf("Run  %.1f m", v.Run), ix, 308, 8, colInk, engine.AlignLeft)
			r.Text("−  +", ScreenW-20, 291, 8, colChipLt, engine.AlignRight)
			r.Text("−  +", ScreenW-20, 308, 8, colChipLt, engine.AlignRight)
		} else if selectedKind == "feature" && selected >= 0 && selected < len(def.Features) {
			v := def.Features[selected]
			r.Text(fmt.Sprintf("Position  %.1f m", v.At*def.Length), ix, 274, 8, colInk, engine.AlignLeft)
			r.Text(fmt.Sprintf("Width  %.1f m", v.Width), ix, 291, 8, colInk, engine.AlignLeft)
			r.Text(fmt.Sprintf("Height  %.1f m", v.Height), ix, 308, 8, colInk, engine.AlignLeft)
		}
		r.Line(engine.V(ix, 330), engine.V(ScreenW-10, 330), 1, colMuted.Alpha(110))
		r.Text("EDITOR", ix, 347, 9, colNeon, engine.AlignLeft)
		r.Text("Drag markers in viewport", ix, 366, 8, colMuted, engine.AlignLeft)
		r.Text("Click object row to inspect", ix, 382, 8, colMuted, engine.AlignLeft)
		r.Text(clip(status, 24), ix, 410, 8, colChipLt, engine.AlignLeft)
		// Tool buttons are docked across the top, independent of the game view.
		r.Rect(174, 8, 72, 31, colTile, true)
		r.Rect(174, 8, 72, 31, colInk, false)
		r.Text("‹ LEVELS", 210, 17, 8, colInk, engine.AlignCenter)
		labels := []string{"New", "Daily", "+ Jump", "+ Terrain", "Delete", "Save", "Play", "World", "Biome"}
		x := 260.0
		for i, label := range labels {
			widths := []float64{48, 52, 58, 66, 52, 48, 48, 54, 52}
			w := widths[i]
			r.Rect(x, 8, w, 31, colTile, true)
			r.Rect(x, 8, w, 31, colInk, false)
			r.Text(label, x+w/2, 17, 8, colInk, engine.AlignCenter)
			x += w + 5
		}
		r.Text("LEVEL  ·  "+clip(def.Name, 20), leftDock+12, ScreenH-23, 9, colInk, engine.AlignLeft)
		r.Text("VIEWPORT", leftDock+12, topDock+8, 7, colNeon.Alpha(180), engine.AlignLeft)
		for i, rp := range def.Ramps {
			x := rp.Foot(def.Length)
			p := s.Cam.ToScreen(engine.V(x, ses.Level.Terrain.HeightAt(x)))
			c := colWarn
			if selectedKind == "ramp" && selected == i {
				c = colChipLt
			}
			r.Circle(p, 9, c, false)
			r.Text(fmt.Sprintf("J%d", i+1), p.X, p.Y-22, 10, c, engine.AlignCenter)
		}
		for i, f := range def.Features {
			x := def.Length * f.At
			p := s.Cam.ToScreen(engine.V(x, ses.Level.Terrain.HeightAt(x)+f.Height))
			c := colMars
			if selectedKind == "feature" && selected == i {
				c = colChipLt
			}
			r.Circle(p, 9, c, false)
			r.Text(strings.ToUpper(f.Type), p.X, p.Y-21, 9, c, engine.AlignCenter)
		}
	})
	act := func(which int) {
		switch which {
		case 0:
			d := LevelDefs[0]
			d.ID = 900000 + int(time.Now().Unix()%90000)
			d.Name = "Untitled level"
			d.Ramps = nil
			d.Features = nil
			load(d, fmt.Sprintf("%s%d", levelDraftPrefix, d.ID), false, -1)
		case 1:
			d := LevelDefs[0]
			d.ID = 900000 + int(time.Now().Unix()%90000)
			d.Name = "Daily mission"
			d.Biome = "ice"
			d.Ramps = nil
			d.Features = nil
			load(d, fmt.Sprintf("%s%d", levelDraftPrefix, d.ID), true, -1)
		case 2:
			makeEditable()
			if len(def.Ramps) < maxRamps {
				at := math.Max(.1, math.Min(.75, (s.Cam.Pos.X+4)/def.Length))
				def.Ramps = append(def.Ramps, Ramp{At: at, Rise: 1.5, Run: 6})
				selectedKind, selected = "ramp", len(def.Ramps)-1
				status = "Jump added · drag its ring to position it"
				reload()
			}
		case 3:
			makeEditable()
			at := math.Max(.1, math.Min(.9, s.Cam.Pos.X/def.Length))
			def.Features = append(def.Features, TerrainFeature{Type: "dune", At: at, Width: 12, Height: 1.2})
			selectedKind, selected = "feature", len(def.Features)-1
			status = "Terrain feature added · drag its ring to position it"
			reload()
		case 4:
			if selectedKind == "ramp" && selected >= 0 && selected < len(def.Ramps) {
				def.Ramps = append(def.Ramps[:selected], def.Ramps[selected+1:]...)
				selected = -1
				selectedKind = ""
				makeEditable()
				reload()
			} else if selectedKind == "feature" && selected >= 0 && selected < len(def.Features) {
				def.Features = append(def.Features[:selected], def.Features[selected+1:]...)
				selected = -1
				selectedKind = ""
				makeEditable()
				reload()
			}
		case 5:
			save()
			status = "Draft saved in this browser"
		case 6:
			ses2 := NewSessionFor(g.Host, BuildLevel(def))
			ses2.Design = StarterDesign()
			g.Load(SceneRun, ses2)
		case 7:
			makeEditable()
			ids := []string{"mars", "phobos", "deimos", "moon"}
			for i, v := range ids {
				if v == def.Body {
					def.Body = ids[(i+1)%len(ids)]
					break
				}
			}
			reload()
		case 8:
			makeEditable()
			for i, v := range Biomes {
				if v == def.Biome {
					def.Biome = Biomes[(i+1)%len(Biomes)]
					break
				}
			}
			reload()
		}
	}
	// Freeze physics, but keep object-component updates for visible HUD widgets.
	s.OnUpdate = func(float64) {
		in := g.In
		p := in.Pointer
		if in.Pressed {
			p = in.Pointer
			if p.X >= 174 && p.X <= 246 && p.Y < topDock {
				g.Load(SceneMap, nil)
				return
			}
			if p.Y < topDock {
				bounds := [][2]float64{{260, 48}, {313, 52}, {370, 58}, {433, 66}, {504, 52}, {561, 48}, {614, 48}, {667, 54}, {726, 52}}
				for i, b := range bounds {
					if p.X >= b[0] && p.X <= b[0]+b[1] {
						act(i)
						return
					}
				}
			}
			if p.X < leftDock {
				if p.Y >= 92 && p.Y < 92+16*float64(len(LevelDefs)) {
					i := int((p.Y - 92) / 16)
					if i >= 0 && i < len(LevelDefs) {
						load(LevelDefs[i], "", false, i)
					}
					return
				}
				if p.Y >= 309 {
					row := int((p.Y - 309) / 17)
					if row == 0 {
						selectedKind, selected = "terrain", -1
						return
					}
					row--
					if row < len(def.Ramps) {
						selectedKind, selected = "ramp", row
						return
					}
					row -= len(def.Ramps)
					if row >= 0 && row < len(def.Features) {
						selectedKind, selected = "feature", row
						return
					}
				}
				return
			}
			if p.X >= ScreenW-rightDock {
				makeEditable()
				if p.Y >= 121 && p.Y < 140 {
					ids := []string{"mars", "phobos", "deimos", "moon"}
					for i, v := range ids {
						if v == def.Body {
							def.Body = ids[(i+1)%len(ids)]
							break
						}
					}
					reload()
					return
				}
				if p.Y >= 159 && p.Y < 178 {
					for i, v := range Biomes {
						if v == def.Biome {
							def.Biome = Biomes[(i+1)%len(Biomes)]
							break
						}
					}
					reload()
					return
				}
				if p.Y >= 197 && p.Y < 216 {
					if p.X < ScreenW-96 {
						def.Length = math.Max(40, def.Length-10)
					} else {
						def.Length = math.Min(300, def.Length+10)
					}
					reload()
					return
				}
				if p.Y >= 235 && p.Y < 254 {
					if p.X < ScreenW-96 {
						if def.Seed > 0 {
							def.Seed--
						}
					} else {
						def.Seed++
					}
					reload()
					return
				}
				if selectedKind == "ramp" && selected >= 0 && selected < len(def.Ramps) {
					v := def.Ramps[selected]
					if p.Y >= 270 && p.Y < 288 {
						if p.X < ScreenW-96 {
							v.Rise = math.Max(.5, v.Rise-.5)
						} else {
							v.Rise += .5
						}
						def.Ramps[selected] = v
						reload()
						return
					}
					if p.Y >= 287 && p.Y < 307 {
						if p.X < ScreenW-96 {
							v.Run = math.Max(2, v.Run-1)
						} else {
							v.Run += 1
						}
						def.Ramps[selected] = v
						reload()
						return
					}
				}
				return
			}
			best := 18.0
			selectedKind = ""
			selected = -1
			for i, rp := range def.Ramps {
				x := rp.Foot(def.Length)
				q := s.Cam.ToScreen(engine.V(x, ses.Level.Terrain.HeightAt(x)))
				d := math.Hypot(q.X-p.X, q.Y-p.Y)
				if d < best {
					best = d
					selectedKind = "ramp"
					selected = i
				}
			}
			for i, f := range def.Features {
				x := def.Length * f.At
				q := s.Cam.ToScreen(engine.V(x, ses.Level.Terrain.HeightAt(x)+f.Height))
				d := math.Hypot(q.X-p.X, q.Y-p.Y)
				if d < best {
					best = d
					selectedKind = "feature"
					selected = i
				}
			}
			if selected >= 0 {
				dragging = true
				makeEditable()
			} else if p.Y > topDock {
				pan = true
			}
			last = p
		}
		if in.Down && dragging && selected >= 0 {
			w := s.Cam.ToWorld(p)
			at := math.Max(.1, math.Min(.82, w.X/def.Length))
			if selectedKind == "ramp" {
				v := def.Ramps[selected]
				v.At = at
				def.Ramps[selected] = v
			} else if selectedKind == "feature" {
				v := def.Features[selected]
				v.At = at
				def.Features[selected] = v
			}
			status = fmt.Sprintf("%s at %.1f m", selectedKind, w.X)
		} else if in.Down && pan {
			delta := p.Sub(last)
			s.Cam.Pos = s.Cam.Pos.Add(engine.V(-delta.X/s.Cam.Zoom, delta.Y/s.Cam.Zoom))
		}
		last = p
		if in.Released {
			dragging = false
			pan = false
			if selected >= 0 {
				reload()
			}
		}
		if in.Left {
			s.Cam.Pos.X -= .35
		}
		if in.Right {
			s.Cam.Pos.X += .35
		}
		if in.Up {
			s.Cam.Zoom = math.Min(70, s.Cam.Zoom*1.02)
		}
		if in.DownKey {
			s.Cam.Zoom = math.Max(12, s.Cam.Zoom*.98)
		}
	}
	return s
}
