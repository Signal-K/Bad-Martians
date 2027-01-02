package game

import (
	"reflect"
	"strings"
	"testing"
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
