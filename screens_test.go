package main

import (
	"errors"
	"image/color"
	"testing"
)

func none(string) ([]byte, error) { return nil, errors.New("none") }

func TestScreens(t *testing.T) {
	s := NewScreens(none, nil, nil)
	d := defaultDesign(1)
	d.Auto = true
	s.Reset([]Design{d})
	put := func(it *Item) { s.Edit(1, func(m *miniScreen) { m.put(it) }) }
	put(&Item{Kind: "rect", Name: "a", X: 50, Y: 50, W: 20, H: 20, Color: "#ff0000"})
	put(&Item{Kind: "rect", Name: "a", X: 90, Y: 90, W: 20, H: 20, Color: "#00ff00"})
	put(&Item{Kind: "button", Name: "Go", Text: "Go", X: 200, Y: 100, W: 60, H: 30, Color: "#0000ff"})
	img, _ := s.render(s.list[1])
	for _, c := range []struct {
		x, y int
		want color.RGBA
	}{{60, 60, hexColor(d.Color)}, {100, 100, hexColor("#00ff00")}, {0, 0, color.RGBA{}}} {
		if got := img.RGBAAt(c.x, c.y); got != c.want {
			t.Errorf("%d,%d is %v, not %v", c.x, c.y, got, c.want)
		}
	}
	if b, _ := s.Down(1, 210, 110); !b {
		t.Error("button not hit")
	}
	s.Up(1, 5, 5) // let go elsewhere
	if s.Clicks(1, "go") != 0 {
		t.Error("counted a cancelled press")
	}
	s.Down(1, 210, 110)
	s.Up(1, 210, 110)
	if s.Clicks(1, " GO ") != 1 {
		t.Error("press not counted")
	}
	// Extreme values from blocks must not crash or freeze the drawing.
	for _, k := range []string{"text", "rect", "round", "circle", "ring", "line", "bar", "pic", "button", "list", "view"} {
		for _, v := range []float64{-1e5, 0, 1e5} {
			put(&Item{Kind: k, Name: k, Text: "wide words", X: v, Y: -v, W: v, H: v, N: v, Color: "bad", Lines: []string{"x"}})
			s.Edit(1, func(m *miniScreen) { m.Border, m.Round, m.TextSize = v, v, v; m.print("line"); m.Back = "night" })
			s.render(s.list[1])
		}
	}
	for name := range premade {
		s.Edit(1, func(m *miniScreen) { m.Back, m.W, m.H = name, 0, 0 })
		s.render(s.list[1])
	}
}
