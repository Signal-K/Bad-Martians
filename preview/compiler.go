package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/Signal-K/takeon-go/authoring"
	"github.com/signal-k/haphazard-martians/game"
)

//go:embed bundle.json
var bundleJSON []byte

type frozenIdentity struct {
	SceneID  string          `json:"sceneId"`
	Metadata json.RawMessage `json:"metadata"`
}
type previewBundle struct {
	BaseRevision string                    `json:"baseRevision"`
	Manifest     authoring.Manifest        `json:"manifest"`
	Registry     authoring.Registry        `json:"registry"`
	Identity     map[string]frozenIdentity `json:"identity"`
}
type compiler struct {
	bundle previewBundle
	digest string
}

func newCompiler() (*compiler, error) {
	b, e := authoring.Decode[previewBundle](bundleJSON)
	if e != nil {
		return nil, e
	}
	if e = authoring.Validate(b.Manifest, b.Registry); e != nil {
		return nil, e
	}
	d, e := authoring.Digest(b.Manifest)
	if e != nil {
		return nil, e
	}
	if len(b.Identity) != 23 || len(b.Manifest.Levels) != 23 {
		return nil, fmt.Errorf("invalid baseline")
	}
	return &compiler{b, d}, nil
}
func revision(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}
func uniqueJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var walk func() error
	walk = func() error {
		t, e := d.Token()
		if e != nil {
			return e
		}
		if delim, ok := t.(json.Delim); ok {
			switch delim {
			case '{':
				seen := map[string]bool{}
				for d.More() {
					k, e := d.Token()
					if e != nil {
						return e
					}
					key, ok := k.(string)
					if !ok || seen[key] {
						return fmt.Errorf("duplicate or invalid key")
					}
					seen[key] = true
					if e = walk(); e != nil {
						return e
					}
				}
			case '[':
				for d.More() {
					if e = walk(); e != nil {
						return e
					}
				}
			default:
				return fmt.Errorf("invalid JSON token")
			}
			_, e = d.Token()
			return e
		}
		return nil
	}
	if e := walk(); e != nil {
		return e
	}
	if _, e := d.Token(); e != io.EOF {
		return fmt.Errorf("trailing JSON data")
	}
	return nil
}
func (c *compiler) decode(id, base, rev, raw string) (game.LevelDef, error) {
	bad := func(m string) (game.LevelDef, error) { return game.LevelDef{}, fmt.Errorf("%s", m) }
	if len(raw) == 0 || len(raw) > 32768 {
		return bad("level JSON exceeds 32 KiB limit")
	}
	if base != c.bundle.BaseRevision {
		return bad("base revision mismatch")
	}
	if rev != revision(raw) {
		return bad("draft revision mismatch")
	}
	if e := uniqueJSON([]byte(raw)); e != nil {
		return bad(e.Error())
	}
	l, e := authoring.Decode[authoring.Level]([]byte(raw))
	if e != nil {
		return bad(e.Error())
	}
	if l.ID != id {
		return bad("selected level ID mismatch")
	}
	m, ok := c.bundle.Identity[id]
	if !ok || m.SceneID != l.SceneID {
		return bad("unknown existing level or scene binding")
	}
	// Generic shared TakeOn contract is the first validator, including registered
	// field/types, fixed module/site/camera/style/scene IDs and bounded actions.
	if _, e = authoring.Candidate(c.bundle.Manifest, authoring.Proposal{SchemaVersion: 1, BaseDigest: c.digest, ReplaceLevels: []authoring.Level{l}}, c.bundle.Registry); e != nil {
		return bad(e.Error())
	}
	return compileNative(l, m)
}

// compileNative is the same inert semantic translation as the checked-in
// Python compiler. Game.ParseLevel is the final authoritative domain validator.
func compileNative(l authoring.Level, m frozenIdentity) (game.LevelDef, error) {
	bad := func(s string) (game.LevelDef, error) { return game.LevelDef{}, fmt.Errorf("%s", s) }
	var d map[string]any
	if e := json.Unmarshal(m.Metadata, &d); e != nil {
		return bad(e.Error())
	}
	rules, ok := d["rules"].(map[string]any)
	if !ok {
		return bad("invalid frozen metadata")
	}
	ranks := map[string]int{"configure-course": 0, "material-mix": 1, "gap": 2, "terrain-feature": 3, "ramp": 4, "sample": 5, "finish-level": 6}
	stage := 0
	var world map[string]any
	mix := map[string]any{}
	var gaps, features, ramps, samples []any
	total := 0.0
	if len(l.Actions) < 5 || len(l.Actions) > 64 {
		return bad("invalid action count")
	}
	for _, a := range l.Actions {
		rank, ok := ranks[a.Operation]
		if !ok || rank < stage || stage == 7 {
			return bad("invalid or out-of-order operation")
		}
		var p map[string]any
		b, e := json.Marshal(a.Parameters)
		if e != nil || json.Unmarshal(b, &p) != nil {
			return bad("invalid parameters")
		}
		switch a.Operation {
		case "configure-course":
			if stage != 0 || world != nil {
				return bad("configure exactly once")
			}
			if p["hasGravity"] != false || p["gravity"] != float64(0) {
				return bad("body gravity is frozen")
			}
			world = map[string]any{"length": p["length"], "generator": map[string]any{"seed": p["seed"], "hill": p["hill"], "traction": p["traction"], "mix": mix}}
			rules["par"] = p["par"]
			stage = 1
			continue
		case "material-mix":
			k := p["material"].(string)
			if _, ok := mix[k]; ok {
				return bad("duplicate mix material")
			}
			mix[k] = p["weight"]
			total += p["weight"].(float64)
		case "gap":
			gaps = append(gaps, p)
		case "terrain-feature":
			hf, hd := p["hasFriction"] == true, p["hasDrag"] == true
			if !hf && p["friction"] != float64(0) || !hd && p["drag"] != float64(0) {
				return bad("inconsistent optional feature fields")
			}
			if p["type"] != "quicksand" && (hf || hd) {
				return bad("friction/drag only for quicksand")
			}
			f := map[string]any{"type": p["type"], "at": p["at"], "width": p["width"], "height": p["height"]}
			if hf {
				f["friction"] = p["friction"]
			}
			if hd {
				f["drag"] = p["drag"]
			}
			features = append(features, f)
		case "ramp":
			has := p["hasFall"] == true
			if !has && p["fall"] != float64(0) {
				return bad("inconsistent fall")
			}
			f := map[string]any{"at": p["at"], "rise": p["rise"], "run": p["run"]}
			if has {
				f["fall"] = p["fall"]
			}
			ramps = append(ramps, f)
		case "sample":
			samples = append(samples, p)
		case "finish-level":
			if stage < 5 {
				return bad("finish after sample objective")
			}
			stage = 7
			continue
		}
		if world == nil {
			return bad("missing course configuration")
		}
		stage = rank
	}
	if world == nil || stage != 7 || total <= 0 || len(samples) < 1 || len(samples) > 8 || len(gaps) > 6 || len(features) > 16 {
		return bad("incomplete or excessive course")
	}
	for k, v := range map[string][]any{"gaps": gaps, "features": features, "ramps": ramps} {
		if len(v) > 0 {
			world[k] = v
		}
	}
	d["world"] = world
	d["markers"] = map[string]any{"samples": samples}
	b, e := json.Marshal(d)
	if e != nil {
		return bad(e.Error())
	}
	native, e := game.ParseLevel(b)
	if e != nil {
		return bad(strings.TrimSpace(e.Error()))
	}
	return native, nil
}
