package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type Script struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Updated   time.Time       `json:"updated"`
	Workspace json.RawMessage `json:"workspace,omitempty"`
	Screens   json.RawMessage `json:"screens,omitempty"`
}

type Settings struct {
	StartKey  string `json:"startKey"`
	Countdown int    `json:"countdown"`
	Last      string `json:"last"`
	ShowCode  bool   `json:"showCode"`
	Skin      string `json:"skin"`
	Backdrop  string `json:"backdrop"` // a premade background, or "custom"
	Picture   string `json:"picture"`  // the uploaded picture or GIF behind the blocks
	Dim       int    `json:"dim"`
	Motion    string `json:"motion,omitempty"` // how fast animations move: slow, fast, still, or empty for normal
	Labs      bool   `json:"labs"`             // experimental blocks

	Fov   float64 `json:"fov,omitempty"` // for 3D tracking
	Speed float64 `json:"speed,omitempty"`
}

// Store keeps every script as its own file, so one damaged file can't lose the others.
type Store struct {
	mu  sync.Mutex
	dir string
}

var idRe = regexp.MustCompile(`^[0-9a-f]{12}$`)

func NewStore(dir string) (*Store, error) {
	s := &Store{dir: dir}
	return s, os.MkdirAll(filepath.Join(dir, "scripts"), 0o755)
}

func (s *Store) path(id string) (string, error) {
	if !idRe.MatchString(id) {
		return "", errors.New("bad script id")
	}
	return filepath.Join(s.dir, "scripts", id+".json"), nil
}

// writeFile replaces the file in one step, so a crash never leaves half a script.
func writeFile(path string, v any) error {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) read(id string) (Script, error) {
	var sc Script
	p, err := s.path(id)
	if err != nil {
		return sc, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return sc, err
	}
	err = json.Unmarshal(b, &sc)
	sc.ID = id
	return sc, err
}

func (s *Store) Get(id string) (Script, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.read(id) }

func (s *Store) List() []Script {
	s.mu.Lock()
	defer s.mu.Unlock()
	files, _ := filepath.Glob(filepath.Join(s.dir, "scripts", "*.json"))
	out := []Script{}
	for _, f := range files {
		if sc, err := s.read(strings.TrimSuffix(filepath.Base(f), ".json")); err == nil {
			sc.Workspace, sc.Screens = nil, nil
			out = append(out, sc)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func (s *Store) Create(name string, ws, screens json.RawMessage) (Script, error) {
	b := make([]byte, 6)
	rand.Read(b)
	sc := Script{ID: hex.EncodeToString(b), Name: name, Workspace: ws, Screens: screens}
	return sc, s.Save(&sc)
}

func (s *Store) Save(sc *Script) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.path(sc.ID)
	if err != nil {
		return err
	}
	if sc.Name = strings.TrimSpace(sc.Name); sc.Name == "" {
		sc.Name = "Untitled script"
	}
	sc.Updated = time.Now()
	return writeFile(p, sc)
}

// Delete moves the script into a "deleted" folder rather than erasing it.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.path(id)
	if err != nil {
		return err
	}
	bin := filepath.Join(s.dir, "deleted")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}
	return os.Rename(p, filepath.Join(bin, id+".json"))
}

func (s *Store) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := Settings{StartKey: "F6", Countdown: 3, ShowCode: true}
	if b, err := os.ReadFile(filepath.Join(s.dir, "settings.json")); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	if _, ok := keyCodes[st.StartKey]; !ok {
		st.StartKey = "F6"
	}
	st.Countdown = max(0, min(st.Countdown, 30))
	return st
}

func (s *Store) SaveSettings(st Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeFile(filepath.Join(s.dir, "settings.json"), st)
}
