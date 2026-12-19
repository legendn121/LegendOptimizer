//go:build windows

package main

// A tiny host for Microsoft Edge WebView2 (built into Windows 11), so the app
// gets its own real window instead of borrowing a browser. No extra DLLs are
// shipped: it loads the runtime that Windows already has.

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	wvUser32   = syscall.NewLazyDLL("user32.dll")
	wvKernel32 = syscall.NewLazyDLL("kernel32.dll")
	wvOle32    = syscall.NewLazyDLL("ole32.dll")
	wvDwm      = syscall.NewLazyDLL("dwmapi.dll")
	wvShcore   = syscall.NewLazyDLL("shcore.dll")

	pwRegisterClassEx   = wvUser32.NewProc("RegisterClassExW")
	pwCreateWindowEx    = wvUser32.NewProc("CreateWindowExW")
	pwDefWindowProc     = wvUser32.NewProc("DefWindowProcW")
	pwGetMessage        = wvUser32.NewProc("GetMessageW")
	pwTranslateMessage  = wvUser32.NewProc("TranslateMessage")
	pwDispatchMessage   = wvUser32.NewProc("DispatchMessageW")
	pwPostQuitMessage   = wvUser32.NewProc("PostQuitMessage")
	pwShowWindow        = wvUser32.NewProc("ShowWindow")
	pwUpdateWindow      = wvUser32.NewProc("UpdateWindow")
	pwGetClientRect     = wvUser32.NewProc("GetClientRect")
	pwLoadIcon          = wvUser32.NewProc("LoadIconW")
	pwLoadCursor        = wvUser32.NewProc("LoadCursorW")
	pwSetForeground     = wvUser32.NewProc("SetForegroundWindow")
	pwGetDpiForSystem   = wvUser32.NewProc("GetDpiForSystem")
	pwSetDpiAwareCtx    = wvUser32.NewProc("SetProcessDpiAwarenessContext")
	pwSystemParamsInfo  = wvUser32.NewProc("SystemParametersInfoW")
	pwCreateSolidBrush  = syscall.NewLazyDLL("gdi32.dll").NewProc("CreateSolidBrush")
	pwGetModuleHandle   = wvKernel32.NewProc("GetModuleHandleW")
	pwCoInitializeEx    = wvOle32.NewProc("CoInitializeEx")
	pwDwmSetWindowAttr  = wvDwm.NewProc("DwmSetWindowAttribute")
	_                   = wvShcore
)

type wvRect struct{ Left, Top, Right, Bottom int32 }

type wvMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
	Private uint32
}

type wvWndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

// A minimal COM object: a vtable pointer followed by our state.
type wvHandler struct {
	vtbl *[4]uintptr
	fn   func(hr uintptr, obj uintptr)
}

var (
	wvMu       sync.Mutex
	wvHandlers = map[uintptr]*wvHandler{} // keeps handlers alive and findable
	wvVtbl     [4]uintptr
	wvOnce     sync.Once
	wvState    struct {
		hwnd       uintptr
		controller uintptr
	}
)

func wvInitVtbl() {
	wvVtbl[0] = syscall.NewCallback(func(this, riid, ppv uintptr) uintptr {
		*(*uintptr)(unsafe.Pointer(ppv)) = this
		return 0
	})
	wvVtbl[1] = syscall.NewCallback(func(this uintptr) uintptr { return 1 })
	wvVtbl[2] = syscall.NewCallback(func(this uintptr) uintptr { return 1 })
	wvVtbl[3] = syscall.NewCallback(func(this, hr, obj uintptr) uintptr {
		wvMu.Lock()
		h := wvHandlers[this]
		wvMu.Unlock()
		if h != nil && h.fn != nil {
			h.fn(hr, obj)
		}
		return 0
	})
}

func wvNewHandler(fn func(hr, obj uintptr)) uintptr {
	wvOnce.Do(wvInitVtbl)
	h := &wvHandler{vtbl: &wvVtbl, fn: fn}
	p := uintptr(unsafe.Pointer(h))
	wvMu.Lock()
	wvHandlers[p] = h
	wvMu.Unlock()
	return p
}

// comCall calls method #idx on a COM object.
func comCall(obj uintptr, idx int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(idx)*unsafe.Sizeof(uintptr(0))))
	all := append([]uintptr{obj}, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

// webViewRuntimeDLL finds EmbeddedBrowserWebView.dll from the installed runtime.
func webViewRuntimeDLL() string {
	var roots []string
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
		if b := os.Getenv(env); b != "" {
			roots = append(roots, filepath.Join(b, "Microsoft", "EdgeWebView", "Application"))
		}
	}
	for _, root := range roots {
		ents, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		var vers []string
		for _, e := range ents {
			if e.IsDir() && len(e.Name()) > 0 && e.Name()[0] >= '0' && e.Name()[0] <= '9' {
				vers = append(vers, e.Name())
			}
		}
		sort.Slice(vers, func(i, j int) bool { return verLess(vers[j], vers[i]) })
		for _, v := range vers {
			p := filepath.Join(root, v, "EBWebView", "x64", "EmbeddedBrowserWebView.dll")
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return ""
}

func verLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		var x, y int
		for _, c := range pa[i] {
			x = x*10 + int(c-'0')
		}
		for _, c := range pb[i] {
			y = y*10 + int(c-'0')
		}
		if x != y {
			return x < y
		}
	}
	return len(pa) < len(pb)
}

func wvResize() {
	if wvState.controller == 0 || wvState.hwnd == 0 {
		return
	}
	var r wvRect
	pwGetClientRect.Call(wvState.hwnd, uintptr(unsafe.Pointer(&r)))
	comCall(wvState.controller, 6, uintptr(unsafe.Pointer(&r))) // put_Bounds
}

// nativeWindow opens url in an app window of its own. It returns once the page
// is created (or failed); done is closed when the user closes the window.
func nativeWindow(title, dataFolder, url string, w, h int) (<-chan struct{}, error) {
	dll := webViewRuntimeDLL()
	if dll == "" {
		return nil, errors.New("WebView2 runtime not found")
	}
	ready := make(chan error, 1)
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer close(done)
		if err := wvRun(dll, title, dataFolder, url, w, h, ready); err != nil {
			select {
			case ready <- err:
			default:
			}
		}
	}()
	select {
	case err := <-ready:
		if err != nil {
			return nil, err
		}
		return done, nil
	case <-time.After(20 * time.Second):
		return nil, errors.New("WebView2 did not start in time")
	}
}

func wvRun(dll, title, dataFolder, url string, w, h int, ready chan error) error {
	pwSetDpiAwareCtx.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2 (-4)
	pwCoInitializeEx.Call(0, 2)        // COINIT_APARTMENTTHREADED

	mod := syscall.NewLazyDLL(dll)
	create := mod.NewProc("CreateWebViewEnvironmentWithOptionsInternal")
	if err := create.Find(); err != nil {
		return err
	}

	inst, _, _ := pwGetModuleHandle.Call(0)
	cls, _ := syscall.UTF16PtrFromString("LegendAppWindow")
	icon, _, _ := pwLoadIcon.Call(inst, 1)
	cursor, _, _ := pwLoadCursor.Call(0, 32512)
	brush, _, _ := pwCreateSolidBrush.Call(0x000B0A0A) // near-black, matches the page
	wc := wvWndClassEx{
		WndProc: syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
			switch msg {
			case 0x0005: // WM_SIZE
				wvResize()
				if wvState.controller != 0 {
					comCall(wvState.controller, 4, boolArg(wp != 1)) // hide while minimised
				}
				return 0
			case 0x0003: // WM_MOVE
				if wvState.controller != 0 {
					comCall(wvState.controller, 23) // NotifyParentWindowPositionChanged
				}
			case 0x0002: // WM_DESTROY
				if wvState.controller != 0 {
					comCall(wvState.controller, 24) // Close
					wvState.controller = 0
				}
				pwPostQuitMessage.Call(0)
				return 0
			}
			r, _, _ := pwDefWindowProc.Call(hwnd, msg, wp, lp)
			return r
		}),
		Instance: inst, Icon: icon, IconSm: icon, Cursor: cursor, Background: brush, ClassName: cls,
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pwRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))

	// Size in physical pixels, fitted to the work area and centred.
	dpi, _, _ := pwGetDpiForSystem.Call()
	if dpi == 0 {
		dpi = 96
	}
	pw, ph := w*int(dpi)/96, h*int(dpi)/96
	var work wvRect
	pwSystemParamsInfo.Call(0x0030, 0, uintptr(unsafe.Pointer(&work)), 0) // SPI_GETWORKAREA
	aw, ah := int(work.Right-work.Left), int(work.Bottom-work.Top)
	if aw > 0 && ah > 0 {
		pw, ph = min(pw, aw-40), min(ph, ah-40)
	}
	x, y := int(work.Left)+(aw-pw)/2, int(work.Top)+(ah-ph)/2

	t, _ := syscall.UTF16PtrFromString(title)
	hwnd, _, _ := pwCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(t)),
		0x00CF0000, // WS_OVERLAPPEDWINDOW
		uintptr(x), uintptr(y), uintptr(pw), uintptr(ph), 0, 0, inst, 0)
	if hwnd == 0 {
		return errors.New("could not create window")
	}
	wvState.hwnd = hwnd
	dark := int32(1)
	pwDwmSetWindowAttr.Call(hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4) // dark title bar
	caption := uint32(0x000B0A0A)
	pwDwmSetWindowAttr.Call(hwnd, 35, uintptr(unsafe.Pointer(&caption)), 4) // caption colour (Win11)

	_ = os.MkdirAll(dataFolder, 0o755)
	udf, _ := syscall.UTF16PtrFromString(dataFolder)
	urlW, _ := syscall.UTF16PtrFromString(url)

	var controllerHandler uintptr
	controllerHandler = wvNewHandler(func(hr, controller uintptr) {
		if hr != 0 || controller == 0 {
			ready <- errors.New("WebView2 controller failed")
			pwPostQuitMessage.Call(0)
			return
		}
		comCall(controller, 1) // AddRef
		wvState.controller = controller
		wvResize()
		var wv uintptr
		comCall(controller, 25, uintptr(unsafe.Pointer(&wv))) // get_CoreWebView2
		if wv == 0 {
			ready <- errors.New("WebView2 view failed")
			pwPostQuitMessage.Call(0)
			return
		}
		var settings uintptr
		comCall(wv, 3, uintptr(unsafe.Pointer(&settings))) // get_Settings
		if settings != 0 {
			comCall(settings, 10, 0) // put_IsStatusBarEnabled(false)
			comCall(settings, 12, 0) // put_AreDevToolsEnabled(false)
			comCall(settings, 14, 0) // put_AreDefaultContextMenusEnabled(false)
			comCall(settings, 18, 0) // put_IsZoomControlEnabled(false)
		}
		pwShowWindow.Call(hwnd, 5)
		pwUpdateWindow.Call(hwnd)
		comCall(controller, 4, 1) // put_IsVisible(true): it starts hidden when the window was hidden
		wvResize()
		comCall(wv, 5, uintptr(unsafe.Pointer(urlW))) // Navigate
		pwSetForeground.Call(hwnd)
		ready <- nil
	})
	envHandler := wvNewHandler(func(hr, env uintptr) {
		if hr != 0 || env == 0 {
			ready <- errors.New("WebView2 environment failed")
			pwPostQuitMessage.Call(0)
			return
		}
		comCall(env, 1)                                // AddRef
		comCall(env, 3, hwnd, controllerHandler)       // CreateCoreWebView2Controller
	})

	r, _, _ := create.Call(1, 0, uintptr(unsafe.Pointer(udf)), 0, envHandler)
	if r != 0 {
		return errors.New("WebView2 could not start")
	}

	var m wvMsg
	for {
		r, _, _ := pwGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pwTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pwDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
	return nil
}

func boolArg(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}
