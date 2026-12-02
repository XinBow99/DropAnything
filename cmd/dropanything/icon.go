package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// trayIcon draws the app mark (an arrow into a tray, white on blue) as a PNG.
// It is drawn in code so the repo needs no binary icon file.
func trayIcon() []byte {
	const size = 64
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	blue := color.RGBA{0x25, 0x63, 0xeb, 0xff}

	// Rounded square background.
	const radius = 14.0
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if a := roundedRectCoverage(float64(x)+0.5, float64(y)+0.5, size, radius); a > 0 {
				img.SetRGBA(x, y, scale(blue, a))
			}
		}
	}

	// The mark, in the same 24-unit coordinates as the web icon, mapped onto
	// the centre of the square.
	pt := func(u, v float64) [2]float64 { return [2]float64{10 + u*44/24, 10 + v*44/24} }
	segments := [][2][2]float64{
		{pt(12, 3), pt(12, 14)},
		{pt(7.5, 9.5), pt(12, 14)},
		{pt(12, 14), pt(16.5, 9.5)},
		{pt(4, 15), pt(4, 19.5)},
		{pt(4, 19.5), pt(5.5, 21)},
		{pt(5.5, 21), pt(18.5, 21)},
		{pt(18.5, 21), pt(20, 19.5)},
		{pt(20, 19.5), pt(20, 15)},
	}
	const half = 2 * 44 / 24 / 2.0 // stroke width 2 units
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			p := [2]float64{float64(x) + 0.5, float64(y) + 0.5}
			d := math.Inf(1)
			for _, s := range segments {
				d = math.Min(d, distToSegment(p, s[0], s[1]))
			}
			if a := clamp01(half + 0.5 - d); a > 0 {
				img.SetRGBA(x, y, blend(img.RGBAAt(x, y), color.RGBA{0xff, 0xff, 0xff, 0xff}, a))
			}
		}
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img) // encoding an in-memory RGBA image cannot fail
	return buf.Bytes()
}

func roundedRectCoverage(x, y float64, size, r float64) float64 {
	cx := math.Max(r, math.Min(size-r, x))
	cy := math.Max(r, math.Min(size-r, y))
	d := math.Hypot(x-cx, y-cy)
	return clamp01(r + 0.5 - d)
}

func distToSegment(p, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	t := ((p[0]-a[0])*dx + (p[1]-a[1])*dy) / (dx*dx + dy*dy)
	t = clamp01(t)
	return math.Hypot(p[0]-(a[0]+t*dx), p[1]-(a[1]+t*dy))
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func scale(c color.RGBA, a float64) color.RGBA {
	return color.RGBA{uint8(float64(c.R) * a), uint8(float64(c.G) * a), uint8(float64(c.B) * a), uint8(float64(c.A) * a)}
}

// blend draws src over dst with coverage a (premultiplied colours).
func blend(dst, src color.RGBA, a float64) color.RGBA {
	mix := func(d, s uint8) uint8 { return uint8(float64(d)*(1-a) + float64(s)*a) }
	return color.RGBA{mix(dst.R, src.R), mix(dst.G, src.G), mix(dst.B, src.B), mix(dst.A, src.A)}
}
