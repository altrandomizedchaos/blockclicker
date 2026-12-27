package main

import (
	"image"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pUpdateLayered = user32.NewProc("UpdateLayeredWindow")
	pSetCapture    = user32.NewProc("SetCapture")
	pReleaseCap    = user32.NewProc("ReleaseCapture")
	pSetWindowLong = user32.NewProc("SetWindowLongPtrW")
	pAffinity      = user32.NewProc("SetWindowDisplayAffinity")
)

// ScreenHost shows the mini screens as real windows. Everything runs on one thread.
type ScreenHost struct {
	s    *Screens
	mu   sync.Mutex
	wins map[uintptr]*hostWin
}

type hostWin struct {
	h        uintptr
	n        int
	x, y     int
	w, hh    int
	opacity  float64
	through  bool
	hidden   bool // left out of screen captures while it shows a live view
	next     time.Time
	from     *miniScreen
	dragging bool
	dx, dy   int
}

const (
	exLayered = 0x00080000 | 0x08000000 | 0x80 | 0x8 // layered, never takes focus, not in the taskbar, on top
	exThrough = 0x20
)

func StartScreenHost(s *Screens) *ScreenHost {
	h := &ScreenHost{s: s, wins: map[uintptr]*hostWin{}}
	go func() {
		runtime.LockOSThread()
		inst, _, _ := pGetModule.Call(0)
		cursor, _, _ := pLoadImage.Call(0, 32512, 2, 0, 0, 0x8040)
		wc := wndClass{proc: windows.NewCallback(h.proc), inst: inst, cursor: cursor, name: u16("BlockClickerMini")}
		wc.size = uint32(unsafe.Sizeof(wc))
		pRegisterClass.Call(uintptr(unsafe.Pointer(&wc)))
		// a never-shown window whose timer keeps the drawing going, also while something is dragged
		clock, _, _ := pCreateWindow.Call(0, wc.name, 0, 0, 0, 0, 0, 0, 0, 0, inst, 0)
		pSetTimer.Call(clock, 7, 30, 0)
		loop()
	}()
	return h
}

func (h *ScreenHost) proc(hwnd, msg, wp, lp uintptr) uintptr {
	h.mu.Lock()
	w := h.wins[hwnd]
	h.mu.Unlock()
	x, y := float64(int16(lp)), float64(int16(lp>>16))
	switch {
	case msg == 0x0113 && w == nil: // WM_TIMER on the clock
		h.tick()
		return 0
	case w == nil:
	case msg == 0x0021: // WM_MOUSEACTIVATE: never take the focus away from the game
		return 3
	case msg == 0x0201 || msg == 0x0203: // left button down, or the second one of a double-click
		pSetCapture.Call(hwnd)
		if _, drag := h.s.Down(w.n, x, y); drag {
			var p point
			pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
			w.dragging, w.dx, w.dy = true, int(p.X)-w.x, int(p.Y)-w.y
		}
		return 0
	case msg == 0x0200 && w.dragging: // WM_MOUSEMOVE
		var p point
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
		h.s.Edit(w.n, func(m *miniScreen) { m.X, m.Y = int(p.X)-w.dx, int(p.Y)-w.dy })
		h.tick()
		return 0
	case msg == 0x0202: // WM_LBUTTONUP
		was := w.dragging
		w.dragging = false
		pReleaseCap.Call()
		h.s.Up(w.n, x, y)
		if was {
			h.s.onMove(w.n, w.x, w.y)
		}
		return 0
	case msg == 0x0215: // WM_CAPTURECHANGED
		w.dragging = false
	}
	r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
	return r
}

type frame struct {
	n       int
	m       *miniScreen
	d       Design
	img     *image.RGBA
	live    bool
	changed bool
}

func (h *ScreenHost) tick() {
	now := time.Now()
	h.mu.Lock()
	have := map[int]*hostWin{}
	for _, w := range h.wins {
		have[w.n] = w
	}
	h.mu.Unlock()

	var show []frame
	s := h.s
	s.mu.Lock()
	for n, m := range s.list {
		if n >= fxBase && now.After(m.until) {
			delete(s.list, n)
			continue
		}
		if !m.shown {
			continue
		}
		f := frame{n: n, m: m, d: m.Design}
		w := have[n]
		if w == nil || w.from != m || m.dirty || (!w.next.IsZero() && now.After(w.next)) {
			f.img, f.changed = s.render(m)
			for _, it := range m.items {
				f.live = f.live || it.Kind == "view"
			}
			m.dirty = false
		}
		show = append(show, f)
	}
	s.mu.Unlock()

	for _, f := range show {
		w := have[f.n]
		delete(have, f.n)
		if w == nil {
			inst, _, _ := pGetModule.Call(0)
			ex := uintptr(exLayered)
			if f.d.Through {
				ex |= exThrough
			}
			hw, _, _ := pCreateWindow.Call(ex, u16("BlockClickerMini"), 0, 0x80000000, 0, 0, 1, 1, 0, 0, inst, 0)
			if hw == 0 {
				continue
			}
			w = &hostWin{h: hw, n: f.n, through: f.d.Through}
			h.mu.Lock()
			h.wins[hw] = w
			h.mu.Unlock()
		}
		if f.d.Through != w.through {
			w.through = f.d.Through
			ex := uintptr(exLayered)
			if w.through {
				ex |= exThrough
			}
			pSetWindowLong.Call(w.h, ^uintptr(19), ex) // GWL_EXSTYLE
		}
		if f.img != nil {
			if f.live != w.hidden { // or it would film itself
				w.hidden = f.live
				v := uintptr(0)
				if f.live {
					v = 0x11
				}
				pAffinity.Call(w.h, v)
			}
			paint(w.h, f.img, f.d.X, f.d.Y, uint8(f.d.Opacity*2.55+.5))
			w.next = time.Time{}
			if f.changed {
				w.next = now.Add(35 * time.Millisecond)
				if f.live {
					w.next = now.Add(90 * time.Millisecond)
				}
			}
			if w.from == nil {
				pSetWindowPos.Call(w.h, ^uintptr(0), 0, 0, 0, 0, 0x0053) // show it on top without activating it
			}
			w.from = f.m
			w.x, w.y = f.d.X, f.d.Y
		}
	}
	for _, w := range have { // whatever is no longer shown
		h.mu.Lock()
		delete(h.wins, w.h)
		h.mu.Unlock()
		pDestroyWindow.Call(w.h)
	}
}

func bitmap(w, h int) (dc, bmp uintptr, bits []byte) {
	type header struct {
		size          uint32
		w, h          int32
		planes, bits  uint16
		comp, imgSize uint32
		_             [4]uint32
	}
	hd := header{w: int32(w), h: -int32(h), planes: 1, bits: 32}
	hd.size = uint32(unsafe.Sizeof(hd))
	dc, _, _ = pCompatDC.Call(0)
	var p unsafe.Pointer
	bmp, _, _ = pDIBSection.Call(dc, uintptr(unsafe.Pointer(&hd)), 0, uintptr(unsafe.Pointer(&p)), 0, 0)
	if bmp == 0 || p == nil {
		pDeleteDC.Call(dc)
		return 0, 0, nil
	}
	return dc, bmp, unsafe.Slice((*byte)(p), w*h*4)
}

func paint(hwnd uintptr, img *image.RGBA, x, y int, alpha uint8) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	dc, bmp, bits := bitmap(w, h)
	if bmp == 0 {
		return
	}
	for i := 0; i < len(bits); i += 4 {
		bits[i], bits[i+1], bits[i+2], bits[i+3] = img.Pix[i+2], img.Pix[i+1], img.Pix[i], img.Pix[i+3]
	}
	old, _, _ := pSelectObj.Call(dc, bmp)
	pos, size, src := point{int32(x), int32(y)}, point{int32(w), int32(h)}, point{}
	blend := [4]byte{0, 0, alpha, 1}
	pUpdateLayered.Call(hwnd, 0, uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&size)), dc,
		uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	pSelectObj.Call(dc, old)
	pDeleteObj.Call(bmp)
	pDeleteDC.Call(dc)
}

// grab copies the piece of the screen around cx, cy for a live view.
func grab(cx, cy, w, h int) *image.RGBA {
	w, h = min(w, 4000), min(h, 4000)
	dc, bmp, bits := bitmap(w, h)
	if bmp == 0 {
		return nil
	}
	old, _, _ := pSelectObj.Call(dc, bmp)
	screen, _, _ := pGetDC.Call(0)
	pBitBlt.Call(dc, 0, 0, uintptr(w), uintptr(h), screen, uintptr(cx-w/2), uintptr(cy-h/2), 0x00CC0020)
	pGdiFlush.Call()
	pReleaseDC.Call(0, screen)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(bits); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = bits[i+2], bits[i+1], bits[i], 255
	}
	pSelectObj.Call(dc, old)
	pDeleteObj.Call(bmp)
	pDeleteDC.Call(dc)
	return img
}
