package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// Small UI choices (theme, memory target) live in a file, because the page's
// address and with it the browser storage changes on every launch.
var prefsMu sync.Mutex

func prefsPath() string { return userPath("prefs.json") }

// userPath is for files that belong to one Windows account. Other accounts on
// the same PC can't read them.
func userPath(name string) string {
	base := os.Getenv("LocalAppData")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "PC-Optimizer", name)
}

func readPrefs() map[string]json.RawMessage {
	m := map[string]json.RawMessage{}
	if b, err := os.ReadFile(prefsPath()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

func (s *Server) hPrefsGet(w http.ResponseWriter, r *http.Request) {
	prefsMu.Lock()
	m := readPrefs()
	prefsMu.Unlock()
	writeJSON(w, 200, m)
}

// hPrefsSet merges the posted keys into the saved file.
func (s *Server) hPrefsSet(w http.ResponseWriter, r *http.Request) {
	in := map[string]json.RawMessage{}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		writeJSON(w, 400, map[string]any{"ok": false})
		return
	}
	prefsMu.Lock()
	defer prefsMu.Unlock()
	m := readPrefs()
	for k, v := range in {
		if len(k) > 40 || len(m) > 64 {
			continue
		}
		m[k] = v
	}
	writePrefsLocked(m)
	writeJSON(w, 200, map[string]any{"ok": true})
	if raw, ok := in["lang"]; ok {
		var code string
		if json.Unmarshal(raw, &code) == nil {
			setLang(uiFS, code)
		}
	}
	if raw, ok := in["gameMode"]; ok && s.gm != nil {
		c := defaultGameMode()
		if json.Unmarshal(raw, &c) == nil {
			go s.gm.SetConfig(c)
		}
	}
}

// writePrefsLocked saves the choices; the caller holds prefsMu.
func writePrefsLocked(m map[string]json.RawMessage) {
	b, _ := json.MarshalIndent(m, "", "  ")
	_ = os.MkdirAll(filepath.Dir(prefsPath()), 0o755)
	tmp := prefsPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err == nil {
		_ = os.Rename(tmp, prefsPath())
	}
}
