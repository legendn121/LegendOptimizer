package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Facts are the read-only details about this PC shown on the Overview.
type Facts struct {
	Windows         string `json:"windows"`
	Build           int    `json:"build"`
	CPU             string `json:"cpu"`
	Uptime          string `json:"uptime"`
	UptimeSec       uint64 `json:"uptimeSec"`
	Disks           string `json:"disks"`
	AnySSD          bool   `json:"anySsd"`
	AnyHDD          bool   `json:"anyHdd"`
	FastStartup     bool   `json:"fastStartup"`
	MemoryIntegrity bool   `json:"memoryIntegrity"`
	GameMode        bool   `json:"gameMode"`
	HAGS            bool   `json:"hags"`
	PowerPlan       string `json:"powerPlan"`
	RAMKB           uint64 `json:"ramKb"`
	ProcCount       int    `json:"procCount"`

	Version        string   `json:"version"`
	Battery        bool     `json:"battery"`
	EdgeInstalled  bool     `json:"edgeInstalled"`
	Printers       []string `json:"printers"`
	SvcHostKB      uint32   `json:"svchostKb"`
	HVCILocked     bool     `json:"hvciLocked"`
	VBSConfigured  bool     `json:"vbsConfigured"`
	VBSRunning     bool     `json:"vbsRunning"`
	SecureSystemMB float64  `json:"secureSystemMb"`
	PagingFiles    string   `json:"pagingFiles"`
}

var virtualPrinterRe = regexp.MustCompile(`(?i)(print to pdf|xps document writer|onenote|^fax$|send to|pdf creator|pdf24|adobe pdf|snagit|microsoft print)`)

func realPrinters() []string {
	out := []string{}
	for _, p := range sysx.RegSubKeys(HKLM, `SYSTEM\CurrentControlSet\Control\Print\Printers`) {
		if !virtualPrinterRe.MatchString(p) {
			out = append(out, p)
		}
	}
	return out
}

func edgeInstalled() bool {
	for _, base := range []string{sysx.Getenv("ProgramFiles(x86)"), sysx.Getenv("ProgramFiles")} {
		if base == "" {
			continue
		}
		for _, n := range sysx.ListDir(base + `\Microsoft\Edge\Application`) {
			if strings.EqualFold(n, "msedge.exe") {
				return true
			}
		}
	}
	return false
}

const (
	cvKey = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
)

func regStr(h Hive, path, name string) string {
	s, _ := sysx.RegGet(h, path, name).Str()
	return strings.TrimSpace(s)
}

func readFacts(snap *RawSnapshot, totalMB float64) Facts {
	f := Facts{}
	f.RAMKB = uint64(totalMB * 1024)

	build, _ := strconv.Atoi(regStr(HKLM, cvKey, "CurrentBuildNumber"))
	f.Build = build
	name := regStr(HKLM, cvKey, "ProductName")
	if name == "" {
		name = "Windows"
	}
	if build >= 22000 {
		name = strings.Replace(name, "Windows 10", "Windows 11", 1)
	}
	if v := regStr(HKLM, cvKey, "DisplayVersion"); v != "" {
		name += " " + v
	}
	if build > 0 {
		ubr, _ := sysx.RegGet(HKLM, cvKey, "UBR").DWord()
		name += fmt.Sprintf(" (build %d.%d)", build, ubr)
	}
	f.Windows = name

	f.CPU = regStr(HKLM, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString")
	f.CPU = strings.Join(strings.Fields(f.CPU), " ")

	f.UptimeSec = sysx.UptimeSeconds()
	f.Uptime = fmtUptime(f.UptimeSec)

	ssd, hdd := 0, 0
	for _, d := range snap.Disks {
		if d.Bus == 17 || d.Media == 4 || d.Media == 5 {
			ssd++
		} else if d.Media == 3 {
			hdd++
		}
	}
	f.AnySSD, f.AnyHDD = ssd > 0, hdd > 0
	switch {
	case ssd == 0 && hdd == 0:
		f.Disks = "Drive type not detected"
	default:
		var parts []string
		if ssd > 0 {
			parts = append(parts, fmt.Sprintf("%d SSD", ssd))
		}
		if hdd > 0 {
			parts = append(parts, fmt.Sprintf("%d hard drive", hdd))
		}
		f.Disks = strings.Join(parts, ", ")
	}

	if v, ok := sysx.RegGet(HKLM, `SYSTEM\CurrentControlSet\Control\Session Manager\Power`, "HiberbootEnabled").DWord(); ok {
		f.FastStartup = v == 1
	}
	if v, ok := sysx.RegGet(HKLM, `SYSTEM\CurrentControlSet\Control\DeviceGuard\Scenarios\HypervisorEnforcedCodeIntegrity`, "Enabled").DWord(); ok {
		f.MemoryIntegrity = v == 1
	}
	f.GameMode = true
	if v, ok := sysx.RegGet(HKCU, `Software\Microsoft\GameBar`, "AutoGameModeEnabled").DWord(); ok {
		f.GameMode = v == 1
	}
	if v, ok := sysx.RegGet(HKLM, `SYSTEM\CurrentControlSet\Control\GraphicsDrivers`, "HwSchMode").DWord(); ok {
		f.HAGS = v == 2
	}
	f.PowerPlan = sysx.PowerPlan()
	f.ProcCount = len(snap.Procs)
	f.Version = versionName(build)
	f.Battery = sysx.Battery()
	f.EdgeInstalled = edgeInstalled()
	f.Printers = realPrinters()
	if v, ok := sysx.RegGet(HKLM, `SYSTEM\CurrentControlSet\Control`, "SvcHostSplitThresholdInKB").DWord(); ok {
		f.SvcHostKB = v
	}
	dg := `SYSTEM\CurrentControlSet\Control\DeviceGuard`
	if v, ok := sysx.RegGet(HKLM, dg+`\Scenarios\HypervisorEnforcedCodeIntegrity`, "Locked").DWord(); ok && v == 1 {
		f.HVCILocked = true
	}
	if v, ok := sysx.RegGet(HKLM, dg, "Locked").DWord(); ok && v == 1 {
		f.HVCILocked = true
	}
	if v, ok := sysx.RegGet(HKLM, dg, "EnableVirtualizationBasedSecurity").DWord(); ok && v == 1 {
		f.VBSConfigured = true
	}
	for _, p := range snap.Procs {
		if strings.EqualFold(instRe.ReplaceAllString(p.Name, ""), "Secure System") {
			f.VBSRunning = true
			f.SecureSystemMB += mbOf(p.PrivBytes)
		}
	}
	f.PagingFiles = pagingFiles()
	return f
}

func fmtUptime(sec uint64) string {
	d := sec / 86400
	h := (sec % 86400) / 3600
	m := (sec % 3600) / 60
	switch {
	case d > 0:
		return fmt.Sprintf("%d d %d h", d, h)
	case h > 0:
		return fmt.Sprintf("%d h %d min", h, m)
	}
	return fmt.Sprintf("%d min", m)
}
