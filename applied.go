package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// What this tool has set, so it can tell when Windows (or an app) changes
// something back. The elevated helper writes applied.json. The window only
// reads it, apart from a one-off snapshot for changes made by version 2.
type AppliedTweak struct {
	At  string   `json:"at"`
	Ops []string `json:"ops"`
}

type AppliedRec struct {
	Tweaks   map[string]AppliedTweak `json:"tweaks"`
	Startup  map[string]string       `json:"startup"`
	Services map[string]string       `json:"services"`
	DNS      string                  `json:"dns,omitempty"`
	Sites    []string                `json:"sites,omitempty"`
	SitesSet bool                    `json:"sitesSet,omitempty"`
	Updated  string                  `json:"updated"`
}

func newApplied() *AppliedRec {
	return &AppliedRec{Tweaks: map[string]AppliedTweak{}, Startup: map[string]string{}, Services: map[string]string{}}
}

func readAppliedFile(name string) *AppliedRec {
	b, err := os.ReadFile(dataPath(name))
	if err != nil {
		return nil
	}
	r := newApplied()
	if json.Unmarshal(b, r) != nil {
		return nil
	}
	if r.Tweaks == nil {
		r.Tweaks = map[string]AppliedTweak{}
	}
	if r.Startup == nil {
		r.Startup = map[string]string{}
	}
	if r.Services == nil {
		r.Services = map[string]string{}
	}
	return r
}

// readApplied merges the helper's record with the version 2 snapshot.
func readApplied() *AppliedRec {
	main := readAppliedFile("applied.json")
	legacy := readAppliedFile("legacy-applied.json")
	switch {
	case main == nil && legacy == nil:
		return newApplied()
	case main == nil:
		return legacy
	case legacy == nil:
		return main
	}
	for k, v := range legacy.Tweaks {
		if _, ok := main.Tweaks[k]; !ok && !main.has("dropped:"+k) {
			main.Tweaks[k] = v
		}
	}
	for k, v := range legacy.Startup {
		if _, ok := main.Startup[k]; !ok {
			main.Startup[k] = v
		}
	}
	for k, v := range legacy.Services {
		if _, ok := main.Services[k]; !ok {
			main.Services[k] = v
		}
	}
	return main
}

// has looks for a marker kept in the services map (used to remember undone
// version 2 tweaks without a separate file).
func (r *AppliedRec) has(marker string) bool {
	_, ok := r.Services[marker]
	return ok
}

func saveApplied(r *AppliedRec) error {
	r.Updated = time.Now().Format(time.RFC3339)
	return writeJSONAtomic(dataPath("applied.json"), r)
}

// ensureLegacySnapshot records what version 2 changed, the first time this
// version runs, so a Windows update that resets those settings is noticed.
func ensureLegacySnapshot(d *ScanData, c *evalCtx) {
	if _, err := os.Stat(dataPath("applied.json")); err == nil {
		return
	}
	if _, err := os.Stat(dataPath("legacy-applied.json")); err == nil {
		return
	}
	entries := readJournal()
	if len(entries) == 0 {
		return
	}
	idents := map[string]string{}
	first := map[string]JEntry{}
	for _, e := range entries {
		if _, ok := idents[entryIdent(e)]; !ok {
			idents[entryIdent(e)] = e.Time
			first[entryIdent(e)] = e
		}
	}
	changed := confirmedChanges(entries)
	rec := newApplied()
	owned := map[string]bool{}
	for _, t := range d.Tweaks {
		var keys []string
		at := ""
		for _, o := range t.Ops {
			when, ok := idents[o.Ident()]
			if !ok {
				continue
			}
			owned[o.Ident()] = true
			// Still in place, or put back to exactly what it was before the
			// first optimize (a Windows update in between does that).
			if st := o.Check(c); st.Avail && (st.OK || (changed[runName(first[o.Ident()])] && backToOriginal(first[o.Ident()]))) {
				keys = append(keys, o.Key())
				if at == "" || when < at {
					at = when
				}
			}
		}
		if len(keys) > 0 {
			rec.Tweaks[t.ID] = AppliedTweak{At: at, Ops: keys}
		}
	}
	for id, it := range d.Startup {
		ident := regIdent(it.approvedHive, it.approvedPath, it.approvedName)
		if when, ok := idents[ident]; ok && (!it.Enabled || (changed[runName(first[ident])] && backToOriginal(first[ident]))) {
			rec.Startup[id] = when
		}
	}
	for _, e := range entries {
		if e.Type != "svc" || owned[entryIdent(e)] {
			continue
		}
		if c := readSvc(e.Name); c.Exists && (c.Start == 3 || c.Start == 4 || (changed[runName(e)] && backToOriginal(e))) {
			rec.Services[e.Name] = e.Time
		}
	}
	if len(rec.Tweaks)+len(rec.Startup)+len(rec.Services) > 0 {
		rec.Updated = time.Now().Format(time.RFC3339)
		_ = writeJSONAtomic(dataPath("legacy-applied.json"), rec)
	}
}

// confirmedChanges lists, per run, the value and service names that the run
// reported as changed. A record for a change that failed is not in it.
func confirmedChanges(entries []JEntry) map[string]bool {
	out := map[string]bool{}
	seen := map[string]bool{}
	for _, e := range entries {
		if seen[e.Run] {
			continue
		}
		seen[e.Run] = true
		var st RunStatus
		b, err := os.ReadFile(statusPath(e.Run))
		if err != nil || json.Unmarshal(b, &st) != nil {
			continue
		}
		for _, l := range st.Lines {
			if i := strings.LastIndex(l, ": "); i >= 0 {
				out[e.Run+"|"+strings.ToLower(l[i+2:])] = true
			}
		}
	}
	return out
}

func runName(e JEntry) string { return e.Run + "|" + strings.ToLower(e.Name) }

// backToOriginal reports whether a setting the journal recorded is now exactly
// what it was before this tool first changed it.
func backToOriginal(e JEntry) bool {
	switch e.Type {
	case "reg":
		cur := sysx.RegGet(parseHive(e.Hive), e.Path, e.Name)
		if !e.Existed {
			return !cur.Exists
		}
		data, err := hex.DecodeString(e.Data)
		return err == nil && cur.Equal(e.Kind, data)
	case "svc":
		cfg := readSvc(e.Name)
		return cfg.Exists && cfg.Start == e.Start
	}
	return false
}

// DriftItem is something this tool set that is no longer set.
type DriftItem struct {
	Kind    string   `json:"kind"` // tweak, startup, service, dns, sites
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Changes []Change `json:"changes"`
}

func computeDrift(d *ScanData, rec *AppliedRec, c *evalCtx) []DriftItem {
	out := []DriftItem{}
	if rec == nil {
		return out
	}
	byID := map[string]*Tweak{}
	for _, t := range d.Tweaks {
		byID[t.ID] = t
	}
	for _, id := range sortedKeys(rec.Tweaks) {
		t := byID[id]
		if t == nil {
			continue
		}
		want := toSetExact(rec.Tweaks[id].Ops)
		var ch []Change
		for _, o := range t.Ops {
			if !want[o.Key()] {
				continue
			}
			st := o.Check(c)
			if st.Avail && !st.OK {
				ch = append(ch, Change{Target: o.Target(), Now: st.Now, After: st.After})
			}
		}
		if len(ch) > 0 {
			out = append(out, DriftItem{Kind: "tweak", ID: id, Title: t.Title, Changes: ch})
		}
	}
	for _, id := range sortedKeys(rec.Startup) {
		if it := d.Startup[id]; it != nil && it.Enabled && !it.Protected {
			out = append(out, DriftItem{Kind: "startup", ID: id, Title: fmt.Sprintf("%s turned itself back on at startup", it.Name),
				Changes: []Change{{Target: "Startup  " + it.Name, Now: "On", After: "Off"}}})
		}
	}
	for _, name := range sortedKeys(rec.Services) {
		if strings.Contains(name, ":") {
			continue
		}
		if s := readSvc(name); s.Exists && s.Start == 2 {
			out = append(out, DriftItem{Kind: "service", ID: name, Title: fmt.Sprintf("%s was set back to Automatic", s.label()),
				Changes: []Change{{Target: "Service  " + s.label(), Now: startLabel(s), After: "Manual"}}})
		}
	}
	if rec.DNS != "" && d.Network != nil && d.Network.Provider != rec.DNS {
		out = append(out, DriftItem{Kind: "dns", ID: rec.DNS, Title: fmt.Sprintf("DNS is no longer %s", providerName(rec.DNS)),
			Changes: []Change{{Target: "DNS servers", Now: providerName(d.Network.Provider), After: providerName(rec.DNS)}}})
	}
	if rec.SitesSet && d.Network != nil && !sameSites(d.Network.Sites, rec.Sites) {
		out = append(out, DriftItem{Kind: "sites", ID: "sites", Title: "Your blocked sites list was changed or removed",
			Changes: []Change{{Target: "hosts file", Now: siteCount(len(d.Network.Sites)), After: siteCount(len(rec.Sites))}}})
	}
	return out
}

func toSetExact(xs []string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// recordApplied notes which tweaks are now fully in place after a run.
func recordApplied(plan *Plan, d *ScanData, c *evalCtx) {
	rec := readApplied()
	now := time.Now().Format(time.RFC3339)
	byID := map[string]*Tweak{}
	for _, t := range d.Tweaks {
		byID[t.ID] = t
	}
	for _, id := range plan.Tweaks {
		t := byID[id]
		if t == nil || t.Hidden {
			if t != nil && t.Hidden {
				forgetOpposites(rec, t)
			}
			continue
		}
		var keys []string
		for _, o := range t.Ops {
			if st := o.Check(c); st.Avail && (st.OK || c.mmDone[o.Key()]) {
				keys = append(keys, o.Key())
			}
		}
		if len(keys) > 0 {
			rec.Tweaks[id] = AppliedTweak{At: now, Ops: keys}
			delete(rec.Services, "dropped:"+id)
		}
	}
	for _, id := range plan.Startup {
		if it := d.Startup[id]; it != nil && !it.Protected && !it.Enabled {
			rec.Startup[id] = now
		}
	}
	for _, n := range plan.Services {
		s := readSvc(n)
		if prot, _ := protectedService(s); s.Exists && !prot && (s.Start == 3 || s.Start == 4) {
			rec.Services[n] = now
		}
	}
	if plan.DNS != "" {
		if plan.DNS == "auto" {
			rec.DNS = ""
		} else {
			rec.DNS = plan.DNS
		}
	}
	if plan.Sites != nil {
		rec.Sites = cleanSites(*plan.Sites)
		rec.SitesSet = len(rec.Sites) > 0
	}
	_ = saveApplied(rec)
}

// forgetOpposites drops records that a fix just reversed on purpose, so they
// are not reported as reset by Windows.
func forgetOpposites(rec *AppliedRec, fix *Tweak) {
	ids := map[string]bool{}
	for _, o := range fix.Ops {
		ids[o.Ident()] = true
	}
	for id, at := range rec.Tweaks {
		var keep []string
		for _, k := range at.Ops {
			parts := strings.Split(k, "|")
			drop := false
			for n := len(parts); n > 0; n-- {
				if ids[strings.Join(parts[:n], "|")] {
					drop = true
					break
				}
			}
			if !drop {
				keep = append(keep, k)
			}
		}
		if len(keep) == 0 {
			delete(rec.Tweaks, id)
			rec.Services["dropped:"+id] = time.Now().Format(time.RFC3339)
		} else {
			at.Ops = keep
			rec.Tweaks[id] = at
		}
	}
}

// forgetTweaks is used after those tweaks were undone.
func forgetTweaks(ids []string) {
	rec := readApplied()
	for _, id := range ids {
		delete(rec.Tweaks, id)
		rec.Services["dropped:"+id] = time.Now().Format(time.RFC3339)
	}
	_ = saveApplied(rec)
}

func clearApplied() {
	for _, n := range []string{"applied.json", "legacy-applied.json"} {
		_ = os.Remove(dataPath(n))
	}
}
