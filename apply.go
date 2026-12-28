package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Plan is what the window hands to the elevated helper.
type Plan struct {
	ID               string    `json:"id"`
	Created          string    `json:"created"`
	Restore          bool      `json:"restore"`
	EnableProtection bool      `json:"enableProtection"`
	Tweaks           []string  `json:"tweaks"`
	Startup          []string  `json:"startup"`
	Services         []string  `json:"services"`
	DNS              string    `json:"dns,omitempty"`
	Sites            *[]string `json:"sites,omitempty"`
	UndoTweaks       []string  `json:"undoTweaks,omitempty"`
	Label            string    `json:"label,omitempty"`
}

type RunStatus struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"`  // apply or undo
	State        string   `json:"state"` // starting, running, done, failed
	Message      string   `json:"message"`
	Step         int      `json:"step"`
	Total        int      `json:"total"`
	Changed      int      `json:"changed"`
	Failed       int      `json:"failed"`
	Skipped      int      `json:"skipped"`
	Restore      string   `json:"restore"`     // "", created, kept, skipped, failed
	RestoreNote  string   `json:"restoreNote"` // why it failed, or when the kept one was made
	NeedsRestart bool     `json:"needsRestart"`
	NeedsSignOut bool     `json:"needsSignOut"`
	Errors       []string `json:"errors"`
	Lines        []string `json:"lines"`
	Finished     bool     `json:"finished"`
	Updated      string   `json:"updated"`
}

var runIDRe = regexp.MustCompile(`^[a-z0-9-]{6,48}$`)

func statusPath(id string) string { return dataPath("runs", id+".json") }

func writeJSONAtomic(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *RunStatus) save() {
	s.Updated = time.Now().Format(time.RFC3339)
	if s.Errors == nil {
		s.Errors = []string{}
	}
	if s.Lines == nil {
		s.Lines = []string{}
	}
	_ = writeJSONAtomic(statusPath(s.ID), s)
}

func readStatus(id string) *RunStatus {
	b, err := os.ReadFile(statusPath(id))
	if err != nil {
		return nil
	}
	var st RunStatus
	if json.Unmarshal(b, &st) != nil {
		return nil
	}
	return &st
}

type Worker struct {
	st      *RunStatus
	j       *Journal
	restart bool
	signout bool
	mmDone  map[string]bool
}

func (w *Worker) say(format string, a ...any) {
	line := fmt.Sprintf(format, a...)
	logf("%s", line)
	w.st.Lines = append(w.st.Lines, line)
}

func (w *Worker) fail(label string, err error) {
	w.st.Failed++
	msg := fmt.Sprintf("%s: %v", label, err)
	w.st.Errors = append(w.st.Errors, msg)
	logf("FAILED  %s", msg)
}

// svcManual is used for third-party services picked on the Services page.
func (w *Worker) svcManual(name string, stop bool) (bool, error) { return w.svcSet(name, 3, stop) }

func (w *Worker) disableStartup(it *StartupItem) (bool, error) {
	data := make([]byte, 12)
	data[0] = 3
	ft := uint64(time.Now().UnixNano()/100) + 116444736000000000
	binary.LittleEndian.PutUint64(data[4:], ft)
	return w.setReg(it.approvedHive, it.approvedPath, it.approvedName, regBinary, data, 0)
}

type op struct {
	label string
	run   func() (bool, error)
}

func shortTarget(o Op) string {
	if r, ok := o.(RegOp); ok {
		key := r.Path
		if i := strings.LastIndex(key, `\`); i >= 0 {
			key = key[i+1:]
		}
		n := r.Name
		if n == "" {
			n = "(Default)"
		}
		return key + ` \ ` + n
	}
	t := o.Target()
	if i := strings.LastIndex(t, "  "); i >= 0 {
		return strings.TrimSpace(t[i:])
	}
	return t
}

func (w *Worker) buildOps(plan *Plan, d *ScanData) []op {
	var ops []op
	byID := map[string]*Tweak{}
	for _, t := range d.Tweaks {
		byID[t.ID] = t
	}
	c := d.Ctx
	for _, id := range plan.Tweaks {
		t := byID[id]
		if t == nil || t.State == "unavailable" {
			w.st.Skipped++
			continue
		}
		if t.Restart {
			w.restart = true
		}
		if t.SignOut {
			w.signout = true
		}
		for _, o := range t.avail {
			o, title := o, t.Title
			ops = append(ops, op{title + ": " + shortTarget(o), func() (bool, error) { return o.Apply(w, c) }})
		}
	}
	for _, id := range plan.Startup {
		it := d.Startup[id]
		if it == nil || it.Protected || !it.Enabled {
			w.st.Skipped++
			continue
		}
		ops = append(ops, op{fmt.Sprintf("Turn off at startup: %s", it.Name), func() (bool, error) { return w.disableStartup(it) }})
	}
	for _, name := range plan.Services {
		it := d.Services[name]
		if it == nil || it.Protected {
			w.st.Skipped++
			continue
		}
		name := name
		ops = append(ops, op{fmt.Sprintf("Set to Manual: %s", it.Display), func() (bool, error) { return w.svcManual(name, false) }})
	}
	if plan.DNS != "" {
		ops = append(ops, op{fmt.Sprintf("DNS: %s", providerName(plan.DNS)), func() (bool, error) {
			n, err := w.setDNS(plan.DNS)
			return n > 0, err
		}})
	}
	if plan.Sites != nil {
		sites := *plan.Sites
		ops = append(ops, op{"Blocked sites list", func() (bool, error) { return w.setSites(sites) }})
	}
	return ops
}

// runWorker is the elevated helper: it creates a restore point, then applies
// the plan one step at a time. It returns the process exit code.
func runWorker(planPath string) int {
	b, err := os.ReadFile(planPath)
	if err != nil {
		return 2
	}
	var plan Plan
	if json.Unmarshal(b, &plan) != nil || !runIDRe.MatchString(plan.ID) {
		return 2
	}
	st := &RunStatus{ID: plan.ID, Kind: "apply", State: "running", Message: "Starting"}
	w := &Worker{st: st, j: newJournal(plan.ID), mmDone: map[string]bool{}}
	finish := func(state, msg string) {
		st.State, st.Message, st.Finished = state, msg, true
		st.NeedsRestart = st.NeedsRestart && st.Changed > 0
		st.save()
	}
	if !sysx.IsAdmin() {
		finish("failed", "The helper did not get administrator rights, so nothing was changed.")
		return 3
	}
	logf("---- Run %s: %d tweaks, %d startup items, %d services", plan.ID, len(plan.Tweaks), len(plan.Startup), len(plan.Services))
	st.save()

	// Windows makes the restore point while the settings are being read. Nothing
	// is changed until both are done.
	type restored struct {
		note string
		err  error
	}
	restore := make(chan restored, 1)
	if plan.Restore {
		st.Message = "Creating a restore point"
		st.save()
		go func() {
			note, err := sysx.RestorePoint(plan.EnableProtection)
			restore <- restored{note, err}
		}()
	}
	d := scanAll(nil, true)
	ops := w.buildOps(&plan, d)
	st.Total = len(ops)
	if plan.Restore {
		st.Total++
	}
	st.save()

	if plan.Restore {
		r := <-restore
		note, err := r.note, r.err
		st.Step++
		if err != nil {
			st.Restore = "failed"
			st.RestoreNote = note
			if st.RestoreNote == "" {
				st.RestoreNote = err.Error()
			}
			logf("Restore point not created: %v", err)
		} else if note != "" {
			st.Restore, st.RestoreNote = "kept", note
			logf("Restore point from %s kept", note)
		} else {
			st.Restore = "created"
			logf("Restore point created")
		}
		st.save()
	} else {
		st.Restore = "skipped"
	}

	for _, o := range ops {
		st.Message = o.label
		changed, err := o.run()
		st.Step++
		switch {
		case err != nil:
			w.fail(o.label, err)
		case changed:
			st.Changed++
			st.Lines = append(st.Lines, o.label)
		default:
			st.Skipped++
		}
		st.save()
	}
	st.NeedsRestart = w.restart
	st.NeedsSignOut = w.signout && st.Changed > 0
	// Note what is now in place, so a later reset by Windows can be spotted.
	d2 := scanAll(nil, true)
	d2.Ctx.mmDone = w.mmDone
	recordApplied(&plan, d2, d2.Ctx)
	state, msg := "done", fmt.Sprintf("%d changed", st.Changed)
	if st.Failed > 0 {
		msg = fmt.Sprintf("%d changed, %d could not be changed", st.Changed, st.Failed)
	}
	logf("---- Run %s finished: %s", plan.ID, msg)
	finish(state, msg)
	return 0
}

// restartIdents lists the settings whose change only takes effect after a restart.
func restartIdents(d *ScanData) map[string]bool {
	m := map[string]bool{}
	for _, t := range d.Tweaks {
		if t.Restart {
			for _, o := range t.Ops {
				m[o.Ident()] = true
			}
		}
	}
	return m
}

// undoEntries restores records newest first. It returns those that failed.
func undoEntries(st *RunStatus, entries []JEntry, restart map[string]bool, guard *undoGuard) []JEntry {
	var failed []JEntry
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		st.Message = e.describe()
		err := guard.check(e)
		if err == nil {
			err = undoEntry(e)
		}
		st.Step++
		if err != nil {
			st.Failed++
			st.Errors = append(st.Errors, fmt.Sprintf("%s: %v", e.describe(), err))
			failed = append([]JEntry{e}, failed...)
			logf("UNDO FAILED  %s: %v", e.describe(), err)
		} else {
			st.Changed++
			if restart[entryIdent(e)] {
				st.NeedsRestart = true
			}
			logf("Restored  %s", e.describe())
		}
		st.save()
	}
	return failed
}

// runUndoWorker puts back everything in the journal, newest change first.
func runUndoWorker(id string) int {
	if !runIDRe.MatchString(id) {
		return 2
	}
	st := &RunStatus{ID: id, Kind: "undo", State: "running", Message: "Starting"}
	finish := func(state, msg string) {
		st.State, st.Message, st.Finished = state, msg, true
		st.save()
	}
	if !sysx.IsAdmin() {
		finish("failed", "The helper did not get administrator rights, so nothing was changed.")
		return 3
	}
	entries := readJournal()
	st.Total = len(entries)
	st.save()
	logf("---- Undo %s: %d recorded changes", id, len(entries))
	d := scanAll(nil, true)
	failed := undoEntries(st, entries, restartIdents(d), newUndoGuard(d))

	// Keep a record of what was undone, and keep only what still needs undoing.
	jp := dataPath("journal.jsonl")
	if len(entries) > 0 {
		_ = os.Rename(jp, dataPath("journal-undone-"+time.Now().Format("20060102-150405")+".jsonl"))
	}
	if len(failed) > 0 {
		_ = writeJournal(failed)
	}
	clearApplied()
	msg := fmt.Sprintf("%d restored", st.Changed)
	if st.Failed > 0 {
		msg = fmt.Sprintf("%d restored, %d could not be restored", st.Changed, st.Failed)
	}
	finish("done", msg)
	return 0
}

// runUndoTweaks puts back only the settings that belong to the chosen tweaks.
func runUndoTweaks(planPath string) int {
	b, err := os.ReadFile(planPath)
	if err != nil {
		return 2
	}
	var plan Plan
	if json.Unmarshal(b, &plan) != nil || !runIDRe.MatchString(plan.ID) {
		return 2
	}
	st := &RunStatus{ID: plan.ID, Kind: "undo", State: "running", Message: "Starting"}
	finish := func(state, msg string) {
		st.State, st.Message, st.Finished = state, msg, true
		st.save()
	}
	if !sysx.IsAdmin() {
		finish("failed", "The helper did not get administrator rights, so nothing was changed.")
		return 3
	}
	d := scanAll(nil, true)
	want := map[string]bool{}
	for _, t := range d.Tweaks {
		for _, id := range plan.UndoTweaks {
			if t.ID == id {
				for _, o := range t.Ops {
					want[o.Ident()] = true
				}
			}
		}
	}
	all := readJournal()
	var mine, rest []JEntry
	for _, e := range all {
		if want[entryIdent(e)] {
			mine = append(mine, e)
		} else {
			rest = append(rest, e)
		}
	}
	st.Total = len(mine)
	st.save()
	logf("---- Undo %s: %d tweaks, %d recorded changes", plan.ID, len(plan.UndoTweaks), len(mine))
	failed := undoEntries(st, mine, restartIdents(d), newUndoGuard(d))
	if err := writeJournal(append(rest, failed...)); err != nil {
		st.Errors = append(st.Errors, fmt.Sprintf("Could not update the undo journal: %v", err))
	}
	forgetTweaks(plan.UndoTweaks)
	msg := fmt.Sprintf("%d restored", st.Changed)
	if len(mine) == 0 {
		msg = "Nothing to put back. These settings were already like this before this app changed anything."
	}
	if st.Failed > 0 {
		msg += fmt.Sprintf(", %d could not be restored", st.Failed)
	}
	finish("done", msg)
	return 0
}
