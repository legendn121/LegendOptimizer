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

const noWindow = 0x08000000 // CREATE_NO_WINDOW

var (
	user32      = syscall.NewLazyDLL("user32.dll")
	pMessageBox = user32.NewProc("MessageBoxW")
)

func uninstallKey() string {
	return `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\` + cfg.Key
}

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

func hidden(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: noWindow}
	return c
}

func messageBox(title, text string, flags uintptr) int {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	r, _, _ := pMessageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), flags)
	return int(r)
}

func showMessage(title, text string) { messageBox(title, text, 0x40) }

func openWindow(title, url string) (<-chan struct{}, error) {
	base := os.TempDir()
	return nativeWindow(title, filepath.Join(base, "LegendSetup-"+cfg.Key), url, 760, 600)
}

// installedDir is where an earlier install of this app lives, if any.
func installedDir() string {
	out, err := hidden("reg", "query", uninstallKey(), "/v", "InstallLocation").Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		if i := strings.Index(line, "REG_SZ"); i >= 0 && strings.Contains(line, "InstallLocation") {
			return strings.TrimSpace(line[i+len("REG_SZ"):])
		}
	}
	return ""
}

func regSet(key, name, typ, value string) error {
	return hidden("reg", "add", key, "/v", name, "/t", typ, "/d", value, "/f").Run()
}

// closeRunning stops the app (and older builds of it) so its file can be replaced.
func closeRunning() {
	for _, n := range append([]string{cfg.Exe}, cfg.OldExes...) {
		_ = hidden("taskkill", "/IM", n, "/F").Run()
	}
	time.Sleep(700 * time.Millisecond)
}

// shortcuts makes or removes the Start menu and desktop shortcuts.
func shortcuts(target, dir string, startMenu, desktop bool) error {
	script := `$ws = New-Object -ComObject WScript.Shell
function mk($p) { $s = $ws.CreateShortcut($p); $s.TargetPath = $env:LS_TARGET; $s.WorkingDirectory = $env:LS_DIR; $s.IconLocation = $env:LS_TARGET + ',0'; $s.Description = $env:LS_NAME; $s.Save() }
$sm = Join-Path ([Environment]::GetFolderPath('Programs')) ($env:LS_NAME + '.lnk')
$dk = Join-Path ([Environment]::GetFolderPath('Desktop')) ($env:LS_NAME + '.lnk')
if ($env:LS_SM -eq '1') { mk $sm } elseif (Test-Path -LiteralPath $sm) { Remove-Item -LiteralPath $sm }
if ($env:LS_DK -eq '1') { mk $dk } elseif (Test-Path -LiteralPath $dk) { Remove-Item -LiteralPath $dk }`
	c := hidden("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	b := func(v bool) string {
		if v {
			return "1"
		}
		return "0"
	}
	c.Env = append(os.Environ(), "LS_TARGET="+target, "LS_DIR="+dir, "LS_NAME="+cfg.Name, "LS_SM="+b(startMenu), "LS_DK="+b(desktop))
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("shortcuts: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func writeAtomic(path string, data []byte) error {
	tmp := path + ".new"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return err
	}
	_ = os.Remove(path)
	return os.Rename(tmp, path)
}

func install(o Options, demo bool) error {
	exe, err := payloadExe()
	if err != nil {
		return errors.New("this setup file is damaged, download it again")
	}
	prog.set("Closing " + cfg.Name + " if it's open")
	closeRunning()

	prog.set("Copying files")
	if err := os.MkdirAll(o.Dir, 0o755); err != nil {
		return fmt.Errorf("could not make the folder: %v", err)
	}
	target := filepath.Join(o.Dir, cfg.Exe)
	if err := writeAtomic(target, exe); err != nil {
		return fmt.Errorf("could not copy %s: %v", cfg.Exe, err)
	}
	if self, err := os.Executable(); err == nil {
		if b, err := os.ReadFile(self); err == nil {
			_ = writeAtomic(filepath.Join(o.Dir, "Uninstall.exe"), b)
		}
	}

	prog.set("Adding shortcuts")
	if err := shortcuts(target, o.Dir, o.StartMenu, o.Desktop); err != nil {
		return err
	}

	prog.set("Adding it to Apps in Windows Settings")
	k := uninstallKey()
	un := `"` + filepath.Join(o.Dir, "Uninstall.exe") + `" --uninstall`
	for _, v := range [][3]string{
		{"DisplayName", "REG_SZ", cfg.Name}, {"DisplayVersion", "REG_SZ", cfg.Version}, {"Publisher", "REG_SZ", "Legend"},
		{"DisplayIcon", "REG_SZ", target + ",0"}, {"InstallLocation", "REG_SZ", o.Dir}, {"UninstallString", "REG_SZ", un},
		{"QuietUninstallString", "REG_SZ", un}, {"NoModify", "REG_DWORD", "1"}, {"NoRepair", "REG_DWORD", "1"},
		{"EstimatedSize", "REG_DWORD", fmt.Sprint(len(exe) / 1024)},
	} {
		if err := regSet(k, v[0], v[1], v[2]); err != nil {
			return fmt.Errorf("could not register the app: %v", err)
		}
	}
	if cfg.Presence {
		if o.Startup {
			_ = regSet(runKey, cfg.Key, "REG_SZ", `"`+target+`" --startup`)
		} else {
			_ = hidden("reg", "delete", runKey, "/v", cfg.Key, "/f").Run()
		}
		if err := writeFirstRun(o, !presenceHasProfiles()); err != nil {
			return fmt.Errorf("could not save your profile choice: %v", err)
		}
	} else if err := saveOptimizerLang(o.Lang); err != nil {
		return fmt.Errorf("could not save the language: %v", err)
	}
	prog.set("Done")
	return nil
}

func launchApp(dir string) {
	if dir == "" {
		dir = installedDir()
	}
	c := exec.Command(filepath.Join(dir, cfg.Exe))
	c.Dir = dir
	_ = c.Start()
}

// quickInstall is used when the setup window can't open: defaults, after a yes.
func quickInstall() {
	dir := firstNonEmpty(installedDir(), defaultDir())
	if messageBox(cfg.Name+" Setup", "Install "+cfg.Name+" "+cfg.Version+" to\n"+dir+"?\n\nA Start menu and desktop shortcut will be added.", 0x4|0x20) != 6 {
		return
	}
	o := Options{Dir: dir, Desktop: true, StartMenu: true, Profiles: "ready", Launchers: true}
	if err := install(o, false); err != nil {
		showMessage(cfg.Name+" Setup", "Setup did not finish: "+err.Error())
		return
	}
	launchApp(dir)
}

func runUninstall() {
	title := "Uninstall " + cfg.Name
	if messageBox(title, "Remove "+cfg.Name+" from this PC?", 0x4|0x20) != 6 {
		return
	}
	wipe := false
	if cfg.Presence {
		wipe = messageBox(title, "Also delete your profiles and settings?\n\nChoose No to keep them in case you install it again.", 0x4|0x20|0x100) == 6
	}
	dir := installedDir()
	if dir == "" {
		if self, err := os.Executable(); err == nil {
			dir = filepath.Dir(self)
		}
	}
	closeRunning()
	_ = shortcuts(filepath.Join(dir, cfg.Exe), dir, false, false)
	_ = hidden("reg", "delete", uninstallKey(), "/f").Run()
	if cfg.Presence {
		_ = hidden("reg", "delete", runKey, "/v", cfg.Key, "/f").Run()
	}
	_ = os.Remove(filepath.Join(dir, cfg.Exe))
	if wipe {
		if base, err := os.UserConfigDir(); err == nil {
			_ = os.RemoveAll(filepath.Join(base, "DiscordStatusApp"))
		}
		if la := os.Getenv("LocalAppData"); la != "" {
			_ = os.RemoveAll(filepath.Join(la, "DiscordStatusApp"))
		}
	}
	msg := cfg.Name + " was removed."
	if !cfg.Presence {
		msg += " Your undo history is kept, so you can still put back changes by installing it again."
	}
	showMessage(title, msg)
	// This file is still running, so a short-lived helper removes the folder after it exits.
	if dir != "" && strings.EqualFold(filepath.Base(dir), cfg.Name) {
		_ = hidden("cmd", "/c", "ping 127.0.0.1 -n 3 >nul & rmdir /s /q \""+dir+"\"").Start()
	} else if dir != "" {
		_ = hidden("cmd", "/c", "ping 127.0.0.1 -n 3 >nul & del /q \""+filepath.Join(dir, "Uninstall.exe")+"\"").Start()
	}
}
