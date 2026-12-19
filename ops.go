package main

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// opState says how one setting compares with what a tweak wants.
type opState struct {
	Avail   bool // the setting exists on this PC
	OK      bool // already as wanted
	Pending bool // set as wanted, takes effect after a restart
	Now     string
	After   string
}

// Op is one setting that a tweak controls. Every kind of setting knows how to
// read itself, how to change itself (recording the old value first) and how to
// describe itself in plain words.
type Op interface {
	Ident() string  // which setting this is
	Key() string    // the setting plus the value wanted, used to notice resets
	Target() string // plain description of the setting
	Check(c *evalCtx) opState
	Apply(w *Worker, c *evalCtx) (bool, error)
}

// evalCtx carries what the checks need to know about this PC right now.
type evalCtx struct {
	facts      *Facts
	procsKnown bool
	procs      map[string]bool // lower-case process names
	bootTime   time.Time
	applied    *AppliedRec
	inWorker   bool

	taskMu sync.Mutex
	tasks  map[string]taskInfo
	power  *powerInfo
	mmDone map[string]bool
}

type taskInfo struct {
	exists, enabled bool
	err             error
}

type powerInfo struct {
	schemes []PowerScheme
	active  string
	err     error
}

func (c *evalCtx) task(path string) taskInfo {
	k := strings.ToLower(path)
	c.taskMu.Lock()
	if ti, ok := c.tasks[k]; ok {
		c.taskMu.Unlock()
		return ti
	}
	c.taskMu.Unlock()
	ex, en, err := sysx.TaskQuery(path)
	ti := taskInfo{ex, en, err}
	c.taskMu.Lock()
	if c.tasks == nil {
		c.tasks = map[string]taskInfo{}
	}
	c.tasks[k] = ti
	c.taskMu.Unlock()
	return ti
}

// prefetchTasks reads many scheduled tasks at once, a few at a time.
func (c *evalCtx) prefetchTasks(paths []string) {
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for _, p := range paths {
		p := p
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			c.task(p)
		}()
	}
	wg.Wait()
}

func (c *evalCtx) powerState() *powerInfo {
	if c.power == nil {
		l, a, err := sysx.PowerList()
		c.power = &powerInfo{l, a, err}
	}
	return c.power
}

// pendingSince is true when a restart-bound setting was applied after the PC
// last started, so the wanted state is set but not active yet.
func (c *evalCtx) pendingSince(key string) bool {
	if c.applied == nil {
		return false
	}
	for _, t := range c.applied.Tweaks {
		for _, k := range t.Ops {
			if k == key {
				at, err := time.Parse(time.RFC3339, t.At)
				return err == nil && at.After(c.bootTime)
			}
		}
	}
	return false
}

// ---- Registry values

type RegOp struct {
	Hive       Hive
	Path, Name string
	Kind       uint32
	Data       []byte
	Prune      int    // empty keys to remove on undo when the value did not exist before
	AtLeast    uint32 // DWORD only: any value at or above this already counts as done
}

func regIdent(h Hive, path, name string) string {
	return "reg|" + h.String() + "|" + strings.ToLower(path) + "|" + strings.ToLower(name)
}

func (r RegOp) Ident() string { return regIdent(r.Hive, r.Path, r.Name) }
func (r RegOp) Key() string {
	if r.AtLeast > 0 {
		return r.Ident() + "|atleast"
	}
	return r.Ident() + "|" + fmt.Sprint(r.Kind) + "|" + hex.EncodeToString(r.Data)
}
func (r RegOp) Target() string {
	n := r.Name
	if n == "" {
		n = "(Default)"
	}
	return r.Hive.String() + `\` + r.Path + "  " + n
}
func (r RegOp) Check(c *evalCtx) opState {
	cur := sysx.RegGet(r.Hive, r.Path, r.Name)
	ok := cur.Equal(r.Kind, r.Data)
	if !ok && r.AtLeast > 0 && cur.Exists && cur.Kind == regDWord && len(cur.Data) >= 4 {
		ok = binary.LittleEndian.Uint32(cur.Data) >= r.AtLeast
	}
	return opState{Avail: true, OK: ok, Now: cur.Describe(), After: RegValue{true, r.Kind, r.Data}.Describe()}
}
func (r RegOp) Apply(w *Worker, c *evalCtx) (bool, error) {
	return w.setReg(r.Hive, r.Path, r.Name, r.Kind, r.Data, r.Prune)
}

// ---- Services

type SvcOp struct {
	Name  string
	Start uint32 // 2 automatic, 3 manual, 4 disabled
	Stop  bool
}

func (s SvcOp) Ident() string  { return "svc|" + strings.ToLower(s.Name) }
func (s SvcOp) Key() string    { return s.Ident() + "|" + fmt.Sprint(s.Start) }
func (s SvcOp) Target() string { return "Service  " + readSvc(s.Name).label() }

func svcStartOK(c SvcCfg, want uint32) bool {
	switch want {
	case 3:
		return c.Start == 3 || c.Start == 4
	case 4:
		return c.Start == 4
	case 2:
		return c.Start == 2
	}
	return false
}

func (s SvcOp) Check(c *evalCtx) opState {
	cfg := readSvc(s.Name)
	if !cfg.Exists {
		return opState{}
	}
	after := startLabel(SvcCfg{Start: s.Start})
	if s.Stop && s.Start >= 3 {
		after += ", stopped now"
	}
	return opState{Avail: true, OK: svcStartOK(cfg, s.Start), Now: startLabel(cfg), After: after}
}
func (s SvcOp) Apply(w *Worker, c *evalCtx) (bool, error) { return w.svcSet(s.Name, s.Start, s.Stop) }

// ---- Scheduled tasks

type TaskOp struct{ Path string }

func (t TaskOp) Ident() string  { return "task|" + strings.ToLower(t.Path) }
func (t TaskOp) Key() string    { return t.Ident() + "|off" }
func (t TaskOp) Target() string { return "Scheduled task  " + t.Path }
func (t TaskOp) Check(c *evalCtx) opState {
	ti := c.task(t.Path)
	if ti.err != nil || !ti.exists {
		return opState{}
	}
	now := "On"
	if !ti.enabled {
		now = "Off"
	}
	return opState{Avail: true, OK: !ti.enabled, Now: now, After: "Off"}
}
func (t TaskOp) Apply(w *Worker, c *evalCtx) (bool, error) { return w.taskOff(t.Path) }

// ---- Power plan

const (
	ultimateGUID = "e9a42b02-d5df-448d-aa00-03f14749eb61"
	balancedGUID = "381b4222-f694-41f0-9685-ff5bb260df2e"
)

type PowerScheme struct {
	GUID, Name string
}

func (p PowerScheme) ultimate() bool {
	return strings.EqualFold(p.GUID, ultimateGUID) || strings.Contains(strings.ToLower(p.Name), "ultimate")
}

var powerLineRe = regexp.MustCompile(`([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})\s+\(([^)]*)\)\s*(\*)?`)

// parsePowerList reads "powercfg /list" output. The labels are translated on
// other languages, but the GUIDs, names in brackets and the star are not.
func parsePowerList(out string) ([]PowerScheme, string) {
	var list []PowerScheme
	active := ""
	for _, line := range strings.Split(out, "\n") {
		m := powerLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		g := strings.ToLower(m[1])
		list = append(list, PowerScheme{g, strings.TrimSpace(m[2])})
		if m[3] == "*" {
			active = g
		}
	}
	return list, active
}

type PowerOp struct{}

func (PowerOp) Ident() string  { return "power|scheme" }
func (PowerOp) Key() string    { return "power|scheme|ultimate" }
func (PowerOp) Target() string { return "Active power plan" }
func (PowerOp) Check(c *evalCtx) opState {
	if c.facts != nil && c.facts.Battery {
		return opState{} // laptops: not offered
	}
	pi := c.powerState()
	if pi.err != nil {
		return opState{}
	}
	now := "Unknown"
	ok := false
	for _, s := range pi.schemes {
		if s.GUID == pi.active {
			now = s.Name
			ok = s.ultimate()
		}
	}
	return opState{Avail: true, OK: ok, Now: now, After: "Ultimate Performance"}
}
func (PowerOp) Apply(w *Worker, c *evalCtx) (bool, error) { return w.powerUltimate() }

// ---- Hibernation

type HiberOp struct{}

const powerKey = `SYSTEM\CurrentControlSet\Control\Power`

func (HiberOp) Ident() string  { return "hiber" }
func (HiberOp) Key() string    { return "hiber|off" }
func (HiberOp) Target() string { return "Hibernation (powercfg /hibernate)" }
func (HiberOp) Check(c *evalCtx) opState {
	v, ok := sysx.RegGet(HKLM, powerKey, "HibernateEnabled").DWord()
	on := !ok || v != 0
	now := "On"
	if !on {
		now = "Off"
	}
	return opState{Avail: true, OK: !on, Now: now, After: "Off"}
}
func (HiberOp) Apply(w *Worker, c *evalCtx) (bool, error) { return w.hiberSet(false) }

// ---- Memory compression (PowerShell MMAgent)

type MMOp struct{ Want bool }

func (MMOp) Ident() string { return "mm|memorycompression" }
func (m MMOp) Key() string { return "mm|memorycompression|" + onOff(m.Want) }
func (MMOp) Target() string {
	return "Memory compression (Get-MMAgent)"
}
func (m MMOp) Check(c *evalCtx) opState {
	if c.inWorker || !c.procsKnown {
		return opState{Avail: true, Now: "Unknown", After: onOffWord(m.Want)}
	}
	active := c.procs["memory compression"]
	st := opState{Avail: true, OK: active == m.Want, Now: onOffWord(active), After: onOffWord(m.Want)}
	if !st.OK && c.pendingSince(m.Key()) {
		st.OK, st.Pending = true, true
	}
	return st
}
func (m MMOp) Apply(w *Worker, c *evalCtx) (bool, error) { return w.mmSet(m.Want) }

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func onOffWord(b bool) string {
	if b {
		return "On"
	}
	return "Off"
}

// ---- Changes made by the elevated helper. Each one writes the old value to
// the journal before touching anything.

func (w *Worker) record(e JEntry) error {
	if err := w.j.Add(e); err != nil {
		return fmt.Errorf("could not save the undo record (%v), so nothing was changed", err)
	}
	return nil
}

// void marks the last record as not applied because the change itself failed.
func (w *Worker) void(e JEntry) {
	v := e
	v.Of = e.Type
	v.Type = "void"
	_ = w.j.Add(v)
}

func (w *Worker) setReg(h Hive, path, name string, kind uint32, data []byte, prune int) (bool, error) {
	cur := sysx.RegGet(h, path, name)
	if cur.Equal(kind, data) {
		return false, nil
	}
	if !cur.Exists {
		// Count the keys this change creates, so undo can remove them again.
		missing, p := 0, path
		for p != "" && !sysx.RegKeyExists(h, p) {
			missing++
			if i := strings.LastIndex(p, `\`); i > 0 {
				p = p[:i]
			} else {
				p = ""
			}
		}
		if missing > prune {
			prune = missing
		}
	}
	e := JEntry{Type: "reg", Hive: h.String(), Path: path, Name: name, Existed: cur.Exists, Kind: cur.Kind, Data: hex.EncodeToString(cur.Data), Prune: prune}
	if err := w.record(e); err != nil {
		return false, err
	}
	if err := sysx.RegSet(h, path, name, kind, data); err != nil {
		w.void(e)
		return false, err
	}
	logf("Set %s\\%s  %s = %s (was %s)", h, path, name, RegValue{true, kind, data}.Describe(), cur.Describe())
	return true, nil
}

func (w *Worker) svcSet(name string, start uint32, stop bool) (bool, error) {
	c := readSvc(name)
	if !c.Exists {
		return false, nil
	}
	if c.Start == 0 || c.Start == 1 {
		return false, fmt.Errorf("%s starts with Windows itself, so I left it alone", name)
	}
	if svcStartOK(c, start) {
		return false, nil
	}
	e := JEntry{Type: "svc", Name: name, Start: c.Start, Delayed: c.Delayed}
	if err := w.record(e); err != nil {
		return false, err
	}
	if err := sysx.SvcSetStart(name, start, false); err != nil {
		w.void(e)
		return false, err
	}
	logf("Service %s set to %s (was %s)", name, startLabel(SvcCfg{Start: start}), startLabel(c))
	if stop && start >= 3 {
		if err := sysx.SvcStop(name); err != nil {
			logf("Service %s could not be stopped right now (%v). It stays stopped after the next restart.", name, err)
		}
	}
	return true, nil
}

func (w *Worker) taskOff(path string) (bool, error) {
	exists, enabled, err := sysx.TaskQuery(path)
	if err != nil {
		return false, err
	}
	if !exists || !enabled {
		return false, nil
	}
	e := JEntry{Type: "task", Name: path, Val: "on"}
	if err := w.record(e); err != nil {
		return false, err
	}
	if err := sysx.TaskSetEnabled(path, false); err != nil {
		w.void(e)
		return false, err
	}
	logf("Scheduled task %s turned off", path)
	return true, nil
}

func (w *Worker) powerUltimate() (bool, error) {
	list, active, err := sysx.PowerList()
	if err != nil {
		return false, err
	}
	target := ""
	for _, s := range list {
		if s.ultimate() {
			if s.GUID == active {
				return false, nil
			}
			if target == "" {
				target = s.GUID
			}
		}
	}
	if target == "" {
		g, err := sysx.PowerDuplicate(ultimateGUID)
		if err != nil {
			return false, fmt.Errorf("Windows would not add the Ultimate Performance plan: %v", err)
		}
		target = g
	}
	e := JEntry{Type: "power", Name: "activescheme", Val: active}
	if err := w.record(e); err != nil {
		return false, err
	}
	if err := sysx.PowerSetActive(target); err != nil {
		w.void(e)
		return false, err
	}
	logf("Power plan set to Ultimate Performance (%s), was %s", target, active)
	return true, nil
}

func (w *Worker) hiberSet(on bool) (bool, error) {
	v, ok := sysx.RegGet(HKLM, powerKey, "HibernateEnabled").DWord()
	cur := !ok || v != 0
	if cur == on {
		return false, nil
	}
	e := JEntry{Type: "hiber", Name: "hibernate", Val: onOff(cur)}
	if err := w.record(e); err != nil {
		return false, err
	}
	if err := sysx.SetHibernate(on); err != nil {
		w.void(e)
		return false, err
	}
	logf("Hibernation turned %s", onOff(on))
	return true, nil
}

func (w *Worker) mmSet(want bool) (bool, error) {
	cur, err := sysx.MMAgentGet()
	if err != nil {
		return false, fmt.Errorf("could not read the memory manager settings: %v", err)
	}
	on, known := cur["MemoryCompression"]
	if w.mmDone != nil {
		w.mmDone[MMOp{Want: want}.Key()] = true
	}
	if known && on == want {
		return false, nil
	}
	e := JEntry{Type: "mm", Name: "MemoryCompression", Val: onOff(!want)}
	if known {
		e.Val = onOff(on)
	}
	if err := w.record(e); err != nil {
		return false, err
	}
	if err := sysx.MMAgentSet("MemoryCompression", want); err != nil {
		w.void(e)
		return false, err
	}
	w.restart = true
	logf("Memory compression turned %s (takes effect after a restart)", onOff(want))
	return true, nil
}

// undoEntry puts one recorded setting back.
func undoEntry(e JEntry) error {
	switch e.Type {
	case "reg":
		h := parseHive(e.Hive)
		if e.Existed {
			data, err := hex.DecodeString(e.Data)
			if err != nil {
				return err
			}
			return sysx.RegSet(h, e.Path, e.Name, e.Kind, data)
		}
		if err := sysx.RegDelete(h, e.Path, e.Name); err != nil {
			return err
		}
		p := e.Path
		for i := 0; i < e.Prune && p != ""; i++ {
			if !sysx.RegDeleteKeyIfEmpty(h, p) {
				break
			}
			if j := strings.LastIndex(p, `\`); j > 0 {
				p = p[:j]
			} else {
				break
			}
		}
		return nil
	case "svc":
		return sysx.SvcSetStart(e.Name, e.Start, e.Delayed)
	case "task":
		return sysx.TaskSetEnabled(e.Name, e.Val == "on")
	case "power":
		if e.Val == "" {
			return sysx.PowerSetActive(balancedGUID)
		}
		if err := sysx.PowerSetActive(e.Val); err != nil {
			return sysx.PowerSetActive(balancedGUID)
		}
		return nil
	case "hiber":
		return sysx.SetHibernate(e.Val == "on")
	case "mm":
		return sysx.MMAgentSet(e.Name, e.Val == "on")
	case "dns":
		return sysx.SetDNS(e.Name, splitList(e.Val), splitList(e.Data))
	case "hosts":
		return writeSitesBlock(splitList(e.Val))
	}
	return fmt.Errorf("unknown record type %q", e.Type)
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// entryIdent matches journal records to the settings that tweaks control.
func entryIdent(e JEntry) string {
	t := e.Type
	if t == "void" {
		t = e.Of
	}
	switch t {
	case "reg":
		return regIdent(parseHive(e.Hive), e.Path, e.Name)
	case "svc":
		return "svc|" + strings.ToLower(e.Name)
	case "task":
		return "task|" + strings.ToLower(e.Name)
	case "power":
		return "power|scheme"
	case "hiber":
		return "hiber"
	case "mm":
		return "mm|" + strings.ToLower(e.Name)
	case "dns":
		return "dns|" + strings.ToLower(e.Name)
	case "hosts":
		return "hosts|sites"
	}
	return t + "|" + strings.ToLower(e.Name)
}

func sortedKeys[M ~map[string]V, V any](m M) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
