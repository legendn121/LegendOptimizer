package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type StartupItem struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Source    string  `json:"source"`
	Command   string  `json:"command"`
	Enabled   bool    `json:"enabled"`
	Protected bool    `json:"protected"`
	Note      string  `json:"note"`
	MB        float64 `json:"mb"`

	proc         string
	approvedHive Hive
	approvedPath string
	approvedName string
}

const approvedBase = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\`

type startupSource struct {
	key, label   string
	hive         Hive
	runPath      string
	approvedHive Hive
	approvedPath string
}

var startupSources = []startupSource{
	{"hkcu-run", "Your account", HKCU, `Software\Microsoft\Windows\CurrentVersion\Run`, HKCU, approvedBase + `Run`},
	{"hklm-run", "All users", HKLM, `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, HKLM, approvedBase + `Run`},
	{"hklm-run32", "All users, 32-bit", HKLM, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`, HKLM, approvedBase + `Run32`},
}

var startupNotes = []struct {
	re   *regexp.Regexp
	note string
}{
	{regexp.MustCompile(`(?i)onedrive`), "Syncs your OneDrive folders. Turning this off stops the sync from starting by itself."},
	{regexp.MustCompile(`(?i)msedge|microsoftedge|edgeupdate`), "Helps Edge start faster. Safe to turn off if you do not use Edge."},
	{regexp.MustCompile(`(?i)teams`), "Microsoft Teams. Turn off if you do not use it."},
	{regexp.MustCompile(`(?i)skype`), "Skype. Turn off if you do not use it."},
	{regexp.MustCompile(`(?i)spotify`), "Spotify. You can open it yourself when you want music."},
	{regexp.MustCompile(`(?i)discord`), "Discord. Turn off if you would rather open it yourself."},
	{regexp.MustCompile(`(?i)steam`), "Steam. Turn off if you do not launch games right away."},
	{regexp.MustCompile(`(?i)epic`), "Epic Games launcher. Safe to open only when needed."},
	{regexp.MustCompile(`(?i)yourphone|phonelink|phone ?link`), "Phone Link. Safe to turn off if you do not use it."},
	{regexp.MustCompile(`(?i)lively`), "Your animated wallpaper app. Turning this off only stops it starting by itself."},
	{regexp.MustCompile(`(?i)rainmeter`), "Rainmeter skins. Turning this off only stops it starting by itself."},
	{regexp.MustCompile(`(?i)adobe|acrobat|creative cloud`), "Adobe helper. Usually safe to turn off."},
}

func noteFor(name, command string) string {
	s := name + " " + command
	for _, n := range startupNotes {
		if n.re.MatchString(s) {
			return n.note
		}
	}
	return ""
}

func baseNoExt(p string) string {
	p = strings.ReplaceAll(strings.Trim(p, `" `), "/", `\`)
	if i := strings.LastIndex(p, `\`); i >= 0 {
		p = p[i+1:]
	}
	return strings.TrimSuffix(strings.ToLower(p), ".exe")
}

// procFromCommand guesses the process a startup command will become, so the
// list can show how much memory it is using now.
func procFromCommand(cmd string) string {
	lc := strings.ToLower(cmd)
	if i := strings.Index(lc, "--processstart"); i >= 0 {
		f := strings.Fields(cmd[i+len("--processstart"):])
		if len(f) > 0 {
			return baseNoExt(f[0])
		}
	}
	return baseNoExt(imageExe(cmd))
}

func isEnabled(v RegValue) bool {
	if !v.Exists || len(v.Data) == 0 {
		return true
	}
	return v.Data[0]&1 == 0
}

func scanStartup(procMB map[string]float64) []*StartupItem {
	var items []*StartupItem
	add := func(it *StartupItem) {
		it.MB = procMB[it.proc]
		it.Protected = protectedStartup(it.Name, it.Command)
		it.Note = noteFor(it.Name, it.Command)
		items = append(items, it)
	}
	for _, src := range startupSources {
		for _, name := range sysx.RegNames(src.hive, src.runPath) {
			if name == "" {
				continue
			}
			v := sysx.RegGet(src.hive, src.runPath, name)
			cmd, _ := v.Str()
			it := &StartupItem{
				ID: src.key + "|" + name, Name: name, Source: fmt.Sprintf("%s, registry", src.label), Command: cmd,
				proc: procFromCommand(cmd), approvedHive: src.approvedHive, approvedPath: src.approvedPath, approvedName: name,
			}
			it.Enabled = isEnabled(sysx.RegGet(src.approvedHive, src.approvedPath, name))
			add(it)
		}
	}
	folders := []struct {
		key, label, dir string
		approved        Hive
	}{
		{"hkcu-folder", "Your account", sysx.Getenv("APPDATA") + `\Microsoft\Windows\Start Menu\Programs\Startup`, HKCU},
		{"hklm-folder", "All users", sysx.Getenv("ProgramData") + `\Microsoft\Windows\Start Menu\Programs\Startup`, HKLM},
	}
	for _, fo := range folders {
		for _, file := range sysx.ListDir(fo.dir) {
			if strings.EqualFold(file, "desktop.ini") {
				continue
			}
			base := file
			if i := strings.LastIndex(base, "."); i > 0 {
				base = base[:i]
			}
			it := &StartupItem{
				ID: fo.key + "|" + file, Name: base, Source: fmt.Sprintf("%s, Startup folder", fo.label), Command: fo.dir + `\` + file,
				proc: strings.ToLower(base), approvedHive: fo.approved, approvedPath: approvedBase + `StartupFolder`, approvedName: file,
			}
			it.Enabled = isEnabled(sysx.RegGet(fo.approved, approvedBase+`StartupFolder`, file))
			add(it)
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Enabled != items[j].Enabled {
			return items[i].Enabled
		}
		return items[i].MB > items[j].MB
	})
	return items
}

type ServiceItem struct {
	Name      string  `json:"name"`
	Display   string  `json:"display"`
	Start     string  `json:"start"`
	MB        float64 `json:"mb"`
	Protected bool    `json:"protected"`
	Note      string  `json:"note"`
	Running   bool    `json:"running"`
}

// scanServices lists automatic services that do not come from Windows.
func scanServices(snap *RawSnapshot, mbByPID map[int]float64) []*ServiceItem {
	live := map[string]RawSvc{}
	for _, s := range snap.Svcs {
		live[strings.ToLower(s.Name)] = s
	}
	var out []*ServiceItem
	for _, name := range sysx.RegSubKeys(HKLM, strings.TrimSuffix(svcKey, `\`)) {
		if v, ok := sysx.RegGet(HKLM, svcKey+name, "Start").DWord(); !ok || v != 2 {
			continue
		}
		c := readSvc(name)
		if !c.Exists || c.Image == "" || c.Type&0x3 != 0 || c.Type&0x40 != 0 || isMicrosoftImage(c.Image) {
			continue
		}
		rs := live[strings.ToLower(name)]
		it := &ServiceItem{Name: name, Display: rs.Display, Start: startLabel(c), Running: rs.State == "Running"}
		if it.Display == "" {
			it.Display = c.Display
		}
		if it.Display == "" {
			it.Display = name
		}
		if c.Type&0x10 != 0 && rs.PID > 0 {
			it.MB = mbByPID[rs.PID]
		}
		if p, why := protectedService(c); p {
			it.Protected = true
			it.Note = why
		}
		out = append(out, it)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Protected != out[j].Protected {
			return !out[i].Protected
		}
		if out[i].MB != out[j].MB {
			return out[i].MB > out[j].MB
		}
		return strings.ToLower(out[i].Display) < strings.ToLower(out[j].Display)
	})
	return out
}
