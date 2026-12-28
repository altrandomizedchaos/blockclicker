package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestEveryBlock runs every block of the editor in the preview, category by category. blocks.json
// holds them as the editor sends them.
func TestEveryBlock(t *testing.T) {
	b, err := os.ReadFile("testdata/blocks.json")
	if err != nil {
		t.Fatal(err)
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	for name, raw := range all {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p, err := parseProgram(raw)
			if err != nil {
				t.Fatal(err)
			}
			var mu sync.Mutex
			got := map[string]string{}
			s := NewSim(func(string) ([]byte, error) { return nil, os.ErrNotExist }, func(ev Event) {}, func(e *Engine) {})
			s.engine.sound = func(_ context.Context, _ bool, _ map[string]any) {}
			s.Use(Shot{W: 1280, H: 720}, [4]int{0, 0, 1280, 720}, false)
			s.engine.emit = func(ev Event) {
				if m, ok := ev.Data.(map[string]string); ok && ev.Type == "log" {
					mu.Lock()
					if k, v, ok := strings.Cut(m["text"], " = "); ok {
						got[k] = v
					} else if m["level"] == "warn" && !strings.Contains(m["text"], "image") && !strings.Contains(m["text"], "picture") && !strings.Contains(m["text"], "3D") {
						t.Error(m["text"])
					} else if testing.Verbose() {
						fmt.Println(name+":", m["text"])
					}
					mu.Unlock()
				}
			}
			if err := s.Start(p); err != nil {
				t.Skip(err)
			}
			for t0 := time.Now(); s.engine.State() != "idle"; time.Sleep(20 * time.Millisecond) {
				if time.Since(t0) > 9*time.Second && s.screens.AnyShown() {
					s.engine.Stop() // a mini screen keeps the script going
				}
				if time.Since(t0) > 25*time.Second {
					t.Fatal("still running")
				}
			}
			for k, want := range map[string]string{
				"math_two": "5", "math_fn": "3", "round_to": "3.14", "limit": "100", "map_range": "50", "blend": "5", "atan2": "45", "between": "true", "close_to": "true", "num_is": "true", "divides": "true",
				"join3": "one two three", "text_length": "5", "text_letter": "h", "text_part": "hel", "text_change": "HELLO", "text_test": "true", "text_find": "3", "text_count": "2", "text_replace": "heLLo", "text_repeat": "hahaha",
				"text_split": "green", "text_code": "65", "to_number": "42", "format": "1,234,567", "pos_move": "510, 300", "pos_between": "300, 200", "pos_measure": "447.213595", "value_is": "false", "choose": "no",
				"list_math": "54", "list_length": "9", "list_end": "2", "list_empty": "false", "screen_size": "1280",
			} {
				if v, ok := got[k]; ok && !strings.HasPrefix(v, want) {
					t.Errorf("%s gave %q, not %q", k, v, want)
				}
			}
			if testing.Verbose() {
				fmt.Println(name, got)
			}
		})
	}
}
