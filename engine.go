package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Backend is the part that touches the real mouse, keyboard and screen.
type Backend interface {
	CursorPos() (int, int)
	MoveTo(x, y int)
	MoveBy(dx, dy int)
	Button(btn string, down bool)
	Scroll(dx, dy int)
	Key(vk uint16, down bool)
	TypeRune(r rune)
	IsDown(vk uint16) bool
	Pixel(x, y int) (r, g, b uint8)
	// OverSelf / SelfFocused guard against a script clicking or typing into the editor itself.
	OverSelf() bool
	OwnsPoint(x, y int) bool
	Capture() Shot
	Grab(cx, cy, w, h int) *image.RGBA
	Dot(show bool, x, y int)
	Screen() (x, y, w, h int) // the main monitor
	SelfFocused() bool
}

// Node is one block. Fields are its dropdowns and typed-in values, Values the
// blocks plugged into its slots, and Stacks the blocks inside its mouths.
type Node struct {
	Op     string             `json:"op"`
	ID     string             `json:"id"`
	Fields map[string]string  `json:"f"`
	Values map[string]*Node   `json:"v"`
	Stacks map[string][]*Node `json:"s"`
}

type Hat struct {
	ID     string  `json:"id"`
	Kind   string  `json:"kind"` // "start", "key" or "button"
	Key    string  `json:"key"`  // the key, or the text on a mini screen button
	Screen string  `json:"screen"`
	Body   []*Node `json:"body"`
}

type Program struct {
	Hats    []Hat    `json:"hats"`
	Screens []Design `json:"screens"`
}

type Event struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

type Engine struct {
	be   Backend
	emit func(Event)

	mu       sync.Mutex
	program  Program
	state    string // idle, countdown, running
	stop     context.CancelFunc
	done     chan struct{}
	noStart  bool // set while the UI is asking the user to press a key
	picking  bool
	startKey uint16
	screens  *Screens
	preempt  func() bool                                               // lets the start/stop key end a preview instead of starting for real
	sound    func(ctx context.Context, wait bool, data map[string]any) // plays in the editor window

	inMu     sync.Mutex
	heldKeys map[uint16]int
	heldBtns map[string]int
	lastSent map[uint16]time.Time // keys this app pressed, so they never count as the user's
}

func NewEngine(be Backend, emit func(Event)) *Engine {
	return &Engine{be: be, emit: emit, state: "idle", startKey: keyCodes["F6"],
		heldKeys: map[uint16]int{}, heldBtns: map[string]int{}, lastSent: map[uint16]time.Time{}}
}

func (e *Engine) SetProgram(p Program) {
	e.mu.Lock()
	e.program = p
	e.mu.Unlock()
}

func (e *Engine) SetStartKey(code string) {
	if vk, ok := keyCodes[code]; ok {
		e.mu.Lock()
		e.startKey = vk
		e.mu.Unlock()
	}
}

func (e *Engine) SetNoStart(v bool) { e.mu.Lock(); e.noStart = v; e.mu.Unlock() }
func (e *Engine) SetPicking(v bool) { e.mu.Lock(); e.picking = v; e.mu.Unlock() }

func (e *Engine) State() string { e.mu.Lock(); defer e.mu.Unlock(); return e.state }

func (e *Engine) log(level, msg string) {
	e.emit(Event{"log", map[string]string{"level": level, "text": msg}})
}

// Start runs the current program after an optional countdown.
func (e *Engine) Start(countdown int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state != "idle" {
		return fmt.Errorf("already running")
	}
	if e.picking {
		return fmt.Errorf("finish picking a spot first")
	}
	prog := e.program
	has := false
	for _, h := range prog.Hats {
		if len(h.Body) > 0 {
			has = true
		}
	}
	if !has {
		return fmt.Errorf("nothing to run yet: snap some blocks under a yellow “when” block")
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.stop, e.done = cancel, make(chan struct{})
	e.state = "running"
	if countdown > 0 {
		e.state = "countdown"
	}
	go e.run(ctx, cancel, prog, countdown, e.done)
	return nil
}

// Stop cancels the run and waits until every held key and button is released.
func (e *Engine) Stop() {
	e.mu.Lock()
	stop, done := e.stop, e.done
	e.mu.Unlock()
	if stop != nil {
		stop()
		<-done
	}
}

func (e *Engine) setState(s string, extra map[string]any) {
	e.mu.Lock()
	e.state = s
	e.mu.Unlock()
	d := map[string]any{"state": s}
	for k, v := range extra {
		d[k] = v
	}
	e.emit(Event{"state", d})
}

func (e *Engine) run(ctx context.Context, cancel context.CancelFunc, prog Program, countdown int, done chan struct{}) {
	defer close(done)
	defer cancel()
	stopped := false
	defer func() {
		e.releaseAll()
		e.screens.Reset(nil)
		if stopped {
			e.sound(context.Background(), false, map[string]any{"op": "stop"})
		}
		e.mu.Lock()
		e.stop = nil
		e.mu.Unlock()
		e.setState("idle", nil)
	}()
	for i := countdown; i > 0; i-- {
		e.setState("countdown", map[string]any{"left": i})
		if !sleep(ctx, time.Second) {
			stopped = true
			return
		}
	}
	e.screens.Reset(prog.Screens)
	e.sound(ctx, false, map[string]any{"op": "volume", "n": 100})
	e.setState("running", nil)

	r := &runner{e: e, ctx: ctx, cancel: cancel, vars: map[string]any{}, active: map[string]string{}, lists: map[string][]any{}, images: map[string]*picture{}, t0: time.Now()}
	var hl sync.WaitGroup
	hl.Add(1)
	hlStop := make(chan struct{})
	go func() { defer hl.Done(); r.highlightLoop(hlStop) }()

	var wg sync.WaitGroup
	listening := false
	for i := range prog.Hats {
		h := prog.Hats[i]
		if len(h.Body) == 0 {
			continue
		}
		if h.Kind == "key" {
			listening = true
			wg.Add(1)
			go func() { defer wg.Done(); r.keyHat(h) }()
			continue
		}
		if h.Kind == "button" {
			listening = true
			wg.Add(1)
			go func() { defer wg.Done(); r.buttonHat(h) }()
			continue
		}
		wg.Add(1)
		go func() { defer wg.Done(); r.stack(h) }()
	}
	if listening {
		e.log("info", "Waiting for your keys or buttons. Press Stop when you're done.")
	}
	wg.Wait()
	// A mini screen stays up until the person stops the script or a block hides it.
	for e.screens.AnyShown() && sleep(ctx, 50*time.Millisecond) {
	}
	stopped = ctx.Err() != nil
	close(hlStop)
	hl.Wait()
}

// ---- input helpers ----

func (e *Engine) key(vk uint16, down bool) {
	e.inMu.Lock()
	defer e.inMu.Unlock()
	if down {
		e.heldKeys[vk]++
	} else {
		delete(e.heldKeys, vk)
	}
	e.lastSent[vk] = time.Now()
	e.be.Key(vk, down)
}

func (e *Engine) button(b string, down bool) {
	e.inMu.Lock()
	defer e.inMu.Unlock()
	if down {
		e.heldBtns[b]++
	} else {
		delete(e.heldBtns, b)
	}
	e.be.Button(b, down)
}

func (e *Engine) releaseAll() {
	e.inMu.Lock()
	defer e.inMu.Unlock()
	for vk := range e.heldKeys {
		e.be.Key(vk, false)
		e.lastSent[vk] = time.Now()
	}
	for b := range e.heldBtns {
		e.be.Button(b, false)
	}
	e.heldKeys, e.heldBtns = map[uint16]int{}, map[string]int{}
}

// userDown reports whether the person (not this app) is holding the key.
func (e *Engine) userDown(vk uint16) bool {
	e.inMu.Lock()
	_, held := e.heldKeys[vk]
	recent := time.Since(e.lastSent[vk]) < 60*time.Millisecond
	e.inMu.Unlock()
	return !held && !recent && e.be.IsDown(vk)
}

// HotkeyLoop watches the start/stop key everywhere in Windows.
func (e *Engine) HotkeyLoop(countdownErr func(error)) {
	was := true // needs a release first, so a key held at launch does nothing
	for {
		time.Sleep(8 * time.Millisecond)
		e.mu.Lock()
		vk, st, no := e.startKey, e.state, e.noStart
		e.mu.Unlock()
		now := e.userDown(vk)
		if now && !was {
			if e.preempt != nil && e.preempt() {
				// the preview was stopped
			} else if st != "idle" {
				e.Stop()
			} else if !no {
				if err := e.Start(0); err != nil {
					countdownErr(err)
				}
			}
		}
		was = now
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	if ctx.Err() != nil {
		return false
	}
	if d <= 0 {
		return true
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// ---- interpreter ----

type runner struct {
	e      *Engine
	ctx    context.Context
	cancel context.CancelFunc

	mu     sync.Mutex
	vars   map[string]any
	lists  map[string][]any
	active map[string]string
	t0     time.Time
	warned bool
	images map[string]*picture
}

// Pos is a place on the screen. A failed search gives nil instead.
type Pos struct{ X, Y float64 }

type picture struct {
	once    sync.Once
	needle  *Needle
	err     error
	missing atomic.Bool // already told the person it isn't on the screen
}

// find looks for a block's image and returns nil when nothing is alike enough.
func (r *runner) find(n *Node) any {
	src := n.Fields["IMG"]
	r.mu.Lock()
	p := r.images[src]
	if p == nil {
		p = &picture{}
		r.images[src] = p
	}
	r.mu.Unlock()
	p.once.Do(func() {
		if p.needle, p.err = DecodeNeedle(src); p.err != nil {
			r.e.log("warn", "An image block has no usable image yet. Click its picture box to choose one.")
		}
	})
	if p.err != nil {
		sleep(r.ctx, 10*time.Millisecond)
		return nil
	}
	need := math.Min(math.Max(r.num(n, "MIN"), 1), 100) / 100
	if m, ok := bestMatch(r.e.be, r.e.be.Capture(), p.needle); ok && m.Score >= need-0.005 {
		p.missing.Store(false)
		return Pos{float64(m.X), float64(m.Y)}
	}
	if n.Op == "find_image" && !p.missing.Swap(true) {
		r.e.log("info", "The image isn't on the screen right now. Blocks that need its position are skipped until it is.")
	}
	return nil
}

// bestMatch ignores the editor's own window, which shows the image inside the block.
func bestMatch(be Backend, shot Shot, n *Needle) (Match, bool) {
	for _, m := range Find(shot, n) {
		if !be.OwnsPoint(m.X, m.Y) {
			return m, true
		}
	}
	return Match{}, false
}

// pos reads a position slot. ok is false when there's nothing to point at.
func (r *runner) pos(n *Node, name string) (x, y int, ok bool) {
	p, ok := r.val(n, name).(Pos)
	lim := func(v float64) int { return int(math.Round(math.Min(math.Max(v, -1e6), 1e6))) }
	return lim(p.X), lim(p.Y), ok
}

type signal int

const (
	next      signal = iota
	stopStack        // "stop this stack"
	stopAll
)

func (r *runner) highlightLoop(stop chan struct{}) {
	last := ""
	send := func() {
		r.mu.Lock()
		ids := make([]string, 0, len(r.active))
		for _, id := range r.active {
			ids = append(ids, id)
		}
		r.mu.Unlock()
		if s := strings.Join(ids, "|"); s != last {
			last = s
			r.e.emit(Event{"active", ids})
		}
	}
	t := time.NewTicker(70 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-stop:
			r.e.emit(Event{"active", []string{}})
			return
		case <-t.C:
			send()
		}
	}
}

func (r *runner) stack(h Hat) {
	r.body(h.ID, h.Body)
	r.mu.Lock()
	delete(r.active, h.ID)
	r.mu.Unlock()
}

func (r *runner) keyHat(h Hat) {
	vk := keyCodes[h.Key]
	was := r.e.userDown(vk)
	for sleep(r.ctx, 8*time.Millisecond) {
		now := r.e.userDown(vk)
		if now && !was {
			r.stack(h)
			now = r.e.userDown(vk)
		}
		was = now
	}
}

func (r *runner) body(hat string, nodes []*Node) signal {
	for _, n := range nodes {
		if r.ctx.Err() != nil {
			return stopAll
		}
		r.mu.Lock()
		r.active[hat] = n.ID
		r.mu.Unlock()
		if s := r.exec(hat, n); s != next {
			return s
		}
	}
	return next
}

// loop runs body until cond says stop, and always lets the computer breathe.
func (r *runner) loop(hat string, n *Node, more func(i int) bool) signal {
	for i := 0; more(i); i++ {
		t := time.Now()
		if s := r.body(hat, n.Stacks["DO"]); s != next {
			return s
		}
		if time.Since(t) < time.Millisecond && !sleep(r.ctx, time.Millisecond) {
			return stopAll
		}
		if r.ctx.Err() != nil {
			return stopAll
		}
	}
	return next
}

func (r *runner) blocked(byFocus bool) bool {
	hit := false
	if byFocus {
		hit = r.e.be.SelfFocused()
	} else {
		hit = r.e.be.OverSelf()
	}
	if hit {
		r.mu.Lock()
		first := !r.warned
		r.warned = true
		r.mu.Unlock()
		if first {
			if byFocus {
				r.e.log("warn", "Key presses are skipped while this window is in front. Click into the program you want to control.")
			} else {
				r.e.log("warn", "Clicks are skipped while the pointer is over this window or a mini screen. Move it onto the program you want to click.")
			}
		}
		sleep(r.ctx, 10*time.Millisecond)
	}
	return hit
}

func (r *runner) click(btn string) {
	if r.blocked(false) {
		return
	}
	r.e.button(btn, true)
	sleep(r.ctx, 10*time.Millisecond)
	r.e.button(btn, false)
}

func (r *runner) secs(n *Node, name string) time.Duration {
	s := r.num(n, name)
	return time.Duration(math.Min(math.Max(s, 0), 1e7) * float64(time.Second))
}

func (r *runner) coord(n *Node, name string) int {
	return int(math.Round(math.Min(math.Max(r.num(n, name), -1e6), 1e6)))
}

func (r *runner) glide(d time.Duration, x1, y1 int) signal {
	be := r.e.be
	x0, y0 := be.CursorPos()
	for t0 := time.Now(); time.Since(t0) < d; {
		p := float64(time.Since(t0)) / float64(d)
		be.MoveTo(x0+int(math.Round(p*float64(x1-x0))), y0+int(math.Round(p*float64(y1-y0))))
		if !sleep(r.ctx, 8*time.Millisecond) {
			return stopAll
		}
	}
	if r.ctx.Err() != nil {
		return stopAll
	}
	be.MoveTo(x1, y1)
	return next
}

func (r *runner) exec(hat string, n *Node) signal {
	e, f := r.e, n.Fields
	switch n.Op {
	case "mouse_click":
		r.click(f["BTN"])
	case "mouse_double":
		r.click(f["BTN"])
		sleep(r.ctx, 40*time.Millisecond)
		if r.ctx.Err() == nil {
			r.click(f["BTN"])
		}
	case "mouse_click_at":
		x, y := r.coord(n, "X"), r.coord(n, "Y")
		e.be.MoveTo(x, y)
		sleep(r.ctx, 8*time.Millisecond)
		if r.ctx.Err() == nil {
			r.click(f["BTN"])
		}
	case "click_pos":
		if x, y, ok := r.pos(n, "POS"); ok && r.ctx.Err() == nil {
			e.be.MoveTo(x, y)
			sleep(r.ctx, 8*time.Millisecond)
			if r.ctx.Err() == nil {
				r.click(f["BTN"])
			}
		}
	case "move_pos":
		if x, y, ok := r.pos(n, "POS"); ok && r.ctx.Err() == nil {
			e.be.MoveTo(x, y)
		}
	case "glide_pos":
		if x, y, ok := r.pos(n, "POS"); ok {
			return r.glide(r.secs(n, "SECS"), x, y)
		}
	case "mouse_move":
		e.be.MoveTo(r.coord(n, "X"), r.coord(n, "Y"))
	case "mouse_move_by":
		e.be.MoveBy(r.coord(n, "X"), r.coord(n, "Y"))
	case "mouse_glide":
		return r.glide(r.secs(n, "SECS"), r.coord(n, "X"), r.coord(n, "Y"))
	case "mouse_hold":
		if f["DIR"] == "up" {
			e.button(f["BTN"], false)
		} else if !r.blocked(false) {
			e.button(f["BTN"], true)
		}
	case "mouse_scroll":
		k := r.coord(n, "N")
		if r.blocked(false) {
			break
		}
		sgn := 1
		if k < 0 {
			k, sgn = -k, -1
		}
		dx, dy := 0, sgn
		switch f["DIR"] {
		case "down":
			dy = -sgn
		case "left":
			dx, dy = -sgn, 0
		case "right":
			dx, dy = sgn, 0
		}
		for i := 0; i < k; i++ {
			e.be.Scroll(dx, dy)
			if !sleep(r.ctx, 10*time.Millisecond) {
				return stopAll
			}
		}

	case "key_press":
		r.pressKeys(25*time.Millisecond, f["KEY"])
	case "key_combo":
		r.pressKeys(25*time.Millisecond, f["MOD"], f["MOD2"], f["KEY"])
	case "key_hold_for":
		r.pressKeys(r.secs(n, "SECS"), f["KEY"])
	case "key_updown":
		if vk, ok := keyCodes[f["KEY"]]; ok {
			if f["DIR"] == "up" {
				e.key(vk, false)
			} else if !r.blocked(true) {
				e.key(vk, true)
			}
		}
	case "type_text":
		for _, c := range toStr(r.val(n, "TEXT")) {
			if r.ctx.Err() != nil {
				return stopAll
			}
			if r.blocked(true) {
				break
			}
			if c == '\n' {
				r.pressKeys(10*time.Millisecond, "Enter")
			} else {
				e.be.TypeRune(c)
			}
			sleep(r.ctx, 12*time.Millisecond)
		}

	case "wait":
		sleep(r.ctx, r.secs(n, "SECS"))
	case "wait_random":
		a, b := r.secs(n, "A"), r.secs(n, "B")
		if a > b {
			a, b = b, a
		}
		sleep(r.ctx, a+time.Duration(rand.Float64()*float64(b-a)))
	case "repeat":
		times := r.num(n, "TIMES")
		return r.loop(hat, n, func(i int) bool { return float64(i) < math.Round(times) })
	case "forever":
		return r.loop(hat, n, func(int) bool { return true })
	case "repeat_until":
		return r.loop(hat, n, func(int) bool { return !toBool(r.val(n, "COND")) })
	case "wait_until":
		t := time.Now()
		for !toBool(r.val(n, "COND")) {
			// Searching the screen is work, so rest as long as the check took.
			if !sleep(r.ctx, max(10*time.Millisecond, time.Since(t))) {
				return stopAll
			}
			t = time.Now()
		}
	case "if":
		if toBool(r.val(n, "COND")) {
			return r.body(hat, n.Stacks["DO"])
		}
	case "if_else":
		if toBool(r.val(n, "COND")) {
			return r.body(hat, n.Stacks["DO"])
		}
		return r.body(hat, n.Stacks["ELSE"])
	case "stop":
		if f["WHAT"] == "all" {
			r.cancel()
			return stopAll
		}
		return stopStack

	case "reset_timer":
		r.mu.Lock()
		r.t0 = time.Now()
		r.mu.Unlock()
	case "say":
		e.log("say", toStr(r.val(n, "TEXT")))
		sleep(r.ctx, time.Millisecond)
	case "variables_set":
		v := r.val(n, "VALUE")
		r.mu.Lock()
		r.vars[f["VAR"]] = v
		r.mu.Unlock()
	case "math_change":
		d := r.num(n, "DELTA")
		r.mu.Lock()
		r.vars[f["VAR"]] = toNum(r.vars[f["VAR"]]) + d
		r.mu.Unlock()
	default:
		if r.more(n) {
			break
		}
		e.log("warn", "This version doesn't know the block “"+n.Op+"”, so it was skipped.")
	}
	if r.ctx.Err() != nil {
		return stopAll
	}
	return next
}

func (r *runner) pressKeys(hold time.Duration, codes ...string) {
	if r.blocked(true) {
		return
	}
	var down []uint16
	for _, c := range codes {
		if vk, ok := keyCodes[c]; ok {
			r.e.key(vk, true)
			down = append(down, vk)
		}
	}
	sleep(r.ctx, hold)
	for i := len(down) - 1; i >= 0; i-- {
		r.e.key(down[i], false)
	}
}

func (r *runner) num(n *Node, name string) float64 { return toNum(r.val(n, name)) }

func (r *runner) val(n *Node, name string) any {
	c := n.Values[name]
	if c == nil {
		return nil
	}
	f := c.Fields
	switch c.Op {
	case "math_number":
		return toNum(f["NUM"])
	case "text":
		return f["TEXT"]
	case "variables_get":
		r.mu.Lock()
		defer r.mu.Unlock()
		if v := r.vars[f["VAR"]]; v != nil {
			return v
		}
		return 0.0
	case "mouse_pos":
		x, y := r.e.be.CursorPos()
		if f["AXIS"] == "y" {
			return float64(y)
		}
		return float64(x)
	case "key_down":
		return r.e.userDown(keyCodes[f["KEY"]])
	case "pixel_is":
		cr, cg, cb := r.e.be.Pixel(r.coord(c, "X"), r.coord(c, "Y"))
		var wr, wg, wb int
		fmt.Sscanf(strings.TrimPrefix(f["COLOR"], "#"), "%02x%02x%02x", &wr, &wg, &wb)
		const tol = 12
		near := func(a uint8, b int) bool { d := int(a) - b; return d <= tol && d >= -tol }
		return near(cr, wr) && near(cg, wg) && near(cb, wb)
	case "position":
		return Pos{r.num(c, "X"), r.num(c, "Y")}
	case "find_image":
		return r.find(c)
	case "image_visible":
		return r.find(c) != nil
	case "pos_found":
		_, ok := r.val(c, "POS").(Pos)
		return ok
	case "pos_axis":
		p, _ := r.val(c, "POS").(Pos)
		if f["AXIS"] == "y" {
			return p.Y
		}
		return p.X
	case "timer":
		r.mu.Lock()
		defer r.mu.Unlock()
		return math.Round(time.Since(r.t0).Seconds()*1000) / 1000
	case "random":
		a, b := r.num(c, "A"), r.num(c, "B")
		if a > b {
			a, b = b, a
		}
		if a == math.Trunc(a) && b == math.Trunc(b) {
			return a + math.Floor(rand.Float64()*(b-a+1))
		}
		return a + rand.Float64()*(b-a)
	case "arith":
		a, b := r.num(c, "A"), r.num(c, "B")
		switch f["OP"] {
		case "-":
			a -= b
		case "*":
			a *= b
		case "/":
			a /= b
		case "%":
			if a = math.Mod(a, b); a != 0 && (a < 0) != (b < 0) {
				a += b
			}
		default:
			a += b
		}
		if math.IsNaN(a) || math.IsInf(a, 0) { // dividing by zero gives 0 instead of a surprise
			return 0.0
		}
		return a
	case "round":
		return math.Round(r.num(c, "A"))
	case "compare":
		a, b := r.val(c, "A"), r.val(c, "B")
		cmp := strings.Compare(strings.ToLower(toStr(a)), strings.ToLower(toStr(b)))
		if x, ok := asNum(a); ok {
			if y, ok := asNum(b); ok {
				cmp = 0
				if x < y {
					cmp = -1
				} else if x > y {
					cmp = 1
				}
			}
		}
		switch f["OP"] {
		case "<":
			return cmp < 0
		case ">":
			return cmp > 0
		}
		return cmp == 0
	case "logic":
		a := toBool(r.val(c, "A"))
		if f["OP"] == "or" {
			return a || toBool(r.val(c, "B"))
		}
		return a && toBool(r.val(c, "B"))
	case "not":
		return !toBool(r.val(c, "A"))
	case "join":
		return toStr(r.val(c, "A")) + toStr(r.val(c, "B"))
	}
	return r.moreVal(c)
}

func asNum(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case bool:
		if t {
			return 1, true
		}
		return 0, true
	case string:
		x, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return x, err == nil && !math.IsNaN(x) && !math.IsInf(x, 0)
	}
	return 0, v == nil
}

func toNum(v any) float64 {
	if x, ok := asNum(v); ok {
		return x
	}
	return 0
}

func toStr(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(math.Round(t*1e9)/1e9, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	case Pos:
		return toStr(t.X) + ", " + toStr(t.Y)
	}
	return ""
}

func toBool(v any) bool {
	switch t := v.(type) {
	case Pos:
		return true
	case bool:
		return t
	case float64:
		return t != 0
	case string:
		return t != "" && t != "0" && t != "false"
	}
	return false
}

func parseProgram(raw json.RawMessage) (Program, error) {
	var p Program
	err := json.Unmarshal(raw, &p)
	return p, err
}
