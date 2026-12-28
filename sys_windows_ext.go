//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	pRegQueryInfoKeyW         = advapi32.NewProc("RegQueryInfoKeyW")
	pRegDeleteKeyExW          = advapi32.NewProc("RegDeleteKeyExW")
	pGetSystemTimes           = kernel32.NewProc("GetSystemTimes")
	pK32GetPerformanceInfo    = kernel32.NewProc("K32GetPerformanceInfo")
	pGetSystemFirmwareTable   = kernel32.NewProc("GetSystemFirmwareTable")
	pGetLogicalDrives         = kernel32.NewProc("GetLogicalDrives")
	pGetDriveTypeW            = kernel32.NewProc("GetDriveTypeW")
	pGetDiskFreeSpaceExW      = kernel32.NewProc("GetDiskFreeSpaceExW")
	pGetVolumeInformationW    = kernel32.NewProc("GetVolumeInformationW")
	pGetSystemPowerStatus     = kernel32.NewProc("GetSystemPowerStatus")
	ioctlStoragePredictFailed = uint32(0x002D1100)
)

func (winSys) RegKeyExists(h Hive, path string) bool {
	k, err := openKey(h, path, syscall.KEY_QUERY_VALUE)
	if err != nil {
		return false
	}
	syscall.RegCloseKey(k)
	return true
}

func (winSys) RegDeleteKeyIfEmpty(h Hive, path string) bool {
	k, err := openKey(h, path, syscall.KEY_QUERY_VALUE)
	if err != nil {
		return false
	}
	var subKeys, values uint32
	r, _, _ := pRegQueryInfoKeyW.Call(uintptr(k), 0, 0, 0, uintptr(unsafe.Pointer(&subKeys)), 0, 0,
		uintptr(unsafe.Pointer(&values)), 0, 0, 0, 0)
	syscall.RegCloseKey(k)
	if r != 0 || subKeys != 0 || values != 0 {
		return false
	}
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	r, _, _ = pRegDeleteKeyExW.Call(uintptr(rootKey(h)), uintptr(unsafe.Pointer(p)), uintptr(syscall.KEY_WOW64_64KEY), 0)
	return r == 0
}

// ---- Scheduled tasks (schtasks.exe reads and writes the real Task Scheduler)

func validTaskPath(p string) bool {
	return strings.HasPrefix(p, `\`) && !strings.ContainsAny(p, "\"\r\n") && len(p) < 400
}

func (winSys) TaskQuery(path string) (bool, bool, error) {
	if !validTaskPath(path) {
		return false, false, errors.New("bad task name")
	}
	out, err := runCmd(15*time.Second, "schtasks.exe", "/Query", "/TN", path, "/XML")
	if err != nil {
		return false, false, nil // not found on this PC (or not readable)
	}
	return true, taskEnabledFromXML(decodeConsole(out)), nil
}

func (winSys) TaskSetEnabled(path string, enabled bool) error {
	if !validTaskPath(path) {
		return errors.New("bad task name")
	}
	flag := "/DISABLE"
	if enabled {
		flag = "/ENABLE"
	}
	out, err := runCmd(20*time.Second, "schtasks.exe", "/Change", "/TN", path, flag)
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(decodeConsole(out)))
	}
	return nil
}

// ---- Power plans and hibernation

var guidRe = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)

func (winSys) PowerList() ([]PowerScheme, string, error) {
	out, err := runCmd(10*time.Second, "powercfg.exe", "/list")
	if err != nil {
		return nil, "", err
	}
	list, active := parsePowerList(decodeConsole(out))
	if len(list) == 0 {
		return nil, "", errors.New("no power plans were listed")
	}
	return list, active, nil
}

func (winSys) PowerSetActive(guid string) error {
	if !guidRe.MatchString(guid) || len(guid) != 36 {
		return errors.New("bad plan id")
	}
	out, err := runCmd(10*time.Second, "powercfg.exe", "/setactive", guid)
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(decodeConsole(out)))
	}
	return nil
}

func (winSys) PowerDuplicate(src string) (string, error) {
	if !guidRe.MatchString(src) || len(src) != 36 {
		return "", errors.New("bad plan id")
	}
	out, err := runCmd(15*time.Second, "powercfg.exe", "-duplicatescheme", src)
	if err != nil {
		return "", fmt.Errorf("%v: %s", err, strings.TrimSpace(decodeConsole(out)))
	}
	for _, g := range guidRe.FindAllString(decodeConsole(out), -1) {
		if !strings.EqualFold(g, src) {
			return strings.ToLower(g), nil
		}
	}
	return "", errors.New("powercfg did not report the new plan")
}

func (winSys) SetHibernate(on bool) error {
	arg := "off"
	if on {
		arg = "on"
	}
	out, err := runCmd(20*time.Second, "powercfg.exe", "/hibernate", arg)
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(decodeConsole(out)))
	}
	return nil
}

// ---- Memory manager agent (only through its PowerShell cmdlets)

var mmFeatures = map[string]bool{"MemoryCompression": true, "PageCombining": true, "ApplicationPreLaunch": true, "ApplicationLaunchPrefetching": true}

func (winSys) MMAgentGet() (map[string]bool, error) {
	out, err := runPS(psLine(`$ErrorActionPreference='Stop'`,
		`Get-MMAgent | Select-Object MemoryCompression,PageCombining,ApplicationPreLaunch,ApplicationLaunchPrefetching | ConvertTo-Json -Compress`), 30*time.Second)
	if err != nil {
		return nil, err
	}
	m := map[string]bool{}
	if err := json.Unmarshal(bytes.TrimSpace(bytes.TrimPrefix(out, []byte{0xEF, 0xBB, 0xBF})), &m); err != nil {
		return nil, fmt.Errorf("unexpected answer from Get-MMAgent")
	}
	return m, nil
}

func (winSys) MMAgentSet(feature string, on bool) error {
	if !mmFeatures[feature] {
		return errors.New("unknown memory setting")
	}
	verb := "Disable-MMAgent"
	if on {
		verb = "Enable-MMAgent"
	}
	_, err := runPS(psLine(`$ErrorActionPreference='Stop'`, verb+` -`+feature), 60*time.Second)
	return err
}

// ---- Hosts file and DNS

func hostsPath() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, `System32\drivers\etc\hosts`)
}

func (winSys) HostsRead() (string, error) {
	b, err := os.ReadFile(hostsPath())
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return decodeConsole(b), nil
}

func (winSys) HostsWrite(content string) error {
	return os.WriteFile(hostsPath(), []byte(content), 0o644)
}

func (winSys) FlushDNS() error {
	_, err := runCmd(15*time.Second, "ipconfig.exe", "/flushdns")
	return err
}

var ipRe = regexp.MustCompile(`^[0-9a-fA-F:.]+$`)

// netsh needs the adapter name in quotes exactly as written, so the command
// line is passed as is rather than re-quoted.
func netsh(args string) error {
	ctx := exec.Command(sysTool("netsh.exe"))
	ctx.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow, CmdLine: "netsh.exe " + args}
	var out bytes.Buffer
	ctx.Stdout, ctx.Stderr = &out, &out
	done := make(chan error, 1)
	if err := ctx.Start(); err != nil {
		return err
	}
	go func() { done <- ctx.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("%v: %s", err, strings.TrimSpace(decodeConsole(out.Bytes())))
		}
		return nil
	case <-time.After(20 * time.Second):
		_ = ctx.Process.Kill()
		return errors.New("netsh did not answer")
	}
}

func (winSys) SetDNS(guid string, v4, v6 []string) error {
	name := ""
	for _, a := range netAdapters() {
		if strings.EqualFold(a.GUID, guid) {
			name = a.Name
		}
	}
	if name == "" || strings.ContainsAny(name, "\"\r\n") {
		return errors.New("that network adapter is not here any more")
	}
	for _, ip := range append(append([]string{}, v4...), v6...) {
		if !ipRe.MatchString(ip) {
			return errors.New("bad server address")
		}
	}
	set := func(fam string, list []string) error {
		if len(list) == 0 {
			return netsh(fmt.Sprintf(`interface %s set dnsservers name="%s" source=dhcp`, fam, name))
		}
		if err := netsh(fmt.Sprintf(`interface %s set dnsservers name="%s" source=static address=%s register=primary validate=no`, fam, name, list[0])); err != nil {
			return err
		}
		for i, ip := range list[1:] {
			if err := netsh(fmt.Sprintf(`interface %s add dnsservers name="%s" address=%s index=%d validate=no`, fam, name, ip, i+2)); err != nil {
				return err
			}
		}
		return nil
	}
	if err := set("ipv4", v4); err != nil {
		return err
	}
	if err := set("ipv6", v6); err != nil {
		logf("IPv6 DNS on %s not changed: %v", name, err)
	}
	return nil
}

// ---- Health readings

func (winSys) CPUTimes() (uint64, uint64, uint64, error) {
	var idle, kern, user syscall.Filetime
	r, _, e := pGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kern)), uintptr(unsafe.Pointer(&user)))
	if r == 0 {
		return 0, 0, 0, e
	}
	ft := func(f syscall.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	return ft(idle), ft(kern), ft(user), nil
}

func (winSys) Perf() (PerfInfo, error) {
	buf := make([]byte, 104)
	binary.LittleEndian.PutUint32(buf, 104)
	r, _, e := pK32GetPerformanceInfo.Call(uintptr(unsafe.Pointer(&buf[0])), 104)
	if r == 0 {
		return PerfInfo{}, e
	}
	q := func(o int) uint64 { return binary.LittleEndian.Uint64(buf[o:]) }
	page := q(80)
	if page == 0 {
		page = 4096
	}
	return PerfInfo{
		CommitTotal: q(8) * page, CommitLimit: q(16) * page, PhysTotal: q(32) * page, PhysAvail: q(40) * page,
		SystemCache: q(48) * page, KernelPaged: q(64) * page, KernelNonpaged: q(72) * page,
		Handles: int(binary.LittleEndian.Uint32(buf[88:])), Processes: int(binary.LittleEndian.Uint32(buf[92:])),
		Threads: int(binary.LittleEndian.Uint32(buf[96:])),
	}, nil
}

func (winSys) SMBIOS() ([]byte, error) {
	const rsmb = 0x52534D42
	n, _, e := pGetSystemFirmwareTable.Call(rsmb, 0, 0, 0)
	if n == 0 {
		return nil, e
	}
	buf := make([]byte, n)
	got, _, e := pGetSystemFirmwareTable.Call(rsmb, 0, uintptr(unsafe.Pointer(&buf[0])), n)
	if got == 0 || got > n {
		return nil, e
	}
	return buf[:got], nil
}

func (winSys) NvidiaSMI() (string, error) {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	paths := []string{filepath.Join(root, `System32\nvidia-smi.exe`), filepath.Join(os.Getenv("ProgramFiles"), `NVIDIA Corporation\NVSMI\nvidia-smi.exe`)}
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		out, err := runCmd(5*time.Second, p, "--query-gpu=name,temperature.gpu,utilization.gpu,memory.used,memory.total,power.draw,power.limit,fan.speed,clocks.gr",
			"--format=csv,noheader,nounits")
		if err != nil {
			return "", err
		}
		return decodeConsole(out), nil
	}
	return "", errors.New("nvidia-smi not found")
}

func (winSys) DiskHealth() (out []DiskHealth) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()
	misses := 0
	for i := 0; i < 32 && misses < 4; i++ {
		p, _ := syscall.UTF16PtrFromString(fmt.Sprintf(`\\.\PhysicalDrive%d`, i))
		h, err := syscall.CreateFile(p, 0, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
		if err != nil {
			misses++
			continue
		}
		misses = 0
		func() {
			defer syscall.CloseHandle(h)
			desc := make([]byte, 1024)
			if !storageQuery(h, 0, desc) {
				return
			}
			bus := int(le32(desc, 28))
			if bus == 14 || bus == 15 {
				return
			}
			d := DiskHealth{Index: i, Name: strings.TrimSpace(cString(desc, le32(desc, 12)) + " " + cString(desc, le32(desc, 16))), TempC: -1, Health: "Unknown"}
			d.Kind = "Drive"
			seek := make([]byte, 16)
			if storageQuery(h, 7, seek) {
				if seek[8] != 0 {
					d.Kind = "Hard drive"
				} else {
					d.Kind = "SSD"
				}
			}
			if bus == 17 {
				d.Kind = "NVMe SSD"
			}
			var length [8]byte
			var n uint32
			if syscall.DeviceIoControl(h, ioctlDiskGetLengthInfo, nil, 0, &length[0], 8, &n, nil) == nil {
				d.SizeGB = float64(le64(length[:], 0)) / 1e9
			}
			temp := make([]byte, 512)
			if storageQuery(h, 52, temp) {
				if t := parseStorageTemp(temp); t.ok {
					d.TempC, d.WarnC = t.temp, t.warn
				}
			}
			pf := make([]byte, 516)
			if syscall.DeviceIoControl(h, ioctlStoragePredictFailed, nil, 0, &pf[0], uint32(len(pf)), &n, nil) == nil && n >= 4 {
				if le32(pf, 0) != 0 {
					d.Health = "Failure predicted"
				} else {
					d.Health = "OK"
				}
			}
			out = append(out, d)
		}()
	}
	return out
}

func (winSys) Volumes() []Volume {
	var out []Volume
	mask, _, _ := pGetLogicalDrives.Call()
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		rp, _ := syscall.UTF16PtrFromString(root)
		if t, _, _ := pGetDriveTypeW.Call(uintptr(unsafe.Pointer(rp))); t != 3 {
			continue // fixed drives only
		}
		var free, total, totalFree uint64
		r, _, _ := pGetDiskFreeSpaceExW.Call(uintptr(unsafe.Pointer(rp)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&totalFree)))
		if r == 0 || total == 0 {
			continue
		}
		label := make([]uint16, 261)
		pGetVolumeInformationW.Call(uintptr(unsafe.Pointer(rp)), uintptr(unsafe.Pointer(&label[0])), 261, 0, 0, 0, 0, 0)
		out = append(out, Volume{Letter: root[:2], Label: syscall.UTF16ToString(label), TotalGB: float64(total) / 1e9, FreeGB: float64(free) / 1e9})
	}
	return out
}

func (winSys) Battery() bool {
	var st [12]byte
	r, _, _ := pGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&st[0])))
	if r == 0 {
		return false
	}
	flag := st[1]
	return flag != 128 && flag != 255
}

func (winSys) UpdateHistory() ([]byte, error) {
	return runPS(psUpdateHistory, 60*time.Second)
}

// RunTool opens a Windows repair tool in its own window, with administrator
// rights where it needs them, so the person can watch it work.
func (winSys) RunTool(id string) error {
	switch id {
	case "sfc":
		return elevatedConsole("sfc /scannow")
	case "dism":
		return elevatedConsole("DISM /Online /Cleanup-Image /RestoreHealth")
	case "trim":
		return elevatedConsole("defrag /C /L /U")
	case "flushdns":
		_, err := runCmd(15*time.Second, "ipconfig.exe", "/flushdns")
		return err
	}
	return errors.New("unknown tool")
}

func elevatedConsole(command string) error {
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString("cmd.exe")
	par, _ := syscall.UTF16PtrFromString(`/k title Legend Optimizer && echo Running: ` + command + ` && echo. && ` + command)
	sei := shellExecuteInfo{Mask: 0x400, Verb: verb, File: file, Parameters: par, Show: 1}
	sei.Size = uint32(unsafe.Sizeof(sei))
	r, _, e := pShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	if r == 0 {
		if errnoIs(e, 1223) {
			return errDeclined
		}
		return e
	}
	if sei.Process != 0 {
		pCloseHandle.Call(sei.Process)
	}
	return nil
}
