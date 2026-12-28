package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"io/fs"
	"math"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed all:ui/dist
var uiFiles embed.FS

// WindowCtl lets the server tuck the editor away while the user picks a spot.
type WindowCtl interface {
	Minimize()
	Restore()
	Quit() // saves and closes the app
}

type noWindow struct{}

func (noWindow) Minimize() {}
func (noWindow) Restore()  {}
func (noWindow) Quit()     { os.Exit(0) }

type App struct {
	store  *Store
	engine *Engine
	be     Backend
	win    WindowCtl
	token  string
	addr   string

	mu       sync.Mutex
	subs     map[chan Event]bool
	lastSeen time.Time
	picking  bool
	upd      *Updater
	screens  *Screens
	sim      *Sim
	waits    map[string]chan struct{} // sounds that a script is waiting for
	waitNo   int
	relaunch func() error // starts the freshly installed version
}

func NewApp(dir string, be Backend) (*App, error) {
	st, err := NewStore(dir)
	if err != nil {
		return nil, err
	}
	b := make([]byte, 16)
	rand.Read(b)
	a := &App{store: st, be: be, win: noWindow{}, token: hex.EncodeToString(b), subs: map[chan Event]bool{}, waits: map[string]chan struct{}{}, lastSeen: time.Now()}
	a.engine = NewEngine(be, a.emit)
	a.screens = NewScreens(st.Asset, be.Grab, func(n, x, y int) {
		a.emit(Event{"screenmoved", map[string]int{"n": n, "x": x, "y": y}})
	})
	a.screens.cursor = be.CursorPos
	a.engine.screens = a.screens
	a.engine.memory = st.Remember
	a.engine.sound = a.sound
	if e, ok := be.(eyes); ok {
		a.engine.track.eyes = e
	}
	a.engine.track.dir, a.engine.track.tell = dir, a.emit
	a.sim = NewSim(st.Asset, a.emit, func(e *Engine) { e.sound, e.track.dir = a.sound, dir })
	a.engine.preempt = func() bool {
		if on, script := a.engine.track.On(); on && !script {
			a.engine.track.Stop()
			a.win.Restore()
			return true
		}
		if a.sim.engine.State() == "idle" {
			return false
		}
		a.sim.engine.Stop()
		return true
	}
	a.engine.SetStartKey(st.Settings().StartKey)
	go a.engine.HotkeyLoop(func(err error) { a.engine.log("warn", capital(err.Error())) })
	return a, nil
}

// sound asks the editor window to play something, and can wait until it has finished.
func (a *App) sound(ctx context.Context, wait bool, data map[string]any) {
	if !wait {
		a.emit(Event{"audio", data})
		return
	}
	done := make(chan struct{})
	a.mu.Lock()
	if len(a.subs) == 0 { // nobody there to play it
		a.mu.Unlock()
		return
	}
	a.waitNo++
	id := strconv.Itoa(a.waitNo)
	a.waits[id] = done
	a.mu.Unlock()
	data["id"] = id
	a.emit(Event{"audio", data})
	select {
	case <-done:
	case <-ctx.Done():
	}
	a.mu.Lock()
	delete(a.waits, id)
	a.mu.Unlock()
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (a *App) emit(ev Event) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for ch := range a.subs {
		select {
		case ch <- ev:
		default:
			if ev.Type == "state" || ev.Type == "sim" { // never lose a state change: drop the oldest message instead
				select {
				case <-ch:
				default:
				}
				select {
				case ch <- ev:
				default:
				}
			}
		}
	}
}

// Listen serves the editor to this computer only.
func (a *App) Listen(port int) (string, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return "", err
	}
	a.addr = ln.Addr().String()
	go http.Serve(ln, a.routes())
	return "http://" + a.addr + "/?t=" + a.token, nil
}

func (a *App) allowed(r *http.Request) bool {
	tok := r.Header.Get("X-Token")
	if tok == "" {
		tok = r.URL.Query().Get("t")
	}
	return subtle.ConstantTimeCompare([]byte(tok), []byte(a.token)) == 1
}

// api only answers requests that carry this launch's secret, so web pages can't drive the mouse.
func (a *App) api(h func(w http.ResponseWriter, r *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.allowed(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxAsset)
		v, err := h(w, r)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			v = map[string]string{"error": err.Error()}
		}
		json.NewEncoder(w).Encode(v)
	}
}

func (a *App) routes() http.Handler {
	m := http.NewServeMux()
	dist, _ := fs.Sub(uiFiles, "ui/dist")
	m.Handle("GET /", http.FileServerFS(dist))
	ok := map[string]bool{"ok": true}

	m.HandleFunc("GET /api/scripts", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return a.store.List(), nil
	}))
	m.HandleFunc("GET /api/scripts/{id}", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return a.store.Get(r.PathValue("id"))
	}))
	m.HandleFunc("POST /api/scripts", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in Script
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			return nil, err
		}
		return a.store.Create(in.Name, in.Workspace, in.Screens)
	}))
	m.HandleFunc("PUT /api/scripts/{id}", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in Script
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			return nil, err
		}
		in.ID = r.PathValue("id")
		if _, err := a.store.Get(in.ID); err != nil {
			return nil, err
		}
		return ok, a.store.Save(&in)
	}))
	m.HandleFunc("DELETE /api/scripts/{id}", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return ok, a.store.Delete(r.PathValue("id"))
	}))
	m.HandleFunc("GET /api/settings", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return a.store.Settings(), nil
	}))
	m.HandleFunc("PUT /api/settings", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var st Settings
		if err := json.NewDecoder(r.Body).Decode(&st); err != nil {
			return nil, err
		}
		if err := a.store.SaveSettings(st); err != nil {
			return nil, err
		}
		a.engine.SetStartKey(st.StartKey)
		return ok, nil
	}))
	m.HandleFunc("PUT /api/program", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var raw json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
			return nil, err
		}
		p, err := parseProgram(raw)
		if err == nil {
			a.engine.SetProgram(p)
		}
		return ok, err
	}))
	m.HandleFunc("POST /api/run", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		a.sim.engine.Stop()
		return ok, a.engine.Start(a.store.Settings().Countdown)
	}))
	m.HandleFunc("POST /api/stop", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		a.engine.Stop()
		return ok, nil
	}))
	m.HandleFunc("POST /api/capture", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		a.engine.SetNoStart(r.URL.Query().Get("on") == "1")
		return ok, nil
	}))
	m.HandleFunc("POST /api/pick", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return a.pick(r)
	}))
	m.HandleFunc("POST /api/drag", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return a.drag(r)
	}))
	m.HandleFunc("POST /api/snap", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return a.snap(r)
	}))
	m.HandleFunc("POST /api/tryimage", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return a.tryImage(r)
	}))
	m.HandleFunc("GET /api/update", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]any{"version": version, "updated": a.upd.Updated, "found": a.upd.Found()}, nil
	}))
	m.HandleFunc("POST /api/update/check", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		f, err := a.upd.Check()
		return map[string]any{"found": f}, err
	}))
	m.HandleFunc("POST /api/update/install", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		done, err := a.borrow() // no script can start while the app replaces itself
		if err != nil {
			return nil, err
		}
		defer done()
		if err := a.upd.Install(); err != nil {
			return nil, err
		}
		if err := a.relaunch(); err != nil {
			a.upd.Undo()
			return nil, fmt.Errorf("the new version would not start, so the old one was kept: %w", err)
		}
		go func() { time.Sleep(700 * time.Millisecond); a.win.Quit() }()
		return ok, nil
	}))
	m.HandleFunc("POST /api/audio/done", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if ch := a.waits[r.URL.Query().Get("id")]; ch != nil {
			delete(a.waits, r.URL.Query().Get("id"))
			close(ch)
		}
		return ok, nil
	}))
	m.HandleFunc("POST /api/assets", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, fmt.Errorf("that file is too big. The limit is %d MB", maxAsset>>20)
		}
		id, err := a.store.AddAsset(b, r.URL.Query().Get("ext"))
		return map[string]string{"id": id}, err
	}))
	m.HandleFunc("GET /api/assets/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !a.allowed(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		b, err := a.store.Asset(r.PathValue("id"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, r.PathValue("id"), time.Time{}, bytes.NewReader(b))
	})
	m.HandleFunc("POST /api/screens/picture", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		d := defaultDesign(1)
		if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
			return nil, err
		}
		if d.W > 1600 || d.H > 1200 {
			k := min(1600/float64(d.W), 1200/float64(d.H))
			d.W, d.H = int(float64(d.W)*k), int(float64(d.H)*k)
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, a.screens.Picture(d)); err != nil {
			return nil, err
		}
		return map[string]string{"image": "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())}, nil
	}))
	m.HandleFunc("POST /api/screens/preview", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		d := defaultDesign(1)
		if err := json.NewDecoder(r.Body).Decode(&d); err != nil {
			return nil, err
		}
		if a.engine.State() != "idle" {
			return nil, fmt.Errorf("stop the script first")
		}
		if r.URL.Query().Get("on") == "1" {
			a.screens.Preview(d)
		} else {
			a.screens.Reset(nil)
		}
		return ok, nil
	}))
	m.HandleFunc("POST /api/sim/open", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		// ?screen=1 uses a picture of the real screen, 0 a plain desktop, nothing keeps what was there
		pic := r.URL.Query().Get("screen")
		if pic == "" && a.sim.Ready() {
			return a.sim.Desktop(), nil
		}
		a.sim.engine.Stop()
		var main [4]int
		main[0], main[1], main[2], main[3] = a.be.Screen()
		if pic == "1" {
			done, err := a.borrow()
			if err != nil {
				return nil, err
			}
			defer done()
			a.win.Minimize()
			time.Sleep(500 * time.Millisecond)
			defer a.win.Restore()
		}
		a.sim.Use(a.be.Capture(), main, pic == "1")
		return a.sim.Desktop(), nil
	}))
	m.HandleFunc("POST /api/sim/start", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		if a.engine.State() != "idle" {
			return nil, fmt.Errorf("stop the script first")
		}
		if !a.sim.Ready() {
			return nil, fmt.Errorf("the preview isn't open")
		}
		a.sim.engine.Stop()
		a.engine.mu.Lock()
		p := a.engine.program
		a.engine.mu.Unlock()
		return ok, a.sim.Start(p)
	}))
	m.HandleFunc("POST /api/sim/stop", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		a.sim.engine.Stop()
		return ok, nil
	}))
	m.HandleFunc("POST /api/sim/input", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct {
			Kind, Code string
			X, Y       int
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			return nil, err
		}
		if in.Kind == "keydown" || in.Kind == "keyup" {
			a.sim.UserKey(in.Code, in.Kind == "keydown")
		} else {
			a.sim.Mouse(in.Kind, in.X, in.Y)
		}
		return ok, nil
	}))
	a.labRoutes(m)
	m.HandleFunc("GET /api/events", a.events)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.addr {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		m.ServeHTTP(w, r)
	})
}

// borrow puts the app in picking mode, so the start key and other picks stay out of the way.
func (a *App) borrow() (func(), error) {
	if a.engine.State() != "idle" {
		return nil, fmt.Errorf("stop the script first")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.picking {
		return nil, fmt.Errorf("already picking something")
	}
	a.picking = true
	a.engine.SetPicking(true)
	return func() {
		a.engine.SetPicking(false)
		a.mu.Lock()
		a.picking = false
		a.mu.Unlock()
	}, nil
}

func (a *App) spot(x, y int) map[string]any {
	r, g, b := a.be.Pixel(x, y)
	return map[string]any{"x": x, "y": y, "color": fmt.Sprintf("#%02x%02x%02x", r, g, b)}
}

var cancelled = map[string]any{"cancelled": true}

// waitF8 waits for F8 (take it) or Escape (cancel), whichever program is in front.
func (a *App) waitF8(r *http.Request) (bool, error) {
	deadline := time.After(2 * time.Minute)
	t := time.NewTicker(10 * time.Millisecond)
	defer t.Stop()
	f8, esc := keyCodes["F8"], keyCodes["Escape"]
	wasF8, wasEsc := true, true
	for {
		select {
		case <-r.Context().Done():
			return false, r.Context().Err()
		case <-deadline:
			return false, nil
		case <-t.C:
			dF8, dEsc := a.be.IsDown(f8), a.be.IsDown(esc)
			if dEsc && !wasEsc {
				return false, nil
			}
			if dF8 && !wasF8 {
				return true, nil
			}
			wasF8, wasEsc = dF8, dEsc
		}
	}
}

func (a *App) pick(r *http.Request) (any, error) {
	done, err := a.borrow()
	if err != nil {
		return nil, err
	}
	defer done()
	a.win.Minimize()
	defer a.win.Restore()
	if ok, err := a.waitF8(r); !ok {
		return cancelled, err
	}
	return a.spot(a.be.CursorPos()), nil
}

// drag follows the pointer until the mouse button is let go. The editor window
// steps aside as soon as the dot really moves, so anything behind it can be reached.
func (a *App) drag(r *http.Request) (any, error) {
	done, err := a.borrow()
	if err != nil {
		return nil, err
	}
	defer done()
	held := func() bool { return a.be.IsDown(1) || a.be.IsDown(2) }
	x0, y0 := a.be.CursorPos()
	moved := false
	defer func() {
		if moved {
			a.be.Dot(false, 0, 0)
			a.win.Restore()
		}
	}()
	for held() {
		x, y := a.be.CursorPos()
		if !moved && abs(x-x0)+abs(y-y0) > 8 {
			moved = true
			a.win.Minimize()
		}
		if moved {
			a.be.Dot(true, x, y)
		}
		if a.be.IsDown(keyCodes["Escape"]) || r.Context().Err() != nil {
			return cancelled, nil
		}
		time.Sleep(8 * time.Millisecond)
	}
	if !moved {
		return map[string]any{"click": true}, nil
	}
	x, y := a.be.CursorPos()
	a.be.Dot(false, 0, 0)
	time.Sleep(60 * time.Millisecond) // let the dot disappear before reading the color
	return a.spot(x, y), nil
}

// snap hides the editor, waits for F8 and returns a picture of the screen to crop.
func (a *App) snap(r *http.Request) (any, error) {
	done, err := a.borrow()
	if err != nil {
		return nil, err
	}
	defer done()
	a.win.Minimize()
	defer a.win.Restore()
	if ok, err := a.waitF8(r); !ok {
		return cancelled, err
	}
	s := a.be.Capture()
	if s.W == 0 {
		return nil, fmt.Errorf("Windows would not let the app see the screen")
	}
	img := image.NewNRGBA(image.Rect(0, 0, s.W, s.H))
	for i := 0; i < len(s.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = s.Pix[i+2], s.Pix[i+1], s.Pix[i], 255
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return map[string]any{"image": "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())}, nil
}

// tryImage hides the editor for a moment and reports the closest match on the screen.
func (a *App) tryImage(r *http.Request) (any, error) {
	var in struct{ Image string }
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return nil, err
	}
	n, err := DecodeNeedle(in.Image)
	if err != nil {
		return nil, err
	}
	done, err := a.borrow()
	if err != nil {
		return nil, err
	}
	defer done()
	a.win.Minimize()
	time.Sleep(500 * time.Millisecond) // the window needs a moment to slide away
	s := a.be.Capture()
	a.win.Restore()
	if m := Find(s, n); len(m) > 0 {
		return map[string]any{"found": true, "x": m[0].X, "y": m[0].Y, "score": int(math.Round(m[0].Score * 100))}, nil
	}
	return map[string]any{"found": false}, nil
}

func (a *App) events(w http.ResponseWriter, r *http.Request) {
	if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("t")), []byte(a.token)) != 1 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	fl := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	ch := make(chan Event, 256)
	a.mu.Lock()
	a.subs[ch] = true
	a.mu.Unlock()
	a.engine.SetNoStart(false)
	defer func() {
		a.mu.Lock()
		delete(a.subs, ch)
		a.lastSeen = time.Now()
		a.mu.Unlock()
	}()
	send := func(ev Event) error {
		b, _ := json.Marshal(ev)
		_, err := fmt.Fprintf(w, "data: %s\n\n", b)
		fl.Flush()
		return err
	}
	go a.upd.Settle() // the editor is up, so the previous version is no longer needed
	send(Event{"state", map[string]any{"state": a.engine.State()}})
	ping := time.NewTicker(2 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-ch:
			if send(ev) != nil {
				return
			}
		case <-ping.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

// Abandoned reports whether every editor window has been closed for a while.
func (a *App) Abandoned(d time.Duration) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.subs) == 0 && time.Since(a.lastSeen) > d
}
