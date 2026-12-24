package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// What this app knows about Windows releases. The app never goes online, so
// this table is what I found when this version was built.
const knowledgeDate = "December 10, 2026"

type knownUpdate struct {
	KB, Date, Title string
	UBR             int
}

var latestKnown = map[int]knownUpdate{
	26100: {"KB5135566", "December 8, 2026", "2026-12 Security Update", 10248},
	26200: {"KB5135566", "December 8, 2026", "2026-12 Security Update", 10248},
	26300: {"KB5135566", "December 8, 2026", "2026-12 Security Update", 10248},
	28000: {"KB5135564", "December 8, 2026", "2026-12 Security Update", 3779},
}

func versionName(build int) string {
	switch {
	case build >= 28000:
		return "26H1"
	case build >= 26300:
		return "26H2"
	case build >= 26200:
		return "25H2"
	case build >= 26100:
		return "24H2"
	case build >= 22631:
		return "23H2"
	case build >= 22621:
		return "22H2"
	case build >= 22000:
		return "21H2"
	}
	return "Windows 10 or older"
}

type WinInfo struct {
	Version    string `json:"version"`
	Build      int    `json:"build"`
	UBR        int    `json:"ubr"`
	Full       string `json:"full"`
	LastCU     string `json:"lastCu"`     // date the newest cumulative update was installed
	LastCUAt   string `json:"lastCuAt"`   // RFC3339
	LatestKB   string `json:"latestKb"`   // newest update this app knows of
	LatestDate string `json:"latestDate"` //
	LatestUBR  int    `json:"latestUbr"`
	Status     string `json:"status"` // latest, behind, newer, unknown
	Knowledge  string `json:"knowledge"`
	Prev       string `json:"prev"`      // build seen the time before
	ChangedAt  string `json:"changedAt"` // when this app first saw the new build
	AfterOpt   bool   `json:"afterOptimize"`
	ASAP       bool   `json:"asap"`
}

type seenRec struct {
	Build     string `json:"build"`
	Prev      string `json:"prev"`
	ChangedAt string `json:"changedAt"`
}

func readWinInfo(f *Facts, rec *AppliedRec) WinInfo {
	w := WinInfo{Build: f.Build, Version: versionName(f.Build), Knowledge: knowledgeDate}
	ubr, _ := sysx.RegGet(HKLM, cvKey, "UBR").DWord()
	w.UBR = int(ubr)
	w.Full = fmt.Sprintf("%d.%d", w.Build, w.UBR)
	if k, ok := latestKnown[f.Build]; ok {
		w.LatestKB, w.LatestDate, w.LatestUBR = k.KB, k.Date, k.UBR
		switch {
		case w.UBR == k.UBR:
			w.Status = "latest"
		case w.UBR < k.UBR:
			w.Status = "behind"
		default:
			w.Status = "newer"
		}
	} else {
		w.Status = "unknown"
	}
	if t, ok := lastRollupInstall(w.Build); ok {
		w.LastCUAt = t.Format(time.RFC3339)
		w.LastCU = t.Format("January 2, 2006")
		if rec != nil {
			if last := lastAppliedTime(rec); !last.IsZero() && t.After(last) {
				w.AfterOpt = true
			}
		}
	}
	if v, ok := sysx.RegGet(HKLM, `SOFTWARE\Microsoft\WindowsUpdate\UX\Settings`, "IsContinuousInnovationOptedIn").DWord(); ok {
		w.ASAP = v == 1
	}
	// Remember the build, so the next scan can say Windows updated.
	var s seenRec
	if b, err := os.ReadFile(dataPath("seen.json")); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	if s.Build != w.Full {
		if s.Build != "" {
			s.Prev, s.ChangedAt = s.Build, time.Now().Format(time.RFC3339)
		}
		s.Build = w.Full
		if b, err := json.Marshal(s); err == nil {
			_ = os.WriteFile(dataPath("seen.json"), b, 0o644)
		}
	}
	w.Prev, w.ChangedAt = s.Prev, s.ChangedAt
	return w
}

func lastAppliedTime(rec *AppliedRec) time.Time {
	var last time.Time
	for _, t := range rec.Tweaks {
		if at, err := time.Parse(time.RFC3339, t.At); err == nil && at.After(last) {
			last = at
		}
	}
	return last
}

var rollupRe = regexp.MustCompile(`(?i)^Package_for_RollupFix~[^~]*~[^~]*~[^~]*~(\d+)\.(\d+)\.`)

// lastRollupInstall finds when the newest cumulative update package for this
// build was installed, from the servicing store in the registry.
func lastRollupInstall(build int) (time.Time, bool) {
	const base = `SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\Packages`
	best, bestUBR := "", -1
	for _, k := range sysx.RegSubKeys(HKLM, base) {
		m := rollupRe.FindStringSubmatch(k)
		if m == nil {
			continue
		}
		b, _ := strconv.Atoi(m[1])
		u, _ := strconv.Atoi(m[2])
		if b == build && u > bestUBR {
			best, bestUBR = k, u
		}
	}
	if best == "" {
		return time.Time{}, false
	}
	hi, ok1 := sysx.RegGet(HKLM, base+`\`+best, "InstallTimeHigh").DWord()
	lo, ok2 := sysx.RegGet(HKLM, base+`\`+best, "InstallTimeLow").DWord()
	if !ok1 || !ok2 {
		return time.Time{}, false
	}
	ft := uint64(hi)<<32 | uint64(lo)
	if ft < 116444736000000000 {
		return time.Time{}, false
	}
	return time.Unix(0, int64(ft-116444736000000000)*100), true
}

// UpdateEntry is one line of Windows Update history.
type UpdateEntry struct {
	Title  string `json:"title"`
	Date   string `json:"date"`
	Result string `json:"result"`
	KB     string `json:"kb"`
}

var kbRe = regexp.MustCompile(`KB\d{6,8}`)

func parseUpdateHistory(out []byte) ([]UpdateEntry, error) {
	var raw []struct {
		T string `json:"t"`
		D string `json:"d"`
		R int    `json:"r"`
	}
	s := strings.TrimSpace(strings.TrimPrefix(string(out), "\ufeff"))
	if s == "" {
		return []UpdateEntry{}, nil
	}
	if strings.HasPrefix(s, "{") {
		s = "[" + s + "]"
	}
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		return nil, fmt.Errorf("could not read the update history: %v", err)
	}
	res := map[int]string{0: "Not started", 1: "In progress", 2: "Installed", 3: "Installed with errors", 4: "Failed", 5: "Cancelled"}
	var list []UpdateEntry
	for _, r := range raw {
		e := UpdateEntry{Title: r.T, Result: res[r.R], KB: kbRe.FindString(r.T)}
		if t, err := time.Parse(time.RFC3339, r.D); err == nil {
			e.Date = t.Local().Format("Jan 2, 2006")
		} else {
			e.Date = r.D
		}
		list = append(list, e)
	}
	return list, nil
}

// AuditItem is something on this PC that costs performance, with a fix.
type AuditItem struct {
	ID    string `json:"id"`
	Level string `json:"level"` // warn, info, good
	Title string `json:"title"`
	Why   string `json:"why"`
	Fix   string `json:"fix"` // a tweak id, or page:<name>, or open:<target>
	Label string `json:"label"`
}

// mmTurnedOnSince is true when memory compression was turned back on after the
// PC last started. It only shows up after a restart, so there is nothing left
// to warn about until then.
func mmTurnedOnSince(boot time.Time) bool {
	entries := readJournal()
	for i := len(entries) - 1; i >= 0; i-- {
		if e := entries[i]; e.Type == "mm" {
			at, err := time.Parse(time.RFC3339, e.Time)
			return err == nil && at.After(boot) && e.Val == "off"
		}
	}
	return false
}

func runAudit(d *ScanData, c *evalCtx, w WinInfo, perf *PerfInfo) []AuditItem {
	f := d.Result.Facts
	var out []AuditItem
	addA := func(a AuditItem) { out = append(out, a) }
	if c.procsKnown && !c.procs["memory compression"] && !c.pendingSince(MMOp{Want: false}.Key()) && !mmTurnedOnSince(c.bootTime) {
		addA(AuditItem{"mm-off", "warn", "Memory compression is off",
			"Tests show turning it off frees no RAM and makes Windows write far more to the page file on your SSD.", "fix-mm-on", "Turn it back on"})
	}
	if s := readSvc("SysMain"); s.Exists && s.Start >= 3 && f.AnyHDD {
		addA(AuditItem{"sysmain-hdd", "warn", "SysMain is off but this PC has a hard drive",
			"Apps and games on the hard drive open slower without it.", "fix-sysmain-on", "Turn SysMain back on"})
	}
	if !f.GameMode {
		addA(AuditItem{"gamemode", "warn", "Game Mode is off", "Game Mode keeps background work from interrupting games.", "game-mode", "Turn Game Mode on"})
	}
	if strings.Contains(strings.ToLower(f.PowerPlan), "saver") {
		addA(AuditItem{"powersaver", "warn", "The Power saver plan is active", "It holds the CPU back.", "ultimate-plan", "Use Ultimate Performance"})
	}
	if perf != nil && perf.KernelNonpaged > 1<<30 {
		addA(AuditItem{"npp", "warn", fmt.Sprintf("Kernel non-paged memory is high (%s)", fmtMB(float64(perf.KernelNonpaged)/1048576)),
			"Usually 200 to 600 MB. A driver may be leaking memory. The network data usage driver is a common cause.", "ndu-off", "Turn off the data usage driver"})
	}
	if f.PagingFiles == "none" {
		addA(AuditItem{"nopagefile", "warn", "There is no page file",
			"Without one, apps can crash when memory fills up, even with free RAM left. Set it back to System managed in System Properties.", "open:perf", "Open performance options"})
	}
	if w.ASAP {
		addA(AuditItem{"asap", "info", "You get Windows feature previews early",
			"Get the latest updates as soon as they're available is on, so new features and changes arrive first on your PC.", "update-asap-off", "Turn it off"})
	}
	if w.Status == "behind" {
		addA(AuditItem{"behind", "info", fmt.Sprintf("A newer Windows update is out (%s)", w.LatestKB),
			fmt.Sprintf("It came out on %s. Install it from Windows Update.", w.LatestDate), "open:windowsupdate", "Open Windows Update"})
	}
	for _, it := range d.Result.Startup {
		if it.Enabled && !it.Protected && strings.Contains(strings.ToLower(it.Name+" "+it.Command), "msi center") {
			addA(AuditItem{"msi", "info", "MSI Center starts with Windows",
				"It runs a background service too. If you don't use it for fans or lighting, turn it off at startup.", "page:startup", "Open Startup"})
			break
		}
	}
	for _, s := range d.Result.Services {
		if !s.Protected && strings.Contains(strings.ToLower(s.Name+" "+s.Display), "proton") {
			addA(AuditItem{"proton", "info", "Proton VPN's service starts with Windows",
				"The app is off at startup, but its service still starts and can open Proton VPN. Set it to Manual on the Services page.", "page:services", "Open Services"})
			break
		}
	}
	if f.VBSRunning {
		addA(AuditItem{"vbs", "info", "Virtualization-based security is running",
			"It protects Windows but can cost a few percent in games. It is your choice, on the Tweaks page under Security trade-offs.", "page:tweaks:" + gSec, "See the options"})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Level == "warn" && out[j].Level != "warn" })
	if out == nil {
		out = []AuditItem{}
	}
	return out
}

// pagingFiles describes the page file setting from the registry.
func pagingFiles() string {
	v := sysx.RegGet(HKLM, memMgmt, "PagingFiles")
	if !v.Exists || v.Kind != regMultiSZ {
		return "unknown"
	}
	var parts []string
	n := len(v.Data) / 2
	cur := []uint16{}
	for i := 0; i < n; i++ {
		c := binary.LittleEndian.Uint16(v.Data[i*2:])
		if c == 0 {
			if len(cur) > 0 {
				parts = append(parts, string(utf16Decode(cur)))
			}
			cur = cur[:0]
			continue
		}
		cur = append(cur, c)
	}
	if len(parts) == 0 {
		return "none"
	}
	joined := strings.ToLower(strings.Join(parts, " "))
	if strings.HasPrefix(joined, "?:") || strings.Contains(joined, " 0 0") {
		return "system managed"
	}
	return "custom: " + strings.Join(parts, "; ")
}
