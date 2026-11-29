// Package logo draws the GoTracker logo (gradient tile, white bookmark, play
// mark) at any size, so no image file has to ship with the binary. It is used
// for the Windows tray icon and, through tools/winres, the .exe icon.
package logo

import (
	"image"
	"image/color"
)

// Image renders the logo as an n×n image with soft (supersampled) edges.
func Image(n int) *image.NRGBA {
	const ss = 4 // supersampling
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	from, to := [3]float64{0x8b, 0x6c, 0xff}, [3]float64{0xe2, 0x56, 0x9f}
	inRounded := func(x, y float64) bool { // logo space 0..128, radius 30
		const r = 30.0
		cx, cy := clamp(x, r, 128-r), clamp(y, r, 128-r)
		dx, dy := x-cx, y-cy
		return x >= 0 && y >= 0 && x <= 128 && y <= 128 && dx*dx+dy*dy <= r*r
	}
	bookmark := [][2]float64{{32, 28}, {96, 28}, {96, 102}, {64, 84}, {32, 102}}
	play := [][2]float64{{56, 46}, {78, 59}, {56, 72}}
	for py := 0; py < n; py++ {
		for px := 0; px < n; px++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/ss) * 128 / float64(n)
					y := (float64(py) + (float64(sy)+0.5)/ss) * 128 / float64(n)
					if !inRounded(x, y) {
						continue
					}
					t := (x + y) / 256
					c := [3]float64{from[0] + (to[0]-from[0])*t, from[1] + (to[1]-from[1])*t, from[2] + (to[2]-from[2])*t}
					switch {
					case inPoly(x, y, play):
						c = from
					case inPoly(x, y, bookmark):
						c = [3]float64{255, 255, 255}
					}
					r, g, b, a = r+c[0], g+c[1], b+c[2], a+1
				}
			}
			if a > 0 {
				img.SetNRGBA(px, py, color.NRGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8(a / (ss * ss) * 255)})
			}
		}
	}
	return img
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func inPoly(x, y float64, p [][2]float64) bool {
	in := false
	for i, j := 0, len(p)-1; i < len(p); j, i = i, i+1 {
		if (p[i][1] > y) != (p[j][1] > y) && x < (p[j][0]-p[i][0])*(y-p[i][1])/(p[j][1]-p[i][1])+p[i][0] {
			in = !in
		}
	}
	return in
}
