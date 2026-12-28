package main

import (
	"math"
	"sort"
)

// This file follows small details from one picture to the next, for 3D tracking.

// view is one small gray picture, together with half-size copies of itself.
type view struct {
	w, h int
	px   []float32
	half *view
}

func newView(w, h int, px []float32) *view {
	v := &view{w: w, h: h, px: px}
	if w >= 64 && h >= 32 {
		hw, hh := w/2, h/2
		o := make([]float32, hw*hh)
		for y := 0; y < hh; y++ {
			a, b := px[2*y*w:], px[(2*y+1)*w:]
			for x := 0; x < hw; x++ {
				o[y*hw+x] = (a[2*x] + a[2*x+1] + b[2*x] + b[2*x+1]) / 4
			}
		}
		v.half = newView(hw, hh, o)
	}
	return v
}

func (v *view) at(x, y float64) (float64, bool) {
	i, j := int(math.Floor(x)), int(math.Floor(y))
	if i < 0 || j < 0 || i+1 >= v.w || j+1 >= v.h {
		return 0, false
	}
	u, w := float32(x-float64(i)), float32(y-float64(j))
	p := v.px[j*v.w+i:]
	q := v.px[(j+1)*v.w+i:]
	return float64((p[0]*(1-u)+p[1]*u)*(1-w) + (q[0]*(1-u)+q[1]*u)*w), true
}

const patchR = 4 // details are squares of 9 by 9 pixels

// follow finds where the detail at x, y in a went in b, starting from a guess.
func follow(a, b *view, x, y, gx, gy float64) (float64, float64, bool) {
	type level struct{ a, b *view }
	var ls []level
	for p, q := a, b; p != nil && len(ls) < 4; p, q = p.half, q.half {
		ls = append(ls, level{p, q})
	}
	scale := math.Pow(2, float64(len(ls)-1))
	dx, dy := (gx-x)/scale, (gy-y)/scale
	good := false
	for l := len(ls) - 1; l >= 0; l-- {
		k := math.Pow(2, float64(l))
		px, py := (x+.5)/k-.5, (y+.5)/k-.5
		ndx, ndy, ok := nudge(ls[l].a, ls[l].b, px, py, dx, dy)
		if ok {
			dx, dy = ndx, ndy
		}
		if l == 0 {
			good = ok
			break
		}
		dx, dy = dx*2, dy*2
	}
	return x + dx, y + dy, good
}

func nudge(a, b *view, x, y, dx, dy float64) (float64, float64, bool) {
	const n = 2*patchR + 1
	var t, gx, gy [n * n]float64
	var xx, xy, yy float64
	k := 0
	for j := -patchR; j <= patchR; j++ {
		for i := -patchR; i <= patchR; i++ {
			u, v := x+float64(i), y+float64(j)
			c, ok := a.at(u, v)
			l, ok1 := a.at(u-1, v)
			r, ok2 := a.at(u+1, v)
			o, ok3 := a.at(u, v-1)
			p, ok4 := a.at(u, v+1)
			if !(ok && ok1 && ok2 && ok3 && ok4) {
				return dx, dy, false
			}
			t[k], gx[k], gy[k] = c, (r-l)/2, (p-o)/2
			xx += gx[k] * gx[k]
			xy += gx[k] * gy[k]
			yy += gy[k] * gy[k]
			k++
		}
	}
	det := xx*yy - xy*xy
	if small := (xx + yy - math.Sqrt((xx-yy)*(xx-yy)+4*xy*xy)) / 2; small < 14 || det == 0 {
		return dx, dy, false
	}
	x0, y0 := dx, dy
	for it := 0; it < 14; it++ {
		var ex, ey, mean, diff float64
		var d [n * n]float64
		k = 0
		for j := -patchR; j <= patchR; j++ {
			for i := -patchR; i <= patchR; i++ {
				c, ok := b.at(x+dx+float64(i), y+dy+float64(j))
				if !ok {
					return x0, y0, false
				}
				d[k] = t[k] - c
				mean += d[k]
				k++
			}
		}
		mean /= n * n // a change in brightness is not movement
		for k, v := range d {
			v -= mean
			ex += v * gx[k]
			ey += v * gy[k]
			diff += math.Abs(v)
		}
		sx, sy := (yy*ex-xy*ey)/det, (xx*ey-xy*ex)/det
		dx, dy = dx+sx, dy+sy
		if math.Hypot(dx-x0, dy-y0) > 9 {
			return x0, y0, false
		}
		if sx*sx+sy*sy < 0.0004 {
			return dx, dy, diff/(n*n) < 14
		}
	}
	return dx, dy, true
}

type corner struct {
	x, y  float64
	score float64
}

// corners finds details that are easy to recognize: at most one in each cell that isn't taken.
func corners(v *view, cell int, taken func(cx, cy int) bool) []corner {
	w, h := v.w, v.h
	var out []corner
	const m = patchR + 3
	for cy := 0; cy*cell < h; cy++ {
		for cx := 0; cx*cell < w; cx++ {
			if taken(cx, cy) {
				continue
			}
			best := corner{score: 70}
			for y := max(m, cy*cell); y < min(h-m, (cy+1)*cell); y += 1 {
				for x := max(m, cx*cell); x < min(w-m, (cx+1)*cell); x += 1 {
					i := y*w + x
					// A quick look first: a detail has to stand out both ways.
					if a, b := v.px[i+2]-v.px[i-2], v.px[i+2*w]-v.px[i-2*w]; a*a+b*b < 20 {
						continue
					}
					var xx, xy, yy float32
					for j := -2; j <= 2; j++ {
						for k := -2; k <= 2; k++ {
							o := i + j*w + k
							a, b := v.px[o+1]-v.px[o-1], v.px[o+w]-v.px[o-w]
							xx, xy, yy = xx+a*a, xy+a*b, yy+b*b
						}
					}
					s := float64(xx+yy) - math.Sqrt(float64((xx-yy)*(xx-yy)+4*xy*xy))
					if s > best.score {
						best = corner{float64(x), float64(y), s}
					}
				}
			}
			if best.x > 0 {
				out = append(out, best)
			}
		}
	}
	return out
}

// slide guesses how far the whole picture moved, in pixels, by laying small copies over each other.
func slide(a, b *view) (float64, float64) {
	k := 1.0
	for a.half != nil && a.w > 100 {
		a, b, k = a.half, b.half, k*2
	}
	w, h := a.w, a.h
	best, bx, by, still := math.Inf(1), 0, 0, 0.0
	try := func(dx, dy, step int) {
		var sum float32
		n := 0
		for y := max(2, 2-dy); y < min(h-2, h-2-dy); y += step {
			p, q := a.px[y*w:], b.px[(y+dy)*w:]
			for x := max(2, 2-dx); x < min(w-2, w-2-dx); x += step {
				d := p[x] - q[x+dx]
				if d < 0 {
					d = -d
				}
				sum += min(d, 40)
				n++
			}
		}
		if n == 0 {
			return
		}
		// Prefer small movements when nothing speaks for a large one.
		if s := float64(sum)/float64(n) + 0.02*math.Hypot(float64(dx), float64(dy)); s < best {
			best, bx, by = s, dx, dy
		}
		if dx == 0 && dy == 0 {
			still = float64(sum) / float64(n)
		}
	}
	for dy := -h / 4; dy <= h/4; dy += 2 {
		for dx := -w / 3; dx <= w/3; dx += 2 {
			try(dx, dy, 2)
		}
	}
	if best > .75*still { // nearly as good without moving, such as in front of a plain wall
		return 0, 0
	}
	cx, cy := bx, by
	best = math.Inf(1)
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			try(cx+dx, cy+dy, 1)
		}
	}
	return float64(bx) * k, float64(by) * k
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return s[len(s)/2]
}
