package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// saved is a remembered value in a file: [kind, number, number, text].
type saved struct {
	K kind    `json:"k"`
	N float64 `json:"n,omitempty"`
	M float64 `json:"m,omitempty"`
	S string  `json:"s,omitempty"`
}

// Remember keeps a script's variables and lists between runs. With save it stores them first.
func (s *Store) Remember(script, id string, save *[]V) []V {
	if !idRe.MatchString(script) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.dir, "memory", script+".json")
	all := map[string][]saved{}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &all) // a damaged file only means that nothing is remembered
	}
	if save != nil {
		l := make([]saved, len(*save))
		for i, v := range *save {
			l[i] = saved{v.k, v.n, v.m, v.s}
		}
		all[id] = l
		if os.MkdirAll(filepath.Dir(path), 0o755) == nil {
			_ = writeFile(path, all)
		}
		return nil
	}
	l, ok := all[id]
	if !ok {
		return nil
	}
	out := make([]V, len(l))
	for i, v := range l {
		out[i] = V{v.K, v.N, v.M, v.S}
	}
	return out
}
