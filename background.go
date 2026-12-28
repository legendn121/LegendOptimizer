package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Running in the background: the tray icon, game mode, the health check
// notification, and opening a window onto a copy that is already running.

const autoRunKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const autoRunName = "Legend Optimizer"

// prefString reads a text choice, like the language.
func prefString(key string) string {
	prefsMu.Lock()
	m := readPrefs()
	prefsMu.Unlock()
	var v string
	if raw, ok := m[key]; ok && json.Unmarshal(raw, &v) == nil {
		return v
	}
	return ""
}

func prefBool(key string, def bool) bool {
	prefsMu.Lock()
	m := readPrefs()
	prefsMu.Unlock()
	var v bool
	if raw, ok := m[key]; ok && json.Unmarshal(raw, &v) == nil {
		return v
	}
	return def
}

type instanceInfo struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

// instancePath holds the address and key of the copy that is running. It is
// kept with the account's own files so nobody else on this PC can use the key.
func instancePath() string { return userPath("instance.json") }

func writeInstance(port int, token string) {
	b, _ := json.Marshal(instanceInfo{port, token})
	_ = os.MkdirAll(filepath.Dir(instancePath()), 0o755)
	_ = os.WriteFile(instancePath(), b, 0o600)
	_ = os.Remove(dataPath("instance.json")) // where 1.3.0 and older kept it
}

// openExisting opens a window onto the copy that is already running.
func openExisting() bool {
	var in instanceInfo
	b, err := os.ReadFile(instancePath())
	if err != nil || json.Unmarshal(b, &in) != nil || in.Port == 0 {
		return false
	}
	_, _, gone, err := openAppWindow(fmt.Sprintf("http://127.0.0.1:%d/?t=%s", in.Port, in.Token))
	if err != nil {
		return false
	}
	if gone != nil {
		<-gone
	}
	return true
}

// setAutostart starts the app in the tray when you sign in to Windows.
func setAutostart(on bool) error {
	if !on {
		return sysx.RegDelete(HKCU, autoRunKey, autoRunName)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return sysx.RegSet(HKCU, autoRunKey, autoRunName, regSZ, utf16Bytes(`"`+exe+`" --tray`))
}

func autostartOn() bool {
	v, ok := sysx.RegGet(HKCU, autoRunKey, autoRunName).Str()
	return ok && strings.Contains(strings.ToLower(v), "--tray")
}

func (s *Server) stop() { s.quitOnce.Do(func() { close(s.quit) }) }

const (
	tmOpen   = 1
	tmGame   = 2
	tmHealth = 3
	tmQuit   = 4
)

func (s *Server) trayMenu() []TrayItem {
	st := s.gm.Status()
	game := tr("Game mode")
	if st.Playing != "" {
		game = tr("Game mode (playing {0})", clipText(st.Playing, 24))
	}
	return []TrayItem{
		{ID: tmOpen, Text: tr("Open Legend Optimizer")},
		{Sep: true},
		{ID: tmGame, Text: game, Checked: st.On},
		{ID: tmHealth, Text: tr("Check my PC now")},
		{Sep: true},
		{ID: tmQuit, Text: tr("Quit")},
	}
}

func (s *Server) trayPick(id int) {
	switch id {
	case tmOpen:
		FocusOrOpen("Legend Optimizer")
	case tmGame:
		c := s.gm.Config()
		c.On = !c.On
		s.gm.SetConfig(c)
		savePref("gameMode", c)
		if c.On {
			s.trayNotify(tr("Game mode is on"), tr("It starts by itself when you open a game. Pick what it closes on the Game mode page."))
		}
	case tmHealth:
		go s.backgroundCheck(true)
	case tmQuit:
		s.stop()
	}
}

func savePref(key string, v any) {
	raw, _ := json.Marshal(v)
	prefsMu.Lock()
	defer prefsMu.Unlock()
	m := readPrefs()
	m[key] = raw
	writePrefsLocked(m)
}

func (s *Server) trayNotify(title, text string) {
	s.mu.Lock()
	t := s.tray
	s.mu.Unlock()
	t.Notify(title, text)
}

func (s *Server) startTray() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tray != nil {
		return
	}
	s.tray = StartTray("LegendOptimizerTray", "Legend Optimizer", &Tray{Menu: s.trayMenu, OnPick: s.trayPick, OnClick: func() { FocusOrOpen("Legend Optimizer") }})
}

func (s *Server) stopTray() {
	s.mu.Lock()
	t := s.tray
	s.tray = nil
	s.mu.Unlock()
	t.Close()
}

// backgroundCheck scans the PC without a window and shows the checkup as a
// notification. always shows it even if notifications at start are off.
func (s *Server) backgroundCheck(always bool) {
	d := s.scanNow()
	if c := d.Result.Checkup; c != nil && (always || prefBool("healthNotify", true)) {
		s.trayNotify(healthTitle(c), checkupLine(c, checkInputFrom(d.Result)))
	}
}

func (s *Server) hGameMode(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		var c GameModeConfig
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&c); err != nil {
			writeJSON(w, 400, map[string]any{"ok": false})
			return
		}
		s.gm.SetConfig(c)
		savePref("gameMode", s.gm.Config())
	}
	writeJSON(w, 200, map[string]any{"ok": true, "status": s.gm.Status(), "running": s.gm.Running(), "known": knownGameNames()})
}

func knownGameNames() []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range knownGames {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	out = append(out, "Minecraft Java")
	sort.Strings(out)
	return out
}

func (s *Server) hBackground(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Tray      *bool `json:"tray"`
		Autostart *bool `json:"autostart"`
	}
	if r.Method == "POST" {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
			writeJSON(w, 400, map[string]any{"ok": false})
			return
		}
		if in.Tray != nil {
			savePref("tray", *in.Tray)
			if *in.Tray {
				s.startTray()
			} else {
				s.stopTray()
			}
			s.mu.Lock()
			s.keep = s.keepFlag || s.tray != nil
			s.mu.Unlock()
		}
		if in.Autostart != nil {
			if err := setAutostart(*in.Autostart); err != nil {
				writeJSON(w, 200, map[string]any{"ok": false, "message": fmt.Sprintf("Could not change start-up: %v", err)})
				return
			}
		}
	}
	s.mu.Lock()
	tray := s.tray != nil
	s.mu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true, "tray": tray, "autostart": autostartOn()})
}
