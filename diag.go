package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Small text files next to the program that say what the last scan and the
// last run saw. They make problems easy to diagnose and are safe to delete.
func diagWrite(name, content string) {
	dir := ""
	if exe, err := os.Executable(); err == nil {
		dir = filepath.Dir(exe)
	}
	if dir == "" {
		dir = os.TempDir()
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.ReplaceAll(content, "\n", "\r\n")), 0o644); err != nil {
		_ = os.WriteFile(filepath.Join(os.TempDir(), name), []byte(content), 0o644)
	}
}

func diagScan(r *ScanResult, took time.Duration, browser string) {
	states := map[string]int{}
	for _, t := range r.Tweaks {
		states[t.State]++
	}
	prot := 0
	for _, s := range r.Services {
		if s.Protected {
			prot++
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Legend Optimizer %s scan, %s (took %.1f s)\n", appVersion, r.ScannedAt, took.Seconds())
	fmt.Fprintf(&b, "Window: %s | admin: %v\n", browser, r.Admin)
	fmt.Fprintf(&b, "Memory: total %.0f MB, in use %.0f MB (without this window), this window %.0f MB\n", r.TotalMB, r.UsedMB, r.OwnMB)
	fmt.Fprintf(&b, "Split: windows %.0f, kernel and cache %.0f, web views %.0f, programs %.0f\n", r.Cats.Windows, r.Cats.System, r.Cats.Web, r.Cats.Apps)
	fmt.Fprintf(&b, "Process list ok: %v (%d programs shown of %d processes), read by: %s", r.ProcsOK, len(r.Procs), r.Facts.ProcCount, r.SnapSrc)
	if r.SnapErr != "" {
		fmt.Fprintf(&b, " | error: %s", r.SnapErr)
	}
	fmt.Fprintf(&b, "\nFacts: %s | %s | up %s | %s | power plan %q\n", r.Facts.Windows, r.Facts.CPU, r.Facts.Uptime, r.Facts.Disks, r.Facts.PowerPlan)
	fmt.Fprintf(&b, "Startup items: %d | services listed: %d (%d protected) | tweaks: %v\n", len(r.Startup), len(r.Services), prot, states)
	fmt.Fprintf(&b, "Journal entries: %d | drift: %d | audit: %d\n", r.Journal, len(r.Drift), len(r.Audit))
	fmt.Fprintf(&b, "Windows: %s %s, last cumulative update installed %s, status %s (latest known %s)\n", r.Win.Version, r.Win.Full, r.Win.LastCU, r.Win.Status, r.Win.LatestKB)
	if r.Network != nil {
		fmt.Fprintf(&b, "Network: DNS %s, %d adapters, %d blocked sites, hosts readable %v\n", r.Network.Provider, len(r.Network.Adapters), len(r.Network.Sites), r.Network.HostsOK)
		for _, a := range r.Network.Adapters {
			fmt.Fprintf(&b, "  adapter %s (%s) v4=%v v6=%v\n", a.Name, a.Desc, a.V4, a.V6)
		}
	}
	fmt.Fprintf(&b, "VBS configured %v running %v (Secure System %.0f MB), HVCI locked %v, page file %s, printers %v, Edge %v, battery %v\n",
		r.Facts.VBSConfigured, r.Facts.VBSRunning, r.Facts.SecureSystemMB, r.Facts.HVCILocked, r.Facts.PagingFiles, r.Facts.Printers, r.Facts.EdgeInstalled, r.Facts.Battery)
	for _, dr := range r.Drift {
		fmt.Fprintf(&b, "  drift: %s %s (%d changes)\n", dr.Kind, dr.ID, len(dr.Changes))
	}
	for _, a := range r.Audit {
		fmt.Fprintf(&b, "  audit: [%s] %s\n", a.Level, a.Title)
	}
	fmt.Fprintf(&b, "Tweak states:\n")
	for _, t := range r.Tweaks {
		if t.Hidden {
			continue
		}
		fmt.Fprintf(&b, "  %-20s %-11s %d settings\n", t.ID, t.State, t.Count)
	}
	fmt.Fprintf(&b, "Startup items:\n")
	for _, it := range r.Startup {
		fmt.Fprintf(&b, "  %-28s enabled=%v protected=%v %s\n", it.Name, it.Enabled, it.Protected, it.Source)
	}
	fmt.Fprintf(&b, "Services listed:\n")
	for _, sv := range r.Services {
		fmt.Fprintf(&b, "  %-36s %-20s running=%v protected=%v\n", sv.Name, sv.Start, sv.Running, sv.Protected)
	}
	h := readHealth()
	fmt.Fprintf(&b, "Health: cpu %q threads %d | commit %.0f/%.0f MB | paged %.0f MB nonpaged %.0f MB | gpu %+v %s\n",
		h.CPU.Name, h.CPU.Threads, h.Mem.CommitMB, h.Mem.CommitLimitMB, h.Mem.PagedMB, h.Mem.NonPagedMB, h.GPU, h.GPUNote)
	for _, m := range h.Modules {
		fmt.Fprintf(&b, "  ram %s %s %s %d MB speed %d configured %d\n", m.Slot, m.Maker, m.Part, m.SizeMB, m.Speed, m.Configured)
	}
	for _, dk := range h.Disks {
		fmt.Fprintf(&b, "  disk %d %s %s %.0f GB temp %d health %s\n", dk.Index, dk.Name, dk.Kind, dk.SizeGB, dk.TempC, dk.Health)
	}
	for _, v := range h.Volumes {
		fmt.Fprintf(&b, "  volume %s %q %.0f/%.0f GB free\n", v.Letter, v.Label, v.FreeGB, v.TotalGB)
	}
	fmt.Fprintf(&b, "\nTop programs:\n")
	for i, p := range r.Procs {
		if i >= 12 {
			break
		}
		fmt.Fprintf(&b, "  %-28s x%-3d %8.1f MB  %s\n", p.Name, p.Count, p.MB, p.Kind)
	}
	diagWrite("diagnostics.txt", b.String())
}

func diagRun(st *RunStatus) {
	j, _ := json.MarshalIndent(st, "", "  ")
	var b strings.Builder
	fmt.Fprintf(&b, "Legend Optimizer last run, %s\n\n%s\n\nLog (last lines):\n", time.Now().Format(time.RFC3339), j)
	for _, l := range readLogTail(60) {
		b.WriteString(l + "\n")
	}
	diagWrite("last-run.txt", b.String())
}
