package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// Shot is a picture of the screen: 4 bytes per pixel (blue, green, red, unused).
// X0, Y0 is where its top-left corner sits on the desktop.
type Shot struct {
	X0, Y0, W, H int
	Pix          []byte
}

// Match is where an image was found. X, Y is its middle, in desktop coordinates.
type Match struct {
	X, Y  int
	Score float64 // 0 to 1
}

// plane is a picture at a reduced size, three values per cell.
type plane struct {
	w, h int
	px   []uint8
}

// patch is the wanted image at one reduced size, ready to be compared.
type patch struct {
	w, h int
	d    []float32  // values minus the channel average
	mean [3]float64 // channel averages
	ss   float64    // sum of squares of d
}

// Needle is the image to look for.
type Needle struct {
	W, H int
	full plane
	top  int                  // the largest shrink factor, a power of two
	p    map[int][2][2]*patch // by shrink factor, then by half-cell shift down and right
}

const flatVar = 9 // a picture with less variance than this is one plain color

func DecodeNeedle(dataURL string) (*Needle, error) {
	i := strings.Index(dataURL, ",")
	if i < 0 {
		return nil, errors.New("no image chosen")
	}
	raw, err := base64.StdEncoding.DecodeString(dataURL[i+1:])
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	if b.Dx() < 4 || b.Dy() < 4 {
		return nil, errors.New("the image is too small")
	}
	pl := plane{b.Dx(), b.Dy(), make([]uint8, b.Dx()*b.Dy()*3)}
	k := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			pl.px[k], pl.px[k+1], pl.px[k+2] = uint8(r>>8), uint8(g>>8), uint8(bl>>8)
			k += 3
		}
	}
	return newNeedle(pl), nil
}

func newNeedle(pl plane) *Needle {
	n := &Needle{W: pl.w, H: pl.h, full: pl, top: 1, p: map[int][2][2]*patch{}}
	for f := 2; f <= 16; f *= 2 { // shrink only while enough detail is left to recognize it
		if w, h := pl.w/f, pl.h/f; min(w, h) < 6 || w*h < 80 {
			break
		}
		n.top = f
	}
	for f := n.top; f >= 1; f /= 2 {
		var set [2][2]*patch
		for sy := 0; sy < 2; sy++ {
			for sx := 0; sx < 2; sx++ {
				if f == 1 && sx+sy > 0 {
					continue
				}
				set[sy][sx] = newPatch(shrink(pl, f, sx*f/2, sy*f/2))
			}
		}
		n.p[f] = set
	}
	return n
}

// shrink averages f by f squares, skipping the first ox columns and oy rows.
func shrink(s plane, f, ox, oy int) plane {
	if f == 1 {
		return s
	}
	w, h := (s.w-ox)/f, (s.h-oy)/f
	o := plane{w, h, make([]uint8, w*h*3)}
	half := uint32(f * f / 2)
	split(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := 0; x < w; x++ {
				var r, g, b uint32
				for j := 0; j < f; j++ {
					i := ((oy+y*f+j)*s.w + ox + x*f) * 3
					row := s.px[i : i+f*3]
					for k := 0; k+2 < len(row); k += 3 {
						r += uint32(row[k])
						g += uint32(row[k+1])
						b += uint32(row[k+2])
					}
				}
				i := (y*w + x) * 3
				a := uint32(f * f)
				o.px[i], o.px[i+1], o.px[i+2] = uint8((r+half)/a), uint8((g+half)/a), uint8((b+half)/a)
			}
		}
	})
	return o
}

func newPatch(s plane) *patch {
	p := &patch{w: s.w, h: s.h, d: make([]float32, len(s.px))}
	n := float64(s.w * s.h)
	for i, v := range s.px {
		p.mean[i%3] += float64(v)
	}
	for c := range p.mean {
		p.mean[c] /= n
	}
	for i, v := range s.px {
		d := float64(v) - p.mean[i%3]
		p.d[i] = float32(d)
		p.ss += d * d
	}
	return p
}

// split shares rows between processor cores, leaving some for everything else.
func split(n int, fn func(a, b int)) {
	k := max(1, min(8, runtime.NumCPU()/2+1))
	if n < 32 {
		k = 1
	}
	var wg sync.WaitGroup
	for i := 0; i < k; i++ {
		wg.Add(1)
		go func(a, b int) { defer wg.Done(); fn(a, b) }(n*i/k, n*(i+1)/k)
	}
	wg.Wait()
}

// sums holds running totals, so the average and variance of any rectangle are instant.
type sums struct {
	w  int
	s  [3][]uint32
	sq []uint64
}

func newSums(p plane) *sums {
	w := p.w + 1
	t := &sums{w: w, sq: make([]uint64, w*(p.h+1))}
	for c := range t.s {
		t.s[c] = make([]uint32, w*(p.h+1))
	}
	k := 0
	for y := 1; y <= p.h; y++ {
		var r [3]uint32
		var q uint64
		for x := 1; x <= p.w; x++ {
			i := y*w + x
			for c := 0; c < 3; c++ {
				v := uint32(p.px[k])
				k++
				r[c] += v
				q += uint64(v * v)
				t.s[c][i] = t.s[c][i-w] + r[c]
			}
			t.sq[i] = t.sq[i-w] + q
		}
	}
	return t
}

// compare scores how alike the patch and the picture are at cell gx, gy, from 0 to 1.
// The pattern counts most; a different overall color or brightness lowers the score.
// With running totals t most places are ruled out at once. Without them it adds up the place itself.
func compare(p *patch, s plane, t *sums, gx, gy int) float64 {
	if gx < 0 || gy < 0 || gx+p.w > s.w || gy+p.h > s.h {
		return 0
	}
	n := float64(p.w * p.h)
	var sum [3]float64
	var ss, dot float64
	if t != nil {
		a, b := gy*t.w+gx, (gy+p.h)*t.w+gx
		ss = float64(t.sq[b+p.w] - t.sq[b] - t.sq[a+p.w] + t.sq[a])
		for c := range sum {
			sum[c] = float64(t.s[c][b+p.w] - t.s[c][b] - t.s[c][a+p.w] + t.s[c][a])
		}
	} else {
		var u [3]uint32
		var q uint64
		for y := 0; y < p.h; y++ {
			i := ((gy+y)*s.w + gx) * 3
			row := s.px[i : i+p.w*3]
			d := p.d[y*p.w*3:][:len(row)]
			var e float32
			var w uint32
			for k := 0; k+2 < len(row); k += 3 {
				r, g, b := uint32(row[k]), uint32(row[k+1]), uint32(row[k+2])
				u[0] += r
				u[1] += g
				u[2] += b
				w += r*r + g*g + b*b
				e += d[k]*float32(r) + d[k+1]*float32(g) + d[k+2]*float32(b)
			}
			q += uint64(w)
			dot += float64(e)
		}
		ss = float64(q)
		sum = [3]float64{float64(u[0]), float64(u[1]), float64(u[2])}
	}
	off := 0.0
	for c := range sum {
		m := sum[c] / n
		ss -= m * m * n
		off += math.Abs(m-p.mean[c]) / 3
	}
	color := 1 - math.Max(0, off-6)/110
	if color <= 0 {
		return 0
	}
	pv, sv := p.ss/n, ss/n
	if pv < flatVar { // a plain color can only match a plain color
		return color * math.Max(0, 1-math.Max(0, sv-pv)/200)
	}
	if sv < pv/8 || sv > pv*8 {
		return 0
	}
	if t != nil {
		for y := 0; y < p.h; y++ {
			i := ((gy+y)*s.w + gx) * 3
			row := s.px[i : i+p.w*3]
			d := p.d[y*p.w*3:][:len(row)]
			var e float32
			for k := 0; k+2 < len(row); k += 3 {
				e += d[k]*float32(row[k]) + d[k+1]*float32(row[k+1]) + d[k+2]*float32(row[k+2])
			}
			dot += float64(e)
		}
	}
	return color * math.Max(0, dot/math.Sqrt(p.ss*ss))
}

type spot struct {
	x, y  int
	score float64
}

// keepBest returns the strongest spots, at most one per neighborhood.
func keepBest(in []spot, n, dx, dy int) []spot {
	sort.Slice(in, func(i, j int) bool { return in[i].score > in[j].score })
	var out []spot
next:
	for _, s := range in {
		for _, o := range out {
			if abs(s.x-o.x) < dx && abs(s.y-o.y) < dy {
				continue next
			}
		}
		if out = append(out, s); len(out) == n {
			break
		}
	}
	return out
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// Find lists the places that look most like the image, best first.
// It searches a small version of the screen, then zooms in on the best places.
func Find(shot Shot, n *Needle) []Match {
	if n.W > shot.W || n.H > shot.H {
		return nil
	}
	pl := plane{shot.W, shot.H, make([]uint8, shot.W*shot.H*3)}
	split(shot.H, func(a, b int) {
		k := a * shot.W * 3
		for i := a * shot.W * 4; i < b*shot.W*4; i += 4 {
			pl.px[k], pl.px[k+1], pl.px[k+2] = shot.Pix[i+2], shot.Pix[i+1], shot.Pix[i]
			k += 3
		}
	})
	planes, tot := map[int]plane{1: pl}, map[int]*sums{}
	for f := 2; f <= n.top; f *= 2 {
		planes[f] = shrink(planes[f/2], 2, 0, 0)
	}
	var mu sync.Mutex
	tot[n.top] = newSums(planes[n.top]) // only the first pass looks everywhere

	// at scores the image with its top-left corner at pixel x, y (a multiple of f/2).
	at := func(f, x, y int) float64 {
		gx, gy := (x+f-1)/f, (y+f-1)/f
		sx, sy := 0, 0
		if gx*f != x {
			sx = 1
		}
		if gy*f != y {
			sy = 1
		}
		return compare(n.p[f][sy][sx], planes[f], tot[f], gx, gy)
	}
	f := n.top
	step := max(1, f/2)
	rows := (shot.H-n.H)/step + 1
	cols := (shot.W-n.W)/step + 1
	var all []spot
	split(rows, func(a, b int) {
		var mine []spot
		for r := a; r < b; r++ {
			for c := 0; c < cols; c++ {
				if s := at(f, c*step, r*step); s > 0.3 {
					mine = append(mine, spot{c * step, r * step, s})
				}
			}
			if len(mine) > 4000 { // busy screen: keep only the promising ones
				mine = keepBest(mine, 200, f, f)
			}
		}
		mu.Lock()
		all = append(all, mine...)
		mu.Unlock()
	})
	keep := 60
	best := keepBest(all, keep, f, f)
	for f > 1 {
		f /= 2
		step = max(1, f/2)
		keep = max(16, keep/2)
		out := make([]spot, len(best))
		split(len(best), func(a, b int) {
			for i := a; i < b; i++ {
				o := spot{score: -1}
				for dy := -2 * f; dy <= 2*f; dy += step {
					for dx := -2 * f; dx <= 2*f; dx += step {
						x, y := best[i].x+dx, best[i].y+dy
						if x < 0 || y < 0 || x+n.W > shot.W || y+n.H > shot.H {
							continue
						}
						if s := at(f, x, y); s > o.score {
							o = spot{x, y, s}
						}
					}
				}
				if f == 1 && n.top > 1 {
					// Fine edges shift when a program redraws at a slightly different spot
					// or size, so the slightly blurred comparison may vouch for the match too.
					o.score = math.Max(o.score, at(2, o.x, o.y))
				}
				out[i] = o
			}
		})
		best = keepBest(out, keep, max(2, f), max(2, f))
	}
	best = keepBest(best, 16, max(2, n.W/2), max(2, n.H/2))
	res := make([]Match, len(best))
	for i, s := range best {
		res[i] = Match{shot.X0 + s.x + n.W/2, shot.Y0 + s.y + n.H/2, math.Min(1, s.score)}
	}
	return res
}
