//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32  = syscall.NewLazyDLL("user32.dll")
	shell32 = syscall.NewLazyDLL("shell32.dll")

	pMessageBoxW           = user32.NewProc("MessageBoxW")
	pSystemParametersInfoW = user32.NewProc("SystemParametersInfoW")
	pGetDpiForSystem       = user32.NewProc("GetDpiForSystem")
	pShellExecuteExW       = shell32.NewProc("ShellExecuteExW")
	pCreateMutexW          = kernel32.NewProc("CreateMutexW")
	pWaitForSingleObject   = kernel32.NewProc("WaitForSingleObject")
	pGetExitCodeProcess    = kernel32.NewProc("GetExitCodeProcess")
	pCloseHandle           = kernel32.NewProc("CloseHandle")
)

func isDemo() bool { return false }

func showMessage(title, text string) {
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString(title)
	pMessageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x40)
}

// acquireSingleInstance keeps a second copy from opening. The mutex handle is
// kept for the life of the process on purpose.
func acquireSingleInstance() bool {
	name, _ := syscall.UTF16PtrFromString(`Local\PCOptimizerWindow`)
	h, _, e := pCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return true
	}
	return !errnoIs(e, 183)
}

type browserCand struct{ key, name, path string }

func browserCandidates() []browserCand {
	pf, pf86, la := os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LocalAppData")
	return []browserCand{
		{"edge", "Microsoft Edge", pf86 + `\Microsoft\Edge\Application\msedge.exe`},
		{"edge", "Microsoft Edge", pf + `\Microsoft\Edge\Application\msedge.exe`},
		{"brave", "Brave", la + `\BraveSoftware\Brave-Browser\Application\brave.exe`},
		{"brave", "Brave", pf + `\BraveSoftware\Brave-Browser\Application\brave.exe`},
		{"brave", "Brave", pf86 + `\BraveSoftware\Brave-Browser\Application\brave.exe`},
		{"chrome", "Google Chrome", pf + `\Google\Chrome\Application\chrome.exe`},
		{"chrome", "Google Chrome", pf86 + `\Google\Chrome\Application\chrome.exe`},
		{"chrome", "Google Chrome", la + `\Google\Chrome\Application\chrome.exe`},
	}
}

// windowSize picks a window size that fits the screen: roomy enough for two
// columns of tweaks on a 1080p screen, smaller on small screens.
func windowSize() (int, int) {
	var r struct{ Left, Top, Right, Bottom int32 }
	const spiGetWorkArea = 0x0030
	w, h := 1480, 940
	if ret, _, _ := pSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&r)), 0); ret == 0 {
		return w, h
	}
	dpi := 96
	if pGetDpiForSystem.Find() == nil {
		if d, _, _ := pGetDpiForSystem.Call(); d >= 96 {
			dpi = int(d)
		}
	}
	// Browser window sizes are given in 96 DPI units.
	aw, ah := int(r.Right-r.Left)*96/dpi, int(r.Bottom-r.Top)*96/dpi
	w = max(min(w, aw-60), min(1000, aw))
	h = max(min(h, ah-40), min(660, ah))
	return w, h
}

// openAppWindow shows the interface in its own frameless browser window with a
// private profile, so it never touches your normal browser or its tabs.
func openAppWindow(url string) (int, string, <-chan struct{}, error) {
	base := os.Getenv("LocalAppData")
	if base == "" {
		base = os.TempDir()
	}
	// 1) Its own window, using the WebView2 that comes with Windows.
	ww0, wh0 := 1280, 820
	if done, err := nativeWindow("Legend Optimizer", filepath.Join(base, "PC-Optimizer", "webview"), url, ww0, wh0); err == nil {
		return 0, "Legend Optimizer window", done, nil
	}
	for _, b := range browserCandidates() {
		if b.path == "" {
			continue
		}
		if _, err := os.Stat(b.path); err != nil {
			continue
		}
		profile := filepath.Join(base, "PC-Optimizer", "window-"+b.key)
		ww, wh := windowSize()
		_ = os.MkdirAll(profile, 0o755)
		cmd := exec.Command(b.path, "--app="+url, "--user-data-dir="+profile, fmt.Sprintf("--window-size=%d,%d", ww, wh),
			"--no-first-run", "--no-default-browser-check", "--disable-sync", "--disable-background-networking", "--disable-background-mode")
		if err := cmd.Start(); err != nil {
			continue
		}
		gone := make(chan struct{})
		go func() { _ = cmd.Wait(); close(gone) }()
		return cmd.Process.Pid, b.name, gone, nil
	}
	// 3) Last resort: the default browser.
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start(); err == nil {
		return 0, "your browser", nil, nil
	}
	return 0, "", nil, errors.New("no window could be opened")
}

type shellExecuteInfo struct {
	Size       uint32
	Mask       uint32
	Hwnd       uintptr
	Verb       *uint16
	File       *uint16
	Parameters *uint16
	Directory  *uint16
	Show       int32
	InstApp    uintptr
	IDList     uintptr
	Class      *uint16
	KeyClass   uintptr
	HotKey     uint32
	Icon       uintptr
	Process    uintptr
}

// launchWorker starts this program again with administrator rights. Windows
// shows its permission prompt; declining it returns errDeclined.
func launchWorker(args []string) (*workerHandle, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = syscall.EscapeArg(a)
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	par, _ := syscall.UTF16PtrFromString(strings.Join(q, " "))
	dir, _ := syscall.UTF16PtrFromString(filepath.Dir(exe))
	sei := shellExecuteInfo{Mask: 0x40 | 0x400, Verb: verb, File: file, Parameters: par, Directory: dir, Show: 0}
	sei.Size = uint32(unsafe.Sizeof(sei))
	r, _, e := pShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	if r == 0 {
		if errnoIs(e, 1223) {
			return nil, errDeclined
		}
		return nil, e
	}
	done := make(chan uint32, 1)
	h := sei.Process
	if h == 0 {
		go func() { time.Sleep(15 * time.Minute); done <- 0 }()
		return &workerHandle{done: done}, nil
	}
	go func() {
		pWaitForSingleObject.Call(h, 0xFFFFFFFF)
		var code uint32
		pGetExitCodeProcess.Call(h, uintptr(unsafe.Pointer(&code)))
		pCloseHandle.Call(h)
		done <- code
	}()
	return &workerHandle{done: done}, nil
}

func startDetached(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func shellOpen(uri string) error {
	return startDetached("rundll32.exe", "url.dll,FileProtocolHandler", uri)
}

// openTarget opens one of a fixed list of Windows settings pages and tools.
func openTarget(id string) error {
	settings := map[string]string{
		"search": "ms-settings:search-moredetails", "startupapps": "ms-settings:startupapps", "apps": "ms-settings:appsfeatures",
		"gamemode": "ms-settings:gaming-gamemode", "hags": "ms-settings:display-advancedgraphics", "taskbar": "ms-settings:taskbar",
		"windowsupdate": "ms-settings:windowsupdate", "updatehistory": "ms-settings:windowsupdate-history", "storage": "ms-settings:storagesense",
		"coreisolation": "windowsdefender://coreisolation", "security": "windowsdefender:", "about": "ms-settings:about",
		"site:dawn": "https://dawn.gg",
		"site:repo": "https://github.com/legendn121/LegendOptimizer", "site:releases": "https://github.com/legendn121/LegendOptimizer/releases",
		"site:privacy": "https://github.com/legendn121/LegendOptimizer/blob/main/PRIVACY.md", "site:terms": "https://github.com/legendn121/LegendOptimizer/blob/main/TERMS.md",
		"mail": "mailto:LegendN121121@gmail.com",
	}
	if uri, ok := settings[id]; ok {
		return shellOpen(uri)
	}
	switch id {
	case "power":
		return startDetached("control.exe", "powercfg.cpl")
	case "faststartup":
		return startDetached("control.exe", "/name", "Microsoft.PowerOptions", "/page", "pageGlobalSettings")
	case "perf":
		return startDetached("SystemPropertiesPerformance.exe")
	case "control":
		return startDetached("control.exe")
	case "ncpa":
		return startDetached("control.exe", "ncpa.cpl")
	case "sound":
		return startDetached("control.exe", "mmsys.cpl")
	case "devmgmt", "services", "taskschd", "eventvwr":
		return startDetached("mmc.exe", id+".msc")
	case "resmon":
		return startDetached("resmon.exe")
	case "msinfo":
		return startDetached("msinfo32.exe")
	case "cleanmgr":
		return startDetached("cleanmgr.exe")
	case "taskmgr":
		return startDetached("taskmgr.exe")
	case "logs":
		return startDetached("explorer.exe", sysx.DataDir())
	}
	return errors.New("unknown settings page")
}

func restartPC(start bool) error {
	if start {
		_, err := runCmd(15*time.Second, "shutdown.exe", "/r", "/t", "20", "/c", "Legend Optimizer: restarting to finish applying changes")
		return err
	}
	_, err := runCmd(15*time.Second, "shutdown.exe", "/a")
	return err
}
