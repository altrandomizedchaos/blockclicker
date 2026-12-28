package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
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

	Color2      string  `json:"color2"` // the second color of a gradient
	Grad        string  `json:"grad"`   // "", down, right, diagonal or round
	Shape       string  `json:"shape"`  // "" for a rounded box, or oval, cut, hexagon, bubble...
	BorderStyle string  `json:"borderStyle"`
	Title       string  `json:"title"` // text on a bar along the top
	TitleColor  string  `json:"titleColor"`
	Close       bool    `json:"close"` // a button that hides it
	Fit         string  `json:"fit"`   // how a picture fills the background: "", whole, stretch or tile
	Dim         float64 `json:"dim"`   // darkens the background, in percent
	Blur        float64 `json:"blur"`
	Pad         float64 `json:"pad"` // extra space around printed text
	Style       Style   `json:"style"`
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
	d.Dim, d.Blur, d.Pad = clamp(d.Dim, 0, 100), clamp(d.Blur, 0, 40), clamp(d.Pad, 0, 1000)
	d.Style.tidy()
}

// top is the height of the title bar.
func (d *Design) top() float64 {
	if d.Title == "" {
		return 0
	}
	return math.Round(clamp(d.TextSize, 12, 22)*1.35 + 10 + d.Border)
}

// closeBox is where the closing button sits.
func (d *Design) closeBox() (x, y, size float64) {
	const z = 18
	y = d.Border + 7
	if t := d.top(); t > 0 {
		y = (t + d.Border - z) / 2
	}
	return float64(d.W) - d.Border - z - 7, y, z
}

// Item is one thing drawn on a mini screen. Drawing with the same name again replaces it.
type Item struct {
	Kind       string // text, rect, round, circle, ring, line, bar, pic, button, view, list
	Name, Text string
	X, Y, W, H float64
	N          float64 // text size, how full a bar is, or the zoom of a live view
	Color      string
	Lines      []string
	Nums       []float64
	CX, CY     int // the place a live view looks at
	Img        image.Image
}

type miniScreen struct {
	Design
	shown   bool
	items   []*Item
	log     []string
	dirty   bool
	pressed string
	until   time.Time         // effects vanish by themselves; mini screens don't
	styles  map[string]*Style // looks that blocks gave to one named thing
	follow  bool              // it stays next to the pointer, fx, fy away from it
	fx, fy  int
}

// style is how a named thing looks. Without a style of its own it uses the screen's.
func (m *miniScreen) style(name string) Style {
	if t := m.styles[name]; t != nil {
		return *t
	}
	return m.Style
}

// restyle changes one named thing, or everything on the screen when there is no name.
func (m *miniScreen) restyle(name string, f func(*Style)) {
	if name == "" {
		f(&m.Style)
		for _, t := range m.styles {
			f(t)
			t.tidy()
		}
		return
	}
	t := m.styles[name]
	if t == nil {
		if len(m.styles) >= 500 {
			return
		}
		if m.styles == nil {
			m.styles = map[string]*Style{}
		}
		c := m.Style
		t = &c
		m.styles[name] = t
	}
	f(t)
	t.tidy()
}

// Screens holds every mini screen and effect. The window code draws whatever is in here.
type Screens struct {
	assets func(id string) ([]byte, error)
	live   func(cx, cy, w, h int) *image.RGBA // a piece of the real screen
	onMove func(n, x, y int)
	cursor func() (int, int)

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
	m := s.get(n)
	f(m)
	m.tidy()
	m.dirty = true
}

func (s *Screens) get(n int) *miniScreen {
	m := s.list[n]
	if m == nil {
		m = &miniScreen{Design: defaultDesign(n), dirty: true}
		s.list[n] = m
	}
	return m
}

// Shift changes only the place or the opacity of mini screen n, which needs no new drawing.
func (s *Screens) Shift(n int, f func(m *miniScreen)) {
	if n < 1 || n >= fxBase {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.get(n)
	f(m)
	m.tidy()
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
		if m.follow && s.cursor != nil {
			x, y := s.cursor()
			m.X, m.Y = x+m.fx, y+m.fy
			m.tidy()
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

const closeName = "\x00close" // no button from a script can have this name

func (m *miniScreen) buttonAt(x, y float64) *Item {
	if m.Close {
		if bx, by, z := m.closeBox(); x >= bx-4 && y >= by-4 && x < bx+z+4 && y < by+z+4 {
			return &Item{Name: closeName}
		}
	}
	y -= m.top()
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
	return false, m.Drag && !m.follow
}

func (s *Screens) Up(n int, x, y float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.list[n]
	if m == nil || m.pressed == "" {
		return
	}
	if b := m.buttonAt(x, y); b != nil && b.Name == m.pressed {
		if b.Name == closeName {
			m.shown = false
		} else {
			s.clicks[clickKey(n, b.Name)]++
		}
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

// render draws the whole mini screen. again is true when it changes by itself, like a GIF.
func (s *Screens) render(m *miniScreen) (img *image.RGBA, again bool) {
	img = image.NewRGBA(image.Rect(0, 0, m.W, m.H))
	fw, fh, top := float64(m.W), float64(m.H), m.top()
	b := (*image.RGBA)(nil)
	if m.Pic == "" {
		b = backdrop(m.Back, m.W, m.H)
	}
	plain := false
	if b != nil {
		copy(img.Pix, b.Pix)
	} else if m.Color != "none" {
		if plain = m.Grad == "" || m.Color2 == ""; plain {
			draw.Draw(img, img.Rect, image.NewUniform(hexColor(m.Color)), image.Point{}, draw.Src)
		} else {
			gradient(img, hexColor(m.Color), hexColor(m.Color2), m.Grad)
		}
	}
	if p := s.pic(m.Pic); p != nil {
		fill(img, img.Rect, p.frame(), m.Fit)
		again, plain = p.g != nil, false
	}
	if m.Color != "none" {
		if m.Blur > 0 && !plain {
			blur(img.Pix, m.W, m.H, 4, int(m.Blur))
		}
		if m.Dim > 0 {
			draw.Draw(img, img.Rect, image.NewUniform(color.NRGBA{0, 0, 0, uint8(m.Dim * 2.55)}), image.Point{}, draw.Over)
		}
	}
	if len(m.log) > 0 {
		pad, st := m.Border+10+m.Pad, m.Style
		st.Wrap, st.Angle = 0, 0
		fit := max(1, int((fh-top-2*pad)/lineHeight(m.TextSize, st)))
		var ls []string
		for i := len(m.log) - 1; i >= 0 && len(ls) < fit; i-- { // from the newest line up, until it is full
			ls = append(wrap(m.log[i], fw-2*pad, m.TextSize, st), ls...)
		}
		ls = ls[max(0, len(ls)-fit):]
		y := top + pad
		if k, ok := map[string]float64{"oval": .5, "hexagon": .5, "diamond": .5, "heart": .42, "star": .52}[m.Shape]; ok { // these have no corner to write in
			if y = math.Max(y, top+(fh-top)*k-float64(len(ls))*lineHeight(m.TextSize, st)/2); st.Align == "" {
				st.Align = "center"
			}
		}
		x := map[string]float64{"": pad, "center": fw / 2, "right": fw - pad}[st.Align]
		text(img, strings.Join(ls, "\n"), x, y, m.TextSize, hexColor(m.TextColor), st)
	}
	for _, it := range m.items {
		at, st := *it, m.style(it.Name)
		at.Y += top
		if it.Kind == "text" || it.Kind == "list" || it.Kind == "button" || st.Angle == 0 && st.Fade == 0 {
			again = s.item(img, m, &at, st) || again
			continue
		}
		one := image.NewRGBA(img.Rect) // turned or see-through things are drawn on their own first
		again = s.item(one, m, &at, st) || again
		if st.Angle != 0 {
			h := at.H
			if it.Kind == "pic" {
				h = at.W
				if p := s.pic(it.Text); p != nil {
					h *= shapeOf(p.frame())
				}
			}
			one = turn(one, at.X+at.W/2, at.Y+h/2, st.Angle)
		}
		draw.DrawMask(img, img.Rect, one, image.Point{}, image.NewUniform(color.Alpha{uint8((100 - st.Fade) * 2.55)}), image.Point{}, draw.Over)
	}
	if top > 0 {
		bar := hexColor(orElse(m.TitleColor, m.BorderColor))
		draw.Draw(img, image.Rect(0, 0, m.W, int(top)), image.NewUniform(bar), image.Point{}, draw.Src)
		size, st := clamp(m.TextSize, 12, 22), Style{Font: m.Style.Font, Bold: true}
		text(img, m.Title, m.Border+12, (top+m.Border-lineHeight(size, st))/2, size, inkOn(bar), st)
	}
	if m.Close {
		x, y, z := m.closeBox()
		red := color.RGBA{214, 69, 65, 255}
		if m.pressed == closeName {
			red = color.RGBA{150, 40, 38, 255}
		}
		shape(img, x, y, z, z, 5, red)
		line(img, x+5, y+5, x+z-5, y+z-5, 2, color.White)
		line(img, x+z-5, y+5, x+5, y+z-5, 2, color.White)
	}
	trimEdge(img, &m.Design)
	return img, again
}

// shapeOf is a picture's height for a width of 1.
func shapeOf(p image.Image) float64 { b := p.Bounds(); return float64(b.Dy()) / float64(b.Dx()) }

// item draws one thing on a mini screen.
func (s *Screens) item(img *image.RGBA, m *miniScreen, it *Item, st Style) (again bool) {
	c := hexColor(it.Color)
	switch it.Kind {
	case "text":
		text(img, it.Text, it.X, it.Y, it.N, c, st)
	case "rect":
		shape(img, it.X, it.Y, it.W, it.H, 0, c)
	case "round":
		shape(img, it.X, it.Y, it.W, it.H, math.Min(it.W, it.H)/4, c)
	case "circle":
		shape(img, it.X, it.Y, it.W, it.H, 1e6, c)
	case "ring":
		frameShape(img, it.X, it.Y, it.W, it.H, 1e6, math.Max(2, math.Min(it.W, it.H)/12), c)
	case "frame":
		frameShape(img, it.X, it.Y, it.W, it.H, 0, math.Max(2, math.Min(it.W, it.H)/40), c)
	case "line":
		line(img, it.X, it.Y, it.X+it.W, it.Y+it.H, 3, c)
	case "bar":
		r := math.Min(it.H/2, 10)
		shape(img, it.X, it.Y, it.W, it.H, r, fade(hexColor("#808898"), .45))
		if n := clamp(it.N, 0, 100) / 100; n > 0 {
			shape(img, it.X, it.Y, math.Max(it.W*n, math.Min(it.W, 2*r)), it.H, r, c)
		}
	case "dial":
		dial(img, it.X, it.Y, it.W, clamp(it.N, 0, 100)/100, c)
	case "chart-line", "chart-bars":
		chart(img, it, c)
	case "pic":
		if p := s.pic(it.Text); p != nil {
			f, w := p.frame(), clamp(it.W, 1, 4000)
			xdraw.ApproxBiLinear.Scale(img, box(it.X, it.Y, w, clamp(w*shapeOf(f), 1, 4000)), f, f.Bounds(), draw.Over, nil)
			again = p.g != nil
		}
	case "image":
		xdraw.ApproxBiLinear.Scale(img, box(it.X, it.Y, it.W, it.H), it.Img, it.Img.Bounds(), draw.Src, nil)
	case "button":
		if m.pressed == it.Name {
			c = mix(c, color.RGBA{0, 0, 0, 255}, .25)
		}
		shape(img, it.X, it.Y, it.W, it.H, 8, c)
		t := Style{Font: st.Font, Bold: true, Italic: st.Italic, Under: st.Under}
		size := math.Min(it.H*.5, m.TextSize)
		for size > 6 && textWidth(it.Text, size, t) > it.W-8 {
			size--
		}
		text(img, it.Text, it.X+(it.W-textWidth(it.Text, size, t))/2, it.Y+(it.H-lineHeight(size, t))/2, size, inkOn(c), t)
	case "list":
		st.Wrap, st.Angle = 0, 0
		n := int(clamp((float64(m.H)-it.Y)/lineHeight(it.N, st)+1, 0, float64(len(it.Lines))))
		text(img, strings.Join(it.Lines[:n], "\n"), it.X, it.Y, it.N, c, st)
	case "view":
		again = true
		z, w, h := clamp(it.N, .1, 40), clamp(it.W, 1, 4000), clamp(it.H, 1, 4000)
		if s.live != nil {
			if p := s.live(it.CX, it.CY, max(1, int(w/z)), max(1, int(h/z))); p != nil {
				xdraw.ApproxBiLinear.Scale(img, box(it.X, it.Y, w, h), p, p.Bounds(), draw.Src, nil)
			}
		}
	default:
		if p := polygons[it.Kind]; p != nil {
			poly(img, it.X, it.Y, it.W, it.H, c, p)
		}
	}
	return again
}

// Picture renders a design for the designer's preview.
func (s *Screens) Picture(d Design) *image.RGBA {
	d.tidy()
	s.mu.Lock()
	defer s.mu.Unlock()
	img, _ := s.render(&miniScreen{Design: d, log: []string{"Your text", "looks like this"}})
	return img
}
