package game

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/signal-k/haphazard-martians/engine"
)

func TestLevelDocumentRoundTripAndHash(t *testing.T) {
	def := cloneDef(LevelDefs[1])
	raw, err := MarshalLevel(def)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, want := range []string{`"schema_version": 1`, `"physics_version": 1`, `"theme": {`, `"rules": {`, `"world": {`, `"markers": {`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("canonical document missing %s", want)
		}
	}
	back, err := ParseLevel(raw)
	if err != nil {
		t.Fatalf("parse round trip: %v", err)
	}
	if !reflect.DeepEqual(def, back) {
		t.Fatalf("round trip changed level:\n got %+v\nwant %+v", back, def)
	}
	h := LevelHash(def)
	if LevelHash(back) != h {
		t.Fatal("level hash changed on a round trip")
	}
	renamed := cloneDef(def)
	renamed.ID, renamed.Name, renamed.Blurb = 999, "Another name", "Another blurb"
	if LevelHash(renamed) != h {
		t.Fatal("cosmetic changes must not change the gameplay hash")
	}
	edited := cloneDef(def)
	edited.Features = append(edited.Features, TerrainFeature{Type: "dune", At: 0.5, Width: 12, Height: 1})
	if LevelHash(edited) == h {
		t.Fatal("a terrain feature must change the gameplay hash")
	}
	for name, raw := range map[string]string{
		"missing schema":  strings.Replace(string(raw), `"schema_version": 1,`, ``, 1),
		"wrong schema":    strings.Replace(string(raw), `"schema_version": 1`, `"schema_version": 2`, 1),
		"missing physics": strings.Replace(string(raw), `"physics_version": 1,`, ``, 1),
		"wrong physics":   strings.Replace(string(raw), `"physics_version": 1`, `"physics_version": 3`, 1),
	} {
		if _, err := ParseLevel([]byte(raw)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestLevelValidatorCatchesUnusableKit(t *testing.T) {
	def := cloneDef(LevelDefs[0])
	def.Credits = 4
	problems := ValidateLevel(def)
	if len(problems) == 0 || !strings.Contains(strings.Join(problems, "; "), "legal rover") {
		t.Fatalf("tiny budget must be an unusable kit: %v", problems)
	}
	for _, d := range LevelDefs {
		if errs := ValidateLevel(d); len(errs) > 0 {
			t.Errorf("shipped level %d invalid: %v", d.ID, errs)
		}
	}
	for _, m := range append(append([]Mission{}, Missions...), DailyRotations...) {
		if errs := ValidateLevel(m.Level); len(errs) > 0 {
			t.Errorf("shipped mission level %d invalid: %v", m.Level.ID, errs)
		}
	}
}

func TestLevelValidatorAcceptsMinimalAndGripKits(t *testing.T) {
	def := cloneDef(LevelDefs[0])
	def.Kit = map[Kind]int{KFrame: 1, KMotor: 1, KMast: 1}
	def.Credits, def.MaxParts, def.MaxMotor, def.MaxWidth = 7, 0, 0, 0
	if errs := ValidateLevel(def); len(errs) > 0 {
		t.Fatalf("minimal legal kit rejected: %v", errs)
	}
	d, errs := PlaytestDesign(def)
	if len(errs) > 0 {
		t.Fatalf("minimal legal kit has no playtest rover: %v", errs)
	}
	if ev := d.Validate(def.Credits); len(ev) > 0 {
		t.Fatalf("playtest rover over budget: %v", ev)
	}
	if rp := RuleProblems(def, d); len(rp) > 0 {
		t.Fatalf("playtest rover breaks rules: %v", rp)
	}
	def.Kit = map[Kind]int{KGripMotor: 1, KMast: 1}
	def.Credits = 8
	if errs := ValidateLevel(def); len(errs) > 0 {
		t.Fatalf("grip-motor-only kit rejected: %v", errs)
	}
	d, errs = PlaytestDesign(def)
	if len(errs) > 0 || len(d.Cells) == 0 || d.Cells[0].K != KGripMotor {
		t.Fatalf("grip-motor-only playtest rover = %+v, %v", d, errs)
	}
	def.Credits = 7
	if errs := ValidateLevel(def); len(errs) == 0 {
		t.Fatal("grip-motor kit under budget must be rejected")
	}
}

func openEditor(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	h.g.Load(SceneLevelEditor, nil)
	h.frames(3, engine.Input{})
	if h.g.Scene().Name != SceneLevelEditor {
		t.Fatalf("scene = %s", h.g.Scene().Name)
	}
	return h
}

func editorDraft(t *testing.T, h *harness, id int) LevelDef {
	t.Helper()
	raw := h.h.Load(draftKeyFor(id))
	if raw == nil {
		t.Fatalf("no saved draft for level %d", id)
	}
	d, err := ParseLevel(raw)
	if err != nil {
		t.Fatalf("saved draft does not parse as a level file: %v", err)
	}
	if canon, err := MarshalLevel(d); err != nil || string(canon) != string(raw) {
		t.Fatalf("saved draft does not match canonical level file JSON: %v\n%s", err, raw)
	}
	return d
}

func replaceText(h *harness, s string) {
	h.frames(1, engine.Input{Replacing: true, Replace: s})
	h.frames(1, engine.Input{})
}

func lastEvent(h *harness, name string) ([]byte, bool) {
	for i := len(h.h.Events) - 1; i >= 0; i-- {
		if h.h.Events[i].Name == name {
			return h.h.Events[i].Payload, true
		}
	}
	return nil, false
}

func sceneDrawText(h *harness) string {
	rec := engine.NewRecorder()
	h.g.Draw(rec)
	return strings.Join(rec.Strings, "\n")
}

func TestEditorEditSaveReloadPlaytestLoop(t *testing.T) {
	h := openEditor(t)

	// Add a feature with the palette.
	h.clickButton("+ Dune")
	d := editorDraft(t, h, 1)
	if len(d.Features) != 1 || d.Features[0].Type != "dune" {
		t.Fatalf("palette did not add a dune: %+v", d.Features)
	}

	// Select the level row, edit a typed field, then undo and redo it.
	h.clickButton("Level")
	h.clickButton("Prop name")
	replaceText(h, "Dune Test")
	if d = editorDraft(t, h, 1); d.Name != "Dune Test" {
		t.Fatalf("typed name not saved: %q", d.Name)
	}
	h.clickButton("Undo")
	if d = editorDraft(t, h, 1); d.Name != "Gale Warm-up" {
		t.Fatalf("undo name = %q", d.Name)
	}
	h.clickButton("Redo")
	if d = editorDraft(t, h, 1); d.Name != "Dune Test" {
		t.Fatalf("redo name = %q", d.Name)
	}

	// Select the dune row and edit its height.
	h.clickButton("Dune 1 (40 m)")
	h.clickButton("Prop height")
	replaceText(h, "1.5")
	d = editorDraft(t, h, 1)
	if len(d.Features) != 1 || math.Abs(d.Features[0].Height-1.5) > 1e-9 {
		t.Fatalf("typed height = %+v", d.Features)
	}

	// Export is the canonical level document and parses with the shared parser.
	h.clickButton("Export")
	payload, ok := lastEvent(h, "export_level")
	if !ok {
		t.Fatal("Export emitted no export_level event")
	}
	var exp struct {
		Filename string `json:"filename"`
		Body     string `json:"body"`
	}
	if err := json.Unmarshal(payload, &exp); err != nil {
		t.Fatal(err)
	}
	exported, err := ParseLevel([]byte(exp.Body))
	if err != nil {
		t.Fatalf("exported JSON rejected: %v", err)
	}
	if exported.Name != "Dune Test" || len(exported.Features) != 1 || exported.Features[0].Height != 1.5 {
		t.Fatalf("exported doc = %+v", exported)
	}
	if exp.Filename != "level-1.json" {
		t.Fatalf("export filename = %q", exp.Filename)
	}

	// Reload the draft through the visible Open list.
	h.clickButton("New")
	if d = editorDraft(t, h, 1); d.ID != 1 {
		t.Fatal("New overwrote the old draft")
	}
	h.clickButton("Open")
	if !strings.Contains(sceneDrawText(h), "OPEN LEVEL OR SAVED DRAFT") {
		t.Fatal("Open panel did not draw")
	}
	h.clickButton("Open draft 1 Dune Test")
	h.clickButton("Export")
	payload, _ = lastEvent(h, "export_level")
	if err := json.Unmarshal(payload, &exp); err != nil {
		t.Fatal(err)
	}
	reloaded, err := ParseLevel([]byte(exp.Body))
	if err != nil || reloaded.Name != "Dune Test" || len(reloaded.Features) != 1 {
		t.Fatalf("reloaded draft = %+v, %v", reloaded, err)
	}

	// Playtest builds a legal rover from the kit and runs the real drive scene.
	h.clickButton("Playtest")
	h.frames(2, engine.Input{})
	if h.g.Scene().Name != SceneRun {
		t.Fatalf("Playtest scene = %s", h.g.Scene().Name)
	}
	ro := h.g.Scene().Find("rover")
	if ro == nil {
		t.Fatal("Playtest has no rover")
	}
	rover, ok := engine.Get[*Rover](ro)
	if !ok {
		t.Fatal("Playtest rover component missing")
	}
	design := Design{Cells: append([]Cell(nil), rover.Cells...)}
	if errs := design.Validate(exported.Credits); len(errs) > 0 {
		t.Fatalf("Playtest rover does not fit credits: %v", errs)
	}
	if errs := RuleProblems(exported, design); len(errs) > 0 {
		t.Fatalf("Playtest rover breaks level rules: %v", errs)
	}
	// Abort goes straight back to the editor with the document intact.
	h.clickButton("Abort")
	h.frames(2, engine.Input{})
	if h.g.Scene().Name != SceneLevelEditor {
		t.Fatalf("Abort returned to %s", h.g.Scene().Name)
	}
	h.clickButton("Export")
	payload, _ = lastEvent(h, "export_level")
	_ = json.Unmarshal(payload, &exp)
	back, err := ParseLevel([]byte(exp.Body))
	if err != nil || back.Name != "Dune Test" || len(back.Features) != 1 {
		t.Fatalf("editor state lost after playtest: %+v, %v", back, err)
	}
}

func TestEditorValidationPanelAndBlocksBadSaves(t *testing.T) {
	h := openEditor(t)
	h.clickButton("Level")
	h.clickButton("Prop credits")
	replaceText(h, "2")
	if h.button("Save").Disabled != true || h.button("Playtest").Disabled != true {
		t.Fatal("invalid level must disable Save and Playtest")
	}
	h.clickButton("Validate")
	text := sceneDrawText(h)
	if !strings.Contains(text, "credits 2 outside 4..60") {
		t.Fatalf("validation panel does not list the credit problem:\n%s", text)
	}
	if _, ok := lastEvent(h, "export_level"); ok {
		t.Fatal("export should be disabled before an explicit export")
	}
	h.clickButton("Close validate")

	// Undo repairs it, then a gap can be added and dragged out of bounds.
	h.clickButton("Undo")
	if h.button("Save").Disabled {
		t.Fatal("Save should be enabled after undo")
	}
	h.clickButton("+ Gap")
	d := editorDraft(t, h, 1)
	if len(d.Gaps) != 1 {
		t.Fatalf("gap count = %d", len(d.Gaps))
	}
	h.clickButton("Prop at")
	replaceText(h, "0.95")
	h.clickButton("Validate")
	text = sceneDrawText(h)
	if !strings.Contains(text, "gap 1") || !strings.Contains(text, "at 0.95") {
		t.Fatalf("gap bounds problem missing from validation panel:\n%s", text)
	}
	h.clickButton("Close validate")
	h.clickButton("Delete")
	if h.button("Save").Disabled {
		t.Fatal("deleting the bad gap should make the level valid again")
	}
}

func TestEditorCopyPasteMultiDeleteAndDragSnap(t *testing.T) {
	h := openEditor(t)
	h.clickButton("+ Sample")
	d := editorDraft(t, h, 1)
	if len(d.SamplePoints) != 4 {
		t.Fatalf("sample count = %d, want 4", len(d.SamplePoints))
	}
	// A new sample is selected; Copy then Paste adds another shifted copy.
	h.clickButton("Copy")
	h.clickButton("Paste")
	d = editorDraft(t, h, 1)
	if len(d.SamplePoints) != 5 {
		t.Fatalf("after paste sample count = %d, want 5", len(d.SamplePoints))
	}
	// Multi-select two samples and delete both, then undo.
	h.clickButton("Multi")
	h.clickButton("Sample 1 (at 0.30)")
	h.clickButton("Delete")
	d = editorDraft(t, h, 1)
	if len(d.SamplePoints) != 3 {
		t.Fatalf("after multi delete sample count = %d, want 3", len(d.SamplePoints))
	}
	h.clickButton("Undo")
	d = editorDraft(t, h, 1)
	if len(d.SamplePoints) != 5 {
		t.Fatalf("after undo sample count = %d, want 5", len(d.SamplePoints))
	}
	h.clickButton("Multi")

	// Drag the first sample marker to 51.3 m: snap rounds it to 51 m.
	gapSelectedSample := d.SamplePoints[0]
	h.clickButton("Sample 1 (at 0.30)")
	lvl := BuildLevel(d)
	marker := engine.V(d.Length*gapSelectedSample.At, lvl.Terrain.HeightAt(d.Length*gapSelectedSample.At)+gapSelectedSample.Height)
	p0 := h.g.Scene().Cam.ToScreen(marker)
	target := h.g.Scene().Cam.ToScreen(engine.V(51.3, marker.Y))
	h.frames(1, engine.Input{Pointer: p0, Down: true})
	h.frames(1, engine.Input{Pointer: target, Down: true})
	h.frames(1, engine.Input{Pointer: target})
	h.frames(1, engine.Input{})
	d = editorDraft(t, h, 1)
	if len(d.SamplePoints) == 0 {
		t.Fatal("drag deleted the sample")
	}
	// The selected sample is sample 1 by hierarchy; it is still the first one.
	gotX := d.SamplePoints[0].At * d.Length
	if math.Abs(gotX-51) > 1e-6 {
		t.Fatalf("drag snap moved sample 1 to %.2f m, want 51 m", gotX)
	}
}

func TestEditorMultiSelectDragAndClickDeselect(t *testing.T) {
	h := openEditor(t)
	def := cloneDef(LevelDefs[0])
	h.clickButton("Multi")
	h.clickButton("Sample 1 (at 0.30)")
	h.clickButton("Sample 2 (at 0.55)")

	lvl := BuildLevel(def)
	sm := def.SamplePoints[0]
	marker := engine.V(def.Length*sm.At, lvl.Terrain.HeightAt(def.Length*sm.At)+sm.Height)
	p0 := h.g.Scene().Cam.ToScreen(marker)
	target := h.g.Scene().Cam.ToScreen(engine.V(def.Length*sm.At+10.3, marker.Y))
	h.frames(1, engine.Input{Pointer: p0, Down: true})
	h.frames(1, engine.Input{Pointer: target, Down: true})
	h.frames(1, engine.Input{Pointer: target})
	h.frames(1, engine.Input{})
	d := editorDraft(t, h, 1)
	got1 := d.SamplePoints[0].At * d.Length
	got2 := d.SamplePoints[1].At * d.Length
	if math.Abs(got1-34) > 1e-6 || math.Abs(got2-54) > 1e-6 {
		t.Fatalf("multi drag moved samples to %.2f and %.2f m, want 34 and 54 m", got1, got2)
	}

	// Clicking an already selected marker without dragging deselects only it.
	lvl = BuildLevel(d)
	sm = d.SamplePoints[0]
	marker = engine.V(d.Length*sm.At, lvl.Terrain.HeightAt(d.Length*sm.At)+sm.Height)
	p0 = h.g.Scene().Cam.ToScreen(marker)
	h.frames(1, engine.Input{Pointer: p0, Down: true})
	h.frames(1, engine.Input{Pointer: p0})
	h.frames(1, engine.Input{})
	h.clickButton("Delete")
	d = editorDraft(t, h, 1)
	if len(d.SamplePoints) != 2 {
		t.Fatalf("after deselecting sample 1 and deleting, samples = %d, want 2", len(d.SamplePoints))
	}
	if got := d.SamplePoints[0].At * d.Length; math.Abs(got-34) > 1e-6 {
		t.Fatalf("sample 1 should remain at 34 m, got %.2f m", got)
	}
}

func TestEditorImportAndDraftPlaytestDoesNotCount(t *testing.T) {
	h := openEditor(t)
	imported := cloneDef(LevelDefs[2])
	imported.Name = "Imported Test"
	raw, err := MarshalLevel(imported)
	if err != nil {
		t.Fatal(err)
	}
	h.clickButton("Import")
	replaceText(h, string(raw))
	h.clickButton("Export")
	payload, ok := lastEvent(h, "export_level")
	if !ok {
		t.Fatal("no export after import")
	}
	var exp struct {
		Body string `json:"body"`
	}
	_ = json.Unmarshal(payload, &exp)
	got, err := ParseLevel([]byte(exp.Body))
	if err != nil || got.ID != imported.ID || got.Name != "Imported Test" {
		t.Fatalf("imported level = %+v, %v", got, err)
	}

	// A malformed import keeps the current level and opens the validation panel.
	h.clickButton("Import")
	replaceText(h, `{"schema_version": 99}`)
	text := sceneDrawText(h)
	if !strings.Contains(text, "Import:") || !strings.Contains(text, "schema_version") {
		t.Fatalf("import error not shown:\n%s", text)
	}
	h.clickButton("Close validate")

	// Cancelling the import dialog leaves the editor ready for normal edits.
	h.clickButton("Import")
	replaceText(h, "")
	if text := sceneDrawText(h); strings.Contains(text, "Import:") {
		t.Fatalf("cancelled import must not open the validation panel:\n%s", text)
	}
	h.clickButton("Level")
	h.clickButton("Prop name")
	replaceText(h, "After Cancel")
	if d := editorDraft(t, h, imported.ID); d.Name != "After Cancel" {
		t.Fatalf("edit after cancelled import = %+v", d)
	}

	// A draft playtest result must not save progress or emit a leaderboard run.
	def := cloneDef(LevelDefs[0])
	lvl := BuildLevel(def)
	ses := NewSession(lvl)
	ses.Design = StarterDesign()
	ses.Name = "Editor playtest"
	ses.Editor = &editorArg{Def: def}
	before := len(h.h.Events)
	h.g.Load(SceneResult, &ResultArg{
		Session: ses, Outcome: Won, Objectives: StarFinish | StarGoal | StarPar,
		Time: lvl.Par, Samples: len(lvl.Samples), Total: len(lvl.Samples),
		Score: ScoreFor(lvl, true, len(lvl.Samples), lvl.Par),
	})
	h.frames(3, engine.Input{})
	if h.g.Scene().Name != SceneResult {
		t.Fatalf("result scene = %s", h.g.Scene().Name)
	}
	h.frames(120, engine.Input{})
	for _, ev := range h.h.Events[before:] {
		if ev.Name == "run" {
			t.Fatal("editor playtest emitted a leaderboard run event")
		}
	}
	if p := LoadProgress(h.h); p.Levels[def.ID].Stars != 0 {
		t.Fatalf("editor playtest changed progress: %+v", p.Levels[def.ID])
	}
	h.clickButton("Back to editor")
	h.frames(2, engine.Input{})
	if h.g.Scene().Name != SceneLevelEditor {
		t.Fatalf("Back to editor scene = %s", h.g.Scene().Name)
	}
}
