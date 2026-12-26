package main

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pEllipse    = gdi32.NewProc("CreateEllipticRgn")
	pCombineRgn = gdi32.NewProc("CombineRgn")
	pSetRgn     = user32.NewProc("SetWindowRgn")
	pSetLayered = user32.NewProc("SetLayeredWindowAttributes")
	pCompatDC   = gdi32.NewProc("CreateCompatibleDC")
	pDIBSection = gdi32.NewProc("CreateDIBSection")
	pSelectObj  = gdi32.NewProc("SelectObject")
	pBitBlt     = gdi32.NewProc("BitBlt")
	pDeleteObj  = gdi32.NewProc("DeleteObject")
	pDeleteDC   = gdi32.NewProc("DeleteDC")
	pGdiFlush   = gdi32.NewProc("GdiFlush")
)

const dotSize = 26

// newDot makes the red dot that follows the pointer while a position is dragged.
// Clicks pass straight through it, and a hole in the middle keeps the target visible.
func newDot() uintptr {
	out := make(chan uintptr)
	go func() {
		runtime.LockOSThread()
		inst, _, _ := pGetModule.Call(0)
		brush, _, _ := pCreateBrush.Call(0x003A35E5)
		wc := wndClass{proc: windows.NewCallback(func(h, m, w, l uintptr) uintptr {
			r, _, _ := pDefWindowProc.Call(h, m, w, l)
			return r
		}), inst: inst, brush: brush, name: u16("BlockClickerDot")}
		wc.size = uint32(unsafe.Sizeof(wc))
		pRegisterClass.Call(uintptr(unsafe.Pointer(&wc)))
		// layered, click-through, always on top, not in the taskbar, never takes focus
		h, _, _ := pCreateWindow.Call(0x080800A8, wc.name, 0, 0x80000000, 0, 0, dotSize, dotSize, 0, 0, inst, 0)
		pSetLayered.Call(h, 0, 235, 2)
		ring, _, _ := pEllipse.Call(0, 0, dotSize+1, dotSize+1)
		hole, _, _ := pEllipse.Call(dotSize/2-4, dotSize/2-4, dotSize/2+5, dotSize/2+5)
		pCombineRgn.Call(ring, ring, hole, 4)
		pDeleteObj.Call(hole)
		pSetRgn.Call(h, ring, 1)
		out <- h
		loop()
	}()
	return <-out
}

func (b *winBackend) Dot(show bool, x, y int) {
	b.dotOnce.Do(func() { b.dot = newDot() })
	flags := uintptr(0x0010 | 0x0001 | 0x4000) // no activate, keep size, don't wait
	if show {
		flags |= 0x0040
	} else {
		flags |= 0x0080 | 0x0002
	}
	pSetWindowPos.Call(b.dot, ^uintptr(0), uintptr(x-dotSize/2), uintptr(y-dotSize/2), 0, 0, flags)
}

// OwnsPoint reports whether the editor window is what's showing at x, y.
func (b *winBackend) OwnsPoint(x, y int) bool {
	self := b.self.Load()
	if self == 0 {
		return false
	}
	p := point{int32(x), int32(y)}
	h, _, _ := pWindowFromPoint.Call(*(*uintptr)(unsafe.Pointer(&p)))
	root, _, _ := pGetAncestor.Call(h, 2)
	return root == self
}

// Capture takes a picture of every monitor.
func (b *winBackend) Capture() Shot {
	m := func(i uintptr) int { v, _, _ := pGetSystemMetrics.Call(i); return int(int32(v)) }
	s := Shot{X0: m(76), Y0: m(77), W: m(78), H: m(79)}
	type header struct {
		size          uint32
		w, h          int32
		planes, bits  uint16
		comp, imgSize uint32
		_             [4]uint32
	}
	hd := header{w: int32(s.W), h: -int32(s.H), planes: 1, bits: 32}
	hd.size = uint32(unsafe.Sizeof(hd))
	screen, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, screen)
	mem, _, _ := pCompatDC.Call(screen)
	defer pDeleteDC.Call(mem)
	var bits unsafe.Pointer
	bmp, _, _ := pDIBSection.Call(screen, uintptr(unsafe.Pointer(&hd)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return Shot{}
	}
	defer pDeleteObj.Call(bmp)
	old, _, _ := pSelectObj.Call(mem, bmp)
	pBitBlt.Call(mem, 0, 0, uintptr(s.W), uintptr(s.H), screen, uintptr(s.X0), uintptr(s.Y0), 0x00CC0020)
	pGdiFlush.Call()
	s.Pix = make([]byte, s.W*s.H*4)
	copy(s.Pix, unsafe.Slice((*byte)(bits), len(s.Pix)))
	pSelectObj.Call(mem, old)
	return s
}
