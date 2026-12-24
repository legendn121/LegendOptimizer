// Legend Setup: one small installer, built once per app. The app's exe and a
// config file are embedded from payload/. Run it to install, or run the copy
// it leaves next to the app with --uninstall to remove it again.
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

//go:embed payload
var payloadFS embed.FS

//go:embed ui
var uiFS embed.FS

// Config describes the app this setup installs (payload/config.json).
type Config struct {
	Name     string   `json:"name"`     // Legend Presence
	Exe      string   `json:"exe"`      // Legend Presence.exe
	Key      string   `json:"key"`      // LegendPresence (folder, uninstall entry)
	Version  string   `json:"version"`  // 1.1.0
	Blurb    string   `json:"blurb"`    // one line about the app
	Presence bool     `json:"presence"` // show the profile choices
	OldExes  []string `json:"oldExes"`  // names of older builds to close before installing
}

// Options are what the person picks in the window.
type Options struct {
	Dir       string `json:"dir"`
	Desktop   bool   `json:"desktop"`
	StartMenu bool   `json:"startMenu"`
	Startup   bool   `json:"startup"`
	Launch    bool   `json:"launch"`
	Profiles  string `json:"profiles"`  // "ready" or "empty" (Presence)
	Launchers bool   `json:"launchers"` // Prism, Modrinth, CurseForge profiles (Presence)
	Lang      string `json:"lang"`      // en, ar, es, fr, pt, de or tr
}

var cfg Config

func loadConfig() {
	b, err := payloadFS.ReadFile("payload/config.json")
	if err == nil {
		_ = json.Unmarshal(b, &cfg)
	}
	if cfg.Name == "" {
		cfg.Name = "Legend app"
	}
}

// payloadExe unpacks the app (it is stored compressed to keep setup small).
func payloadExe() ([]byte, error) {
	f, err := payloadFS.Open("payload/app.exe.gz")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	return io.ReadAll(z)
}

func defaultDir() string {
	base := os.Getenv("LocalAppData")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "Programs", cfg.Name)
}

// state of the running install, read by the page.
type progress struct {
	mu    sync.Mutex
	Step  string `json:"step"`
	Done  bool   `json:"done"`
	Error string `json:"error"`
	Busy  bool   `json:"busy"`
}

var prog progress

func (p *progress) set(step string) { p.mu.Lock(); p.Step = step; p.mu.Unlock() }

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	loadConfig()
	uninstall := false
	demo := false
	for _, a := range os.Args[1:] {
		switch a {
		case "--uninstall":
			uninstall = true
		case "--demo":
			demo = true
		}
	}
	if uninstall {
		runUninstall()
		return
	}

	token := randomHex(16)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		showMessage(cfg.Name+" Setup", "Setup could not start: "+err.Error())
		return
	}
	port := ln.Addr().(*net.TCPAddr).Port
	host := fmt.Sprintf("127.0.0.1:%d", port)
	quit := make(chan struct{})
	var quitOnce sync.Once

	ok := func(r *http.Request) bool {
		if r.Host != host {
			return false
		}
		c, err := r.Cookie("lsetup")
		return err == nil && subtle.ConstantTimeCompare([]byte(c.Value), []byte(token)) == 1
	}
	mux := http.NewServeMux()
	sub, _ := fs.Sub(uiFS, "ui")
	static := http.FileServer(http.FS(sub))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "bad host", http.StatusForbidden)
			return
		}
		if t := r.URL.Query().Get("t"); t != "" && subtle.ConstantTimeCompare([]byte(t), []byte(token)) == 1 {
			http.SetCookie(w, &http.Cookie{Name: "lsetup", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		if !ok(r) {
			http.Error(w, "Open setup from its icon.", http.StatusForbidden)
			return
		}
		static.ServeHTTP(w, r)
	})
	mux.HandleFunc("/api/info", func(w http.ResponseWriter, r *http.Request) {
		if !ok(r) {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		existing := installedDir()
		writeJSON(w, map[string]any{
			"name": cfg.Name, "version": cfg.Version, "blurb": cfg.Blurb, "presence": cfg.Presence,
			"dir": firstNonEmpty(existing, defaultDir()), "upgrade": existing != "",
			"hasProfiles": cfg.Presence && presenceHasProfiles(),
			"lang":        currentLang(),
		})
	})
	mux.HandleFunc("/api/install", func(w http.ResponseWriter, r *http.Request) {
		if !ok(r) || r.Method != "POST" || r.Header.Get("X-Setup") != "1" {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		var o Options
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&o); err != nil {
			writeJSON(w, map[string]any{"ok": false, "message": "Bad request."})
			return
		}
		o.Dir = strings.TrimSpace(o.Dir)
		if o.Dir == "" || !filepath.IsAbs(o.Dir) {
			writeJSON(w, map[string]any{"ok": false, "message": "Pick a full folder path, like C:\\Users\\You\\AppData\\Local\\Programs\\" + cfg.Name + "."})
			return
		}
		prog.mu.Lock()
		if prog.Busy {
			prog.mu.Unlock()
			writeJSON(w, map[string]any{"ok": false, "message": "Already installing."})
			return
		}
		prog.Busy, prog.Done, prog.Error, prog.Step = true, false, "", "Starting"
		prog.mu.Unlock()
		go func() {
			err := install(o, demo)
			prog.mu.Lock()
			prog.Busy, prog.Done = false, err == nil
			if err != nil {
				prog.Error = err.Error()
			}
			prog.mu.Unlock()
		}()
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("/api/progress", func(w http.ResponseWriter, r *http.Request) {
		if !ok(r) {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		prog.mu.Lock()
		defer prog.mu.Unlock()
		writeJSON(w, map[string]any{"step": prog.Step, "done": prog.Done, "error": prog.Error, "busy": prog.Busy})
	})
	mux.HandleFunc("/api/finish", func(w http.ResponseWriter, r *http.Request) {
		if !ok(r) || r.Method != "POST" || r.Header.Get("X-Setup") != "1" {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		var o struct {
			Launch bool   `json:"launch"`
			Dir    string `json:"dir"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&o)
		if o.Launch && !demo {
			launchApp(o.Dir)
		}
		writeJSON(w, map[string]any{"ok": true})
		quitOnce.Do(func() { close(quit) })
	})
	go func() { _ = http.Serve(ln, mux) }()

	url := fmt.Sprintf("http://%s/?t=%s", host, token)
	if demo {
		fmt.Println(url)
		<-quit
		return
	}
	done, err := openWindow(cfg.Name+" Setup", url)
	if err != nil {
		quickInstall()
		return
	}
	select {
	case <-done:
	case <-quit:
	}
}

func firstNonEmpty(a ...string) string {
	for _, s := range a {
		if s != "" {
			return s
		}
	}
	return ""
}

// presenceHasProfiles is true when Legend Presence already has saved profiles,
// so an update keeps them and the profile choice is not shown.
func presenceHasProfiles() bool {
	base, _ := os.UserConfigDir()
	_, err := os.Stat(filepath.Join(base, "DiscordStatusApp", "profiles.json"))
	return err == nil
}

// writeFirstRun leaves a note for Legend Presence's next start: how to begin
// (only when it has no profiles yet) and the language picked in setup.
func writeFirstRun(o Options, fresh bool) error {
	base, _ := os.UserConfigDir()
	dir := filepath.Join(base, "DiscordStatusApp")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	note := map[string]any{}
	if fresh {
		note["profiles"], note["launchers"] = o.Profiles, o.Launchers
	}
	if o.Lang != "" {
		note["lang"] = o.Lang
	}
	if len(note) == 0 {
		return nil
	}
	b, _ := json.Marshal(note)
	return os.WriteFile(filepath.Join(dir, "first-run.json"), b, 0o644)
}

var langs = map[string]bool{"en": true, "ar": true, "es": true, "fr": true, "pt": true, "de": true, "tr": true}

// optimizerPrefs is Legend Optimizer's settings file.
func optimizerPrefs() string {
	base := os.Getenv("LocalAppData")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "PC-Optimizer", "prefs.json")
}

// currentLang is the language the installed app uses now, so an update starts
// on it. Empty when there is none yet.
func currentLang() string {
	var path string
	if cfg.Presence {
		base, _ := os.UserConfigDir()
		path = filepath.Join(base, "DiscordStatusApp", "profiles.json")
	} else {
		path = optimizerPrefs()
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var v struct {
		Lang string `json:"lang"`
	}
	if json.Unmarshal(b, &v) != nil || !langs[v.Lang] {
		return ""
	}
	return v.Lang
}

// saveOptimizerLang puts the language into Legend Optimizer's settings and
// keeps everything else in the file as it is.
func saveOptimizerLang(lang string) error {
	if !langs[lang] {
		return nil
	}
	path := optimizerPrefs()
	prefs := map[string]any{}
	if b, err := os.ReadFile(path); err == nil {
		d := json.NewDecoder(bytes.NewReader(b))
		d.UseNumber()
		if d.Decode(&prefs) != nil {
			return nil // a file it cannot read is left alone
		}
	}
	prefs["lang"] = lang
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(prefs, "", "  ")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
