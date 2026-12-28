package main

import (
	"unsafe"
)

var (
	pStretchBlt     = gdi32.NewProc("StretchBlt")
	pStretchMode    = gdi32.NewProc("SetStretchBltMode")
	pGetClientRect  = user32.NewProc("GetClientRect")
	pClientToScreen = user32.NewProc("ClientToScreen")
)

// Small gives a shrunken copy of a part of the screen. It lives in memory only.
func (b *winBackend) Small(x, y, w, h, tw, th int) []byte {
	hd := struct {
		size          uint32
		w, h          int32
		planes, bits  uint16
		comp, imgSize uint32
		_             [4]uint32
	}{w: int32(tw), h: -int32(th), planes: 1, bits: 32}
	hd.size = uint32(unsafe.Sizeof(hd))
	screen, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, screen)
	mem, _, _ := pCompatDC.Call(screen)
	defer pDeleteDC.Call(mem)
	var bits unsafe.Pointer
	bmp, _, _ := pDIBSection.Call(screen, uintptr(unsafe.Pointer(&hd)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return nil
	}
	defer pDeleteObj.Call(bmp)
	old, _, _ := pSelectObj.Call(mem, bmp)
	defer pSelectObj.Call(mem, old)
	pStretchMode.Call(mem, 4) // average the pixels instead of skipping some
	pStretchBlt.Call(mem, 0, 0, uintptr(tw), uintptr(th), screen, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0x00CC0020)
	pGdiFlush.Call()
	out := make([]byte, tw*th*4)
	copy(out, unsafe.Slice((*byte)(bits), len(out)))
	return out
}

// Front is the inside of the window that is in front, unless that is the editor itself.
func (b *winBackend) Front() (x, y, w, h int) {
	win, _, _ := pGetForeground.Call()
	if win == 0 || win == b.self.Load() {
		return
	}
	var r struct{ L, T, R, B int32 }
	var p point
	pGetClientRect.Call(win, uintptr(unsafe.Pointer(&r)))
	pClientToScreen.Call(win, uintptr(unsafe.Pointer(&p)))
	return int(p.X), int(p.Y), int(r.R), int(r.B)
}
