package game

import (
	"math"

	"github.com/signal-k/haphazard-martians/engine"
)

// Briefing artwork uses the same vector renderer as the rover. Each sequence
// moves from an establishing shot to the incident, then a route inset.
func drawDailyArt(r engine.Renderer, m Mission, frame int, left, top, scale float64) {
	v := func(x, y float64) engine.Vec2 { return engine.V(left+x*scale, top+y*scale) }
	rect := func(x, y, w, h float64, c engine.Color) { p := v(x, y); r.Rect(p.X, p.Y, w*scale, h*scale, c, true) }
	line := func(x, y, a, b, w float64, c engine.Color) { r.Line(v(x, y), v(a, b), w*scale, c) }
	disc := func(x, y, radius float64, c engine.Color) { r.Circle(v(x, y), radius*scale, c, true) }
	poly := func(c engine.Color, xy ...float64) {
		var p []engine.Vec2
		for i := 0; i < len(xy); i += 2 {
			p = append(p, v(xy[i], xy[i+1]))
		}
		r.Poly(p, c)
	}
	rgb := engine.RGB
	sky, haze, soil, shade := rgb(52, 36, 74), rgb(242, 137, 90), rgb(168, 73, 56), rgb(63, 32, 48)
	switch m.Level.Biome {
	case "ice":
		sky, haze, soil, shade = rgb(19, 43, 80), rgb(116, 217, 228), rgb(65, 131, 174), rgb(29, 51, 101)
	case "dunes":
		sky, haze, soil = rgb(116, 51, 55), rgb(255, 194, 100), rgb(211, 116, 54)
	case "ridge":
		sky, haze, soil = rgb(42, 34, 73), rgb(237, 111, 99), rgb(141, 64, 77)
	case "plains":
		sky, haze, soil = rgb(17, 61, 89), rgb(246, 172, 84), rgb(177, 85, 44)
	}
	if m.Date == "2026-12-31" || m.Date == "2026-12-22" {
		sky, haze = rgb(8, 15, 48), rgb(96, 93, 171)
	}
	for i := 0.; i < 16; i++ {
		mix := func(a, b uint8) uint8 { return uint8((float64(a)*(16-i) + float64(b)*i) / 16) }
		rect(0, i*10, 360, 10, rgb(mix(sky.R, haze.R), mix(sky.G, haze.G), mix(sky.B, haze.B)))
	}
	for i := 0; i < 22; i++ {
		disc(float64((i*71+17)%350+5), float64(i*i*5%80+5), 1, colInk.Alpha(155))
	}
	phase := float64(frame)
	disc(300-46*phase, 59+14*phase, 34, colStar.Alpha(65))
	disc(300-46*phase, 59+14*phase, 26, rgb(255, 232, 178))
	poly(soil, 0, 127, 62, 86, 100, 114, 143, 95, 214, 127, 295, 100, 360, 121, 360, 210, 0, 210)
	poly(shade, 0, 152, 59, 132, 141, 153, 224, 146, 325, 126, 360, 133, 360, 210, 0, 210)
	ice := rgb(173, 239, 249)
	steel := rgb(91, 124, 160)
	switch m.Date {
	case "2026-12-28": // parachute, suspension lines and radio case
		y := 44 + 32*phase
		for _, x := range []float64{107, 143, 179, 215, 251} {
			line(x, y+16, 179, y+66, 2, colInk)
		}
		poly(colWarn, 107, y+16, 123, y-9, 155, y-23, 203, y-23, 235, y-9, 251, y+16)
		poly(colInk, 143, y+16, 162, y-23, 196, y-23, 215, y+16)
		rect(155, y+62, 48, 34, colStar)
		rect(174, y+62, 10, 34, shade)
		line(203, y+64, 218, y+40, 3, steel)
		disc(218, y+40, 4, colNeon)
	case "2026-12-23":
		for i := 0.; i < 15; i++ {
			y := 34 + i*10
			x := 110 + phase*44 + 22*math.Sin(i/4)
			line(x-70+4*i, y, x+70-4*i, y-9, 8, haze.Alpha(210))
			disc(x+84-4*i, y-13, 3, soil)
		}
	case "2026-12-29": // pressure stations and airborne sand
		for _, x := range []float64{75, 290} {
			rect(x-4, 109, 8, 62, steel)
			disc(x, 108, 20, colInk)
			disc(x, 108, 16, shade)
			line(x, 108, x-9+9*phase, 97, 3, colWarn)
		}
		for i := 0.; i < 12; i++ {
			x := 180 + math.Sin(i+phase)*18
			y := 47 + 10*i
			line(x-68+4*i, y, x+68-4*i, y-7, 6, haze.Alpha(200))
		}
		poly(soil, 0, 187, 86, 148-phase*6, 224, 184, 310, 154-phase*9, 360, 171, 360, 210, 0, 210)
	case "2026-12-30": // rotary drill and four frozen cores
		line(53, 170, 102, 32, 10, colInk)
		line(152, 170, 102, 32, 10, colInk)
		rect(83, 42, 38, 45, steel)
		line(102, 84, 102, 163+phase*9, 11, ice)
		for i := 0.; i < 6; i++ {
			y := 100 + i*11
			line(93, y+6, 111, y, 4, shade)
		}
		for i := 0.; i < 4; i++ {
			x := 190 + 34*i
			y := 126 - 12*math.Sin(i+phase)
			rect(x, y, 20, 56, ice)
			rect(x, y, 20, 9, colWarn)
			rect(x+5, y+22, 10, 29, steel)
		}
	case "2026-12-31": // beacon and procession of ridge lights
		poly(shade, 0, 205, 253, 110, 360, 165, 360, 210, 0, 210)
		line(223, 130, 249, 41, 6, colInk)
		line(275, 130, 249, 41, 6, colInk)
		for i := 0.; i < 3; i++ {
			line(240-i*6, 65+i*20, 258+i*6, 85+i*20, 3, colInk)
			x := 48 + i*62
			y := 176 - 23*i
			disc(x, y, 12, colStar.Alpha(90))
			disc(x, y, 5, colStar)
		}
		rect(236, 32, 26, 23, steel)
		disc(249, 39, 7, colWarn)
		if frame == 2 {
			poly(colStar.Alpha(130), 236, 39, 8, 12, 8, 75)
		}
	case "2027-01-01": // two folding photovoltaic arrays
		for _, x := range []float64{42, 194} {
			rect(x+55, 117, 10, 63, colInk)
			tilt := phase*10 - 10
			for j := 0.; j < 5; j++ {
				for i := 0.; i < 3; i++ {
					rect(x+j*24, 66+i*20+tilt*(j-2), 22, 18, ice)
					rect(x+j*24+2, 68+i*20+tilt*(j-2), 18, 14, steel)
				}
			}
		}
	case "2027-01-02": // three impact bowls and incoming bolides
		for i := 0.; i < 3; i++ {
			x := 66 + 110*i
			y := 150 + 16*math.Sin(i*4)
			poly(soil, x-46, y, x+44, y, x+23, y+22, x-22, y+22)
			poly(sky, x-32, y+3, x+32, y+3, x+13, y+14, x-12, y+14)
			h := y - 100 + i*14 + phase*33
			poly(colWarn, x-8, h, x+44, h-42, x+8, h+5)
			disc(x, h, 9, colStar)
		}
	case "2027-01-03": // cargo return lander
		for _, d := range []float64{-1, 1} {
			line(178+d*24, 120, 178+d*60, 170, 7, steel)
			rect(164+60*d, 166, 30, 7, colInk)
		}
		poly(colInk, 138, 130, 151, 68, 178, 31, 205, 68, 218, 130)
		rect(140, 114, 76, 15, colWarn)
		disc(178, 81, 19, steel)
		disc(178, 81, 13, sky)
		for i := 0.; i < 3; i++ {
			rect(30+i*34+phase*20, 154, 30, 30, colStar)
			rect(42+i*34+phase*20, 154, 6, 30, soil)
		}
	case "2026-12-24", "2026-12-27":
		for i := 0.; i < 6; i++ {
			x := 16 + i*55
			poly(ice, x, 165, x+28, 120+28*math.Sin(i+phase), x+42, 179)
		}
		if m.Date == "2026-12-27" {
			for i := 0; i < 45; i++ {
				x, y := float64(i*41%300), float64(i*71%170)
				line(x, y, x+46, y+12, 2, ice)
			}
		}
	case "2026-12-25", "2026-12-26":
		if m.Date == "2026-12-25" {
			rect(35, 136, 120, 54, soil)
			rect(183, 94, 140, 96, soil)
		} else {
			for i := 0.; i < 12; i++ {
				disc(20+i*28, 145+30*math.Sin(i+phase), 8+i, soil)
			}
		}
	default:
		// Survey mast silhouetted against the local horizon.
		line(96, 168, 96, 81, 7, colInk)
		line(61, 167, 96, 105, 5, steel)
		poly(colInk, 55, 56, 136, 96, 100, 108, 73, 93)
		disc(108, 64, 7, colNeon)
		line(92, 82, 108, 64, 3, colInk)
	}
	if frame == 1 {
		for i := 0.; i < 3; i++ {
			line(19, 187-i*8, 39+13*i, 187-i*8, 4, colNeon)
		}
	}
}
