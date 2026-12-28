package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// This file draws text on mini screens.

// Style is everything about how text looks besides its size and color.
type Style struct {
	Font    string  `json:"font"`
	Bold    bool    `json:"bold"`
	Italic  bool    `json:"italic"`
	Under   bool    `json:"under"`
	Strike  bool    `json:"strike"`
	Align   string  `json:"align"`   // "", center or right
	Outline float64 `json:"outline"` // how thick
	Shadow  float64 `json:"shadow"`  // how far
	Glow    float64 `json:"glow"`
	Fade    float64 `json:"fade"` // how see-through, in percent
	Angle   float64 `json:"angle"`
	Spacing float64 `json:"spacing"` // extra space between letters
	Gap     float64 `json:"gap"`     // extra space between lines
	Wrap    float64 `json:"wrap"`    // breaks lines at this width

	OutlineColor string `json:"outlineColor"`
	ShadowColor  string `json:"shadowColor"` // also the glow
	Color2       string `json:"color2"`      // makes the text a gradient
	Mark         string `json:"mark"`        // a colored box behind it
}

func (t *Style) tidy() {
	t.Outline, t.Shadow, t.Glow = clamp(t.Outline, 0, 40), clamp(t.Shadow, 0, 60), clamp(t.Glow, 0, 40)
	t.Fade, t.Angle, t.Spacing = clamp(t.Fade, 0, 100), clamp(t.Angle, -36000, 36000), clamp(t.Spacing, -50, 400)
	t.Gap, t.Wrap = clamp(t.Gap, -200, 1000), clamp(t.Wrap, 0, 4000)
}

// fontFiles names the files of the fonts that come with Windows: regular, bold, italic, both.
var fontFiles = map[string][4]string{
	"":            {"segoeui", "segoeuib", "segoeuii", "segoeuiz"},
	"arial":       {"arial", "arialbd", "ariali", "arialbi"},
	"verdana":     {"verdana", "verdanab", "verdanai", "verdanaz"},
	"trebuchet":   {"trebuc", "trebucbd", "trebucit", "trebucbi"},
	"georgia":     {"georgia", "georgiab", "georgiai", "georgiaz"},
	"times":       {"times", "timesbd", "timesi", "timesbi"},
	"impact":      {"impact"},
	"comic":       {"comic", "comicbd", "comici", "comicz"},
	"consolas":    {"consola", "consolab", "consolai", "consolaz"},
	"courier":     {"cour", "courbd", "couri", "courbi"},
	"script":      {"segoesc", "segoescb"},
	"print":       {"segoepr", "segoeprb"},
	"ink":         {"inkfree"},
	"bahnschrift": {"bahnschrift"},
	"gabriola":    {"gabriola"},
}

type faceKey struct {
	name string
	kind int // 1 for bold plus 2 for italic
	size int
}

// fonts is shared by everything that draws. A face can only be used by one drawing at a time,
// so mu is held for as long as one is in use.
var fonts struct {
	mu    sync.Mutex
	files map[faceKey]*opentype.Font
	faces map[faceKey]font.Face
	tiles map[string]*tile
}

// openFont finds the closest font there is: without bold or italic, then the usual one, then a built-in one.
func openFont(k faceKey) *opentype.Font {
	k.size = 0
	if f := fonts.files[k]; f != nil {
		return f
	}
	if fonts.files == nil {
		fonts.files = map[faceKey]*opentype.Font{}
	}
	dir := filepath.Join(os.Getenv("WINDIR"), "Fonts")
	var f *opentype.Font
	for _, kind := range []int{k.kind, k.kind & 1, 0} {
		if name := fontFiles[k.name][kind]; name != "" && f == nil {
			if b, err := os.ReadFile(filepath.Join(dir, name+".ttf")); err == nil {
				f, _ = opentype.Parse(b)
			}
		}
	}
	if f == nil {
		spare := [4][]byte{goregular.TTF, gobold.TTF, goitalic.TTF, gobolditalic.TTF}[k.kind]
		if k.name == "consolas" || k.name == "courier" {
			spare = [2][]byte{gomono.TTF, gomonobold.TTF}[k.kind&1]
		}
		f, _ = opentype.Parse(spare)
	}
	fonts.files[k] = f
	return f
}

// face needs fonts.mu to be held.
func face(size float64, st Style) font.Face {
	k := faceKey{st.Font, 0, int(clamp(size, 5, 400))}
	if st.Bold {
		k.kind |= 1
	}
	if st.Italic {
		k.kind |= 2
	}
	fc := fonts.faces[k]
	if fc == nil {
		if len(fonts.faces) > 60 || fonts.faces == nil {
			fonts.faces = map[faceKey]font.Face{}
		}
		fc, _ = opentype.NewFace(openFont(k), &opentype.FaceOptions{Size: float64(k.size), DPI: 72, Hinting: font.HintingFull})
		fonts.faces[k] = fc
	}
	return fc
}

func lineHeight(size float64, st Style) float64 {
	fonts.mu.Lock()
	defer fonts.mu.Unlock()
	return rowHeight(face(size, st), st)
}

func rowHeight(fc font.Face, st Style) float64 {
	return math.Max(1, float64(fc.Metrics().Height.Ceil())+st.Gap)
}

func measure(fc font.Face, t string, st Style) float64 {
	w := float64(font.MeasureString(fc, t).Ceil())
	if st.Spacing != 0 {
		w += st.Spacing * float64(max(0, len([]rune(t))-1))
	}
	return w
}

func textWidth(t string, size float64, st Style) float64 {
	fonts.mu.Lock()
	defer fonts.mu.Unlock()
	return measure(face(size, st), t, st)
}

// wrap breaks text into lines that fit.
func wrap(t string, width, size float64, st Style) []string {
	fonts.mu.Lock()
	defer fonts.mu.Unlock()
	return breakLines(face(size, st), t, width, st)
}

func breakLines(fc font.Face, t string, width float64, st Style) []string {
	var out []string
	for _, l := range strings.Split(t, "\n") {
		cur := ""
		for _, w := range strings.Fields(l) {
			if cur == "" {
				cur = w
			} else if measure(fc, cur+" "+w, st) > width {
				out = append(out, cur)
				cur = w
			} else {
				cur += " " + w
			}
		}
		out = append(out, cur)
	}
	return out
}

// tile is a finished piece of text. x, y is where the text begins inside it.
type tile struct {
	img  *image.RGBA
	x, y int
}

// text draws text with its top-left corner at x, y. With other alignments x is the middle or the right end.
func text(dst *image.RGBA, t string, x, y, size float64, c color.RGBA, st Style) {
	if t == "" {
		return
	}
	fonts.mu.Lock()
	defer fonts.mu.Unlock()
	fc := face(size, st)
	key := ""
	fancy := st
	fancy.Font, fancy.Bold, fancy.Italic, fancy.Align, fancy.Spacing, fancy.Gap, fancy.Wrap = "", false, false, "", 0, 0, 0
	fancy.OutlineColor, fancy.ShadowColor = "", ""
	plain := fancy == Style{}
	if !plain { // the same fancy text is often drawn again and again
		key = fmt.Sprint(t, "|", int(size), c, st)
		if o := fonts.tiles[key]; o != nil {
			o.put(dst, x, y)
			return
		}
	}
	rows := strings.Split(t, "\n")
	if st.Wrap > 0 {
		rows = breakLines(fc, t, st.Wrap, st)
	}
	lh := rowHeight(fc, st)
	if plain && len(rows) > 4 { // skip what is below the picture
		rows = rows[:min(len(rows), max(1, int((float64(dst.Rect.Max.Y)-y)/lh)+2))]
	}
	up := fc.Metrics().Ascent.Ceil()
	left := func(l string) float64 {
		switch st.Align {
		case "center":
			return -measure(fc, l, st) / 2
		case "right":
			return -measure(fc, l, st)
		}
		return 0
	}
	put := func(to draw.Image, src image.Image, l string, x, y int) {
		d := font.Drawer{Dst: to, Src: src, Face: fc, Dot: fixed.P(x, y+up)}
		if st.Spacing == 0 {
			d.DrawString(l)
			return
		}
		for _, r := range l {
			d.DrawString(string(r))
			d.Dot.X += fixed.Int26_6(st.Spacing * 64)
		}
	}
	if plain {
		src := image.NewUniform(c)
		for i, l := range rows {
			put(dst, src, l, int(x+left(l)), int(y+float64(i)*lh))
		}
		return
	}

	x0, x1 := math.Inf(1), math.Inf(-1)
	for _, l := range rows {
		a := left(l)
		x0, x1 = math.Min(x0, a), math.Max(x1, a+measure(fc, l, st))
	}
	pad := int(st.Outline+st.Shadow*1.6+st.Glow*2+size*.35) + 3
	w, h := int(x1-x0)+2*pad, int(lh*float64(len(rows)))+2*pad
	w, h = min(w, 4400), min(h, 4400)
	ox, oy := pad-int(x0), pad
	ink := image.NewAlpha(image.Rect(0, 0, w, h))
	bar := func(l string, row int, at float64) {
		a := float64(ox) + left(l)
		shape(ink, a, float64(oy)+float64(row)*lh+at, measure(fc, l, st), math.Max(1, size/14), 0, color.Opaque)
	}
	for i, l := range rows {
		put(ink, image.Opaque, l, int(float64(ox)+left(l)), oy+int(float64(i)*lh))
		if st.Under {
			bar(l, i, float64(up)+math.Max(1, size/12))
		}
		if st.Strike {
			bar(l, i, float64(up)-size*.27)
		}
	}
	o := &tile{image.NewRGBA(ink.Rect), ox, oy}
	paint := func(m *image.Alpha, c color.RGBA, dx, dy int) {
		draw.DrawMask(o.img, o.img.Rect.Add(image.Pt(dx, dy)), image.NewUniform(c), image.Point{}, m, image.Point{}, draw.Over)
	}
	if st.Mark != "" {
		e := size * .25
		shape(o.img, float64(pad)-e, float64(pad)-e/3, x1-x0+2*e, lh*float64(len(rows))-st.Gap+e*2/3, e, hexColor(st.Mark))
	}
	body := ink
	if st.Outline > 0 {
		body = grow(ink, st.Outline)
	}
	dark := color.RGBA{0, 0, 0, 255}
	if st.ShadowColor != "" {
		dark = hexColor(st.ShadowColor)
	}
	soft := func(r int) *image.Alpha {
		m := image.NewAlpha(body.Rect)
		copy(m.Pix, body.Pix)
		blur(m.Pix, w, h, 1, r)
		return m
	}
	if st.Glow > 0 {
		m := soft(max(1, int(st.Glow/2.5)))
		for i := 0; i < 3; i++ {
			paint(m, dark, 0, 0)
		}
	}
	if st.Shadow > 0 {
		paint(soft(int(st.Shadow/4)), dark, int(math.Ceil(st.Shadow*.7)), int(math.Ceil(st.Shadow*.7)))
	}
	if st.Outline > 0 {
		edge := color.RGBA{0, 0, 0, 255}
		if st.OutlineColor != "" {
			edge = hexColor(st.OutlineColor)
		}
		paint(body, edge, 0, 0)
	}
	if st.Color2 == "" {
		paint(ink, c, 0, 0)
	} else {
		to := hexColor(st.Color2)
		for i := range rows { // every line runs through both colors
			for j := 0; j <= int(lh); j++ {
				y := oy + int(float64(i)*lh) + j
				k := clamp((float64(j)-size*.25)/(size*.85), 0, 1)
				r := image.Rect(0, y, w, y+1)
				if i == 0 && j == 0 {
					r.Min.Y = 0
				}
				if i == len(rows)-1 && j == int(lh) {
					r.Max.Y = h
				}
				draw.DrawMask(o.img, r, image.NewUniform(mix(c, to, k)), image.Point{}, ink, r.Min, draw.Over)
			}
		}
	}
	if st.Angle != 0 {
		// Make room, then turn around the middle of the text.
		cx, cy := (x0+x1)/2, lh*float64(len(rows))/2
		half := int(math.Hypot(float64(w), float64(h))/2) + 2
		big := image.NewRGBA(image.Rect(0, 0, 2*half, 2*half))
		at := image.Pt(half-ox-int(cx), half-oy-int(cy))
		draw.Draw(big, o.img.Rect.Add(at), o.img, image.Point{}, draw.Src)
		o = &tile{turn(big, float64(half), float64(half), st.Angle), ox + at.X, oy + at.Y}
	}
	if st.Fade > 0 {
		for i, v := range o.img.Pix {
			o.img.Pix[i] = uint8(float64(v) * (100 - st.Fade) / 100)
		}
	}
	if len(fonts.tiles) > 120 || fonts.tiles == nil {
		fonts.tiles = map[string]*tile{}
	}
	if w*h < 2_000_000 {
		fonts.tiles[key] = o
	}
	o.put(dst, x, y)
}

func (o *tile) put(dst *image.RGBA, x, y float64) {
	draw.Draw(dst, o.img.Rect.Add(image.Pt(int(clamp(x, -1e6, 1e6))-o.x, int(clamp(y, -1e6, 1e6))-o.y)), o.img, image.Point{}, draw.Over)
}

// grow makes a mask thicker by r pixels in every direction.
func grow(m *image.Alpha, r float64) *image.Alpha {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	o := image.NewAlpha(m.Rect)
	copy(o.Pix, m.Pix)
	stamp := func(dx, dy int) {
		for y := max(0, dy); y < min(h, h+dy); y++ {
			a, b := max(0, dx), min(w, w+dx)
			if a >= b {
				return
			}
			to, from := o.Pix[y*w+a:y*w+b], m.Pix[(y-dy)*w+a-dx:]
			for i := range to {
				if from[i] > to[i] {
					to[i] = from[i]
				}
			}
		}
	}
	for q := r; q > 0; q -= math.Max(1.5, r/3) {
		n := max(8, int(q*5))
		for i := 0; i < n; i++ {
			s, c := math.Sincos(float64(i) / float64(n) * 2 * math.Pi)
			stamp(int(math.Round(c*q)), int(math.Round(s*q)))
		}
	}
	return o
}
