package game

import (
	"fmt"
	"math"

	"github.com/signal-k/haphazard-martians/engine"
	"github.com/signal-k/haphazard-martians/physics"
)

// Rover bay geometry (screen pixels). The grid stands in the world: one cell is
// one metre, drawn at bCell pixels, and its bottom edge is the mission's real
// ground at the start line, so parts look exactly as they will on the drive.
const (
	bCell    = 52.0
	bGX      = (ScreenW - bCell*GridW) / 2
	bGround  = 360.0 // screen y of the ground under the grid
	bGY      = bGround - bCell*GridH
	bTrayY   = 420.0 // top of the parts tray
	bTileW   = 103.0
	bTileH   = 100.0
	bTileGap = 8.0
	bSwipe   = 40.0
	bGuideX  = 12.0 // the parts guide tile, first in the tray
	bGuideW  = 60.0 // horizontal travel on the tray that counts as a swipe

	// Shapes sidebar: ready-made frame blocks, left of the gantry
	bSideX = 8.0
	bSideW = 124.0
	bSideY = 100.0 // top of the first card
	bCardH = 80.0
	bCardG = 6.0
)

// cardY is the top of shapes card i.
func cardY(i int) float64 { return bSideY + float64(i)*(bCardH+bCardG) }

// skipBox is the tutorial's Skip button, in the top bar.
var skipBox = engine.Rect{X: 560, Y: 10, W: 84, H: 44}

// Every builder offers every part; the eraser stays.
func bayToolsFor(l *Level) []Kind {
	return []Kind{KFrame, KWheel, KMotor, KGripMotor, KMast, ""}
}

// Mission cargo has its own bay slot, outside the build grid and regular tray.
func payloadSlotRect() engine.Rect {
	if engine.Overscan.Y > 128 {
		// Portrait has room above the grid: give cargo a full-width, readable
		// horizontal section rather than shrinking the landscape side card.
		return engine.Rect{X: bGX, Y: -92, W: bCell * GridW, H: 170}
	}
	return engine.Rect{X: 808, Y: 112, W: 136, H: 150}
}

// CanAdd is how many more of part k fit in the budget: the number on its tray
// tile. The mast is 1 until one is placed (placing another moves it).
func CanAdd(d Design, k Kind, budget int) int {
	p, ok := PartOf(k)
	if !ok {
		return 0
	}
	if k == KFlagPayload {
		return GridW * GridH
	}
	if k == KMast {
		for _, c := range d.Cells {
			if c.K == KMast {
				return 0
			}
		}
		if budget-d.Cost() >= p.Cost {
			return 1
		}
		return 0
	}
	return max(0, (budget-d.Cost())/p.Cost)
}

// Pose is how a settled rover sits compared with its blueprint.
type Pose struct {
	Tilt float64 // radians, positive = nose (right side) up
	Bend float64 // RMS metres of shape change after removing the tilt
}

// PoseOf fits the best rotation from the blueprint to the bodies (2D
// Procrustes): the rotation is the tilt, what is left over is bending.
func PoseOf(r *Rover) Pose {
	n := float64(len(r.Bodies))
	if n < 2 {
		return Pose{}
	}
	var dc, pc engine.Vec2
	for i, c := range r.Cells {
		dc = dc.Add(engine.V(float64(c.X), float64(c.Y)))
		pc = pc.Add(r.Bodies[i].Pos)
	}
	dc, pc = dc.Mul(1/n), pc.Mul(1/n)
	var sc, ss float64
	for i, c := range r.Cells {
		d := engine.V(float64(c.X), float64(c.Y)).Sub(dc)
		p := r.Bodies[i].Pos.Sub(pc)
		ss += d.X*p.Y - d.Y*p.X
		sc += d.X*p.X + d.Y*p.Y
	}
	th := math.Atan2(ss, sc)
	var res float64
	for i, c := range r.Cells {
		d := engine.V(float64(c.X), float64(c.Y)).Sub(dc)
		rot := engine.V(d.X*math.Cos(th)-d.Y*math.Sin(th), d.X*math.Sin(th)+d.Y*math.Cos(th))
		e := r.Bodies[i].Pos.Sub(pc).Sub(rot)
		res += e.X*e.X + e.Y*e.Y
	}
	return Pose{Tilt: th, Bend: math.Sqrt(res / n)}
}

// bendLimit is the RMS shape change above which the bay says the frame bends.
const bendLimit = 0.04

// UnbracedSpan detects a long horizontal run with no neighboring row to
// create diagonal links. It is a teaching hint, not a launch restriction.
func UnbracedSpan(d Design) bool {
	for y := 0; y < GridH; y++ {
		for x := 0; x <= GridW-4; x++ {
			unbraced := true
			for dx := 0; dx < 4; dx++ {
				if _, ok := d.At(x+dx, y); !ok {
					unbraced = false
				}
				if _, ok := d.At(x+dx, y-1); ok {
					unbraced = false
				}
				if _, ok := d.At(x+dx, y+1); ok {
					unbraced = false
				}
			}
			if unbraced {
				return true
			}
		}
	}
	return false
}

func buildScene(g *engine.Game, arg any) *engine.Scene {
	ses := arg.(*Session)
	lvl := ses.Level
	s := newScene()
	tool := KWheel
	painting := false
	lastCell := [2]int{-1, -1}
	var errs []string
	clock := 0.0
	placedAt := map[[2]int]float64{} // snap animation start, per cell

	// tray gesture state
	var press engine.Vec2
	trayDown, swiped, dragging := false, false, false
	payloadDown := false
	var dragKind Kind = "-"
	blk, dragBlock := -1, -1   // selected / dragged shapes block, -1 for none
	idea, ideaUntil := -1, 0.0 // block whose idea the status line shows, and until when
	tip, tipUntil := "", 0.0   // what the picked part does, shown in the status line
	guide := false             // the parts guide overlay is open
	var payloadButton *Button
	var bayButtons []*Button // hidden while the guide is open
	tut := ses.Tut
	// All builder trays offer all parts.
	tools := bayToolsFor(lvl)
	tileW := bTileW
	lesson := LessonOf(ses)
	// The shapes sidebar is a crutch for the first two missions and the shape
	// school; after that players build from the parts tray.
	showShapes := lvl.ID <= 2 || lesson != nil
	var skip *engine.Rect // the tutorial's skip button, to keep taps off the grid

	// test drop: live physics on the real start terrain
	testing := false
	var testWorld *physics.World
	var testRover *Rover
	testT := 0.0
	tutStep := -1 // the tutorial step last reported to analytics

	// One camera for the grid, the ground and the test drop: grid column 0,
	// row 0 sits on the terrain at the run's spawn point.
	originX := lvl.StartX + 2
	h0 := lvl.Terrain.HeightAt(originX)
	cam := engine.Camera{Zoom: bCell, Screen: engine.V(ScreenW, ScreenH)}
	cam.Pos = engine.V(originX+(ScreenW/2-(bGX+bCell/2))/bCell, h0+(bGround-ScreenH/2)/bCell)

	cellXY := func(cx, cy int) (float64, float64) { // top-left of a cell
		return bGX + float64(cx)*bCell, bGY + float64(GridH-1-cy)*bCell
	}
	cellAt := func(p engine.Vec2) (int, int, bool) {
		if p.X < bGX || p.Y < bGY || p.X >= bGX+bCell*GridW || p.Y >= bGY+bCell*GridH {
			return 0, 0, false
		}
		return int((p.X - bGX) / bCell), GridH - 1 - int((p.Y-bGY)/bCell), true
	}
	centre := func(cx, cy int) engine.Vec2 {
		x, y := cellXY(cx, cy)
		return engine.V(x+bCell/2, y+bCell/2)
	}
	toolIndex := func(k Kind) int {
		for i, t := range tools {
			if t == k {
				return i
			}
		}
		return 0
	}
	tileX := func(i int) float64 { // right of the guide tile, left of GO
		return bGuideX + bGuideW + bTileGap + float64(i)*(tileW+bTileGap)
	}
	tileAt := func(p engine.Vec2) (Kind, bool) {
		for i, k := range tools {
			x := tileX(i)
			if p.X >= x && p.X <= x+tileW && p.Y >= bTrayY+8 && p.Y <= bTrayY+8+bTileH {
				return k, true
			}
		}
		return "", false
	}
	place := func(cx, cy int, k Kind) {
		before, had := ses.Design.At(cx, cy)
		ses.Design.Set(cx, cy, k)
		if k != "" && (!had || before != k) {
			placedAt[[2]int{cx, cy}] = clock
		}
	}
	cardAt := func(p engine.Vec2) int {
		if !showShapes {
			return -1
		}
		for i := range Blocks {
			if p.X >= bSideX && p.X <= bSideX+bSideW && p.Y >= cardY(i) && p.Y <= cardY(i)+bCardH {
				return i
			}
		}
		return -1
	}
	stamp := func(i, cx, cy int) {
		x, y := Blocks[i].Anchor(cx, cy)
		for _, c := range Blocks[i].Stamp(&ses.Design, x, y) {
			placedAt[c] = clock
		}
	}
	showIdea := func(i int) { idea, ideaUntil, tipUntil = i, clock+5, 0 }
	pick := func(k Kind) { // a part picked from the tray says what it does
		tool, blk = k, -1
		if p, ok := PartOf(k); ok {
			tip, tipUntil, ideaUntil = p.Name+": "+p.Guide[0], clock+6, 0

		} else {
			tip, tipUntil, ideaUntil = "Erase: tap or drag over parts to take them off.", clock+6, 0
		}
	}
	stopTest := func() { testing, testWorld, testRover = false, nil, nil }
	var testBtn, briefing *Button
	daily := ses.DailyDate != ""
	tall := func() bool { return daily && engine.Overscan.Y > 128 }
	startTest := func() {
		if len(ses.Design.Cells) == 0 {
			return
		}
		testWorld = NewWorldFor(lvl.LevelDef)
		testWorld.Terrain = lvl.Terrain
		testRover = SpawnRover(testWorld, ses.Design, originX, h0)
		testing, testT = true, 0
		if tut != nil {
			tut.Tested = true
		}
	}

	// sky and ground: the same art as the drive
	AddDraw(s, 0, func(_ engine.Camera, r engine.Renderer) {
		drawSky(r, 0, BodyOf(lvl.LevelDef))
		drawTerrain(r, cam, lvl.Terrain, BodyOf(lvl.LevelDef))
		drawGantry(r, cam, lvl.Terrain, testing)
		if !testing { // shadows of the parts on the grid
			var pos []engine.Vec2
			var rad []float64
			for _, c := range ses.Design.Cells {
				p, _ := PartOf(c.K)
				pos = append(pos, cam.ToWorld(centre(c.X, c.Y)))
				rad = append(rad, p.Radius)
			}
			drawShadows(r, cam, lvl.Terrain, pos, rad)
		}
	})

	// the grid, the parts, and the test drop
	AddDraw(s, 2, func(_ engine.Camera, r engine.Renderer) {
		if testing {
			drawTestDrop(r, cam, lvl.Terrain, testRover, testT)
			return
		}
		bay := GridW
		for cy := 0; cy < GridH; cy++ { // sockets
			for cx := 0; cx < GridW; cx++ {
				x, y := cellXY(cx, cy)
				if cx >= bay { // outside the lander bay: closed off
					r.Rect(x, y, bCell, bCell, colSpace.Alpha(215), true)
					r.Line(engine.V(x+6, y+bCell-6), engine.V(x+bCell-6, y+6), 2, colWarn.Alpha(70))
					continue
				}
				r.Rect(x+3, y+3, bCell-6, bCell-6, colSpace.Alpha(46), true)
				r.Rect(x+3, y+3, bCell-6, bCell-6, colInk.Alpha(34), false)
				c := centre(cx, cy)
				r.Circle(c, 2.5, colInk.Alpha(70), true)
			}
		}
		if bay < GridW { // the bay wall
			x, _ := cellXY(bay, 0)
			r.Rect(x-2, bGY, 4, bCell*GridH, colWarn.Alpha(200), true)
		}
		// hover: where a part would go, and the beams it would snap to
		hover, hk := [2]int{-1, -1}, tool
		if dragging {
			hk = dragKind
		}
		hb := blk // a block takes the place of the part tool
		if dragBlock >= 0 {
			hb = dragBlock
		} else if dragging {
			hb = -1
		}
		if cx, cy, ok := cellAt(g.In.Pointer); ok && hb >= 0 && (dragBlock >= 0 || !trayDown) {
			x0, y0 := Blocks[hb].Anchor(cx, cy)
			for _, c := range Blocks[hb].Cells {
				x, y := cellXY(x0+c.X, y0+c.Y)
				outline(r, x+1, y+1, bCell-2, bCell-2, colNeon.Alpha(200))
				ctr := centre(x0+c.X, y0+c.Y)
				r.Circle(ctr, bCell*0.36, colInk.Alpha(60), true)
				drawIcon(r, partIcon(c.K), ctr.X, ctr.Y, bCell*0.5, colInk.Alpha(170))
			}
			hk = "-"
		} else if hb >= 0 {
			hk = "-"
		}
		if cx, cy, ok := cellAt(g.In.Pointer); ok && (dragging || !trayDown) && hk != "-" {
			hover = [2]int{cx, cy}
			x, y := cellXY(cx, cy)
			hc := colNeon
			if hk == "" {
				hc = colWarn
			}
			outline(r, x+1, y+1, bCell-2, bCell-2, hc.Alpha(200))
			if hk != "" {
				for _, o := range [][2]int{{1, 0}, {0, 1}, {1, 1}, {-1, 1}, {-1, 0}, {0, -1}, {-1, -1}, {1, -1}} {
					if _, ok := ses.Design.At(cx+o[0], cy+o[1]); ok {
						r.Line(centre(cx, cy), centre(cx+o[0], cy+o[1]), 4, colNeon.Alpha(170))
					}
				}
			}
		}
		if tut != nil && !tut.Done { // where the tutorial wants the next part
			a := uint8(120 + 135*(0.5+0.5*math.Sin(clock*5)))
			for _, c := range tut.hintCells(ses.Design, tut.BuildStep(ses.Design)) {
				x, y := cellXY(c[0], c[1])
				r.Rect(x+3, y+3, bCell-6, bCell-6, colNeon.Alpha(a/3), true)
				outline(r, x+3, y+3, bCell-6, bCell-6, colNeon.Alpha(a))
			}
		}
		for _, c := range ses.Design.Cells { // beams first, parts on top
			for _, o := range [][2]int{{1, 0}, {0, 1}, {1, 1}, {-1, 1}} {
				if _, ok := ses.Design.At(c.X+o[0], c.Y+o[1]); ok {
					drawBeam(r, centre(c.X, c.Y), centre(c.X+o[0], c.Y+o[1]), bCell)
				}
			}
		}
		for _, c := range ses.Design.Cells {
			z := bCell
			if t0, ok := placedAt[[2]int{c.X, c.Y}]; ok {
				if a := (clock - t0) / 0.22; a < 1 { // snap: pop in, then settle
					z *= 1 + 0.28*math.Sin(a*math.Pi)
					r.Circle(centre(c.X, c.Y), bCell*(0.4+0.5*a), colNeon.Alpha(uint8(160*(1-a))), false)
				}
			}
			drawPart(r, c.K, centre(c.X, c.Y), z, 0)
		}
		if hover[0] >= 0 && hk != "" && hk != "-" {
			if _, ok := ses.Design.At(hover[0], hover[1]); !ok { // ghost of the part
				c := centre(hover[0], hover[1])
				r.Circle(c, bCell*0.36, colInk.Alpha(60), true)
				drawIcon(r, partIcon(hk), c.X, c.Y, bCell*0.5, colInk.Alpha(170))
			}
		}
	})

	// Why the last drive failed: the parts to blame are marked on the grid and
	// the change to make sits over it, until the player edits the rover.
	var lastWhy Cause
	var lastCells []Cell
	AddDraw(s, 3, func(_ engine.Camera, r engine.Renderer) {
		lastWhy, lastCells = ses.LastFailure()
		if lastWhy.Empty() || testing || guide {
			return
		}
		p := 0.5 + 0.5*sinf(clock*5)
		for _, c := range lastCells {
			x, y := cellXY(c.X, c.Y)
			outline(r, x+1-2*p, y+1-2*p, bCell-2+4*p, bCell-2+4*p, colWarn.Alpha(uint8(160+90*p)))
		}
	})
	AddDrawAt(s, 3, 0, -1, func(_ engine.Camera, r engine.Renderer) { // hangs under the top bar
		if lastWhy.Empty() || testing || guide || painting || dragging {
			return
		}
		top, font := 70., sizeSmall
		if tall() {
			top, font = 116, 18
		}
		lines := wrapText("Try: "+lastWhy.Fix, font, bCell*GridW-28)
		h := 12 + 20*float64(len(lines))
		r.Rect(bGX, top, bCell*GridW, h, colSpace.Alpha(225), true)
		outline(r, bGX, top, bCell*GridW, h, colWarn.Alpha(170))
		for i, ln := range lines {
			r.Text(ln, bGX+14, top+6+20*float64(i), font, colNeon, engine.AlignLeft)
		}
	})

	// Next mission skips the level trail. Reuse its authored brief in the
	// existing header on a blank campaign bay, without adding a new screen.
	campaignBlankBrief := !daily && lesson == nil && ses.Exp == nil
	campaignBrief := fmt.Sprintf("%s · %.0fm · %d samples · par %.0fs", lvl.Name, lvl.Length, len(lvl.Samples), lvl.Par)
	if lvl.StuntsRequired > 0 {
		campaignBrief = fmt.Sprintf("%s · %d stunts", campaignBrief, lvl.StuntsRequired)
	}
	emptyHint := "Drag a shape or a part onto the grid."
	if !showShapes {
		emptyHint = "Pick a part, then tap the grid."
	}
	// chrome: the top bar hangs from the top edge, the tray and course map sit on
	// the bottom edge and the shapes sidebar hangs under the bar, so the bay in
	// the middle gets whatever height the display has to spare
	AddDrawAt(s, 9, 0, -1, func(_ engine.Camera, r engine.Renderer) {
		height := 64.
		if tall() {
			height = 108
		}
		r.Rect(viewL(), 0, viewR()-viewL(), height, colTile.Alpha(215), true)
		r.Rect(viewL(), height-1, viewR()-viewL(), 2, colInk.Alpha(60), true)
		title := fmt.Sprintf("Rover bay · Mission %d", lvl.ID)
		if lesson != nil {
			title = fmt.Sprintf("Shape school %d/%d · %s", ses.Lesson, len(Lessons), lesson.Title)
		}
		left := 92.
		if daily {
			left = 258
			title = lvl.Name
		}
		if tall() {
			left = 330
		}
		if tall() {
			title = clip(title, 23)
		}
		r.Text(title, left, 8, 22, colInk, engine.AlignLeft)
		status := func(msg string, size float64, c engine.Color) {
			if tall() {
				font := 20.
				for font > 14 && len(wrapText(msg, font, 440)) > 3 {
					font--
				}
				for i, line := range wrapText(msg, font, 440) {
					r.Text(line, left, 40+float64(i)*22, font, c, engine.AlignLeft)
				}
				return
			}
			if daily {
				size = min(size, 548/(0.6*float64(max(1, len([]rune(msg))))))
			}
			r.Text(msg, left, 38, size, c, engine.AlignLeft)
		}
		switch {
		case testing:
			msg, col := testVerdict(testRover, lvl.Terrain, testT)
			status(msg, sizeSmall+1, col)
		case tut != nil && !tut.Done: // the tutorial speaks in the status line
			msg := tutBuildText[tut.BuildStep(ses.Design)]
			if tut.BuildStep(ses.Design) >= tutTest && len(errs) > 0 {
				msg = "Almost: " + errs[0] + "."
			}
			status(msg, sizeSmall+1, colNeon)
		case clock < tipUntil:
			status(tip, sizeSmall, colChipLt)
		case idea >= 0 && clock < ideaUntil:
			status(Blocks[idea].Idea, sizeSmall, colChipLt)
		case !lastWhy.Empty():
			status(lastWhy.What, sizeSmall, colWarn)
		case len(ses.Design.Cells) == 0:
			msg := emptyHint
			if campaignBlankBrief {
				msg = campaignBrief
				if withHint := msg + " · Tap part, then grid"; textW(withHint, sizeSmall) < testBtn.X-left-14 {
					msg = withHint
				}
			}
			status(msg, sizeSmall, colChipLt)
		case len(errs) > 0:
			status(errs[0], sizeSmall, colWarn)
		case lesson != nil: // the lesson's one instruction stays up while fixing
			status(lesson.Teach, sizeSmall+1, colNeon)
		case UnbracedSpan(ses.Design):
			status("Long frame may bend. Add a row to make triangles, then test.", sizeSmall, colWarn)
		default:
			status("Ready. Test to see how it sits, or GO to drive.", sizeSmall, colGood)
		}
		r.Text("Unlimited parts", testBtn.X-18, 8, sizeSmall, colGood, engine.AlignRight)
		// shapes sidebar backing
		if showShapes {
			sideB := cardY(len(Blocks)) + 2 // stop above the course map's label
			r.Rect(viewL(), 64, bSideX+bSideW+8-viewL(), sideB-64, colTile.Alpha(205), true)
			r.Rect(bSideX+bSideW+7, 64, 2, sideB-64, colInk.Alpha(60), true)
			r.Text("Shapes", bSideX+bSideW/2, 74, sizeSmall+1, colNeon, engine.AlignCenter)
		}
	})
	AddDrawAt(s, 9, 0, 1, func(_ engine.Camera, r engine.Renderer) {
		// terrain map: the whole course, coloured by the player's own review
		const sx, sy, sw, sh = bGX, 376.0, bCell * GridW, 34.0
		r.Rect(sx-8, sy-6, sw+16, sh+12, colTile.Alpha(200), true)
		outline(r, sx-8, sy-6, sw+16, sh+12, colInk.Alpha(120))
		x0, x1 := lvl.Terrain.X0, lvl.Terrain.X0+lvl.Terrain.DX*float64(lvl.Terrain.Len()-1)
		lo, hi := math.Inf(1), math.Inf(-1)
		for i, h := range lvl.Terrain.H {
			if lvl.InGap(lvl.Terrain.X0 + float64(i)*lvl.Terrain.DX) {
				continue // crevasse floors would flatten the rest of the map
			}
			lo, hi = math.Min(lo, h), math.Max(hi, h)
		}
		hh := math.Max(hi-lo, 2)
		pt := func(x, h float64) engine.Vec2 {
			h = math.Max(h, lo-hh*0.25)
			return engine.V(sx+(x-x0)/(x1-x0)*sw, sy+sh-3-(h-lo)/hh*(sh-12))
		}
		for i, seg := range lvl.Segments {
			col := colStarOff
			if c, ok := ses.Labels[i]; ok {
				col = Classes[c].Color
			}
			poly := []engine.Vec2{engine.V(pt(seg.X0, 0).X, sy+sh)}
			for x := seg.X0; x <= seg.X1; x++ {
				poly = append(poly, pt(x, lvl.Terrain.HeightAt(x)))
			}
			poly = append(poly, pt(seg.X1, lvl.Terrain.HeightAt(seg.X1)), engine.V(pt(seg.X1, 0).X, sy+sh))
			r.Poly(poly, col)
		}
		for _, sm := range lvl.Samples {
			drawStar(r, pt(sm.X, 0).X, sy+6, 5, colStar)
		}
		// the bay's own stretch of ground, then the finish
		bx0, bx1 := pt(originX, 0).X, pt(originX+GridW, 0).X
		r.Rect(bx0, sy, math.Max(3, bx1-bx0), sh, colNeon.Alpha(70), true)
		gx := pt(lvl.GoalX, 0).X
		r.Line(engine.V(gx, sy), engine.V(gx, sy+sh), 2, colInk)

		// tray backing
		r.Rect(viewL(), bTrayY, viewR()-viewL(), ScreenH-bTrayY, colTile.Alpha(225), true)
		r.Rect(viewL(), bTrayY, viewR()-viewL(), 2, colInk.Alpha(60), true)
	})
	AddDraw(s, 9, func(_ engine.Camera, r engine.Renderer) {
		// a block being dragged from the sidebar follows the pointer
		if dragBlock >= 0 && dragging {
			drawBlockMini(r, Blocks[dragBlock], g.In.Pointer, bCell*0.6)
		}
		// a part being dragged from the tray follows the pointer
		if dragging && dragKind != "-" {
			p := g.In.Pointer
			if dragKind == "" {
				drawIcon(r, IconErase, p.X, p.Y, 34, colWarn)
			} else {
				drawPart(r, dragKind, p, bCell, 0)
			}
		}
	})

	// parts tray: one tile per part, with what it looks like on the rover,
	// its cost and how many more you can add
	for i, k := range tools {
		k := k
		name := "Erase"
		if k != "" {
			p, _ := PartOf(k)
			name = p.Name
		}
		b := AddButton(s, tileX(i), bTrayY+8, tileW, bTileH, name, func() {
			if !swiped {
				pick(k)
				stopTest()
			}
		}).Pin(0, 1)
		bayButtons = append(bayButtons, b)
		b.Custom = func(b *Button, r engine.Renderer) {
			sel := tool == k && blk < 0
			fill, line := colPanel, colInk.Alpha(150)
			if sel {
				fill, line = colPanel2, colNeon
			}
			if b.Held {
				fill = colInk.Alpha(40)
			}
			r.Rect(b.X, b.Y, b.W, b.H, fill, true)
			outline(r, b.X, b.Y, b.W, b.H, line)
			if sel {
				outline(r, b.X-3, b.Y-3, b.W+6, b.H+6, colNeon.Alpha(110))
			}
			cx := b.X + b.W/2
			label, does := "Erase", "Takes parts off"
			if k == "" {
				drawIcon(r, IconErase, cx, b.Y+32, 32, colWarn)
			} else {
				p, _ := PartOf(k)
				if k == KMast || k == KFlagPayload { // the tall part heads stands tall: sit it lower and smaller
					drawPart(r, k, engine.V(cx, b.Y+42), 28, 0)
				} else {
					drawPart(r, k, engine.V(cx, b.Y+32), 40, 0)
				}
				label, does = p.Name, p.Does
			}
			ink, sub := colInk, colNeon

			if k == "" {
				sub = colMuted
			}
			r.Text(label, cx, b.Y+56, min(float64(sizeSmall), (tileW-8)/(.6*float64(len([]rune(label))))), ink, engine.AlignCenter)
			r.Text(does, cx, b.Y+76, min(float64(sizeSmall), 94/(.6*float64(len([]rune(does))))), sub, engine.AlignCenter)

		}
	}

	// A mission's payload has its own slot on the right of the grid, never in
	// the ordinary parts tray. Tap to select or drag directly onto a frame.
	if lvl.FlagRequired {
		slot := payloadSlotRect()
		b := AddButton(s, slot.X, slot.Y, slot.W, slot.H, "Flag payload", func() {
			if !swiped {
				pick(KFlagPayload)
				stopTest()
			}
		}).Pin(0, 0)
		payloadButton = b
		bayButtons = append(bayButtons, b)
		b.Custom = func(b *Button, r engine.Renderer) {
			fill, line := colPanel, colMars
			if tool == KFlagPayload && blk < 0 {
				fill, line = colPanel2, colNeon
			}
			if b.Held {
				fill = colInk.Alpha(40)
			}
			r.Rect(b.X, b.Y, b.W, b.H, fill, true)
			outline(r, b.X, b.Y, b.W, b.H, line)
			status, ink := "Required", colWarn
			for _, c := range ses.Design.Cells {
				if c.K == KFlagPayload {
					status, ink = "Mount on frame", colWarn
					if k, ok := ses.Design.At(c.X, c.Y-1); ok && k == KFrame {
						status, ink = "Loaded", colGood
					}
				}
			}
			if engine.Overscan.Y > 128 {
				r.Text("PAYLOAD", b.X+24, b.Y+13, 24, colMars, engine.AlignLeft)
				drawFlagRack(r, engine.V(b.X+86, b.Y+113), 72, true)
				r.Text("Flag", b.X+164, b.Y+58, 34, colInk, engine.AlignLeft)
				r.Text(status, b.X+164, b.Y+109, 27, ink, engine.AlignLeft)
				r.Text("Tap or drag", b.X+b.W-25, b.Y+74, 23, colMuted, engine.AlignRight)
			} else {
				cx := b.X + b.W/2
				r.Text("PAYLOAD", cx, b.Y+9, 14, colMars, engine.AlignCenter)
				drawFlagRack(r, engine.V(cx, b.Y+67), 44, true)
				r.Text("Flag", cx, b.Y+80, 20, colInk, engine.AlignCenter)
				r.Text(status, cx, b.Y+108, 14, ink, engine.AlignCenter)
				r.Text("Tap or drag", cx, b.Y+130, 12, colMuted, engine.AlignCenter)
			}
		}
	}
	// shapes cards: ready-made frame blocks with the idea each one teaches
	for i, bl := range Blocks {
		if !showShapes {
			break
		}
		i, bl := i, bl
		b := AddButton(s, bSideX, cardY(i), bSideW, bCardH, bl.Name, func() {
			if !swiped {
				blk = i // tap: the block becomes the tool, stamped by tapping the grid
				showIdea(i)
				stopTest()
			}
		}).Pin(0, -1)
		bayButtons = append(bayButtons, b)
		b.Custom = func(b *Button, r engine.Renderer) {
			sel := blk == i
			fill, line := colPanel, colInk.Alpha(150)
			if sel {
				fill, line = colPanel2, colNeon
			}
			if b.Held {
				fill = colInk.Alpha(40)
			}
			r.Rect(b.X, b.Y, b.W, b.H, fill, true)
			outline(r, b.X, b.Y, b.W, b.H, line)
			drawBlockMini(r, bl, engine.V(b.X+b.W/2, b.Y+28), 16)
			r.Text(bl.Name, b.X+b.W/2, b.Y+50, sizeSmall, colInk, engine.AlignCenter)

		}
	}

	back := AddButton(s, 16, 10, 60, 44, "Back", func() {
		if ses.DailyDate != "" {
			g.Load(SceneDaily, dailyCalendarDate(ses.DailyDate))
			return
		}
		g.Load(SceneMenu, nil)
	}).Pin(0, -1)
	back.Icon, back.HideLabel = IconBack, true
	if ses.DailyDate != "" {
		briefing = AddButton(s, 88, 10, 154, 44, "Mission briefing", func() {
			if m, ok := DailyMissionFor(ses.DailyDate); ok {
				g.Load(SceneDailyBriefing, dailyBriefingArg{Mission: m, Draft: ses})
			}
		}).Pin(0, -1)
		briefing.Custom = func(b *Button, r engine.Renderer) {
			fill := colTile
			if b.Held {
				fill = colPanel2
			}
			r.Rect(b.X, b.Y, b.W, b.H, fill, true)
			outline(r, b.X, b.Y, b.W, b.H, colInk)
			r.Text("Briefing", b.X+b.W/2, b.Y+b.H/2-11, 20, colInk, engine.AlignCenter)
		}
		bayButtons = append(bayButtons, briefing)
	}
	testBtn = AddButton(s, ScreenW-16-132, 10, 132, 44, "Test", func() {
		if testing {
			stopTest()
		} else {
			startTest()
		}
	}).Pin(0, -1)
	testBtn.Custom = func(b *Button, r engine.Renderer) {
		fill, ink := colTile, colInk
		if testing {
			fill, ink = colChipLt, colTile
		}
		if b.Held {
			fill, ink = colInk, colTile
		}
		r.Rect(b.X, b.Y, b.W, b.H, fill, true)
		outline(r, b.X, b.Y, b.W, b.H, colInk)
		label := "Test drop"
		if testing {
			label = "Back to grid"
		}
		font := sizeSmall + 1.
		if tall() {
			font = 20
			label = "Test"
			if testing {
				label = "Reset"
			}
		}
		r.Text(label, b.X+b.W/2, b.Y+(b.H-font)/2, font, ink, engine.AlignCenter)
	}
	launch := AddButton(s, ScreenW-20-170, bTrayY+22, 170, 72, "GO", func() {
		p := sessionProps(ses)
		for k, v := range designProps(ses.Design) {
			p[k] = v
		}
		Track(g.Host, EvBuildLaunched, p)
		if ses.Lesson > 0 { // lessons drive straight away: the rover is a trainee
			g.Load(SceneRun, ses)
			return
		}
		g.Load(SceneLaunch, ses)
	}).Pin(0, 1)
	launch.Primary, launch.Icon = true, IconRight
	if daily {
		launch.Y, launch.H = bTrayY+8, bTileH
	}
	bayButtons = append(bayButtons, back, testBtn, launch)

	// parts guide: what every part does, side by side
	gb := AddButton(s, bGuideX, bTrayY+8, bGuideW, bTileH, "Parts guide", func() { guide = true; stopTest() }).Pin(0, 1)
	bayButtons = append(bayButtons, gb)
	gb.Custom = func(b *Button, r engine.Renderer) {
		fill, ink := colPanel, colNeon
		if b.Held {
			fill, ink = colNeon, colTile
		}
		r.Rect(b.X, b.Y, b.W, b.H, fill, true)
		outline(r, b.X, b.Y, b.W, b.H, colNeon.Alpha(200))
		r.Circle(engine.V(b.X+b.W/2, b.Y+34), 18, ink, false)
		r.Text("?", b.X+b.W/2, b.Y+21, 24, ink, engine.AlignCenter)
		r.Text("Guide", b.X+b.W/2, b.Y+66, sizeSmall, ink, engine.AlignCenter)
	}
	const gx, gy, gw, gh = 110.0, 70.0, 740.0, 440.0
	AddDraw(s, 40, func(_ engine.Camera, r engine.Renderer) {
		if !guide {
			return
		}
		fillView(r, colSpace.Alpha(190))
		drawPanel(r, gx, gy, gw, gh, "Parts guide")
		r.Text("What each part does", gx+28, gy+24, 22, colInk, engine.AlignLeft)
		row := 0
		for _, p := range Parts {

			y := gy + 56 + float64(row)*76
			row++
			r.Rect(gx+24, y, gw-48, 72, colPanel, true)
			c := engine.V(gx+66, y+36)
			if p.Kind == KMast {
				drawPart(r, p.Kind, engine.V(c.X, c.Y+8), 30, 0)
			} else {
				drawPart(r, p.Kind, c, 44, 0)
			}
			r.Text(p.Name, gx+112, y+5, sizeBody, colInk, engine.AlignLeft)
			r.Text(p.Does, gx+gw-40, y+5, sizeSmall, colNeon, engine.AlignRight)
			r.Text(p.StatLine(), gx+112, y+23, sizeSmall, colChipLt, engine.AlignLeft)
			r.Text(p.Guide[0], gx+112, y+40, sizeSmall, colMuted, engine.AlignLeft)
			r.Text(p.Guide[1], gx+112, y+56, sizeSmall, colMuted, engine.AlignLeft)
		}
	})
	gclose := AddButton(s, gx+gw-176, gy+10, 152, 44, "Got it", func() { guide = false })
	gclose.Primary = true
	gclose.Hidden = true
	s.Objects[len(s.Objects)-1].Layer = 41
	syncGuide := func() { gclose.Hidden = !guide }

	// tutorial: the status line says what to do next; here it only points at it
	if tut != nil {
		sk := skipBox
		skip = &sk
		sb := AddButton(s, sk.X, sk.Y, sk.W, sk.H, "Skip", func() {
			if !tut.Done {
				FinishTutorial(g.Host, tut)
				Track(g.Host, EvTutorialDone, map[string]any{"skipped": true, "step": tutStep + 1})
			}
		}).Pin(0, -1)
		bayButtons = append(bayButtons, sb)
		sb.Custom = func(b *Button, r engine.Renderer) {
			if tut.Done {
				return
			}
			fill := colTile
			if b.Held {
				fill = colInk.Alpha(60)
			}
			r.Rect(b.X, b.Y, b.W, b.H, fill, true)
			outline(r, b.X, b.Y, b.W, b.H, colInk.Alpha(120))
			r.Text("Skip", b.X+b.W/2, b.Y+13, sizeSmall, colMuted, engine.AlignCenter)
		}
		tray := func(k Kind) engine.Rect {
			return engine.Rect{X: tileX(toolIndex(k)), Y: bTrayY + 8, W: tileW, H: bTileH}
		}
		beamCard := 0
		for i, bl := range Blocks {
			if bl.Name == "Beam" {
				beamCard = i
			}
		}
		o := s.Spawn("tutorial")
		o.Layer = 30
		o.Add(DrawFunc(func(_ engine.Camera, r engine.Renderer) {
			if tut.Done || dragging {
				return
			}
			var target engine.Rect
			top, bottom := engine.V(0, -engine.Overscan.Y), engine.V(0, engine.Overscan.Y)
			switch tut.BuildStep(ses.Design) {
			case tutBeam:
				target = moved(engine.Rect{X: bSideX, Y: cardY(beamCard), W: bSideW, H: bCardH}, top)
			case tutWheel:
				target = moved(tray(KWheel), bottom)
			case tutMotor:
				target = moved(tray(KMotor), bottom)
			case tutMast:
				target = moved(tray(KMast), bottom)
			case tutTest:
				target = moved(engine.Rect{X: testBtn.X, Y: testBtn.Y, W: testBtn.W, H: testBtn.H}, top)
			case tutGo:
				target = moved(engine.Rect{X: launch.X, Y: launch.Y, W: launch.W, H: launch.H}, bottom)
			}
			if len(errs) > 0 && tut.BuildStep(ses.Design) >= tutTest {
				target = engine.Rect{}
			}
			drawPointer(r, clock, target)
		}))
	}

	// A single build session owns both orientations. Portrait changes only
	// presentation/hit mapping; placement, launch, tutorial and testing are shared.
	pan := 0
	portraitWas := false
	portraitDown := false
	portraitPress := engine.Vec2{}
	portraitKind := Kind("-")
	portraitBlock := -1
	portraitShapePage := 0
	s.SkipComponents = func() bool { _, ok := workshop(); return ok && !g.Ed.On }
	s.DrawOverride = func(raw engine.Renderer) bool {
		l, ok := workshop()
		if !ok || g.Ed.On {
			return false
		}
		r := l.canvas(raw)
		box, cell := l.shape()
		h := l.payload().Y - (l.top + 62)
		camP := engine.Camera{Screen: engine.V(390, h), Zoom: cell, Pos: engine.V(originX+float64(pan)+3, h0+(box.Y+box.H-(l.top+62)-h/2)/cell)}
		portraitWorld(r, lvl, camP, l.top+62, h, func(wr engine.Renderer) {
			grid := box
			grid.Y -= l.top + 62
			workshopGantry(wr, grid)
			if testing {
				drawTestDrop(wr, camP, lvl.Terrain, testRover, testT)
				return
			}
			at := func(x, y int) engine.Vec2 { p := l.center(x, y, pan); p.Y -= l.top + 62; return p }
			for cy := 0; cy < GridH; cy++ {
				for cx := pan; cx < pan+7; cx++ {
					p := at(cx, cy)
					wr.Rect(p.X-cell/2+2, p.Y-cell/2+2, cell-4, cell-4, colSpace.Alpha(48), true)
					wr.Rect(p.X-cell/2+2, p.Y-cell/2+2, cell-4, cell-4, colInk.Alpha(50), false)
					wr.Circle(p, 1.8, colInk.Alpha(95), true)
				}
			}
			if tut != nil && !tut.Done {
				for _, c := range tut.hintCells(ses.Design, tut.BuildStep(ses.Design)) {
					if c[0] >= pan && c[0] < pan+7 {
						p := at(c[0], c[1])
						// A restrained, high-contrast outline remains readable over the terrain.
						wr.Rect(p.X-cell/2+3, p.Y-cell/2+3, cell-6, cell-6, colNeon.Alpha(72), true)
						for _, edge := range [][2]engine.Vec2{{engine.V(-1, -1), engine.V(1, -1)}, {engine.V(1, -1), engine.V(1, 1)}, {engine.V(1, 1), engine.V(-1, 1)}, {engine.V(-1, 1), engine.V(-1, -1)}} {
							wr.Line(p.Add(edge[0].Mul(cell/2-4)), p.Add(edge[1].Mul(cell/2-4)), 2.4, colNeon.Alpha(230))
						}
					}
				}
			}
			// The drop preview uses precisely the same block anchor as stamp().
			if portraitDown && g.In.Down {
				point := l.point(g.In.Pointer)
				if cx, cy, ok := l.cell(point, pan); ok && point.Sub(portraitPress).Len() > 8 {
					mark := func(x, y int) {
						if x >= pan && x < pan+7 {
							p := at(x, y)
							wr.Rect(p.X-cell/2+3, p.Y-cell/2+3, cell-6, cell-6, colNeon.Alpha(90), true)
							wr.Rect(p.X-cell/2+2, p.Y-cell/2+2, cell-4, cell-4, colNeon, false)
						}
					}
					if portraitBlock >= 0 {
						x, y := Blocks[portraitBlock].Anchor(cx, cy)
						for _, part := range Blocks[portraitBlock].Cells {
							mark(x+part.X, y+part.Y)
						}
					} else if portraitKind != "-" {
						mark(cx, cy)
					}
				}
			}
			for _, c := range ses.Design.Cells {
				if c.X >= pan && c.X < pan+7 {
					for _, o := range [][2]int{{1, 0}, {0, 1}, {1, 1}, {-1, 1}} {
						nx, ny := c.X+o[0], c.Y+o[1]
						if nx >= pan && nx < pan+7 {
							if _, ok := ses.Design.At(nx, ny); ok {
								drawBeam(wr, at(c.X, c.Y), at(nx, ny), cell)
							}
						}
					}
				}
			}
			for _, c := range ses.Design.Cells {
				if c.X >= pan && c.X < pan+7 {
					drawPart(wr, c.K, at(c.X, c.Y), cell, 0)
				}
			}
			for _, c := range lastCells {
				if c.X >= pan && c.X < pan+7 {
					p := at(c.X, c.Y)
					wr.Rect(p.X-cell/2+1, p.Y-cell/2+1, cell-2, cell-2, colWarn, false)
				}
			}
		})
		r.Rect(0, 0, 390, l.top+62, workshopBg, true)
		r.Rect(0, l.payload().Y, 390, l.h-l.payload().Y, workshopBg, true)
		workshopButton(r, l.back(), "", IconBack, false, false)
		title := lvl.Name
		if !daily {
			title = fmt.Sprintf("Mission %d", lvl.ID)
		}
		if lesson != nil {
			title = lesson.Title
		}
		r.Text(workshopTrim(title, 20), l.margin+54, l.top+6, 20, workshopWhite, engine.AlignLeft)
		status := "Rover bay"
		statusCol := workshopMuted
		switch {
		case testing:
			status, statusCol = testVerdict(testRover, lvl.Terrain, testT)
		case tut != nil && !tut.Done:
			status = tutBuildText[tut.BuildStep(ses.Design)]
			if tut.BuildStep(ses.Design) == tutBeam && blk >= 0 && Blocks[blk].Name == "Beam" {
				status = "Beam selected. Tap the highlighted row."
			}
			statusCol = workshopCopper
		case len(errs) > 0 && len(ses.Design.Cells) > 0:
			status = errs[0]
			statusCol = colWarn
		case !lastWhy.Empty():
			status = lastWhy.Fix
			statusCol = colWarn
		case campaignBlankBrief && len(ses.Design.Cells) == 0:
			status = campaignBrief
		}
		statusWidth := 390 - l.margin*2 - 154
		if !daily && (tut == nil || tut.Done) {
			statusWidth = 390 - l.margin*2 - 54
		}
		workshopText(r, status, l.margin+54, l.top+32, statusWidth, 11, statusCol)
		if daily {
			workshopButton(r, l.brief(), "Briefing", IconNone, false, false)
		} else if tut != nil && !tut.Done {
			workshopButton(r, l.brief(), "Skip", IconNone, false, false)
		}
		if !testing {
			n := l.nav()
			workshopPanel(r, n, workshopBg, workshopEdge)
			drawIcon(r, IconLeft, n.X+20, n.Y+22, 18, workshopWhite)
			drawIcon(r, IconRight, n.X+n.W-20, n.Y+22, 18, workshopWhite)
			r.Text(fmt.Sprintf("%d–%d / 12", pan+1, pan+7), n.X+n.W/2, n.Y+12, 13, workshopMuted, engine.AlignCenter)
		}
		workshopGuide(r, l.guide())
		if lvl.FlagRequired {
			workshopCargo(r, l.payload(), ses.Design, tool == KFlagPayload)
		} else if showShapes {
			for i, bl := range Blocks {
				b := l.payload()
				b.W = (b.W - 12) / 3
				b.X += float64(i) * (b.W + 6)
				edge := workshopEdge
				if blk == i || (portraitDown && portraitBlock == i) {
					edge = colNeon
				} else if tut != nil && !tut.Done && tut.BuildStep(ses.Design) == tutBeam && bl.Name == "Beam" {
					edge = colNeon.Alpha(220)
				}
				workshopPanel(r, b, workshopBg, edge)
				drawBlockMini(r, bl, engine.V(b.X+b.W/2, b.Y+24), 13)
				r.Text(bl.Name, b.X+b.W/2, b.Y+46, 11, workshopWhite, engine.AlignCenter)
			}
		} else {
			// Ordinary missions retain a readable brief status in the cargo row.
			r.Text("Unlimited parts", l.margin+4, l.payload().Y+11, 15, workshopWhite, engine.AlignLeft)
			if clock < tipUntil {
				workshopText(r, tip, l.margin+4, l.payload().Y+32, 390-2*l.margin-8, 11, workshopMuted)
			}
		}
		for i, k := range tools {
			workshopTool(r, l.tool(i), k, tool == k && blk < 0)
		}
		workshopButton(r, l.test(), map[bool]string{true: "Reset", false: "Test drop"}[testing], IconRover, false, testBtn.Disabled)
		workshopButton(r, l.goButton(), "GO", IconRight, true, launch.Disabled)
		if portraitDown && portraitBlock >= 0 && g.In.Down && l.point(g.In.Pointer).Sub(portraitPress).Len() > 10 {
			drawBlockMini(r, Blocks[portraitBlock], l.point(g.In.Pointer), cell*.6)
		}
		if portraitDown && portraitKind != "-" && g.In.Down && l.point(g.In.Pointer).Sub(portraitPress).Len() > 10 {
			p := l.point(g.In.Pointer)
			if portraitKind != "" {
				drawPart(r, portraitKind, p, cell, 0)
			}
		}
		if guide {
			r.Rect(0, 0, 390, l.h, workshopBg, true)
			r.Text("Parts guide", l.margin, l.top+10, 21, workshopWhite, engine.AlignLeft)
			workshopButton(r, l.brief(), "Close", IconNone, false, false)
			// A paginated one-part guide prevents text or actions leaving the screen.
			p := Parts[portraitShapePage%len(Parts)]
			drawPart(r, p.Kind, engine.V(195, l.top+170), 90, 0)
			r.Text(p.Name, 195, l.top+250, 22, workshopWhite, engine.AlignCenter)
			workshopText(r, p.Does, l.margin, l.top+290, 390-2*l.margin, 17, workshopCopper)
			workshopText(r, p.StatLine(), l.margin, l.top+335, 390-2*l.margin, 14, workshopMuted)
			for i, g := range p.Guide {
				workshopText(r, g, l.margin, l.top+385+float64(i)*65, 390-2*l.margin, 16, workshopWhite)
			}
			workshopButton(r, l.test(), "Previous", IconNone, false, false)
			workshopButton(r, l.goButton(), "Next", IconNone, true, false)
		}
		return true
	}
	portraitUpdate := func(l workshopLayout) {
		in := g.In
		p := l.point(in.Pointer)
		if guide {
			if in.Pressed {
				portraitPress = p
				portraitDown = true
			}
			if in.Released && portraitDown {
				if hit(l.brief(), p) && hit(l.brief(), portraitPress) {
					guide = false
				}
				if hit(l.test(), p) && hit(l.test(), portraitPress) {
					portraitShapePage = (portraitShapePage + len(Parts) - 1) % len(Parts)
				}
				if hit(l.goButton(), p) && hit(l.goButton(), portraitPress) {
					portraitShapePage = (portraitShapePage + 1) % len(Parts)
				}
				portraitDown = false
			}
			return
		}
		if in.Pressed {
			portraitDown = true
			portraitPress = p
			portraitKind = "-"
			portraitBlock = -1
			painting = false
			lastCell = [2]int{-1, -1}
			for i, k := range tools {
				if hit(l.tool(i), p) {
					portraitKind = k
				}
			}
			if lvl.FlagRequired && hit(l.payload(), p) {
				portraitKind = KFlagPayload
			}
			if !lvl.FlagRequired && showShapes {
				for i := range Blocks {
					b := l.payload()
					b.W = (b.W - 12) / 3
					b.X += float64(i) * (b.W + 6)
					if hit(b, p) {
						portraitBlock = i
					}
				}
			}
			if cx, cy, ok := l.cell(p, pan); ok && !testing {
				if blk >= 0 {
					stamp(blk, cx, cy)
				} else {
					painting = true
					place(cx, cy, tool)
					lastCell = [2]int{cx, cy}
				}
			}
		}
		if painting && in.Down {
			if cx, cy, ok := l.cell(p, pan); ok && (cx != lastCell[0] || cy != lastCell[1]) {
				place(cx, cy, tool)
				lastCell = [2]int{cx, cy}
			}
		}
		if !in.Released || !portraitDown {
			return
		}
		portraitDown = false
		painting = false
		tap := func(b engine.Rect) bool { return hit(b, p) && hit(b, portraitPress) }
		if portraitKind != "-" {
			if cx, cy, ok := l.cell(p, pan); ok && p.Sub(portraitPress).Len() > 8 {
				stopTest()
				place(cx, cy, portraitKind)
				pick(portraitKind)
				return
			}
			if lvl.FlagRequired && portraitKind == KFlagPayload && tap(l.payload()) {
				stopTest()
				pick(portraitKind)
				return
			}
			for i, k := range tools {
				if k == portraitKind && tap(l.tool(i)) {
					stopTest()
					pick(k)
					return
				}
			}
		}
		if portraitBlock >= 0 {
			if cx, cy, ok := l.cell(p, pan); ok {
				stopTest()
				stamp(portraitBlock, cx, cy)
				showIdea(portraitBlock)
				return
			}
			b := l.payload()
			b.W = (b.W - 12) / 3
			b.X += float64(portraitBlock) * (b.W + 6)
			if tap(b) {
				blk = portraitBlock
				showIdea(blk)
				stopTest()
			}
			return
		}
		if tap(l.back()) {
			back.OnClick()
			return
		}
		if tap(l.brief()) {
			if daily {
				briefing.OnClick()
			} else if tut != nil && !tut.Done {
				FinishTutorial(g.Host, tut)
				Track(g.Host, EvTutorialDone, map[string]any{"skipped": true})
			}
			return
		}
		if tap(l.guide()) {
			guide = true
			stopTest()
			return
		}
		if tap(l.test()) && !testBtn.Disabled {
			testBtn.OnClick()
			return
		}
		if tap(l.goButton()) && !launch.Disabled {
			launch.OnClick()
			return
		}
		if tap(l.nav()) && !testing {
			if p.X < l.nav().X+l.nav().W/2 {
				pan = max(0, pan-1)
			} else {
				pan = min(GridW-7, pan+1)
			}
		}
	}
	s.OnUpdate = func(dt float64) {
		clock += dt
		syncGuide()
		errs = ses.Problems()
		launch.Disabled = len(errs) > 0
		testBtn.Disabled = len(ses.Design.Cells) == 0
		if testing {
			testWorld.Step(dt)
			was := testT
			testT += dt
			if was < testSettle && testT >= testSettle {
				_, _, key := testVerdictKey(testRover, lvl.Terrain, testT)
				p := sessionProps(ses)
				p["verdict"] = key
				Track(g.Host, EvTestDrop, p)
			}
		}
		if tut != nil && !tut.Done {
			if st := tut.BuildStep(ses.Design); st != tutStep {
				tutStep = st
				Track(g.Host, EvTutorialStep, map[string]any{"step": st + 1, "name": tutStepNames[st]})
			}
		}
		if daily {
			back.W, back.H = 60, 44
			briefing.X, briefing.W, briefing.H = 88, 154, 44
			testBtn.H = 44
			if tall() {
				back.W, back.H = 100, 88
				briefing.X, briefing.W, briefing.H = 130, 180, 88
				testBtn.H = 88
			}
		}
		if payloadButton != nil {
			slot := payloadSlotRect()
			payloadButton.X, payloadButton.Y, payloadButton.W, payloadButton.H = slot.X, slot.Y, slot.W, slot.H
		}
		for _, b := range bayButtons {
			b.Hidden = guide
		}
		l, portrait := workshop()
		portrait = portrait && !g.Ed.On
		if portrait != portraitWas {
			painting, dragging, trayDown, payloadDown, portraitDown = false, false, false, false, false
			portraitWas = portrait
			for _, b := range bayButtons {
				b.armed = false
			}
		}
		if portrait {
			lastWhy, lastCells = ses.LastFailure()
			portraitUpdate(l)
			return
		}
		if guide { // the guide is modal: the grid and tray wait
			painting, dragging, trayDown, dragBlock = false, false, false, -1
			payloadDown = false
			return
		}
		in := g.In
		p := in.Pointer
		// The tray hangs from the bottom edge and the sidebar and top bar from the
		// top, so their hit areas are tested in their own space.
		tp := p.Sub(engine.V(0, engine.Overscan.Y)) // tray space
		sp := p.Add(engine.V(0, engine.Overscan.Y)) // sidebar and top bar space

		// tray gestures: tap selects (the tile button), a sideways swipe steps
		// the selection, dragging up carries a part onto the grid
		if in.Pressed {
			swiped, dragging = false, false
			trayDown = tp.Y >= bTrayY
			slot := payloadSlotRect()
			payloadDown = lvl.FlagRequired && p.X >= slot.X && p.X <= slot.X+slot.W && p.Y >= slot.Y && p.Y <= slot.Y+slot.H
			press = p
			dragKind, dragBlock = "-", -1
			if k, ok := tileAt(tp); ok && trayDown {
				dragKind = k
			}
			if payloadDown {
				dragKind = KFlagPayload
			}
			if i := cardAt(sp); i >= 0 {
				dragBlock = i
			}
		}
		if trayDown && in.Down && dragKind != "-" && tp.Y < bTrayY-6 {
			dragging = true
		}
		if payloadDown && in.Down && p.Sub(press).Len() > 12 {
			dragging = true
		}
		if in.Released && payloadDown && dragging {
			if cx, cy, ok := cellAt(p); ok {
				stopTest()
				place(cx, cy, KFlagPayload)
				pick(KFlagPayload)
			}
			swiped = true
		}
		if dragBlock >= 0 && in.Down && p.X > bSideX+bSideW+10 {
			dragging = true
		}
		if in.Released && dragBlock >= 0 {
			if dragging {
				if cx, cy, ok := cellAt(p); ok {
					stopTest()
					stamp(dragBlock, cx, cy) // the part tool stays as it was
					showIdea(dragBlock)
				}
				swiped = true
			}
		}
		if in.Released && trayDown {
			if dragging {
				if cx, cy, ok := cellAt(p); ok {
					stopTest()
					place(cx, cy, dragKind)
					pick(dragKind)
				}
				swiped = true
			} else if dx := p.X - press.X; math.Abs(dx) > bSwipe && math.Abs(p.Y-press.Y) < 70 {
				step := 1
				if dx > 0 {
					step = -1
				}
				pick(tools[(toolIndex(tool)+step+len(tools))%len(tools)])
				stopTest()
				swiped = true
			}
		}
		if !in.Down {
			trayDown, dragging, dragBlock = false, false, -1
			payloadDown = false
		}

		// painting on the grid with the selected part; a block stamps once
		cx, cy, inGrid := cellAt(p)
		onSkip := skip != nil && !tut.Done && sp.X >= skip.X && sp.X <= skip.X+skip.W && sp.Y >= skip.Y && sp.Y <= skip.Y+skip.H
		if in.Pressed && inGrid && !testing && !onSkip {
			if blk >= 0 {
				stamp(blk, cx, cy)
				return
			}
			painting, lastCell = true, [2]int{-1, -1}
		}
		if !in.Down {
			painting = false
		}
		if painting && inGrid && (cx != lastCell[0] || cy != lastCell[1]) {
			lastCell = [2]int{cx, cy}
			place(cx, cy, tool)
		}
	}
	return s
}

// drawTestDrop draws the dropped rover, with its chassis axis against a level
// line only when it tilts.
func drawTestDrop(r engine.Renderer, cam engine.Camera, ter *physics.Terrain, rv *Rover, t float64) {
	roverShadows(r, cam, ter, rv)
	rv.Draw(nil, cam, r)
	for _, i := range liftedMotors(rv, ter) { // motors spinning in the air
		if t < 1.2 {
			break
		}
		b := rv.Bodies[i]
		c := cam.ToScreen(b.Pos)
		r.Circle(c, b.Radius*cam.Zoom+6, colWarn, false)
		r.Circle(c, b.Radius*cam.Zoom+9, colWarn.Alpha(120), false)
	}
	pose := PoseOf(rv)
	if math.Abs(pose.Tilt*180/math.Pi) < 2 {
		return
	}
	c := cam.ToScreen(rv.Center())
	const L = 150.0
	r.Line(engine.V(c.X-L, c.Y), engine.V(c.X+L, c.Y), 2, colInk.Alpha(120))
	d := engine.V(math.Cos(pose.Tilt), -math.Sin(pose.Tilt)).Mul(L)
	r.Line(c.Sub(d), c.Add(d), 3, colWarn)
}

// liftedMotors are the indices of motor wheels that do not touch the ground,
// so they spin in the air and push nothing.
func liftedMotors(rv *Rover, ter *physics.Terrain) []int {
	var out []int
	for i, b := range rv.Bodies {
		if !b.Motor || b.OnGround {
			continue
		}
		if b.Pos.Y-b.Radius-ter.HeightAt(b.Pos.X) > 0.12 {
			out = append(out, i)
		}
	}
	return out
}

// testVerdict is the one-line result of a test drop for the status line.
func testVerdict(rv *Rover, ter *physics.Terrain, t float64) (string, engine.Color) {
	msg, col, _ := testVerdictKey(rv, ter, t)
	return msg, col
}

// testSettle is how long a test drop settles before it has a verdict.
const testSettle = 1.2

// testVerdictKey is testVerdict plus a short key for analytics.
func testVerdictKey(rv *Rover, ter *physics.Terrain, t float64) (string, engine.Color, string) {
	if t < testSettle {
		return "Test drop: settling…", colChipLt, "settling"
	}
	motors := 0
	for _, b := range rv.Bodies {
		if b.Motor {
			motors++
		}
	}
	switch lifted := len(liftedMotors(rv, ter)); {
	case motors > 0 && lifted == motors:
		return "Test drop: no motor wheel touches the ground. Move one down.", colWarn, "no_motor_grounded"
	case lifted == 1:
		return "Test drop: a motor wheel is off the ground and does nothing.", colWarn, "motor_lifted"
	case lifted > 1:
		return fmt.Sprintf("Test drop: %d motor wheels are off the ground and do nothing.", lifted), colWarn, "motors_lifted"
	}
	pose := PoseOf(rv)
	if pose.Bend > bendLimit {
		return "Test drop: the frame bends. Add a diagonal brace.", colWarn, "bends"
	}
	if deg := pose.Tilt * 180 / math.Pi; math.Abs(deg) >= 2 {
		dir := "nose up"
		if deg < 0 {
			dir = "nose down"
		}
		return fmt.Sprintf("Test drop: tilts %.0f° %s.", math.Abs(deg), dir), colWarn, "tilts"
	}
	return "Test drop: sits level and holds its shape.", colGood, "level"
}

var colBlueprint = engine.RGB(150, 226, 255)

// drawGantry frames the build grid with two lattice towers on the real ground,
// a crossbeam of floodlights, and a landing pad under the grid. While a test
// drop runs the lamps dim so the rover stands out.
func drawGantry(r engine.Renderer, cam engine.Camera, t *physics.Terrain, dim bool) {
	const tw = 22.0 // tower width
	top := float64(bGY) - 26
	lx, rx := float64(bGX)-tw-10, float64(bGX+bCell*GridW)+10
	ground := func(x float64) float64 {
		return cam.ToScreen(engine.V(cam.ToWorld(engine.V(x, 0)).X, t.HeightAt(cam.ToWorld(engine.V(x, 0)).X))).Y
	}
	// light cones first, so everything else sits in front of them
	lamps := []float64{float64(bGX) + 90, ScreenW / 2, float64(bGX+bCell*GridW) - 90}
	glow := uint8(22)
	if dim {
		glow = 8
	}
	for _, lx := range lamps {
		g := ground(lx)
		r.Poly([]engine.Vec2{engine.V(lx-10, top+18), engine.V(lx+10, top+18), engine.V(lx+130, g), engine.V(lx-130, g)}, colFloodWarm.Alpha(glow))
		r.Poly([]engine.Vec2{engine.V(lx-6, top+18), engine.V(lx+6, top+18), engine.V(lx+60, g), engine.V(lx-60, g)}, colFloodWarm.Alpha(glow))
	}
	// landing pad: deck plates with hazard edges, following the ground
	x0, x1 := lx, rx+tw
	for x := x0; x < x1; x += 24 {
		xa, xb := x, math.Min(x+24, x1)
		ya, yb := ground(xa), ground(xb)
		r.Poly([]engine.Vec2{engine.V(xa, ya-3), engine.V(xb, yb-3), engine.V(xb, yb+9), engine.V(xa, ya+9)}, engine.RGB(64, 66, 76))
		r.Line(engine.V(xa, ya-3), engine.V(xb, yb-3), 2, engine.RGB(140, 146, 160))
		r.Line(engine.V(xa, ya+9), engine.V(xa, ya-3), 1, colIron)
	}
	for _, x := range []float64{x0, x1 - 30} {
		for k := 0.0; k < 30; k += 10 {
			ya, yb := ground(x+k), ground(x+k+10)
			col := colStar
			if int(k/10)%2 == 1 {
				col = colIron
			}
			r.Poly([]engine.Vec2{engine.V(x+k, ya+2), engine.V(x+k+10, yb+2), engine.V(x+k+10, yb+8), engine.V(x+k, ya+8)}, col)
		}
	}
	// towers and crossbeam
	for _, x := range []float64{lx, rx} {
		g := ground(x + tw/2)
		r.Rect(x-6, g-6, tw+12, 8, colIron, true)
		truss(r, engine.V(x+tw/2, g-4), engine.V(x+tw/2, top), tw)
	}
	truss(r, engine.V(lx, top+6), engine.V(rx+tw, top+6), 18)
	for _, x := range lamps {
		r.Rect(x-14, top+12, 28, 10, colIron, true)
		r.Rect(x-11, top+18, 22, 4, colFloodWarm, true)
	}
	// beacons on the tower tops
	for _, x := range []float64{lx + tw/2, rx + tw/2} {
		r.Circle(engine.V(x, top-8), 4, colBeacon, true)
		r.Circle(engine.V(x, top-8), 8, colBeacon.Alpha(50), true)
	}
}

// drawBlockMini draws a shapes block centred on c at z pixels per cell.
func drawBlockMini(r engine.Renderer, b Block, c engine.Vec2, z float64) {
	w, h := b.Size()
	at := func(cl Cell) engine.Vec2 {
		return engine.V(c.X+(float64(cl.X)-float64(w-1)/2)*z, c.Y-(float64(cl.Y)-float64(h-1)/2)*z)
	}
	d := Design{Cells: b.Cells}
	for _, cl := range b.Cells {
		for _, o := range [][2]int{{1, 0}, {0, 1}, {1, 1}, {-1, 1}} {
			if k, ok := d.At(cl.X+o[0], cl.Y+o[1]); ok {
				drawBeam(r, at(cl), at(Cell{cl.X + o[0], cl.Y + o[1], k}), z)
			}
		}
	}
	for _, cl := range b.Cells {
		drawPart(r, cl.K, at(cl), z, 0)
	}
}

// moved is r shifted by d.
func moved(r engine.Rect, d engine.Vec2) engine.Rect {
	r.X, r.Y = r.X+d.X, r.Y+d.Y
	return r
}
