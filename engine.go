package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"math/rand"
	"slices"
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

	x    expr // the block as a function, when it gives a value
	list func(*stack) *list
	slot func(*stack) *slot
}

type Hat struct {
	ID     string  `json:"id"`
	Kind   string  `json:"kind"` // "start", "key" or "button"
	Key    string  `json:"key"`  // the key, or the text on a mini screen button
	Screen string  `json:"screen"`
	Body   []*Node `json:"body"`
	code   []step
}

type Program struct {
	Hats    []Hat    `json:"hats"`
	Screens []Design `json:"screens"`
	Script  string   `json:"script"` // which script this is, for remembered values
	Labs    bool     `json:"labs"`   // experimental blocks are turned on

	vars, lists map[string]int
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
	memory   func(script, id string, save *[]V) []V // remembered variables and lists
	track    *Tracker
	preempt  func() bool                                               // lets the start/stop key end a preview instead of starting for real
	sound    func(ctx context.Context, wait bool, data map[string]any) // plays in the editor window

	inMu     sync.Mutex
	heldKeys map[uint16]int
	heldBtns map[string]int
	lastSent map[uint16]time.Time // keys this app pressed, so they never count as the user's
}

// forget is the memory of a preview: values are remembered until the preview closes.
func forget() func(script, id string, save *[]V) []V {
	var mu sync.Mutex
	kept := map[string][]V{}
	return func(script, id string, save *[]V) []V {
		mu.Lock()
		defer mu.Unlock()
		if save != nil {
			kept[script+id] = *save
		}
		return append([]V(nil), kept[script+id]...)
	}
}

func NewEngine(be Backend, emit func(Event)) *Engine {
	return &Engine{memory: forget(), track: &Tracker{tell: func(Event) {}}, be: be, emit: emit, state: "idle", startKey: keyCodes["F6"],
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
		if on, script := e.track.On(); on && script {
			e.track.Stop()
		}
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

	r := &runner{e: e, ctx: ctx, cancel: cancel, prog: &prog, vars: make([]slot, len(prog.vars)), lists: make([]list, len(prog.lists)), images: map[string]*picture{}}
	r.t0.Store(time.Now().UnixNano())
	defer context.AfterFunc(ctx, func() { r.dead.Store(true) })()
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
		go func() { defer wg.Done(); r.start(h) }()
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

// userButton reports whether the person (not this app) is holding a mouse button.
func (e *Engine) userButton(b string) bool {
	e.inMu.Lock()
	held := e.heldBtns[b] > 0
	e.inMu.Unlock()
	return !held && e.be.IsDown(map[string]uint16{"left": 1, "right": 2, "middle": 4, "back": 5, "forward": 6}[b])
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

// runner is one run of a script. Each of its stacks of blocks is a stack.
type runner struct {
	e      *Engine
	ctx    context.Context
	cancel context.CancelFunc
	dead   atomic.Bool // the same as ctx being over, but much quicker to check
	prog   *Program
	vars   []slot
	lists  []list
	t0     atomic.Int64

	mu      sync.Mutex
	stacks  []*stack
	warned  bool
	images  map[string]*picture
	spot    *Pos // the remembered mouse place
	unknown map[string]bool
	noLabs  atomic.Bool
}

type picture struct {
	once    sync.Once
	needle  *Needle
	err     error
	missing atomic.Bool // already told the person it isn't on the screen

	mu    sync.Mutex
	shot  Shot // the last screen that was searched, and what was there
	found []Match
}

// find looks for a block's image and gives nothing when nothing is alike enough.
func (r *stack) find(n *Node) V {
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
		return V{}
	}
	need := math.Min(math.Max(r.num(n, "MIN"), 1), 100) / 100
	if m, ok := bestMatch(r.e.be, p.search(r.e.be.Capture())); ok && m.Score >= need-0.005 {
		p.missing.Store(false)
		return At(Pos{float64(m.X), float64(m.Y)})
	}
	if n.Op == "find_image" && !p.missing.Swap(true) {
		r.e.log("info", "The image isn't on the screen right now. Blocks that need its position are skipped until it is.")
	}
	return V{}
}

// search looks through the screen, unless not one pixel has changed since the last time.
func (p *picture) search(shot Shot) []Match {
	p.mu.Lock()
	defer p.mu.Unlock()
	if o := p.shot; o.W != shot.W || o.H != shot.H || o.X0 != shot.X0 || o.Y0 != shot.Y0 || len(shot.Pix) == 0 || !bytes.Equal(o.Pix, shot.Pix) {
		p.shot, p.found = shot, Find(shot, p.needle)
	}
	return p.found
}

// bestMatch ignores the editor's own window, which shows the image inside the block.
func bestMatch(be Backend, found []Match) (Match, bool) {
	for _, m := range found {
		if !be.OwnsPoint(m.X, m.Y) {
			return m, true
		}
	}
	return Match{}, false
}

// pos reads a position slot. ok is false when there's nothing to point at.
func (r *stack) pos(n *Node, name string) (x, y int, ok bool) {
	p, ok := r.val(n, name).pos()
	return whole(p.X), whole(p.Y), ok
}

// whole turns a screen coordinate from a script into a sensible whole number.
func whole(v float64) int { return int(math.Round(clamp(v, -1e6, 1e6))) }

type signal int

const (
	next      signal = iota
	stopStack        // "stop this stack"
	stopLoop         // "leave this loop"
	stopRound        // "skip to the next round"
	stopAll
)

func (r *runner) highlightLoop(stop chan struct{}) {
	last := ""
	send := func() {
		r.mu.Lock()
		ids := make([]string, 0, len(r.stacks))
		for _, s := range r.stacks {
			if id := s.active.Load(); id != nil {
				ids = append(ids, *id)
			}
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

// start runs a stack from its yellow block down to its end.
func (r *runner) start(h Hat) {
	s := &stack{runner: r}
	r.mu.Lock()
	r.stacks = append(r.stacks, s)
	r.mu.Unlock()
	s.run(h.code)
	r.mu.Lock()
	r.stacks = slices.DeleteFunc(r.stacks, func(o *stack) bool { return o == s })
	r.mu.Unlock()
}

func (r *runner) keyHat(h Hat) {
	vk := keyCodes[h.Key]
	was := r.e.userDown(vk)
	for sleep(r.ctx, 8*time.Millisecond) {
		now := r.e.userDown(vk)
		if now && !was {
			r.start(h)
			now = r.e.userDown(vk)
		}
		was = now
	}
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

func (r *stack) val(n *Node, name string) V {
	if c := n.Values[name]; c != nil {
		return c.x.v(r)
	}
	return V{}
}

func (r *stack) num(n *Node, name string) float64 {
	if c := n.Values[name]; c != nil {
		return c.x.n(r)
	}
	return 0
}

func (r *stack) str(n *Node, name string) string         { return toStr(r.val(n, name)) }
func (r *stack) secs(n *Node, name string) time.Duration { return seconds(r.num(n, name)) }
func (r *stack) coord(n *Node, name string) int          { return whole(r.num(n, name)) }

// path moves the mouse along a line that at gives for every moment from 0 to 1.
func (r *stack) path(d time.Duration, at func(p float64) (x, y int)) signal {
	for t0 := time.Now(); time.Since(t0) < d; {
		r.e.be.MoveTo(at(float64(time.Since(t0)) / float64(d)))
		if !sleep(r.ctx, 8*time.Millisecond) {
			return stopAll
		}
	}
	if r.ctx.Err() != nil {
		return stopAll
	}
	r.e.be.MoveTo(at(1))
	return next
}

func (r *stack) scroll(dir string, k int) signal {
	if r.blocked(false) {
		return next
	}
	sgn := 1
	if k < 0 {
		k, sgn = -k, -1
	}
	dx, dy := 0, sgn
	switch dir {
	case "down":
		dy = -sgn
	case "left":
		dx, dy = -sgn, 0
	case "right":
		dx, dy = sgn, 0
	}
	for i := 0; i < k; i++ {
		r.e.be.Scroll(dx, dy)
		if !sleep(r.ctx, 10*time.Millisecond) {
			return stopAll
		}
	}
	return next
}

func (r *stack) glide(d time.Duration, x1, y1 int) signal {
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

// exec runs a block that reaches outside: the mouse, keys, screen or sound.
func (r *stack) exec(n *Node) signal {
	if strings.HasPrefix(n.Op, "t3d_") {
		if r.labs() {
			r.track(n)
		}
		return next
	}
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
	case "click_times":
		for i, k := 0, whole(r.num(n, "N")); i < k; i++ {
			gap := r.secs(n, "SECS")
			if i > 0 && !sleep(r.ctx, gap) {
				return stopAll
			}
			r.click(f["BTN"])
		}
	case "click_hold":
		if !r.blocked(false) {
			e.button(f["BTN"], true)
			sleep(r.ctx, r.secs(n, "SECS"))
			e.button(f["BTN"], false)
		}
	case "click_near":
		x, y, ok := r.pos(n, "POS")
		if ok {
			d, a := math.Sqrt(rand.Float64())*math.Abs(r.num(n, "BY")), rand.Float64()*2*math.Pi
			e.be.MoveTo(whole(float64(x)+d*math.Cos(a)), whole(float64(y)+d*math.Sin(a)))
			if sleep(r.ctx, 8*time.Millisecond) {
				r.click(f["BTN"])
			}
		}
	case "drag_pos":
		x0, y0, ok := r.pos(n, "A")
		x1, y1, ok2 := r.pos(n, "B")
		if !ok || !ok2 {
			break
		}
		d := r.secs(n, "SECS")
		e.be.MoveTo(x0, y0)
		sleep(r.ctx, 30*time.Millisecond)
		if r.ctx.Err() != nil || r.blocked(false) {
			break
		}
		e.button(f["BTN"], true)
		sleep(r.ctx, 30*time.Millisecond) // programs need a moment to notice that a drag has begun
		r.glide(d, x1, y1)
		sleep(r.ctx, 30*time.Millisecond)
		e.button(f["BTN"], false)
	case "move_random":
		x0, y0, ok := r.pos(n, "A")
		x1, y1, ok2 := r.pos(n, "B")
		if ok && ok2 {
			e.be.MoveTo(int(pickRandom(float64(x0), float64(x1))), int(pickRandom(float64(y0), float64(y1))))
		}
	case "move_place":
		x, y, w, h := e.be.Screen()
		dx, dy := .5, .5
		if p := f["WHERE"]; p != "middle" {
			dx, dy = map[byte]float64{'l': 0, 'r': 1, 'm': .5}[orElse(p, "mm")[1]], map[byte]float64{'t': 0, 'b': 1, 'm': .5}[orElse(p, "mm")[0]]
		}
		e.be.MoveTo(x+int(dx*float64(w-1)), y+int(dy*float64(h-1)))
	case "glide_curve": // like a hand: a slight bend, slow at both ends
		x1, y1, ok := r.pos(n, "POS")
		if !ok {
			break
		}
		x0, y0 := e.be.CursorPos()
		dx, dy, bend := float64(x1-x0), float64(y1-y0), (rand.Float64()-.5)*.5
		return r.path(r.secs(n, "SECS"), func(p float64) (int, int) {
			p = p * p * (3 - 2*p)
			b := bend * 4 * p * (1 - p) * .5
			return x0 + int(math.Round(p*dx-b*dy)), y0 + int(math.Round(p*dy+b*dx))
		})
	case "mouse_circle":
		x, y, ok := r.pos(n, "POS")
		if !ok {
			break
		}
		size, turns := r.num(n, "BY"), r.num(n, "N")
		return r.path(r.secs(n, "SECS"), func(p float64) (int, int) {
			s, c := math.Sincos(p * turns * 2 * math.Pi)
			return whole(float64(x) + size*c), whole(float64(y) + size*s)
		})
	case "mouse_shake":
		x, y := e.be.CursorPos()
		by := math.Abs(r.num(n, "BY"))
		if r.path(r.secs(n, "SECS"), func(p float64) (int, int) {
			if p >= 1 {
				return x, y
			}
			return whole(float64(x) + (rand.Float64()*2-1)*by), whole(float64(y) + (rand.Float64()*2-1)*by)
		}) == stopAll {
			return stopAll
		}
	case "mouse_turn": // moves by small steps, which is what turns the view in 3D games
		dx, dy, d := r.num(n, "X"), r.num(n, "Y"), r.secs(n, "SECS")
		var gx, gy float64
		for t0 := time.Now(); ; {
			p := 1.0
			if d > 0 {
				p = math.Min(1, float64(time.Since(t0))/float64(d))
			}
			sx, sy := math.Round(clamp(dx, -1e6, 1e6)*p)-gx, math.Round(clamp(dy, -1e6, 1e6)*p)-gy
			if sx != 0 || sy != 0 {
				e.be.MoveBy(int(sx), int(sy))
				gx, gy = gx+sx, gy+sy
			}
			if p >= 1 {
				break
			}
			if !sleep(r.ctx, 8*time.Millisecond) {
				return stopAll
			}
		}
	case "scroll_pos":
		if x, y, ok := r.pos(n, "POS"); ok {
			e.be.MoveTo(x, y)
			if sleep(r.ctx, 8*time.Millisecond) {
				return r.scroll(f["DIR"], r.coord(n, "N"))
			}
		}
	case "mouse_save":
		x, y := e.be.CursorPos()
		r.mu.Lock()
		r.spot = &Pos{float64(x), float64(y)}
		r.mu.Unlock()
	case "mouse_back":
		r.mu.Lock()
		p := r.spot
		r.mu.Unlock()
		if p != nil {
			e.be.MoveTo(whole(p.X), whole(p.Y))
		}

	case "var_save", "list_save":
		if n.Op == "var_save" {
			v := []V{n.slot(r).get()}
			e.memory(r.prog.Script, "v"+f["VAR"], &v)
		} else {
			v := n.list(r).copy()
			e.memory(r.prog.Script, "l"+f["LIST"], &v)
		}
	case "var_load", "list_load":
		r.changed++
		if n.Op == "var_load" {
			if v := e.memory(r.prog.Script, "v"+f["VAR"], nil); len(v) == 1 {
				n.slot(r).set(v[0])
			}
		} else if v := e.memory(r.prog.Script, "l"+f["LIST"], nil); v != nil {
			n.list(r).edit(func([]V) []V { return v })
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
		return r.scroll(f["DIR"], r.coord(n, "N"))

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

	case "say":
		e.log("say", toStr(r.val(n, "TEXT")))
		sleep(r.ctx, time.Millisecond)
	default:
		if r.more(n) {
			break
		}
		r.mu.Lock()
		told := r.unknown[n.Op]
		if r.unknown == nil {
			r.unknown = map[string]bool{}
		}
		r.unknown[n.Op] = true
		r.mu.Unlock()
		if !told {
			e.log("warn", "This version doesn't know the block “"+n.Op+"”, so it was skipped.")
		}
	}
	if r.ctx.Err() != nil {
		return stopAll
	}
	return next
}

// labs reports whether experimental blocks may run, and tells the person once when they may not.
func (r *stack) labs() bool {
	if !r.prog.Labs && !r.noLabs.Swap(true) {
		r.e.log("warn", "This script uses experimental blocks, but they are turned off in Settings. They were skipped.")
	}
	return r.prog.Labs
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

// sense answers blocks that look at the outside world.
func (r *stack) sense(c *Node) V {
	if strings.HasPrefix(c.Op, "t3d_") {
		if !r.labs() {
			return Num(0)
		}
		return r.e.track.ask(r, c)
	}
	f := c.Fields
	switch c.Op {
	case "mouse_pos":
		x, y := r.e.be.CursorPos()
		if f["AXIS"] == "y" {
			return Num(float64(y))
		}
		return Num(float64(x))
	case "mouse_here":
		x, y := r.e.be.CursorPos()
		return At(Pos{float64(x), float64(y)})
	case "mouse_near":
		x, y := r.e.be.CursorPos()
		px, py, ok := r.pos(c, "POS")
		return Bool(ok && math.Hypot(float64(px-x), float64(py-y)) <= r.num(c, "BY"))
	case "key_down":
		return Bool(r.e.userDown(keyCodes[f["KEY"]]))
	case "mouse_down":
		return Bool(r.e.userButton(f["BTN"]))
	case "pixel_is":
		cr, cg, cb := r.e.be.Pixel(r.coord(c, "X"), r.coord(c, "Y"))
		w := hexColor(f["COLOR"])
		const tol = 12
		near := func(a, b uint8) bool { d := int(a) - int(b); return d <= tol && d >= -tol }
		return Bool(near(cr, w.R) && near(cg, w.G) && near(cb, w.B))
	case "color_at":
		x, y, ok := r.pos(c, "POS")
		if !ok {
			return Str("")
		}
		cr, cg, cb := r.e.be.Pixel(x, y)
		return Str(fmt.Sprintf("#%02x%02x%02x", cr, cg, cb))
	case "screen_size":
		_, _, w, h := r.e.be.Screen()
		if f["PROP"] == "h" {
			return Num(float64(h))
		}
		return Num(float64(w))
	case "find_image":
		return r.find(c)
	case "image_visible":
		return Bool(r.find(c).k == kPos)
	}
	return r.moreVal(c)
}

func parseProgram(raw json.RawMessage) (Program, error) {
	var p Program
	err := json.Unmarshal(raw, &p)
	if err == nil {
		p.compile()
	}
	return p, err
}
