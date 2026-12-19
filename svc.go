package main

import (
	"regexp"
	"strings"
)

const svcKey = `SYSTEM\CurrentControlSet\Services\`

// SvcCfg is a service's configuration as stored in the registry.
type SvcCfg struct {
	Name    string
	Exists  bool
	Start   uint32 // 0 boot, 1 system, 2 automatic, 3 manual, 4 disabled
	Delayed bool
	Type    uint32
	Image   string
	Display string
}

func readSvc(name string) SvcCfg {
	p := svcKey + name
	start, ok := sysx.RegGet(HKLM, p, "Start").DWord()
	if !ok {
		return SvcCfg{Name: name}
	}
	c := SvcCfg{Name: name, Exists: true, Start: start}
	if v, ok := sysx.RegGet(HKLM, p, "DelayedAutostart").DWord(); ok {
		c.Delayed = v == 1
	}
	if v, ok := sysx.RegGet(HKLM, p, "Type").DWord(); ok {
		c.Type = v
	}
	if s, ok := sysx.RegGet(HKLM, p, "ImagePath").Str(); ok {
		c.Image = s
	}
	if s, ok := sysx.RegGet(HKLM, p, "DisplayName").Str(); ok && !strings.HasPrefix(s, "@") {
		c.Display = s
	}
	return c
}

func startLabel(c SvcCfg) string {
	switch c.Start {
	case 0:
		return "Boot"
	case 1:
		return "System"
	case 2:
		if c.Delayed {
			return "Automatic (delayed)"
		}
		return "Automatic"
	case 3:
		return "Manual"
	case 4:
		return "Disabled"
	}
	return "Unknown"
}

func (c SvcCfg) label() string {
	if c.Display != "" && !strings.EqualFold(c.Display, c.Name) {
		return c.Display + " (" + c.Name + ")"
	}
	return c.Name
}

var imageExeRe = regexp.MustCompile(`(?i)^\s*("([^"]+)"|(\S+?\.exe))`)

// imageExe pulls the program path out of a service ImagePath.
func imageExe(image string) string {
	m := imageExeRe.FindStringSubmatch(image)
	if m == nil {
		return strings.TrimSpace(image)
	}
	if m[2] != "" {
		return m[2]
	}
	return m[3]
}

// isMicrosoftImage is true for services whose program ships with Windows or
// with a Microsoft product. Those are managed by the tweaks, not listed.
func isMicrosoftImage(image string) bool {
	l := strings.ToLower(image)
	if strings.Contains(l, `\driverstore\`) {
		return false // vendor driver packages (NVIDIA, Realtek...) live under System32
	}
	for _, k := range []string{`%systemroot%`, `\windows\system32\`, `\windows\syswow64\`, `\windows\microsoft.net\`, `\windows defender`, `\windowsapps\`, `\microsoft\`, `\microsoft shared\`, `\microsoft office\`, `\windows\servicing\`, `\windows\winsxs\`} {
		if strings.Contains(l, k) {
			return true
		}
	}
	return strings.HasPrefix(l, `system32\`) || strings.HasPrefix(l, `\systemroot\`)
}
