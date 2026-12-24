package main

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Freeing memory means closing programs. Tools that "clean" RAM only push
// everything out to the disk, and it all has to be read back in again.

type openApp struct {
	Name  string  `json:"name"`  // like "opera.exe"
	Title string  `json:"title"` // what its window says, empty if it has none
	MB    float64 `json:"mb"`
}

// trayApps keep running without a window, so they are worth listing too.
var trayApps = toSet("discord", "spotify", "steam", "steamwebhelper", "epicgameslauncher", "ea desktop", "teams", "ms-teams",
	"slack", "whatsapp", "telegram", "obs64", "onedrive", "battle.net", "upc", "vesktop")

// openApps lists programs that can be closed, the biggest first.
func (g *GameMode) openApps(procs []ProcGroup) []openApp {
	mb := map[string]float64{}
	for _, p := range procs {
		mb[strings.ToLower(p.Name)] += p.MB
	}
	seen := map[string]int{}
	out := []openApp{}
	for _, p := range g.sys.Procs() {
		base := strings.TrimSuffix(p.Name, ".exe")
		if neverClose[p.Name] || (p.Title == "" && !trayApps[base]) || classify(base) == "windows" {
			continue
		}
		if i, ok := seen[p.Name]; ok {
			if out[i].Title == "" {
				out[i].Title = clipText(p.Title, 60)
			}
			continue
		}
		seen[p.Name] = len(out)
		out = append(out, openApp{Name: p.Name, Title: clipText(p.Title, 60), MB: mb[base]})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].MB > out[j].MB })
	return out
}

type closeResult struct {
	Still   []string `json:"still"` // picked programs that kept running
	FreedMB float64  `json:"freedMb"`
}

// closeApps asks programs to close and waits a little for them. With end set
// it stops them instead, for the ones that only hide in the tray.
func (g *GameMode) closeApps(names []string, end bool, wait time.Duration) closeResult {
	want := map[string]bool{}
	for _, n := range names {
		if n = strings.ToLower(n); !neverClose[n] && classify(strings.TrimSuffix(n, ".exe")) != "windows" {
			want[n] = true
		}
	}
	_, before := g.sys.Memory()
	for _, p := range g.sys.Procs() {
		if !want[p.Name] {
			continue
		}
		if end {
			g.sys.End(p.PID)
		} else {
			g.sys.CloseWindows(p.PID)
		}
	}
	res := closeResult{}
	for until := time.Now().Add(wait); ; time.Sleep(250 * time.Millisecond) {
		left := map[string]bool{}
		for _, p := range g.sys.Procs() {
			if want[p.Name] {
				left[p.Name] = true
			}
		}
		if len(left) == 0 || time.Now().After(until) {
			res.Still = []string{}
			for n := range left {
				res.Still = append(res.Still, n)
			}
			sort.Strings(res.Still)
			break
		}
	}
	if _, after := g.sys.Memory(); before > after {
		res.FreedMB = before - after
	}
	return res
}

func (s *Server) hOpenApps(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	d := s.data
	s.mu.Unlock()
	var procs []ProcGroup
	if d != nil {
		procs = d.Result.Procs
	}
	writeJSON(w, 200, map[string]any{"apps": s.gm.openApps(procs)})
}

func (s *Server) hCloseApps(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Names []string `json:"names"`
		End   bool     `json:"end"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req) != nil || len(req.Names) == 0 {
		writeJSON(w, 400, map[string]any{"ok": false, "message": "Nothing is selected."})
		return
	}
	writeJSON(w, 200, s.gm.closeApps(req.Names, req.End, 5*time.Second))
}
