package main

import (
	"math"
	"math/rand"
	"sync/atomic"
	"time"
)

// Blocks are turned into Go functions once, when the program arrives. Running a block is then
// one call, with its fields already looked up and its numbers already read.

type (
	cmd   func(*stack) signal
	exprV func(*stack) V
	exprN func(*stack) float64
	exprB func(*stack) bool
)

// expr is a block that gives a value, in the three forms other blocks ask for.
type expr struct {
	v exprV
	n exprN
	b exprB
}

func numX(f exprN) expr {
	return expr{func(s *stack) V { return Num(f(s)) }, f, func(s *stack) bool { return f(s) != 0 }}
}

func boolX(f exprB) expr {
	return expr{func(s *stack) V { return Bool(f(s)) }, func(s *stack) float64 {
		if f(s) {
			return 1
		}
		return 0
	}, f}
}

func valX(f exprV) expr {
	return expr{f, func(s *stack) float64 { return toNum(f(s)) }, func(s *stack) bool { return toBool(f(s)) }}
}

func strX(f func(*stack) string) expr { return valX(func(s *stack) V { return Str(f(s)) }) }

func constX(v V) expr {
	n, b := toNum(v), toBool(v)
	return expr{func(*stack) V { return v }, func(*stack) float64 { return n }, func(*stack) bool { return b }}
}

type step struct {
	id  *string
	run cmd
}

// stack is one running stack of blocks.
type stack struct {
	*runner
	active  atomic.Pointer[string] // the block that is running, for the highlight
	touched uint                   // counts blocks that reach outside: mouse, keys, screen, sound, waiting
	changed uint                   // counts changes to variables and lists
}

type compiler struct {
	vars, lists map[string]int
}

func (c *compiler) slot(m map[string]int, id string) int {
	i, ok := m[id]
	if !ok {
		i = len(m)
		m[id] = i
	}
	return i
}

func (c *compiler) variable(n *Node, field string) func(*stack) *slot {
	i := c.slot(c.vars, n.Fields[field])
	return func(s *stack) *slot { return &s.vars[i] }
}

func (c *compiler) list(n *Node, field string) func(*stack) *list {
	i := c.slot(c.lists, n.Fields[field])
	return func(s *stack) *list { return &s.lists[i] }
}

// compile prepares the whole program.
func (p *Program) compile() {
	c := &compiler{map[string]int{}, map[string]int{}}
	for i := range p.Hats {
		p.Hats[i].code = c.body(p.Hats[i].Body)
	}
	p.vars, p.lists = c.vars, c.lists
}

func (c *compiler) body(nodes []*Node) []step {
	out := make([]step, len(nodes))
	for i, n := range nodes {
		out[i] = step{&n.ID, c.stmt(n)}
	}
	return out
}

var nothing = constX(V{})

// in compiles the block plugged into a slot. An empty slot counts as nothing.
func (c *compiler) in(n *Node, name string) expr {
	v := n.Values[name]
	if v == nil {
		return nothing
	}
	if v.x.v == nil {
		v.x = c.expr(v)
	}
	return v.x
}

func (s *stack) run(code []step) signal {
	for i := range code {
		if s.dead.Load() {
			return stopAll
		}
		s.active.Store(code[i].id)
		if r := code[i].run(s); r != next {
			return r
		}
	}
	return next
}

// loop runs code for as long as more says so. Loops that only calculate run at full speed with a
// short rest now and then. Loops that use the mouse, keys or screen take at least 1 ms a round, and
// so do endless loops that are only waiting for something, so they never hog the computer.
func (s *stack) loop(code []step, endless bool, more func(i int) bool) signal {
	begin := time.Now()
	paced := false // the last round had to be held back
	for i := 0; more(i); i++ {
		touched, changed := s.touched, s.changed
		var t time.Time
		slow := paced || i&63 == 0 // reading the clock is work too, so calculating loops do it rarely
		if slow {
			t = time.Now()
			if t.Sub(begin) > 12*time.Millisecond {
				if !sleep(s.ctx, time.Millisecond) {
					return stopAll
				}
				t = time.Now()
				begin = t
			}
		}
		if r := s.run(code); r == stopLoop {
			return next
		} else if r != next && r != stopRound {
			return r
		}
		if paced = s.touched != touched || endless && s.changed == changed; paced {
			if (!slow || time.Since(t) < time.Millisecond) && !sleep(s.ctx, time.Millisecond) {
				return stopAll
			}
			begin = time.Now()
		}
		if s.dead.Load() {
			return stopAll
		}
	}
	return next
}

func (c *compiler) stmt(n *Node) cmd {
	f := n.Fields
	switch n.Op {
	case "wait":
		d := c.in(n, "SECS").n
		return func(s *stack) signal {
			s.touched++
			return s.rest(seconds(d(s)))
		}
	case "wait_random":
		a, b := c.in(n, "A").n, c.in(n, "B").n
		return func(s *stack) signal {
			s.touched++
			x, y := seconds(a(s)), seconds(b(s))
			if x > y {
				x, y = y, x
			}
			return s.rest(x + time.Duration(rand.Float64()*float64(y-x)))
		}
	case "repeat":
		times, code := c.in(n, "TIMES").n, c.body(n.Stacks["DO"])
		return func(s *stack) signal {
			k := math.Round(times(s))
			return s.loop(code, false, func(i int) bool { return float64(i) < k })
		}
	case "forever":
		code := c.body(n.Stacks["DO"])
		return func(s *stack) signal { return s.loop(code, true, func(int) bool { return true }) }
	case "repeat_until":
		cond, code := c.in(n, "COND").b, c.body(n.Stacks["DO"])
		return func(s *stack) signal { return s.loop(code, true, func(int) bool { return !cond(s) }) }
	case "while":
		cond, code := c.in(n, "COND").b, c.body(n.Stacks["DO"])
		return func(s *stack) signal { return s.loop(code, true, func(int) bool { return cond(s) }) }
	case "count":
		v, a, b, by, code := c.variable(n, "VAR"), c.in(n, "A").n, c.in(n, "B").n, c.in(n, "BY").n, c.body(n.Stacks["DO"])
		return func(s *stack) signal {
			from, to, d := a(s), b(s), math.Abs(by(s))
			if d == 0 {
				d = 1
			}
			rounds := math.Floor(math.Abs(to-from)/d + 1e-9)
			if to < from {
				d = -d
			}
			return s.loop(code, false, func(i int) bool {
				if float64(i) > rounds {
					return false
				}
				v(s).set(Num(from + float64(i)*d))
				s.changed++
				return true
			})
		}
	case "list_each":
		v, l, code := c.variable(n, "VAR"), c.list(n, "LIST"), c.body(n.Stacks["DO"])
		return func(s *stack) signal {
			all := l(s).copy() // the loop goes over the list as it was, even if the blocks inside change it
			return s.loop(code, false, func(i int) bool {
				if i >= len(all) {
					return false
				}
				v(s).set(all[i])
				s.changed++
				return true
			})
		}
	case "break":
		if f["WHAT"] == "round" {
			return func(*stack) signal { return stopRound }
		}
		return func(*stack) signal { return stopLoop }
	case "wait_until":
		cond := c.in(n, "COND").b
		return func(s *stack) signal {
			s.touched++
			t := time.Now()
			for !cond(s) {
				// Searching the screen is work, so rest as long as the check took.
				if !sleep(s.ctx, max(2*time.Millisecond, time.Since(t))) {
					return stopAll
				}
				t = time.Now()
			}
			return next
		}
	case "if":
		cond, code := c.in(n, "COND").b, c.body(n.Stacks["DO"])
		return func(s *stack) signal {
			if cond(s) {
				return s.run(code)
			}
			return next
		}
	case "if_else":
		cond, yes, no := c.in(n, "COND").b, c.body(n.Stacks["DO"]), c.body(n.Stacks["ELSE"])
		return func(s *stack) signal {
			if cond(s) {
				return s.run(yes)
			}
			return s.run(no)
		}
	case "stop":
		if f["WHAT"] == "all" {
			return func(s *stack) signal { s.dead.Store(true); s.cancel(); return stopAll }
		}
		return func(*stack) signal { return stopStack }
	case "reset_timer":
		return func(s *stack) signal { s.t0.Store(time.Now().UnixNano()); return next }
	}
	if r := c.data(n); r != nil {
		return func(s *stack) signal { r(s); s.changed++; return next }
	}
	// Everything else reaches outside. Its slots are compiled here and looked up by name when it runs.
	for name := range n.Values {
		c.in(n, name)
	}
	if id := f["LIST"]; id != "" {
		n.list = c.list(n, "LIST")
	}
	if id := f["VAR"]; id != "" {
		n.slot = c.variable(n, "VAR")
	}
	return func(s *stack) signal { s.touched++; return s.exec(n) }
}

func (s *stack) rest(d time.Duration) signal {
	if !sleep(s.ctx, d) {
		return stopAll
	}
	return next
}

func seconds(s float64) time.Duration {
	return time.Duration(math.Min(math.Max(s, 0), 1e7) * float64(time.Second))
}

// lockTwo locks two lists in a fixed order, so two stacks can never wait for each other.
func lockTwo(a, b *list, ia, ib int) func() {
	if ia == ib {
		a.mu.Lock()
		return a.mu.Unlock
	}
	x, y := &a.mu, &b.mu
	if ia > ib {
		x, y = y, x
	}
	x.Lock()
	y.Lock()
	return func() { y.Unlock(); x.Unlock() }
}
