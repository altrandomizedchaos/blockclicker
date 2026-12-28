package main

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// This file runs the mini screen, effect, sound and list blocks.

const maxList = 200000

func screenNo(n *Node) int { v, _ := strconv.Atoi(n.Fields["SCR"]); return v }

func (r *runner) sound(wait bool, op string, data map[string]any) {
	data["op"] = op
	r.e.sound(r.ctx, wait, data)
}

// more runs one of the newer blocks. known is false when it isn't one of them.
func (r *stack) more(n *Node) (known bool) {
	f, sc := n.Fields, r.e.screens
	edit := func(fn func(m *miniScreen)) { sc.Edit(screenNo(n), fn) }
	shift := func(fn func(m *miniScreen)) { sc.Shift(screenNo(n), fn) }
	put := func(it *Item) {
		it.Color = f["COLOR"]
		if it.Name == "" {
			it.Name = r.str(n, "NAME")
		}
		edit(func(m *miniScreen) { m.put(it) })
	}
	num := func(name string) float64 { return clamp(r.num(n, name), -1e5, 1e5) }

	switch n.Op {
	case "scr_show":
		edit(func(m *miniScreen) { m.shown = f["DIR"] == "show" || f["DIR"] == "flip" && !m.shown })
	case "scr_move":
		if x, y, ok := r.pos(n, "POS"); ok {
			shift(func(m *miniScreen) { m.X, m.Y, m.follow = x, y, false })
		}
	case "scr_glide":
		x1, y1, ok := r.pos(n, "POS")
		d := r.secs(n, "SECS")
		if !ok {
			return true
		}
		at, _ := sc.Get(screenNo(n))
		for t0 := time.Now(); time.Since(t0) < d; {
			p := float64(time.Since(t0)) / float64(d)
			p = p * p * (3 - 2*p) // ease in and out
			shift(func(m *miniScreen) {
				m.follow = false
				m.X, m.Y = at.X+int(math.Round(p*float64(x1-at.X))), at.Y+int(math.Round(p*float64(y1-at.Y)))
			})
			if !sleep(r.ctx, 25*time.Millisecond) {
				return true
			}
		}
		shift(func(m *miniScreen) { m.X, m.Y = x1, y1 })
	case "scr_size":
		w, h := num("W"), num("H")
		edit(func(m *miniScreen) { m.W, m.H = int(w), int(h) })
	case "scr_set":
		v := num("N")
		edit(func(m *miniScreen) {
			switch f["PROP"] {
			case "opacity":
				m.Opacity = v
			case "round":
				m.Round = v
			case "border":
				m.Border = v
			case "text":
				m.TextSize = v
			case "dim":
				m.Dim = v
			case "blur":
				m.Blur = v
			case "pad":
				m.Pad = v
			}
		})
	case "scr_color":
		edit(func(m *miniScreen) {
			switch f["PROP"] {
			case "back":
				m.Color, m.Back, m.Pic, m.Grad = f["COLOR"], "", "", ""
			case "border":
				m.BorderColor = f["COLOR"]
			case "title":
				m.TitleColor = f["COLOR"]
			case "text":
				m.TextColor = f["COLOR"]
			}
		})
	case "scr_back":
		edit(func(m *miniScreen) { m.Back, m.Pic = f["BACK"], "" })
	case "scr_backpic":
		edit(func(m *miniScreen) {
			if m.Pic = f["PIC"]; f["FIT"] != "" {
				m.Fit = strings.TrimPrefix(f["FIT"], "cover")
			}
		})
	case "scr_gradient":
		edit(func(m *miniScreen) {
			m.Color, m.Color2, m.Grad, m.Back, m.Pic = f["COLOR"], f["COLOR2"], f["HOW"], "", ""
		})
	case "scr_form":
		edit(func(m *miniScreen) { m.Shape = strings.TrimPrefix(f["SHAPE"], "round") })
	case "scr_border":
		w := num("N")
		edit(func(m *miniScreen) {
			m.Border, m.BorderColor, m.BorderStyle = w, f["COLOR"], strings.TrimPrefix(f["HOW"], "solid")
		})
	case "scr_title":
		t := r.str(n, "TEXT")
		edit(func(m *miniScreen) { m.Title, m.TitleColor = strings.ReplaceAll(t, "\n", " "), f["COLOR"] })
	case "scr_follow":
		x, y := r.coord(n, "X"), r.coord(n, "Y")
		shift(func(m *miniScreen) { m.follow, m.fx, m.fy = true, x, y })
	case "scr_unfollow":
		shift(func(m *miniScreen) { m.follow = false })
	case "scr_fade":
		to, d := clamp(num("N"), 0, 100), r.secs(n, "SECS")
		at, _ := sc.Get(screenNo(n))
		for t0 := time.Now(); time.Since(t0) < d; {
			p := float64(time.Since(t0)) / float64(d)
			shift(func(m *miniScreen) { m.Opacity = at.Opacity + (to-at.Opacity)*p })
			if !sleep(r.ctx, 25*time.Millisecond) {
				return true
			}
		}
		shift(func(m *miniScreen) { m.Opacity = to })
	case "txt_font":
		name := r.str(n, "NAME")
		edit(func(m *miniScreen) {
			m.restyle(name, func(t *Style) { t.Font = strings.TrimPrefix(f["FONT"], "segoe") })
		})
	case "txt_turn":
		name, on := r.str(n, "NAME"), f["ON"] == "on"
		edit(func(m *miniScreen) {
			m.restyle(name, func(t *Style) {
				*map[string]*bool{"bold": &t.Bold, "italic": &t.Italic, "under": &t.Under, "strike": &t.Strike}[orElse(f["PROP"], "bold")] = on
			})
		})
	case "txt_align":
		name := r.str(n, "NAME")
		edit(func(m *miniScreen) {
			m.restyle(name, func(t *Style) { t.Align = strings.TrimPrefix(f["ALIGN"], "left") })
		})
	case "txt_set":
		name, v := r.str(n, "NAME"), num("N")
		edit(func(m *miniScreen) {
			m.restyle(name, func(t *Style) {
				p := map[string]*float64{"outline": &t.Outline, "shadow": &t.Shadow, "glow": &t.Glow, "fade": &t.Fade, "angle": &t.Angle, "spacing": &t.Spacing, "gap": &t.Gap, "wrap": &t.Wrap}[f["PROP"]]
				if p != nil {
					*p = v
				}
			})
		})
	case "txt_color":
		name := r.str(n, "NAME")
		edit(func(m *miniScreen) {
			m.restyle(name, func(t *Style) {
				p := map[string]*string{"outline": &t.OutlineColor, "shadow": &t.ShadowColor, "second": &t.Color2, "mark": &t.Mark}[f["PROP"]]
				if p != nil {
					*p = f["COLOR"]
				}
			})
		})
	case "txt_plain":
		name := r.str(n, "NAME")
		edit(func(m *miniScreen) { m.restyle(name, func(t *Style) { *t = Style{} }) })
	case "scr_option":
		on := f["ON"] == "on"
		edit(func(m *miniScreen) {
			switch f["PROP"] {
			case "through":
				m.Through = on
			case "close":
				m.Close = on
			default:
				m.Drag = on
			}
		})
	case "scr_print":
		t := r.str(n, "TEXT")
		edit(func(m *miniScreen) { m.print(t) })
	case "scr_text":
		put(&Item{Kind: "text", Text: r.str(n, "TEXT"), X: num("X"), Y: num("Y"), N: num("SIZE")})
	case "scr_shape":
		put(&Item{Kind: f["SHAPE"], X: num("X"), Y: num("Y"), W: num("W"), H: num("H")})
	case "scr_bar":
		put(&Item{Kind: "bar", N: num("N"), X: num("X"), Y: num("Y"), W: num("W"), H: num("H")})
	case "scr_dial":
		put(&Item{Kind: "dial", N: num("N"), X: num("X"), Y: num("Y"), W: num("W"), H: num("W")})
	case "scr_chart":
		l := n.list(r).copy()
		l = l[max(0, len(l)-500):] // the newest ones
		it := &Item{Kind: "chart-" + f["HOW"], Name: "chart " + f["LIST"], X: num("X"), Y: num("Y"), W: num("W"), H: num("H")}
		for _, v := range l {
			it.Nums = append(it.Nums, clamp(toNum(v), -1e12, 1e12))
		}
		put(it)
	case "scr_pic":
		put(&Item{Kind: "pic", Text: f["PIC"], X: num("X"), Y: num("Y"), W: num("W")})
	case "scr_button":
		name := r.str(n, "NAME")
		put(&Item{Kind: "button", Name: name, Text: name, X: num("X"), Y: num("Y"), W: num("W"), H: num("H")})
	case "scr_list":
		l := n.list(r).copy()
		lines := make([]string, 0, min(len(l), 200))
		for i, v := range l[:min(len(l), 200)] {
			lines = append(lines, strconv.Itoa(i+1)+".  "+toStr(v))
		}
		put(&Item{Kind: "list", Name: "list " + f["LIST"], Lines: lines, X: num("X"), Y: num("Y"), N: num("SIZE")})
	case "scr_view":
		if x, y, ok := r.pos(n, "POS"); ok {
			put(&Item{Kind: "view", Name: "live view", CX: x, CY: y, N: num("ZOOM"), X: num("X"), Y: num("Y"), W: num("W"), H: num("H")})
		}
	case "scr_remove":
		name := r.str(n, "NAME")
		edit(func(m *miniScreen) { m.remove(name) })
	case "scr_clear":
		edit(func(m *miniScreen) { m.items, m.log = nil, nil })

	case "fx_notify", "fx_banner":
		t := r.str(n, "TEXT")
		secs := 4.0
		size := 17.0
		if n.Op == "fx_banner" {
			secs, size = num("SECS"), 44
		}
		x0, y0, w, h := r.e.be.Screen()
		var st Style
		ls := wrap(t, float64(w)*map[bool]float64{true: .8, false: .25}[n.Op == "fx_banner"], size, st)
		tw := 0.0
		for _, l := range ls {
			tw = math.Max(tw, textWidth(l, size, st))
		}
		lh := lineHeight(size, st)
		d := defaultDesign(1)
		d.W, d.H = int(tw)+44, int(lh*float64(len(ls)))+30
		d.TextSize, d.TextColor, d.Opacity = size, "#ffffff", 95
		it := &Item{Kind: "text", Text: strings.Join(ls, "\n"), X: 22, Y: 15, N: size, Color: "#ffffff"}
		if n.Op == "fx_notify" {
			d.X, d.Y = x0+w-d.W-20, y0+h-d.H-64
			sc.Effect(0, d, secs, it)
		} else {
			d.X, d.Y = x0+(w-d.W)/2, y0+h/5
			d.BorderColor, d.Border = f["COLOR"], 4
			sc.Effect(1, d, secs, it)
		}
	case "fx_text":
		t := r.str(n, "TEXT")
		st := Style{Font: strings.TrimPrefix(f["FONT"], "segoe"), Bold: true, Outline: 3, OutlineColor: f["COLOR2"], Align: "center"}
		size := clamp(num("SIZE"), 5, 400)
		x0, y0, w, h := r.e.be.Screen()
		st.Wrap = math.Min(float64(w)*.9, 3900)
		rows := len(wrap(t, st.Wrap, size, st))
		d := defaultDesign(1)
		d.Color, d.Border, d.Round = "none", 0, 0
		d.W, d.H = min(w, 4000), int(lineHeight(size, st)*float64(rows))+24
		d.X, d.Y = x0+(w-d.W)/2, y0+(h-d.H)/2
		if f["WHERE"] == "top" {
			d.Y = y0 + h/20
		} else if f["WHERE"] == "bottom" {
			d.Y = y0 + h - h/12 - d.H
		}
		d.Style = st
		sc.Effect(1, d, num("SECS"), &Item{Kind: "text", Text: t, X: float64(d.W) / 2, Y: 12, N: size, Color: f["COLOR"]})
	case "fx_mark":
		if x, y, ok := r.pos(n, "POS"); ok {
			d := defaultDesign(1)
			d.W, d.H, d.X, d.Y, d.Color, d.Border, d.Round = 64, 64, x-32, y-32, "none", 0, 0
			sc.Effect(2, d, num("SECS"), &Item{Kind: "ring", W: 64, H: 64, Color: f["COLOR"]})
		}
	case "fx_flash":
		x0, y0, w, h := r.e.be.Screen()
		d := defaultDesign(1)
		d.X, d.Y, d.W, d.H, d.Color, d.Round, d.Border, d.BorderColor, d.Opacity = x0, y0, w, h, "none", 0, 14, f["COLOR"], 85
		sc.Effect(3, d, num("SECS"))

	case "snd_play":
		r.sound(false, "play", map[string]any{"sound": f["SND"]})
	case "snd_wait":
		r.sound(true, "play", map[string]any{"sound": f["SND"]})
	case "snd_note":
		s := clamp(r.num(n, "SECS"), 0.02, 60)
		r.sound(false, "note", map[string]any{"note": f["NOTE"], "secs": s})
		sleep(r.ctx, time.Duration(s*float64(time.Second)))
	case "snd_freq":
		s := clamp(r.num(n, "SECS"), 0.02, 60)
		r.sound(false, "note", map[string]any{"hz": clamp(r.num(n, "HZ"), 20, 20000), "secs": s})
		sleep(r.ctx, time.Duration(s*float64(time.Second)))
	case "snd_speak":
		r.sound(true, "speak", map[string]any{"text": r.str(n, "TEXT")})
	case "snd_volume":
		r.sound(false, "volume", map[string]any{"n": clamp(r.num(n, "N"), 0, 100)})
	case "snd_stop":
		r.sound(false, "stop", map[string]any{})

	default:
		return false
	}
	return true
}

// moreVal answers the newer reporter blocks.
func (r *stack) moreVal(c *Node) V {
	f := c.Fields
	switch c.Op {
	case "scr_get":
		d, _ := r.e.screens.Get(screenNo(c))
		return Num(float64(map[string]int{"x": d.X, "y": d.Y, "w": d.W, "h": d.H}[f["PROP"]]))
	case "scr_is":
		d, shown := r.e.screens.Get(screenNo(c))
		if f["WHAT"] == "mouse" {
			x, y := r.e.be.CursorPos()
			return Bool(shown && x >= d.X && y >= d.Y && x < d.X+d.W && y < d.Y+d.H)
		}
		return Bool(shown)
	}
	return V{}
}

// buttonHat runs a stack each time a mini screen button is clicked.
func (r *runner) buttonHat(h Hat) {
	n, _ := strconv.Atoi(h.Screen)
	seen := r.e.screens.Clicks(n, h.Key)
	for sleep(r.ctx, 15*time.Millisecond) {
		if c := r.e.screens.Clicks(n, h.Key); c != seen {
			seen = c
			r.start(h)
		}
	}
}
