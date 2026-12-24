package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"time"
)

// A checkup is a plain score for how the PC is doing right now, worked out
// from things the app already measures. Each one is saved, so the next
// checkup can say whether things got better or worse, and why.

type CheckReason struct {
	Good  bool   `json:"good"`
	Text  string `json:"text"`
	Fix   string `json:"fix,omitempty"`   // what the button does, like an AuditItem
	Label string `json:"label,omitempty"` // the button
	Why   string `json:"why,omitempty"`
}

type CheckPoint struct {
	At      string  `json:"at"`
	Score   int     `json:"score"`
	UsedMB  float64 `json:"usedMb"`
	Startup int     `json:"startup"`
	FreeGB  float64 `json:"freeGb"`
}

type Checkup struct {
	Score   int           `json:"score"`
	Grade   string        `json:"grade"`   // Great, Good, Okay, Struggling
	Verdict string        `json:"verdict"` // one line, like "Nothing is slowing it down"
	Reasons []CheckReason `json:"reasons"`
	Prev    *CheckPoint   `json:"prev,omitempty"`    // the last checkup from an earlier session
	Delta   int           `json:"delta"`             // score now minus Prev
	Change  []string      `json:"change,omitempty"`  // what changed since Prev, in words
	SavedMB float64       `json:"savedMb,omitempty"` // less memory in use than the very first scan
	SavedAt string        `json:"savedAt,omitempty"` // when that first scan was
	History []int         `json:"history,omitempty"` // recent scores, oldest first
}

type checkInput struct {
	TotalMB, UsedMB float64
	Startup         int // programs that start with Windows and could be stopped
	UptimeSec       uint64
	FreeGB, DiskGB  float64 // system drive
	Restart         bool
	Drift           int
	Warn            []AuditItem // things that cost performance
	Baseline        *Baseline
}

func checkInputFrom(r *ScanResult) checkInput {
	in := checkInput{TotalMB: r.TotalMB, UsedMB: r.UsedMB, UptimeSec: r.Facts.UptimeSec, Drift: len(r.Drift), Baseline: r.Baseline}
	for _, s := range r.Startup {
		if s.Enabled && !s.Protected {
			in.Startup++
		}
	}
	for _, a := range r.Audit {
		if a.Level == "warn" {
			in.Warn = append(in.Warn, a)
		}
	}
	sys := strings.TrimSuffix(strings.ToUpper(sysx.Getenv("SystemDrive")), "\\")
	if sys == "" {
		sys = "C:"
	}
	for _, v := range sysx.Volumes() {
		if strings.EqualFold(strings.TrimSuffix(v.Letter, "\\"), sys) || (len(v.Letter) > 0 && strings.EqualFold(v.Letter[:1], sys[:1])) {
			in.FreeGB, in.DiskGB = v.FreeGB, v.TotalGB
			break
		}
	}
	in.Restart = restartPending()
	return in
}

func gb1(mb float64) string { return fmt.Sprintf("%.1f GB", mb/1024) }

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// scoreCheckup turns the readings into a score out of 100 and the reasons for it.
func scoreCheckup(in checkInput) *Checkup {
	c := &Checkup{}
	pen := 0.0
	worst, worstPen := "", 0.0
	bad := func(p float64, text, verdict, fix, label string) {
		pen += p
		c.Reasons = append(c.Reasons, CheckReason{Text: text, Fix: fix, Label: label})
		if p > worstPen {
			worst, worstPen = verdict, p
		}
	}
	good := func(text string) { c.Reasons = append(c.Reasons, CheckReason{Good: true, Text: text}) }

	if in.TotalMB > 0 {
		use := in.UsedMB / in.TotalMB * 100
		free := in.TotalMB - in.UsedMB
		switch {
		case use <= 55:
			good(fmt.Sprintf("Plenty of memory free: %s of %s", gb1(free), gb1(in.TotalMB)))
		case use <= 70:
			pen += (use - 55) / 15 * 8
			good(fmt.Sprintf("Memory is fine: %s of %s free", gb1(free), gb1(in.TotalMB)))
		case use <= 85:
			bad(8+(use-70)/15*14, fmt.Sprintf("Memory is getting full: %s free of %s", gb1(free), gb1(in.TotalMB)), "Memory is getting full", "free-memory", "Free up memory")
		default:
			bad(22+math.Min(13, (use-85)/15*13), fmt.Sprintf("Memory is almost full: only %s free", gb1(free)), "Memory is almost full, so programs have to wait", "free-memory", "Free up memory")
		}
	}
	switch {
	case in.Startup <= 4:
		good(fmt.Sprintf("Only %s start with Windows", plural(in.Startup, "program", "programs")))
	default:
		bad(math.Min(15, float64(in.Startup-4)*2), fmt.Sprintf("%d programs start with Windows", in.Startup), "Too many programs start with Windows", "page:startup", "Open Startup")
	}
	if in.DiskGB > 0 {
		pct := in.FreeGB / in.DiskGB * 100
		switch {
		case pct >= 20:
			good(fmt.Sprintf("%.0f GB free on your system drive", in.FreeGB))
		case pct >= 10:
			bad(5+(20-pct)/10*7, fmt.Sprintf("System drive is getting full: %.0f GB free", in.FreeGB), "Your system drive is getting full", "open:storage", "See what fills it")
		default:
			bad(20, fmt.Sprintf("System drive is nearly full: %.0f GB free", in.FreeGB), "Your system drive is nearly full", "open:storage", "See what fills it")
		}
	}
	days := float64(in.UptimeSec) / 86400
	switch {
	case days >= 7:
		bad(10, fmt.Sprintf("Running for %.0f days without a restart", days), "It has not been restarted in a week", "", "")
	case days >= 3:
		bad(4, fmt.Sprintf("Running for %.0f days without a restart", days), "A restart would freshen it up", "", "")
	}
	if in.Restart {
		bad(5, "Windows is waiting for a restart to finish updates", "Windows is waiting for a restart", "", "")
	}
	if in.Drift > 0 {
		bad(math.Min(10, float64(in.Drift)*3), "Windows changed "+plural(in.Drift, "of your settings", "of your settings")+" back", "Windows changed some of your settings back", "page:updates", "See which")
	}
	for i, a := range in.Warn {
		if i < 5 {
			bad(2, a.Title, a.Title, a.Fix, a.Label)
			c.Reasons[len(c.Reasons)-1].Why = a.Why
		}
	}
	c.Score = int(math.Round(math.Max(0, math.Min(100, 100-pen))))
	switch {
	case c.Score >= 85:
		c.Grade = "Great"
	case c.Score >= 70:
		c.Grade = "Good"
	case c.Score >= 50:
		c.Grade = "Okay"
	default:
		c.Grade = "Struggling"
	}
	c.Verdict = "Nothing is slowing it down"
	if worstPen >= 4 {
		c.Verdict = worst
	}
	// Bad news first.
	sort.SliceStable(c.Reasons, func(i, j int) bool { return !c.Reasons[i].Good && c.Reasons[j].Good })
	if b := in.Baseline; b != nil && in.UsedMB > 0 {
		if t, err := time.Parse(time.RFC3339, b.At); err == nil && time.Since(t) > time.Hour {
			if d := b.UsedMB - in.UsedMB; d >= 300 {
				c.SavedMB, c.SavedAt = math.Round(d), b.At
			}
		}
	}
	return c
}

func readCheckups() []CheckPoint {
	var h []CheckPoint
	if b, err := os.ReadFile(dataPath("checkups.json")); err == nil {
		_ = json.Unmarshal(b, &h)
	}
	return h
}

// recordCheckup scores this scan, compares it with the last checkup from an
// earlier session (at least an hour old), and saves it. Scans within the same
// hour replace each other, so rescanning does not fill the history.
func recordCheckup(in checkInput, now time.Time) *Checkup {
	c := scoreCheckup(in)
	h := readCheckups()
	point := CheckPoint{At: now.Format(time.RFC3339), Score: c.Score, UsedMB: math.Round(in.UsedMB), Startup: in.Startup, FreeGB: math.Round(in.FreeGB*10) / 10}
	if n := len(h); n > 0 {
		if t, err := time.Parse(time.RFC3339, h[n-1].At); err == nil && now.Sub(t) < time.Hour {
			h = h[:n-1]
		}
	}
	if n := len(h); n > 0 {
		p := h[n-1]
		c.Prev = &p
		c.Delta = c.Score - p.Score
		if d := in.UsedMB - p.UsedMB; math.Abs(d) >= 300 {
			if d < 0 {
				c.Change = append(c.Change, fmt.Sprintf("%s less memory in use", gb1(-d)))
			} else {
				c.Change = append(c.Change, fmt.Sprintf("%s more memory in use", gb1(d)))
			}
		}
		if d := in.Startup - p.Startup; d != 0 {
			if d < 0 {
				c.Change = append(c.Change, plural(-d, "fewer program starts", "fewer programs start")+" with Windows")
			} else {
				c.Change = append(c.Change, plural(d, "more program starts", "more programs start")+" with Windows")
			}
		}
		if d := in.FreeGB - p.FreeGB; math.Abs(d) >= 5 {
			if d < 0 {
				c.Change = append(c.Change, fmt.Sprintf("%.0f GB less free space", -d))
			} else {
				c.Change = append(c.Change, fmt.Sprintf("%.0f GB more free space", d))
			}
		}
	}
	h = append(h, point)
	if len(h) > 60 {
		h = h[len(h)-60:]
	}
	for _, x := range h[max(0, len(h)-12):] {
		c.History = append(c.History, x.Score)
	}
	if b, err := json.Marshal(h); err == nil {
		_ = os.MkdirAll(sysx.DataDir(), 0o755)
		_ = os.WriteFile(dataPath("checkups.json"), b, 0o644)
	}
	return c
}

// healthTitle is the notification title, like "PC health 92: Great".
func healthTitle(c *Checkup) string {
	return tr("PC health {0}: {1}", fmt.Sprint(c.Score), tr(c.Grade))
}

// checkupLine is the notification text, like "Up 4 since last time. 9.1 GB
// memory free. Nothing is slowing it down."
func checkupLine(c *Checkup, in checkInput) string {
	var parts []string
	if c.Prev != nil {
		switch {
		case c.Delta > 0:
			parts = append(parts, tr("Up {0} since last time.", fmt.Sprint(c.Delta)))
		case c.Delta < 0:
			parts = append(parts, tr("Down {0} since last time.", fmt.Sprint(-c.Delta)))
		default:
			parts = append(parts, tr("Same as last time."))
		}
	}
	if in.TotalMB > 0 {
		parts = append(parts, tr("{0} memory free.", gb1(in.TotalMB-in.UsedMB)))
	}
	parts = append(parts, tr(c.Verdict)+".")
	return strings.Join(parts, " ")
}
