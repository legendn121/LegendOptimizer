//go:build windows

package main

// A small notification-area (tray) icon with a right-click menu and
// pop-up notifications, written against the Win32 API directly so the app
// needs no extra libraries. Shared by Legend Optimizer and Legend Presence.

import (
	"os"
	"os/exec"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	tUser32   = syscall.NewLazyDLL("user32.dll")
	tShell32  = syscall.NewLazyDLL("shell32.dll")
	tKernel32 = syscall.NewLazyDLL("kernel32.dll")

	ptShellNotifyIcon  = tShell32.NewProc("Shell_NotifyIconW")
	ptRegisterClassEx  = tUser32.NewProc("RegisterClassExW")
	ptCreateWindowEx   = tUser32.NewProc("CreateWindowExW")
	ptDefWindowProc    = tUser32.NewProc("DefWindowProcW")
	ptGetMessage       = tUser32.NewProc("GetMessageW")
	ptTranslateMessage = tUser32.NewProc("TranslateMessage")
	ptDispatchMessage  = tUser32.NewProc("DispatchMessageW")
	ptPostMessage      = tUser32.NewProc("PostMessageW")
	ptDestroyWindow    = tUser32.NewProc("DestroyWindow")
	ptPostQuitMessage  = tUser32.NewProc("PostQuitMessage")
	ptCreatePopupMenu  = tUser32.NewProc("CreatePopupMenu")
	ptAppendMenu       = tUser32.NewProc("AppendMenuW")
	ptTrackPopupMenu   = tUser32.NewProc("TrackPopupMenu")
	ptDestroyMenu      = tUser32.NewProc("DestroyMenu")
	ptGetCursorPos     = tUser32.NewProc("GetCursorPos")
	ptSetForeground    = tUser32.NewProc("SetForegroundWindow")
	ptLoadImage        = tUser32.NewProc("LoadImageW")
	ptGetSystemMetrics = tUser32.NewProc("GetSystemMetrics")
	ptRegisterWinMsg   = tUser32.NewProc("RegisterWindowMessageW")
	ptFindWindow       = tUser32.NewProc("FindWindowW")
	ptShowWindow       = tUser32.NewProc("ShowWindow")
	ptIsIconic         = tUser32.NewProc("IsIconic")
	ptGetModuleHandle  = tKernel32.NewProc("GetModuleHandleW")
)

const (
	trayCallback = 0x8001 // WM_APP + 1: messages from the icon
	trayQuit     = 0x8002 // WM_APP + 2: remove the icon and stop
)

type notifyIconData struct {
	Size             uint32
	Wnd              uintptr
	ID               uint32
	Flags            uint32
	CallbackMessage  uint32
	Icon             uintptr
	Tip              [128]uint16
	State            uint32
	StateMask        uint32
	Info             [256]uint16
	TimeoutOrVersion uint32
	InfoTitle        [64]uint16
	InfoFlags        uint32
	GUIDItem         [16]byte
	BalloonIcon      uintptr
}

type trayWndClass struct {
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

type trayMsg struct {
	Wnd     uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

// TrayItem is one line of the right-click menu. ID 0 with Sep makes a line.
type TrayItem struct {
	ID       int
	Text     string
	Checked  bool
	Disabled bool
	Sep      bool
}

// Tray is a running tray icon. All methods are safe on a nil *Tray.
type Tray struct {
	Menu    func() []TrayItem // builds the menu each time it opens
	OnPick  func(id int)      // a menu line was clicked
	OnClick func()            // the icon was clicked

	mu       sync.Mutex
	hwnd     uintptr
	icon     uintptr
	tip      string
	created  uint32 // "TaskbarCreated": Explorer restarted, so add the icon again
	closed   bool
	callback uintptr
}

func copyUTF16(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	if len(u) > len(dst) {
		u = append(u[:len(dst)-1], 0)
	}
	copy(dst, u)
}

func (t *Tray) data(flags uint32) notifyIconData {
	d := notifyIconData{Wnd: t.hwnd, ID: 1, Flags: flags, CallbackMessage: trayCallback, Icon: t.icon}
	d.Size = uint32(unsafe.Sizeof(d))
	copyUTF16(d.Tip[:], t.tip)
	return d
}

func (t *Tray) add() {
	d := t.data(0x1 | 0x2 | 0x4)                           // NIF_MESSAGE | NIF_ICON | NIF_TIP
	ptShellNotifyIcon.Call(0, uintptr(unsafe.Pointer(&d))) // NIM_ADD
}

// StartTray shows an icon in the notification area. tip is the text shown
// when the mouse rests on it. It returns nil if the icon could not be made.
func StartTray(class, tip string, t *Tray) *Tray {
	t.tip = tip
	ready := make(chan bool, 1)
	go func() {
		runtime.LockOSThread()
		if !t.create(class) {
			ready <- false
			return
		}
		ready <- true
		var m trayMsg
		for {
			r, _, _ := ptGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			ptTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			ptDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	if !<-ready {
		return nil
	}
	return t
}

func (t *Tray) create(class string) bool {
	inst, _, _ := ptGetModuleHandle.Call(0)
	cls, _ := syscall.UTF16PtrFromString(class)
	tc, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	c, _, _ := ptRegisterWinMsg.Call(uintptr(unsafe.Pointer(tc)))
	t.created = uint32(c)
	t.callback = syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
		switch {
		case msg == trayCallback:
			switch lp & 0xffff {
			case 0x0202: // WM_LBUTTONUP
				if t.OnClick != nil {
					go t.OnClick()
				}
			case 0x0205, 0x007B: // WM_RBUTTONUP, WM_CONTEXTMENU
				t.showMenu(hwnd)
			}
			return 0
		case msg == trayQuit:
			d := t.data(0)
			ptShellNotifyIcon.Call(2, uintptr(unsafe.Pointer(&d))) // NIM_DELETE
			ptDestroyWindow.Call(hwnd)
			return 0
		case msg == 0x0002: // WM_DESTROY
			ptPostQuitMessage.Call(0)
			return 0
		case t.created != 0 && uint32(msg) == t.created:
			t.mu.Lock()
			if !t.closed {
				t.add()
			}
			t.mu.Unlock()
			return 0
		}
		r, _, _ := ptDefWindowProc.Call(hwnd, msg, wp, lp)
		return r
	})
	wc := trayWndClass{WndProc: t.callback, Instance: inst, ClassName: cls}
	wc.Size = uint32(unsafe.Sizeof(wc))
	ptRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, _ := ptCreateWindowEx.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(cls)), 0, 0, 0, 0, 0, 0, 0, inst, 0)
	if hwnd == 0 {
		return false
	}
	cx, _, _ := ptGetSystemMetrics.Call(49)               // SM_CXSMICON
	cy, _, _ := ptGetSystemMetrics.Call(50)               // SM_CYSMICON
	icon, _, _ := ptLoadImage.Call(inst, 1, 1, cx, cy, 0) // the app's own icon, resource 1
	if icon == 0 {
		icon, _, _ = ptLoadImage.Call(0, 32512, 1, 0, 0, 0x8000) // IDI_APPLICATION, LR_SHARED
	}
	t.mu.Lock()
	t.hwnd, t.icon = hwnd, icon
	t.add()
	t.mu.Unlock()
	return true
}

func (t *Tray) showMenu(hwnd uintptr) {
	if t.Menu == nil {
		return
	}
	items := t.Menu()
	m, _, _ := ptCreatePopupMenu.Call()
	if m == 0 {
		return
	}
	defer ptDestroyMenu.Call(m)
	for _, it := range items {
		if it.Sep {
			ptAppendMenu.Call(m, 0x800, 0, 0) // MF_SEPARATOR
			continue
		}
		flags := uintptr(0) // MF_STRING
		if it.Checked {
			flags |= 0x8 // MF_CHECKED
		}
		if it.Disabled {
			flags |= 0x1 | 0x2 // MF_GRAYED | MF_DISABLED
		}
		txt, _ := syscall.UTF16PtrFromString(it.Text)
		ptAppendMenu.Call(m, flags, uintptr(it.ID), uintptr(unsafe.Pointer(txt)))
	}
	var pt struct{ X, Y int32 }
	ptGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	ptSetForeground.Call(hwnd)                                                                     // so the menu closes when you click elsewhere
	cmd, _, _ := ptTrackPopupMenu.Call(m, 0x0100|0x0002, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0) // TPM_RETURNCMD | TPM_RIGHTBUTTON
	ptPostMessage.Call(hwnd, 0, 0, 0)                                                              // WM_NULL
	if cmd != 0 && t.OnPick != nil {
		go t.OnPick(int(cmd))
	}
}

// SetTip changes the text shown when the mouse rests on the icon.
func (t *Tray) SetTip(tip string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || t.tip == tip {
		return
	}
	t.tip = tip
	d := t.data(0x4)                                       // NIF_TIP
	ptShellNotifyIcon.Call(1, uintptr(unsafe.Pointer(&d))) // NIM_MODIFY
}

// Notify shows a Windows notification from the icon.
func (t *Tray) Notify(title, text string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	d := t.data(0x10) // NIF_INFO
	copyUTF16(d.InfoTitle[:], title)
	copyUTF16(d.Info[:], text)
	d.InfoFlags = 0x1                                      // NIIF_INFO
	ptShellNotifyIcon.Call(1, uintptr(unsafe.Pointer(&d))) // NIM_MODIFY
}

// Close removes the icon. Call it before the app exits, or Windows leaves a
// dead icon behind until the mouse passes over it.
func (t *Tray) Close() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	d := t.data(0)
	ptShellNotifyIcon.Call(2, uintptr(unsafe.Pointer(&d))) // NIM_DELETE, right away
	hwnd := t.hwnd
	t.mu.Unlock()
	ptPostMessage.Call(hwnd, trayQuit, 0, 0)
}

// FocusOrOpen brings the app's window to the front, or starts the app again
// (which opens a window onto this copy) if no window is open.
func FocusOrOpen(title string) {
	cls, _ := syscall.UTF16PtrFromString("LegendAppWindow")
	ttl, _ := syscall.UTF16PtrFromString(title)
	if hwnd, _, _ := ptFindWindow.Call(uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(ttl))); hwnd != 0 {
		if ic, _, _ := ptIsIconic.Call(hwnd); ic != 0 {
			ptShowWindow.Call(hwnd, 9) // SW_RESTORE
		}
		ptSetForeground.Call(hwnd)
		return
	}
	if exe, err := os.Executable(); err == nil {
		_ = exec.Command(exe).Start()
	}
}
