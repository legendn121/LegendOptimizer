package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// Every change is written to the journal before it is made, so it can always
// be put back, even if the program or the PC stops half way.
type JEntry struct {
	Run     string `json:"run"`
	Time    string `json:"time"`
	Type    string `json:"type"` // reg or svc
	Hive    string `json:"hive,omitempty"`
	Path    string `json:"path,omitempty"`
	Name    string `json:"name"`
	Existed bool   `json:"existed,omitempty"`
	Kind    uint32 `json:"kind,omitempty"`
	Data    string `json:"data,omitempty"` // hex
	Start   uint32 `json:"start,omitempty"`
	Delayed bool   `json:"delayed,omitempty"`
	Prune   int    `json:"prune,omitempty"` // empty registry keys to remove on undo
	Val     string `json:"val,omitempty"`   // old state for tasks, power, DNS, blocked sites
	Of      string `json:"of,omitempty"`    // for "void": the type of the record it cancels
}

type Journal struct {
	mu   sync.Mutex
	path string
	run  string
}

func newJournal(run string) *Journal {
	return &Journal{path: dataPath("journal.jsonl"), run: run}
}

func (j *Journal) Add(e JEntry) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	e.Run = j.run
	e.Time = time.Now().Format(time.RFC3339)
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(sysx.DataDir(), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(j.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(b, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

func readJournal() []JEntry {
	f, err := os.Open(dataPath("journal.jsonl"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []JEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e JEntry
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		if e.Type == "void" {
			// The change after this record failed, so the record never applied.
			id := entryIdent(e)
			for i := len(out) - 1; i >= 0; i-- {
				if out[i].Run == e.Run && entryIdent(out[i]) == id {
					out = append(out[:i], out[i+1:]...)
					break
				}
			}
			continue
		}
		out = append(out, e)
	}
	return out
}

// writeJournal replaces the journal with the given records (used after undoing
// some of them). It writes a new file and then swaps it in.
func writeJournal(entries []JEntry) error {
	p := dataPath("journal.jsonl")
	if len(entries) == 0 {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	var b strings.Builder
	for _, e := range entries {
		line, err := json.Marshal(e)
		if err != nil {
			return err
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func journalCount() int { return len(readJournal()) }

func (e JEntry) describe() string {
	switch e.Type {
	case "svc":
		return fmt.Sprintf("Service %s was %s", e.Name, startLabel(SvcCfg{Start: e.Start, Delayed: e.Delayed}))
	case "task":
		return fmt.Sprintf("Scheduled task %s was %s", e.Name, e.Val)
	case "power":
		return "Power plan was " + e.Val
	case "hiber":
		return "Hibernation was " + e.Val
	case "mm":
		return "Memory compression was " + e.Val
	case "dns":
		v := e.Val
		if v == "" {
			v = "automatic"
		}
		return fmt.Sprintf("DNS on %s was %s", e.Path, v)
	case "hosts":
		return fmt.Sprintf("Blocked sites list had %d sites", len(splitList(e.Val)))
	}
	n := e.Name
	if n == "" {
		n = "(Default)"
	}
	return fmt.Sprintf("%s\\%s  %s", e.Hive, e.Path, n)
}

// Log lines go to one text file the person can open.
var logMu sync.Mutex

func logf(format string, a ...any) {
	logMu.Lock()
	defer logMu.Unlock()
	_ = os.MkdirAll(sysx.DataDir(), 0o755)
	f, err := os.OpenFile(dataPath("log.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s  %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, a...))
}

func readLogTail(n int) []string {
	b, err := os.ReadFile(dataPath("log.txt"))
	if err != nil {
		return []string{}
	}
	lines := strings.Split(strings.TrimRight(string(b), "\r\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}
