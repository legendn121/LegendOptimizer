//go:build !windows

package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func TestMain(m *testing.M) {
	d, _ := os.MkdirTemp("", "pcopt")
	os.Setenv("PCOPT_DATA", d)
	code := m.Run()
	os.RemoveAll(d)
	os.Exit(code)
}

// reset gives each test a fresh fake PC and an empty data folder.
func reset(t *testing.T) *fakeSys {
	t.Helper()
	d := t.TempDir()
	os.Setenv("PCOPT_DATA", d)
	f := newFake()
	sysx = f
	hstate = healthState{}
	return f
}

func find(d *ScanData, id string) *Tweak {
	for _, t := range d.Tweaks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func TestScanBasics(t *testing.T) {
	reset(t)
	d := scanAll([]int{os.Getpid()}, false)
	r := d.Result
	if r.TotalMB < 1000 || !r.ProcsOK {
		t.Fatalf("bad scan: %+v", r.TotalMB)
	}
	if r.OwnMB < 150 {
		t.Errorf("own window not detected: %.1f MB", r.OwnMB)
	}
	sum := r.Cats.Windows + r.Cats.System + r.Cats.Web + r.Cats.Apps
	if d := sum - r.UsedMB; d > 1 || d < -1 {
		t.Errorf("categories (%.1f) do not add up to used (%.1f)", sum, r.UsedMB)
	}
	if r.Facts.Windows != "Windows 11 Pro 26H2 (build 26300.10248)" {
		t.Errorf("windows name: %q", r.Facts.Windows)
	}
	if !r.Facts.AnySSD || r.Facts.AnyHDD || !r.Facts.VBSRunning || r.Facts.SecureSystemMB < 50 {
		t.Errorf("facts: %+v", r.Facts)
	}
	if len(r.Facts.Printers) != 0 || r.Facts.EdgeInstalled || r.Facts.PagingFiles != "system managed" {
		t.Errorf("printers %v edge %v pagefile %q", r.Facts.Printers, r.Facts.EdgeInstalled, r.Facts.PagingFiles)
	}
	names := map[string]*ServiceItem{}
	for _, s := range r.Services {
		names[s.Name] = s
	}
	for _, n := range []string{"DiagTrack", "SysMain", "WSearch", "Spooler", "Acpi", "Ndu"} {
		if names[n] != nil {
			t.Errorf("%s should not be listed as a third-party service", n)
		}
	}
	if s := names["ProtonVPN Service"]; s == nil || s.Protected {
		t.Errorf("proton service should be listed and changeable: %+v", s)
	}
	if s := names["NVDisplay.ContainerLocalSystem"]; s == nil || !s.Protected {
		t.Errorf("nvidia service should be protected: %+v", s)
	}
	st := map[string]*StartupItem{}
	for _, s := range r.Startup {
		st[s.Name] = s
	}
	if st["MSI Center"] == nil || !st["MSI Center"].Enabled || st["Proton VPN"] == nil || st["Proton VPN"].Enabled {
		t.Errorf("startup list does not match the PC: %+v %+v", st["MSI Center"], st["Proton VPN"])
	}
	if r.Win.Version != "26H2" || r.Win.Status != "latest" || r.Win.LatestKB != "KB5135566" || r.Win.LastCU != "December 10, 2026" {
		t.Errorf("windows info: %+v", r.Win)
	}
	if r.Network == nil || len(r.Network.Adapters) != 1 || r.Network.Adapters[0].Name != "Ethernet" || r.Network.Provider != "auto" {
		t.Errorf("network: %+v", r.Network)
	}
}

func TestCatalogIsSound(t *testing.T) {
	reset(t)
	d := scanAll(nil, false)
	visible, ids, idents := 0, map[string]bool{}, map[string]string{}
	groups := toSetExact(groupOrder)
	allowedProtected := map[string]bool{"wsearch": true, "spooler": true}
	for _, tw := range d.Tweaks {
		if ids[tw.ID] {
			t.Errorf("duplicate id %s", tw.ID)
		}
		ids[tw.ID] = true
		if tw.Source == "" || tw.Title == "" || tw.Effect == "" || len(tw.Ops) == 0 {
			t.Errorf("%s is missing text or settings", tw.ID)
		}
		if tw.Preset < 0 || tw.Preset > 4 {
			t.Errorf("%s preset %d", tw.ID, tw.Preset)
		}
		if tw.Hidden {
			continue
		}
		visible++
		if !groups[tw.Group] {
			t.Errorf("%s is in unknown group %q", tw.ID, tw.Group)
		}
		if tw.Risk == "high" && tw.Preset != 0 {
			t.Errorf("%s is high risk but part of a preset", tw.ID)
		}
		for _, o := range tw.Ops {
			if prev, ok := idents[o.Ident()]; ok {
				t.Errorf("%s and %s both change %s", prev, tw.ID, o.Ident())
			}
			idents[o.Ident()] = tw.ID
			if so, ok := o.(SvcOp); ok {
				n := strings.ToLower(so.Name)
				if protectedSvcNames[n] && !allowedProtected[n] {
					t.Errorf("%s targets protected service %s", tw.ID, so.Name)
				}
				if allowedProtected[n] && tw.Preset != 0 {
					t.Errorf("%s turns off %s and must never be preselected", tw.ID, so.Name)
				}
			}
			if r, ok := o.(RegOp); ok {
				lp := strings.ToLower(r.Path)
				for _, bad := range []string{"windows defender", "nvidia", "realtek", `\gamedvr`, "gameconfigstore", `windowsupdate\au\auoptions`} {
					if strings.Contains(lp, bad) {
						t.Errorf("%s touches %s", tw.ID, r.Path)
					}
				}
			}
		}
	}
	if visible < 90 {
		t.Errorf("only %d visible tweaks", visible)
	}
	thr := find(d, "svchost-merge").Ops[0].(RegOp)
	if v := binaryLE(thr.Data); v != svchostThreshold(d.Result.Facts.RAMKB) || v < uint32(d.Result.Facts.RAMKB) {
		t.Errorf("svchost threshold %d", v)
	}
	if find(d, "ultimate-plan").State != "on" {
		t.Errorf("the PC already uses Ultimate Performance")
	}
	if x := find(d, "svc-sysmain"); x.Preset != 3 || x.State != "partial" && x.State != "off" {
		t.Errorf("sysmain on an SSD-only PC: preset %d state %s", x.Preset, x.State)
	}
	if x := find(d, "tasks-appraiser"); x.State != "off" || len(x.avail) != 5 {
		t.Errorf("appraiser tasks: %s with %d found", x.State, len(x.avail))
	}
	if x := find(d, "mm-compression"); x.State != "off" {
		t.Errorf("memory compression is running, so turning it off is not applied: %s", x.State)
	}
	if !strings.Contains(catalogText(), "settings") {
		t.Errorf("catalog text empty")
	}
}

func binaryLE(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

// pcState captures every setting any tweak can touch, to prove undo is exact.
func pcState(d *ScanData) map[string]string {
	f := sysx.(*fakeSys)
	m := map[string]string{}
	for _, tw := range d.Tweaks {
		for _, o := range tw.Ops {
			switch x := o.(type) {
			case RegOp:
				v := sysx.RegGet(x.Hive, x.Path, x.Name)
				m[x.Ident()] = v.Describe() + "|" + string(v.Data) + "|" + boolStr(f.keyExists(x.Hive, x.Path))
			case SvcOp:
				c := readSvc(x.Name)
				m[x.Ident()] = startLabel(c)
			case TaskOp:
				ex, en, _ := sysx.TaskQuery(x.Path)
				m[x.Ident()] = boolStr(ex) + boolStr(en)
			}
		}
	}
	_, active, _ := sysx.PowerList()
	m["power"] = active
	m["hiber"] = sysx.RegGet(HKLM, powerKey, "HibernateEnabled").Describe()
	mm, _ := sysx.MMAgentGet()
	m["mm"] = boolStr(mm["MemoryCompression"])
	h, _ := sysx.HostsRead()
	m["hosts"] = h
	for _, a := range netAdapters() {
		m["dns"+a.GUID] = strings.Join(a.V4, ",") + "/" + strings.Join(a.V6, ",")
	}
	for _, n := range []string{"ProtonVPN Service", "MSI_Central_Service"} {
		m["svc3p"+n] = startLabel(readSvc(n))
	}
	return m
}

func boolStr(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func runPlan(t *testing.T, p Plan) *RunStatus {
	t.Helper()
	if err := writeJSONAtomic(dataPath("plans", p.ID+".json"), p); err != nil {
		t.Fatal(err)
	}
	if code := runWorker(dataPath("plans", p.ID+".json")); code != 0 {
		t.Fatalf("worker exit %d", code)
	}
	return readStatus(p.ID)
}

func TestApplyEverythingAndUndoAll(t *testing.T) {
	f := reset(t)
	d := scanAll(nil, false)
	before := pcState(d)
	var all []string
	for _, tw := range d.Tweaks {
		if !tw.Hidden {
			all = append(all, tw.ID)
		}
	}
	sites := []string{"example.com", "https://www.distracting.site/page", "microsoft.com", "bad name!"}
	st := runPlan(t, Plan{ID: "test-all-0001", Restore: true, Tweaks: all,
		Startup:  []string{"hklm-run|MSI Center", "hkcu-run|Lively Wallpaper", "hklm-run|SecurityHealth"},
		Services: []string{"ProtonVPN Service", "NVDisplay.ContainerLocalSystem"}, DNS: "cloudflare", Sites: &sites})
	if st == nil || st.State != "done" || st.Failed != 0 || !st.NeedsRestart || !st.NeedsSignOut {
		t.Fatalf("status: %+v", st)
	}
	after := scanAll(nil, false)
	for _, tw := range after.Tweaks {
		if !tw.Hidden && tw.State != "on" && tw.State != "unavailable" && tw.ID != "mm-compression" {
			t.Errorf("%s not on after apply: %s %v", tw.ID, tw.State, tw.Changes)
		}
	}
	if x := find(after, "mm-compression"); !x.Pending || x.State != "on" {
		t.Errorf("memory compression should be waiting for a restart: %s pending=%v", x.State, x.Pending)
	}
	if c := readSvc("NVDisplay.ContainerLocalSystem"); c.Start != 2 {
		t.Errorf("protected nvidia service was changed")
	}
	if it := after.Startup["hklm-run|SecurityHealth"]; !it.Enabled {
		t.Errorf("protected startup entry was changed")
	}
	if after.Network.Provider != "cloudflare" || strings.Join(after.Network.Sites, " ") != "distracting.site example.com" {
		t.Errorf("network after: %+v", after.Network)
	}
	if !strings.Contains(f.hosts, "0.0.0.0 www.example.com") || strings.Contains(f.hosts, "microsoft") {
		t.Errorf("hosts file: %q", f.hosts)
	}
	if len(after.Result.Drift) != 0 {
		t.Errorf("fresh apply should have no drift: %+v", after.Result.Drift)
	}
	// Running the same plan again changes nothing.
	st2 := runPlan(t, Plan{ID: "test-all-0002", Tweaks: all, DNS: "cloudflare", Sites: &sites})
	if st2.Changed != 0 || st2.Failed != 0 {
		t.Errorf("re-run changed %d, failed %v", st2.Changed, st2.Errors)
	}
	// Undo all puts every single setting back.
	if code := runUndoWorker("test-undo-0001"); code != 0 {
		t.Fatalf("undo exit %d", code)
	}
	us := readStatus("test-undo-0001")
	if us.Failed != 0 || us.State != "done" || !us.NeedsRestart {
		t.Errorf("undo: %+v", us)
	}
	now := pcState(scanAll(nil, false))
	for k, v := range before {
		if now[k] != v {
			t.Errorf("%s not restored:\n before %q\n after  %q", k, v, now[k])
		}
	}
	if journalCount() != 0 {
		t.Errorf("journal not cleared after a clean undo")
	}
	if _, err := os.Stat(dataPath("applied.json")); err == nil {
		t.Errorf("applied record should be cleared after undo all")
	}
}

func TestUndoChosenTweaksOnly(t *testing.T) {
	reset(t)
	runPlan(t, Plan{ID: "test-pick-0001", Tweaks: []string{"diag-policy", "classic-menu", "sticky-keys", "tasks-ceip"}})
	plan := Plan{ID: "test-pick-0002", UndoTweaks: []string{"classic-menu", "tasks-ceip"}}
	writeJSONAtomic(dataPath("plans", plan.ID+".json"), plan)
	if code := runUndoTweaks(dataPath("plans", plan.ID+".json")); code != 0 {
		t.Fatalf("exit %d", code)
	}
	d := scanAll(nil, false)
	if find(d, "classic-menu").State != "off" || find(d, "tasks-ceip").State != "off" {
		t.Errorf("chosen tweaks not undone")
	}
	if find(d, "diag-policy").State != "on" || find(d, "sticky-keys").State != "on" {
		t.Errorf("other tweaks were undone too")
	}
	f := sysx.(*fakeSys)
	if f.keyExists(HKCU, `Software\Classes\CLSID\{86ca1aa0-34aa-4e8b-a509-50c905bae2a2}`) {
		t.Errorf("empty keys created by the classic menu tweak were not removed")
	}
	if n := journalCount(); n == 0 {
		t.Errorf("journal lost the records of tweaks that were not undone")
	}
	rec := readApplied()
	if _, ok := rec.Tweaks["classic-menu"]; ok {
		t.Errorf("undone tweak is still recorded as applied")
	}
	if _, ok := rec.Tweaks["diag-policy"]; !ok {
		t.Errorf("kept tweak is no longer recorded")
	}
}

func TestDriftAfterWindowsUpdate(t *testing.T) {
	reset(t)
	runPlan(t, Plan{ID: "test-drift-001", Tweaks: []string{"diag-policy", "diag-service", "tasks-appraiser", "copilot"},
		Startup: []string{"hklm-run|MSI Center"}, Services: []string{"ProtonVPN Service"}, DNS: "quad9"})
	if d := scanAll(nil, false); len(d.Result.Drift) != 0 {
		t.Fatalf("unexpected drift right after apply: %+v", d.Result.Drift)
	}
	// What a feature update typically does:
	sysx.RegSet(HKLM, polWin+`DataCollection`, "AllowTelemetry", regDWord, dwordBytes(3))
	sysx.SvcSetStart("DiagTrack", 2, false)
	sysx.TaskSetEnabled(appExp+`Microsoft Compatibility Appraiser`, true)
	sysx.SvcSetStart("ProtonVPN Service", 2, false)
	sysx.RegSet(HKLM, approvedBase+`Run`, "MSI Center", regBinary, []byte{2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	sysx.SetDNS("{6B2F5D10-1111-4A2B-9C3D-0123456789AB}", nil, nil)

	d := scanAll(nil, false)
	kinds := map[string]bool{}
	for _, it := range d.Result.Drift {
		kinds[it.Kind+":"+it.ID] = true
	}
	for _, want := range []string{"tweak:diag-policy", "tweak:diag-service", "tweak:tasks-appraiser", "startup:hklm-run|MSI Center", "service:ProtonVPN Service", "dns:quad9"} {
		if !kinds[want] {
			t.Errorf("missing drift %s in %+v", want, kinds)
		}
	}
	if kinds["tweak:copilot"] {
		t.Errorf("copilot was not reset but is reported")
	}
	// Fix what Windows reset.
	var tw, su, sv []string
	dns := ""
	for _, it := range d.Result.Drift {
		switch it.Kind {
		case "tweak":
			tw = append(tw, it.ID)
		case "startup":
			su = append(su, it.ID)
		case "service":
			sv = append(sv, it.ID)
		case "dns":
			dns = it.ID
		}
	}
	runPlan(t, Plan{ID: "test-drift-002", Tweaks: tw, Startup: su, Services: sv, DNS: dns})
	if d := scanAll(nil, false); len(d.Result.Drift) != 0 {
		t.Errorf("drift left after fixing: %+v", d.Result.Drift)
	}
}

func TestLegacySnapshotFromVersion2(t *testing.T) {
	reset(t)
	// What version 2 left on the real PC: a journal, including a failed
	// Widgets write, and no applied record.
	j := newJournal("20261209-180051-239fcd")
	j.Add(JEntry{Type: "reg", Hive: "HKCU", Path: cdm, Name: "ContentDeliveryAllowed", Existed: true, Kind: regDWord, Data: "01000000"})
	j.Add(JEntry{Type: "reg", Hive: "HKLM", Path: `SOFTWARE\Policies\Microsoft\Dsh`, Name: "AllowNewsAndInterests"})
	j.Add(JEntry{Type: "reg", Hive: "HKLM", Path: polWin + `AppPrivacy`, Name: "LetAppsRunInBackground"})
	j.Add(JEntry{Type: "svc", Name: "SysMain", Start: 2})
	scanAll(nil, false)
	b, err := os.ReadFile(dataPath("legacy-applied.json"))
	if err != nil {
		t.Fatalf("no snapshot: %v", err)
	}
	var rec AppliedRec
	json.Unmarshal(b, &rec)
	if _, ok := rec.Tweaks["suggestions"]; !ok {
		t.Errorf("suggestions missing: %+v", rec.Tweaks)
	}
	if _, ok := rec.Tweaks["bg-apps"]; !ok {
		t.Errorf("bg-apps missing")
	}
	if _, ok := rec.Tweaks["widgets"]; ok {
		t.Errorf("the failed widgets change must not count as applied")
	}
	// Windows resets the background apps policy: it is noticed.
	sysx.RegDelete(HKLM, polWin+`AppPrivacy`, "LetAppsRunInBackground")
	d := scanAll(nil, false)
	found := false
	for _, it := range d.Result.Drift {
		found = found || it.ID == "bg-apps"
	}
	if !found {
		t.Errorf("reset of a version 2 tweak was not noticed: %+v", d.Result.Drift)
	}
}

func TestFailedChangeIsVoided(t *testing.T) {
	reset(t)
	w := &Worker{st: &RunStatus{ID: "test-fail-0001", Kind: "apply"}, j: newJournal("test-fail-0001")}
	if _, err := w.setReg(HKCU, `Software\Test`, "failme", regDWord, dwordBytes(1), 0); err == nil {
		t.Fatalf("expected an error")
	}
	if n := journalCount(); n != 0 {
		t.Errorf("a failed change left %d journal records", n)
	}
}

func TestSites(t *testing.T) {
	got := cleanSites([]string{" HTTPS://WWW.Example.com/path?x ", "example.com", "sub.thing.org", "login.microsoft.com", "bad_name", "claude.ai", "localhost", "a.b"})
	if strings.Join(got, ",") != "example.com,sub.thing.org" {
		t.Errorf("clean: %v", got)
	}
	h := "line1\r\n127.0.0.1 my.local\r\n"
	h2 := replaceSitesBlock(h, []string{"x.com"})
	if !strings.HasPrefix(h2, "line1\r\n127.0.0.1 my.local\r\n") || len(parseSitesBlock(h2)) != 1 {
		t.Errorf("block add: %q", h2)
	}
	h3 := replaceSitesBlock(replaceSitesBlock(h2, []string{"y.com", "z.com"}), nil)
	if strings.TrimRight(h3, "\r\n") != strings.TrimRight(h, "\r\n") {
		t.Errorf("block remove changed the rest of the file: %q", h3)
	}
}

func TestParsers(t *testing.T) {
	list, active := parsePowerList("Existing Power Schemes (* Active)\r\n-----------------------------------\r\n" +
		"Power Scheme GUID: 381b4222-f694-41f0-9685-ff5bb260df2e  (Balanced)\r\n" +
		"Power Scheme GUID: 7d2c0b2a-1a2b-4c3d-8e9f-001122334455  (Ultimate Performance) *\r\n")
	if len(list) != 2 || active != "7d2c0b2a-1a2b-4c3d-8e9f-001122334455" || !list[1].ultimate() {
		t.Errorf("power list: %+v %s", list, active)
	}
	mods := parseSMBIOSMemory(fakeSMBIOS())
	if len(mods) != 2 || mods[0].SizeMB != 8192 || mods[0].Speed != 3600 || mods[0].Configured != 3200 || mods[0].Type != "DDR4" || mods[1].Slot != "DIMMB2" || mods[0].Part != "KF436C17BBK2/16" {
		t.Errorf("smbios: %+v", mods)
	}
	g := parseNvidiaSMI("NVIDIA GeForce RTX 2060, 45, 7, 1184, 6144, 19.84, 170.00, [N/A], 300\r\n")
	if g == nil || g.Name != "NVIDIA GeForce RTX 2060" || g.TempC != 45 || g.Fan != -1 || g.MemTotal != 6144 {
		t.Errorf("nvidia: %+v", g)
	}
	tb := make([]byte, 40)
	tb[12] = 1
	tb[10], tb[11] = 70, 0
	tb[26] = 38
	if st := parseStorageTemp(tb); !st.ok || st.temp != 38 || st.warn != 70 {
		t.Errorf("disk temp: %+v", st)
	}
	off := `<?xml version="1.0" encoding="UTF-16"?><Task><Triggers><LogonTrigger><Enabled>true</Enabled></LogonTrigger></Triggers><Settings><Enabled>false</Enabled></Settings></Task>`
	on := `<Task><Triggers><TimeTrigger><Enabled>false</Enabled></TimeTrigger></Triggers><Settings><Hidden>true</Hidden></Settings></Task>`
	if taskEnabledFromXML(off) || !taskEnabledFromXML(on) {
		t.Errorf("task xml parse")
	}
	u16 := []byte{0xFF, 0xFE, 'O', 0, 'K', 0}
	if decodeConsole(u16) != "OK" {
		t.Errorf("utf16 console decode")
	}
	hist, err := parseUpdateHistory([]byte(`{"t":"2026-12 Security Update (KB5135566) (26300.10248)","d":"2026-12-10T07:12:00.0000000Z","r":2}`))
	if err != nil || len(hist) != 1 || hist[0].KB != "KB5135566" || hist[0].Result != "Installed" {
		t.Errorf("history: %+v %v", hist, err)
	}
}

func TestHealthAndAudit(t *testing.T) {
	reset(t)
	readHealth()
	h := readHealth()
	if h.CPU.Load < 0 || h.CPU.Load > 100 || h.CPU.Threads != 12 || h.GPU == nil || len(h.Modules) != 2 || len(h.Disks) != 1 || h.Mem.NonPagedMB < 100 {
		t.Errorf("health: %+v", h)
	}
	d := scanAll(nil, false)
	ids := map[string]bool{}
	for _, a := range d.Result.Audit {
		ids[a.ID] = true
	}
	for _, want := range []string{"vbs", "asap", "proton", "msi"} {
		if !ids[want] {
			t.Errorf("audit missing %s: %+v", want, d.Result.Audit)
		}
	}
	if ids["mm-off"] || ids["gamemode"] {
		t.Errorf("audit raised a false warning: %+v", ids)
	}
	if d.Result.Optimal == nil || d.Result.Optimal.SvcHostBest == 0 || len(d.Result.Optimal.TopApps) == 0 {
		t.Errorf("optimal: %+v", d.Result.Optimal)
	}
	if x := find(d, "vbs-off"); x.SaveHi < 60 {
		t.Errorf("vbs saving should use the measured Secure System memory: %.0f", x.SaveHi)
	}
}

func TestWindowsUpdatedAfterOptimize(t *testing.T) {
	reset(t)
	rec := newApplied()
	rec.Tweaks["diag-policy"] = AppliedTweak{At: time.Date(2026, 12, 9, 14, 0, 0, 0, time.UTC).Format(time.RFC3339), Ops: []string{"x"}}
	saveApplied(rec)
	d := scanAll(nil, false)
	if !d.Result.Win.AfterOpt {
		t.Errorf("the December 10 update came after the December 9 optimize: %+v", d.Result.Win)
	}
}

func TestStructLayouts(t *testing.T) {
	type sei struct {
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
	if s := unsafe.Sizeof(sei{}); s != 112 {
		t.Errorf("SHELLEXECUTEINFOW is %d bytes, want 112", s)
	}
}

func TestLegacyResetBeforeFirstScan(t *testing.T) {
	reset(t)
	run := "20261209-180051-239fcd"
	j := newJournal(run)
	j.Add(JEntry{Type: "reg", Hive: "HKLM", Path: `SOFTWARE\Policies\Microsoft\Dsh`, Name: "AllowNewsAndInterests"})
	j.Add(JEntry{Type: "reg", Hive: "HKLM", Path: polWin + `AppPrivacy`, Name: "LetAppsRunInBackground"})
	os.MkdirAll(dataPath("runs"), 0o755)
	if err := writeJSONAtomic(statusPath(run), RunStatus{ID: run, Lines: []string{"Block Store apps from running in the background: LetAppsRunInBackground"}}); err != nil {
		t.Fatal(err)
	}
	sysx.RegDelete(HKLM, polWin+`AppPrivacy`, "LetAppsRunInBackground") // a Windows update put it back
	d := scanAll(nil, false)
	ids := map[string]bool{}
	for _, it := range d.Result.Drift {
		ids[it.ID] = true
	}
	if !ids["bg-apps"] {
		t.Errorf("a reset before the first scan was missed: %+v", d.Result.Drift)
	}
	if ids["widgets"] {
		t.Errorf("a change that failed in version 2 was reported as reset")
	}
}

func TestSvchostAnyGroupingValueCounts(t *testing.T) {
	reset(t)
	sysx.RegSet(HKLM, `SYSTEM\CurrentControlSet\Control`, "SvcHostSplitThresholdInKB", regDWord, dwordBytes(16777216))
	d := scanAll(nil, true)
	for _, tw := range d.Result.Tweaks {
		if tw.ID == "svchost-merge" && tw.State != "on" {
			t.Errorf("16 GB threshold on a 16 GB PC already groups services, got %s", tw.State)
		}
	}
}
