package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type testGameSys struct {
	mu      sync.Mutex
	procs   []gmProc
	closed  []int
	started []string
	plan    string
	full    int
}

func (t *testGameSys) Procs() []gmProc {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]gmProc(nil), t.procs...)
}
func (t *testGameSys) FullscreenPID() int { return t.full }
func (t *testGameSys) CloseWindows(pid int) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i, p := range t.procs {
		if p.PID == pid {
			t.closed = append(t.closed, pid)
			t.procs = append(t.procs[:i], t.procs[i+1:]...)
			return 1
		}
	}
	return 0
}
func (t *testGameSys) Path(pid int) string        { return `C:\Apps\x.exe` }
func (t *testGameSys) Start(p string) error       { t.started = append(t.started, p); return nil }
func (t *testGameSys) Memory() (float64, float64) { return 16000, 8000 }
func (t *testGameSys) PowerActive() (string, string) {
	if t.plan == highPerfGUID {
		return t.plan, "High performance"
	}
	return t.plan, "Balanced"
}
func (t *testGameSys) PowerSet(g string) error { t.plan = g; return nil }
func (t *testGameSys) PowerFast() string       { return highPerfGUID }

func TestGameMode(t *testing.T) {
	ts := &testGameSys{plan: balancedGUID, procs: []gmProc{{1, "opera.exe", "YouTube"}, {2, "medal.exe", "Medal"}, {3, "discord.exe", "Discord"}}}
	var notes []string
	g := newGameMode(ts, GameModeConfig{On: true, Close: []string{"Opera", "medal.exe", "explorer.exe"}, Power: true, Reopen: true, Notify: true})
	g.notify = func(a, b string) { notes = append(notes, a+": "+b) }
	g.Tick()
	if st := g.Status(); st.Playing != "" {
		t.Fatalf("no game yet, got %q", st.Playing)
	}
	ts.mu.Lock()
	ts.procs = append(ts.procs, gmProc{9, "javaw.exe", "Minecraft* 1.21.11 - Multiplayer"})
	ts.mu.Unlock()
	g.Tick()
	st := g.Status()
	if st.Playing != "Minecraft" || len(st.Closed) != 2 || ts.plan != highPerfGUID || st.Power != "High performance" {
		t.Fatalf("start: %+v plan %s", st, ts.plan)
	}
	// the game exits: two missed checks end game mode
	ts.mu.Lock()
	ts.procs = ts.procs[:1]
	ts.mu.Unlock()
	g.Tick()
	if g.Status().Playing == "" {
		t.Fatal("ended after one missed check")
	}
	g.Tick()
	if g.Status().Playing != "" || ts.plan != balancedGUID || len(ts.started) != 2 {
		t.Fatalf("stop: %+v plan %s started %v", g.Status(), ts.plan, ts.started)
	}
	found := false
	for _, n := range notes {
		if strings.Contains(n, "Opened Opera and Medal again") && strings.Contains(n, "Balanced") {
			found = true
		}
	}
	if !found {
		t.Fatalf("notes: %v", notes)
	}
	// a browser in full screen is not a game
	ts.full = 3
	ts.procs = []gmProc{{3, "chrome.exe", "Video"}}
	g.Tick()
	if g.Status().Playing != "" {
		t.Fatal("full-screen browser counted as a game")
	}
}

func TestCheckupScore(t *testing.T) {
	c := scoreCheckup(checkInput{TotalMB: 16384, UsedMB: 6000, Startup: 3, UptimeSec: 3600, FreeGB: 200, DiskGB: 500})
	if c.Score != 100 || c.Grade != "Great" || c.Verdict != "Nothing is slowing it down" {
		t.Fatalf("healthy: %+v", c)
	}
	c = scoreCheckup(checkInput{TotalMB: 16384, UsedMB: 15500, Startup: 12, UptimeSec: 9 * 86400, FreeGB: 20, DiskGB: 500})
	if c.Score >= 50 || c.Grade != "Struggling" || c.Reasons[0].Good {
		t.Fatalf("busy: %+v", c)
	}
	t.Logf("busy PC: %d %s, %s", c.Score, c.Grade, c.Verdict)
}

func (t *testGameSys) End(pid int) bool { return t.CloseWindows(pid) == 1 }

func TestCloseApps(t *testing.T) {
	sys := &testGameSys{procs: []gmProc{{1, "opera.exe", "Opera"}, {2, "explorer.exe", "Files"}, {3, "steam.exe", ""}, {4, "nvcontainer.exe", ""}}}
	g := &GameMode{sys: sys}
	got := g.openApps([]ProcGroup{{Name: "opera", MB: 400}, {Name: "steam", MB: 900}})
	if len(got) != 2 || got[0].Name != "steam.exe" || got[1].MB != 400 {
		t.Fatalf("open apps: %+v", got)
	}
	r := g.closeApps([]string{"Opera.exe", "explorer.exe"}, false, time.Second)
	if len(r.Still) != 0 || len(sys.closed) != 1 || sys.closed[0] != 1 {
		t.Errorf("closed %v, still %v", sys.closed, r.Still)
	}
}

func TestCheckupNamesTheProblem(t *testing.T) {
	c := scoreCheckup(checkInput{TotalMB: 16384, UsedMB: 6000, Startup: 2, FreeGB: 60, DiskGB: 500,
		Warn: []AuditItem{{Title: "Memory compression is off", Fix: "fix-mm-on", Label: "Turn it back on"}}})
	found := false
	for _, r := range c.Reasons {
		found = found || r.Text == "Memory compression is off" && r.Fix == "fix-mm-on"
		if !r.Good && r.Label == "" {
			t.Errorf("no button for %q", r.Text)
		}
	}
	if !found {
		t.Errorf("reasons: %+v", c.Reasons)
	}
}

// The app is killed while a game runs. The next start has to sort it out.
func TestGameModeRecover(t *testing.T) {
	cfg := GameModeConfig{On: true, Close: []string{"opera.exe"}, Power: true, Reopen: true}
	game := gmProc{9, "javaw.exe", "Minecraft 1.21.11"}
	begin := func(t *testing.T) (*testGameSys, string) {
		ts := &testGameSys{plan: balancedGUID, procs: []gmProc{{1, "opera.exe", "YouTube"}, game}}
		g := newGameMode(ts, cfg)
		g.statePath = filepath.Join(t.TempDir(), "game-mode.json")
		g.Tick()
		if ts.plan != highPerfGUID || len(ts.closed) != 1 {
			t.Fatalf("did not start: %+v", ts)
		}
		if _, err := os.Stat(g.statePath); err != nil {
			t.Fatal("no note was kept")
		}
		return ts, g.statePath // g is dropped here, like a killed app
	}
	again := func(ts *testGameSys, path string) *GameMode {
		g := newGameMode(ts, cfg)
		g.statePath = path
		g.Recover()
		return g
	}
	gone := func(t *testing.T, path string) {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Error("the note was not removed")
		}
	}

	t.Run("game over", func(t *testing.T) {
		ts, p := begin(t)
		ts.procs = nil
		g := again(ts, p)
		if ts.plan != balancedGUID || len(ts.started) != 0 || g.Status().Playing != "" {
			t.Errorf("plan %s started %v status %+v", ts.plan, ts.started, g.Status())
		}
		gone(t, p)
	})
	t.Run("still playing", func(t *testing.T) {
		ts, p := begin(t)
		g := again(ts, p)
		if g.Status().Playing != "Minecraft" || ts.plan != highPerfGUID {
			t.Fatalf("did not carry on: %+v", g.Status())
		}
		ts.procs = nil
		g.Tick()
		g.Tick()
		if ts.plan != balancedGUID || len(ts.started) != 1 {
			t.Errorf("plan %s started %v", ts.plan, ts.started)
		}
		gone(t, p)
	})
	t.Run("plan changed by hand since", func(t *testing.T) {
		ts, p := begin(t)
		ts.procs, ts.plan = nil, "a1841308-3541-4fab-bc81-f71556f20b4a"
		again(ts, p)
		if ts.plan != "a1841308-3541-4fab-bc81-f71556f20b4a" {
			t.Errorf("your own choice was overwritten with %s", ts.plan)
		}
		gone(t, p)
	})
	t.Run("damaged note", func(t *testing.T) {
		ts, p := begin(t)
		ts.procs = nil
		_ = os.WriteFile(p, make([]byte, 40), 0o644)
		again(ts, p)
		gone(t, p)
	})
}
