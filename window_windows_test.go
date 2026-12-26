package main

import (
	"runtime"
	"testing"
	"time"
)

// The editor window must never receive the script's own clicks or key presses.
func TestWindowGuardAndClose(t *testing.T) {
	runtime.LockOSThread()
	w := &window{}
	w.create()
	if w.hwnd == 0 {
		t.Fatal("no window")
	}
	be := &winBackend{}
	be.self.Store(w.hwnd)
	res := make(chan []bool, 1)
	go func() {
		time.Sleep(500 * time.Millisecond)
		sw, _, _ := pGetSystemMetrics.Call(0)
		sh, _, _ := pGetSystemMetrics.Call(1)
		be.MoveTo(int(sw/2), int(sh/2))
		over, focus := be.OverSelf(), be.SelfFocused()
		w.Minimize()
		time.Sleep(200 * time.Millisecond)
		gone := be.OverSelf()
		w.Restore()
		time.Sleep(200 * time.Millisecond)
		res <- []bool{over, focus, !gone, be.OverSelf()}
		user32.NewProc("PostMessageW").Call(w.hwnd, 0x10, 0, 0)
	}()
	loop()
	for i, ok := range <-res {
		if !ok {
			t.Errorf("check %d failed", i)
		}
	}
}
