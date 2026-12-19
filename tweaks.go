package main

import "strings"

type Change struct {
	Target string `json:"target"`
	Now    string `json:"now"`
	After  string `json:"after"`
}

// Tweak is one switch in the app. It is made of one or more settings (Ops).
type Tweak struct {
	ID, Group, Title, Effect, Helps, Risk, Detail, Caution string
	Preset                                                 int // 1 minimal, 2 standard, 3 advanced, 4 clean, 0 never preselected
	Restart                                                bool
	SignOut                                                bool
	Hidden                                                 bool   // only offered as a fix on the Updates page
	Source                                                 string // where the idea comes from, shown in details
	SaveLo                                                 float64
	SaveHi                                                 float64
	Ops                                                    []Op

	State   string // off, on, partial, unavailable
	Pending bool   // set, waiting for a restart
	Changes []Change
	avail   []Op
}

type TweakView struct {
	ID      string   `json:"id"`
	Group   string   `json:"group"`
	Title   string   `json:"title"`
	Effect  string   `json:"effect"`
	Helps   string   `json:"helps"`
	Risk    string   `json:"risk"`
	Preset  int      `json:"preset"`
	Detail  string   `json:"detail"`
	Caution string   `json:"caution"`
	Restart bool     `json:"restart"`
	SignOut bool     `json:"signOut"`
	Hidden  bool     `json:"hidden"`
	Source  string   `json:"source"`
	SaveLo  float64  `json:"saveLo"`
	SaveHi  float64  `json:"saveHi"`
	State   string   `json:"state"`
	Pending bool     `json:"pending"`
	Count   int      `json:"count"`
	Changes []Change `json:"changes"`
}

func (t *Tweak) view() TweakView {
	ch := t.Changes
	if ch == nil {
		ch = []Change{}
	}
	return TweakView{t.ID, t.Group, t.Title, t.Effect, t.Helps, t.Risk, t.Preset, t.Detail, t.Caution,
		t.Restart, t.SignOut, t.Hidden, t.Source, t.SaveLo, t.SaveHi, t.State, t.Pending, len(t.avail), ch}
}

func (t *Tweak) add(o Op) *Tweak { t.Ops = append(t.Ops, o); return t }

func (t *Tweak) dword(h Hive, path, name string, v uint32) *Tweak {
	return t.add(RegOp{Hive: h, Path: path, Name: name, Kind: regDWord, Data: dwordBytes(v)})
}

func (t *Tweak) text(h Hive, path, name, v string) *Tweak {
	return t.add(RegOp{Hive: h, Path: path, Name: name, Kind: regSZ, Data: utf16Bytes(v)})
}

// prune lets undo remove keys this tweak created, when they end up empty.
func (t *Tweak) prune(n int) *Tweak {
	if k := len(t.Ops) - 1; k >= 0 {
		if r, ok := t.Ops[k].(RegOp); ok {
			r.Prune = n
			t.Ops[k] = r
		}
	}
	return t
}

func (t *Tweak) svc(name string, start uint32, stop bool) *Tweak {
	return t.add(SvcOp{Name: name, Start: start, Stop: stop})
}

func (t *Tweak) tasks(paths ...string) *Tweak {
	for _, p := range paths {
		t.add(TaskOp{Path: p})
	}
	return t
}

func (t *Tweak) warn(s string) *Tweak        { t.Caution = s; return t }
func (t *Tweak) needsRestart() *Tweak        { t.Restart = true; return t }
func (t *Tweak) needsSignOut() *Tweak        { t.SignOut = true; return t }
func (t *Tweak) hide() *Tweak                { t.Hidden = true; return t }
func (t *Tweak) from(s string) *Tweak        { t.Source = s; return t }
func (t *Tweak) saves(lo, hi float64) *Tweak { t.SaveLo, t.SaveHi = lo, hi; return t }
func (t *Tweak) preset(p int) *Tweak         { t.Preset = p; return t }
func (t *Tweak) detail(more string) *Tweak {
	t.Detail = strings.TrimSpace(t.Detail + " " + more)
	return t
}

// evaluate reads the current state of everything the tweak touches.
func (t *Tweak) evaluate(c *evalCtx) {
	t.Changes = nil
	t.avail = nil
	t.Pending = false
	total, on := 0, 0
	for _, o := range t.Ops {
		st := o.Check(c)
		if !st.Avail {
			continue
		}
		t.avail = append(t.avail, o)
		total++
		if st.OK {
			on++
			if st.Pending {
				t.Pending = true
			}
			continue
		}
		t.Changes = append(t.Changes, Change{Target: o.Target(), Now: st.Now, After: st.After})
	}
	switch {
	case total == 0:
		t.State = "unavailable"
	case on == total:
		t.State = "on"
	case on == 0:
		t.State = "off"
	default:
		t.State = "partial"
	}
}
