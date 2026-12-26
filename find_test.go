package main

import (
	"fmt"
	"image"
	"image/png"
	"math/rand"
	"os"
	"testing"
	"time"
)

// scene draws a busy fake desktop: panels, text-like marks and noise.
func scene(w, h int, seed int64) Shot {
	r := rand.New(rand.NewSource(seed))
	s := Shot{X0: -100, Y0: 20, W: w, H: h, Pix: make([]byte, w*h*4)}
	rect := func(x, y, rw, rh int, c [3]byte) {
		for j := max(0, y); j < min(h, y+rh); j++ {
			for i := max(0, x); i < min(w, x+rw); i++ {
				copy(s.Pix[(j*w+i)*4:], c[:])
			}
		}
	}
	col := func() [3]byte { return [3]byte{byte(r.Intn(256)), byte(r.Intn(256)), byte(r.Intn(256))} }
	rect(0, 0, w, h, [3]byte{240, 240, 240})
	for i := 0; i < 60; i++ {
		rect(r.Intn(w), r.Intn(h), 40+r.Intn(400), 20+r.Intn(200), col())
	}
	for i := 0; i < 9000; i++ {
		rect(r.Intn(w), r.Intn(h), 1+r.Intn(9), 1+r.Intn(3), col())
	}
	return s
}

func cut(s Shot, x, y, w, h int) plane {
	p := plane{w, h, make([]uint8, w*h*3)}
	for j := 0; j < h; j++ {
		for i := 0; i < w; i++ {
			q := s.Pix[((y+j)*s.W+x+i)*4:]
			k := (j*w + i) * 3
			p.px[k], p.px[k+1], p.px[k+2] = q[2], q[1], q[0]
		}
	}
	return p
}

func alter(s Shot, f func(v float64, i int) float64) Shot {
	o := s
	o.Pix = make([]byte, len(s.Pix))
	for i, v := range s.Pix {
		o.Pix[i] = byte(max(0, min(255, f(float64(v), i))))
	}
	return o
}

func rescale(p plane, k float64) plane {
	o := plane{int(float64(p.w)*k + .5), int(float64(p.h)*k + .5), nil}
	o.px = make([]uint8, o.w*o.h*3)
	for y := 0; y < o.h; y++ {
		for x := 0; x < o.w; x++ {
			fx, fy := max(0, (float64(x)+.5)/k-.5), max(0, (float64(y)+.5)/k-.5)
			x0, y0 := min(int(fx), p.w-1), min(int(fy), p.h-1)
			x1, y1 := min(x0+1, p.w-1), min(y0+1, p.h-1)
			ax, ay := fx-float64(x0), fy-float64(y0)
			for c := 0; c < 3; c++ {
				g := func(a, b int) float64 { return float64(p.px[(b*p.w+a)*3+c]) }
				o.px[(y*o.w+x)*3+c] = uint8(g(x0, y0)*(1-ax)*(1-ay) + g(x1, y0)*ax*(1-ay) + g(x0, y1)*(1-ax)*ay + g(x1, y1)*ax*ay + .5)
			}
		}
	}
	return o
}

func TestFind(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	base := scene(1920, 1080, 1)
	other := scene(1920, 1080, 2)
	noisy := alter(base, func(v float64, _ int) float64 { return v + r.NormFloat64()*14 })
	bright := alter(base, func(v float64, _ int) float64 { return v*0.9 + 18 })
	for _, sz := range [][2]int{{12, 12}, {24, 24}, {40, 32}, {90, 30}, {200, 120}, {400, 60}} {
		w, h := sz[0], sz[1]
		worst := map[string]float64{}
		see := func(name string, s float64, low bool) {
			if v, ok := worst[name]; !ok || (low && s < v) || (!low && s > v) {
				worst[name] = s
			}
		}
		var took time.Duration
		for i := 0; i < 5; i++ {
			x, y := r.Intn(1920-w), r.Intn(1080-h)
			p := cut(base, x, y, w, h)
			n := newNeedle(p)
			if m := Find(base, n); n.p[1][0][0].ss/float64(w*h) < 600 || len(m) > 1 && m[1].Score > 0.9 {
				i-- // a plain or repeated piece has no single right answer
				continue
			}
			for name, s := range map[string]Shot{"exact": base, "noise": noisy, "bright": bright} {
				t0 := time.Now()
				m := Find(s, n)
				took += time.Since(t0)
				if len(m) == 0 || abs(m[0].X-(x+w/2-100)) > 1 || abs(m[0].Y-(y+h/2+20)) > 1 {
					t.Errorf("%dx%d %s: not at the right spot: %v", w, h, name, m)
					continue
				}
				see(name, m[0].Score, true)
			}
			if m := Find(other, n); len(m) > 0 {
				see("absent", m[0].Score, false)
			}
			for _, k := range []float64{0.95, 1.05} {
				if m := Find(base, newNeedle(rescale(p, k))); len(m) > 0 && abs(m[0].X-(x+w/2-100)) < 6 {
					see("resized", m[0].Score, true)
				} else {
					see("resized", 0, true)
				}
			}
		}
		fmt.Printf("%3dx%-3d avg %3dms", w, h, took.Milliseconds()/15)
		for _, k := range []string{"exact", "noise", "bright", "resized", "absent"} {
			fmt.Printf("  %s %.2f", k, worst[k])
		}
		fmt.Println()
		if worst["exact"] < 0.99 || worst["noise"] < 0.8 || worst["bright"] < 0.8 {
			t.Errorf("%dx%d scores too low: %v", w, h, worst)
		}
	}
}

// A plain area must not pass for a mostly plain button.
func TestPlainAreaIsNoMatch(t *testing.T) {
	s := Shot{W: 800, H: 600, Pix: make([]byte, 800*600*4)}
	for i := range s.Pix {
		s.Pix[i] = 255
	}
	p := cut(s, 0, 0, 60, 30)
	for x := 20; x < 40; x++ {
		copy(p.px[(15*60+x)*3:], []uint8{0, 0, 0})
	}
	if m := Find(s, newNeedle(p)); len(m) > 0 && m[0].Score > 0.3 {
		t.Error("blank screen matched", m[0])
	}
}

// Runs against a real screenshot when one is given.
func TestRealShot(t *testing.T) {
	f, err := os.Open(os.Getenv("SHOT"))
	if err != nil {
		t.Skip()
	}
	img, _ := png.Decode(f)
	b := img.Bounds()
	s := Shot{W: b.Dx(), H: b.Dy(), Pix: make([]byte, b.Dx()*b.Dy()*4)}
	for y := 0; y < s.H; y++ {
		for x := 0; x < s.W; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			copy(s.Pix[(y*s.W+x)*4:], []byte{byte(bl >> 8), byte(g >> 8), byte(r >> 8), 0})
		}
	}
	for name, r := range map[string]image.Rectangle{"start": image.Rect(1096, 10, 1228, 56), "word": image.Rect(886, 24, 922, 42), "trash": image.Rect(888, 645, 934, 703)} {
		p := cut(s, r.Min.X, r.Min.Y, r.Dx(), r.Dy())
		t0 := time.Now()
		m := Find(s, newNeedle(p))
		for i, k := range []float64{0.9, 0.95, 1.05, 1.1} {
			if q := Find(s, newNeedle(rescale(p, k))); len(q) > 0 {
				fmt.Print(i, " ", k, " ", q[0], "; ")
			}
		}
		fmt.Println(name, r.Min.Add(r.Size().Div(2)), m[:min(3, len(m))], time.Since(t0))
	}
}
