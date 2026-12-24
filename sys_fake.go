//go:build !windows

package main

// A stand-in for Windows, used only when the program is built on another OS
// to test the logic and the window. It keeps a small fake registry and a few
// fake system parts in memory, modelled on the PC this tool was made for.

import (
	"encoding/binary"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type fakeKey struct {
	path string
	vals map[string]fakeVal
}

type fakeVal struct {
	name string
	v    RegValue
}

type fakeSys struct {
	restoreAt string
	mu        sync.Mutex
	keys      map[string]*fakeKey
	tasks     map[string]bool
	power     []PowerScheme
	active    string
	hosts     string
	mm        map[string]bool
	cpuN      uint64
	idleT     uint64
	busyT     uint64
}

func newFake() *fakeSys {
	f := &fakeSys{keys: map[string]*fakeKey{}, mm: map[string]bool{"MemoryCompression": true, "PageCombining": false, "ApplicationPreLaunch": true, "ApplicationLaunchPrefetching": true}}
	f.seed()
	return f
}

func init() { sysx = newFake() }

func isDemo() bool { return true }

func kk(h Hive, path string) string { return h.String() + "|" + strings.ToLower(path) }

// ensure creates a key and, like the real registry, all of its parents.
func (f *fakeSys) ensure(h Hive, path string) *fakeKey {
	k := f.keys[kk(h, path)]
	if k == nil {
		k = &fakeKey{path: path, vals: map[string]fakeVal{}}
		f.keys[kk(h, path)] = k
		if i := strings.LastIndex(path, `\`); i > 0 {
			f.ensure(h, path[:i])
		}
	}
	return k
}

func (f *fakeSys) put(h Hive, path, name string, kind uint32, data []byte) {
	f.ensure(h, path).vals[strings.ToLower(name)] = fakeVal{name, RegValue{true, kind, append([]byte(nil), data...)}}
}

func (f *fakeSys) dw(h Hive, path, name string, v uint32) {
	f.put(h, path, name, regDWord, dwordBytes(v))
}
func (f *fakeSys) sz(h Hive, path, name, v string) { f.put(h, path, name, regSZ, utf16Bytes(v)) }

func (f *fakeSys) svc(name, display, image string, start, typ uint32, delayed bool) {
	p := svcKey + name
	f.dw(HKLM, p, "Start", start)
	f.dw(HKLM, p, "Type", typ)
	f.sz(HKLM, p, "ImagePath", image)
	f.sz(HKLM, p, "DisplayName", display)
	if delayed {
		f.dw(HKLM, p, "DelayedAutostart", 1)
	}
}

func (f *fakeSys) seed() {
	f.sz(HKLM, cvKey, "ProductName", "Windows 10 Pro")
	f.sz(HKLM, cvKey, "CurrentBuildNumber", "26300")
	f.sz(HKLM, cvKey, "DisplayVersion", "26H2")
	f.dw(HKLM, cvKey, "UBR", 10248)
	cpu := `HARDWARE\DESCRIPTION\System\CentralProcessor\`
	for i := 0; i < 12; i++ {
		f.sz(HKLM, cpu+fmt.Sprint(i), "ProcessorNameString", "Intel(R) Core(TM) i5-10400 CPU @ 2.90GHz")
		f.dw(HKLM, cpu+fmt.Sprint(i), "~MHz", 2904)
	}
	f.dw(HKLM, `SYSTEM\CurrentControlSet\Control\Session Manager\Power`, "HiberbootEnabled", 1)
	f.dw(HKLM, powerKey, "HibernateEnabled", 1)
	f.dw(HKLM, `SYSTEM\CurrentControlSet\Control\GraphicsDrivers`, "HwSchMode", 2)
	f.dw(HKLM, `SYSTEM\CurrentControlSet\Control`, "SvcHostSplitThresholdInKB", 33196848)
	f.dw(HKLM, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile`, "NetworkThrottlingIndex", 10)
	f.dw(HKLM, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile`, "SystemResponsiveness", 20)
	f.dw(HKLM, `SYSTEM\CurrentControlSet\Control\DeviceGuard`, "EnableVirtualizationBasedSecurity", 1)
	f.dw(HKLM, `SYSTEM\CurrentControlSet\Control\DeviceGuard\Scenarios\HypervisorEnforcedCodeIntegrity`, "Enabled", 1)
	f.dw(HKLM, `SOFTWARE\Microsoft\WindowsUpdate\UX\Settings`, "IsContinuousInnovationOptedIn", 1)
	f.put(HKLM, memMgmt, "PagingFiles", regMultiSZ, multiSZ(`?:\pagefile.sys`))
	f.sz(HKCU, `Control Panel\Accessibility\StickyKeys`, "Flags", "510")
	f.sz(HKCU, `Control Panel\Mouse`, "MouseSpeed", "1")
	f.dw(HKCU, `Software\Microsoft\GameBar`, "AutoGameModeEnabled", 1)
	// A few settings version 2 already applied on the real PC
	f.dw(HKCU, cdm, "ContentDeliveryAllowed", 0)
	f.dw(HKLM, polWin+`AppPrivacy`, "LetAppsRunInBackground", 2)

	cbs := `SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\Packages\`
	ft := uint64(time.Date(2026, 12, 10, 7, 12, 0, 0, time.UTC).UnixNano()/100) + 116444736000000000
	f.dw(HKLM, cbs+`Package_for_RollupFix~31bf3856ad364e35~amd64~~26300.10248.1.12`, "InstallTimeHigh", uint32(ft>>32))
	f.dw(HKLM, cbs+`Package_for_RollupFix~31bf3856ad364e35~amd64~~26300.10248.1.12`, "InstallTimeLow", uint32(ft))
	f.dw(HKLM, cbs+`Package_for_RollupFix~31bf3856ad364e35~amd64~~26300.10075.1.9`, "InstallTimeHigh", uint32(ft>>32))

	run := `Software\Microsoft\Windows\CurrentVersion\Run`
	f.sz(HKCU, run, "Discord", `"C:\Users\User\AppData\Local\Discord\Update.exe" --processStart Discord.exe`)
	f.sz(HKCU, run, "Lively Wallpaper", `"C:\Users\User\AppData\Local\Programs\Lively Wallpaper\Lively.exe"`)
	f.sz(HKCU, run, "Rainmeter", `"C:\Program Files\Rainmeter\Rainmeter.exe"`)
	f.sz(HKCU, run, "TranslucentTB", `"C:\Program Files\TranslucentTB\TranslucentTB.exe"`)
	f.sz(HKCU, run, "Steam", `"C:\Program Files (x86)\Steam\steam.exe" -silent`)
	f.sz(HKCU, run, "Proton VPN", `"C:\Program Files\Proton\VPN\ProtonVPN.Launcher.exe" --quiet`)
	f.sz(HKLM, `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "MSI Center", `"C:\Program Files (x86)\MSI\MSI Center\MSI Center.exe" -s`)
	f.sz(HKLM, `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "SecurityHealth", `%windir%\system32\SecurityHealthSystray.exe`)
	f.sz(HKLM, `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, "RtkAudUService", `"C:\Windows\System32\DriverStore\FileRepository\realtek\RtkAudUService64.exe" -background`)
	ap := approvedBase + `Run`
	en := []byte{2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	off := []byte{3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	for _, n := range []string{"Lively Wallpaper", "Rainmeter", "TranslucentTB"} {
		f.put(HKCU, ap, n, regBinary, en)
	}
	for _, n := range []string{"Discord", "Steam", "Proton VPN"} {
		f.put(HKCU, ap, n, regBinary, off)
	}
	f.put(HKLM, ap, "MSI Center", regBinary, en)

	svcHost := `%SystemRoot%\System32\svchost.exe -k netsvcs -p`
	f.svc("DiagTrack", "Connected User Experiences and Telemetry", svcHost, 2, 0x20, false)
	f.svc("dmwappushservice", "Device Management Wireless Application Protocol", svcHost, 3, 0x20, false)
	f.svc("MapsBroker", "Downloaded Maps Manager", svcHost, 3, 0x20, true)
	f.svc("TrkWks", "Distributed Link Tracking Client", svcHost, 3, 0x20, false)
	f.svc("PcaSvc", "Program Compatibility Assistant Service", svcHost, 3, 0x20, false)
	f.svc("SysMain", "SysMain", svcHost, 3, 0x20, false)
	f.svc("DoSvc", "Delivery Optimization", svcHost, 2, 0x20, true)
	f.svc("DusmSvc", "Data Usage", svcHost, 2, 0x20, false)
	f.svc("CscService", "Offline Files", svcHost, 3, 0x20, false)
	f.svc("Spooler", "Print Spooler", `%SystemRoot%\System32\spoolsv.exe`, 2, 0x10, false)
	f.svc("WSAIFabricSvc", "WSAIFabricSvc", svcHost, 2, 0x20, true)
	f.svc("Ndu", "Windows Network Data Usage Monitoring Driver", `system32\drivers\Ndu.sys`, 2, 0x1, false)
	f.svc("WSearch", "Windows Search", `%SystemRoot%\system32\SearchIndexer.exe /Embedding`, 2, 0x10, true)
	f.svc("ProtonVPN Service", "Proton VPN Service", `"C:\Program Files\Proton\VPN\ProtonVPNService.exe"`, 2, 0x10, false)
	f.svc("WindscribeService", "Windscribe Service", `"C:\Program Files\Windscribe\WindscribeService.exe"`, 2, 0x10, false)
	f.svc("MSI_Central_Service", "MSI Central Service", `"C:\Program Files (x86)\MSI\MSI Center\MSI Central Service.exe"`, 2, 0x10, false)
	f.svc("Steam Client Service", "Steam Client Service", `"C:\Program Files (x86)\Common Files\Steam\steamservice.exe" /RunAsService`, 3, 0x10, false)
	f.svc("brave", "Brave Update Service (brave)", `"C:\Program Files (x86)\BraveSoftware\Update\BraveUpdate.exe" /svc`, 2, 0x10, true)
	f.svc("NVDisplay.ContainerLocalSystem", "NVIDIA Display Container LS", `"C:\Windows\System32\DriverStore\FileRepository\nv_dispi\Display.NvContainer\NVDisplay.Container.exe" -s NVDisplay.ContainerLocalSystem`, 2, 0x10, false)
	f.svc("RtkAudioUniversalService", "Realtek Audio Universal Service", `"C:\Windows\System32\DriverStore\FileRepository\realtek\RtkAudUService64.exe"`, 2, 0x10, false)
	f.svc("Acpi", "Microsoft ACPI Driver", `System32\drivers\ACPI.sys`, 0, 0x1, false)

	// Network cards: one real Ethernet port and the Windscribe tunnel
	f.sz(HKLM, netClassKey+`\0001`, "NetCfgInstanceId", "{6B2F5D10-1111-4A2B-9C3D-0123456789AB}")
	f.sz(HKLM, netClassKey+`\0001`, "DriverDesc", "Intel(R) Ethernet Connection (14) I219-V")
	f.dw(HKLM, netClassKey+`\0001`, "Characteristics", 0x84)
	f.sz(HKLM, netConnKey+`{6B2F5D10-1111-4A2B-9C3D-0123456789AB}\Connection`, "Name", "Ethernet")
	f.sz(HKLM, tcpipIf+`{6B2F5D10-1111-4A2B-9C3D-0123456789AB}`, "NameServer", "")
	f.sz(HKLM, netClassKey+`\0007`, "NetCfgInstanceId", "{9C1E0001-2222-4B3C-8D4E-ABCDEF012345}")
	f.sz(HKLM, netClassKey+`\0007`, "DriverDesc", "Windscribe VPN")
	f.dw(HKLM, netClassKey+`\0007`, "Characteristics", 0x1)
	f.sz(HKLM, netConnKey+`{9C1E0001-2222-4B3C-8D4E-ABCDEF012345}\Connection`, "Name", "Windscribe")

	f.ensure(HKLM, `SYSTEM\CurrentControlSet\Control\Print\Printers\Microsoft Print to PDF`)
	f.ensure(HKLM, `SYSTEM\CurrentControlSet\Control\Print\Printers\OneNote (Desktop)`)

	f.tasks = map[string]bool{}
	for _, t := range []string{appExp + `Microsoft Compatibility Appraiser`, appExp + `ProgramDataUpdater`, appExp + `MareBackup`, appExp + `PcaPatchDbTask`,
		`\Microsoft\Windows\Autochk\Proxy`, ceipPath + `Consolidator`, ceipPath + `UsbCeip`, `\Microsoft\Windows\Feedback\Siuf\DmClient`,
		`\Microsoft\Windows\Feedback\Siuf\DmClientOnScenarioDownload`, `\Microsoft\Windows\DiskDiagnostic\Microsoft-Windows-DiskDiagnosticDataCollector`,
		`\Microsoft\Windows\Device Information\Device`, `\Microsoft\Windows\Windows Error Reporting\QueueReporting`,
		`\Microsoft\Windows\Maps\MapsToastTask`, `\Microsoft\Windows\Maps\MapsUpdateTask`, `\Microsoft\Windows\Shell\FamilySafetyMonitor`} {
		f.tasks[strings.ToLower(t)] = true
	}
	f.power = []PowerScheme{{balancedGUID, "Balanced"}, {"8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c", "High performance"},
		{"a1841308-3541-4fab-bc81-f71556f20b4a", "Power saver"}, {"6b8f3e1a-2c4d-4e5f-9a0b-1c2d3e4f5a6b", "Ultimate Performance"}}
	f.active = "6b8f3e1a-2c4d-4e5f-9a0b-1c2d3e4f5a6b"
	f.hosts = "# Copyright (c) 1993-2009 Microsoft Corp.\r\n#\r\n# This is a sample HOSTS file used by Microsoft TCP/IP for Windows.\r\n#\r\n# localhost name resolution is handled within DNS itself.\r\n#\t127.0.0.1       localhost\r\n#\t::1             localhost\r\n"
}

func (f *fakeSys) IsAdmin() bool                     { return true }
func (f *fakeSys) Memory() (float64, float64, error) { return 16209, 10054, nil }
func (f *fakeSys) UptimeSeconds() uint64             { return 5*3600 + 34*60 }

func (f *fakeSys) RegGet(h Hive, path, name string) RegValue {
	f.mu.Lock()
	defer f.mu.Unlock()
	if k := f.keys[kk(h, path)]; k != nil {
		if v, ok := k.vals[strings.ToLower(name)]; ok {
			return RegValue{true, v.v.Kind, append([]byte(nil), v.v.Data...)}
		}
	}
	return RegValue{}
}

func (f *fakeSys) RegSet(h Hive, path, name string, kind uint32, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.Contains(strings.ToLower(name), "failme") {
		return fmt.Errorf("Access is denied.")
	}
	f.put(h, path, name, kind, data)
	return nil
}

func (f *fakeSys) RegDelete(h Hive, path, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if k := f.keys[kk(h, path)]; k != nil {
		delete(k.vals, strings.ToLower(name))
	}
	return nil
}

func (f *fakeSys) RegDeleteKeyIfEmpty(h Hive, path string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := f.keys[kk(h, path)]
	if k == nil || len(k.vals) > 0 {
		return false
	}
	prefix := kk(h, path) + `\`
	for key := range f.keys {
		if strings.HasPrefix(key, prefix) {
			return false
		}
	}
	delete(f.keys, kk(h, path))
	return true
}

func (f *fakeSys) RegKeyExists(h Hive, path string) bool { return f.keyExists(h, path) }

// keyExists is for tests.
func (f *fakeSys) keyExists(h Hive, path string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.keys[kk(h, path)]
	return ok
}

func (f *fakeSys) RegSubKeys(h Hive, path string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	prefix := strings.ToLower(path) + `\`
	seen := map[string]bool{}
	var out []string
	for key, k := range f.keys {
		if !strings.HasPrefix(key, h.String()+"|") {
			continue
		}
		lp := strings.ToLower(k.path)
		if strings.HasPrefix(lp, prefix) {
			seg := k.path[len(prefix):]
			if i := strings.Index(seg, `\`); i >= 0 {
				seg = seg[:i]
			}
			if !seen[strings.ToLower(seg)] {
				seen[strings.ToLower(seg)] = true
				out = append(out, seg)
			}
		}
	}
	sort.Strings(out)
	return out
}

func (f *fakeSys) RegNames(h Hive, path string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	if k := f.keys[kk(h, path)]; k != nil {
		for _, v := range k.vals {
			out = append(out, v.name)
		}
	}
	sort.Strings(out)
	return out
}

type fp struct {
	name  string
	n     int
	mb    float64
	svc   string
	child bool // belongs to this tool's own window
}

func (f *fakeSys) Snapshot() (*RawSnapshot, error) {
	list := []fp{
		{"System", 1, 0.2, "", false}, {"Registry", 1, 52, "", false}, {"Memory Compression", 1, 609, "", false},
		{"Secure System", 1, 63, "", false},
		{"svchost", 1, 18, "DiagTrack", false}, {"svchost", 47, 167, "", false}, {"dwm", 1, 52, "", false}, {"explorer", 1, 97, "", false},
		{"SearchHost", 1, 118, "", false}, {"SearchIndexer", 1, 26, "WSearch", false}, {"StartMenuExperienceHost", 1, 58, "", false},
		{"ShellExperienceHost", 1, 38, "", false}, {"TextInputHost", 1, 22, "", false},
		{"RuntimeBroker", 9, 52, "", false},
		{"MsMpEng", 1, 212, "", false}, {"SecurityHealthService", 1, 9, "", false}, {"csrss", 2, 12, "", false},
		{"lsass", 1, 22, "", false}, {"fontdrvhost", 2, 8, "", false}, {"sihost", 1, 19, "", false},
		{"taskhostw", 2, 21, "", false}, {"audiodg", 1, 24, "", false}, {"spoolsv", 1, 9, "Spooler", false},
		{"msedgewebview2", 6, 15, "", false}, {"nvcontainer", 6, 222, "", false}, {"NVDisplay.Container", 2, 41, "", false},
		{"Discord", 6, 301, "", false}, {"Lively", 4, 206, "", false}, {"Rainmeter", 1, 48, "", false},
		{"brave", 8, 236, "", false}, {"chrome", 10, 1037, "", false}, {"TranslucentTB", 1, 9, "", false},
		{"MSI Center", 2, 32, "", false}, {"MSI Central Service", 3, 41, "MSI_Central_Service", false},
		{"ProtonVPN.Client", 1, 15, "", false}, {"ProtonVPNService", 1, 8, "ProtonVPN Service", false},
		{"WindscribeService", 1, 6, "WindscribeService", false}, {"RtkAudUService64", 1, 7, "", false},
		{"PC-Optimizer", 1, 24, "", true}, {"brave", 7, 186, "", true},
	}
	snap := &RawSnapshot{Source: "demo"}
	pid := 1000
	self := os.Getpid()
	for _, p := range list {
		for i := 0; i < p.n; i++ {
			pid++
			name := p.name
			if i > 0 {
				name = fmt.Sprintf("%s#%d", p.name, i)
			}
			rp := RawProc{PID: pid, PPID: 4, Name: name, PrivBytes: uint64(p.mb / float64(p.n) * 1048576)}
			if p.name == "PC-Optimizer" {
				rp.PID = self
				pid--
			} else if p.child {
				rp.PPID = self
			}
			snap.Procs = append(snap.Procs, rp)
			if p.svc != "" && i == 0 {
				snap.Svcs = append(snap.Svcs, RawSvc{Name: p.svc, Display: p.svc, State: "Running", PID: rp.PID})
			}
		}
	}
	snap.Disks = []RawDisk{{"Samsung SSD 980 1TB", 4, 17, 1000 << 30}}
	return snap, nil
}

func (f *fakeSys) SvcSetStart(name string, start uint32, delayed bool) error {
	p := svcKey + name
	f.mu.Lock()
	defer f.mu.Unlock()
	if k := f.keys[kk(HKLM, p)]; k == nil {
		return fmt.Errorf("The specified service does not exist")
	}
	f.put(HKLM, p, "Start", regDWord, dwordBytes(start))
	if start == 2 && delayed {
		f.put(HKLM, p, "DelayedAutostart", regDWord, dwordBytes(1))
	} else if k := f.keys[kk(HKLM, p)]; k != nil {
		delete(k.vals, "delayedautostart")
	}
	return nil
}

func (f *fakeSys) SvcStop(name string) error { return nil }

func (f *fakeSys) PowerPlan() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.power {
		if s.GUID == f.active {
			return s.Name
		}
	}
	return ""
}

func (f *fakeSys) RestorePoint(enable bool) (string, error) {
	f.mu.Lock()
	kept := f.restoreAt
	if kept == "" {
		f.restoreAt = time.Now().UTC().Format(time.RFC3339)
	}
	f.mu.Unlock()
	if kept == "" {
		time.Sleep(900 * time.Millisecond)
	}
	return kept, nil
}

func (f *fakeSys) ListDir(dir string) []string {
	if strings.HasSuffix(dir, `Programs\Startup`) && strings.Contains(dir, "AppData") {
		return []string{"desktop.ini", "ShareX.lnk"}
	}
	return nil
}

func (f *fakeSys) DataDir() string {
	if d := os.Getenv("PCOPT_DATA"); d != "" {
		return d
	}
	return "/tmp/pcopt-data"
}

func (f *fakeSys) Getenv(k string) string {
	switch k {
	case "APPDATA":
		return `C:\Users\User\AppData\Roaming`
	case "ProgramData":
		return `C:\ProgramData`
	case "ProgramFiles(x86)":
		return `C:\Program Files (x86)`
	}
	return os.Getenv(k)
}

// ---- Version 3 parts

func (f *fakeSys) TaskQuery(path string) (bool, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	en, ok := f.tasks[strings.ToLower(path)]
	return ok, en, nil
}

func (f *fakeSys) TaskSetEnabled(path string, enabled bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.tasks[strings.ToLower(path)]; !ok {
		return fmt.Errorf("ERROR: The system cannot find the file specified.")
	}
	f.tasks[strings.ToLower(path)] = enabled
	return nil
}

func (f *fakeSys) PowerList() ([]PowerScheme, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]PowerScheme(nil), f.power...), f.active, nil
}

func (f *fakeSys) PowerSetActive(guid string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.power {
		if s.GUID == guid {
			f.active = guid
			return nil
		}
	}
	return fmt.Errorf("Invalid Parameters -- try \"/?\" for help")
}

func (f *fakeSys) PowerDuplicate(src string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	g := fmt.Sprintf("0000%04x-0000-4000-8000-%012x", len(f.power), time.Now().UnixNano()&0xFFFFFFFFFFFF)
	f.power = append(f.power, PowerScheme{g, "Ultimate Performance"})
	return g, nil
}

func (f *fakeSys) SetHibernate(on bool) error {
	v := uint32(0)
	if on {
		v = 1
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.put(HKLM, powerKey, "HibernateEnabled", regDWord, dwordBytes(v))
	return nil
}

func (f *fakeSys) MMAgentGet() (map[string]bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := map[string]bool{}
	for k, v := range f.mm {
		m[k] = v
	}
	return m, nil
}

func (f *fakeSys) MMAgentSet(feature string, on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mm[feature] = on
	return nil
}

func (f *fakeSys) HostsRead() (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hosts, nil
}

func (f *fakeSys) HostsWrite(s string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hosts = s
	return nil
}

func (f *fakeSys) FlushDNS() error { return nil }

func (f *fakeSys) SetDNS(guid string, v4, v6 []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.put(HKLM, tcpipIf+guid, "NameServer", regSZ, utf16Bytes(strings.Join(v4, ",")))
	f.put(HKLM, tcpip6If+guid, "NameServer", regSZ, utf16Bytes(strings.Join(v6, ",")))
	return nil
}

func (f *fakeSys) CPUTimes() (uint64, uint64, uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cpuN++
	busy := uint64(9 + (f.cpuN*7)%13)
	f.idleT += (100 - busy) * 1000
	f.busyT += busy * 1000
	// kernel time includes idle time, as on Windows
	return f.idleT, f.idleT + f.busyT/2, f.busyT - f.busyT/2, nil
}

func (f *fakeSys) Perf() (PerfInfo, error) {
	mb := uint64(1048576)
	return PerfInfo{CommitTotal: 9100 * mb, CommitLimit: 26000 * mb, PhysTotal: 16209 * mb, PhysAvail: 10054 * mb,
		SystemCache: 3900 * mb, KernelPaged: 610 * mb, KernelNonpaged: 410 * mb, Handles: 98000, Processes: 159, Threads: 2210}, nil
}

func (f *fakeSys) SMBIOS() ([]byte, error) { return fakeSMBIOS(), nil }

// fakeSMBIOS builds a small SMBIOS table with two 8 GB DDR4 sticks.
func fakeSMBIOS() []byte {
	var t []byte
	stick := func(slot, maker, part string) {
		f := make([]byte, 0x28)
		f[0], f[1] = 17, 0x28
		binary.LittleEndian.PutUint16(f[0x0C:], 8192)
		f[0x10] = 1
		f[0x12] = 0x1A
		binary.LittleEndian.PutUint16(f[0x15:], 3600)
		f[0x17], f[0x1A] = 2, 3
		binary.LittleEndian.PutUint16(f[0x20:], 3200)
		t = append(t, f...)
		t = append(t, []byte(slot+"\x00"+maker+"\x00"+part+"\x00\x00")...)
	}
	stick("DIMMA2", "Kingston", "KF436C17BBK2/16")
	stick("DIMMB2", "Kingston", "KF436C17BBK2/16")
	t = append(t, 127, 4, 0, 0, 0, 0)
	head := make([]byte, 8)
	head[1], head[2] = 3, 4
	binary.LittleEndian.PutUint32(head[4:], uint32(len(t)))
	return append(head, t...)
}

func (f *fakeSys) NvidiaSMI() (string, error) {
	f.mu.Lock()
	n := f.cpuN
	f.mu.Unlock()
	return fmt.Sprintf("NVIDIA GeForce RTX 2060, %d, %d, 1184, 6144, %.2f, 170.00, %d, %d\r\n", 44+n%5, 3+n%9, 18.5+float64(n%4), 30+n%4, 300+n%40), nil
}

func (f *fakeSys) DiskHealth() []DiskHealth {
	return []DiskHealth{{Index: 0, Name: "Samsung SSD 980 1TB", Kind: "NVMe SSD", SizeGB: 1000.2, TempC: 41, WarnC: 82, Health: "OK"}}
}

func (f *fakeSys) Volumes() []Volume {
	return []Volume{{"C:", "Windows", 999.6, 214.3}}
}

func (f *fakeSys) Battery() bool { return false }

func (f *fakeSys) UpdateHistory() ([]byte, error) {
	time.Sleep(400 * time.Millisecond)
	return []byte(`[{"t":"2026-12 Security Update (KB5135566) (26300.10248)","d":"2026-12-10T07:12:00.0000000Z","r":2},` +
		`{"t":"2026-12 .NET Framework Security Update (KB5137299)","d":"2026-12-10T07:05:00.0000000Z","r":2},` +
		`{"t":"Security Intelligence Update for Microsoft Defender Antivirus - KB2267602 (Version 1.441.210.0)","d":"2026-12-10T06:40:00.0000000Z","r":2},` +
		`{"t":"2026-11 Preview Update (KB5132057) (26300.10075)","d":"2026-11-27T10:00:00.0000000Z","r":2},` +
		`{"t":"2026-11 Security Update (KB5132061) (26300.9974)","d":"2026-11-12T09:00:00.0000000Z","r":2}]`), nil
}

func (f *fakeSys) RunTool(id string) error {
	switch id {
	case "sfc", "dism", "trim", "flushdns":
		return nil
	}
	return fmt.Errorf("unknown tool")
}
