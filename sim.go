package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"image/png"
	"sync"
	"time"

	xdraw "golang.org/x/image/draw"
)

// Act is one thing a previewed script did.
type Act struct {
	T    float64 `json:"t"` // seconds since the preview started
	Kind string  `json:"k"` // down, up, move, scroll, keydown, keyup, text, or a message's level
	What string  `json:"w"`
	X    int     `json:"x"`
	Y    int     `json:"y"`
}

// Sim is a pretend computer. A script runs on it exactly as it would for real,
// but the mouse, keyboard and screen here are only numbers and pictures.
type Sim struct {
	mu     sync.Mutex
	area   Shot // the desktop's size; Pix is empty until a snapshot is used
	main   [4]int
	x, y   int
	user   map[uint16]bool // keys the person holds while the preview has focus
	acts   []Act
	counts map[string]int
	t0     time.Time

	engine  *Engine
	screens *Screens
	emit    func(Event)
	drag    int
	dx, dy  int
	open    bool // a run is going, or its last pictures are still being sent
}

var keyNames = func() map[uint16]string {
	m := map[uint16]string{}
	for k, v := range keyCodes {
		m[v] = k
	}
	return m
}()

func NewSim(assets func(string) ([]byte, error), emit func(Event), sound func(e *Engine)) *Sim {
	s := &Sim{user: map[uint16]bool{}, counts: map[string]int{}}
	s.emit = func(ev Event) {
		if m, ok := ev.Data.(map[string]string); ok && ev.Type == "log" { // kept in order with everything else
			s.do(m["level"], m["text"])
			return
		}
		emit(Event{"sim", ev})
	}
	s.screens = NewScreens(assets, s.Grab, func(int, int, int) {})
	s.screens.cursor = s.CursorPos
	s.engine = NewEngine(s, s.emit)
	s.engine.screens = s.screens
	sound(s.engine)
	return s
}

func (s *Sim) act(kind, what string) {
	s.counts[kind]++
	if len(s.acts) < 300 { // a very fast script is summed up by the counts
		s.acts = append(s.acts, Act{time.Since(s.t0).Seconds(), kind, what, s.x, s.y})
	}
}

func (s *Sim) do(kind, what string) { s.mu.Lock(); s.act(kind, what); s.mu.Unlock() }

func (s *Sim) CursorPos() (int, int) { s.mu.Lock(); defer s.mu.Unlock(); return s.x, s.y }
func (s *Sim) MoveTo(x, y int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.area // the pointer can't leave the desktop, just like the real one
	s.x, s.y = max(a.X0, min(x, a.X0+a.W-1)), max(a.Y0, min(y, a.Y0+a.H-1))
	s.act("move", "")
}
func (s *Sim) MoveBy(dx, dy int) { x, y := s.CursorPos(); s.MoveTo(x+dx, y+dy) }
func (s *Sim) Button(btn string, down bool) {
	if down {
		s.do("down", btn)
	} else {
		s.do("up", btn)
	}
}
func (s *Sim) Scroll(dx, dy int) {
	d := "up"
	switch {
	case dy < 0:
		d = "down"
	case dx < 0:
		d = "left"
	case dx > 0:
		d = "right"
	}
	s.do("scroll", d)
}
func (s *Sim) Key(vk uint16, down bool) {
	if down {
		s.do("keydown", keyNames[vk])
	} else {
		s.do("keyup", keyNames[vk])
	}
}
func (s *Sim) TypeRune(r rune)         { s.do("text", string(r)) }
func (s *Sim) IsDown(vk uint16) bool   { s.mu.Lock(); defer s.mu.Unlock(); return s.user[vk] }
func (s *Sim) OverSelf() bool          { return s.screens.Covers(s.CursorPos()) }
func (s *Sim) OwnsPoint(x, y int) bool { return false }
func (s *Sim) SelfFocused() bool       { return false }
func (s *Sim) Dot(bool, int, int)      {}
func (s *Sim) Screen() (x, y, w, h int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.main[0], s.main[1], s.main[2], s.main[3]
}

func (s *Sim) Pixel(x, y int) (r, g, b uint8) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.area
	x, y = x-a.X0, y-a.Y0
	if len(a.Pix) == 0 || x < 0 || y < 0 || x >= a.W || y >= a.H {
		return 0, 0, 0
	}
	p := a.Pix[(y*a.W+x)*4:]
	return p[2], p[1], p[0]
}

// Capture gives image blocks the snapshot to search. Without one there is nothing to find.
func (s *Sim) Capture() Shot {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.area.Pix) == 0 {
		return Shot{}
	}
	return s.area // the pixels are never changed, so sharing them is safe
}

func (s *Sim) Grab(cx, cy, w, h int) *image.RGBA {
	s.mu.Lock()
	a := s.area
	s.mu.Unlock()
	w, h = min(w, 4000), min(h, 4000)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	if len(a.Pix) == 0 {
		return img
	}
	for y := 0; y < h; y++ {
		sy := cy - h/2 + y - a.Y0
		if sy < 0 || sy >= a.H {
			continue
		}
		for x := 0; x < w; x++ {
			if sx := cx - w/2 + x - a.X0; sx >= 0 && sx < a.W {
				p, q := a.Pix[(sy*a.W+sx)*4:], img.Pix[(y*w+x)*4:]
				q[0], q[1], q[2] = p[2], p[1], p[0]
			}
		}
	}
	return img
}

// Desktop describes the pretend screen to the preview panel.
func (s *Sim) Desktop() map[string]any {
	s.mu.Lock()
	a := s.area
	d := map[string]any{"x0": a.X0, "y0": a.Y0, "w": a.W, "h": a.H, "x": s.x, "y": s.y}
	s.mu.Unlock()
	if len(a.Pix) > 0 {
		img := image.NewRGBA(image.Rect(0, 0, a.W, a.H))
		for i := 0; i < len(a.Pix); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = a.Pix[i+2], a.Pix[i+1], a.Pix[i], 255
		}
		var buf bytes.Buffer
		if jpeg.Encode(&buf, shrinkTo(img, 1600), &jpeg.Options{Quality: 82}) == nil {
			d["image"] = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
		}
	}
	return d
}

func shrinkTo(img *image.RGBA, width int) *image.RGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w <= width {
		return img
	}
	o := image.NewRGBA(image.Rect(0, 0, width, max(1, h*width/w)))
	xdraw.ApproxBiLinear.Scale(o, o.Rect, img, img.Rect, xdraw.Src, nil)
	return o
}

// Use sets the desktop from a capture of the real one, with or without its picture.
func (s *Sim) Use(shot Shot, main [4]int, picture bool) {
	if !picture {
		shot.Pix = nil
	}
	if shot.W < 1 || shot.H < 1 {
		shot = Shot{W: 1920, H: 1080}
		main = [4]int{0, 0, 1920, 1080}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.area, s.main = shot, main
	s.x, s.y = main[0]+main[2]/2, main[1]+main[3]/2
}

func (s *Sim) Ready() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.area.W > 0 }

func (s *Sim) Start(p Program) error {
	s.mu.Lock()
	s.acts, s.counts, s.user, s.t0, s.drag = nil, map[string]int{}, map[uint16]bool{}, time.Now(), 0
	s.mu.Unlock()
	s.engine.SetProgram(p)
	if err := s.engine.Start(0); err != nil {
		return err
	}
	s.mu.Lock()
	was := s.open
	s.open = true
	s.mu.Unlock()
	if !was {
		go s.feed()
	}
	return nil
}

// Mouse passes on what the person does with the mouse inside the preview.
func (s *Sim) Mouse(kind string, x, y int) {
	switch kind {
	case "down":
		if n := s.screens.At(x, y); n > 0 {
			d, _ := s.screens.Get(n)
			if _, drag := s.screens.Down(n, float64(x-d.X), float64(y-d.Y)); drag {
				s.mu.Lock()
				s.drag, s.dx, s.dy = n, x-d.X, y-d.Y
				s.mu.Unlock()
			}
		}
	case "up":
		s.mu.Lock()
		s.drag = 0
		s.mu.Unlock()
		for n := 1; n <= 4; n++ {
			d, _ := s.screens.Get(n)
			s.screens.Up(n, float64(x-d.X), float64(y-d.Y))
		}
	}
	s.mu.Lock()
	if kind != "move" {
		s.user[keyCodes["MouseLeft"]] = kind == "down"
	}
	a := s.area
	s.x, s.y = max(a.X0, min(x, a.X0+a.W-1)), max(a.Y0, min(y, a.Y0+a.H-1))
	n, dx, dy := s.drag, s.dx, s.dy
	s.mu.Unlock()
	if n > 0 && kind == "move" {
		s.screens.Shift(n, func(m *miniScreen) { m.X, m.Y = x-dx, y-dy })
	}
}

func (s *Sim) UserKey(code string, down bool) {
	if vk, ok := keyCodes[code]; ok {
		s.mu.Lock()
		s.user[vk] = down
		s.mu.Unlock()
	}
}

type simScreen struct {
	N       int     `json:"n"`
	X       int     `json:"x"`
	Y       int     `json:"y"`
	W       int     `json:"w"`
	H       int     `json:"h"`
	Opacity float64 `json:"o"`
	Image   string  `json:"img,omitempty"` // only when it changed
}

// feed sends what happened about 20 times a second until the run is over and the last effect is gone.
func (s *Sim) feed() {
	type seen struct {
		m    *miniScreen
		next time.Time
	}
	known := map[int]seen{}
	for {
		time.Sleep(50 * time.Millisecond)
		idle := s.engine.State() == "idle"
		shots := s.screens.shots(func(n int, m *miniScreen, dirty bool) bool {
			k, ok := known[n]
			return !ok || k.m != m || dirty || !k.next.IsZero() && time.Now().After(k.next)
		})
		list := []simScreen{}
		alive := map[int]bool{}
		for _, f := range shots {
			alive[f.n] = true
			o := simScreen{N: f.n, X: f.d.X, Y: f.d.Y, W: f.d.W, H: f.d.H, Opacity: f.d.Opacity / 100}
			if f.img != nil {
				var buf bytes.Buffer
				enc := png.Encoder{CompressionLevel: png.BestSpeed}
				_ = enc.Encode(&buf, shrinkTo(f.img, 900))
				o.Image = "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
				k := seen{m: f.m}
				if f.changed {
					k.next = time.Now().Add(110 * time.Millisecond)
				}
				known[f.n] = k
			}
			list = append(list, o)
		}
		for n := range known {
			if !alive[n] {
				delete(known, n)
			}
		}
		s.mu.Lock()
		counts := map[string]int{}
		for k, v := range s.counts {
			counts[k] = v
		}
		d := map[string]any{"acts": s.acts, "counts": counts, "x": s.x, "y": s.y, "t": time.Since(s.t0).Seconds(), "screens": list}
		s.acts = nil
		// Checked again under the lock, so a run that starts right now is never left without a feed.
		over := idle && len(list) == 0 && s.engine.State() == "idle"
		d["running"] = !idle
		if over {
			s.open = false
		}
		s.mu.Unlock()
		s.emit(Event{"frame", d})
		if over {
			return
		}
	}
}
