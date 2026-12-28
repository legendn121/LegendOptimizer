package main

import (
	"encoding/hex"
	"errors"
	"net/netip"
	"regexp"
	"strings"
)

// Undo runs with administrator rights, but its list is a file that other
// programs on this PC may be able to replace. So a record is only put back if
// it is about something this app changes. Anything else is left alone.

var errNotOurs = errors.New("this app never changes that, so it was left alone")

var adapterGUIDRe = regexp.MustCompile(`^\{[0-9A-Fa-f]{8}(-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}\}$`)

// Settings that older versions changed and this one no longer lists.
var retiredIdents = []string{
	TaskOp{Path: appExp + `SdbinstMergeDbTask`}.Ident(),
}

type undoGuard struct{ known map[string]bool }

func newUndoGuard(d *ScanData) *undoGuard {
	g := &undoGuard{known: map[string]bool{}}
	for _, t := range d.Tweaks {
		for _, o := range t.Ops {
			g.known[o.Ident()] = true
		}
	}
	for _, id := range retiredIdents {
		g.known[id] = true
	}
	return g
}

// check returns nil if the record is one this app could have written.
func (g *undoGuard) check(e JEntry) error {
	ok := false
	switch e.Type {
	case "reg":
		ok = g.regOK(e)
	case "svc":
		ok = g.svcOK(e)
	case "task":
		ok = g.known[entryIdent(e)] && (e.Val == "on" || e.Val == "off")
	case "mm":
		ok = g.known[entryIdent(e)] && (e.Val == "on" || e.Val == "off")
	case "hiber":
		ok = e.Val == "on" || e.Val == "off"
	case "power":
		ok = e.Val == "" || adapterGUIDRe.MatchString("{"+e.Val+"}")
	case "dns":
		ok = dnsOK(e)
	case "hosts":
		ok = true // only ever writes this app's own block of 0.0.0.0 lines
	}
	if !ok {
		return errNotOurs
	}
	return nil
}

func (g *undoGuard) regOK(e JEntry) bool {
	if e.Hive != "HKLM" && e.Hive != "HKCU" {
		return false
	}
	if e.Existed {
		switch e.Kind {
		case regSZ, regExpandSZ, regBinary, regDWord, regMultiSZ, regQWord:
		default:
			return false
		}
		if _, err := hex.DecodeString(e.Data); err != nil || len(e.Data) > 128<<10 {
			return false
		}
	}
	if g.known[entryIdent(e)] {
		return true
	}
	// Apps switched off at startup: Windows keeps an on/off mark for each one.
	for _, k := range []string{`Run`, `Run32`, `StartupFolder`} {
		if strings.EqualFold(e.Path, approvedBase+k) {
			return e.Name != "" && (!e.Existed || e.Kind == regBinary)
		}
	}
	// Network cards: the card may have been swapped since.
	if e.Hive == "HKLM" && len(e.Path) > len(tcpipIf) && strings.EqualFold(e.Path[:len(tcpipIf)], tcpipIf) {
		return adapterGUIDRe.MatchString(e.Path[len(tcpipIf):]) &&
			(strings.EqualFold(e.Name, "TcpAckFrequency") || strings.EqualFold(e.Name, "TCPNoDelay")) &&
			(!e.Existed || e.Kind == regDWord)
	}
	return false
}

// svcOK: undo only ever turns a service back up, to Automatic or Manual. It
// never switches one off. Services that aren't part of a tweak are the ones
// picked on the Startup page, which all came from other companies' apps and
// were all Automatic.
func (g *undoGuard) svcOK(e JEntry) bool {
	if e.Start != 2 && e.Start != 3 {
		return false
	}
	if g.known[entryIdent(e)] {
		return true
	}
	if e.Name == "" || strings.ContainsAny(e.Name, `\/"`) || e.Start != 2 {
		return false
	}
	c := readSvc(e.Name)
	return !c.Exists || (c.Type&0x3 == 0 && !isMicrosoftImage(c.Image))
}

func dnsOK(e JEntry) bool {
	if !adapterGUIDRe.MatchString(e.Name) {
		return false
	}
	for _, ip := range append(splitList(e.Val), splitList(e.Data)...) {
		if _, err := netip.ParseAddr(ip); err != nil {
			return false
		}
	}
	return true
}
