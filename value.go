package main

import (
	"math"
	"strconv"
	"strings"
	"sync"
)

// V is what a variable, a list item or a slot holds: a number, text, yes/no, a place or nothing.
// It is a plain value, so passing numbers around costs no memory.
type V struct {
	k    kind
	n, m float64 // the number, yes/no as 1 or 0, or x and y
	s    string
}

type kind uint8

const (
	kNil kind = iota
	kNum
	kStr
	kBool
	kPos
)

// Pos is a place on the screen. A failed search gives nothing instead.
type Pos struct{ X, Y float64 }

func Num(x float64) V { return V{k: kNum, n: x} }
func Str(s string) V  { return V{k: kStr, s: s} }
func At(p Pos) V      { return V{k: kPos, n: p.X, m: p.Y} }
func Bool(b bool) V {
	if b {
		return V{k: kBool, n: 1}
	}
	return V{k: kBool}
}

func (v V) pos() (Pos, bool) { return Pos{v.n, v.m}, v.k == kPos }

func asNum(v V) (float64, bool) {
	switch v.k {
	case kNum, kBool:
		return v.n, true
	case kStr:
		t := strings.TrimSpace(v.s)
		if t == "" {
			return 0, false
		}
		if c := t[0]; c > '9' && c != 'i' && c != 'I' && c != 'n' && c != 'N' { // most words are ruled out at a glance
			return 0, false
		}
		x, err := strconv.ParseFloat(t, 64)
		return x, err == nil && !math.IsNaN(x) && !math.IsInf(x, 0)
	}
	return 0, v.k == kNil
}

func toNum(v V) float64 {
	if v.k == kNum {
		return v.n
	}
	if x, ok := asNum(v); ok {
		return x
	}
	return 0
}

func numText(x float64) string {
	if x == math.Trunc(x) && math.Abs(x) < 1e9 {
		return strconv.FormatInt(int64(x), 10)
	}
	return strconv.FormatFloat(math.Round(x*1e9)/1e9, 'f', -1, 64)
}

func toStr(v V) string {
	switch v.k {
	case kStr:
		return v.s
	case kNum:
		return numText(v.n)
	case kBool:
		return strconv.FormatBool(v.n != 0)
	case kPos:
		return numText(v.n) + ", " + numText(v.m)
	}
	return ""
}

func toBool(v V) bool {
	switch v.k {
	case kPos:
		return true
	case kNum, kBool:
		return v.n != 0
	case kStr:
		return v.s != "" && v.s != "0" && v.s != "false"
	}
	return false
}

// order compares as numbers when both sides are numbers, and as text otherwise.
func order(a, b V) int {
	x, ok := asNum(a)
	if ok {
		var y float64
		if y, ok = asNum(b); ok {
			switch {
			case x < y:
				return -1
			case x > y:
				return 1
			}
			return 0
		}
	}
	return strings.Compare(strings.ToLower(toStr(a)), strings.ToLower(toStr(b)))
}

func alike(a, b V) bool {
	if x, ok := asNum(a); ok {
		if y, ok := asNum(b); ok {
			return x == y
		}
	}
	return strings.EqualFold(toStr(a), toStr(b))
}

// slot is one variable and list one list. Stacks run side by side, so each has its own lock.
type slot struct {
	mu sync.Mutex
	v  V
}

func (s *slot) get() V  { s.mu.Lock(); v := s.v; s.mu.Unlock(); return v }
func (s *slot) set(v V) { s.mu.Lock(); s.v = v; s.mu.Unlock() }

type list struct {
	mu sync.Mutex
	l  []V
}

func (l *list) copy() []V {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]V(nil), l.l...)
}

func (l *list) edit(f func([]V) []V) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := f(l.l)
	if len(n) > maxList {
		n = n[:maxList]
	}
	l.l = n
}
