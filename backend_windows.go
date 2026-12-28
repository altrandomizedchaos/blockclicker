package main

import (
	"image"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32 = windows.NewLazySystemDLL("user32.dll")
	gdi32  = windows.NewLazySystemDLL("gdi32.dll")
	kern32 = windows.NewLazySystemDLL("kernel32.dll")

	pSendInput        = user32.NewProc("SendInput")
	pGetCursorPos     = user32.NewProc("GetCursorPos")
	pSetCursorPos     = user32.NewProc("SetCursorPos")
	pGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")
	pMapVirtualKey    = user32.NewProc("MapVirtualKeyW")
	pGetSystemMetrics = user32.NewProc("GetSystemMetrics")
	pGetDC            = user32.NewProc("GetDC")
	pReleaseDC        = user32.NewProc("ReleaseDC")
	pGetPixel         = gdi32.NewProc("GetPixel")
	pWindowFromPoint  = user32.NewProc("WindowFromPoint")
	pGetAncestor      = user32.NewProc("GetAncestor")
	pGetForeground    = user32.NewProc("GetForegroundWindow")
)

type point struct{ X, Y int32 }

type mouseInput struct {
	typ             uint32
	_               uint32
	dx, dy          int32
	data, flags, tm uint32
	_               uint32
	extra           uintptr
}

type keyInput struct {
	typ       uint32
	_         uint32
	vk, scan  uint16
	flags, tm uint32
	_         uint32
	extra     uintptr
	_         [8]byte
}

type winBackend struct {
	self    atomic.Uintptr // the editor window
	dotOnce sync.Once
	dot     uintptr
	host    *ScreenHost
}

func (b *winBackend) mouse(flags uint32, dx, dy int32, data uint32) {
	in := mouseInput{typ: 0, dx: dx, dy: dy, data: data, flags: flags}
	pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func (b *winBackend) CursorPos() (int, int) {
	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return int(p.X), int(p.Y)
}

func (b *winBackend) MoveTo(x, y int) {
	pSetCursorPos.Call(uintptr(x), uintptr(y))
	b.mouse(0x0001, 0, 0, 0) // tell programs that the pointer moved
}

func (b *winBackend) MoveBy(dx, dy int) { b.mouse(0x0001, int32(dx), int32(dy), 0) }

func (b *winBackend) Button(btn string, down bool) {
	if sw, _, _ := pGetSystemMetrics.Call(23); sw != 0 { // left-handed mouse setting
		switch btn {
		case "left":
			btn = "right"
		case "right":
			btn = "left"
		}
	}
	flag, data := uint32(0x0002), uint32(0)
	switch btn {
	case "back", "forward":
		flag, data = 0x0080, 1
		if btn == "forward" {
			data = 2
		}
	case "right":
		flag = 0x0008
	case "middle":
		flag = 0x0020
	}
	if !down {
		flag <<= 1
	}
	b.mouse(flag, 0, 0, data)
}

func (b *winBackend) Scroll(dx, dy int) {
	if dy != 0 {
		b.mouse(0x0800, 0, 0, uint32(int32(dy*120)))
	}
	if dx != 0 {
		b.mouse(0x1000, 0, 0, uint32(int32(dx*120)))
	}
}

func (b *winBackend) Key(vk uint16, down bool) {
	scan, _, _ := pMapVirtualKey.Call(uintptr(vk), 0)
	in := keyInput{typ: 1, vk: vk, scan: uint16(scan)}
	switch vk {
	case 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x2C, 0x2D, 0x2E, 0x5B, 0x6F, 0x90, 0xA3, 0xA5,
		0xAD, 0xAE, 0xAF, 0xB0, 0xB1, 0xB3:
		in.flags |= 0x0001 // extended key
	}
	if !down {
		in.flags |= 0x0002
	}
	pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func (b *winBackend) TypeRune(r rune) {
	units, _ := windows.UTF16FromString(string(r))
	for _, u := range units {
		if u == 0 {
			break
		}
		for _, fl := range []uint32{0x0004, 0x0006} {
			in := keyInput{typ: 1, scan: u, flags: fl}
			pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
		}
	}
}

func (b *winBackend) IsDown(vk uint16) bool {
	if vk == 0 {
		return false
	}
	s, _, _ := pGetAsyncKeyState.Call(uintptr(vk))
	return s&0x8000 != 0
}

func (b *winBackend) Pixel(x, y int) (uint8, uint8, uint8) {
	dc, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, dc)
	c, _, _ := pGetPixel.Call(dc, uintptr(x), uintptr(y))
	return uint8(c), uint8(c >> 8), uint8(c >> 16)
}

func (b *winBackend) OverSelf() bool {
	x, y := b.CursorPos()
	return b.host != nil && b.host.s.Covers(x, y) || b.OwnsPoint(x, y)
}

func (b *winBackend) Grab(cx, cy, w, h int) *image.RGBA { return grab(cx, cy, w, h) }

func (b *winBackend) Screen() (x, y, w, h int) {
	w1, _, _ := pGetSystemMetrics.Call(0)
	h1, _, _ := pGetSystemMetrics.Call(1)
	return 0, 0, int(w1), int(h1)
}

func (b *winBackend) SelfFocused() bool {
	self := b.self.Load()
	h, _, _ := pGetForeground.Call()
	return self != 0 && h == self
}
