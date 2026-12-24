package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

//go:embed ui
var uiFS embed.FS

var errDeclined = errors.New("declined")

// workerHandle lets the server learn when the elevated helper has exited.
type workerHandle struct {
	done <-chan uint32
}

type Server struct {
	token      string
	port       int
	keep       bool
	browser    string
	browserPID int
	started    time.Time

	mu           sync.Mutex
	data         *ScanData
	scanMu       sync.Mutex
	lastPing     time.Time
	byeAt        time.Time
	busy         int
	windowClosed bool
	quit         chan struct{}

	keepFlag   bool // started with --keep or --no-window
	quitOnce   sync.Once
	gm         *GameMode
	tray       *Tray
	toldHealth bool // the checkup notification was shown this session
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func newRunID() string {
	return strings.ToLower(time.Now().Format("20060102-150405")) + "-" + randomHex(3)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) hostOK(r *http.Request) bool {
	return r.Host == fmt.Sprintf("127.0.0.1:%d", s.port) || r.Host == fmt.Sprintf("localhost:%d", s.port)
}

func (s *Server) authed(r *http.Request) bool {
	c, err := r.Cookie("pcopt")
	return err == nil && subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.token)) == 1
}

func (s *Server) api(method string, needHeader bool, fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.hostOK(r) {
			http.Error(w, "bad host", http.StatusForbidden)
			return
		}
		if r.Method != method {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !s.authed(r) {
			http.Error(w, "not signed in", http.StatusUnauthorized)
			return
		}
		if needHeader && r.Header.Get("X-PCOpt") != "1" {
			http.Error(w, "missing header", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		fn(w, r)
	}
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(uiFS, "ui")
	static := http.FileServer(http.FS(sub))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !s.hostOK(r) {
			http.Error(w, "bad host", http.StatusForbidden)
			return
		}
		if t := r.URL.Query().Get("t"); r.URL.Path == "/" && t != "" {
			if subtle.ConstantTimeCompare([]byte(t), []byte(s.token)) != 1 {
				http.Error(w, "This link is not valid. Open Legend Optimizer from its icon.", http.StatusForbidden)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "pcopt", Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		if !s.authed(r) {
			http.Error(w, "Open Legend Optimizer from its icon.", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		static.ServeHTTP(w, r)
	})
	mux.HandleFunc("/api/state", s.api("GET", false, s.hState))
	mux.HandleFunc("/api/prefs", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			s.api("POST", true, s.hPrefsSet)(w, r)
			return
		}
		s.api("GET", false, s.hPrefsGet)(w, r)
	})
	mux.HandleFunc("/api/scan", s.api("POST", true, s.hScan))
	mux.HandleFunc("/api/apply", s.api("POST", true, s.hApply))
	mux.HandleFunc("/api/undo", s.api("POST", true, s.hUndo))
	mux.HandleFunc("/api/run", s.api("GET", false, s.hRun))
	mux.HandleFunc("/api/log", s.api("GET", false, s.hLog))
	mux.HandleFunc("/api/open", s.api("POST", true, s.hOpen))
	mux.HandleFunc("/api/open-apps", s.api("GET", false, s.hOpenApps))
	mux.HandleFunc("/api/close-apps", s.api("POST", true, s.hCloseApps))
	mux.HandleFunc("/api/restart", s.api("POST", true, s.hRestart))
	mux.HandleFunc("/api/restart-cancel", s.api("POST", true, s.hRestartCancel))
	mux.HandleFunc("/api/ping", s.api("POST", true, s.hPing))
	mux.HandleFunc("/api/health", s.api("GET", false, s.hHealth))
	mux.HandleFunc("/api/history", s.api("POST", true, s.hHistory))
	mux.HandleFunc("/api/tool", s.api("POST", true, s.hTool))
	mux.HandleFunc("/api/undo-tweaks", s.api("POST", true, s.hUndoTweaks))
	mux.HandleFunc("/api/sites-clean", s.api("POST", true, s.hSitesClean))
	mux.HandleFunc("/api/apps", s.api("GET", false, s.hApps))
	mux.HandleFunc("/api/apps/install", s.api("POST", true, s.hAppsInstall))
	mux.HandleFunc("/api/bye", s.api("POST", false, s.hBye))
	both := func(fn http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "POST" {
				s.api("POST", true, fn)(w, r)
				return
			}
			s.api("GET", false, fn)(w, r)
		}
	}
	mux.HandleFunc("/api/gamemode", both(s.hGameMode))
	mux.HandleFunc("/api/background", both(s.hBackground))
	mux.HandleFunc("/api/quit", s.api("POST", true, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]bool{"ok": true})
		go func() { time.Sleep(200 * time.Millisecond); s.stop() }()
	}))
	return mux
}

func (s *Server) ownRoots() []int {
	r := []int{os.Getpid()}
	if s.browserPID > 0 {
		r = append(r, s.browserPID)
	}
	return r
}

func (s *Server) hState(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	d := s.data
	s.mu.Unlock()
	if d == nil {
		writeJSON(w, 200, map[string]bool{"empty": true})
		return
	}
	writeJSON(w, 200, d.Result)
}

func (s *Server) hScan(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.scanNow().Result)
}

// scanNow reads the whole PC, scores it, and keeps the result.
func (s *Server) scanNow() *ScanData {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	t0 := time.Now()
	d := scanAll(s.ownRoots(), false)
	d.Result.Journal = journalCount()
	d.Result.Browser = s.browser
	d.Result.Demo = isDemo()
	if d.Result.ProcsOK || d.Result.TotalMB > 0 {
		d.Result.Baseline = recordBaseline(d.Result.UsedMB)
		d.Result.Checkup = recordCheckup(checkInputFrom(d.Result), time.Now())
	}
	s.mu.Lock()
	s.data = d
	first := !s.toldHealth && s.tray != nil
	s.toldHealth = true
	s.mu.Unlock()
	diagScan(d.Result, time.Since(t0), s.browser)
	if c := d.Result.Checkup; first && c != nil && prefBool("healthNotify", true) {
		s.trayNotify(healthTitle(c), checkupLine(c, checkInputFrom(d.Result)))
	}
	return d
}

type applyReq struct {
	Tweaks           []string  `json:"tweaks"`
	Startup          []string  `json:"startup"`
	Services         []string  `json:"services"`
	Restore          bool      `json:"restore"`
	EnableProtection bool      `json:"enableProtection"`
	DNS              string    `json:"dns"`
	Sites            *[]string `json:"sites"`
	Label            string    `json:"label"`
}

func (s *Server) hApply(w http.ResponseWriter, r *http.Request) {
	var req applyReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]any{"ok": false, "message": "Could not read the request."})
		return
	}
	s.mu.Lock()
	d := s.data
	s.mu.Unlock()
	if d == nil {
		writeJSON(w, 409, map[string]any{"ok": false, "message": "Scan first."})
		return
	}
	if len(req.Tweaks)+len(req.Startup)+len(req.Services) == 0 && req.DNS == "" && req.Sites == nil {
		writeJSON(w, 400, map[string]any{"ok": false, "message": "Nothing is selected."})
		return
	}
	if req.DNS != "" && req.DNS != "auto" && providerByID(req.DNS) == nil {
		writeJSON(w, 400, map[string]any{"ok": false, "message": "That DNS choice is not known."})
		return
	}
	if req.Sites != nil {
		clean := cleanSites(*req.Sites)
		req.Sites = &clean
	}
	known := map[string]bool{}
	for _, t := range d.Tweaks {
		known[t.ID] = t.State != "unavailable"
	}
	for _, id := range req.Tweaks {
		if !known[id] {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "One of the tweaks is not available on this PC."})
			return
		}
	}
	for _, id := range req.Startup {
		if it := d.Startup[id]; it == nil || it.Protected {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "One of the startup items cannot be changed."})
			return
		}
	}
	for _, n := range req.Services {
		if it := d.Services[n]; it == nil || it.Protected {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "One of the services cannot be changed."})
			return
		}
	}
	id := newRunID()
	plan := Plan{ID: id, Created: time.Now().Format(time.RFC3339), Restore: req.Restore, EnableProtection: req.EnableProtection,
		Tweaks: req.Tweaks, Startup: req.Startup, Services: req.Services, DNS: req.DNS, Sites: req.Sites, Label: req.Label}
	planPath := dataPath("plans", id+".json")
	if err := writeJSONAtomic(planPath, plan); err != nil {
		writeJSON(w, 500, map[string]any{"ok": false, "message": fmt.Sprintf("Could not save the plan: %v", err)})
		return
	}
	s.startRun(w, id, "apply", []string{"--worker", planPath}, "Waiting for Windows to ask for permission")
}

func (s *Server) hUndoTweaks(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Tweaks []string `json:"tweaks"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil || len(req.Tweaks) == 0 {
		writeJSON(w, 400, map[string]any{"ok": false, "message": "Pick the tweaks to undo first."})
		return
	}
	s.mu.Lock()
	d := s.data
	s.mu.Unlock()
	if d == nil {
		writeJSON(w, 409, map[string]any{"ok": false, "message": "Scan first."})
		return
	}
	known := map[string]bool{}
	for _, t := range d.Tweaks {
		known[t.ID] = true
	}
	for _, id := range req.Tweaks {
		if !known[id] {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "One of those tweaks is not known."})
			return
		}
	}
	id := newRunID()
	plan := Plan{ID: id, Created: time.Now().Format(time.RFC3339), UndoTweaks: req.Tweaks}
	planPath := dataPath("plans", id+".json")
	if err := writeJSONAtomic(planPath, plan); err != nil {
		writeJSON(w, 500, map[string]any{"ok": false, "message": fmt.Sprintf("Could not save the plan: %v", err)})
		return
	}
	s.startRun(w, id, "undo", []string{"--undo-tweaks", planPath}, "Waiting for Windows to ask for permission")
}

func (s *Server) hHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, readHealth())
}

func (s *Server) hHistory(w http.ResponseWriter, r *http.Request) {
	out, err := sysx.UpdateHistory()
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "message": fmt.Sprintf("Windows Update did not answer: %v", err)})
		return
	}
	list, err := parseUpdateHistory(out)
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "updates": list})
}

func (s *Server) hTool(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
		http.Error(w, "bad request", 400)
		return
	}
	err := sysx.RunTool(req.ID)
	if err != nil && errors.Is(err, errDeclined) {
		writeJSON(w, 200, map[string]any{"ok": false, "message": "Windows asked for permission and it was declined."})
		return
	}
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) hSitesClean(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Sites []string `json:"sites"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req) != nil {
		http.Error(w, "bad request", 400)
		return
	}
	clean := cleanSites(req.Sites)
	rej := rejectedSites(req.Sites)
	if clean == nil {
		clean = []string{}
	}
	if rej == nil {
		rej = []string{}
	}
	writeJSON(w, 200, map[string]any{"sites": clean, "rejected": rej})
}

func (s *Server) hUndo(w http.ResponseWriter, r *http.Request) {
	if journalCount() == 0 {
		writeJSON(w, 400, map[string]any{"ok": false, "message": "There is nothing to undo."})
		return
	}
	id := newRunID()
	s.startRun(w, id, "undo", []string{"--undo", id}, "Waiting for Windows to ask for permission")
}

func (s *Server) startRun(w http.ResponseWriter, id, kind string, args []string, msg string) {
	st := &RunStatus{ID: id, Kind: kind, State: "starting", Message: msg}
	st.save()
	h, err := launchWorker(args)
	if err != nil {
		st.State, st.Finished = "failed", true
		if errors.Is(err, errDeclined) {
			st.Message = "Windows asked for permission and it was declined. Nothing was changed."
		} else {
			st.Message = fmt.Sprintf("Could not start the helper: %v", err)
		}
		st.save()
		writeJSON(w, 200, map[string]any{"ok": false, "declined": errors.Is(err, errDeclined), "message": st.Message})
		return
	}
	s.mu.Lock()
	s.busy++
	s.mu.Unlock()
	go func() {
		code := <-h.done
		s.mu.Lock()
		s.busy--
		s.mu.Unlock()
		defer func() {
			if fin := readStatus(id); fin != nil {
				diagRun(fin)
			}
		}()
		if cur := readStatus(id); cur == nil || !cur.Finished {
			f := &RunStatus{ID: id, Kind: kind, State: "failed", Finished: true,
				Message: fmt.Sprintf("The helper stopped before it finished (code %d). Check the log, and use Undo if anything was changed.", code)}
			if cur != nil {
				f = cur
				f.State, f.Finished = "failed", true
				f.Message = fmt.Sprintf("The helper stopped before it finished (code %d). Check the log, and use Undo if anything was changed.", code)
			}
			f.save()
		}
	}()
	writeJSON(w, 200, map[string]any{"ok": true, "id": id})
}

func (s *Server) hRun(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !runIDRe.MatchString(id) {
		http.Error(w, "bad id", 400)
		return
	}
	st := readStatus(id)
	if st == nil {
		http.Error(w, "unknown run", 404)
		return
	}
	writeJSON(w, 200, st)
}

func (s *Server) hLog(w http.ResponseWriter, r *http.Request) {
	entries := readJournal()
	var recent []string
	for i := len(entries) - 1; i >= 0 && len(recent) < 40; i-- {
		recent = append(recent, entries[i].Time[:min(len(entries[i].Time), 16)]+"  "+entries[i].describe())
	}
	if recent == nil {
		recent = []string{}
	}
	writeJSON(w, 200, map[string]any{"lines": readLogTail(300), "journal": len(entries), "recent": recent, "dir": sysx.DataDir()})
}

func (s *Server) hOpen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
		http.Error(w, "bad request", 400)
		return
	}
	if err := openTarget(req.ID); err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) hRestart(w http.ResponseWriter, r *http.Request) {
	err := restartPC(true)
	writeJSON(w, 200, map[string]any{"ok": err == nil})
}

func (s *Server) hRestartCancel(w http.ResponseWriter, r *http.Request) {
	err := restartPC(false)
	writeJSON(w, 200, map[string]any{"ok": err == nil})
}

func (s *Server) hPing(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.lastPing = time.Now()
	s.mu.Unlock()
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) hBye(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.byeAt = time.Now()
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

// watch ends the program once the window has gone and no run is in progress.
func (s *Server) watch() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-s.quit:
			return
		case <-tick.C:
			s.mu.Lock()
			if s.keep {
				s.mu.Unlock()
				continue
			}
			idle := s.busy == 0
			lp, bye, closed := s.lastPing, s.byeAt, s.windowClosed
			s.mu.Unlock()
			if !idle {
				continue
			}
			switch {
			case closed:
				return
			case lp.IsZero() && time.Since(s.started) > 90*time.Second:
				return
			case !lp.IsZero() && time.Since(lp) > 15*time.Minute:
				return
			case !bye.IsZero() && bye.After(lp) && time.Since(bye) > 4*time.Second:
				return
			}
		}
	}
}
