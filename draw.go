package main

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sync"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/vector"
)

// This file draws shapes, fills and borders.

const kappa = 0.5522848

func f32(v float64) float32 { return float32(v) }

// area is the part of the picture that a drawing at x, y with size w, h can touch.
func area(dst draw.Image, x, y, w, h float64) image.Rectangle {
	lim := func(v float64) int { return int(clamp(v, -1e6, 1e6)) }
	return image.Rect(lim(math.Floor(x)-1), lim(math.Floor(y)-1), lim(math.Ceil(x+w)+1), lim(math.Ceil(y+h)+1)).Intersect(dst.Bounds())
}

// pen fills a path. Only the part of the picture that the path covers is worked on.
func pen(dst draw.Image, x, y, w, h float64, c color.Color, path func(z *vector.Rasterizer, dx, dy float64)) {
	b := area(dst, x, y, w, h)
	if b.Empty() {
		return
	}
	z := vector.NewRasterizer(b.Dx(), b.Dy())
	path(z, -float64(b.Min.X), -float64(b.Min.Y))
	z.Draw(dst, b, image.NewUniform(c), image.Point{})
}

// shape fills a rounded rectangle; a large radius makes it a circle or an oval.
func shape(dst draw.Image, x, y, w, h, r float64, c color.Color) {
	if w <= 0 || h <= 0 {
		return
	}
	pen(dst, x, y, w, h, c, func(z *vector.Rasterizer, dx, dy float64) {
		x, y := x+dx, y+dy
		rx, ry := math.Min(r, w/2), math.Min(r, h/2)
		q := func(x1, y1, x2, y2, x3, y3 float64) { z.CubeTo(f32(x1), f32(y1), f32(x2), f32(y2), f32(x3), f32(y3)) }
		kx, ky := rx*(1-kappa), ry*(1-kappa)
		z.MoveTo(f32(x+rx), f32(y))
		z.LineTo(f32(x+w-rx), f32(y))
		q(x+w-kx, y, x+w, y+ky, x+w, y+ry)
		z.LineTo(f32(x+w), f32(y+h-ry))
		q(x+w, y+h-ky, x+w-kx, y+h, x+w-rx, y+h)
		z.LineTo(f32(x+rx), f32(y+h))
		q(x+kx, y+h, x, y+h-ky, x, y+h-ry)
		z.LineTo(f32(x), f32(y+ry))
		q(x, y+ky, x+kx, y, x+rx, y)
		z.ClosePath()
	})
}

// poly fills a shape with straight sides. Its points go from 0 to 1 inside the box.
func poly(dst draw.Image, x, y, w, h float64, c color.Color, pts [][2]float64) {
	if w <= 0 || h <= 0 {
		return
	}
	pen(dst, x, y, w, h, c, func(z *vector.Rasterizer, dx, dy float64) {
		for i, p := range pts {
			px, py := f32(x+dx+p[0]*w), f32(y+dy+p[1]*h)
			if i == 0 {
				z.MoveTo(px, py)
			} else {
				z.LineTo(px, py)
			}
		}
		z.ClosePath()
	})
}

var polygons = map[string][][2]float64{
	"triangle": {{.5, 0}, {1, 1}, {0, 1}},
	"diamond":  {{.5, 0}, {1, .5}, {.5, 1}, {0, .5}},
	"hexagon":  {{.25, 0}, {.75, 0}, {1, .5}, {.75, 1}, {.25, 1}, {0, .5}},
	"arrow":    {{0, .3}, {.55, .3}, {.55, 0}, {1, .5}, {.55, 1}, {.55, .7}, {0, .7}},
	"cross":    {{.35, 0}, {.65, 0}, {.65, .35}, {1, .35}, {1, .65}, {.65, .65}, {.65, 1}, {.35, 1}, {.35, .65}, {0, .65}, {0, .35}, {.35, .35}},
}

func init() {
	var star, heart [][2]float64
	for i := 0; i < 10; i++ {
		r := .5
		if i%2 == 1 {
			r = .21
		}
		s, c := math.Sincos(float64(i)*math.Pi/5 - math.Pi/2)
		star = append(star, [2]float64{.5 + r*c/.951, .528 + r*s/.951})
	}
	for i := 0; i < 60; i++ {
		t := float64(i) / 30 * math.Pi
		y := 13*math.Cos(t) - 5*math.Cos(2*t) - 2*math.Cos(3*t) - math.Cos(4*t)
		heart = append(heart, [2]float64{.5 + math.Pow(math.Sin(t), 3)/2, (12 - y) / 29})
	}
	polygons["star"], polygons["heart"] = star, heart
}

// frameShape draws only the outline, t thick, inside the given box.
func frameShape(dst draw.Image, x, y, w, h, r, t float64, c color.Color) {
	b := area(dst, x, y, w, h)
	if b.Empty() {
		return
	}
	m, hole := image.NewAlpha(b), image.NewAlpha(b)
	shape(m, x, y, w, h, r, color.Opaque)
	shape(hole, x+t, y+t, w-2*t, h-2*t, math.Max(0, r-t), color.Opaque)
	addMask(m, hole, -1)
	draw.DrawMask(dst, b, image.NewUniform(c), image.Point{}, m, b.Min, draw.Over)
}

func addMask(m, o *image.Alpha, k float64) {
	for i, a := range o.Pix {
		if a != 0 {
			m.Pix[i] = uint8(clamp(float64(m.Pix[i])+k*float64(a), 0, 255))
		}
	}
}

func line(dst draw.Image, x1, y1, x2, y2, t float64, c color.Color) {
	dx, dy := x2-x1, y2-y1
	l := math.Hypot(dx, dy)
	if l == 0 {
		return
	}
	nx, ny := -dy/l*t/2, dx/l*t/2
	pen(dst, math.Min(x1, x2)-t, math.Min(y1, y2)-t, math.Abs(dx)+2*t, math.Abs(dy)+2*t, c, func(z *vector.Rasterizer, ox, oy float64) {
		z.MoveTo(f32(x1+nx+ox), f32(y1+ny+oy))
		z.LineTo(f32(x2+nx+ox), f32(y2+ny+oy))
		z.LineTo(f32(x2-nx+ox), f32(y2-ny+oy))
		z.LineTo(f32(x1-nx+ox), f32(y1-ny+oy))
		z.ClosePath()
	})
}

func box(x, y, w, h float64) image.Rectangle {
	return image.Rect(int(x), int(y), int(x+w), int(y+h))
}

// fill puts a picture into a box: covering it, whole, stretched or as tiles.
func fill(dst *image.RGBA, r image.Rectangle, src image.Image, how string) {
	b := src.Bounds()
	kx, ky := float64(r.Dx())/float64(b.Dx()), float64(r.Dy())/float64(b.Dy())
	switch how {
	case "stretch":
		xdraw.ApproxBiLinear.Scale(dst, r, src, b, draw.Over, nil)
	case "whole":
		k := math.Min(kx, ky)
		w, h := max(1, int(float64(b.Dx())*k)), max(1, int(float64(b.Dy())*k))
		x, y := r.Min.X+(r.Dx()-w)/2, r.Min.Y+(r.Dy()-h)/2
		xdraw.ApproxBiLinear.Scale(dst, image.Rect(x, y, x+w, y+h), src, b, draw.Over, nil)
	case "tile":
		for y := r.Min.Y; y < r.Max.Y; y += b.Dy() {
			for x := r.Min.X; x < r.Max.X; x += b.Dx() {
				draw.Draw(dst, image.Rect(x, y, x+b.Dx(), y+b.Dy()).Intersect(r), src, b.Min, draw.Over)
			}
		}
	default: // cover the box, cutting off what sticks out
		k := math.Max(kx, ky)
		w, h := float64(r.Dx())/k, float64(r.Dy())/k
		x, y := b.Min.X+int((float64(b.Dx())-w)/2), b.Min.Y+int((float64(b.Dy())-h)/2)
		xdraw.ApproxBiLinear.Scale(dst, r, src, image.Rect(x, y, x+max(1, int(w)), y+max(1, int(h))), draw.Over, nil)
	}
}

// inkOn picks dark or white text, whichever is easier to read on a color.
func inkOn(c color.RGBA) color.RGBA {
	if int(c.R)*299+int(c.G)*587+int(c.B)*114 > 150000 {
		return color.RGBA{29, 36, 51, 255}
	}
	return color.RGBA{255, 255, 255, 255}
}

// dial is a bar bent into a ring.
func dial(dst *image.RGBA, x, y, d, full float64, c color.RGBA) {
	r, t, rest := d/2, math.Max(3, d/8), hexColor("#808898")
	b := area(dst, x, y, d, d)
	for py := b.Min.Y; py < b.Max.Y; py++ {
		for px := b.Min.X; px < b.Max.X; px++ {
			dx, dy := float64(px)+.5-x-r, float64(py)+.5-y-r
			q := math.Hypot(dx, dy)
			a := clamp(r-q+.5, 0, 1) * clamp(q-(r-t)+.5, 0, 1)
			if a == 0 {
				continue
			}
			round := mod(math.Atan2(dx, -dy)/(2*math.Pi), 1)
			col := rest
			if round < full || full >= 1 {
				col = c
			} else {
				a *= .45
			}
			p := dst.Pix[dst.PixOffset(px, py):][:4]
			for k, v := range [4]uint8{col.R, col.G, col.B, 255} {
				p[k] = uint8(float64(p[k])*(1-a) + float64(v)*a + .5)
			}
		}
	}
}

// chart draws a list of numbers as a line or as bars.
func chart(dst *image.RGBA, it *Item, c color.RGBA) {
	shape(dst, it.X, it.Y, it.W, it.H, 6, color.NRGBA{128, 136, 152, 50})
	n := len(it.Nums)
	if n == 0 || it.W < 8 || it.H < 8 {
		return
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range it.Nums {
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	bars := it.Kind == "chart-bars"
	if bars {
		lo, hi = math.Min(lo, 0), math.Max(hi, 0)
	}
	if hi == lo {
		lo, hi = lo-1, hi+1
	}
	x, y, w, h := it.X+4, it.Y+4, it.W-8, it.H-8
	at := func(v float64) float64 { return y + h*(1-(v-lo)/(hi-lo)) }
	if bars {
		each := w / float64(n)
		gap := math.Min(3, each*.2)
		for i, v := range it.Nums {
			a, b := at(v), at(0)
			shape(dst, x+each*float64(i)+gap/2, math.Min(a, b), each-gap, math.Max(1, math.Abs(a-b)), 0, c)
		}
		return
	}
	for i := 1; i < n; i++ {
		k := w / float64(n-1)
		line(dst, x+k*float64(i-1), at(it.Nums[i-1]), x+k*float64(i), at(it.Nums[i]), 2.4, c)
	}
}

func gradient(img *image.RGBA, a, b color.RGBA, how string) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	var ramp [1025]color.RGBA
	for i := range ramp {
		ramp[i] = mix(a, b, float64(i)/1024)
	}
	for y := 0; y < h; y++ {
		v := (float64(y) + .5) / float64(h)
		for x := 0; x < w; x++ {
			u, t := (float64(x)+.5)/float64(w), v
			switch how {
			case "right":
				t = u
			case "diagonal":
				t = (u + v) / 2
			case "round":
				t = math.Min(1, math.Hypot(u-.5, v-.5)*1.42)
			}
			c := ramp[int(t*1024)]
			p := img.Pix[y*img.Stride+x*4:][:4]
			p[0], p[1], p[2], p[3] = c.R, c.G, c.B, 255
		}
	}
}

// blur softens a picture in place. Three quick passes of averaging look like a real blur.
func blur(pix []uint8, w, h, channels, r int) {
	for pass := 0; pass < 3; pass++ {
		blurLines(pix, w, h, channels, w*channels, channels, r)
		blurLines(pix, h, w, w*channels, channels, channels, r)
	}
}

// blurLines averages along count lines of n values. step leads to the next value, next to the next line.
func blurLines(pix []uint8, n, count, step, next, channels, r int) {
	if r < 1 || n < 2 {
		return
	}
	buf := make([]uint8, n)
	size := 2*r + 1
	for l := 0; l < count; l++ {
		for c := 0; c < channels; c++ {
			at := l*next + c
			for i := range buf {
				buf[i] = pix[at+i*step]
			}
			sum := 0
			for i := -r; i <= r; i++ {
				sum += int(buf[min(max(i, 0), n-1)])
			}
			for i := 0; i < n; i++ {
				pix[at+i*step] = uint8((sum + size/2) / size)
				sum += int(buf[min(i+r+1, n-1)]) - int(buf[max(i-r, 0)])
			}
		}
	}
}

// turn rotates a whole picture around a place.
func turn(img *image.RGBA, cx, cy, angle float64) *image.RGBA {
	s, c := math.Sincos(angle * deg)
	o := image.NewRGBA(img.Rect)
	xdraw.ApproxBiLinear.Transform(o, [6]float64{c, -s, cx - c*cx + s*cy, s, c, cy - s*cx - c*cy}, img, img.Rect, draw.Src, nil)
	return o
}

// outlineOf is the solid shape of a mini screen, shrunk by some pixels on every side.
func outlineOf(d *Design, by float64) *image.Alpha {
	m := image.NewAlpha(image.Rect(0, 0, d.W, d.H))
	w, h := float64(d.W)-2*by, float64(d.H)-2*by
	if w <= 0 || h <= 0 {
		return m
	}
	switch d.Shape {
	case "oval":
		shape(m, by, by, w, h, 1e6, color.Opaque)
	case "hexagon", "diamond", "heart", "star":
		poly(m, by, by, w, h, color.Opaque, polygons[d.Shape])
	case "cut":
		c := math.Min(math.Max(d.Round, 6)*.9, math.Min(w, h)/2)
		x, y := c/w, c/h
		poly(m, by, by, w, h, color.Opaque, [][2]float64{{x, 0}, {1 - x, 0}, {1, y}, {1, 1 - y}, {1 - x, 1}, {x, 1}, {0, 1 - y}, {0, y}})
	case "bubble": // a speech bubble with its tail at the lower left
		tail := math.Min(24, float64(d.H)/4)
		shape(m, by, by, w, h-tail, math.Max(0, d.Round-by), color.Opaque)
		over := image.NewAlpha(m.Rect)
		foot := by + h - tail - 2
		poly(over, float64(d.W)*.14+by, foot, math.Max(1, tail*1.5-2*by), tail+2-by, color.Opaque, [][2]float64{{0, 0}, {1, 0}, {.05, 1}})
		addMask(m, over, 1)
	default:
		shape(m, by, by, w, h, math.Max(0, d.Round-by), color.Opaque)
	}
	return m
}

type edgeKey struct {
	w, h          int
	round, border float64
	shape, style  string
}

type edges struct{ cut, line *image.Alpha }

var edgeCache struct {
	sync.Mutex
	m map[edgeKey]*edges
}

// edgesOf works out the shape of a mini screen and its border, once for each size.
func edgesOf(d *Design) *edges {
	k := edgeKey{d.W, d.H, d.Round, d.Border, d.Shape, d.BorderStyle}
	edgeCache.Lock()
	defer edgeCache.Unlock()
	if e := edgeCache.m[k]; e != nil {
		return e
	}
	e := &edges{}
	if d.Round > 0 || d.Shape != "" {
		e.cut = outlineOf(d, 0)
	}
	if d.Border > 0 {
		e.line = outlineOf(d, 0)
		if d.BorderStyle == "glow" { // rings that fade towards the inside
			clear(e.line.Pix)
			steps := int(math.Min(24, d.Border*2)) + 1
			for s := 0; s < steps; s++ {
				ring := outlineOf(d, d.Border*2*float64(s)/float64(steps))
				addMask(ring, outlineOf(d, d.Border*2*float64(s+1)/float64(steps)), -1)
				addMask(e.line, ring, math.Pow(1-float64(s)/float64(steps), 1.6))
			}
		} else {
			addMask(e.line, outlineOf(d, d.Border), -1)
		}
		switch d.BorderStyle {
		case "double":
			band := outlineOf(d, d.Border/3)
			addMask(band, outlineOf(d, d.Border*2/3), -1)
			addMask(e.line, band, -1)
		case "dashed", "dotted":
			gap := math.Max(4, d.Border*2.5)
			if d.BorderStyle == "dotted" {
				gap = math.Max(2, d.Border)
			}
			for y := 0; y < d.H; y++ {
				for x := 0; x < d.W; x++ {
					p := x
					if min(x, d.W-1-x) < min(y, d.H-1-y) { // measure along the nearest side
						p = y
					}
					if mod(float64(p), gap*2) >= gap*1.15 {
						e.line.Pix[y*e.line.Stride+x] = 0
					}
				}
			}
		}
	}
	if len(edgeCache.m) >= 40 || edgeCache.m == nil {
		edgeCache.m = map[edgeKey]*edges{}
	}
	edgeCache.m[k] = e
	return e
}

// trimEdge draws the border and cuts the mini screen to its shape.
func trimEdge(img *image.RGBA, d *Design) {
	e := edgesOf(d)
	if e.line != nil {
		draw.DrawMask(img, img.Rect, image.NewUniform(hexColor(d.BorderColor)), image.Point{}, e.line, image.Point{}, draw.Over)
	}
	if e.cut != nil {
		for i, a := range e.cut.Pix {
			if a != 255 {
				p := img.Pix[i*4:][:4]
				for k := range p {
					p[k] = uint8(int(p[k]) * int(a) / 255)
				}
			}
		}
	}
}
