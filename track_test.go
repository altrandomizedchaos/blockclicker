package main

import (
	"fmt"
	"math"
	"testing"
	"time"
)

// maze is a made-up 3D world to test tracking with: a room with boxes in it.
type maze struct{ boxes [][6]float64 } // x0 y0 z0 x1 y1 z1

func newMaze() *maze {
	return &maze{[][6]float64{
		{-4, 1.6, -3, 14, 2, 20}, {-4, -1.6, -3, 14, -1.4, 20}, // floor and ceiling
		{-4.4, -2, -3, -4, 2, 20}, {14, -2, -3, 14.4, 2, 20}, {-4, -2, 20, 14, 2, 20.4}, {-4, -2, -3.4, 14, 2, -3},
		{1.5, .4, 4, 3, 1.6, 5.5}, {-3, -.4, 7, -1.8, 1.6, 8.5}, {4, .2, 14, 6, 1.6, 16}, {8, -1.4, 9, 9, 1.6, 10},
	}}
}

func (m *maze) hit(p, d vec) (float64, vec, int) {
	best, which := math.Inf(1), -1
	for i, b := range m.boxes {
		lo, hi := 0.0, math.Inf(1)
		for k := 0; k < 3; k++ {
			a, c := (b[k]-p[k])/d[k], (b[k+3]-p[k])/d[k]
			lo, hi = math.Max(lo, math.Min(a, c)), math.Min(hi, math.Max(a, c))
		}
		if lo < hi && lo > 1e-6 && lo < best {
			best, which = lo, i
		}
	}
	return best, p.add(d, best), which
}

func (m *maze) blocked(p vec) bool {
	for _, b := range m.boxes[2:] {
		if p[0] > b[0]-.3 && p[0] < b[3]+.3 && p[2] > b[2]-.3 && p[2] < b[5]+.3 {
			return true
		}
	}
	return false
}

func (m *maze) draw(p pose, w, h int, fov float64) (gray []float32, rgb []uint8) {
	gray, rgb = make([]float32, w*h), make([]uint8, w*h*3)
	e, f := p.eye(), float64(w)/2/math.Tan(fov/2*deg)
	split(h, func(a, b int) {
		for y := a; y < b; y++ {
			for x := 0; x < w; x++ {
				d := e.out(vec{(float64(x) + .5 - float64(w)/2) / f, (float64(y) + .5 - float64(h)/2) / f, 1})
				t, q, i := m.hit(p.P, d)
				k, near := 0, 9.0 // the side that was hit decides how the picture lies on it
				for n := 0; n < 3; n++ {
					if g := math.Min(math.Abs(q[n]-m.boxes[max(i, 0)][n]), math.Abs(q[n]-m.boxes[max(i, 0)][n+3])); g < near {
						k, near = n, g
					}
				}
				qa, qb := q[(k+1)%3], q[(k+2)%3]
				id := uint32(i*3 + k)
				u := noise(qa*3, qb*3, id)*.4 + noise(qa*11, qb*11, id)*.3 + noise(qa*31, qb*31, id)*.2 + hash(int(math.Floor(qa*2)), int(math.Floor(qb*2)), id)*.4
				c := hx([]uint32{0x8a7a5a, 0xb0b0b8, 0x9a5a4a, 0x4a7a9a, 0x6a9a5a, 0x9a8a4a, 0xc08040, 0x4080c0, 0xa050a0, 0x50a090}[max(i, 0)]).times((.35 + u*.75) / (1 + t*.02))
				o := y*w + x
				rgb[o*3], rgb[o*3+1], rgb[o*3+2] = byte8(c.r), byte8(c.g), byte8(c.b)
			}
		}
	})
	for y := h - 26; y < h-6; y++ { // a health bar that never moves
		for x := 14; x < 90; x++ {
			v := uint8(40 + (x/5%2)*160)
			o := y*w + x
			rgb[o*3], rgb[o*3+1], rgb[o*3+2] = v, 30, 30
		}
	}
	for i := range gray {
		gray[i] = float32(rgb[i*3])*.3 + float32(rgb[i*3+1])*.59 + float32(rgb[i*3+2])*.11
	}
	return
}

type leg struct {
	secs, yaw, pitch float64 // turning in degrees a second
	keys             uint8
}

// walk plays a player's input in the maze and returns the true path and what tracking made of it.
func walk(m *maze, legs []leg, fps, speed float64, each func(s *Shape, true_ pose, l int)) *Shape {
	s := NewShape(TrackOptions{Fov: 90, Speed: 4.3})
	const w, h = 320, 180
	p, v, t := pose{}, vec{}, 0.0
	var busy time.Duration
	n := 0
	for i, l := range legs {
		for k := 0; k < int(l.secs*fps); k++ {
			g, c := m.draw(p, w, h, 90)
			t0 := time.Now()
			s.Look(t, w, h, g, c, l.keys)
			busy += time.Since(t0)
			n++
			if each != nil {
				each(s, p, i)
			}
			t += 1 / fps
			for q := 0; q < 10; q++ { // the game itself runs smoother than the tracking
				dt := 1 / fps / 10
				d, sp := s.heading(p, l.keys)
				sp *= speed
				for c := range v {
					v[c] += (d[c]*sp - v[c]) * (1 - math.Exp(-dt/.09))
				}
				if o := p.P.add(vec{v[0], 0, 0}, dt); !m.blocked(o) {
					p.P = o
				}
				if o := p.P.add(vec{0, 0, v[2]}, dt); !m.blocked(o) {
					p.P = o
				}
				p.Yaw += l.yaw * deg * dt
				p.Pitch += l.pitch * deg * dt
			}
		}
	}
	fmt.Printf("%d pictures, %.1f ms each\n", n, busy.Seconds()*1000/float64(n))
	return s
}

// TestTrack walks through the room and ends against the wall at the far end.
func TestTrack(t *testing.T) {
	m := newMaze()
	legs := []leg{
		{.5, 0, 0, 0}, {.8, 0, 0, keyForward}, {.8, 60, 0, keyForward}, {1.6, 0, 0, keyForward}, {.5, 0, 0, 0}, {1, -80, 0, 0}, {.8, 0, 0, keyForward}, {.5, 0, -30, 0},
		{.5, 0, 30, 0}, {.6, 0, 0, keyLeft}, {1, 0, 0, keyRight}, {.8, 0, 0, keyBack}, {1, 35, 0, 0}, {3.5, 0, 0, keyForward}, {.4, 0, 0, 0},
	}
	off, turn, bumped := 0.0, 0.0, 0
	s := walk(m, legs, 18, 1, func(s *Shape, p pose, l int) {
		off = math.Max(off, s.pose.P.sub(p.P).len())
		turn = math.Max(turn, math.Abs(s.pose.Yaw-p.Yaw)/deg)
		if s.Blocked {
			if bumped++; l < 13 {
				t.Errorf("thought it was blocked in part %d", l)
			}
		}
	})
	var ds []float64
	for _, q := range s.Solid() {
		best := math.Inf(1)
		for _, b := range m.boxes {
			in, out := math.Inf(-1), 0.0
			for k := 0; k < 3; k++ {
				g := math.Max(b[k]-q.P[k], q.P[k]-b[k+3])
				in = math.Max(in, g)
				out += math.Pow(math.Max(0, g), 2)
			}
			if in < 0 {
				best = math.Min(best, -in)
			} else {
				best = math.Min(best, math.Sqrt(out))
			}
		}
		ds = append(ds, best)
	}
	fmt.Printf("position off by at most %.2f m and %.1f degrees; %d points, typically %.2f m off; floor %.2f (1.60); walked %.1f m; blocked in %d pictures\n", off, turn, len(ds), median(ds), s.Floor(), s.Walked, bumped)
	if off > 2.5 || turn > 15 || len(ds) < 500 || median(ds) > .4 || math.Abs(s.Floor()-1.6) > .3 || bumped < 5 {
		t.Error("tracking is not good enough")
	}
}
