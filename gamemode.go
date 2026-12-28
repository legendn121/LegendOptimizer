package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Game mode: while a game runs, close the apps you picked (the same way as
// clicking their X), switch to a fast power plan, and put both back when the
// game ends. Nothing is forced shut, so no app loses unsaved work.

type GameModeConfig struct {
	On         bool     `json:"on"`
	Games      []string `json:"games"`      // your own game programs, like "chivalry2.exe"
	Close      []string `json:"close"`      // programs to close while you play, like "opera.exe"
	Power      bool     `json:"power"`      // fast power plan while you play
	Reopen     bool     `json:"reopen"`     // open the closed programs again after
	Fullscreen bool     `json:"fullscreen"` // also count any full-screen program as a game
	Notify     bool     `json:"notify"`     // show a notification when it starts and stops
}

func defaultGameMode() GameModeConfig {
	return GameModeConfig{Power: true, Reopen: true, Fullscreen: true, Notify: true}
}

// knownGames are game programs found by name. Minecraft Java runs as
// javaw.exe, which other apps use too, so it only counts with a Minecraft window.
var knownGames = map[string]string{
	"minecraft.windows.exe": "Minecraft", "robloxplayerbeta.exe": "Roblox", "rocketleague.exe": "Rocket League",
	"fortniteclient-win64-shipping.exe": "Fortnite", "valorant-win64-shipping.exe": "Valorant", "cs2.exe": "Counter-Strike 2",
	"r5apex.exe": "Apex Legends", "r5apex_dx12.exe": "Apex Legends", "gta5.exe": "Grand Theft Auto V", "gta5_enhanced.exe": "Grand Theft Auto V",
	"rdr2.exe": "Red Dead Redemption 2", "eldenring.exe": "Elden Ring", "overwatch.exe": "Overwatch 2", "marvel-win64-shipping.exe": "Marvel Rivals",
	"cod.exe": "Call of Duty", "chivalry2-win64-shipping.exe": "Chivalry 2", "terraria.exe": "Terraria", "stardew valley.exe": "Stardew Valley",
	"dota2.exe": "Dota 2", "destiny2.exe": "Destiny 2", "league of legends.exe": "League of Legends", "fallguys_client_game.exe": "Fall Guys",
	"tslgame.exe": "PUBG", "rainbowsix.exe": "Rainbow Six Siege", "deadbydaylight-win64-shipping.exe": "Dead by Daylight",
	"palworld-win64-shipping.exe": "Palworld", "helldivers2.exe": "Helldivers 2", "cyberpunk2077.exe": "Cyberpunk 2077",
	"bg3.exe": "Baldur's Gate 3", "bg3_dx11.exe": "Baldur's Gate 3", "forzahorizon5.exe": "Forza Horizon 5", "warframe.x64.exe": "Warframe",
	"amongus.exe": "Among Us", "geometrydash.exe": "Geometry Dash", "lethal company.exe": "Lethal Company", "repo.exe": "R.E.P.O.",
	"discovery.exe": "The Finals", "deadlock.exe": "Deadlock", "project8.exe": "Deadlock", "hollow_knight.exe": "Hollow Knight",
}

// Programs that are never treated as a game, even full screen: browsers,
// video players and Windows itself.
var notGames = toSet("chrome.exe", "msedge.exe", "firefox.exe", "opera.exe", "opera_gx.exe", "brave.exe", "vivaldi.exe",
	"vlc.exe", "mpc-hc64.exe", "potplayermini64.exe", "wmplayer.exe", "video.ui.exe", "microsoft.media.player.exe",
	"explorer.exe", "applicationframehost.exe", "powerpnt.exe", "obs64.exe", "discord.exe", "spotify.exe",
	"legend optimizer.exe", "legend presence.exe", "discord status.exe")

// Never closed by game mode, whatever the list says.
var neverClose = toSet("explorer.exe", "dwm.exe", "csrss.exe", "winlogon.exe", "lsass.exe", "svchost.exe", "services.exe",
	"legend optimizer.exe", "conhost.exe", "ctfmon.exe", "sihost.exe", "taskhostw.exe", "audiodg.exe")

type gmProc struct {
	PID   int
	Name  string // lower case, like "opera.exe"
	Title string // the main window title, if it has one
}

// gmSys is what game mode needs from Windows.
type gmSys interface {
	Procs() []gmProc
	FullscreenPID() int            // the program in front if it is full screen, else 0
	CloseWindows(pid int) int      // asks a program's windows to close; returns how many
	End(pid int) bool              // stops a program without asking it
	Path(pid int) string           // the program file, so it can be opened again
	Start(path string) error       // opens a program again
	Memory() (float64, float64)    // total and used MB
	PowerActive() (string, string) // GUID and name of the power plan in use
	PowerSet(guid string) error
	PowerFast() string // GUID of the fastest plan on this PC, or ""
}

type gmClosed struct {
	Name string `json:"name"`
	Path string `json:"-"`
}

type GameModeStatus struct {
	On      bool           `json:"on"`
	Playing string         `json:"playing,omitempty"` // the game, while game mode is active
	Since   string         `json:"since,omitempty"`
	Closed  []gmClosed     `json:"closed,omitempty"`
	FreedMB float64        `json:"freedMb"`
	Power   string         `json:"power,omitempty"` // the fast plan's name, while it is on
	Last    string         `json:"last,omitempty"`  // what happened last, in words
	Config  GameModeConfig `json:"config"`
}

type GameMode struct {
	mu       sync.Mutex
	sys      gmSys
	cfg      GameModeConfig
	gamePID  int
	gameName string
	since    time.Time
	closed   []gmClosed
	prevPlan string
	fastName string
	freed    float64
	last     string
	missing  int
	notify   func(title, text string)
	onChange func()

	statePath string // where to note what has to be put back, "" to not keep a note
}

// gmNote is what game mode has to put back, kept in a file while a game runs.
// If the app or the PC stops half way, the next start reads it.
type gmNote struct {
	Game     string    `json:"game"`
	Since    time.Time `json:"since"`
	Closed   []gmApp   `json:"closed,omitempty"`
	PrevPlan string    `json:"prevPlan,omitempty"`
	FastPlan string    `json:"fastPlan,omitempty"`
}

type gmApp struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func (g *GameMode) writeNote(n gmNote) {
	if g.statePath != "" {
		_ = writeJSONAtomic(g.statePath, n)
	}
}

func (g *GameMode) dropNote() {
	if g.statePath != "" {
		_ = os.Remove(g.statePath)
	}
}

// Recover deals with a note left by a copy that never got to put things back.
// If the game is still running, game mode carries on from there. If not, the
// old power plan comes back, unless you picked another one in the meantime.
func (g *GameMode) Recover() {
	if g.statePath == "" {
		return
	}
	b, err := os.ReadFile(g.statePath)
	if err != nil {
		return
	}
	var n gmNote
	if json.Unmarshal(b, &n) != nil {
		g.dropNote()
		return
	}
	active, activeName := g.sys.PowerActive()
	if active != "" && !strings.EqualFold(active, n.FastPlan) {
		n.PrevPlan = ""
	}
	cfg := g.Config()
	pid := 0
	if cfg.On {
		pid, _ = g.findGame(g.sys.Procs(), cfg)
	}
	if pid == 0 {
		// Programs closed for the game are not opened again: it may be days later.
		n.Closed = nil
		if n.PrevPlan == "" {
			g.dropNote()
			return
		}
	}
	g.mu.Lock()
	g.gamePID, g.gameName, g.since, g.prevPlan, g.closed, g.missing = pid, n.Game, n.Since, n.PrevPlan, nil, 0
	for _, c := range n.Closed {
		g.closed = append(g.closed, gmClosed{Name: c.Name, Path: c.Path})
	}
	if n.PrevPlan != "" {
		g.fastName = activeName
	}
	if pid == 0 {
		g.gamePID = -1 // so that stop runs
	}
	g.mu.Unlock()
	if pid == 0 {
		g.stop("")
	}
}

const highPerfGUID = "8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c"

// fastPlan is the fastest power plan this PC already has: Ultimate
// Performance, then High performance. Game mode never makes a new plan.
func fastPlan() string {
	list, _, err := sysx.PowerList()
	if err != nil {
		return ""
	}
	for _, p := range list {
		if p.ultimate() {
			return p.GUID
		}
	}
	for _, p := range list {
		if strings.EqualFold(p.GUID, highPerfGUID) || strings.EqualFold(p.Name, "High performance") {
			return p.GUID
		}
	}
	return ""
}

func newGameMode(sys gmSys, cfg GameModeConfig) *GameMode {
	cfg.Games, cfg.Close = cleanList(cfg.Games, 40), cleanList(cfg.Close, 40)
	return &GameMode{sys: sys, cfg: cfg}
}

func cleanExe(s string) string {
	s = strings.ToLower(strings.TrimSpace(filepath.Base(strings.Trim(strings.TrimSpace(s), `"`))))
	if s == "" || s == "." {
		return ""
	}
	if !strings.HasSuffix(s, ".exe") {
		s += ".exe"
	}
	return s
}

func cleanList(in []string, max int) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range in {
		x = cleanExe(x)
		if x == "" || seen[x] || len(x) > 80 || len(out) >= max {
			continue
		}
		seen[x] = true
		out = append(out, x)
	}
	sort.Strings(out)
	return out
}

func (g *GameMode) SetConfig(c GameModeConfig) {
	c.Games = cleanList(c.Games, 40)
	c.Close = cleanList(c.Close, 40)
	g.mu.Lock()
	wasOn := g.cfg.On
	g.cfg = c
	active := g.gamePID != 0
	g.mu.Unlock()
	if wasOn && !c.On && active {
		g.stop("Game mode was turned off")
	}
}

func (g *GameMode) Config() GameModeConfig {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.cfg
}

func (g *GameMode) Status() GameModeStatus {
	g.mu.Lock()
	defer g.mu.Unlock()
	st := GameModeStatus{On: g.cfg.On, Last: g.last, Config: g.cfg, FreedMB: g.freed}
	if g.gamePID != 0 {
		st.Playing, st.Since, st.Closed, st.Power = g.gameName, g.since.Format(time.RFC3339), g.closed, g.fastName
	}
	return st
}

// findGame returns the game that is running, if any.
func (g *GameMode) findGame(procs []gmProc, cfg GameModeConfig) (int, string) {
	mine := toSet(cfg.Games...)
	for _, p := range procs {
		if mine[p.Name] {
			return p.PID, gameTitle(p)
		}
	}
	for _, p := range procs {
		if n, ok := knownGames[p.Name]; ok {
			return p.PID, n
		}
		if (p.Name == "javaw.exe" || p.Name == "java.exe") && strings.Contains(strings.ToLower(p.Title), "minecraft") {
			return p.PID, "Minecraft"
		}
	}
	if cfg.Fullscreen {
		if pid := g.sys.FullscreenPID(); pid != 0 {
			for _, p := range procs {
				if p.PID == pid && !notGames[p.Name] && !toSet(cfg.Close...)[p.Name] {
					return p.PID, gameTitle(p)
				}
			}
		}
	}
	return 0, ""
}

func gameTitle(p gmProc) string {
	if n, ok := knownGames[p.Name]; ok {
		return n
	}
	if t := strings.TrimSpace(p.Title); t != "" {
		return clipText(t, 40)
	}
	return strings.TrimSuffix(p.Name, ".exe")
}

func clipText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// Tick checks once. The watcher calls it every few seconds.
func (g *GameMode) Tick() {
	g.mu.Lock()
	cfg, pid := g.cfg, g.gamePID
	g.mu.Unlock()
	if !cfg.On {
		return
	}
	procs := g.sys.Procs()
	if pid != 0 {
		alive := false
		for _, p := range procs {
			if p.PID == pid {
				alive = true
				break
			}
		}
		g.mu.Lock()
		if alive {
			g.missing = 0
		} else {
			g.missing++
		}
		gone := g.missing >= 2 // a game can restart its process while loading
		g.mu.Unlock()
		if gone {
			g.stop("")
		}
		return
	}
	if gp, name := g.findGame(procs, cfg); gp != 0 {
		g.start(gp, name, procs, cfg)
	}
}

// prettyExe turns "opera_gx.exe" into "Opera gx" for messages.
func prettyExe(name string) string {
	n := strings.ReplaceAll(strings.TrimSuffix(name, ".exe"), "_", " ")
	if n == "" {
		return name
	}
	return strings.ToUpper(n[:1]) + n[1:]
}

func joinNames(c []gmClosed) string {
	var n []string
	for _, x := range c {
		n = append(n, prettyExe(x.Name))
	}
	switch len(n) {
	case 0:
		return ""
	case 1:
		return n[0]
	}
	return tr("{0} and {1}", strings.Join(n[:len(n)-1], ", "), n[len(n)-1])
}

func (g *GameMode) start(pid int, name string, procs []gmProc, cfg GameModeConfig) {
	_, usedBefore := g.sys.Memory()
	var closed []gmClosed
	want := toSet(cfg.Close...)
	done := map[string]bool{}
	for _, p := range procs {
		if !want[p.Name] || neverClose[p.Name] || p.PID == pid {
			continue
		}
		if g.sys.CloseWindows(p.PID) > 0 && !done[p.Name] {
			done[p.Name] = true
			closed = append(closed, gmClosed{Name: p.Name, Path: g.sys.Path(p.PID)})
		}
	}
	prev, fastName := "", ""
	note := gmNote{Game: name, Since: time.Now()}
	for _, c := range closed {
		note.Closed = append(note.Closed, gmApp{Name: c.Name, Path: c.Path})
	}
	if cfg.Power {
		if fast := g.sys.PowerFast(); fast != "" {
			cur, _ := g.sys.PowerActive()
			if cur != "" && !strings.EqualFold(cur, fast) {
				note.PrevPlan, note.FastPlan = cur, fast
				g.writeNote(note) // before the change, so it can always be put back
				if g.sys.PowerSet(fast) == nil {
					prev = cur
					_, fastName = g.sys.PowerActive()
				} else {
					note.PrevPlan, note.FastPlan = "", ""
				}
			}
		}
	}
	if len(note.Closed) > 0 || note.PrevPlan != "" {
		g.writeNote(note)
	} else {
		g.dropNote()
	}
	g.mu.Lock()
	g.gamePID, g.gameName, g.since, g.closed, g.prevPlan, g.fastName, g.missing, g.freed = pid, name, time.Now(), closed, prev, fastName, 0, 0
	g.last = "Started for " + name
	notify, onChange := g.notify, g.onChange
	g.mu.Unlock()
	if onChange != nil {
		onChange()
	}
	// Give the closed programs a few seconds to let go of their memory, then say what changed.
	go func() {
		if len(closed) > 0 {
			time.Sleep(6 * time.Second)
		}
		_, usedAfter := g.sys.Memory()
		freed := usedBefore - usedAfter
		if freed < 0 {
			freed = 0
		}
		g.mu.Lock()
		if g.gamePID == pid {
			g.freed = freed
		}
		g.mu.Unlock()
		if notify == nil || !cfg.Notify {
			return
		}
		parts := []string{tr("Playing {0}.", name)}
		switch {
		case len(closed) > 0 && freed >= 100:
			parts = append(parts, tr("Closed {0}, {1} of memory back.", joinNames(closed), gb1(freed)))
		case len(closed) > 0:
			parts = append(parts, tr("Closed {0}.", joinNames(closed)))
		}
		if fastName != "" {
			parts = append(parts, tr("Power plan: {0}.", fastName))
		}
		notify(tr("Game mode is on"), strings.Join(parts, " "))
	}()
}

// stop puts everything back. why is shown instead of the usual message.
func (g *GameMode) stop(why string) {
	g.mu.Lock()
	if g.gamePID == 0 {
		g.mu.Unlock()
		return
	}
	cfg, name, closed, prev := g.cfg, g.gameName, g.closed, g.prevPlan
	g.gamePID, g.gameName, g.closed, g.prevPlan, g.fastName, g.missing, g.freed = 0, "", nil, "", "", 0, 0
	notify, onChange := g.notify, g.onChange
	g.mu.Unlock()

	planBack := ""
	if prev != "" && g.sys.PowerSet(prev) == nil {
		_, planBack = g.sys.PowerActive()
	}
	var reopened []gmClosed
	if cfg.Reopen {
		running := map[string]bool{}
		for _, p := range g.sys.Procs() {
			running[p.Name] = true
		}
		for _, c := range closed {
			if c.Path != "" && !running[c.Name] && g.sys.Start(c.Path) == nil {
				reopened = append(reopened, c)
			}
		}
	}
	g.dropNote()
	parts := []string{tr("{0} closed.", name)}
	if why != "" {
		parts[0] = tr(why) + "."
	}
	if len(reopened) > 0 {
		parts = append(parts, tr("Opened {0} again.", joinNames(reopened)))
	}
	if planBack != "" {
		parts = append(parts, tr("Power plan back to {0}.", planBack))
	}
	text := strings.Join(parts, " ")
	g.mu.Lock()
	g.last = "Stopped after " + name
	g.mu.Unlock()
	if onChange != nil {
		onChange()
	}
	if notify != nil && cfg.Notify {
		notify(tr("Game mode is off"), text)
	}
}

// Stop ends game mode now (when the app quits), putting everything back.
func (g *GameMode) Stop() { g.stop("Legend Optimizer closed") }

// Run checks every few seconds until quit is closed.
func (g *GameMode) Run(quit <-chan struct{}) {
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-quit:
			return
		case <-t.C:
			g.Tick()
		}
	}
}

// Running lists programs with a window, for picking what to close or which
// program is a game.
func (g *GameMode) Running() []map[string]string {
	seen := map[string]bool{}
	var out []map[string]string
	for _, p := range g.sys.Procs() {
		if p.Title == "" || seen[p.Name] || neverClose[p.Name] {
			continue
		}
		seen[p.Name] = true
		out = append(out, map[string]string{"name": p.Name, "title": clipText(p.Title, 60)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["name"] < out[j]["name"] })
	return out
}

func readGameModeConfig() GameModeConfig {
	c := defaultGameMode()
	prefsMu.Lock()
	m := readPrefs()
	prefsMu.Unlock()
	if raw, ok := m["gameMode"]; ok {
		_ = json.Unmarshal(raw, &c)
	}
	return c
}
