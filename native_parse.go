package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"regexp"
	"strings"
	"unicode/utf16"
)

// Readers for the byte layouts Windows fills in when asked for the process and
// service lists directly (64-bit). They make no system calls, so they can be
// tested on any machine. The Windows side checks the result against this
// program's own entry before trusting it, and falls back to PowerShell if the
// numbers do not add up.

const (
	spiNext    = 0x00 // ULONG NextEntryOffset
	spiWSPriv  = 0x08 // LARGE_INTEGER WorkingSetPrivateSize
	spiNameLen = 0x38 // UNICODE_STRING.Length, in bytes
	spiNamePtr = 0x40 // UNICODE_STRING.Buffer, an address inside the same buffer
	spiPID     = 0x50 // HANDLE UniqueProcessId
	spiPPID    = 0x58 // HANDLE InheritedFromUniqueProcessId
	spiMin     = 0x60 // smallest entry this reader will accept

	essStride = 56 // sizeof(ENUM_SERVICE_STATUS_PROCESSW)
	essState  = 20 // dwCurrentState
	essPID    = 44 // dwProcessId
)

func le32(b []byte, o int) uint32 { return binary.LittleEndian.Uint32(b[o:]) }
func le64(b []byte, o int) uint64 { return binary.LittleEndian.Uint64(b[o:]) }

// wideFixed reads n bytes of UTF-16 that the system placed inside buf. ptr is
// an absolute address and base is the address of buf[0].
func wideFixed(buf []byte, base, ptr uint64, n int) (string, bool) {
	if n == 0 {
		return "", true
	}
	if n < 0 || n%2 != 0 || ptr < base {
		return "", false
	}
	rel := ptr - base
	if rel+uint64(n) > uint64(len(buf)) {
		return "", false
	}
	u := make([]uint16, n/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(buf[int(rel)+2*i:])
	}
	return string(utf16.Decode(u)), true
}

// wideZ reads a zero-terminated UTF-16 string inside buf.
func wideZ(buf []byte, base, ptr uint64) (string, bool) {
	if ptr < base {
		return "", false
	}
	rel := ptr - base
	if rel >= uint64(len(buf)) {
		return "", false
	}
	var u []uint16
	for i := int(rel); i+1 < len(buf) && len(u) < 1024; i += 2 {
		c := binary.LittleEndian.Uint16(buf[i:])
		if c == 0 {
			return string(utf16.Decode(u)), true
		}
		u = append(u, c)
	}
	return "", false
}

func trimExe(n string) string {
	if len(n) > 4 && strings.EqualFold(n[len(n)-4:], ".exe") {
		return n[:len(n)-4]
	}
	return n
}

// parseProcesses reads a SYSTEM_PROCESS_INFORMATION list. Names have ".exe"
// removed so they match the names the rest of the program uses.
func parseProcesses(buf []byte, base uint64) ([]RawProc, error) {
	var out []RawProc
	off := 0
	for count := 0; count < 200000; count++ {
		if off < 0 || off+spiMin > len(buf) {
			return nil, errors.New("the process list ended early")
		}
		next := int(le32(buf, off+spiNext))
		pid := int(le64(buf, off+spiPID))
		ppid := int(le64(buf, off+spiPPID))
		name, ok := wideFixed(buf, base, le64(buf, off+spiNamePtr), int(binary.LittleEndian.Uint16(buf[off+spiNameLen:])))
		if !ok {
			name = ""
		}
		if pid == 0 {
			name = "Idle"
		} else {
			name = trimExe(name)
		}
		out = append(out, RawProc{PID: pid, PPID: ppid, Name: name, PrivBytes: le64(buf, off+spiWSPriv)})
		if next == 0 {
			return out, nil
		}
		if next < spiMin {
			return nil, errors.New("the process list is not in the expected layout")
		}
		off += next
	}
	return nil, errors.New("the process list is too long")
}

func svcStateName(s uint32) string {
	switch s {
	case 1:
		return "Stopped"
	case 2:
		return "Start Pending"
	case 3:
		return "Stop Pending"
	case 4:
		return "Running"
	case 5:
		return "Continue Pending"
	case 6:
		return "Pause Pending"
	case 7:
		return "Paused"
	}
	return ""
}

// parseServices reads count ENUM_SERVICE_STATUS_PROCESSW entries.
func parseServices(buf []byte, base uint64, count int) ([]RawSvc, error) {
	if count < 0 || count*essStride > len(buf) {
		return nil, errors.New("the service list ended early")
	}
	out := make([]RawSvc, 0, count)
	for i := 0; i < count; i++ {
		o := i * essStride
		name, ok := wideZ(buf, base, le64(buf, o))
		if !ok || name == "" {
			continue
		}
		disp, _ := wideZ(buf, base, le64(buf, o+8))
		out = append(out, RawSvc{Name: name, Display: disp, State: svcStateName(le32(buf, o+essState)), PID: int(le32(buf, o+essPID))})
	}
	return out, nil
}

type storageTemp struct {
	temp, warn int
	ok         bool
}

// parseStorageTemp reads a STORAGE_TEMPERATURE_DATA_DESCRIPTOR. The first
// temperature entry starts at byte 24 and its reading is in degrees Celsius.
func parseStorageTemp(b []byte) storageTemp {
	if len(b) < 40 {
		return storageTemp{}
	}
	count := int(binary.LittleEndian.Uint16(b[12:]))
	if count < 1 {
		return storageTemp{}
	}
	warn := int(int16(binary.LittleEndian.Uint16(b[10:])))
	t := int(int16(binary.LittleEndian.Uint16(b[26:])))
	if t <= -40 || t >= 150 || t == 0 {
		return storageTemp{}
	}
	if warn <= 0 || warn >= 200 {
		warn = 0
	}
	return storageTemp{t, warn, true}
}

var (
	taskSettingsRe = regexp.MustCompile(`(?s)<Settings>(.*?)</Settings>`)
	taskEnabledRe  = regexp.MustCompile(`<Enabled>\s*(true|false)\s*</Enabled>`)
)

// taskEnabledFromXML reads the task-level Enabled flag from schtasks /XML
// output. Triggers have their own Enabled flags, so only <Settings> counts.
func taskEnabledFromXML(xml string) bool {
	m := taskSettingsRe.FindStringSubmatch(xml)
	if m == nil {
		return true
	}
	if e := taskEnabledRe.FindStringSubmatch(m[1]); e != nil && e[1] == "false" {
		return false
	}
	return true
}

// decodeConsole turns console program output into text, whether it came out
// as UTF-16 with a byte order mark or as plain 8-bit text.
func decodeConsole(b []byte) string {
	if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
		u := make([]uint16, (len(b)-2)/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(b[2+i*2:])
		}
		return string(utf16.Decode(u))
	}
	return string(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}))
}
