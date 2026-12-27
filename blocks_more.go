package main

import (
	"math"
	"math/rand"
	"strconv"
	"strings"
	"time"
)

// This file runs the mini screen, effect, sound and list blocks.

const maxList = 200000

func (r *runner) str(n *Node, name string) string { return toStr(r.val(n, name)) }

func screenNo(n *Node) int { v, _ := strconv.Atoi(n.Fields["SCR"]); return v }

// list reads a list; the copy is safe to use without the lock.
func (r *runner) list(n *Node) []any {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]any(nil), r.lists[n.Fields["LIST"]]...)
}

func (r *runner) editList(n *Node, f func([]any) []any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	l := f(r.lists[n.Fields["LIST"]])
	if len(l) > maxList {
		l = l[:maxList]
	}
	r.lists[n.Fields["LIST"]] = l
}

// place turns a list position, counted from 1, into an index. ok is false outside the list.
func (r *runner) place(n *Node, length int) (int, bool) {
	v := math.Round(r.num(n, "N"))
	return int(clamp(v, 0, maxList+2)) - 1, v >= 1 && v <= float64(length)
}

func alike(a, b any) bool {
	if x, ok := asNum(a); ok {
		if y, ok := asNum(b); ok {
			return x == y
		}
	}
	return strings.EqualFold(toStr(a), toStr(b))
}

func remove(l []any, i int) []any { return append(append([]any(nil), l[:i]...), l[i+1:]...) }

func (r *runner) sound(wait bool, op string, data map[string]any) {
	data["op"] = op
	r.e.sound(r.ctx, wait, data)
}

// more runs one of the newer blocks. known is false when it isn't one of them.
func (r *runner) more(n *Node) (known bool) {
	f, sc := n.Fields, r.e.screens
	edit := func(fn func(m *miniScreen)) { sc.Edit(screenNo(n), fn) }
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
		edit(func(m *miniScreen) { m.shown = f["DIR"] != "hide" })
	case "scr_move":
		if x, y, ok := r.pos(n, "POS"); ok {
			edit(func(m *miniScreen) { m.X, m.Y = x, y })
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
			edit(func(m *miniScreen) {
				m.X, m.Y = at.X+int(math.Round(p*float64(x1-at.X))), at.Y+int(math.Round(p*float64(y1-at.Y)))
			})
			if !sleep(r.ctx, 25*time.Millisecond) {
				return true
			}
		}
		edit(func(m *miniScreen) { m.X, m.Y = x1, y1 })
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
			}
		})
	case "scr_color":
		edit(func(m *miniScreen) {
			switch f["PROP"] {
			case "back":
				m.Color, m.Back, m.Pic = f["COLOR"], "", ""
			case "border":
				m.BorderColor = f["COLOR"]
			case "text":
				m.TextColor = f["COLOR"]
			}
		})
	case "scr_back":
		edit(func(m *miniScreen) { m.Back, m.Pic = f["BACK"], "" })
	case "scr_backpic":
		edit(func(m *miniScreen) { m.Pic = f["PIC"] })
	case "scr_option":
		on := f["ON"] == "on"
		edit(func(m *miniScreen) {
			if f["PROP"] == "through" {
				m.Through = on
			} else {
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
	case "scr_pic":
		put(&Item{Kind: "pic", Text: f["PIC"], X: num("X"), Y: num("Y"), W: num("W")})
	case "scr_button":
		name := r.str(n, "NAME")
		put(&Item{Kind: "button", Name: name, Text: name, X: num("X"), Y: num("Y"), W: num("W"), H: num("H")})
	case "scr_list":
		l := r.list(n)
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
		ls := wrap(t, float64(w)*map[bool]float64{true: .8, false: .25}[n.Op == "fx_banner"], size)
		tw := 0.0
		for _, l := range ls {
			tw = math.Max(tw, textWidth(l, size, false))
		}
		lh := float64(face(size, false).Metrics().Height.Ceil())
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

	case "list_add":
		v := r.val(n, "ITEM")
		r.editList(n, func(l []any) []any { return append(l, v) })
	case "list_delete":
		if i, ok := r.place(n, len(r.list(n))); ok {
			r.editList(n, func(l []any) []any {
				if i < len(l) {
					return remove(l, i)
				}
				return l
			})
		}
	case "list_clear":
		r.editList(n, func([]any) []any { return nil })
	case "list_insert":
		v := r.val(n, "ITEM")
		if i, ok := r.place(n, len(r.list(n))+1); ok {
			r.editList(n, func(l []any) []any {
				i := min(i, len(l))
				return append(append(append([]any(nil), l[:i]...), v), l[i:]...)
			})
		}
	case "list_replace":
		v := r.val(n, "ITEM")
		if i, ok := r.place(n, len(r.list(n))); ok {
			r.editList(n, func(l []any) []any {
				l = append([]any(nil), l...)
				if i < len(l) {
					l[i] = v
				}
				return l
			})
		}
	case "list_fill":
		t, sep := r.str(n, "TEXT"), r.str(n, "SEP")
		r.editList(n, func([]any) []any {
			var l []any
			if t == "" {
				return nil
			}
			for _, p := range strings.Split(t, sep) {
				l = append(l, strings.TrimSpace(p))
			}
			return l
		})
	default:
		return false
	}
	return true
}

// moreVal answers the newer reporter blocks.
func (r *runner) moreVal(c *Node) any {
	f := c.Fields
	switch c.Op {
	case "scr_get":
		d, _ := r.e.screens.Get(screenNo(c))
		return float64(map[string]int{"x": d.X, "y": d.Y, "w": d.W, "h": d.H}[f["PROP"]])
	case "scr_is":
		d, shown := r.e.screens.Get(screenNo(c))
		if f["WHAT"] == "mouse" {
			x, y := r.e.be.CursorPos()
			return shown && x >= d.X && y >= d.Y && x < d.X+d.W && y < d.Y+d.H
		}
		return shown
	case "list_item":
		l := r.list(c)
		if i, ok := r.place(c, len(l)); ok {
			return l[i]
		}
		return ""
	case "list_random":
		if l := r.list(c); len(l) > 0 {
			return l[rand.Intn(len(l))]
		}
		return ""
	case "list_length":
		return float64(len(r.list(c)))
	case "list_index", "list_has":
		v := r.val(c, "ITEM")
		at := 0
		for i, o := range r.list(c) {
			if alike(o, v) {
				at = i + 1
				break
			}
		}
		if c.Op == "list_has" {
			return at > 0
		}
		return float64(at)
	}
	return nil
}

// buttonHat runs a stack each time a mini screen button is clicked.
func (r *runner) buttonHat(h Hat) {
	n, _ := strconv.Atoi(h.Screen)
	seen := r.e.screens.Clicks(n, h.Key)
	for sleep(r.ctx, 15*time.Millisecond) {
		if c := r.e.screens.Clicks(n, h.Key); c != seen {
			seen = c
			r.stack(h)
		}
	}
}
