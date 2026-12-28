package main

import (
	"math"
	"sort"
)

// 3D tracking works out where a player walks and what the world around them looks like. It uses
// only a small copy of the picture and the movement keys. The keys say which way the player goes
// and how far; how quickly details slide past says how near they are.

const (
	keyForward = 1 << iota
	keyBack
	keyLeft
	keyRight
	keyJump
	keyRun
	keySneak
)

type vec [3]float64 // x to the right, y down, z ahead

func (a vec) sub(b vec) vec            { return vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a vec) add(b vec, k float64) vec { return vec{a[0] + b[0]*k, a[1] + b[1]*k, a[2] + b[2]*k} }
func (a vec) dot(b vec) float64        { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a vec) len() float64             { return math.Sqrt(a.dot(a)) }

// pose is where the camera is and where it looks. Yaw grows to the right, pitch upwards.
type pose struct {
	P          vec
	Yaw, Pitch float64
}

type eye struct {
	p              vec
	sy, cy, sp, cp float64
}

func (p pose) eye() eye {
	e := eye{p: p.P}
	e.sy, e.cy = math.Sincos(p.Yaw)
	e.sp, e.cp = math.Sincos(p.Pitch)
	return e
}

// out turns a direction as the camera sees it into a direction in the world. in does the opposite.
func (e *eye) out(v vec) vec {
	y, z := v[1]*e.cp-v[2]*e.sp, v[1]*e.sp+v[2]*e.cp
	return vec{v[0]*e.cy + z*e.sy, y, -v[0]*e.sy + z*e.cy}
}

func (e *eye) in(v vec) vec {
	x, z := v[0]*e.cy-v[2]*e.sy, v[0]*e.sy+v[2]*e.cy
	return vec{x, v[1]*e.cp + z*e.sp, -v[1]*e.sp + z*e.cp}
}

// trail is one detail that is being followed.
type trail struct {
	x, y   float64 // where it is in the picture
	age    int
	still  int // how often it stood still while everything else moved
	misses int
	first  vec // the direction it was first seen in
	a      [6]float64
	b      vec
	known  bool
	at     vec
	color  [3]uint8
	saved  int // its place among the points, plus one
}

// Point is one detail of the world.
type Point struct {
	P    vec
	C    [3]uint8
	Seen int
}

// Step is where the player was at one moment.
type Step struct {
	T    float64
	Pose pose
	Keys uint8
}

// TrackOptions is what the person can tell about their game.
type TrackOptions struct {
	Fov   float64 `json:"fov"`   // how wide the view is, in degrees
	Speed float64 `json:"speed"` // walking speed, in meters a second
}

func (o *TrackOptions) tidy() {
	if o.Fov == 0 {
		o.Fov = 90
	}
	if o.Speed == 0 {
		o.Speed = 4.3
	}
	o.Fov, o.Speed = clamp(o.Fov, 30, 150), clamp(o.Speed, .1, 100)
}

// Shape does the actual tracking, one picture at a time.
type Shape struct {
	opt    TrackOptions
	w, h   int
	f      float64 // focal length in pixels
	prev   *view
	t      float64
	pose   pose
	speed  float64 // how fast the player should be going, easing in and out like games do
	trails []*trail
	mask   []int // cells that never move, such as a health bar

	Points  []Point
	Steps   []Step
	cells   map[[3]int]int
	Trust   float64 // 0 to 1
	Moving  bool
	Blocked bool
	stuck   float64
	Walked  float64
	Turning float64 // degrees a second
	pace    float64 // measured speed compared to what the keys ask for
	spin    float64
	last    uint8 // the keys that were held last
	air     float64
}

// Known places are off by a little, all in the same way, so they count for less than what changed
// between the last two pictures. Otherwise a straight path slowly bends.
const knownWeight = .3

const cell = 16

func NewShape(opt TrackOptions) *Shape {
	opt.tidy()
	return &Shape{opt: opt, cells: map[[3]int]int{}}
}

func (s *Shape) ray(x, y float64) vec {
	v := vec{(x + .5 - float64(s.w)/2) / s.f, (y + .5 - float64(s.h)/2) / s.f, 1}
	l := v.len()
	return vec{v[0] / l, v[1] / l, v[2] / l}
}

func (s *Shape) project(c vec) (x, y float64) {
	return c[0]/c[2]*s.f + float64(s.w)/2 - .5, c[1]/c[2]*s.f + float64(s.h)/2 - .5
}

// heading is the direction the keys ask for, in the world, and how fast.
func (s *Shape) heading(p pose, keys uint8) (vec, float64) {
	var x, z float64
	if keys&keyForward != 0 {
		z++
	}
	if keys&keyBack != 0 {
		z--
	}
	if keys&keyRight != 0 {
		x++
	}
	if keys&keyLeft != 0 {
		x--
	}
	l := math.Hypot(x, z)
	if l == 0 {
		return vec{}, 0
	}
	sy, cy := math.Sincos(p.Yaw)
	x, z = x/l, z/l
	v := s.opt.Speed
	if keys&keyRun != 0 {
		v *= 1.4
	}
	if keys&keySneak != 0 {
		v *= .4
	}
	return vec{x*cy + z*sy, 0, -x*sy + z*cy}, v
}

// Look takes the next picture: gray values and colors (red, green, blue) of the same size.
func (s *Shape) Look(t float64, w, h int, gray []float32, rgb []uint8, keys uint8) {
	v := newView(w, h, gray)
	if s.prev == nil || s.w != w || s.h != h {
		s.w, s.h, s.f = w, h, float64(w)/2/math.Tan(s.opt.Fov/2*deg)
		s.prev, s.t, s.trails = v, t, nil
		s.mask = make([]int, (w/cell+1)*(h/cell+1))
		s.findNew(v, rgb)
		s.Steps = append(s.Steps, Step{t, s.pose, keys})
		return
	}
	dt := clamp(t-s.t, .001, .5)
	old := s.pose

	var change float32
	for i := 0; i < len(gray); i += 7 {
		if d := gray[i] - s.prev.px[i]; d < 0 {
			change -= d
		} else {
			change += d
		}
	}
	frozen := change/float32(len(gray)/7) < .6

	// 1. Follow every detail into the new picture.
	gx, gy := slide(s.prev, v)
	xs, ys := make([]float64, 0, len(s.trails)), make([]float64, 0, len(s.trails))
	type hit struct {
		t      *trail
		ox, oy float64
	}
	hits := make([]hit, len(s.trails))
	split(len(s.trails), func(a, b int) {
		for i := a; i < b; i++ {
			o := s.trails[i]
			x, y := o.x+gx, o.y+gy
			nx, ny, ok := follow(s.prev, v, o.x, o.y, x, y)
			if !ok { // near things move differently from the whole picture
				nx, ny, ok = follow(s.prev, v, o.x, o.y, o.x, o.y)
			}
			if ok {
				if bx, by, ok2 := follow(v, s.prev, nx, ny, o.x, o.y); ok2 && math.Hypot(bx-o.x, by-o.y) < .8 {
					hits[i] = hit{o, o.x, o.y}
					o.x, o.y = nx, ny
				}
			}
		}
	})
	found := hits[:0]
	for _, m := range hits {
		if m.t != nil {
			found = append(found, m)
			xs, ys = append(xs, m.t.x-m.ox), append(ys, m.t.y-m.oy)
		}
	}
	mx, my := median(xs), median(ys)
	flow := math.Hypot(mx, my)
	keep := found[:0]
	for _, m := range found { // drop what is painted on the screen instead of being in the world
		if flow > 2.5 && math.Hypot(m.t.x-m.ox, m.t.y-m.oy) < .25 {
			if m.t.still++; m.t.still > 2 {
				s.mask[int(m.t.y)/cell*(s.w/cell+1)+int(m.t.x)/cell] += 3
				continue
			}
		}
		keep = append(keep, m)
	}
	found = keep

	// 2. Work out how the camera moved so that all of it fits together.
	_, want := s.heading(old, keys)
	s.speed += (want - s.speed) * (1 - math.Exp(-dt/.09))
	dir, _ := s.heading(old, keys)
	if want == 0 { // still gliding to a stop
		dir, _ = s.heading(old, s.last)
	} else {
		s.last = keys
	}
	step := s.speed * dt
	if keys&keyJump != 0 {
		s.air = .9
	}
	s.air -= dt
	before := old.eye()
	rays := make([]vec, len(found))
	for i, m := range found {
		rays[i] = before.out(s.ray(m.ox, m.oy))
	}
	up := .06*step + .003
	if s.air > 0 {
		up = .16
	}
	coast := s.spin // turning goes on for a moment, but a slow drift must not
	if math.Abs(coast) < 25*deg {
		coast = 0
	}
	// Three things can be going on: walking as the keys say, standing against something, or
	// sliding along a wall.
	type idea struct{ goal, along, aside, extra, near float64 } // near: nothing is closer than this
	n := float64(len(found))
	ideas := []idea{{step, .12*step + .003, .06*step + .003, 0, .18}}
	if step > .02 {
		ideas = append(ideas, idea{0, .03*step + .002, .03*step + .002, -.04 * n, 3}, idea{.6 * step, .35 * step, .5 * step, .25 * n, .18})
	}
	pinned := s.pace < .5 && s.stuck > 0
	if pinned && len(ideas) > 2 { // against a wall, slowly sliding along it is more likely than slowly turning
		ideas[2].extra = 0
	}
	think := ideas[0]
	cost := func(p pose, soft float64, each func(i int, r float64)) float64 {
		e := p.eye()
		sum := 0.0
		gone := e.in(p.P.sub(old.P))[2]
		for i, m := range found {
			if m.t.known {
				if c := e.in(m.t.at.sub(p.P)); c[2] > .05 {
					x, y := s.project(c)
					r2 := (x-m.t.x)*(x-m.t.x) + (y-m.t.y)*(y-m.t.y)
					sum += knownWeight * soft * soft * math.Log1p(r2/(soft*soft))
					if each != nil {
						each(i, math.Sqrt(r2))
					}
				}
			}
			// Whatever its distance, it can only have moved along a certain line in the picture. This
			// compares just two pictures, so that small errors don't add up.
			c := e.in(rays[i])
			if c[2] < .05 {
				sum += soft * soft * 6
				continue
			}
			x, y := s.project(c)
			if n := e.in(old.P.add(rays[i], math.Max(think.near, (.1+gone)/c[2])).sub(p.P)); n[2] > .02 {
				qx, qy := s.project(n)
				ux, uy := qx-x, qy-y
				if l := ux*ux + uy*uy; l > 1e-9 {
					k := clamp(((m.t.x-x)*ux+(m.t.y-y)*uy)/l, 0, 1)
					x, y = x+k*ux, y+k*uy
				}
			}
			r2 := (x-m.t.x)*(x-m.t.x) + (y-m.t.y)*(y-m.t.y)
			sum += soft * soft * math.Log1p(r2/(soft*soft))
			if each != nil && !m.t.known {
				each(i, math.Sqrt(r2))
			}
		}
		d := p.P.sub(old.P)
		a := d.dot(dir)
		side := d[0]*dir[2] - d[2]*dir[0]
		if step < 1e-4 || dir == (vec{}) {
			a, side = math.Hypot(d[0], d[2]), 0
		}
		q := func(v, s float64) float64 { return v * v / (s * s) }
		sum += 2*q(a-think.goal, think.along) + 2*q(side, think.aside) + 2*q(d[1], up)
		if pinned {
			sum += .4 * n * math.Log1p(q(p.Yaw-old.Yaw, .5*deg))
		}
		return sum + 1.5*q(p.Yaw-old.Yaw-coast*dt, .08) + .1*q(p.Yaw-old.Yaw, .15) + .3*q(p.Pitch-old.Pitch, .1)
	}
	best, low := old, math.Inf(1)
	if len(found) >= 14 {
		for _, o := range ideas {
			think = o
			here := old.P.add(dir, o.goal)
			top, sure := math.Inf(1), old
			for _, start := range []pose{
				{here, old.Yaw - mx/s.f, clamp(old.Pitch+my/s.f, -1.5, 1.5)},
				{here, old.Yaw + coast*dt, old.Pitch},
				{here, old.Yaw, old.Pitch},
				{here, old.Yaw - gx/s.f, clamp(old.Pitch+gy/s.f, -1.5, 1.5)},
			} {
				if c := cost(start, 8, nil); c < top {
					top, sure = c, start
				}
			}
			for _, soft := range []float64{8, 3, 1.2} {
				sure = settle(sure, func(q pose) float64 { return cost(q, soft, nil) })
			}
			if c := cost(sure, 1.2, nil) + o.extra; c < low {
				best, low = sure, c
			}
		}
	}
	fits := 0
	if low < math.Inf(1) {
		off := make([]float64, len(found))
		cost(best, 1.2, func(i int, r float64) {
			if off[i] = r; r < 1.6 {
				fits++
			}
		})
		s.Trust += (clamp(float64(fits)/math.Max(24, float64(len(found)))*1.25, 0, 1) - s.Trust) * .2
		s.pose = best
		for i, m := range found {
			if off[i] < 1.6 {
				m.t.misses = 0
			} else if m.t.misses++; m.t.misses > 2 {
				if m.t.known { // it moved by itself, or was never where it seemed
					m.t.forget()
				}
			}
		}
	} else { // little to see, so trust the keys alone, unless nothing changes at all
		if frozen {
			step = 0
			if want > 0 && s.speed > .8*want {
				s.stuck += 4 * dt
			}
		}
		s.pose.P = old.P.add(dir, step)
		s.pose.Yaw -= gx / s.f
		s.pose.Pitch = clamp(s.pose.Pitch+gy/s.f, -1.5, 1.5)
		s.Trust *= .8
	}
	moved := s.pose.P.sub(old.P)
	going := math.Hypot(moved[0], moved[2])
	s.Walked += going
	s.spin = (s.pose.Yaw - old.Yaw) / dt
	s.Turning += ((s.pose.Yaw-old.Yaw)/deg/dt - s.Turning) * .4
	s.Moving = going > .15*s.opt.Speed*dt
	// How much of the picture's change is left once the turning is taken out?
	var slid []float64
	turned := s.pose.eye()
	for i, m := range found {
		if c := turned.in(rays[i]); c[2] > .05 && m.t.misses == 0 {
			x, y := s.project(c)
			slid = append(slid, math.Hypot(x-m.t.x, y-m.t.y))
		}
	}
	sort.Float64s(slid)
	stands := len(slid) > 0 && slid[len(slid)*8/10] < .4
	full := want > 0 && s.speed > .8*want && step > 0
	if full {
		s.pace += (moved.dot(dir)/step - s.pace) * (1 - math.Exp(-dt/.25))
		aside := math.Abs(moved[0]*dir[2] - moved[2]*dir[0])
		if !stands && aside < .2*going && s.pace > .4 {
			// Straight on, but not as fast as the keys say: the distances are a bit off. Ease them
			// towards what fits the speed.
			k := clamp(1+(1/s.pace-1)*.2, .9, 1.1)
			for _, o := range s.trails {
				o.stretch(s.pose.P, k)
			}
			s.pace += (1 - s.pace) * .2
		}
	}
	if full && going < .3*step && (stands || s.pace < .35) && s.Trust > .25 {
		s.stuck += dt
	} else {
		s.stuck = math.Max(0, s.stuck-3*dt)
	}
	s.Blocked = s.stuck > .25

	// 3. Work out where the details are, from all the places they were seen from.
	now := s.pose.eye()
	s.trails = s.trails[:0]
	for _, m := range found {
		o := m.t
		if o.misses > 5 || o.x < patchR+2 || o.y < patchR+2 || o.x > float64(w-patchR-3) || o.y > float64(h-patchR-3) {
			continue
		}
		s.trails = append(s.trails, o)
		if o.misses > 0 {
			continue
		}
		d := now.out(s.ray(o.x, o.y))
		if o.age == 0 {
			o.first = d
			o.see(before.p, rays0(before, s, m.ox, m.oy))
		}
		o.age++
		o.see(s.pose.P, d)
		s.place(o, d)
	}
	s.prev, s.t = v, t
	s.findNew(v, rgb)
	s.Steps = append(s.Steps, Step{t, s.pose, keys})
}

func rays0(e eye, s *Shape, x, y float64) vec { return e.out(s.ray(x, y)) }

// forget starts measuring where the detail is from scratch.
func (o *trail) forget() { o.known, o.age, o.saved, o.a, o.b = false, 0, 0, [6]float64{}, vec{} }

// stretch moves the detail further from p, or closer to it.
func (o *trail) stretch(p vec, k float64) {
	a := o.a
	c := vec{a[0]*p[0] + a[1]*p[1] + a[2]*p[2], a[1]*p[0] + a[3]*p[1] + a[4]*p[2], a[2]*p[0] + a[4]*p[1] + a[5]*p[2]}
	o.b = c.add(o.b.sub(c), k)
	o.at = p.add(o.at.sub(p), k)
}

// see adds one line of sight. The point that is closest to all lines is where the detail is.
func (o *trail) see(p, d vec) {
	m := [6]float64{1 - d[0]*d[0], -d[0] * d[1], -d[0] * d[2], 1 - d[1]*d[1], -d[1] * d[2], 1 - d[2]*d[2]}
	for i := range m {
		o.a[i] += m[i]
	}
	o.b[0] += m[0]*p[0] + m[1]*p[1] + m[2]*p[2]
	o.b[1] += m[1]*p[0] + m[3]*p[1] + m[4]*p[2]
	o.b[2] += m[2]*p[0] + m[4]*p[1] + m[5]*p[2]
}

func (s *Shape) place(o *trail, d vec) {
	if o.age < 4 {
		return
	}
	a := o.a
	c0, c1, c2 := a[3]*a[5]-a[4]*a[4], a[2]*a[4]-a[1]*a[5], a[1]*a[4]-a[2]*a[3]
	det := a[0]*c0 + a[1]*c1 + a[2]*c2
	if det < 1e-9 {
		return
	}
	p := vec{
		(c0*o.b[0] + c1*o.b[1] + c2*o.b[2]) / det,
		(c1*o.b[0] + (a[0]*a[5]-a[2]*a[2])*o.b[1] + (a[1]*a[2]-a[0]*a[4])*o.b[2]) / det,
		(c2*o.b[0] + (a[1]*a[2]-a[0]*a[4])*o.b[1] + (a[0]*a[3]-a[1]*a[1])*o.b[2]) / det,
	}
	to := p.sub(s.pose.P)
	far := to.len()
	if far < .3 || far > 120 || to.dot(d) < .999*far || d.dot(o.first) > math.Cos(2*deg) {
		return // behind, out of line, or not yet seen from different enough places
	}
	o.known, o.at = true, p
	if o.age < 7 || d.dot(o.first) > math.Cos(3*deg) {
		return
	}
	if o.saved > 0 {
		s.Points[o.saved-1].P = p
		s.Points[o.saved-1].Seen++
		return
	}
	size := .12 + far*.01
	k := [3]int{int(math.Floor(p[0] / size)), int(math.Floor(p[1] / size)), int(math.Floor(p[2] / size))}
	if i, ok := s.cells[k]; ok {
		s.Points[i].Seen++
		return
	}
	if len(s.Points) < 60000 {
		s.cells[k] = len(s.Points)
		s.Points = append(s.Points, Point{p, o.color, 1})
		o.saved = len(s.Points)
	}
}

func (s *Shape) findNew(v *view, rgb []uint8) {
	if len(s.trails) > 190 {
		return
	}
	cols := s.w/cell + 1
	taken := make([]bool, len(s.mask))
	for _, o := range s.trails {
		taken[int(o.y)/cell*cols+int(o.x)/cell] = true
	}
	for i, m := range s.mask {
		if m > 0 && len(s.Steps)%40 == 0 {
			s.mask[i]--
		}
		taken[i] = taken[i] || m > 8
	}
	for _, c := range corners(v, cell, func(x, y int) bool { return taken[y*cols+x] }) {
		i := (int(c.y)*s.w + int(c.x)) * 3
		s.trails = append(s.trails, &trail{x: c.x, y: c.y, color: [3]uint8{rgb[i], rgb[i+1], rgb[i+2]}})
	}
}

// settle improves a camera pose until the cost stops falling.
func settle(p pose, cost func(pose) float64) pose {
	get := func(p pose) [5]float64 { return [5]float64{p.P[0], p.P[1], p.P[2], p.Yaw, p.Pitch} }
	set := func(v [5]float64) pose { return pose{vec{v[0], v[1], v[2]}, v[3], clamp(v[4], -1.55, 1.55)} }
	h := [5]float64{2e-3, 2e-3, 2e-3, 2e-4, 2e-4}
	x, now, damp := get(p), cost(p), 1e-3
	for it := 0; it < 6; it++ {
		var g, plus, minus [5]float64
		var m [5][6]float64
		for i := range x {
			a, b := x, x
			a[i] += h[i]
			b[i] -= h[i]
			plus[i], minus[i] = cost(set(a)), cost(set(b))
			g[i] = (plus[i] - minus[i]) / (2 * h[i])
			m[i][i] = math.Max(1e-6, (plus[i]+minus[i]-2*now)/(h[i]*h[i]))
		}
		for i := range x {
			for j := i + 1; j < 5; j++ {
				a, b := x, x
				a[i], a[j] = a[i]+h[i], a[j]+h[j]
				b[i], b[j] = b[i]-h[i], b[j]-h[j]
				c := (cost(set(a)) + cost(set(b)) - plus[i] - minus[i] - plus[j] - minus[j] + 2*now) / (2 * h[i] * h[j])
				m[i][j], m[j][i] = c, c
			}
		}
		better := false
		for try := 0; try < 6; try++ {
			q := m
			for i := range q {
				q[i][i] *= 1 + damp
				q[i][5] = -g[i]
			}
			d, ok := solve5(q)
			n := x
			for i := range n {
				n[i] += d[i]
			}
			if ok {
				if c := cost(set(n)); c < now {
					better = now-c > 1e-3*(1+now)
					x, now, damp = n, c, damp/5
					break
				}
			}
			damp = damp*8 + 1e-3
		}
		if !better {
			break
		}
	}
	return set(x)
}

func solve5(m [5][6]float64) (x [5]float64, ok bool) {
	for i := 0; i < 5; i++ {
		p := i
		for r := i + 1; r < 5; r++ {
			if math.Abs(m[r][i]) > math.Abs(m[p][i]) {
				p = r
			}
		}
		if m[i], m[p] = m[p], m[i]; math.Abs(m[i][i]) < 1e-12 {
			return x, false
		}
		for r := 0; r < 5; r++ {
			if r != i {
				k := m[r][i] / m[i][i]
				for c := i; c < 6; c++ {
					m[r][c] -= k * m[i][c]
				}
			}
		}
	}
	for i := range x {
		x[i] = m[i][5] / m[i][i]
	}
	return x, true
}

// Solid returns the points that are good enough to show: seen a few times, or with others close by.
func (s *Shape) Solid() []Point {
	const g = .8
	near := map[[3]int]int{}
	key := func(p vec) [3]int {
		return [3]int{int(math.Floor(p[0] / g)), int(math.Floor(p[1] / g)), int(math.Floor(p[2] / g))}
	}
	for _, p := range s.Points {
		near[key(p.P)]++
	}
	var out []Point
	for _, p := range s.Points {
		n, k := 0, key(p.P)
		for x := -1; x <= 1; x++ {
			for y := -1; y <= 1; y++ {
				for z := -1; z <= 1; z++ {
					n += near[[3]int{k[0] + x, k[1] + y, k[2] + z}]
				}
			}
		}
		if n >= 4 {
			out = append(out, p)
		}
	}
	return out
}

// Floor is the height where most points below the eyes lie. y grows downwards.
func (s *Shape) Floor() float64 { return floorOf(s.Points, s.Steps) }

func floorOf(ps []Point, st []Step) float64 {
	eyes := 0.0
	if len(st) > 0 {
		ys := make([]float64, len(st))
		for i, q := range st {
			ys[i] = q.Pose.P[1]
		}
		eyes = median(ys)
	}
	count := map[int]int{}
	for _, p := range ps {
		if d := p.P[1] - eyes; d > .5 && d < 4 {
			count[int(d/.15)]++
		}
	}
	best, n := 0, 12
	for k := range 27 {
		if c := count[k-1] + 2*count[k] + count[k+1]; c > n {
			best, n = k, c
		}
	}
	if best == 0 {
		return eyes + 1.6
	}
	return eyes + (float64(best)+.5)*.15
}

// Clear is the distance to the nearest thing in a direction, in degrees from where the player looks.
// It is 0 when nothing is known that way.
func (s *Shape) Clear(angle, floor float64) float64 {
	e := pose{Yaw: s.pose.Yaw + angle*deg}.eye()
	var ds []float64
	for _, p := range s.Points {
		if h := floor - p.P[1]; h < .25 || h > 2.4 {
			continue
		}
		d := e.in(p.P.sub(s.pose.P))
		if d[2] > .2 && math.Abs(d[0]) < .35+.06*d[2] {
			ds = append(ds, d[2])
		}
	}
	if len(ds) < 3 {
		return 0
	}
	sort.Float64s(ds)
	return ds[min(len(ds)-1, 2)] // a stray point or two is not a wall
}

// Been reports whether the player was close to this place some time ago.
func (s *Shape) Been(within float64) bool {
	left := false
	for i := len(s.Steps) - 1; i >= 0; i-- {
		d := s.Steps[i].Pose.P.sub(s.pose.P)
		away := math.Hypot(d[0], d[2])
		if away > within*2 {
			left = true
		} else if left && away <= within {
			return true
		}
	}
	return false
}
