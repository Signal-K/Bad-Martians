package main

import (
	"encoding/json"
	"github.com/Signal-K/takeon-go/authoring"
	"github.com/signal-k/haphazard-martians/game"
	"strings"
	"testing"
)

func TestPreviewAll23Parity(t *testing.T) {
	c, e := newCompiler()
	if e != nil {
		t.Fatal(e)
	}
	for i, l := range c.bundle.Manifest.Levels {
		raw, _ := json.Marshal(l)
		def, e := c.decode(l.ID, c.bundle.BaseRevision, revision(string(raw)), string(raw))
		if e != nil {
			t.Fatal(e)
		}
		old := game.LevelDefs[i]
		if def.ID != old.ID || game.LevelHash(def) != game.LevelHash(old) || game.TerrainHash(game.BuildLevel(def)) != game.TerrainHash(game.BuildLevel(old)) {
			t.Fatalf("level %s differs", l.ID)
		}
	}
}
func TestPreviewEditedAndGuards(t *testing.T) {
	c, e := newCompiler()
	if e != nil {
		t.Fatal(e)
	}
	orig, _ := json.Marshal(c.bundle.Manifest.Levels[0])
	l, _ := authoring.Decode[authoring.Level](orig)
	l.Actions[0].Parameters["length"] = json.RawMessage("72")
	raw, _ := json.Marshal(l)
	s := string(raw)
	def, e := c.decode(l.ID, c.bundle.BaseRevision, revision(s), s)
	if e != nil || def.Length != 72 {
		t.Fatalf("%+v %v", def, e)
	}
	for _, tc := range []struct{ id, base, rev, raw string }{{"hm-02", c.bundle.BaseRevision, revision(s), s}, {l.ID, "other", revision(s), s}, {l.ID, c.bundle.BaseRevision, "wrong", s}, {l.ID, c.bundle.BaseRevision, revision(s + "{}"), s + "{}"}, {l.ID, c.bundle.BaseRevision, revision(strings.Replace(s, "\"id\":", "\"id\":\"hm-01\",\"id\":", 1)), strings.Replace(s, "\"id\":", "\"id\":\"hm-01\",\"id\":", 1)}} {
		if _, e = c.decode(tc.id, tc.base, tc.rev, tc.raw); e == nil {
			t.Fatal("accepted bad input")
		}
	}
	l.Actions = append(l.Actions, authoring.Action{Operation: "award-credit", Parameters: authoring.Params{}})
	raw, _ = json.Marshal(l)
	if _, e = c.decode(l.ID, c.bundle.BaseRevision, revision(string(raw)), string(raw)); e == nil {
		t.Fatal("accepted unknown action")
	}
}
