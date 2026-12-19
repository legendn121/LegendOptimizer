package main

import (
	"encoding/binary"
	"math/rand"
	"strings"
	"testing"
	"unicode/utf16"
)

type tproc struct {
	pid, ppid int
	name      string
	priv      uint64
}

func wide(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, len(u)*2)
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[i*2:], c)
	}
	return b
}

// buildProcBuf lays out entries the way Windows does on 64-bit: a 0x100 byte
// header, room for threads, and names stored later in the same buffer.
func buildProcBuf(base uint64, procs []tproc) []byte {
	const entry = 0x100 + 0x50*3
	buf := make([]byte, entry*len(procs)+4096)
	strAt := entry * len(procs)
	for i, p := range procs {
		o := i * entry
		next := uint32(entry)
		if i == len(procs)-1 {
			next = 0
		}
		binary.LittleEndian.PutUint32(buf[o+spiNext:], next)
		binary.LittleEndian.PutUint64(buf[o+spiWSPriv:], p.priv)
		w := wide(p.name)
		binary.LittleEndian.PutUint16(buf[o+spiNameLen:], uint16(len(w)))
		binary.LittleEndian.PutUint16(buf[o+spiNameLen+2:], uint16(len(w)))
		if len(w) > 0 {
			copy(buf[strAt:], w)
			binary.LittleEndian.PutUint64(buf[o+spiNamePtr:], base+uint64(strAt))
			strAt += len(w) + 2
		}
		binary.LittleEndian.PutUint64(buf[o+spiPID:], uint64(p.pid))
		binary.LittleEndian.PutUint64(buf[o+spiPPID:], uint64(p.ppid))
	}
	return buf
}

func TestParseProcesses(t *testing.T) {
	base := uint64(0x7ff600001000)
	in := []tproc{
		{0, 0, "", 0},
		{4, 0, "System", 200 << 10},
		{412, 4, "Registry", 52 << 20},
		{900, 700, "svchost.exe", 11 << 20},
		{4242, 100, "PC-Optimizer.exe", 24 << 20},
		{5000, 4242, "msedge.EXE", 80 << 20},
		{5100, 1, "Ünïcode Tool.exe", 3 << 20},
	}
	got, err := parseProcesses(buildProcBuf(base, in), base)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(in) {
		t.Fatalf("got %d entries, want %d", len(got), len(in))
	}
	want := []string{"Idle", "System", "Registry", "svchost", "PC-Optimizer", "msedge", "Ünïcode Tool"}
	for i, w := range want {
		if got[i].Name != w {
			t.Errorf("entry %d name %q, want %q", i, got[i].Name, w)
		}
		if got[i].PID != in[i].pid || got[i].PPID != in[i].ppid || got[i].PrivBytes != in[i].priv {
			t.Errorf("entry %d numbers wrong: %+v", i, got[i])
		}
	}
}

func TestParseProcessesNeverPanicsOnDamage(t *testing.T) {
	base := uint64(0x10000)
	good := buildProcBuf(base, []tproc{{4, 0, "System", 1 << 20}, {10, 4, "a.exe", 2 << 20}, {11, 4, "b.exe", 3 << 20}})
	r := rand.New(rand.NewSource(7))
	for i := 0; i < 5000; i++ {
		b := append([]byte(nil), good...)
		for k := 0; k < 1+r.Intn(8); k++ {
			b[r.Intn(len(b))] = byte(r.Intn(256))
		}
		if r.Intn(3) == 0 {
			b = b[:r.Intn(len(b))]
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("panic on damaged input: %v", p)
				}
			}()
			_, _ = parseProcesses(b, base)
		}()
	}
}

func TestParseServices(t *testing.T) {
	base := uint64(0x500000)
	type ts struct {
		name, disp string
		state, pid uint32
	}
	in := []ts{{"RpcSs", "Remote Procedure Call (RPC)", 4, 1204}, {"Spooler", "Print Spooler", 1, 0}, {"WSearch", "Windows Search", 4, 9000}}
	buf := make([]byte, len(in)*essStride+4096)
	at := len(in) * essStride
	for i, s := range in {
		o := i * essStride
		n, d := wide(s.name), wide(s.disp)
		copy(buf[at:], n)
		binary.LittleEndian.PutUint64(buf[o:], base+uint64(at))
		at += len(n) + 2
		copy(buf[at:], d)
		binary.LittleEndian.PutUint64(buf[o+8:], base+uint64(at))
		at += len(d) + 2
		binary.LittleEndian.PutUint32(buf[o+16:], 0x20)
		binary.LittleEndian.PutUint32(buf[o+essState:], s.state)
		binary.LittleEndian.PutUint32(buf[o+essPID:], s.pid)
	}
	got, err := parseServices(buf, base, len(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Name != "RpcSs" || got[0].State != "Running" || got[0].PID != 1204 ||
		got[1].State != "Stopped" || got[2].Display != "Windows Search" {
		t.Fatalf("unexpected: %+v", got)
	}
	r := rand.New(rand.NewSource(3))
	for i := 0; i < 3000; i++ {
		b := append([]byte(nil), buf...)
		for k := 0; k < 1+r.Intn(8); k++ {
			b[r.Intn(len(b))] = byte(r.Intn(256))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("panic on damaged input: %v", p)
				}
			}()
			_, _ = parseServices(b, base, 3)
			_, _ = parseServices(b, base, r.Intn(100000))
		}()
	}
}

// The scripts are handed to PowerShell on the command line, so they must be
// plain ASCII on one line with no double quotes.
func TestScriptsAreSafeForCommandLine(t *testing.T) {
	for name, s := range map[string]string{
		"snapshot":       psSnapshotScript,
		"restore":        restoreScript(false),
		"restore+enable": restoreScript(true),
	} {
		if strings.ContainsAny(s, "\"\r\n") {
			t.Errorf("%s has a double quote or line break", name)
		}
		for _, c := range s {
			if c > 126 || (c < 32) {
				t.Errorf("%s has a non-ASCII or control character %q", name, c)
				break
			}
		}
		if len(s) > 6000 {
			t.Errorf("%s is too long for a command line (%d)", name, len(s))
		}
		if strings.Count(s, "{") != strings.Count(s, "}") || strings.Count(s, "(") != strings.Count(s, ")") {
			t.Errorf("%s has unbalanced brackets", name)
		}
	}
}

func TestBriefHelpersAreLeftOut(t *testing.T) {
	procs := []RawProc{
		{PID: 4, PPID: 0, Name: "System"},
		{PID: 100, PPID: 4, Name: "PC-Optimizer"},
		{PID: 200, PPID: 100, Name: "powershell"},
		{PID: 201, PPID: 200, Name: "conhost"},
		{PID: 300, PPID: 100, Name: "msedge"},
		{PID: 301, PPID: 300, Name: "msedge#1"},
		{PID: 400, PPID: 4, Name: "powershell"}, // somebody else's PowerShell stays counted
	}
	skip := briefHelpers(procs, []int{100, 300})
	if !skip[200] || !skip[201] {
		t.Errorf("own PowerShell and its console were not skipped: %v", skip)
	}
	if skip[300] || skip[301] || skip[100] || skip[400] {
		t.Errorf("skipped too much: %v", skip)
	}
}
