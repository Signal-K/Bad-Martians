package game

import (
	"testing"

	"github.com/signal-k/haphazard-martians/engine"
)

func stickInRun(t *testing.T) (*harness, *Stick) {
	h := newHarness(t)
	ses := NewSessionFor(h.g.Host, GetLevel(1))
	ses.Design = StarterDesign()
	ses.Tut = nil
	h.g.Load(SceneRun, ses)
	h.frames(2, engine.Input{})
	st, ok := engine.Get[*Stick](h.g.Scene().Find("stick"))
	if !ok {
		t.Fatal("no stick in the drive scene")
	}
	return h, st
}

func touches(ts ...engine.Touch) engine.Input {
	in := engine.Input{Touches: ts, Down: len(ts) > 0}
	if len(ts) > 0 {
		in.Pointer = ts[0].Pos
	}
	return in
}

func TestStickSitsLeft(t *testing.T) {
	_, st := stickInRun(t)
	if st.Home.X > ScreenW/3 {
		t.Fatalf("stick should sit on the left, at x %.0f", st.Home.X)
	}
}

func TestStickFollowsItsOwnFinger(t *testing.T) {
	h, st := stickInRun(t)
	thumb := engine.Touch{ID: 7, Pos: st.Home.Add(engine.V(st.R, 0))}
	h.frames(2, touches(thumb))
	if !st.Held() || st.X < 0.9 {
		t.Fatalf("full right should drive: held %v x %.2f", st.Held(), st.X)
	}
	// a second finger lands elsewhere, listed first: the stick keeps the thumb
	other := engine.Touch{ID: 3, Pos: engine.V(ScreenW-80, 200)}
	h.frames(3, touches(other, thumb))
	if !st.Held() || st.X < 0.9 || st.Home.X > ScreenW/3 {
		t.Fatalf("second finger moved or dropped the stick: held %v x %.2f", st.Held(), st.X)
	}
	// the other finger lifts: still held
	h.frames(2, touches(thumb))
	if !st.Held() {
		t.Fatal("lifting another finger dropped the stick")
	}
	// dragging far past the rim does not move the base
	home := st.Home
	h.frames(2, touches(engine.Touch{ID: 7, Pos: home.Add(engine.V(400, 0))}))
	if st.Home != home || st.X != 1 {
		t.Fatalf("base drifted or knob unclamped: home %v x %.2f", st.Home, st.X)
	}
	// the thumb lifts: released, centred
	h.frames(2, touches(other))
	if st.Held() || st.X != 0 {
		t.Fatalf("lifting the thumb should release: held %v x %.2f", st.Held(), st.X)
	}
	// a finger already down that slides onto the stick does not grab it
	h.frames(2, touches(engine.Touch{ID: 3, Pos: home}))
	if st.Held() {
		t.Fatal("a sliding finger grabbed the stick")
	}
}

func TestKeyboardStickMirrorsExistingDriveAxes(t *testing.T) {
	h, s := stickInRun(t)
	cases := []struct {
		name         string
		input        engine.Input
		wantX, wantY float64
	}{
		{"right", engine.Input{Right: true}, 1, 0},
		{"left", engine.Input{Left: true}, -1, 0},
		{"up", engine.Input{Up: true}, 0, 1},
		{"down", engine.Input{DownKey: true}, 0, -1},
		{"diagonal", engine.Input{Right: true, Up: true}, 1, 1},
		{"opposites keep established precedence", engine.Input{Left: true, Right: true, Up: true, DownKey: true}, -1, -1},
		{"release", engine.Input{}, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h.frames(2, c.input)
			gotX, gotY := s.DriveInput(c.input)
			if gotX != c.wantX || gotY != c.wantY {
				t.Fatalf("effective axes %v,%v want %v,%v", gotX, gotY, c.wantX, c.wantY)
			}
			want := engine.V(c.wantX*s.R, -c.wantY*s.R)
			if l := want.Len(); l > s.R {
				want = want.Mul(s.R / l)
			}
			if s.visualKnob().Sub(want).Len() > 1e-9 {
				t.Fatalf("knob %v want %v", s.visualKnob(), want)
			}
			if s.Held() || s.X != 0 || s.Y != 0 {
				t.Fatal("keyboard mutated touch ownership/state")
			}
		})
	}
}

func TestKeyboardStickMixedTouchReturnsToFinger(t *testing.T) {
	h, s := stickInRun(t)
	finger := engine.Touch{ID: 7, Pos: s.Home.Add(engine.V(s.R*.5, 0))}
	in := touches(finger)
	in.Up = true
	h.frames(2, in)
	if !s.Held() || s.X != .5 || s.Y != 0 {
		t.Fatal("raw touch changed")
	}
	raw := s.knob
	x, y := s.DriveInput(in)
	if x != .5 || y != 1 || s.visualKnob().Y >= 0 {
		t.Fatal("mixed drive and lean not mirrored")
	}
	h.frames(2, touches(finger))
	if s.visualKnob() != raw || !s.Held() {
		t.Fatal("key release did not restore finger")
	}
	h.frames(2, engine.Input{})
	if s.visualKnob() != (engine.Vec2{}) || s.Held() {
		t.Fatal("release did not centre stick")
	}
}
