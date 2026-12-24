//go:build windows

package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	gmKernel32 = syscall.NewLazyDLL("kernel32.dll")
	gmUser32   = syscall.NewLazyDLL("user32.dll")
	gmShell32  = syscall.NewLazyDLL("shell32.dll")

	gmSnapshot      = gmKernel32.NewProc("CreateToolhelp32Snapshot")
	gmProcFirst     = gmKernel32.NewProc("Process32FirstW")
	gmProcNext      = gmKernel32.NewProc("Process32NextW")
	gmTerminate     = gmKernel32.NewProc("TerminateProcess")
	gmOpenProcess   = gmKernel32.NewProc("OpenProcess")
	gmQueryFullName = gmKernel32.NewProc("QueryFullProcessImageNameW")
	gmEnumWindows   = gmUser32.NewProc("EnumWindows")
	gmWindowText    = gmUser32.NewProc("GetWindowTextW")
	gmWindowPID     = gmUser32.NewProc("GetWindowThreadProcessId")
	gmIsVisible     = gmUser32.NewProc("IsWindowVisible")
	gmGetWindow     = gmUser32.NewProc("GetWindow")
	gmPostMessage   = gmUser32.NewProc("PostMessageW")
	gmForeground    = gmUser32.NewProc("GetForegroundWindow")
	gmNotifyState   = gmShell32.NewProc("SHQueryUserNotificationState")
)

type gmEntry struct {
	Size            uint32
	Usage           uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	Threads         uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [260]uint16
}

type winGameSys struct{}

// topWindows lists visible windows that have no owner, with their process.
// Windows allows only so many callbacks per program, so one is made once and
// reused; the lock keeps two callers from sharing the scratch map.
var (
	gmEnumMu  sync.Mutex
	gmEnumCB  uintptr
	gmEnumOut map[uint32][]uintptr
)

func topWindows() map[uint32][]uintptr {
	gmEnumMu.Lock()
	defer gmEnumMu.Unlock()
	if gmEnumCB == 0 {
		gmEnumCB = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
			if v, _, _ := gmIsVisible.Call(hwnd); v == 0 {
				return 1
			}
			if owner, _, _ := gmGetWindow.Call(hwnd, 4); owner != 0 { // GW_OWNER: dialogs and pop-ups
				return 1
			}
			var pid uint32
			gmWindowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
			gmEnumOut[pid] = append(gmEnumOut[pid], hwnd)
			return 1
		})
	}
	gmEnumOut = map[uint32][]uintptr{}
	gmEnumCall(gmEnumCB)
	out := gmEnumOut
	gmEnumOut = nil
	return out
}

func gmEnumCall(cb uintptr) { gmEnumWindows.Call(cb, 0) }

func windowTitle(hwnd uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := gmWindowText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 256)
	return syscall.UTF16ToString(buf[:n])
}

func (winGameSys) Procs() []gmProc {
	h, _, _ := gmSnapshot.Call(2, 0) // TH32CS_SNAPPROCESS
	if h == uintptr(syscall.InvalidHandle) || h == 0 {
		return nil
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	wins := topWindows()
	var out []gmProc
	var e gmEntry
	e.Size = uint32(unsafe.Sizeof(e))
	for r, _, _ := gmProcFirst.Call(h, uintptr(unsafe.Pointer(&e))); r != 0; r, _, _ = gmProcNext.Call(h, uintptr(unsafe.Pointer(&e))) {
		p := gmProc{PID: int(e.ProcessID), Name: strings.ToLower(syscall.UTF16ToString(e.ExeFile[:]))}
		for _, w := range wins[e.ProcessID] {
			if t := windowTitle(w); t != "" {
				p.Title = t
				break
			}
		}
		out = append(out, p)
	}
	return out
}

// FullscreenPID asks Windows whether a full-screen program is in front, the
// same check Windows uses to hold back notifications during games.
func (winGameSys) FullscreenPID() int {
	var state uint32
	if r, _, _ := gmNotifyState.Call(uintptr(unsafe.Pointer(&state))); r != 0 {
		return 0
	}
	if state != 2 && state != 3 { // QUNS_BUSY, QUNS_RUNNING_D3D_FULL_SCREEN
		return 0
	}
	hwnd, _, _ := gmForeground.Call()
	if hwnd == 0 {
		return 0
	}
	var pid uint32
	gmWindowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return int(pid)
}

// CloseWindows posts WM_CLOSE to a program's main windows, like clicking X.
func (winGameSys) CloseWindows(pid int) int {
	n := 0
	for _, w := range topWindows()[uint32(pid)] {
		if r, _, _ := gmPostMessage.Call(w, 0x0010, 0, 0); r != 0 {
			n++
		}
	}
	return n
}

// End stops a program the way Task Manager does. Only used after someone
// picked the program and pressed End.
func (winGameSys) End(pid int) bool {
	h, _, _ := gmOpenProcess.Call(1, 0, uintptr(pid)) // PROCESS_TERMINATE
	if h == 0 {
		return false
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	r, _, _ := gmTerminate.Call(h, 0)
	return r != 0
}

func (winGameSys) Path(pid int) string {
	h, _, _ := gmOpenProcess.Call(0x1000, 0, uintptr(pid)) // PROCESS_QUERY_LIMITED_INFORMATION
	if h == 0 {
		return ""
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if r, _, _ := gmQueryFullName.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:size])
}

func (winGameSys) Start(path string) error {
	cmd := exec.Command(path)
	cmd.Dir = filepath.Dir(path)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

func (winGameSys) Memory() (float64, float64) {
	total, avail, _ := sysx.Memory()
	return total, total - avail
}

func (winGameSys) PowerActive() (string, string) {
	list, active, err := sysx.PowerList()
	if err != nil {
		return "", ""
	}
	for _, p := range list {
		if strings.EqualFold(p.GUID, active) {
			return p.GUID, p.Name
		}
	}
	return active, ""
}

func (winGameSys) PowerSet(guid string) error { return sysx.PowerSetActive(guid) }

// PowerFast picks Ultimate Performance if this PC has it, then High
// performance. It never makes a new plan.
func (winGameSys) PowerFast() string { return fastPlan() }

func newGameSys() gmSys { return winGameSys{} }
