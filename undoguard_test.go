//go:build !windows

package main

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func writeLines(t *testing.T, es ...JEntry) {
	t.Helper()
	var b strings.Builder
	for _, e := range es {
		e.Run, e.Time = "20261228-000000-aaaaaa", "2026-12-28T00:00:00Z"
		j, _ := json.Marshal(e)
		b.Write(append(j, '\n'))
	}
	if err := os.MkdirAll(sysx.DataDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dataPath("journal.jsonl"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Someone else's lines in the undo list must not turn into admin changes.
func TestUndoIgnoresForeignRecords(t *testing.T) {
	reset(t)
	run := `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`
	s := hex.EncodeToString(utf16Bytes("marker"))
	good := JEntry{Type: "reg", Hive: "HKLM", Path: polWin + `DataCollection`, Name: "AllowTelemetry", Existed: true, Kind: regDWord, Data: hex.EncodeToString(dwordBytes(3))}
	bad := []JEntry{
		{Type: "reg", Hive: "HKLM", Path: run, Name: "Marker", Existed: true, Kind: regSZ, Data: s},
		{Type: "reg", Hive: "nonsense", Path: run, Name: "Marker", Existed: true, Kind: regSZ, Data: s},
		{Type: "reg", Hive: "HKLM", Path: `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon`, Name: "Shell", Existed: true, Kind: regSZ, Data: s},
		{Type: "reg", Hive: "HKLM", Path: tcpipIf + `{6B2F5D10-1111-4A2B-9C3D-0123456789AB}`, Name: "NameServer", Existed: true, Kind: regSZ, Data: s},
		{Type: "reg", Hive: "HKLM", Path: tcpipIf + `..\x`, Name: "TCPNoDelay", Existed: true, Kind: regDWord, Data: "01000000"},
		{Type: "svc", Name: "WinDefend", Start: 4},
		{Type: "svc", Name: "SysMain", Start: 4},
		{Type: "svc", Name: `..\Other`, Start: 2},
		{Type: "task", Name: `\Microsoft\Windows\Windows Defender\Windows Defender Scheduled Scan`, Val: "off"},
		{Type: "power", Name: "activescheme", Val: "/import x"},
		{Type: "dns", Name: "{6B2F5D10-1111-4A2B-9C3D-0123456789AB}", Val: "1.1.1.1 & calc"},
		{Type: "mm", Name: "Other", Val: "on"},
		{Type: "surprise", Name: "x"},
	}
	writeLines(t, append(bad, good)...)
	if code := runUndoWorker("20261228-000001-bbbbbb"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	st := readStatus("20261228-000001-bbbbbb")
	if st.Changed != 1 || st.Failed != len(bad) {
		t.Errorf("changed %d failed %d, want 1 and %d: %v", st.Changed, st.Failed, len(bad), st.Errors)
	}
	if v := sysx.RegGet(HKLM, run, "Marker"); v.Exists {
		t.Error("a foreign record was written to the registry")
	}
	if n, _ := sysx.RegGet(HKLM, polWin+`DataCollection`, "AllowTelemetry").DWord(); n != 3 {
		t.Errorf("the real record was not restored: %d", n)
	}
	if journalCount() != len(bad) {
		t.Errorf("refused records should stay on file, have %d", journalCount())
	}
}

// Everything this app can record has to pass its own check.
func TestUndoAcceptsOwnRecords(t *testing.T) {
	reset(t)
	d := scanAll(nil, true)
	g := newUndoGuard(d)
	for _, tw := range d.Tweaks {
		for _, o := range tw.Ops {
			var e JEntry
			switch v := o.(type) {
			case RegOp:
				e = JEntry{Type: "reg", Hive: v.Hive.String(), Path: v.Path, Name: v.Name, Existed: true, Kind: v.Kind, Data: hex.EncodeToString(v.Data)}
			case SvcOp:
				e = JEntry{Type: "svc", Name: v.Name, Start: 2}
			case TaskOp:
				e = JEntry{Type: "task", Name: v.Path, Val: "on"}
			case PowerOp:
				e = JEntry{Type: "power", Name: "activescheme", Val: balancedGUID}
			case HiberOp:
				e = JEntry{Type: "hiber", Name: "hibernate", Val: "on"}
			case MMOp:
				e = JEntry{Type: "mm", Name: "MemoryCompression", Val: "on"}
			default:
				t.Fatalf("%s: new kind of setting %T, teach undoGuard about it", tw.ID, o)
			}
			if err := g.check(e); err != nil {
				t.Errorf("%s: %s: %v", tw.ID, o.Ident(), err)
			}
		}
	}
	for _, it := range d.Startup {
		if err := g.check(JEntry{Type: "reg", Hive: it.approvedHive.String(), Path: it.approvedPath, Name: it.approvedName, Existed: true, Kind: regBinary, Data: "020000000000000000000000"}); err != nil {
			t.Errorf("startup %s: %v", it.Name, err)
		}
	}
	for name, it := range d.Services {
		if err := g.check(JEntry{Type: "svc", Name: name, Start: 2, Delayed: true}); err != nil {
			t.Errorf("service %s: %v", it.Display, err)
		}
	}
	for _, a := range netAdapters() {
		if err := g.check(JEntry{Type: "dns", Name: a.GUID, Val: "192.168.1.1,1.1.1.1", Data: "2606:4700:4700::1111"}); err != nil {
			t.Errorf("dns %s: %v", a.Name, err)
		}
	}
	if err := g.check(JEntry{Type: "task", Name: appExp + `SdbinstMergeDbTask`, Val: "on"}); err != nil {
		t.Errorf("retired task: %v", err)
	}
}
