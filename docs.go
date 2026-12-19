package main

import (
	"fmt"
	"strings"
)

var presetNames = map[int]string{1: "Minimal", 2: "Standard", 3: "Advanced", 4: "Clean", 0: "Only if you pick it"}

// catalogText lists every setting in plain text, for the README.
func catalogText() string {
	c := &evalCtx{facts: &Facts{RAMKB: 16 * 1024 * 1024, AnySSD: true}, procs: map[string]bool{}}
	ts := buildCatalog(c)
	var b strings.Builder
	n := 0
	for _, g := range groupOrder {
		var rows []*Tweak
		for _, t := range ts {
			if t.Group == g && !t.Hidden {
				rows = append(rows, t)
			}
		}
		if len(rows) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n%s\n%s\n", g, strings.Repeat("-", len(g)))
		for _, t := range rows {
			n++
			fmt.Fprintf(&b, "%3d. %s\n     %s\n     Preset: %s. Risk: %s. Source: %s.\n", n, t.Title, t.Effect, presetNames[t.Preset], t.Risk, t.Source)
			if t.Caution != "" {
				fmt.Fprintf(&b, "     Note: %s\n", t.Caution)
			}
			for _, o := range t.Ops {
				fmt.Fprintf(&b, "       - %s\n", o.Target())
			}
		}
	}
	return fmt.Sprintf("Legend Optimizer %s: %d settings\n", appVersion, n) + b.String()
}

func printCatalog() { fmt.Print(catalogText()) }
