//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	createNoWindow = 0x08000000
	errFileNotFnd  = 2
	errPathNotFnd  = 3
	errMoreData    = 234
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	pGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	pGetTickCount64       = kernel32.NewProc("GetTickCount64")
	pRegCreateKeyExW      = advapi32.NewProc("RegCreateKeyExW")
	pRegSetValueExW       = advapi32.NewProc("RegSetValueExW")
	pRegDeleteValueW      = advapi32.NewProc("RegDeleteValueW")
	pRegEnumKeyExW        = advapi32.NewProc("RegEnumKeyExW")
	pRegEnumValueW        = advapi32.NewProc("RegEnumValueW")
	pGetTokenInformation  = advapi32.NewProc("GetTokenInformation")
)

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

type winSys struct{}

func init() { sysx = winSys{} }

func errnoIs(err error, codes ...uintptr) bool {
	en, ok := err.(syscall.Errno)
	if !ok {
		return false
	}
	for _, c := range codes {
		if uintptr(en) == c {
			return true
		}
	}
	return false
}

func (winSys) IsAdmin() bool {
	h, err := syscall.GetCurrentProcess()
	if err != nil {
		return false
	}
	var tok syscall.Token
	if err := syscall.OpenProcessToken(h, syscall.TOKEN_QUERY, &tok); err != nil {
		return false
	}
	defer tok.Close()
	var elevated, ret uint32
	const tokenElevation = 20
	r, _, _ := pGetTokenInformation.Call(uintptr(tok), tokenElevation, uintptr(unsafe.Pointer(&elevated)), 4, uintptr(unsafe.Pointer(&ret)))
	return r != 0 && elevated != 0
}

func (winSys) Memory() (float64, float64, error) {
	var m memoryStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	r, _, e := pGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 {
		return 0, 0, e
	}
	return float64(m.TotalPhys) / 1048576.0, float64(m.AvailPhys) / 1048576.0, nil
}

func (winSys) UptimeSeconds() uint64 {
	r, _, _ := pGetTickCount64.Call()
	return uint64(r) / 1000
}

func rootKey(h Hive) syscall.Handle {
	if h == HKCU {
		return syscall.HKEY_CURRENT_USER
	}
	return syscall.HKEY_LOCAL_MACHINE
}

func openKey(h Hive, path string, access uint32) (syscall.Handle, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var k syscall.Handle
	if e := syscall.RegOpenKeyEx(rootKey(h), p, 0, access|syscall.KEY_WOW64_64KEY, &k); e != nil {
		return 0, e
	}
	return k, nil
}

func (winSys) RegGet(h Hive, path, name string) RegValue {
	k, err := openKey(h, path, syscall.KEY_QUERY_VALUE)
	if err != nil {
		return RegValue{}
	}
	defer syscall.RegCloseKey(k)
	np, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return RegValue{}
	}
	buf := make([]byte, 512)
	for try := 0; try < 4; try++ {
		var typ uint32
		n := uint32(len(buf))
		e := syscall.RegQueryValueEx(k, np, nil, &typ, &buf[0], &n)
		if e == nil {
			return RegValue{Exists: true, Kind: typ, Data: append([]byte(nil), buf[:n]...)}
		}
		if errnoIs(e, errMoreData) {
			buf = make([]byte, int(n)+64)
			continue
		}
		return RegValue{}
	}
	return RegValue{}
}

func (winSys) RegSet(h Hive, path, name string, kind uint32, data []byte) error {
	pp, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	np, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	var k syscall.Handle
	var disp uint32
	access := uintptr(syscall.KEY_SET_VALUE | syscall.KEY_QUERY_VALUE | syscall.KEY_WOW64_64KEY)
	r, _, _ := pRegCreateKeyExW.Call(uintptr(rootKey(h)), uintptr(unsafe.Pointer(pp)), 0, 0, 0, access, 0, uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&disp)))
	if r != 0 {
		return syscall.Errno(r)
	}
	defer syscall.RegCloseKey(k)
	var p *byte
	if len(data) > 0 {
		p = &data[0]
	}
	r, _, _ = pRegSetValueExW.Call(uintptr(k), uintptr(unsafe.Pointer(np)), 0, uintptr(kind), uintptr(unsafe.Pointer(p)), uintptr(len(data)))
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

func (winSys) RegDelete(h Hive, path, name string) error {
	k, err := openKey(h, path, syscall.KEY_SET_VALUE)
	if err != nil {
		if errnoIs(err, errFileNotFnd, errPathNotFnd) {
			return nil
		}
		return err
	}
	defer syscall.RegCloseKey(k)
	np, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	r, _, _ := pRegDeleteValueW.Call(uintptr(k), uintptr(unsafe.Pointer(np)))
	if r != 0 && r != errFileNotFnd {
		return syscall.Errno(r)
	}
	return nil
}

func (winSys) RegSubKeys(h Hive, path string) []string {
	k, err := openKey(h, path, syscall.KEY_ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer syscall.RegCloseKey(k)
	var out []string
	buf := make([]uint16, 1024)
	for i := uint32(0); ; i++ {
		n := uint32(len(buf))
		r, _, _ := pRegEnumKeyExW.Call(uintptr(k), uintptr(i), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), 0, 0, 0, 0)
		if r != 0 {
			break
		}
		out = append(out, syscall.UTF16ToString(buf[:n]))
	}
	return out
}

func (winSys) RegNames(h Hive, path string) []string {
	k, err := openKey(h, path, syscall.KEY_QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer syscall.RegCloseKey(k)
	var out []string
	buf := make([]uint16, 16384)
	for i := uint32(0); ; i++ {
		n := uint32(len(buf))
		r, _, _ := pRegEnumValueW.Call(uintptr(k), uintptr(i), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), 0, 0, 0, 0)
		if r != 0 {
			break
		}
		out = append(out, syscall.UTF16ToString(buf[:n]))
	}
	return out
}

var pGetSystemDirectoryW = kernel32.NewProc("GetSystemDirectoryW")

// sysTool gives the full path of a tool that comes with Windows, so a program
// with the same name somewhere else is never started in its place.
func sysTool(name string) string {
	var buf [260]uint16
	n, _, _ := pGetSystemDirectoryW.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n > 0 && int(n) < len(buf) {
		p := syscall.UTF16ToString(buf[:n]) + `\` + name
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return name[strings.LastIndex(name, `\`)+1:]
}

func runCmd(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, sysTool(name), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd.CombinedOutput()
}

// runPS runs a one-line PowerShell script (see ps_scripts.go).
func runPS(script string, timeout time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, sysTool(`WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		return stdout.Bytes(), fmt.Errorf("%v: %s", err, msg)
	}
	return stdout.Bytes(), nil
}

// psSnapshot is the slower way of reading the system, used only for the parts
// the direct readers could not provide.
func psSnapshot() (*RawSnapshot, error) {
	out, err := runPS(psSnapshotScript, 45*time.Second)
	if err != nil {
		return nil, err
	}
	out = bytes.TrimPrefix(bytes.TrimSpace(out), []byte{0xEF, 0xBB, 0xBF})
	var raw struct {
		P []struct {
			ID int    `json:"id"`
			PP int    `json:"pp"`
			N  string `json:"n"`
			WS uint64 `json:"ws"`
			WT uint64 `json:"wt"`
		} `json:"p"`
		S []struct {
			N   string `json:"n"`
			D   string `json:"d"`
			ST  string `json:"st"`
			PID int    `json:"pid"`
		} `json:"s"`
		D []struct {
			N string `json:"n"`
			M int    `json:"m"`
			B int    `json:"b"`
			S uint64 `json:"s"`
		} `json:"d"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("could not read the PowerShell answer: %v", err)
	}
	snap := &RawSnapshot{}
	var sumPriv uint64
	for _, p := range raw.P {
		sumPriv += p.WS
	}
	for _, p := range raw.P {
		b := p.WS
		if sumPriv == 0 { // private figure unavailable: fall back to the full working set
			b = p.WT
		}
		snap.Procs = append(snap.Procs, RawProc{PID: p.ID, PPID: p.PP, Name: p.N, PrivBytes: b})
	}
	for _, s := range raw.S {
		snap.Svcs = append(snap.Svcs, RawSvc{Name: s.N, Display: s.D, State: s.ST, PID: s.PID})
	}
	for _, d := range raw.D {
		snap.Disks = append(snap.Disks, RawDisk{Name: d.N, Media: d.M, Bus: d.B, SizeBytes: d.S})
	}
	return snap, nil
}

var (
	disksTried  bool
	disksCached []RawDisk
)

// Snapshot reads the process list, the services and the drives straight from
// Windows. Anything that does not check out is filled in from PowerShell.
func (winSys) Snapshot() (*RawSnapshot, error) {
	snap := &RawSnapshot{}
	var notes []string
	if p, err := nativeProcesses(); err != nil {
		notes = append(notes, "processes: "+err.Error())
	} else if !validProcs(p) {
		notes = append(notes, "processes: did not match this program's own entry")
	} else {
		snap.Procs = p
	}
	if s, err := nativeServices(); err != nil {
		notes = append(notes, "services: "+err.Error())
	} else if !validSvcs(s) {
		notes = append(notes, "services: list looked wrong")
	} else {
		snap.Svcs = s
	}
	if !disksTried {
		disksCached = nativeDisks()
		if len(disksCached) == 0 {
			notes = append(notes, "drives: not read directly")
		}
	}
	snap.Disks = disksCached
	needPS := snap.Procs == nil || snap.Svcs == nil || (len(snap.Disks) == 0 && !disksTried)
	disksTried = true
	snap.Source = "direct"
	if needPS {
		ps, err := psSnapshot()
		if err != nil {
			notes = append(notes, "PowerShell: "+err.Error())
		} else {
			if snap.Procs == nil {
				snap.Procs = ps.Procs
				snap.Source = "PowerShell"
			}
			if snap.Svcs == nil {
				snap.Svcs = ps.Svcs
			}
			if len(snap.Disks) == 0 {
				snap.Disks = ps.Disks
				disksCached = ps.Disks
			}
		}
	}
	snap.Note = strings.Join(notes, "; ")
	if snap.Procs == nil {
		return nil, errors.New(snap.Note)
	}
	return snap, nil
}

func validSvcName(n string) bool {
	if n == "" || len(n) > 256 {
		return false
	}
	for _, c := range n {
		if c < 32 || c == '"' || c == '\\' || c == '/' {
			return false
		}
	}
	return true
}

func (winSys) SvcSetStart(name string, start uint32, delayed bool) error {
	if !validSvcName(name) {
		return fmt.Errorf("unexpected service name")
	}
	mode := ""
	switch start {
	case 0:
		mode = "boot"
	case 1:
		mode = "system"
	case 2:
		mode = "auto"
		if delayed {
			mode = "delayed-auto"
		}
	case 3:
		mode = "demand"
	case 4:
		mode = "disabled"
	default:
		return fmt.Errorf("unknown start type %d", start)
	}
	out, err := runCmd(30*time.Second, "sc.exe", "config", name, "start=", mode)
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (winSys) SvcStop(name string) error {
	if !validSvcName(name) {
		return fmt.Errorf("unexpected service name")
	}
	out, err := runCmd(45*time.Second, "sc.exe", "stop", name)
	if err != nil {
		s := string(out)
		if strings.Contains(s, "1062") || strings.Contains(s, "1052") {
			return nil // not running, or cannot be stopped by request
		}
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(s))
	}
	return nil
}

func (winSys) PowerPlan() string {
	out, err := runCmd(10*time.Second, "powercfg.exe", "/getactivescheme")
	if err != nil {
		return ""
	}
	s := string(out)
	i, j := strings.LastIndex(s, "("), strings.LastIndex(s, ")")
	if i >= 0 && j > i {
		return strings.TrimSpace(s[i+1 : j])
	}
	return ""
}

func (winSys) RestorePoint(enable bool) (string, error) {
	out, err := runPS(restoreScript(enable), 300*time.Second)
	if err != nil {
		note := err.Error()
		if len(note) > 240 {
			note = note[:240]
		}
		if strings.Contains(strings.ToLower(note), "disabled") || strings.Contains(strings.ToLower(note), "turned off") {
			note = "System Protection is off for drive C:."
		}
		return note, err
	}
	return keptRestoreTime(string(out)), nil
}

func (winSys) ListDir(dir string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if !e.IsDir() {
			out = append(out, e.Name())
		}
	}
	return out
}

func (winSys) DataDir() string {
	base := os.Getenv("ProgramData")
	if base == "" {
		base = `C:\ProgramData`
	}
	return base + `\PC-Optimizer`
}

func (winSys) Getenv(k string) string { return os.Getenv(k) }
