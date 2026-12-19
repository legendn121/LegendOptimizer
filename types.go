package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf16"
)

// Hive is one of the two registry roots this tool touches.
type Hive int

const (
	HKLM Hive = iota
	HKCU
)

func (h Hive) String() string {
	if h == HKCU {
		return "HKCU"
	}
	return "HKLM"
}

func parseHive(s string) Hive {
	if strings.EqualFold(s, "HKCU") {
		return HKCU
	}
	return HKLM
}

const (
	regSZ       uint32 = 1
	regExpandSZ uint32 = 2
	regBinary   uint32 = 3
	regDWord    uint32 = 4
	regMultiSZ  uint32 = 7
	regQWord    uint32 = 11
)

// RegValue is a registry value exactly as stored (raw bytes plus type), so it
// can be written back unchanged when a change is undone.
type RegValue struct {
	Exists bool
	Kind   uint32
	Data   []byte
}

func dwordBytes(v uint32) []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, v)
	return b
}

func utf16Bytes(s string) []byte {
	u := utf16.Encode([]rune(s))
	u = append(u, 0)
	b := make([]byte, len(u)*2)
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[i*2:], c)
	}
	return b
}

func (v RegValue) DWord() (uint32, bool) {
	if v.Exists && v.Kind == regDWord && len(v.Data) >= 4 {
		return binary.LittleEndian.Uint32(v.Data), true
	}
	return 0, false
}

func (v RegValue) Str() (string, bool) {
	if !v.Exists || (v.Kind != regSZ && v.Kind != regExpandSZ) {
		return "", false
	}
	n := len(v.Data) / 2
	u := make([]uint16, 0, n)
	for i := 0; i < n; i++ {
		c := binary.LittleEndian.Uint16(v.Data[i*2:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return string(utf16.Decode(u)), true
}

// Equal reports whether the stored value already matches kind and data.
func (v RegValue) Equal(kind uint32, data []byte) bool {
	if !v.Exists || v.Kind != kind {
		return false
	}
	if kind == regSZ || kind == regExpandSZ {
		a, _ := v.Str()
		b, _ := RegValue{true, kind, data}.Str()
		return a == b
	}
	return bytes.Equal(v.Data, data)
}

// Describe gives a short plain-language form of the value.
func (v RegValue) Describe() string {
	if !v.Exists {
		return "not set"
	}
	switch v.Kind {
	case regDWord:
		if n, ok := v.DWord(); ok {
			return fmt.Sprintf("%d", n)
		}
	case regSZ, regExpandSZ:
		s, _ := v.Str()
		return `"` + s + `"`
	case regBinary:
		h := hex.EncodeToString(v.Data)
		if len(h) > 24 {
			h = h[:24] + "..."
		}
		return "binary " + h
	}
	return fmt.Sprintf("type %d, %d bytes", v.Kind, len(v.Data))
}

func utf16Decode(u []uint16) []rune { return utf16.Decode(u) }

func multiSZ(items ...string) []byte {
	var b []byte
	for _, it := range items {
		b = append(b, utf16Bytes(it)...)
	}
	return append(b, 0, 0)
}

func toSet(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[strings.ToLower(w)] = true
	}
	return m
}

func fmtMB(mb float64) string {
	if mb >= 1024 {
		return fmt.Sprintf("%.1f GB", mb/1024)
	}
	return fmt.Sprintf("%.0f MB", mb)
}
