//go:build !windows

package main

import (
	"os"
	"strings"
	"sync"
)

// Outside Windows, game mode works on a pretend list of programs, for testing
// the app: PCOPT_FAKE_PROCS="opera.exe:Opera,cs2.exe:Counter-Strike 2".
type fakeGameSys struct {
	mu     sync.Mutex
	closed map[string]bool
	plan   string
}

func (f *fakeGameSys) Procs() []gmProc {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []gmProc
	for i, part := range strings.Split(os.Getenv("PCOPT_FAKE_PROCS"), ",") {
		name, title, _ := strings.Cut(strings.TrimSpace(part), ":")
		if name == "" || f.closed[strings.ToLower(name)] {
			continue
		}
		out = append(out, gmProc{PID: 1000 + i, Name: strings.ToLower(name), Title: title})
	}
	return out
}
func (f *fakeGameSys) FullscreenPID() int { return 0 }
func (f *fakeGameSys) End(pid int) bool   { return f.shut(pid) }

// CloseWindows pretends that Discord only hides in the tray, like the real one.
func (f *fakeGameSys) CloseWindows(pid int) int {
	for _, p := range f.Procs() {
		if p.PID == pid && p.Name == "discord.exe" {
			return 1
		}
	}
	if f.shut(pid) {
		return 1
	}
	return 0
}
func (f *fakeGameSys) shut(pid int) bool {
	for _, p := range f.Procs() {
		if p.PID == pid {
			f.mu.Lock()
			if f.closed == nil {
				f.closed = map[string]bool{}
			}
			f.closed[p.Name] = true
			f.mu.Unlock()
			return true
		}
	}
	return false
}
func (f *fakeGameSys) Path(pid int) string { return "/fake/" }
func (f *fakeGameSys) Start(path string) error {
	f.mu.Lock()
	f.closed = nil
	f.mu.Unlock()
	return nil
}
func (f *fakeGameSys) Memory() (float64, float64) {
	total, avail, _ := sysx.Memory()
	return total, total - avail
}
func (f *fakeGameSys) PowerActive() (string, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.plan == "" {
		f.plan = balancedGUID
	}
	if f.plan == balancedGUID {
		return f.plan, "Balanced"
	}
	return f.plan, "High performance"
}
func (f *fakeGameSys) PowerSet(guid string) error {
	f.mu.Lock()
	f.plan = guid
	f.mu.Unlock()
	return nil
}
func (f *fakeGameSys) PowerFast() string { return highPerfGUID }

func newGameSys() gmSys { return &fakeGameSys{} }
