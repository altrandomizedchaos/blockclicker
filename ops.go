package main

import (
	"math"
	"math/rand"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// This file holds the blocks that only work with values: operators, variables and lists.

const maxText = 1 << 20 // text blocks never build anything longer than this

func finite(x float64) float64 { // dividing by zero gives 0 instead of a surprise
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return 0
	}
	return x
}

func mod(a, b float64) float64 {
	if a = math.Mod(a, b); a != 0 && (a < 0) != (b < 0) {
		a += b
	}
	return a
}

func shorten(s string) string {
	if len(s) > maxText {
		return strings.ToValidUTF8(s[:maxText], "")
	}
	return s
}

const deg = math.Pi / 180

var mathFns = map[string]func(float64) float64{
	"abs": math.Abs, "floor": math.Floor, "ceil": math.Ceil, "sqrt": math.Sqrt, "cbrt": math.Cbrt, "exp": math.Exp,
	"ln": math.Log, "log": math.Log10, "log2": math.Log2, "trunc": math.Trunc,
	"square": func(x float64) float64 { return x * x },
	"cube":   func(x float64) float64 { return x * x * x },
	"neg":    func(x float64) float64 { return -x },
	"inv":    func(x float64) float64 { return 1 / x },
	"ten":    func(x float64) float64 { return math.Pow(10, x) },
	"frac":   func(x float64) float64 { return x - math.Trunc(x) },
	"fact": func(x float64) float64 {
		return math.Round(math.Gamma(math.Floor(x) + 1))
	},
	"sign": func(x float64) float64 {
		if x > 0 {
			return 1
		} else if x < 0 {
			return -1
		}
		return 0
	},
	"sin": func(x float64) float64 { return math.Round(math.Sin(x*deg)*1e12) / 1e12 }, // so sin 180 is 0
	"cos": func(x float64) float64 { return math.Round(math.Cos(x*deg)*1e12) / 1e12 },
	"tan": func(x float64) float64 {
		if mod(x, 180) == 90 {
			return math.Inf(1)
		}
		return math.Tan(x * deg)
	},
	"asin": func(x float64) float64 { return math.Asin(x) / deg },
	"acos": func(x float64) float64 { return math.Acos(x) / deg },
	"atan": func(x float64) float64 { return math.Atan(x) / deg },
}

func isPrime(x float64) bool {
	if x < 2 || x != math.Trunc(x) || x > 1e12 {
		return false
	}
	for d := 2.0; d*d <= x; d++ {
		if math.Mod(x, d) == 0 {
			return false
		}
	}
	return true
}

func gcd(a, b float64) float64 {
	a, b = math.Abs(math.Trunc(a)), math.Abs(math.Trunc(b))
	for b != 0 {
		a, b = b, math.Mod(a, b)
	}
	return a
}

func pickRandom(a, b float64) float64 {
	if a > b {
		a, b = b, a
	}
	if a == math.Trunc(a) && b == math.Trunc(b) {
		return a + math.Floor(rand.Float64()*(b-a+1))
	}
	return a + rand.Float64()*(b-a)
}

func arith(op string) func(a, b float64) float64 {
	switch op {
	case "-":
		return func(a, b float64) float64 { return finite(a - b) }
	case "*":
		return func(a, b float64) float64 { return finite(a * b) }
	case "/":
		return func(a, b float64) float64 { return finite(a / b) }
	case "%":
		return func(a, b float64) float64 { return finite(mod(a, b)) }
	case "^":
		return func(a, b float64) float64 { return finite(math.Pow(a, b)) }
	case "//":
		return func(a, b float64) float64 { return finite(math.Floor(a / b)) }
	case "min":
		return math.Min
	case "max":
		return math.Max
	case "avg":
		return func(a, b float64) float64 { return finite((a + b) / 2) }
	case "gcd":
		return gcd
	case "lcm":
		return func(a, b float64) float64 { return finite(math.Abs(a*b) / gcd(a, b)) }
	case "diff":
		return func(a, b float64) float64 { return finite(math.Abs(a - b)) }
	case "hypot":
		return func(a, b float64) float64 { return finite(math.Hypot(a, b)) }
	}
	return func(a, b float64) float64 { return finite(a + b) }
}

// part cuts letters a to b out of a text, counted from 1.
func part(t string, a, b float64) string {
	r := []rune(t)
	i, j := int(clamp(math.Round(a), 1, maxText)), int(clamp(math.Round(b), 0, float64(len(r))))
	if i > j {
		return ""
	}
	return string(r[i-1 : j])
}

func splitText(t, sep string) []string {
	if sep == "" || sep == " " {
		return strings.Fields(t)
	}
	return strings.Split(t, sep)
}

func title(t string) string {
	up := true
	return strings.Map(func(c rune) rune {
		o := unicode.ToLower(c)
		if up {
			o = unicode.ToUpper(c)
		}
		up = unicode.IsSpace(c)
		return o
	}, t)
}

func backwards(t string) string {
	r := []rune(t)
	slices.Reverse(r)
	return string(r)
}

func format(x float64, how string) string {
	whole := int64(clamp(math.Round(x), -9e15, 9e15))
	switch how {
	case "bin":
		return strconv.FormatInt(whole, 2)
	case "hex":
		return strings.ToUpper(strconv.FormatInt(whole, 16))
	case "money":
		return commas(strconv.FormatFloat(x, 'f', 2, 64))
	case "percent":
		return numText(math.Round(x*1000)/10) + "%"
	case "clock":
		s, sign := int64(math.Abs(float64(whole))), ""
		if whole < 0 {
			sign = "-"
		}
		two := func(n int64) string { return string([]byte{'0' + byte(n/10), '0' + byte(n%10)}) }
		if s >= 3600 {
			return sign + strconv.FormatInt(s/3600, 10) + ":" + two(s/60%60) + ":" + two(s%60)
		}
		return sign + strconv.FormatInt(s/60, 10) + ":" + two(s%60)
	}
	return commas(numText(x))
}

func commas(t string) string {
	whole, rest, dot := strings.Cut(t, ".")
	sign := ""
	if strings.HasPrefix(whole, "-") {
		sign, whole = "-", whole[1:]
	}
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if dot {
		return sign + whole + "." + rest
	}
	return sign + whole
}

func clockPart(what string, t time.Time) V {
	switch what {
	case "year":
		return Num(float64(t.Year()))
	case "month":
		return Num(float64(t.Month()))
	case "day":
		return Num(float64(t.Day()))
	case "weekday":
		return Str(t.Weekday().String())
	case "hour":
		return Num(float64(t.Hour()))
	case "minute":
		return Num(float64(t.Minute()))
	case "second":
		return Num(float64(t.Second()))
	case "date":
		return Str(t.Format("2006-01-02"))
	case "stamp":
		return Num(math.Floor(float64(t.UnixMilli())) / 1000)
	}
	return Str(t.Format("15:04:05"))
}

// nth turns a list place, counted from 1, into an index. ok is false outside the list.
func nth(v float64, length int) (int, bool) {
	v = math.Round(v)
	return int(clamp(v, 0, maxList+2)) - 1, v >= 1 && v <= float64(length)
}

func remove(l []V, i int) []V { return append(l[:i], l[i+1:]...) }

func sortList(l []V, how string) {
	switch how {
	case "reverse":
		slices.Reverse(l)
	case "shuffle":
		rand.Shuffle(len(l), func(i, j int) { l[i], l[j] = l[j], l[i] })
	case "down":
		sort.SliceStable(l, func(i, j int) bool { return before(l[j], l[i]) })
	default:
		sort.SliceStable(l, func(i, j int) bool { return before(l[i], l[j]) })
	}
}

// before puts numbers ahead of words, so a mixed list always sorts the same way.
func before(a, b V) bool {
	x, p := asNum(a)
	y, q := asNum(b)
	if p != q {
		return p
	}
	if p {
		return x < y
	}
	return strings.ToLower(toStr(a)) < strings.ToLower(toStr(b))
}

func listMath(l []V, what string) float64 {
	var xs []float64
	for _, v := range l {
		if x, ok := asNum(v); ok && v.k != kNil {
			xs = append(xs, x)
		}
	}
	if len(xs) == 0 {
		return 0
	}
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	avg := sum / float64(len(xs))
	switch what {
	case "avg":
		return finite(avg)
	case "min":
		return slices.Min(xs)
	case "max":
		return slices.Max(xs)
	case "range":
		return finite(slices.Max(xs) - slices.Min(xs))
	case "median":
		sort.Float64s(xs)
		return finite((xs[(len(xs)-1)/2] + xs[len(xs)/2]) / 2)
	case "spread":
		q := 0.0
		for _, x := range xs {
			q += (x - avg) * (x - avg)
		}
		return finite(math.Sqrt(q / float64(len(xs))))
	}
	return finite(sum)
}

func find(l []V, v V) int {
	x, num := asNum(v)
	for i := range l {
		if num && l[i].k == kNum {
			if l[i].n == x {
				return i
			}
		} else if alike(l[i], v) {
			return i
		}
	}
	return -1
}

// data compiles statements that only change variables and lists. It returns nil for any other block.
func (c *compiler) data(n *Node) func(*stack) {
	f := n.Fields
	in := func(name string) expr { return c.in(n, name) }
	switch n.Op {
	case "variables_set":
		v, x := c.variable(n, "VAR"), in("VALUE").v
		return func(s *stack) { v(s).set(x(s)) }
	case "math_change":
		v, d := c.variable(n, "VAR"), in("DELTA").n
		return func(s *stack) {
			by, o := d(s), v(s)
			o.mu.Lock()
			o.v = Num(toNum(o.v) + by)
			o.mu.Unlock()
		}
	case "var_math":
		v, d, op := c.variable(n, "VAR"), in("N").n, arith(f["OP"])
		return func(s *stack) {
			by, o := d(s), v(s)
			o.mu.Lock()
			o.v = Num(op(toNum(o.v), by))
			o.mu.Unlock()
		}
	case "var_swap":
		a, b := c.variable(n, "VAR"), c.variable(n, "VAR2")
		return func(s *stack) { x, y := a(s).get(), b(s).get(); a(s).set(y); b(s).set(x) }
	case "var_flip":
		v := c.variable(n, "VAR")
		return func(s *stack) {
			o := v(s)
			o.mu.Lock()
			if o.v.k == kBool {
				o.v = Bool(o.v.n == 0)
			} else if toBool(o.v) {
				o.v = Num(0)
			} else {
				o.v = Num(1)
			}
			o.mu.Unlock()
		}
	case "var_append":
		v, t := c.variable(n, "VAR"), in("TEXT").v
		return func(s *stack) {
			add, o := toStr(t(s)), v(s)
			o.mu.Lock()
			o.v = Str(shorten(toStr(o.v) + add))
			o.mu.Unlock()
		}
	case "var_limit":
		v, a, b := c.variable(n, "VAR"), in("A").n, in("B").n
		return func(s *stack) {
			x, y, o := a(s), b(s), v(s)
			o.mu.Lock()
			o.v = Num(clamp(toNum(o.v), math.Min(x, y), math.Max(x, y)))
			o.mu.Unlock()
		}
	case "var_toward":
		v, to, by := c.variable(n, "VAR"), in("N").n, in("BY").n
		return func(s *stack) {
			t, d, o := to(s), math.Abs(by(s)), v(s)
			o.mu.Lock()
			x := toNum(o.v)
			o.v = Num(x + clamp(t-x, -d, d))
			o.mu.Unlock()
		}
	case "var_default":
		v, x := c.variable(n, "VAR"), in("VALUE").v
		return func(s *stack) {
			if o := v(s); toStr(o.get()) == "" {
				o.set(x(s))
			}
		}

	case "list_add":
		l, x := c.list(n, "LIST"), in("ITEM").v
		return func(s *stack) { v := x(s); l(s).edit(func(a []V) []V { return append(a, v) }) }
	case "list_clear":
		l := c.list(n, "LIST")
		return func(s *stack) { l(s).edit(func([]V) []V { return nil }) }
	case "list_delete":
		l, k := c.list(n, "LIST"), in("N").n
		return func(s *stack) {
			at := k(s)
			l(s).edit(func(a []V) []V {
				if i, ok := nth(at, len(a)); ok {
					return remove(a, i)
				}
				return a
			})
		}
	case "list_insert":
		l, k, x := c.list(n, "LIST"), in("N").n, in("ITEM").v
		return func(s *stack) {
			v, at := x(s), k(s)
			l(s).edit(func(a []V) []V {
				if i, ok := nth(at, len(a)+1); ok {
					return slices.Insert(a, i, v)
				}
				return a
			})
		}
	case "list_replace":
		l, k, x := c.list(n, "LIST"), in("N").n, in("ITEM").v
		return func(s *stack) {
			v, at := x(s), k(s)
			l(s).edit(func(a []V) []V {
				if i, ok := nth(at, len(a)); ok {
					a[i] = v
				}
				return a
			})
		}
	case "list_change":
		l, k, d := c.list(n, "LIST"), in("N").n, in("BY").n
		return func(s *stack) {
			at, by := k(s), d(s)
			l(s).edit(func(a []V) []V {
				if i, ok := nth(at, len(a)); ok {
					a[i] = Num(toNum(a[i]) + by)
				}
				return a
			})
		}
	case "list_swap":
		l, p, q := c.list(n, "LIST"), in("A").n, in("B").n
		return func(s *stack) {
			x, y := p(s), q(s)
			l(s).edit(func(a []V) []V {
				i, ok1 := nth(x, len(a))
				j, ok2 := nth(y, len(a))
				if ok1 && ok2 {
					a[i], a[j] = a[j], a[i]
				}
				return a
			})
		}
	case "list_fill":
		l, t, p := c.list(n, "LIST"), in("TEXT").v, in("SEP").v
		return func(s *stack) {
			text, sep := toStr(t(s)), toStr(p(s))
			var a []V
			if text != "" {
				for _, w := range strings.Split(text, sep) {
					a = append(a, Str(strings.TrimSpace(w)))
				}
			}
			l(s).edit(func([]V) []V { return a })
		}
	case "list_numbers":
		l, a, b, by := c.list(n, "LIST"), in("A").n, in("B").n, in("BY").n
		return func(s *stack) {
			from, to, d := a(s), b(s), math.Abs(by(s))
			if d == 0 {
				d = 1
			}
			k := int(clamp(math.Floor(math.Abs(to-from)/d+1e-9), 0, maxList-1)) + 1
			if to < from {
				d = -d
			}
			out := make([]V, k)
			for i := range out {
				out[i] = Num(from + float64(i)*d)
			}
			l(s).edit(func([]V) []V { return out })
		}
	case "list_sort":
		l, how := c.list(n, "LIST"), f["HOW"]
		return func(s *stack) { l(s).edit(func(a []V) []V { sortList(a, how); return a }) }
	case "list_unique":
		l := c.list(n, "LIST")
		return func(s *stack) {
			l(s).edit(func(a []V) []V {
				seen, out := map[string]bool{}, a[:0]
				for _, v := range a {
					k := strings.ToLower(toStr(v))
					if x, ok := asNum(v); ok {
						k = numText(x)
					}
					if !seen[k] {
						seen[k] = true
						out = append(out, v)
					}
				}
				return out
			})
		}
	case "list_delete_all":
		l, x := c.list(n, "LIST"), in("ITEM").v
		return func(s *stack) {
			v := x(s)
			l(s).edit(func(a []V) []V { return slices.DeleteFunc(a, func(o V) bool { return alike(o, v) }) })
		}
	case "list_keep":
		l, p, q := c.list(n, "LIST"), in("A").n, in("B").n
		return func(s *stack) {
			x, y := p(s), q(s)
			l(s).edit(func(a []V) []V {
				i, j := int(clamp(math.Round(x), 1, maxList)), int(clamp(math.Round(y), 0, float64(len(a))))
				if i > j {
					return nil
				}
				return append([]V(nil), a[i-1:j]...)
			})
		}
	case "list_copy":
		a, b, add := c.list(n, "LIST"), c.list(n, "LIST2"), f["HOW"] == "add"
		return func(s *stack) {
			from := a(s).copy()
			b(s).edit(func(o []V) []V {
				if add {
					return append(o, from...)
				}
				return from
			})
		}
	case "list_take":
		l, v, end := c.list(n, "LIST"), c.variable(n, "VAR"), f["END"]
		return func(s *stack) {
			got := Str("")
			l(s).edit(func(a []V) []V {
				if len(a) == 0 {
					return a
				}
				i := 0
				if end == "last" {
					i = len(a) - 1
				} else if end == "random" {
					i = rand.Intn(len(a))
				}
				got = a[i]
				return remove(a, i)
			})
			v(s).set(got)
		}
	}
	return nil
}

func (c *compiler) expr(n *Node) expr {
	f := n.Fields
	in := func(name string) expr { return c.in(n, name) }
	text := func(name string) func(*stack) string {
		v := c.in(n, name).v
		return func(s *stack) string { return toStr(v(s)) }
	}
	switch n.Op {
	case "math_number":
		return constX(Num(toNum(Str(f["NUM"]))))
	case "text":
		return constX(Str(f["TEXT"]))
	case "value": // typed straight into a slot: a number when it looks like one
		if x, ok := asNum(Str(f["TEXT"])); ok && numText(x) == strings.TrimSpace(f["TEXT"]) {
			return constX(Num(x))
		}
		return constX(Str(f["TEXT"]))
	case "yes_no":
		return constX(Bool(f["B"] != "false"))
	case "constant":
		return constX(Num(map[string]float64{"pi": math.Pi, "e": math.E, "phi": math.Phi, "sqrt2": math.Sqrt2}[f["C"]]))
	case "variables_get":
		v := c.variable(n, "VAR")
		return expr{func(s *stack) V {
			x := v(s).get()
			if x.k == kNil {
				return Num(0)
			}
			return x
		}, func(s *stack) float64 { return toNum(v(s).get()) }, func(s *stack) bool { return toBool(v(s).get()) }}
	case "timer":
		return numX(func(s *stack) float64 {
			return math.Round(float64(time.Now().UnixNano()-s.t0.Load())/1e6) / 1000
		})
	case "clock":
		what := f["WHAT"]
		return valX(func(*stack) V { return clockPart(what, time.Now()) })

	case "arith", "math_two":
		a, b, op := in("A").n, in("B").n, arith(f["OP"])
		switch f["OP"] { // the everyday ones skip a call
		case "+", "":
			return numX(func(s *stack) float64 { return finite(a(s) + b(s)) })
		case "-":
			return numX(func(s *stack) float64 { return finite(a(s) - b(s)) })
		case "*":
			return numX(func(s *stack) float64 { return finite(a(s) * b(s)) })
		}
		return numX(func(s *stack) float64 { return op(a(s), b(s)) })
	case "math_fn":
		a, fn := in("A").n, mathFns[f["FN"]]
		if fn == nil {
			fn = math.Abs
		}
		return numX(func(s *stack) float64 { return finite(fn(a(s))) })
	case "round":
		a := in("A").n
		return numX(func(s *stack) float64 { return math.Round(a(s)) })
	case "round_to":
		a, k := in("A").n, in("N").n
		return numX(func(s *stack) float64 {
			p := math.Pow(10, clamp(math.Round(k(s)), -12, 12))
			return finite(math.Round(a(s)*p) / p)
		})
	case "limit":
		x, a, b := in("N").n, in("A").n, in("B").n
		return numX(func(s *stack) float64 { p, q := a(s), b(s); return clamp(x(s), math.Min(p, q), math.Max(p, q)) })
	case "map_range":
		x, a, b, p, q := in("N").n, in("A").n, in("B").n, in("C").n, in("D").n
		return numX(func(s *stack) float64 { u, t := a(s), p(s); return finite(t + (x(s)-u)/(b(s)-u)*(q(s)-t)) })
	case "blend":
		a, b, t := in("A").n, in("B").n, in("T").n
		return numX(func(s *stack) float64 { p := a(s); return finite(p + (b(s)-p)*t(s)/100) })
	case "atan2":
		x, y := in("X").n, in("Y").n
		return numX(func(s *stack) float64 { return math.Atan2(y(s), x(s)) / deg })
	case "random":
		a, b := in("A").n, in("B").n
		return numX(func(s *stack) float64 { return pickRandom(a(s), b(s)) })
	case "random_part":
		return numX(func(*stack) float64 { return rand.Float64() })
	case "chance":
		p := in("N").n
		return boolX(func(s *stack) bool { return rand.Float64()*100 < p(s) })
	case "either":
		a, b := in("A").v, in("B").v
		return valX(func(s *stack) V {
			if rand.Intn(2) == 0 {
				return a(s)
			}
			return b(s)
		})
	case "choose":
		cond, a, b := in("COND").b, in("A"), in("B")
		return expr{func(s *stack) V {
			if cond(s) {
				return a.v(s)
			}
			return b.v(s)
		}, func(s *stack) float64 {
			if cond(s) {
				return a.n(s)
			}
			return b.n(s)
		}, func(s *stack) bool {
			if cond(s) {
				return a.b(s)
			}
			return b.b(s)
		}}

	case "compare":
		return boolX(comparison(f["OP"], in("A").v, in("B").v))
	case "between":
		x, a, b := in("N").n, in("A").n, in("B").n
		return boolX(func(s *stack) bool { v, p, q := x(s), a(s), b(s); return v >= math.Min(p, q) && v <= math.Max(p, q) })
	case "close_to":
		x, y, d := in("A").n, in("B").n, in("BY").n
		return boolX(func(s *stack) bool { return math.Abs(x(s)-y(s)) <= math.Abs(d(s)) })
	case "num_is":
		x := in("N").n
		return boolX(map[string]func(*stack) bool{
			"even":     func(s *stack) bool { return math.Mod(x(s), 2) == 0 },
			"odd":      func(s *stack) bool { return math.Abs(math.Mod(x(s), 2)) == 1 },
			"whole":    func(s *stack) bool { v := x(s); return v == math.Trunc(v) },
			"prime":    func(s *stack) bool { return isPrime(x(s)) },
			"positive": func(s *stack) bool { return x(s) > 0 },
			"negative": func(s *stack) bool { return x(s) < 0 },
		}[orElse(f["WHAT"], "even")])
	case "divides":
		a, b := in("A").n, in("B").n
		return boolX(func(s *stack) bool { d := b(s); return d != 0 && math.Mod(a(s), d) == 0 })
	case "value_is":
		x := in("A").v
		return boolX(map[string]func(*stack) bool{
			"number": func(s *stack) bool { v := x(s); _, ok := asNum(v); return ok && v.k != kNil },
			"empty":  func(s *stack) bool { return strings.TrimSpace(toStr(x(s))) == "" },
			"text":   func(s *stack) bool { v := x(s); _, ok := asNum(v); return v.k == kStr && !ok },
			"place":  func(s *stack) bool { return x(s).k == kPos },
		}[orElse(f["WHAT"], "number")])
	case "logic":
		a, b := in("A").b, in("B").b
		switch f["OP"] {
		case "or":
			return boolX(func(s *stack) bool { return a(s) || b(s) })
		case "xor":
			return boolX(func(s *stack) bool { x, y := a(s), b(s); return x != y })
		case "nor":
			return boolX(func(s *stack) bool { return !(a(s) || b(s)) })
		case "nand":
			return boolX(func(s *stack) bool { return !(a(s) && b(s)) })
		}
		return boolX(func(s *stack) bool { return a(s) && b(s) })
	case "not":
		a := in("A").b
		return boolX(func(s *stack) bool { return !a(s) })

	case "join":
		a, b := text("A"), text("B")
		return strX(func(s *stack) string { x := a(s); return shorten(x + b(s)) })
	case "join3":
		a, b, d := text("A"), text("B"), text("C")
		return strX(func(s *stack) string { x := a(s); y := b(s); return shorten(x + y + d(s)) })
	case "text_length":
		t := text("T")
		return numX(func(s *stack) float64 { return float64(len([]rune(t(s)))) })
	case "text_letter":
		t, k := text("T"), in("N").n
		return strX(func(s *stack) string { i := k(s); return part(t(s), i, i) })
	case "text_part":
		t, a, b := text("T"), in("A").n, in("B").n
		return strX(func(s *stack) string { x, y := a(s), b(s); return part(t(s), x, y) })
	case "text_change":
		t := text("T")
		fn := map[string]func(string) string{"upper": strings.ToUpper, "lower": strings.ToLower, "title": title, "trim": strings.TrimSpace, "back": backwards,
			"digits": func(t string) string {
				return strings.Map(func(c rune) rune {
					if c >= '0' && c <= '9' || c == '.' || c == '-' {
						return c
					}
					return -1
				}, t)
			}}[orElse(f["HOW"], "upper")]
		return strX(func(s *stack) string { return fn(t(s)) })
	case "text_test":
		t, p := text("T"), text("P")
		fn := map[string]func(a, b string) bool{"has": strings.Contains, "starts": strings.HasPrefix, "ends": strings.HasSuffix}[orElse(f["HOW"], "has")]
		return boolX(func(s *stack) bool { return fn(strings.ToLower(t(s)), strings.ToLower(p(s))) })
	case "text_find":
		t, p := text("T"), text("P")
		return numX(func(s *stack) float64 {
			a, b := strings.ToLower(t(s)), strings.ToLower(p(s))
			i := strings.Index(a, b)
			if i < 0 || b == "" {
				return 0
			}
			return float64(len([]rune(a[:i])) + 1)
		})
	case "text_count":
		t, p := text("T"), text("P")
		return numX(func(s *stack) float64 {
			a, b := strings.ToLower(t(s)), strings.ToLower(p(s))
			if b == "" {
				return 0
			}
			return float64(strings.Count(a, b))
		})
	case "text_replace":
		t, p, q := text("T"), text("P"), text("Q")
		return strX(func(s *stack) string {
			a, b, by := t(s), p(s), q(s)
			if k := strings.Count(a, b); b == "" || k*len(by) > maxText {
				return a
			}
			return shorten(strings.ReplaceAll(a, b, by))
		})
	case "text_repeat":
		t, k := text("T"), in("N").n
		return strX(func(s *stack) string {
			a := t(s)
			if a == "" {
				return ""
			}
			return shorten(strings.Repeat(a, int(clamp(math.Round(k(s)), 0, float64(maxText/len(a)+1)))))
		})
	case "text_split":
		t, k, p := text("T"), in("N").n, text("SEP")
		return strX(func(s *stack) string {
			ws := splitText(t(s), p(s))
			if i, ok := nth(k(s), len(ws)); ok {
				return strings.TrimSpace(ws[i])
			}
			return ""
		})
	case "text_code":
		t := text("T")
		if f["HOW"] == "from" {
			return strX(func(s *stack) string { return string(rune(clamp(toNum(Str(t(s))), 0, unicode.MaxRune))) })
		}
		return numX(func(s *stack) float64 {
			for _, r := range t(s) {
				return float64(r)
			}
			return 0
		})
	case "to_number":
		a := in("A").n
		return numX(func(s *stack) float64 { return a(s) })
	case "format":
		a, how := in("A").n, f["HOW"]
		return strX(func(s *stack) string { return format(a(s), how) })

	case "position":
		x, y := in("X").n, in("Y").n
		return valX(func(s *stack) V { p := x(s); return At(Pos{p, y(s)}) })
	case "pos_found":
		p := in("POS").v
		return boolX(func(s *stack) bool { return p(s).k == kPos })
	case "pos_axis":
		p, y := in("POS").v, f["AXIS"] == "y"
		return numX(func(s *stack) float64 {
			at, _ := p(s).pos()
			if y {
				return at.Y
			}
			return at.X
		})
	case "pos_move":
		p, x, y := in("POS").v, in("X").n, in("Y").n
		return valX(func(s *stack) V {
			at, ok := p(s).pos()
			if !ok {
				return V{}
			}
			return At(Pos{at.X + x(s), at.Y + y(s)})
		})
	case "pos_between":
		p, q, t := in("A").v, in("B").v, in("T").n
		return valX(func(s *stack) V {
			a, ok1 := p(s).pos()
			b, ok2 := q(s).pos()
			if !ok1 || !ok2 {
				return V{}
			}
			k := t(s) / 100
			return At(Pos{a.X + (b.X-a.X)*k, a.Y + (b.Y-a.Y)*k})
		})
	case "pos_measure":
		p, q, angle := in("A").v, in("B").v, f["WHAT"] == "angle"
		return numX(func(s *stack) float64 {
			a, ok1 := p(s).pos()
			b, ok2 := q(s).pos()
			if !ok1 || !ok2 {
				return 0
			}
			if angle {
				return math.Atan2(b.Y-a.Y, b.X-a.X) / deg
			}
			return math.Hypot(b.X-a.X, b.Y-a.Y)
		})

	case "list_item":
		l, k := c.list(n, "LIST"), in("N").n
		return valX(func(s *stack) V {
			at, o := k(s), l(s)
			o.mu.Lock()
			defer o.mu.Unlock()
			if i, ok := nth(at, len(o.l)); ok {
				return o.l[i]
			}
			return Str("")
		})
	case "list_end":
		l, last := c.list(n, "LIST"), f["END"] == "last"
		return valX(func(s *stack) V {
			o := l(s)
			o.mu.Lock()
			defer o.mu.Unlock()
			if len(o.l) == 0 {
				return Str("")
			}
			if last {
				return o.l[len(o.l)-1]
			}
			return o.l[0]
		})
	case "list_random":
		l := c.list(n, "LIST")
		return valX(func(s *stack) V {
			o := l(s)
			o.mu.Lock()
			defer o.mu.Unlock()
			if len(o.l) == 0 {
				return Str("")
			}
			return o.l[rand.Intn(len(o.l))]
		})
	case "list_length":
		l := c.list(n, "LIST")
		return numX(func(s *stack) float64 { o := l(s); o.mu.Lock(); defer o.mu.Unlock(); return float64(len(o.l)) })
	case "list_index", "list_has", "list_count":
		l, x := c.list(n, "LIST"), in("ITEM").v
		if n.Op == "list_count" {
			return numX(func(s *stack) float64 {
				v, o, k := x(s), l(s), 0
				o.mu.Lock()
				defer o.mu.Unlock()
				for _, i := range o.l {
					if alike(i, v) {
						k++
					}
				}
				return float64(k)
			})
		}
		at := func(s *stack) int { v, o := x(s), l(s); o.mu.Lock(); defer o.mu.Unlock(); return find(o.l, v) + 1 }
		if n.Op == "list_has" {
			return boolX(func(s *stack) bool { return at(s) > 0 })
		}
		return numX(func(s *stack) float64 { return float64(at(s)) })
	case "list_empty":
		l := c.list(n, "LIST")
		return boolX(func(s *stack) bool { o := l(s); o.mu.Lock(); defer o.mu.Unlock(); return len(o.l) == 0 })
	case "list_math":
		l, what := c.list(n, "LIST"), f["WHAT"]
		return numX(func(s *stack) float64 { o := l(s); o.mu.Lock(); defer o.mu.Unlock(); return listMath(o.l, what) })
	case "list_join":
		l, p := c.list(n, "LIST"), text("SEP")
		return strX(func(s *stack) string {
			sep := p(s)
			var b strings.Builder
			for i, v := range l(s).copy() {
				if i > 0 {
					b.WriteString(sep)
				}
				if b.WriteString(toStr(v)); b.Len() > maxText {
					break
				}
			}
			return shorten(b.String())
		})
	}
	for name := range n.Values {
		c.in(n, name)
	}
	return valX(func(s *stack) V { s.touched++; return s.sense(n) })
}

func orElse(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func comparison(op string, a, b exprV) exprB {
	switch op {
	case "<":
		return func(s *stack) bool { x := a(s); return order(x, b(s)) < 0 }
	case ">":
		return func(s *stack) bool { x := a(s); return order(x, b(s)) > 0 }
	case "<=":
		return func(s *stack) bool { x := a(s); return order(x, b(s)) <= 0 }
	case ">=":
		return func(s *stack) bool { x := a(s); return order(x, b(s)) >= 0 }
	case "!=":
		return func(s *stack) bool { x := a(s); return order(x, b(s)) != 0 }
	}
	return func(s *stack) bool { x := a(s); return order(x, b(s)) == 0 }
}
