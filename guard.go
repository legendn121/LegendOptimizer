package main

import (
	"regexp"
	"strings"
)

// Things this tool never changes, whatever is ticked. They are the parts of
// Windows or your hardware that the PC relies on.
var protectedSvcNames = toSet(
	"windefend", "wdnissvc", "wdfilter", "sense", "securityhealthservice", "wscsvc",
	"wuauserv", "usosvc", "waasmedicsvc", "bits", "trustedinstaller", "clipsvc",
	"installservice", "appxsvc", "licensemanager", "storsvc", "wsearch",
	"audiosrv", "audioendpointbuilder", "xblauthmanager", "xblgamesave", "xboxgipsvc",
	"xboxnetapisvc", "gamingservices", "gamingservicesnet", "rpcss", "rpceptmapper",
	"dcomlaunch", "dhcp", "dnscache", "wlansvc", "bfe", "mpssvc",
	"textinputmanagementservice", "tabletinputservice", "winmgmt", "eventlog",
	"plugplay", "power", "profsvc", "usermanager", "schedule", "sens",
	"shellhwdetection", "themes", "nsi", "netprofm", "nlasvc", "lanmanworkstation",
	"lanmanserver", "cryptsvc", "keyiso", "samss", "lsm", "spooler", "wpnservice",
	"webthreatdefsvc",
)

var vendorSvcRe = regexp.MustCompile(`(?i)(nvidia|nvcontainer|nvdisplay|nvagent|nvtelemetry|nvnode|fvsvc|realtek|rtkaud|waves ?maxx|nahimic|intel|igfx|\bamd\b|radeon|defender|windows security|claude|anthropic|xbox|gaming ?services)`)

var protectedStartupRe = regexp.MustCompile(`(?i)(securityhealth|windows ?defender|msmpeng|nvidia|nvbackend|nvcpl|nvtray|nvcontainer|nvdisplay|rtkauduservice|realtek|rthdv|ravbg|ravcpl|waves ?maxx|nahimic|igfx|intel|\bamd\b|radeon|ctfmon|claude)`)

// protectedService says whether a service must be left alone and why.
func protectedService(c SvcCfg) (bool, string) {
	if protectedSvcNames[strings.ToLower(c.Name)] {
		return true, "Part of Windows. Left alone."
	}
	if vendorSvcRe.MatchString(c.Name + " " + c.Display + " " + c.Image) {
		return true, "Driver, security or your setup. Left alone."
	}
	if c.Start == 0 || c.Start == 1 {
		return true, "Needed to start Windows. Left alone."
	}
	return false, ""
}

func protectedStartup(name, command string) bool {
	return protectedStartupRe.MatchString(name + " " + command)
}
