package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	appName   = "BlockClicker"
	className = "BlockClickerWindow"
)

var (
	pCreateWindow  = user32.NewProc("CreateWindowExW")
	pDefWindowProc = user32.NewProc("DefWindowProcW")
	pDestroyWindow = user32.NewProc("DestroyWindow")
	pRegisterClass = user32.NewProc("RegisterClassExW")
	pShowWindow    = user32.NewProc("ShowWindow")
	pSetForeground = user32.NewProc("SetForegroundWindow")
	pFindWindow    = user32.NewProc("FindWindowW")
	pGetMessage    = user32.NewProc("GetMessageW")
	pTranslate     = user32.NewProc("TranslateMessage")
	pDispatch      = user32.NewProc("DispatchMessageW")
	pPostQuit      = user32.NewProc("PostQuitMessage")
	pSetTimer      = user32.NewProc("SetTimer")
	pSetWindowPos  = user32.NewProc("SetWindowPos")
	pLoadImage     = user32.NewProc("LoadImageW")
	pGetDpiSystem  = user32.NewProc("GetDpiForSystem")
	pMessageBox    = user32.NewProc("MessageBoxW")
	pGetModule     = kern32.NewProc("GetModuleHandleW")
	pPostMessage   = user32.NewProc("PostMessageW")
	pIsIconic      = user32.NewProc("IsIconic")
	pUpdateWindow  = user32.NewProc("UpdateWindow")
	pCreateBrush   = gdi32.NewProc("CreateSolidBrush")
)

var pinned []*uint16 // strings handed to Windows stay reachable for the life of the app

func u16(s string) uintptr {
	p, _ := windows.UTF16PtrFromString(s)
	pinned = append(pinned, p)
	return uintptr(unsafe.Pointer(p))
}

func alert(msg string) { pMessageBox.Call(0, u16(msg), u16(appName), 0x10) }

type wndClass struct {
	size, style                           uint32
	proc                                  uintptr
	clsExtra, wndExtra                    int32
	inst, icon, cursor, brush, menu, name uintptr
	iconSm                                uintptr
}

type message struct {
	hwnd   uintptr
	msg    uint32
	wp, lp uintptr
	time   uint32
	pt     point
	_      uint32
}

type window struct {
	hwnd    uintptr
	web     *edge.Chromium
	ready   bool
	closing bool
}

func (w *window) Minimize() { pShowWindow.Call(w.hwnd, 6) }
func (w *window) Quit()     { pPostMessage.Call(w.hwnd, 0x0010, 0, 0) }
func (w *window) Restore()  { pShowWindow.Call(w.hwnd, 9); pSetForeground.Call(w.hwnd) }

// focus moves typing into the editor. It can fail while the window is being
// restored, which is harmless, so the error is dropped on purpose.
func (w *window) focus() {
	if c := w.web.GetController(); c != nil {
		_ = c.MoveFocus(edge.COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC)
	}
}

func (w *window) proc(h, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x0005: // WM_SIZE
		if w.ready && wp != 1 {
			w.web.Resize()
		}
		return 0
	case 0x0003, 0x0216: // WM_MOVE, WM_MOVING
		if w.ready {
			w.web.NotifyParentWindowPositionChanged()
		}
	case 0x0006: // WM_ACTIVATE
		if w.ready && wp&0xffff != 0 && wp>>16 == 0 {
			w.focus()
		}
		return 0
	case 0x02E0: // WM_DPICHANGED
		r := (*[4]int32)(*(*unsafe.Pointer)(unsafe.Pointer(&lp)))
		pSetWindowPos.Call(h, 0, uintptr(r[0]), uintptr(r[1]), uintptr(r[2]-r[0]), uintptr(r[3]-r[1]), 0x14)
		return 0
	case 0x0010: // WM_CLOSE: save the last change before going away
		if w.ready && !w.closing {
			w.closing = true
			w.web.Eval("window.flushSave && window.flushSave()")
			pSetTimer.Call(h, 1, 350, 0)
			return 0
		}
		pDestroyWindow.Call(h)
		return 0
	case 0x0113: // WM_TIMER
		pDestroyWindow.Call(h)
		return 0
	case 0x0002: // WM_DESTROY
		pPostQuit.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(h, msg, wp, lp)
	return r
}

func (w *window) create() {
	inst, _, _ := pGetModule.Call(0)
	icon, _, _ := pLoadImage.Call(inst, 1, 1, 0, 0, 0x8040)
	cursor, _, _ := pLoadImage.Call(0, 32512, 2, 0, 0, 0x8040)
	brush, _, _ := pCreateBrush.Call(0x00F9F5F3)
	wc := wndClass{proc: windows.NewCallback(w.proc), inst: inst, icon: icon, iconSm: icon, cursor: cursor, brush: brush, name: u16(className)}
	wc.size = uint32(unsafe.Sizeof(wc))
	pRegisterClass.Call(uintptr(unsafe.Pointer(&wc)))
	dpi := uintptr(96)
	if pGetDpiSystem.Find() == nil {
		dpi, _, _ = pGetDpiSystem.Call()
	}
	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	cw, ch := min(1240*dpi/96, sw*95/100), min(800*dpi/96, sh*90/100)
	w.hwnd, _, _ = pCreateWindow.Call(0, u16(className), u16(appName), 0xCF0000,
		(sw-cw)/2, (sh-ch)/2, cw, ch, 0, 0, inst, 0)
	pShowWindow.Call(w.hwnd, 5)
	pUpdateWindow.Call(w.hwnd)
}

func loop() {
	var m message
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// openBrowserApp is the fallback when the WebView2 part of Windows is missing.
func openBrowserApp(url string) {
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, exe := range []string{"msedge.exe", "chrome.exe"} {
			k, err := registry.OpenKey(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+exe, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			p, _, err := k.GetStringValue("")
			k.Close()
			if err == nil && exec.Command(p, "--app="+url, "--window-size=1240,800").Start() == nil {
				return
			}
		}
	}
	if windows.ShellExecute(0, nil, (*uint16)(unsafe.Pointer(u16(url))), nil, nil, 1) != nil {
		alert("Could not open a window. Please install Microsoft Edge WebView2 and try again.")
		os.Exit(1)
	}
}

// runInBrowser shows the editor in Edge or Chrome and returns once it is closed.
func runInBrowser(app *App, url string) {
	openBrowserApp(url)
	time.Sleep(20 * time.Second)
	for !app.Abandoned(8 * time.Second) {
		time.Sleep(time.Second)
	}
}

func main() {
	runtime.LockOSThread()
	serve := flag.Int("serve", 0, "developer option: only serve the editor on this port and print its address")
	dir := flag.String("data", "", "folder to keep scripts in")
	feed := flag.String("feed", updateFeed, "developer option: where to look for updates")
	after := flag.Int("after", 0, "used by updates: wait for this process to close first")
	flag.Parse()
	if *after != 0 {
		if h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(*after)); err == nil {
			windows.WaitForSingleObject(h, 20000)
			windows.CloseHandle(h)
		}
	}

	if *dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			alert("Could not find your AppData folder: " + err.Error())
			return
		}
		*dir = filepath.Join(base, appName)
	}
	if *serve == 0 {
		_, err := windows.CreateMutex(nil, false, (*uint16)(unsafe.Pointer(u16("Local\\BlockClickerSingle"))))
		if err == windows.ERROR_ALREADY_EXISTS {
			if h, _, _ := pFindWindow.Call(u16(className), 0); h != 0 {
				if ic, _, _ := pIsIconic.Call(h); ic != 0 {
					pShowWindow.Call(h, 9)
				}
				pSetForeground.Call(h)
			}
			return
		}
	}
	be := &winBackend{}
	app, err := NewApp(*dir, be)
	if err != nil {
		alert("Could not open your scripts folder: " + err.Error())
		return
	}
	be.host = StartScreenHost(app.screens)
	defer app.engine.Stop()
	exe, err := os.Executable()
	if err != nil {
		alert("Could not find the app's own file: " + err.Error())
		return
	}
	app.upd = NewUpdater(*feed, exe, app.emit)
	app.upd.Updated = *after != 0
	app.relaunch = func() error {
		args := []string{"-after", strconv.Itoa(os.Getpid())}
		flag.Visit(func(f *flag.Flag) {
			if f.Name != "after" {
				args = append(args, "-"+f.Name, f.Value.String())
			}
		})
		c := exec.Command(exe, args...)
		c.Stdout = os.Stdout
		return c.Start()
	}
	go app.upd.Loop()
	url, err := app.Listen(*serve)
	if err != nil {
		alert("Could not start: " + err.Error())
		return
	}
	if *serve != 0 {
		fmt.Println(url)
		select {}
	}

	if v, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString(""); err != nil || v == "" {
		runInBrowser(app, url)
		return
	}
	w := &window{web: edge.NewChromium()}
	w.web.AdditionalBrowserArgs = []string{"--autoplay-policy=no-user-gesture-required"} // scripts started with a key may play sounds
	w.web.DataPath = filepath.Join(os.Getenv("LOCALAPPDATA"), appName, "WebView2")
	w.web.SetErrorCallback(func(err error) {
		app.engine.Stop() // the library exits after this, so let go of every key first
		if !w.ready {
			pShowWindow.Call(w.hwnd, 0)
			runInBrowser(app, url)
			os.Exit(0)
		}
		alert("The window ran into a problem: " + err.Error())
	})
	w.create()
	w.web.Embed(w.hwnd)
	w.ready = true
	if c3 := w.web.GetController().GetICoreWebView2Controller3(); c3 != nil {
		c3.PutShouldDetectMonitorScaleChanges(true) // stay sharp when moved between monitors
	}
	be.self.Store(w.hwnd)
	app.win = w
	if s, err := w.web.GetSettings(); err == nil {
		s.PutAreDefaultContextMenusEnabled(false)
		s.PutAreDevToolsEnabled(false)
		s.PutIsZoomControlEnabled(false)
		s.PutIsStatusBarEnabled(false)
	}
	w.web.Resize()
	w.web.Navigate(url)
	w.focus()
	loop()
}
