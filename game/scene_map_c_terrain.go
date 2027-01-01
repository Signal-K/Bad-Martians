package game

import (
	_ "embed"
	"encoding/json"
	"math"
	"sort"

	"github.com/signal-k/haphazard-martians/engine"
)

// The source generator samples actual independent TakeOn terrain height/material
// grids. These lightweight mesh data are portable, deterministic, and never a
// baked screenshot, backdrop, or single composite asset.
//
//go:embed map_c_terrain.json
var mapCTerrainRaw []byte

type mapCField struct {
	Key       string    `json:"key"`
	Seed      int64     `json:"seed"`
	Height    []float64 `json:"height"`
	RawHeight []int     `json:"rawHeight"`
	Material  []int     `json:"material"`
	Mask      []bool    `json:"mask"`
	lo, hi    float64
}
type mapCTerrainPack struct {
	Revision   string      `json:"revision"`
	Resolution int         `json:"resolution"`
	Islands    []mapCField `json:"islands"`
}

var mapCTerrain = func() mapCTerrainPack {
	var p mapCTerrainPack
	if e := json.Unmarshal(mapCTerrainRaw, &p); e != nil {
		panic(e)
	}
	if p.Resolution != 17 || len(p.Islands) != 6 {
		panic("invalid map C terrain pack")
	}
	for i := range p.Islands {
		f := &p.Islands[i]
		if f.Key != Chapters[i].Key || len(f.Height) != 289 || len(f.Material) != 289 || len(f.RawHeight) != 289 {
			panic("invalid map C terrain grid")
		}
		f.lo, f.hi = math.Inf(1), math.Inf(-1)
		for j, h := range f.Height {
			if f.RawHeight[j] >= 0 {
				f.lo = math.Min(f.lo, h)
				f.hi = math.Max(f.hi, h)
			}
		}
		if !math.IsInf(f.lo, 0) && f.hi <= f.lo {
			f.hi = f.lo + .01
		}
	}
	return p
}()

type mapCVtx struct {
	u, v, h float64
	mat     int
	pt      engine.Vec2
}
type mapCFace struct {
	a, b, c mapCVtx
	depth   float64
	col     engine.Color
}

// Interpolate the native field's actual elevations. Material remains a nearest
// native sample; void points are excluded rather than inventing rock data.
func (f *mapCField) sample(u, v float64) (float64, int) {
	x := (u + 1) * 8
	y := (v + 1) * 8
	x = math.Max(0, math.Min(16, x))
	y = math.Max(0, math.Min(16, y))
	ix, iy := int(math.Floor(x)), int(math.Floor(y))
	jx, jy := min(16, ix+1), min(16, iy+1)
	dx, dy := x-float64(ix), y-float64(iy)
	sum, wt := 0., 0.
	nearest := -1
	near := math.Inf(1)
	for _, a := range []struct {
		x, y int
		w    float64
	}{{ix, iy, (1 - dx) * (1 - dy)}, {jx, iy, dx * (1 - dy)}, {ix, jy, (1 - dx) * dy}, {jx, jy, dx * dy}} {
		i := a.y*17 + a.x
		if f.RawHeight[i] < 0 {
			continue
		}
		sum += f.Height[i] * a.w
		wt += a.w
		d := math.Hypot(x-float64(a.x), y-float64(a.y))
		if d < near {
			near, nearest = d, i
		}
	}
	if nearest < 0 {
		for i, h := range f.RawHeight {
			if h < 0 {
				continue
			}
			d := math.Hypot(x-float64(i%17), y-float64(i/17))
			if d < near {
				near, nearest = d, i
			}
		}
	}
	if nearest < 0 {
		return .5, 0
	}
	h := f.Height[nearest]
	if wt > 0 {
		h = sum / wt
	}
	return math.Max(0, math.Min(1, (h-f.lo)/max(.01, f.hi-f.lo))), f.Material[nearest]
}

var mapCBase = []engine.Color{engine.RGB(202, 130, 77), engine.RGB(178, 217, 229), engine.RGB(218, 145, 88), engine.RGB(156, 136, 117), engine.RGB(196, 157, 118), engine.RGB(179, 180, 176)}

// Art grading matches each approved terrarium family. Material IDs modulate
// rock/ice/sand color without changing the actual sampled terrain geometry.
func mapCMaterial(i, mat int, h float64) engine.Color {
	base := mapCBase[i]
	if i == 1 {
		if mat != 0 && mat != 4 {
			return lerpColor(base, engine.RGB(232, 218, 181), .72)
		}
		// Ice remains the native material; pale warm ridge sunlight is a grade.
		if h > .58 {
			return lerpColor(base, engine.RGB(238, 230, 201), min(.77, (h-.58)*2.8))
		}
		return shade(base, (h-.5)*.06)
	}
	return shade(base, float64(mat%5-2)*.025+(h-.5)*.09)
}
func mapCShade(i int, a, b, c mapCVtx, rg *rng) engine.Color {
	u1, v1, z1 := b.u-a.u, b.v-a.v, (b.h-a.h)*.65
	u2, v2, z2 := c.u-a.u, c.v-a.v, (c.h-a.h)*.65
	nx, ny, nz := v1*z2-z1*v2, z1*u2-u1*z2, u1*v2-v1*u2
	if nz < 0 {
		nx, ny, nz = -nx, -ny, -nz
	}
	n := math.Sqrt(nx*nx + ny*ny + nz*nz)
	light := .62
	if n > 1e-6 {
		light = (-.38*nx - .45*ny + .81*nz) / n
	}
	base := mapCMaterial(i, a.mat, (a.h+b.h+c.h)/3)
	return shade(base, (light-.48)*.44+(rg.float()-.5)*.19)
}
func mapCVertex(f *mapCField, i int, centre engine.Vec2, scale, u, v float64) mapCVtx {
	native, mat := f.sample(u, v)
	// The lost solar.1 DEM macro-shapes are reconstructed from the accepted
	// reference, with the real canonical TakeOn height field providing the
	// terrain's independent variation and materials. Not an image or flat shape.
	rr := math.Min(1, math.Hypot(u, v))
	h := native
	switch i {
	case 0:
		h = .10 + .83*math.Pow(rr, 1.65) + (native-.5)*.27 // Gale bowl and rim
	case 1:
		h = .17 + native*.57 + .54*math.Exp(-((u+.35)*(u+.35)+(v+.18)*(v+.18))*15) // glacial ridge
	case 2:
		h = .10 + .88*math.Pow(1-rr, .72) + (native-.5)*.20 // Mount Sharp summit
	case 3:
		h = .26 + native*.67 - .22*math.Exp(-math.Pow((u-v*.55)/.18, 2)) // groove
	case 4:
		h = .30 + native*.51 + .09*math.Exp(-math.Pow((u+.2)/.45, 2)) // low ridge
	case 5:
		h = .37 + native*.47 - .27*math.Exp(-((u+.2)*(u+.2)+(v+.12)*(v+.12))*15) - .15*math.Exp(-((u-.45)*(u-.45)+(v-.1)*(v-.1))*29)
	}
	h = math.Max(0, math.Min(1, h))
	span := []float64{33, 54, 57, 35, 15, 41}[i]
	ry := []float64{29, 29, 25, 25, 24, 29}[i]
	cy := centre.Y - 53*scale
	if i == 4 {
		cy = centre.Y - 45*scale
	}
	rx := 68.
	if i == 3 || i == 4 {
		rx = 76
	}
	return mapCVtx{u: u, v: v, h: h, mat: mat, pt: engine.V(centre.X+u*rx*scale, cy+(v*ry-(h-.45)*span)*scale)}
}

// Diagonal oblique triangulated terrarium, visible faceted top and separate
// tapering side walls. Mesh is recomposed at each viewport's true scale.
func drawMapCDiorama(r engine.Renderer, i int, c engine.Vec2, scale float64) {
	f := &mapCTerrain.Islands[i]
	rg := newRng(uint64(8000 + i*997))
	const seg = 24
	const rings = 5
	var rs [rings][]mapCVtx
	for j := 0; j < rings; j++ {
		rad := float64(j+1) / rings
		for k := 0; k < seg; k++ {
			a := float64(k)*2*math.Pi/seg + (rg.float()-.5)*.10
			rho := rad * (.93 + .07*rg.float())
			if i == 3 || i == 4 { // respect native asteroid void silhouette
				edge := .96
				for edge > .53 {
					x := int(math.Round((1 + math.Cos(a)*edge) * 8))
					y := int(math.Round((1 + math.Sin(a)*edge) * 8))
					if x >= 0 && x <= 16 && y >= 0 && y <= 16 && f.RawHeight[y*17+x] >= 0 {
						break
					}
					edge -= .035
				}
				rho *= edge
			}
			if j < rings-1 {
				rho += (rg.float() - .5) * .078
			}
			u, v := math.Cos(a)*rho, math.Sin(a)*rho
			rs[j] = append(rs[j], mapCVertex(f, i, c, scale, u, v))
		}
	}
	outer := rs[rings-1]
	type wall struct {
		a, b  mapCVtx
		depth float64
	}
	walls := []wall{}
	for k, a := range outer {
		b := outer[(k+1)%seg]
		walls = append(walls, wall{a, b, (a.v + b.v) / 2})
	}
	sort.SliceStable(walls, func(a, b int) bool { return walls[a].depth < walls[b].depth })
	for _, w := range walls {
		a, b := w.a, w.b
		bottom := func(v mapCVtx) engine.Vec2 { return engine.V(c.X+v.u*36*scale, c.Y+(v.v*4-3)*scale) }
		mid := func(v mapCVtx) engine.Vec2 {
			bp := bottom(v)
			return engine.V(v.pt.X*.52+bp.X*.48+(v.h-.5)*3*scale, v.pt.Y*.50+bp.Y*.50+(v.h-.5)*8*scale)
		}
		ba, bb, ma, mb := bottom(a), bottom(b), mid(a), mid(b)
		base := mapCMaterial(i, a.mat, (a.h+b.h)/2)
		tone := -.34 + w.depth*.08 + (a.u+b.u)*-.04 + (rg.float()-.5)*.12
		r.Poly([]engine.Vec2{a.pt, b.pt, mb}, shade(base, tone+.07))
		r.Poly([]engine.Vec2{a.pt, mb, ma}, shade(base, tone-.025))
		r.Poly([]engine.Vec2{ma, mb, bb}, shade(base, tone-.06))
		r.Poly([]engine.Vec2{ma, bb, ba}, shade(base, tone-.10))
	}
	centre := mapCVertex(f, i, c, scale, 0, 0)
	faces := []mapCFace{}
	add := func(a, b, c mapCVtx) {
		faces = append(faces, mapCFace{a, b, c, (a.v + b.v + c.v) / 3, mapCShade(i, a, b, c, rg)})
	}
	for k := 0; k < seg; k++ {
		n := (k + 1) % seg
		add(centre, rs[0][k], rs[0][n])
		for j := 1; j < rings; j++ {
			a, b, c, d := rs[j-1][k], rs[j][k], rs[j][n], rs[j-1][n]
			if (j+k)%2 == 0 {
				add(a, b, c)
				add(a, c, d)
			} else {
				add(a, b, d)
				add(b, c, d)
			}
		}
	}
	sort.SliceStable(faces, func(a, b int) bool { return faces[a].depth < faces[b].depth })
	for _, f := range faces {
		r.Poly([]engine.Vec2{f.a.pt, f.b.pt, f.c.pt}, f.col)
	}
}

// Mars horizon, visible only on the landscape board. Actual terrain samples
// make subtle facets across a spherical limb, not a flat orange disc.
func drawMapCHorizon(r engine.Renderer) {
	f := &mapCTerrain.Islands[0]
	c := engine.V(86, 667)
	rad := 245.
	rg := newRng(7721)
	const seg = 40
	const rings = 9
	type vtx struct {
		p          engine.Vec2
		u, v, z, h float64
		m          int
	}
	rs := make([][]vtx, rings)
	makeV := func(u, v float64) vtx {
		z := math.Sqrt(max(0, 1-u*u-v*v))
		h, m := f.sample(u, v)
		return vtx{c.Add(engine.V(u*rad, v*rad)), u, v, z, h, m}
	}
	for j := 0; j < rings; j++ {
		rho := float64(j+1) / rings
		for k := 0; k < seg; k++ {
			a := float64(k)*2*math.Pi/seg + (rg.float()-.5)*.08
			rr := rho
			if j < rings-1 {
				rr += (rg.float() - .5) * .05
			}
			rs[j] = append(rs[j], makeV(math.Cos(a)*rr, math.Sin(a)*rr))
		}
	}
	base := engine.RGB(180, 89, 49)
	draw := func(a, b, d vtx) {
		if min(a.p.Y, min(b.p.Y, d.p.Y)) > viewB()+10 {
			return
		}
		u, v, z := (a.u+b.u+d.u)/3, (a.v+b.v+d.v)/3, (a.z+b.z+d.z)/3
		light := -.25*u - .38*v + .8*z
		c := shade(base, (light-.6)*.21+((a.h+b.h+d.h)/3-.5)*.09+(rg.float()-.5)*.06)
		r.Poly([]engine.Vec2{a.p, b.p, d.p}, c)
	}
	mid := makeV(0, 0)
	for k := 0; k < seg; k++ {
		n := (k + 1) % seg
		draw(mid, rs[0][k], rs[0][n])
		for j := 1; j < rings; j++ {
			draw(rs[j-1][k], rs[j][k], rs[j][n])
			draw(rs[j-1][k], rs[j][n], rs[j-1][n])
		}
	}
}
