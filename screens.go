package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
	_ "golang.org/x/image/webp"
)

// Design is how a mini screen looks when a script starts. Blocks can change all of it.
type Design struct {
	N           int     `json:"n"`
	X           int     `json:"x"`
	Y           int     `json:"y"`
	W           int     `json:"w"`
	H           int     `json:"h"`
	Color       string  `json:"color"`
	Back        string  `json:"back"` // a premade background, or "" for the plain color
	Pic         string  `json:"pic"`  // an uploaded picture or GIF, which wins over Back
	Opacity     float64 `json:"opacity"`
	Round       float64 `json:"round"`
	Border      float64 `json:"border"`
	BorderColor string  `json:"borderColor"`
	TextColor   string  `json:"textColor"`
	TextSize    float64 `json:"textSize"`
	Drag        bool    `json:"drag"`    // the person can move it with the mouse
	Through     bool    `json:"through"` // clicks go to whatever is behind it
	Auto        bool    `json:"auto"`    // open it when the script starts
}

func defaultDesign(n int) Design {
	return Design{N: n, X: 40 + 30*(n-1), Y: 40 + 30*(n-1), W: 320, H: 200, Color: "#1d2433", Opacity: 100, Round: 14,
		Border: 2, BorderColor: "#4b5873", TextColor: "#ffffff", TextSize: 18, Drag: true}
}

func clamp(v, lo, hi float64) float64 { return math.Min(math.Max(v, lo), hi) }

func (d *Design) tidy() {
	d.W, d.H = int(clamp(float64(d.W), 20, 4000)), int(clamp(float64(d.H), 20, 4000))
	d.X, d.Y = int(clamp(float64(d.X), -20000, 20000)), int(clamp(float64(d.Y), -20000, 20000))
	d.Opacity, d.Round = clamp(d.Opacity, 0, 100), clamp(d.Round, 0, 2000)
	d.Border, d.TextSize = clamp(d.Border, 0, 100), clamp(d.TextSize, 5, 400)
}

// Item is one thing drawn on a mini screen. Drawing with the same name again replaces it.
type Item struct {
	Kind       string // text, rect, round, circle, ring, line, bar, pic, button, view, list
	Name, Text string
	X, Y, W, H float64
	N          float64 // text size, how full a bar is, or the zoom of a live view
	Color      string
	Lines      []string
	CX, CY     int // the place a live view looks at
}

type miniScreen struct {
	Design
	shown   bool
	items   []*Item
	log     []string
	dirty   bool
	pressed string
	until   time.Time // effects vanish by themselves; mini screens don't
}

// Screens holds every mini screen and effect. The window code draws whatever is in here.
type Screens struct {
	assets func(id string) ([]byte, error)
	live   func(cx, cy, w, h int) *image.RGBA // a piece of the real screen
	onMove func(n, x, y int)

	mu      sync.Mutex
	list    map[int]*miniScreen
	clicks  map[string]int
	pics    map[string]*movie
	preview bool
	fx      int
}

func NewScreens(assets func(string) ([]byte, error), live func(cx, cy, w, h int) *image.RGBA, onMove func(n, x, y int)) *Screens {
	return &Screens{assets: assets, live: live, onMove: onMove, list: map[int]*miniScreen{}, clicks: map[string]int{}, pics: map[string]*movie{}}
}

const fxBase = 100 // effects use numbers from here on, mini screens 1 to 4

// Reset prepares the mini screens for a run.
func (s *Screens) Reset(ds []Design) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.preview = false
	for n := range s.list {
		if n < fxBase {
			delete(s.list, n)
		}
	}
	s.clicks = map[string]int{}
	for _, d := range ds {
		d.tidy()
		if d.N >= 1 && d.N < fxBase {
			s.list[d.N] = &miniScreen{Design: d, shown: d.Auto, dirty: true}
		}
	}
}

// Preview shows one design until Reset is called, so the person can drag it into place.
func (s *Screens) Preview(d Design) {
	d.Drag, d.Through, d.Auto = true, false, true
	s.Reset([]Design{d})
	s.mu.Lock()
	defer s.mu.Unlock()
	s.preview = true
	s.list[d.N].items = []*Item{{Kind: "text", Text: "Drag me into place", X: 14, Y: 12, N: d.TextSize, Color: d.TextColor}}
}

// Edit changes mini screen n, creating it when needed.
func (s *Screens) Edit(n int, f func(m *miniScreen)) {
	if n < 1 || n >= fxBase {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.list[n]
	if m == nil {
		m = &miniScreen{Design: defaultDesign(n)}
		s.list[n] = m
	}
	f(m)
	m.tidy()
	m.dirty = true
}

func (s *Screens) Get(n int) (Design, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m := s.list[n]; m != nil {
		return m.Design, m.shown
	}
	return defaultDesign(n), false
}

func (s *Screens) AnyShown() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for n, m := range s.list {
		if n < fxBase && m.shown {
			return true
		}
	}
	return false
}

// Covers reports whether a mini screen that catches clicks lies over x, y. They are always on top.
func (s *Screens) Covers(x, y int) bool { return s.At(x, y) > 0 }

// At returns the number of the mini screen that would catch a click at x, y, or 0.
func (s *Screens) At(x, y int) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	hit := 0
	for n, m := range s.list {
		if m.shown && !m.Through && n > hit && x >= m.X && y >= m.Y && x < m.X+m.W && y < m.Y+m.H {
			hit = n
		}
	}
	return hit
}

// frame is one mini screen as it should appear now. img is nil when nothing changed.
type frame struct {
	n       int
	m       *miniScreen
	d       Design
	img     *image.RGBA
	live    bool // it shows a live view
	changed bool // it will change again by itself
}

// shots lists every visible mini screen and effect, drawing those that redraw asks for.
func (s *Screens) shots(redraw func(n int, m *miniScreen, dirty bool) bool) []frame {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	var show []frame
	for n, m := range s.list {
		if n >= fxBase && now.After(m.until) {
			delete(s.list, n)
			continue
		}
		if !m.shown {
			continue
		}
		f := frame{n: n, m: m, d: m.Design}
		if redraw(n, m, m.dirty) {
			f.img, f.changed = s.render(m)
			for _, it := range m.items {
				f.live = f.live || it.Kind == "view"
			}
			m.dirty = false
		}
		show = append(show, f)
	}
	sort.Slice(show, func(i, j int) bool { return show[i].n < show[j].n })
	return show
}

func (m *miniScreen) put(it *Item) {
	for i, o := range m.items {
		if o.Name == it.Name {
			m.items[i] = it
			return
		}
	}
	if len(m.items) >= 500 {
		m.items = m.items[1:]
	}
	m.items = append(m.items, it)
}

func (m *miniScreen) remove(name string) {
	for i, o := range m.items {
		if o.Name == name {
			m.items = append(m.items[:i:i], m.items[i+1:]...)
			return
		}
	}
}

func (m *miniScreen) print(text string) {
	m.log = append(m.log, strings.Split(text, "\n")...)
	if len(m.log) > 200 {
		m.log = m.log[len(m.log)-200:]
	}
}

// Effect shows a short-lived overlay. Another one of the same sort replaces it.
func (s *Screens) Effect(slot int, d Design, secs float64, items ...*Item) {
	d.tidy()
	d.Through, d.Drag = true, false
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list[fxBase+slot] = &miniScreen{Design: d, shown: true, dirty: true, items: items,
		until: time.Now().Add(time.Duration(clamp(secs, 0.05, 600) * float64(time.Second)))}
}

// Click counts a press on a button, for "when button clicked" blocks.
func (s *Screens) Clicks(n int, name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.clicks[clickKey(n, name)]
}

func clickKey(n int, name string) string {
	return string(rune('0'+n)) + strings.ToLower(strings.TrimSpace(name))
}

func (m *miniScreen) buttonAt(x, y float64) *Item {
	for i := len(m.items) - 1; i >= 0; i-- {
		if b := m.items[i]; b.Kind == "button" && x >= b.X && y >= b.Y && x < b.X+b.W && y < b.Y+b.H {
			return b
		}
	}
	return nil
}

// Down handles a mouse press. It reports whether a button was hit and whether the screen may be dragged.
func (s *Screens) Down(n int, x, y float64) (button, drag bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.list[n]
	if m == nil {
		return
	}
	if b := m.buttonAt(x, y); b != nil {
		m.pressed, m.dirty = b.Name, true
		return true, false
	}
	return false, m.Drag
}

func (s *Screens) Up(n int, x, y float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.list[n]
	if m == nil || m.pressed == "" {
		return
	}
	if b := m.buttonAt(x, y); b != nil && b.Name == m.pressed {
		s.clicks[clickKey(n, b.Name)]++
	}
	m.pressed, m.dirty = "", true
}

// ---- drawing ----

// movie is a picture, or an animation that is played frame by frame.
type movie struct {
	still image.Image
	g     *gif.GIF
	page  *image.RGBA // the animation so far
	prev  *image.RGBA // for frames that ask to be undone
	at    int
	next  time.Time
	bad   bool
}

func openMovie(b []byte) *movie {
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width*cfg.Height > 50_000_000 {
		return &movie{bad: true}
	}
	if kind == "gif" {
		if g, err := gif.DecodeAll(bytes.NewReader(b)); err == nil && len(g.Image) > 1 {
			m := &movie{g: g, at: -1}
			m.step()
			return m
		}
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	return &movie{still: img, bad: err != nil}
}

func (m *movie) step() {
	r := image.Rect(0, 0, m.g.Config.Width, m.g.Config.Height)
	if m.at >= 0 {
		switch m.g.Disposal[m.at] {
		case gif.DisposalBackground:
			draw.Draw(m.page, m.g.Image[m.at].Bounds(), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			if m.prev != nil {
				copy(m.page.Pix, m.prev.Pix)
			}
		}
	}
	if m.at = (m.at + 1) % len(m.g.Image); m.at == 0 {
		m.page = image.NewRGBA(r)
	}
	f := m.g.Image[m.at]
	if m.g.Disposal[m.at] == gif.DisposalPrevious {
		m.prev = image.NewRGBA(r)
		copy(m.prev.Pix, m.page.Pix)
	}
	draw.Draw(m.page, f.Bounds(), f, f.Bounds().Min, draw.Over)
	d := m.g.Delay[m.at]
	if d < 2 { // browsers show "as fast as possible" animations at this speed too
		d = 10
	}
	m.next = time.Now().Add(time.Duration(d) * 10 * time.Millisecond)
}

func (m *movie) frame() image.Image {
	if m.g == nil {
		return m.still
	}
	for i := 0; i < 5 && time.Now().After(m.next); i++ {
		m.step()
	}
	return m.page
}

func (s *Screens) pic(id string) *movie {
	id, _, _ = strings.Cut(id, "|")
	if id == "" {
		return nil
	}
	m := s.pics[id]
	if m == nil {
		b, err := s.assets(id)
		if err != nil {
			m = &movie{bad: true}
		} else {
			m = openMovie(b)
		}
		s.pics[id] = m
	}
	if m.bad {
		return nil
	}
	return m
}

func hexColor(s string) color.RGBA {
	c := color.RGBA{255, 255, 255, 255}
	if len(s) == 7 && s[0] == '#' {
		v := [3]uint8{}
		for i := range v {
			for _, ch := range []byte(strings.ToLower(s[1+2*i : 3+2*i])) {
				d := ch - '0'
				if ch >= 'a' {
					d = ch - 'a' + 10
				}
				v[i] = v[i]<<4 | d&15
			}
		}
		c = color.RGBA{v[0], v[1], v[2], 255}
	}
	return c
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	f := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + .5) }
	return color.RGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 255}
}

func fade(c color.RGBA, a float64) color.Color {
	return color.NRGBA{c.R, c.G, c.B, uint8(clamp(a, 0, 1) * 255)}
}

const kappa = 0.5522848

// shape fills a rounded rectangle; a large radius makes it a circle or an oval.
func shape(dst draw.Image, x, y, w, h, r float64, c color.Color) {
	b := dst.Bounds()
	if w <= 0 || h <= 0 || x > float64(b.Dx()) || y > float64(b.Dy()) || x+w < 0 || y+h < 0 {
		return
	}
	rx, ry := math.Min(r, w/2), math.Min(r, h/2)
	z := vector.NewRasterizer(b.Dx(), b.Dy())
	f := func(v float64) float32 { return float32(v) }
	q := func(x1, y1, x2, y2, x3, y3 float64) { z.CubeTo(f(x1), f(y1), f(x2), f(y2), f(x3), f(y3)) }
	kx, ky := rx*(1-kappa), ry*(1-kappa)
	z.MoveTo(f(x+rx), f(y))
	z.LineTo(f(x+w-rx), f(y))
	q(x+w-kx, y, x+w, y+ky, x+w, y+ry)
	z.LineTo(f(x+w), f(y+h-ry))
	q(x+w, y+h-ky, x+w-kx, y+h, x+w-rx, y+h)
	z.LineTo(f(x+rx), f(y+h))
	q(x+kx, y+h, x, y+h-ky, x, y+h-ry)
	z.LineTo(f(x), f(y+ry))
	q(x, y+ky, x+kx, y, x+rx, y)
	z.ClosePath()
	z.Draw(dst, b, image.NewUniform(c), image.Point{})
}

// frameShape draws only the outline, t thick, inside the given box.
func frameShape(dst draw.Image, x, y, w, h, r, t float64, c color.Color) {
	b := dst.Bounds()
	m := image.NewAlpha(b)
	shape(m, x, y, w, h, r, color.Opaque)
	hole := image.NewAlpha(b)
	shape(hole, x+t, y+t, w-2*t, h-2*t, math.Max(0, r-t), color.Opaque)
	for i := range m.Pix {
		m.Pix[i] = uint8(max(0, int(m.Pix[i])-int(hole.Pix[i])))
	}
	draw.DrawMask(dst, b, image.NewUniform(c), image.Point{}, m, image.Point{}, draw.Over)
}

func line(dst draw.Image, x1, y1, x2, y2, t float64, c color.Color) {
	dx, dy := x2-x1, y2-y1
	l := math.Hypot(dx, dy)
	if l == 0 {
		return
	}
	nx, ny := -dy/l*t/2, dx/l*t/2
	b := dst.Bounds()
	z := vector.NewRasterizer(b.Dx(), b.Dy())
	z.MoveTo(float32(x1+nx), float32(y1+ny))
	z.LineTo(float32(x2+nx), float32(y2+ny))
	z.LineTo(float32(x2-nx), float32(y2-ny))
	z.LineTo(float32(x1-nx), float32(y1-ny))
	z.ClosePath()
	z.Draw(dst, b, image.NewUniform(c), image.Point{})
}

var fonts struct {
	once  sync.Once
	f     [2]*opentype.Font
	mu    sync.Mutex
	faces map[[2]int]font.Face
}

func face(size float64, bold bool) font.Face {
	fonts.once.Do(func() {
		dir := filepath.Join(os.Getenv("WINDIR"), "Fonts")
		for i, name := range []string{"segoeui.ttf", "segoeuib.ttf"} {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err == nil {
				fonts.f[i], err = opentype.Parse(b)
			}
			if err != nil {
				fonts.f[i], _ = opentype.Parse([][]byte{goregular.TTF, gobold.TTF}[i])
			}
		}
		fonts.faces = map[[2]int]font.Face{}
	})
	k := [2]int{int(clamp(size, 5, 400)), 0}
	if bold {
		k[1] = 1
	}
	fonts.mu.Lock()
	defer fonts.mu.Unlock()
	if len(fonts.faces) > 60 {
		fonts.faces = map[[2]int]font.Face{}
	}
	fc := fonts.faces[k]
	if fc == nil {
		fc, _ = opentype.NewFace(fonts.f[k[1]], &opentype.FaceOptions{Size: float64(k[0]), DPI: 72, Hinting: font.HintingFull})
		fonts.faces[k] = fc
	}
	return fc
}

func textWidth(t string, size float64, bold bool) float64 {
	return float64(font.MeasureString(face(size, bold), t).Ceil())
}

// write draws text with its top-left corner at x, y.
func write(dst draw.Image, t string, x, y, size float64, bold bool, c color.Color) {
	fc := face(size, bold)
	m := fc.Metrics()
	for i, l := range strings.Split(t, "\n") {
		d := font.Drawer{Dst: dst, Src: image.NewUniform(c), Face: fc, Dot: fixed.P(int(x), int(y)+m.Ascent.Ceil()+i*m.Height.Ceil())}
		d.DrawString(l)
	}
}

// wrap breaks text into lines that fit.
func wrap(t string, width, size float64) []string {
	var out []string
	for _, l := range strings.Split(t, "\n") {
		cur := ""
		for _, w := range strings.Fields(l) {
			if cur != "" && textWidth(cur+" "+w, size, false) > width {
				out = append(out, cur)
				cur = w
			} else if cur == "" {
				cur = w
			} else {
				cur += " " + w
			}
		}
		out = append(out, cur)
	}
	return out
}

// premade lists the built-in backgrounds: colors from top to bottom, then a pattern.
var premade = map[string]struct {
	stops   []string
	pattern string
}{
	"dots":   {[]string{"#f3f5f9", "#e8ecf4"}, "dots"},
	"grid":   {[]string{"#1b4b8f", "#163d75"}, "grid"},
	"night":  {[]string{"#0b1030", "#1c2352", "#3a2f63"}, "stars"},
	"sunset": {[]string{"#3b2a63", "#c8506a", "#f7a35c"}, ""},
	"ocean":  {[]string{"#7fd1e6", "#2a8fbd", "#12466f"}, "waves"},
	"forest": {[]string{"#cfe5cf", "#6fa57a", "#254f3b"}, "hills"},
	"aurora": {[]string{"#0a1c2e", "#127369", "#4bc58c", "#5a3f8f"}, "stars"},
}

func paintBack(dst *image.RGBA, name string) {
	p := premade[name]
	b := dst.Bounds()
	w, h := b.Dx(), b.Dy()
	for y := 0; y < h; y++ {
		t := float64(y) / float64(max(1, h-1)) * float64(len(p.stops)-1)
		i := min(int(t), len(p.stops)-2)
		c := mix(hexColor(p.stops[i]), hexColor(p.stops[i+1]), t-float64(i))
		draw.Draw(dst, image.Rect(0, y, w, y+1), image.NewUniform(c), image.Point{}, draw.Src)
	}
	switch p.pattern {
	case "dots":
		for y := 10; y < h; y += 20 {
			for x := 10; x < w; x += 20 {
				draw.Draw(dst, image.Rect(x, y, x+2, y+2), image.NewUniform(hexColor("#b9c2d4")), image.Point{}, draw.Src)
			}
		}
	case "grid":
		c := image.NewUniform(fade(hexColor("#ffffff"), .16))
		for x := 0; x < w; x += 20 {
			draw.Draw(dst, image.Rect(x, 0, x+1, h), c, image.Point{}, draw.Over)
		}
		for y := 0; y < h; y += 20 {
			draw.Draw(dst, image.Rect(0, y, w, y+1), c, image.Point{}, draw.Over)
		}
	case "stars":
		v := uint32(7)
		for i := 0; i < w*h/900+6; i++ { // the same sky every time
			v = v*1664525 + 1013904223
			x, y := int(v>>8)%w, int(v>>20)%max(1, h*3/4)
			s := 1 + int(v>>30)/3
			draw.Draw(dst, image.Rect(x, y, x+s, y+s), image.NewUniform(fade(hexColor("#ffffff"), .35+float64(v>>28)/28)), image.Point{}, draw.Over)
		}
	case "waves", "hills":
		amp, col := 0.035, "#0d3557"
		if p.pattern == "hills" {
			amp, col = 0.09, "#16382a"
		}
		for i := 0; i < 3; i++ {
			c := image.NewUniform(fade(hexColor(col), .28))
			for x := 0; x < w; x++ {
				y := float64(h) * (.5 + .17*float64(i) + amp*math.Sin(float64(x)/float64(w)*math.Pi*float64(3+2*i)+float64(i)*1.7))
				draw.Draw(dst, image.Rect(x, int(y), x+1, h), c, image.Point{}, draw.Over)
			}
		}
	}
}

// cover scales a picture to fill the whole box, cutting off what sticks out.
func cover(dst *image.RGBA, r image.Rectangle, src image.Image) {
	b := src.Bounds()
	k := math.Max(float64(r.Dx())/float64(b.Dx()), float64(r.Dy())/float64(b.Dy()))
	w, h := float64(r.Dx())/k, float64(r.Dy())/k
	x, y := b.Min.X+int((float64(b.Dx())-w)/2), b.Min.Y+int((float64(b.Dy())-h)/2)
	xdraw.ApproxBiLinear.Scale(dst, r, src, image.Rect(x, y, x+max(1, int(w)), y+max(1, int(h))), draw.Over, nil)
}

func box(x, y, w, h float64) image.Rectangle {
	return image.Rect(int(x), int(y), int(x+w), int(y+h))
}

// render draws the whole mini screen. again is true when it changes by itself, like a GIF.
func (s *Screens) render(m *miniScreen) (img *image.RGBA, again bool) {
	img = image.NewRGBA(image.Rect(0, 0, m.W, m.H))
	fw, fh := float64(m.W), float64(m.H)
	if _, ok := premade[m.Back]; ok && m.Pic == "" {
		paintBack(img, m.Back)
	} else if m.Color != "none" {
		draw.Draw(img, img.Bounds(), image.NewUniform(hexColor(m.Color)), image.Point{}, draw.Src)
	}
	if p := s.pic(m.Pic); p != nil {
		cover(img, img.Bounds(), p.frame())
		again = p.g != nil
	}
	if len(m.log) > 0 {
		pad := m.Border + 10
		lh := float64(face(m.TextSize, false).Metrics().Height.Ceil())
		var ls []string
		for _, l := range m.log {
			ls = append(ls, wrap(l, fw-2*pad, m.TextSize)...)
		}
		if n := max(1, int((fh-2*pad)/lh)); len(ls) > n {
			ls = ls[len(ls)-n:]
		}
		for i, l := range ls {
			write(img, l, pad, pad+float64(i)*lh, m.TextSize, false, hexColor(m.TextColor))
		}
	}
	for _, it := range m.items {
		c := hexColor(it.Color)
		switch it.Kind {
		case "text":
			write(img, it.Text, it.X, it.Y, it.N, false, c)
		case "rect":
			shape(img, it.X, it.Y, it.W, it.H, 0, c)
		case "round":
			shape(img, it.X, it.Y, it.W, it.H, math.Min(it.W, it.H)/4, c)
		case "circle":
			shape(img, it.X, it.Y, it.W, it.H, 1e6, c)
		case "ring":
			frameShape(img, it.X, it.Y, it.W, it.H, 1e6, math.Max(2, math.Min(it.W, it.H)/12), c)
		case "frame":
			frameShape(img, it.X, it.Y, it.W, it.H, it.N, math.Max(2, math.Min(it.W, it.H)/40), c)
		case "line":
			line(img, it.X, it.Y, it.X+it.W, it.Y+it.H, 3, c)
		case "bar":
			r := math.Min(it.H/2, 10)
			shape(img, it.X, it.Y, it.W, it.H, r, fade(hexColor("#808898"), .45))
			if n := clamp(it.N, 0, 100) / 100; n > 0 {
				shape(img, it.X, it.Y, math.Max(it.W*n, math.Min(it.W, 2*r)), it.H, r, c)
			}
		case "pic":
			if p := s.pic(it.Text); p != nil {
				f := p.frame()
				b := f.Bounds()
				w := clamp(it.W, 1, 4000)
				xdraw.ApproxBiLinear.Scale(img, box(it.X, it.Y, w, math.Max(1, math.Min(4000, w*float64(b.Dy())/float64(b.Dx())))), f, b, draw.Over, nil)
				again = again || p.g != nil
			}
		case "button":
			if m.pressed == it.Name {
				c = mix(c, color.RGBA{0, 0, 0, 255}, .25)
			}
			shape(img, it.X, it.Y, it.W, it.H, 8, c)
			ink := color.RGBA{255, 255, 255, 255}
			if int(c.R)*299+int(c.G)*587+int(c.B)*114 > 150000 {
				ink = color.RGBA{29, 36, 51, 255}
			}
			size := math.Min(it.H*.5, m.TextSize)
			for size > 6 && textWidth(it.Text, size, true) > it.W-8 {
				size--
			}
			lh := float64(face(size, true).Metrics().Height.Ceil())
			write(img, it.Text, it.X+(it.W-textWidth(it.Text, size, true))/2, it.Y+(it.H-lh)/2, size, true, ink)
		case "list":
			lh := float64(face(it.N, false).Metrics().Height.Ceil())
			for i, l := range it.Lines {
				y := it.Y + float64(i)*lh
				if y > fh {
					break
				}
				write(img, l, it.X, y, it.N, false, c)
			}
		case "view":
			again = true
			z := clamp(it.N, .1, 40)
			w, h := clamp(it.W, 1, 4000), clamp(it.H, 1, 4000)
			if s.live != nil {
				if p := s.live(it.CX, it.CY, max(1, int(w/z)), max(1, int(h/z))); p != nil {
					xdraw.ApproxBiLinear.Scale(img, box(it.X, it.Y, w, h), p, p.Bounds(), draw.Src, nil)
				}
			}
		}
	}
	if m.Border > 0 {
		frameShape(img, 0, 0, fw, fh, m.Round, m.Border, hexColor(m.BorderColor))
	}
	if m.Round > 0 { // cut the corners
		mask := image.NewAlpha(img.Bounds())
		shape(mask, 0, 0, fw, fh, m.Round, color.Opaque)
		for i, a := range mask.Pix {
			if a != 255 {
				for k := i * 4; k < i*4+4; k++ {
					img.Pix[k] = uint8(int(img.Pix[k]) * int(a) / 255)
				}
			}
		}
	}
	return img, again
}

// Picture renders a design for the designer's preview.
func (s *Screens) Picture(d Design) *image.RGBA {
	d.tidy()
	s.mu.Lock()
	defer s.mu.Unlock()
	img, _ := s.render(&miniScreen{Design: d, items: []*Item{
		{Kind: "text", Text: "Your text", X: d.Border + 12, Y: d.Border + 10, N: d.TextSize, Color: d.TextColor}}})
	return img
}
