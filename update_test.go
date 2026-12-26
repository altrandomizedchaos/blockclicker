package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"1.2.1", "1.2.0", true}, {"1.10.0", "1.9.9", true}, {"1.2.0", "1.2.0", false}, {"1.1.9", "1.2.0", false}, {"2.0", "1.2.0", false}, {"", "1.2.0", false}, {"9.x.0", "1.2.0", false}} {
		if newer(c.a, c.b) != c.want {
			t.Error(c)
		}
	}
}

func TestInstall(t *testing.T) {
	good := []byte("the new program")
	sum := sha256.Sum256(good)
	ok := Release{Version: "99.0.0", File: "app 99.exe", Size: int64(len(good)), SHA256: hex.EncodeToString(sum[:])}
	run := func(name string, edit func(*Release), body []byte, code int, works bool) {
		r := ok
		edit(&r)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			if q.URL.Path == "/x/latest.json" {
				json.NewEncoder(w).Encode(r)
			} else if q.URL.Path == "/x/app 99.exe" {
				w.WriteHeader(code)
				w.Write(body)
			} else {
				w.WriteHeader(404)
			}
		}))
		defer srv.Close()
		exe := filepath.Join(t.TempDir(), "app.exe")
		os.WriteFile(exe, []byte("old"), 0o755)
		u := NewUpdater(srv.URL+"/x/latest.json", exe, func(Event) {})
		if f, err := u.Check(); f == nil || err != nil {
			t.Fatal(name, err)
		}
		err := u.Install()
		now, _ := os.ReadFile(exe)
		want := "old"
		if works {
			want = string(good)
		}
		if (err == nil) != works || string(now) != want {
			t.Errorf("%s: err=%v, file=%q", name, err, now)
		}
		if _, e := os.Stat(exe + ".new"); e == nil {
			t.Errorf("%s: left the download behind", name)
		}
		if works {
			u.Undo()
			if now, _ = os.ReadFile(exe); string(now) != "old" {
				t.Error("undo did not restore the old program")
			}
		}
	}
	same := func(*Release) {}
	run("good", same, good, 200, true)
	run("tampered", same, []byte("the bad program"), 200, false)
	run("cut short", same, good[:5], 200, false)
	run("too long", same, append(append([]byte{}, good...), "extra"...), 200, false)
	run("missing", same, nil, 404, false)
	run("outside path", func(r *Release) { r.File = "../y.exe" }, good, 200, false)
}
