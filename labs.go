package main

import (
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"strconv"
	"time"
)

// labRoutes are the parts of the server for 3D tracking and the premade backgrounds.
func (a *App) labRoutes(m *http.ServeMux) {
	t := a.engine.track
	ok := map[string]bool{"ok": true}
	m.HandleFunc("GET /api/track", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]any{"status": t.Status(), "worlds": t.List()}, nil
	}))
	m.HandleFunc("POST /api/track/start", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		if !a.store.Settings().Labs {
			return nil, errors.New("experimental blocks are turned off in Settings")
		}
		var o RecordOptions
		if err := json.NewDecoder(r.Body).Decode(&o); err != nil {
			return nil, err
		}
		done, err := a.borrow()
		if err != nil {
			return nil, err
		}
		defer done()
		a.sim.engine.Stop()
		a.win.Minimize() // out of the way, so that the game is in front
		for i := 4; i > 0; i-- {
			a.emit(Event{"track", map[string]any{"left": i}})
			select {
			case <-time.After(time.Second):
			case <-r.Context().Done():
				a.win.Restore()
				return nil, errors.New("cancelled")
			}
		}
		if err := t.Start(o, false); err != nil {
			a.win.Restore()
			return nil, err
		}
		return t.Status(), nil
	}))
	m.HandleFunc("POST /api/track/stop", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		t.Stop()
		return t.Status(), nil
	}))
	m.HandleFunc("POST /api/track/keep", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var in struct{ Name string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			return nil, err
		}
		return t.Keep(in.Name)
	}))
	m.HandleFunc("POST /api/track/drop", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		t.Drop()
		return ok, nil
	}))
	m.HandleFunc("GET /api/worlds/{id}", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return t.Get(r.PathValue("id"))
	}))
	m.HandleFunc("DELETE /api/worlds/{id}", a.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return ok, t.Delete(r.PathValue("id"))
	}))
	m.HandleFunc("GET /api/back/{name}", func(w http.ResponseWriter, r *http.Request) {
		if !a.allowed(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		size := func(k string, d int) int {
			n, err := strconv.Atoi(r.URL.Query().Get(k))
			if err != nil {
				return d
			}
			return max(40, min(n, 2560))
		}
		var img image.Image
		if _, found := premade[r.PathValue("name")]; found {
			img = backdrop(r.PathValue("name"), size("w", 1600), size("h", 900))
		} else if part, clear := piece(r.PathValue("name"), size("w", 1600), size("h", 900)); part != nil {
			w.Header().Set("Cache-Control", "private, max-age=86400")
			if clear {
				w.Header().Set("Content-Type", "image/png")
				_ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(w, part)
				return
			}
			img = part
		}
		if img == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_ = jpeg.Encode(w, img, &jpeg.Options{Quality: 90})
	})
}
