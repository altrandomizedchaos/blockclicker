package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// This file records a walk through a 3D world, keeps the result, and answers questions about it.

// World is what tracking made of a walk. Nothing in it is a picture of the screen.
type World struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Made   time.Time    `json:"made"`
	Secs   float64      `json:"secs"`
	Walked float64      `json:"walked"`
	Floor  float64      `json:"floor"` // how far the floor is below the eyes at the start
	Trust  float64      `json:"trust"`
	Count  int          `json:"count"`
	Opt    TrackOptions `json:"opt"`
	Points [][6]float64 `json:"points,omitempty"` // x, height, z, red, green, blue
	Path   [][5]float64 `json:"path,omitempty"`   // seconds, x, height, z, facing
}

func (s *Shape) World() World {
	w := World{Made: time.Now(), Walked: s.Walked, Floor: s.Floor(), Trust: s.Trust, Opt: s.opt}
	round := func(v float64) float64 { return math.Round(v*100) / 100 }
	for _, p := range s.Solid() {
		w.Points = append(w.Points, [6]float64{round(p.P[0]), round(-p.P[1]), round(p.P[2]), float64(p.C[0]), float64(p.C[1]), float64(p.C[2])})
	}
	for i, q := range s.Steps {
		if i%3 == 0 || i == len(s.Steps)-1 {
			w.Path = append(w.Path, [5]float64{round(q.T), round(q.Pose.P[0]), round(-q.Pose.P[1]), round(q.Pose.P[2]), round(q.Pose.Yaw / deg)})
		}
	}
	if n := len(s.Steps); n > 0 {
		w.Secs = round(s.Steps[n-1].T)
	}
	w.Count = len(w.Points)
	return w
}

// shape turns a kept world back into something that can be asked about.
func (w *World) shape() *Shape {
	s := NewShape(w.Opt)
	for _, p := range w.Points {
		s.Points = append(s.Points, Point{vec{p[0], -p[1], p[2]}, [3]uint8{uint8(p[3]), uint8(p[4]), uint8(p[5])}, 2})
	}
	for _, q := range w.Path {
		s.pose = pose{vec{q[1], -q[2], q[3]}, q[4] * deg, 0}
		s.Steps = append(s.Steps, Step{T: q[0], Pose: s.pose})
	}
	s.Walked, s.Trust = w.Walked, w.Trust
	return s
}

const (
	trackRate = 18 // pictures a second
	trackW    = 320
	trackMax  = 20 * time.Minute
)

// eyes is what tracking needs from the computer. A preview has none, so there it can't look.
type eyes interface {
	// Small gives a shrunken copy of a part of the screen: blue, green, red, nothing.
	Small(x, y, w, h, tw, th int) []byte
	// Front is the part of the screen that the window in front fills.
	Front() (x, y, w, h int)
	Screen() (x, y, w, h int)
	IsDown(vk uint16) bool
}

type Tracker struct {
	eyes eyes
	dir  string
	tell func(Event)

	mu     sync.Mutex
	shape  *Shape
	stop   chan struct{}
	done   chan struct{}
	script bool   // a script started it, not the person
	fresh  *World // the last recording, until the person keeps it or throws it away
	floor  float64
	floorN int
	rate   float64 // pictures a second it really manages
	late   int
}

// RecordOptions says how to record.
type RecordOptions struct {
	TrackOptions
	Window bool   `json:"window"` // only the window in front instead of the whole main screen
	Keys   string `json:"keys"`   // wasd, arrows or both
}

var moveKeys = map[string][]struct {
	code string
	bit  uint8
}{
	"wasd":   {{"KeyW", keyForward}, {"KeyS", keyBack}, {"KeyA", keyLeft}, {"KeyD", keyRight}},
	"arrows": {{"ArrowUp", keyForward}, {"ArrowDown", keyBack}, {"ArrowLeft", keyLeft}, {"ArrowRight", keyRight}},
	"other":  {{"Space", keyJump}, {"ShiftLeft", keyRun}, {"ControlLeft", keySneak}},
}

// Start begins to watch the screen and the movement keys.
func (t *Tracker) Start(o RecordOptions, script bool) error {
	if t.eyes == nil {
		return errors.New("3D tracking needs the real screen, so it does nothing in the preview")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stop != nil {
		return errors.New("3D tracking is already on")
	}
	t.shape, t.script, t.fresh, t.floorN, t.rate, t.late = NewShape(o.TrackOptions), script, nil, 0, 0, 0
	t.stop, t.done = make(chan struct{}), make(chan struct{})
	go t.watch(o, t.shape, t.stop, t.done)
	return nil
}

func (t *Tracker) keys(o RecordOptions) (k uint8) {
	sets := []string{o.Keys, "other"}
	if moveKeys[o.Keys] == nil || o.Keys == "other" {
		sets = []string{"wasd", "arrows", "other"}
	}
	for _, s := range sets {
		for _, m := range moveKeys[s] {
			if t.eyes.IsDown(keyCodes[m.code]) {
				k |= m.bit
			}
		}
	}
	return k
}

func (t *Tracker) watch(o RecordOptions, s *Shape, stop, done chan struct{}) {
	defer close(done)
	x, y, w, h := t.eyes.Screen()
	if o.Window {
		if a, b, c, d := t.eyes.Front(); c >= 100 && d >= 100 {
			x, y, w, h = a, b, c, d
		}
	}
	th := int(clamp(math.Round(trackW*float64(h)/float64(w)), 90, 320))
	tick := time.NewTicker(time.Second / trackRate)
	defer tick.Stop()
	t0, told := time.Now(), time.Time{}
	last := t0
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
		}
		now := time.Now()
		if now.Sub(t0) > trackMax {
			go t.Stop()
			return
		}
		keys := t.keys(o)
		px := t.eyes.Small(x, y, w, h, trackW, th)
		if len(px) < trackW*th*4 {
			continue
		}
		gray, rgb := make([]float32, trackW*th), make([]uint8, trackW*th*3)
		for i := range gray {
			b, g, r := px[i*4], px[i*4+1], px[i*4+2]
			gray[i] = float32(r)*.3 + float32(g)*.59 + float32(b)*.11
			rgb[i*3], rgb[i*3+1], rgb[i*3+2] = r, g, b
		}
		t.mu.Lock()
		s.Look(now.Sub(t0).Seconds(), trackW, th, gray, rgb, keys)
		t.rate += (1/math.Max(.001, now.Sub(last).Seconds()) - t.rate) * .1
		last = now
		t.mu.Unlock()
		if now.Sub(told) > 400*time.Millisecond {
			told = now
			t.tell(Event{"track", t.Status()})
		}
	}
}

// Stop ends the recording. What was found stays until the person decides about it.
func (t *Tracker) Stop() bool {
	t.mu.Lock()
	stop, done := t.stop, t.done
	if stop != nil {
		t.stop = nil
		close(stop)
	}
	t.mu.Unlock()
	if stop == nil {
		return false
	}
	<-done
	t.mu.Lock()
	w := t.shape.World()
	if len(w.Points) >= 30 {
		t.fresh = &w
	}
	t.mu.Unlock()
	t.tell(Event{"track", t.Status()})
	return true
}

// On reports whether it is watching, and whether a script asked for that.
func (t *Tracker) On() (on, script bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.stop != nil, t.script
}

func (t *Tracker) Status() map[string]any {
	t.mu.Lock()
	defer t.mu.Unlock()
	m := map[string]any{"on": t.stop != nil, "script": t.script, "fresh": t.fresh != nil}
	if s := t.shape; s != nil {
		m["points"], m["walked"], m["trust"], m["rate"], m["trails"] = len(s.Points), s.Walked, s.Trust, t.rate, len(s.trails)
		if n := len(s.Steps); n > 0 {
			m["secs"] = s.Steps[n-1].T
		}
	}
	return m
}

func (t *Tracker) path(id string) (string, error) {
	if !idRe.MatchString(id) {
		return "", errors.New("bad world id")
	}
	return filepath.Join(t.dir, "worlds", id+".json"), nil
}

// Keep saves the last recording. This only ever happens when the person says so.
func (t *Tracker) Keep(name string) (World, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.fresh == nil {
		return World{}, errors.New("there is no recording to save")
	}
	w := *t.fresh
	b := make([]byte, 6)
	rand.Read(b)
	w.ID = hex.EncodeToString(b)
	if w.Name = strings.TrimSpace(name); w.Name == "" {
		w.Name = "3D world"
	}
	if r := []rune(w.Name); len(r) > 60 {
		w.Name = string(r[:60])
	}
	p, _ := t.path(w.ID)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return w, err
	}
	if err := writeFile(p, w); err != nil {
		return w, err
	}
	t.fresh = nil
	w.Points, w.Path = nil, nil
	return w, nil
}

// Drop throws the last recording away.
func (t *Tracker) Drop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.fresh = nil; t.stop == nil {
		t.shape = nil
	}
}

func (t *Tracker) Get(id string) (World, error) {
	var w World
	if id == "fresh" {
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.fresh == nil {
			return w, errors.New("there is no new recording")
		}
		return *t.fresh, nil
	}
	p, err := t.path(id)
	if err != nil {
		return w, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return w, errors.New("that 3D world is gone")
	}
	err = json.Unmarshal(b, &w)
	w.ID = id
	return w, err
}

func (t *Tracker) List() []World {
	files, _ := filepath.Glob(filepath.Join(t.dir, "worlds", "*.json"))
	out := []World{}
	for _, f := range files {
		if w, err := t.Get(strings.TrimSuffix(filepath.Base(f), ".json")); err == nil {
			w.Points, w.Path = nil, nil
			out = append(out, w)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Made.After(out[j].Made) })
	return out
}

// Delete moves a saved world into the "deleted" folder.
func (t *Tracker) Delete(id string) error {
	p, err := t.path(id)
	if err != nil {
		return err
	}
	bin := filepath.Join(t.dir, "deleted")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}
	return os.Rename(p, filepath.Join(bin, "world-"+id+".json"))
}

// Load makes a saved world the one that blocks ask about.
func (t *Tracker) Load(id string) error {
	w, err := t.Get(id)
	if err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stop != nil {
		return errors.New("3D tracking is on, so a saved world can't be loaded now")
	}
	t.shape, t.fresh, t.floorN = w.shape(), nil, 0
	return nil
}

func (t *Tracker) floorNow() float64 { // looked up again only when enough is new
	if n := len(t.shape.Points); t.floorN == 0 || n > t.floorN+t.floorN/10+20 {
		t.floorN, t.floor = n+1, t.shape.Floor()
	}
	return t.floor
}

// bounds is the box that nearly all points lie in: lowest and highest x, height and z.
func (s *Shape) bounds() (lo, hi vec) {
	ps := s.Points
	if len(ps) < 5 {
		return
	}
	v := make([]float64, len(ps))
	for k := range lo {
		for i, p := range ps {
			v[i] = p.P[k]
		}
		sort.Float64s(v)
		lo[k], hi[k] = v[len(v)/50], v[len(v)-1-len(v)/50]
	}
	return
}

func turnTo(a float64) float64 { // the same angle between -180 and 180
	return mod(a+180, 360) - 180
}

var sides = map[string]float64{"ahead": 0, "right": 90, "behind": 180, "left": -90}

// ask answers the 3D blocks. Without any tracking everything is 0, empty or no.
func (t *Tracker) ask(r *stack, n *Node) V {
	f := n.Fields
	a, b := r.num(n, "X"), r.num(n, "Z")
	near := r.num(n, "N")
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.shape
	if s == nil {
		if n.Op == "t3d_is" || n.Op == "t3d_near" || n.Op == "t3d_been" {
			return Bool(false)
		}
		return Num(0)
	}
	p := s.pose
	on := t.stop != nil
	switch n.Op {
	case "t3d_get":
		v := 0.0
		switch f["WHAT"] {
		case "x":
			v = p.P[0]
		case "y":
			v = -p.P[1]
		case "z":
			v = p.P[2]
		case "facing":
			v = mod(p.Yaw/deg, 360)
		case "pitch":
			v = p.Pitch / deg
		case "speed":
			if k := len(s.Steps) - 1; on && k > 5 {
				q := s.Steps[k-5]
				d := s.Steps[k].Pose.P.sub(q.Pose.P)
				v = math.Hypot(d[0], d[2]) / math.Max(.01, s.Steps[k].T-q.T)
			}
		case "turning":
			if on {
				v = s.Turning
			}
		case "walked":
			v = s.Walked
		case "away":
			v = math.Hypot(p.P[0], p.P[2])
		case "secs":
			if k := len(s.Steps); k > 0 {
				v = s.Steps[k-1].T
			}
		case "points":
			return Num(float64(len(s.Points)))
		case "trust":
			return Num(math.Round(s.Trust * 100))
		case "eyes":
			v = t.floorNow() - p.P[1]
		case "width", "depth", "height":
			lo, hi := s.bounds()
			k := map[string]int{"width": 0, "height": 1, "depth": 2}[f["WHAT"]]
			v = hi[k] - lo[k]
		}
		return Num(math.Round(v*100) / 100)
	case "t3d_clear":
		return Num(math.Round(s.Clear(sides[f["DIR"]], t.floorNow())*100) / 100)
	case "t3d_near":
		d := s.Clear(sides[f["DIR"]], t.floorNow())
		return Bool(d > 0 && d <= near)
	case "t3d_been":
		return Bool(s.Been(math.Max(.1, near)))
	case "t3d_is":
		switch f["WHAT"] {
		case "on":
			return Bool(on)
		case "moving":
			return Bool(on && s.Moving)
		case "blocked":
			return Bool(on && s.Blocked)
		case "turning":
			return Bool(on && math.Abs(s.Turning) > 8)
		case "lost":
			return Bool(on && len(s.Steps) > trackRate && s.Trust < .35)
		}
		return Bool(false)
	case "t3d_to":
		dx, dz := a-p.P[0], b-p.P[2]
		if f["WHAT"] == "turn" {
			return Num(math.Round(turnTo(math.Atan2(dx, dz)/deg-p.Yaw/deg)*10) / 10)
		}
		return Num(math.Round(math.Hypot(dx, dz)*100) / 100)
	}
	return V{}
}

// track runs the 3D blocks that do something.
func (r *stack) track(n *Node) {
	t, f := r.e.track, n.Fields
	switch n.Op {
	case "t3d_start":
		o := RecordOptions{TrackOptions{Fov: r.num(n, "FOV"), Speed: r.num(n, "SPEED")}, f["AREA"] == "window", f["KEYS"]}
		if err := t.Start(o, true); err != nil {
			r.e.log("warn", capital(err.Error())+".")
		} else {
			r.e.log("info", "3D tracking is on. It watches the screen and the movement keys until the script stops.")
		}
	case "t3d_stop":
		t.Stop()
	case "t3d_load":
		id, _, _ := strings.Cut(f["WORLD"], "|")
		if id == "" {
			r.e.log("warn", "Click the world block to choose a saved 3D world.")
		} else if err := t.Load(id); err != nil {
			r.e.log("warn", capital(err.Error())+".")
		}
	case "t3d_path":
		t.mu.Lock()
		var out []V
		if s := t.shape; s != nil {
			last := vec{1e9, 0, 1e9}
			for _, q := range s.Steps {
				if d := q.Pose.P.sub(last); math.Hypot(d[0], d[2]) >= .5 {
					last = q.Pose.P
					out = append(out, At(Pos{math.Round(last[0]*100) / 100, math.Round(last[2]*100) / 100}))
				}
			}
		}
		t.mu.Unlock()
		n.list(r).edit(func([]V) []V { return out })
		r.changed++
	case "t3d_map":
		w, h := clamp(r.num(n, "W"), 20, 1600), clamp(r.num(n, "H"), 20, 1200)
		x, y := r.num(n, "X"), r.num(n, "Y")
		img := t.Map(int(w), int(h), f["HOW"] == "3d")
		r.e.screens.Edit(screenNo(n), func(m *miniScreen) {
			m.put(&Item{Kind: "image", Name: "3D map", Img: img, X: x, Y: y, W: w, H: h})
		})
	}
}

// Map draws the world: from above, or as the player sees it from a little behind.
func (t *Tracker) Map(w, h int, threeD bool) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		copy(img.Pix[i:], []uint8{14, 18, 28, 255})
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.shape
	if s == nil || len(s.Steps) == 0 {
		return img
	}
	W, H := float64(w), float64(h)
	dot := func(x, y float64, r int, c color.RGBA) {
		for j := int(y) - r; j <= int(y)+r; j++ {
			for i := int(x) - r; i <= int(x)+r; i++ {
				if i >= 0 && j >= 0 && i < w && j < h {
					copy(img.Pix[img.PixOffset(i, j):], []uint8{c.R, c.G, c.B, 255})
				}
			}
		}
	}
	bright := func(c [3]uint8) color.RGBA { // dark worlds should be visible too
		f := func(v uint8) uint8 { return uint8(min(255, 40+int(v)*11/10)) }
		return color.RGBA{f(c[0]), f(c[1]), f(c[2]), 255}
	}
	me, line_ := color.RGBA{255, 210, 60, 255}, color.RGBA{90, 200, 255, 255}
	if threeD {
		e := pose{P: s.pose.P, Yaw: s.pose.Yaw, Pitch: -.35}.eye()
		e.p = s.pose.P.add(e.out(vec{0, 0, 1}), -3.5)
		type spot struct {
			x, y, z float64
			c       color.RGBA
		}
		var ps []spot
		see := func(p vec, c color.RGBA) {
			if q := e.in(p.sub(e.p)); q[2] > .3 {
				ps = append(ps, spot{W/2 + q[0]/q[2]*W*.6, H/2 + q[1]/q[2]*W*.6, q[2], c})
			}
		}
		for _, p := range s.Points {
			see(p.P, bright(p.C))
		}
		for i, q := range s.Steps {
			if i%4 == 0 {
				see(q.Pose.P.add(vec{0, 1, 0}, t.floorNow()-q.Pose.P[1]), line_)
			}
		}
		see(s.pose.P, me)
		sort.Slice(ps, func(i, j int) bool { return ps[i].z > ps[j].z })
		for _, p := range ps {
			dot(p.x, p.y, int(clamp(W/45/p.z, 1, 5)), p.c)
		}
		return img
	}
	lo, hi := s.bounds()
	for _, q := range s.Steps {
		for _, k := range []int{0, 2} {
			lo[k], hi[k] = math.Min(lo[k], q.Pose.P[k]), math.Max(hi[k], q.Pose.P[k])
		}
	}
	z := math.Min((W-16)/math.Max(2, hi[0]-lo[0]), (H-16)/math.Max(2, hi[2]-lo[2]))
	at := func(p vec) (float64, float64) {
		return W/2 + (p[0]-(lo[0]+hi[0])/2)*z, H/2 - (p[2]-(lo[2]+hi[2])/2)*z
	}
	floor := t.floorNow()
	for _, p := range s.Points {
		if up := floor - p.P[1]; up > .25 && up < 2.4 { // walls and things, not the floor or the ceiling
			x, y := at(p.P)
			dot(x, y, int(W/300), bright(p.C))
		}
	}
	for _, q := range s.Steps {
		x, y := at(q.Pose.P)
		dot(x, y, 0, line_)
	}
	x, y := at(s.pose.P)
	dot(x, y, 2, me)
	dot(x+7*math.Sin(s.pose.Yaw), y-7*math.Cos(s.pose.Yaw), 1, me)
	return img
}
