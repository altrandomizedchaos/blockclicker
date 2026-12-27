package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// version is this build's version. release.sh compares it with what's published.
const version = "1.4.0"

// updateFeed is the small file that names the newest version.
const updateFeed = "https://raw.githubusercontent.com/altrandomizedchaos/blockclicker/updates/latest.json"

// Release is what the feed file holds.
type Release struct {
	Version string `json:"version"`
	File    string `json:"file"` // next to the feed file
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	Notes   string `json:"notes"`
}

type Updater struct {
	feed string
	exe  string
	emit func(Event)
	http *http.Client

	mu      sync.Mutex
	found   *Release
	busy    bool
	Updated bool // this launch follows an update
}

func NewUpdater(feed, exe string, emit func(Event)) *Updater {
	return &Updater{feed: feed, exe: exe, emit: emit, http: &http.Client{Timeout: 10 * time.Minute}}
}

// newer reports whether version a is higher than b. Anything malformed is never newer.
func newer(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	if len(x) != 3 || len(y) != 3 {
		return false
	}
	var p, q [3]uint64
	for i := range p {
		var e1, e2 error
		p[i], e1 = strconv.ParseUint(x[i], 10, 31)
		q[i], e2 = strconv.ParseUint(y[i], 10, 31)
		if e1 != nil || e2 != nil {
			return false
		}
	}
	for i := range p {
		if p[i] != q[i] {
			return p[i] > q[i]
		}
	}
	return false
}

func (u *Updater) get(ctx context.Context, link string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", link, nil)
	if err != nil {
		return nil, err
	}
	res, err := u.http.Do(req)
	if err != nil {
		return nil, errors.New("could not reach the update page. Check your internet connection")
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, fmt.Errorf("the update page answered with error %d", res.StatusCode)
	}
	return res.Body, nil
}

// Check asks the feed for the newest version. It returns nil when this one is current.
func (u *Updater) Check() (*Release, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	body, err := u.get(ctx, u.feed)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var r Release
	if err := json.NewDecoder(io.LimitReader(body, 1<<20)).Decode(&r); err != nil {
		return nil, errors.New("the update page could not be read")
	}
	if !newer(r.Version, version) {
		return nil, nil
	}
	u.mu.Lock()
	u.found = &r
	u.mu.Unlock()
	u.emit(Event{"update", r})
	return &r, nil
}

func (u *Updater) Found() *Release { u.mu.Lock(); defer u.mu.Unlock(); return u.found }

// Loop checks shortly after launch and then a few times a day. Being offline is not an error.
func (u *Updater) Loop() {
	for {
		_, _ = u.Check()
		time.Sleep(6 * time.Hour)
	}
}

// Install downloads the found version, checks it, and swaps it in for the running file.
// The old file stays next to it until the new version has opened properly.
func (u *Updater) Install() error {
	u.mu.Lock()
	r := u.found
	if r == nil || u.busy {
		u.mu.Unlock()
		return errors.New("there is no update to install right now")
	}
	u.busy = true
	u.mu.Unlock()
	defer func() { u.mu.Lock(); u.busy = false; u.mu.Unlock() }()

	base, err := url.Parse(u.feed)
	if err != nil {
		return err
	}
	link, err := base.Parse(url.PathEscape(r.File))
	if err != nil {
		return err
	}
	body, err := u.get(context.Background(), link.String())
	if err != nil {
		return err
	}
	defer body.Close()

	tmp := u.exe + ".new"
	f, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("the app can't replace itself in %s. Move it to a folder like Documents and try again", filepath.Dir(u.exe))
	}
	defer os.Remove(tmp) // does nothing once the file has been moved into place
	sum := sha256.New()
	got, last := int64(0), -1
	buf := make([]byte, 64<<10)
	for {
		n, rerr := body.Read(buf)
		if n > 0 {
			sum.Write(buf[:n])
			if _, err = f.Write(buf[:n]); err != nil {
				break
			}
			got += int64(n)
			if pct := int(got * 100 / max(r.Size, 1)); pct != last && pct <= 100 {
				last = pct
				u.emit(Event{"updating", pct})
			}
		}
		if rerr == io.EOF || got > r.Size {
			break
		}
		if rerr != nil {
			err = errors.New("the download was interrupted. Nothing was changed")
			break
		}
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if got != r.Size || !strings.EqualFold(hex.EncodeToString(sum.Sum(nil)), r.SHA256) {
		return errors.New("the download arrived damaged. Nothing was changed")
	}
	return swap(u.exe, tmp)
}

// swap moves the running program aside (Windows allows that) and puts the new one in its place.
func swap(exe, fresh string) error {
	old := exe + ".old"
	_ = os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return fmt.Errorf("the app file could not be replaced: %w", err)
	}
	if err := os.Rename(fresh, exe); err != nil {
		_ = os.Rename(old, exe)
		return fmt.Errorf("the app file could not be replaced: %w", err)
	}
	return nil
}

// Undo puts the previous version back when the new one would not start.
func (u *Updater) Undo() {
	if _, err := os.Stat(u.exe + ".old"); err == nil {
		_ = os.Remove(u.exe)
		_ = os.Rename(u.exe+".old", u.exe)
	}
}

// Settle removes the previous version. It is called once the editor has opened.
func (u *Updater) Settle() {
	for i := 0; i < 20; i++ {
		if err := os.Remove(u.exe + ".old"); err == nil || os.IsNotExist(err) {
			return
		}
		time.Sleep(500 * time.Millisecond) // the old program may still be closing
	}
}
