package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Cats struct {
	Windows float64 `json:"windows"`
	System  float64 `json:"system"`
	Web     float64 `json:"web"`
	Apps    float64 `json:"apps"`
}

type ProcGroup struct {
	Name  string  `json:"name"`
	Count int     `json:"count"`
	MB    float64 `json:"mb"`
	Kind  string  `json:"kind"`
}

type Baseline struct {
	UsedMB float64 `json:"usedMb"`
	At     string  `json:"at"`
}

type GuidedItem struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
	Why    string `json:"why"`
}

type ScanResult struct {
	ScannedAt string         `json:"scannedAt"`
	Admin     bool           `json:"admin"`
	Demo      bool           `json:"demo"`
	TotalMB   float64        `json:"totalMb"`
	UsedMB    float64        `json:"usedMb"`
	OwnMB     float64        `json:"ownMb"`
	Cats      Cats           `json:"cats"`
	Facts     Facts          `json:"facts"`
	ProcsOK   bool           `json:"procsOk"`
	Procs     []ProcGroup    `json:"procs"`
	Startup   []*StartupItem `json:"startup"`
	Services  []*ServiceItem `json:"services"`
	Tweaks    []TweakView    `json:"tweaks"`
	Guided    []GuidedItem   `json:"guided"`
	Journal   int            `json:"journal"`
	Baseline  *Baseline      `json:"baseline"`
	Browser   string         `json:"browser"`
	SnapErr   string         `json:"snapErr,omitempty"`
	SnapSrc   string         `json:"snapSrc,omitempty"`

	AppVersion string       `json:"appVersion"`
	Groups     []string     `json:"groups"`
	Drift      []DriftItem  `json:"drift"`
	Audit      []AuditItem  `json:"audit"`
	Win        WinInfo      `json:"win"`
	Network    *NetworkInfo `json:"network"`
	Optimal    *Optimal     `json:"optimal"`
	Checkup    *Checkup     `json:"checkup,omitempty"`
}

// Optimal is the memory plan for this PC: what can be trimmed and the values
// that suit its RAM.
type Optimal struct {
	TotalGB     float64     `json:"totalGb"`
	SvcHostNow  uint32      `json:"svchostNow"`
	SvcHostBest uint32      `json:"svchostBest"`
	PageFile    string      `json:"pageFile"`
	Compression bool        `json:"compression"`
	KernelNPMB  float64     `json:"kernelNpMb"`
	KernelPMB   float64     `json:"kernelPMb"`
	AppsMB      float64     `json:"appsMb"`
	WindowsMB   float64     `json:"windowsMb"`
	OtherMB     float64     `json:"otherMb"`
	TopApps     []ProcGroup `json:"topApps"`
}

// ScanData is a scan plus the live objects needed to apply a plan.
type ScanData struct {
	Result   *ScanResult
	Tweaks   []*Tweak
	Startup  map[string]*StartupItem
	Services map[string]*ServiceItem
	Network  *NetworkInfo
	Ctx      *evalCtx
}

var instRe = regexp.MustCompile(`#\d+$`)

var winProcNames = toSet(
	"system", "registry", "memory compression", "svchost", "dwm", "explorer", "csrss", "wininit",
	"winlogon", "services", "lsass", "smss", "fontdrvhost", "sihost", "taskhostw", "runtimebroker",
	"searchhost", "searchindexer", "searchprotocolhost", "searchfilterhost", "startmenuexperiencehost",
	"shellexperiencehost", "textinputhost", "widgets", "widgetservice", "applicationframehost", "ctfmon",
	"conhost", "dllhost", "wmiprvse", "spoolsv", "audiodg", "securityhealthservice", "securityhealthsystray",
	"msmpeng", "nissrv", "mpdefendercoreservice", "smartscreen", "lockapp", "backgroundtaskhost",
	"systemsettings", "useroobebroker", "gamebar", "gamebarftserver", "gamebarpresencewriter",
	"gameinputsvc", "wudfhost", "sgrmbroker", "unsecapp", "wlanext", "mousocoreworker", "tiworker",
	"trustedinstaller", "dashost", "ngciso", "securityhealthhost", "crossdeviceservice", "phoneexperiencehost",
	"widgetboard", "wmiapsrv", "secure system", "msedgewebview2-host", "backgroundtransferhost",
)

func classify(name string) string {
	n := strings.ToLower(name)
	if n == "msedgewebview2" || n == "msedge" {
		return "web"
	}
	if winProcNames[n] {
		return "windows"
	}
	return "app"
}

func ownTree(procs []RawProc, roots []int) map[int]bool {
	own := map[int]bool{}
	kids := map[int][]int{}
	for _, p := range procs {
		kids[p.PPID] = append(kids[p.PPID], p.PID)
	}
	var walk func(int)
	walk = func(pid int) {
		if own[pid] {
			return
		}
		own[pid] = true
		for _, c := range kids[pid] {
			walk(c)
		}
	}
	for _, r := range roots {
		if r > 0 {
			walk(r)
		}
	}
	return own
}

// briefHelpers finds programs this tool started only to ask a question, such as
// PowerShell and its console window. They were not running when memory was read,
// so they are left out of every number.
func briefHelpers(procs []RawProc, roots []int) map[int]bool {
	skip := map[int]bool{}
	if len(roots) == 0 || roots[0] <= 0 {
		return skip
	}
	for _, p := range procs {
		n := strings.ToLower(instRe.ReplaceAllString(p.Name, ""))
		if p.PPID == roots[0] && (n == "powershell" || n == "pwsh" || n == "powercfg" || n == "sc" || n == "conhost") {
			skip[p.PID] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for _, p := range procs {
			if skip[p.PPID] && !skip[p.PID] {
				skip[p.PID] = true
				changed = true
			}
		}
	}
	return skip
}

func mbOf(b uint64) float64 { return float64(b) / 1048576.0 }

func dataPath(parts ...string) string {
	return filepath.Join(append([]string{sysx.DataDir()}, parts...)...)
}

func readBaseline() *Baseline {
	b, err := os.ReadFile(dataPath("baseline.json"))
	if err != nil {
		return nil
	}
	var bl Baseline
	if json.Unmarshal(b, &bl) != nil {
		return nil
	}
	return &bl
}

func recordBaseline(usedMB float64) *Baseline {
	if bl := readBaseline(); bl != nil {
		return bl
	}
	bl := &Baseline{UsedMB: usedMB, At: time.Now().Format(time.RFC3339)}
	if b, err := json.Marshal(bl); err == nil {
		_ = os.MkdirAll(sysx.DataDir(), 0o755)
		_ = os.WriteFile(dataPath("baseline.json"), b, 0o644)
	}
	return bl
}

// scanAll reads the whole PC. With light set it skips the process snapshot,
// which is all the apply step needs to check a plan.
func scanAll(roots []int, light bool) *ScanData {
	d := &ScanData{Startup: map[string]*StartupItem{}, Services: map[string]*ServiceItem{}}
	r := &ScanResult{ScannedAt: time.Now().Format(time.RFC3339), Admin: sysx.IsAdmin()}
	d.Result = r

	total, avail, _ := sysx.Memory()
	r.TotalMB = total
	snap := &RawSnapshot{}
	if !light {
		s, err := sysx.Snapshot()
		if err == nil && s != nil {
			snap = s
			r.ProcsOK = len(s.Procs) > 0
		} else if err != nil {
			r.SnapErr = err.Error()
			if len(r.SnapErr) > 300 {
				r.SnapErr = r.SnapErr[:300]
			}
		}
	}
	r.SnapSrc = strings.TrimSpace(snap.Source + " " + snap.Note)
	r.Facts = readFacts(snap, total)

	// Processes, grouped by program. This tool's own window is left out.
	own := ownTree(snap.Procs, roots)
	skip := briefHelpers(snap.Procs, roots)
	groups := map[string]*ProcGroup{}
	mbByPID := map[int]float64{}
	procMB := map[string]float64{}
	var ownMB, sumWin, sumWeb, sumApp float64
	for _, p := range snap.Procs {
		ln := strings.ToLower(p.Name)
		if ln == "_total" || ln == "idle" {
			continue
		}
		if skip[p.PID] {
			continue
		}
		mb := mbOf(p.PrivBytes)
		mbByPID[p.PID] = mb
		if own[p.PID] {
			ownMB += mb
			continue
		}
		name := instRe.ReplaceAllString(p.Name, "")
		key := strings.ToLower(name)
		g := groups[key]
		if g == nil {
			g = &ProcGroup{Name: name, Kind: classify(name)}
			groups[key] = g
		}
		g.Count++
		g.MB += mb
		procMB[key] += mb
		switch g.Kind {
		case "windows":
			sumWin += mb
		case "web":
			sumWeb += mb
		default:
			sumApp += mb
		}
	}
	used := total - avail
	if used < 0 {
		used = 0
	}
	usedAdj := used - ownMB
	if usedAdj < 0 {
		usedAdj = 0
	}
	sum := sumWin + sumWeb + sumApp
	if sum > usedAdj && sum > 0 {
		k := usedAdj / sum
		sumWin, sumWeb, sumApp = sumWin*k, sumWeb*k, sumApp*k
		sum = usedAdj
	}
	r.Cats = Cats{Windows: sumWin, System: usedAdj - sum, Web: sumWeb, Apps: sumApp}
	r.UsedMB, r.OwnMB = usedAdj, ownMB
	for _, g := range groups {
		r.Procs = append(r.Procs, *g)
	}
	sort.Slice(r.Procs, func(i, j int) bool { return r.Procs[i].MB > r.Procs[j].MB })
	if len(r.Procs) > 80 {
		r.Procs = r.Procs[:80]
	}
	if r.Procs == nil {
		r.Procs = []ProcGroup{}
	}

	r.Startup = scanStartup(procMB)
	for _, it := range r.Startup {
		d.Startup[it.ID] = it
	}
	r.Services = scanServices(snap, mbByPID)
	for _, it := range r.Services {
		d.Services[it.Name] = it
	}
	if r.Startup == nil {
		r.Startup = []*StartupItem{}
	}
	if r.Services == nil {
		r.Services = []*ServiceItem{}
	}

	c := &evalCtx{facts: &r.Facts, procsKnown: r.ProcsOK, procs: map[string]bool{}, inWorker: light,
		bootTime: time.Now().Add(-time.Duration(sysx.UptimeSeconds()) * time.Second), applied: readApplied()}
	for _, p := range snap.Procs {
		c.procs[strings.ToLower(instRe.ReplaceAllString(p.Name, ""))] = true
	}
	d.Ctx = c
	d.Tweaks = buildCatalog(c)
	measureSavings(d.Tweaks, snap, mbByPID, procMB)
	r.AppVersion = appVersion
	r.Groups = groupOrder
	r.Tweaks = make([]TweakView, 0, len(d.Tweaks))
	for _, t := range d.Tweaks {
		r.Tweaks = append(r.Tweaks, t.view())
	}
	r.Guided = guidedItems(&r.Facts)
	if light {
		return d
	}
	d.Network = readNetwork()
	r.Network = d.Network
	ensureLegacySnapshot(d, c)
	c.applied = readApplied()
	r.Drift = computeDrift(d, c.applied, c)
	r.Win = readWinInfo(&r.Facts, c.applied)
	var perf *PerfInfo
	if p, err := sysx.Perf(); err == nil {
		perf = &p
	}
	r.Audit = runAudit(d, c, r.Win, perf)
	r.Optimal = buildOptimal(r, perf, c)
	return d
}

// measuredBy lists processes whose memory a tweak frees, so the plan can use
// real numbers from this PC instead of estimates.
var measuredBy = map[string][]string{
	"widgets":     {"widgets", "widgetservice", "widgetboard"},
	"copilot":     {"copilot", "microsoft.copilot"},
	"svc-wsearch": {"searchindexer", "searchprotocolhost", "searchfilterhost"},
	"vbs-off":     {"secure system"},
}

func measureSavings(ts []*Tweak, snap *RawSnapshot, mbByPID map[int]float64, procMB map[string]float64) {
	perPID := map[int]int{}
	byName := map[string]RawSvc{}
	for _, s := range snap.Svcs {
		perPID[s.PID]++
		byName[strings.ToLower(s.Name)] = s
	}
	for _, t := range ts {
		got := 0.0
		for _, n := range measuredBy[t.ID] {
			got += procMB[n]
		}
		for _, o := range t.avail {
			so, ok := o.(SvcOp)
			if !ok || so.Start < 3 {
				continue
			}
			if rs, ok := byName[strings.ToLower(so.Name)]; ok && rs.PID > 0 && perPID[rs.PID] == 1 && rs.State == "Running" {
				got += mbByPID[rs.PID]
			}
		}
		if got > t.SaveHi {
			t.SaveHi = got
		}
		if got*0.8 > t.SaveLo {
			t.SaveLo = got * 0.8
		}
	}
}

func buildOptimal(r *ScanResult, perf *PerfInfo, c *evalCtx) *Optimal {
	o := &Optimal{TotalGB: r.TotalMB / 1024, SvcHostNow: r.Facts.SvcHostKB, SvcHostBest: svchostThreshold(r.Facts.RAMKB),
		PageFile: r.Facts.PagingFiles, Compression: c.procs["memory compression"] || !c.procsKnown,
		WindowsMB: r.Cats.Windows, AppsMB: r.Cats.Apps + r.Cats.Web, OtherMB: r.Cats.System}
	if perf != nil {
		o.KernelNPMB = float64(perf.KernelNonpaged) / 1048576
		o.KernelPMB = float64(perf.KernelPaged) / 1048576
	}
	for _, p := range r.Procs {
		if p.Kind != "windows" && len(o.TopApps) < 8 {
			o.TopApps = append(o.TopApps, p)
		}
	}
	if o.TopApps == nil {
		o.TopApps = []ProcGroup{}
	}
	return o
}

func yesNo(b bool) string {
	if b {
		return "On"
	}
	return "Off"
}

func guidedItems(f *Facts) []GuidedItem {
	plan := f.PowerPlan
	if plan == "" {
		plan = "Unknown"
	}
	return []GuidedItem{
		{"startupapps", "Startup apps in Windows Settings", "",
			"Windows has its own switch list for startup apps. The Startup page here does the same thing and also shows memory use."},
		{"search", "Search indexing mode", "",
			"Under Find my files, Classic only indexes libraries and the desktop, while Enhanced indexes the whole PC. Classic means less background indexing. Start search keeps working either way."},
		{"apps", "Background permissions per app", "",
			"In Installed apps, each Store app has an advanced option for running in the background. Set it to Never for apps you do not need."},
		{"taskbar", "Widgets button on the taskbar", "",
			"If the Widgets tweak is refused by Windows, switch Widgets off here instead. Its background processes stop when it is off."},
		{"power", "Power plan", plan,
			"The Ultimate Performance tweak handles this. This opens the classic power options if you want to look."},
		{"hags", "Hardware-accelerated GPU scheduling", yesNo(f.HAGS),
			"Lets the graphics card manage its own memory queue. Leave it as the driver sets it unless you see stutter after a driver update."},
		{"coreisolation", "Memory integrity", yesNo(f.MemoryIntegrity),
			"Windows Security's own switch for Memory integrity. The Security trade-offs tweaks change the same setting."},
	}
}
