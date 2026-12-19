package main

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Live readings for the Health page. Everything here only reads.

type CPUHealth struct {
	Name    string  `json:"name"`
	Load    float64 `json:"load"` // percent, -1 while the first sample is taken
	Threads int     `json:"threads"`
	MHz     int     `json:"mhz"`
}

type MemHealth struct {
	TotalMB       float64 `json:"totalMb"`
	UsedMB        float64 `json:"usedMb"`
	AvailMB       float64 `json:"availMb"`
	CommitMB      float64 `json:"commitMb"`
	CommitLimitMB float64 `json:"commitLimitMb"`
	CacheMB       float64 `json:"cacheMb"`
	PagedMB       float64 `json:"pagedMb"`
	NonPagedMB    float64 `json:"nonPagedMb"`
	Processes     int     `json:"processes"`
	Threads       int     `json:"threads"`
	Handles       int     `json:"handles"`
}

type GPUHealth struct {
	Name     string  `json:"name"`
	TempC    float64 `json:"tempC"`
	Util     float64 `json:"util"`
	MemUsed  float64 `json:"memUsed"`
	MemTotal float64 `json:"memTotal"`
	PowerW   float64 `json:"powerW"`
	PowerMax float64 `json:"powerMax"`
	Fan      float64 `json:"fan"`
	ClockMHz float64 `json:"clockMhz"`
}

type DiskHealth struct {
	Index  int     `json:"index"`
	Name   string  `json:"name"`
	Kind   string  `json:"kind"`
	SizeGB float64 `json:"sizeGb"`
	TempC  int     `json:"tempC"` // -1 when the drive does not report it
	WarnC  int     `json:"warnC"`
	Health string  `json:"health"`
}

type Volume struct {
	Letter  string  `json:"letter"`
	Label   string  `json:"label"`
	TotalGB float64 `json:"totalGb"`
	FreeGB  float64 `json:"freeGb"`
}

type MemModule struct {
	Slot       string `json:"slot"`
	Maker      string `json:"maker"`
	Part       string `json:"part"`
	Type       string `json:"type"`
	SizeMB     int    `json:"sizeMb"`
	Speed      int    `json:"speed"`
	Configured int    `json:"configured"`
}

type PerfInfo struct {
	CommitTotal, CommitLimit, PhysTotal, PhysAvail, SystemCache, KernelPaged, KernelNonpaged uint64 // bytes
	Handles, Processes, Threads                                                              int
}

type Health struct {
	At          string       `json:"at"`
	CPU         CPUHealth    `json:"cpu"`
	Mem         MemHealth    `json:"mem"`
	GPU         *GPUHealth   `json:"gpu"`
	GPUNote     string       `json:"gpuNote"`
	Disks       []DiskHealth `json:"disks"`
	Volumes     []Volume     `json:"volumes"`
	Modules     []MemModule  `json:"modules"`
	Uptime      string       `json:"uptime"`
	Restart     bool         `json:"restartPending"`
	CPUTempNote string       `json:"cpuTempNote"`
}

// healthState keeps the last CPU sample and caches the slower readings.
type healthState struct {
	mu        sync.Mutex
	idle, tot uint64
	modules   []MemModule
	modsRead  bool
	disks     []DiskHealth
	disksAt   time.Time
	gpu       *GPUHealth
	gpuNote   string
	gpuAt     time.Time
}

var hstate healthState

func readHealth() *Health {
	h := &Health{At: time.Now().Format(time.RFC3339),
		CPUTempNote: "Windows does not share CPU temperature without a special driver. HWiNFO or Core Temp can show it."}
	hstate.mu.Lock()
	defer hstate.mu.Unlock()

	h.CPU.Name = strings.Join(strings.Fields(regStr(HKLM, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString")), " ")
	h.CPU.Threads = len(sysx.RegSubKeys(HKLM, `HARDWARE\DESCRIPTION\System\CentralProcessor`))
	if v, ok := sysx.RegGet(HKLM, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "~MHz").DWord(); ok {
		h.CPU.MHz = int(v)
	}
	h.CPU.Load = -1
	if idle, kern, user, err := sysx.CPUTimes(); err == nil {
		tot := kern + user
		if hstate.tot > 0 && tot > hstate.tot {
			dt, di := float64(tot-hstate.tot), float64(idle-hstate.idle)
			h.CPU.Load = clamp((1-di/dt)*100, 0, 100)
		}
		hstate.idle, hstate.tot = idle, tot
	}

	total, avail, _ := sysx.Memory()
	h.Mem.TotalMB, h.Mem.AvailMB, h.Mem.UsedMB = total, avail, total-avail
	if p, err := sysx.Perf(); err == nil {
		mb := func(b uint64) float64 { return float64(b) / 1048576 }
		h.Mem.CommitMB, h.Mem.CommitLimitMB = mb(p.CommitTotal), mb(p.CommitLimit)
		h.Mem.CacheMB, h.Mem.PagedMB, h.Mem.NonPagedMB = mb(p.SystemCache), mb(p.KernelPaged), mb(p.KernelNonpaged)
		h.Mem.Processes, h.Mem.Threads, h.Mem.Handles = p.Processes, p.Threads, p.Handles
	}

	if !hstate.modsRead {
		hstate.modsRead = true
		if raw, err := sysx.SMBIOS(); err == nil {
			hstate.modules = parseSMBIOSMemory(raw)
		}
	}
	h.Modules = hstate.modules
	if h.Modules == nil {
		h.Modules = []MemModule{}
	}

	if time.Since(hstate.gpuAt) > 1500*time.Millisecond {
		hstate.gpuAt = time.Now()
		out, err := sysx.NvidiaSMI()
		switch {
		case err != nil:
			hstate.gpu, hstate.gpuNote = nil, "NVIDIA's nvidia-smi tool was not found or did not answer, so GPU readings are not available."
		default:
			hstate.gpu = parseNvidiaSMI(out)
			hstate.gpuNote = ""
			if hstate.gpu == nil {
				hstate.gpuNote = "nvidia-smi answered, but not in the expected format."
			}
		}
	}
	h.GPU, h.GPUNote = hstate.gpu, hstate.gpuNote

	if time.Since(hstate.disksAt) > 10*time.Second {
		hstate.disksAt = time.Now()
		hstate.disks = sysx.DiskHealth()
	}
	h.Disks = hstate.disks
	if h.Disks == nil {
		h.Disks = []DiskHealth{}
	}
	h.Volumes = sysx.Volumes()
	if h.Volumes == nil {
		h.Volumes = []Volume{}
	}
	h.Uptime = fmtUptime(sysx.UptimeSeconds())
	h.Restart = restartPending()
	return h
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// restartPending looks at the places Windows marks a waiting restart.
func restartPending() bool {
	has := func(parent, child string) bool {
		for _, k := range sysx.RegSubKeys(HKLM, parent) {
			if strings.EqualFold(k, child) {
				return true
			}
		}
		return false
	}
	return has(`SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update`, "RebootRequired") ||
		has(`SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing`, "RebootPending")
}

// parseNvidiaSMI reads one line of
// nvidia-smi --query-gpu=name,temperature.gpu,utilization.gpu,memory.used,memory.total,power.draw,power.limit,fan.speed,clocks.gr --format=csv,noheader,nounits
func parseNvidiaSMI(out string) *GPUHealth {
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		f := strings.Split(line, ",")
		if len(f) < 9 {
			continue
		}
		num := func(s string) float64 {
			v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
			if err != nil {
				return -1
			}
			return v
		}
		g := &GPUHealth{Name: strings.TrimSpace(f[0]), TempC: num(f[1]), Util: num(f[2]), MemUsed: num(f[3]), MemTotal: num(f[4]),
			PowerW: num(f[5]), PowerMax: num(f[6]), Fan: num(f[7]), ClockMHz: num(f[8])}
		if g.Name == "" || (g.TempC < 0 && g.MemTotal < 0) {
			continue
		}
		return g
	}
	return nil
}

// parseSMBIOSMemory finds the memory sticks (type 17 entries) in the raw
// SMBIOS table Windows returns for the 'RSMB' firmware table.
func parseSMBIOSMemory(raw []byte) []MemModule {
	if len(raw) < 8 {
		return nil
	}
	n := int(binary.LittleEndian.Uint32(raw[4:8]))
	data := raw[8:]
	if n < len(data) {
		data = data[:n]
	}
	var out []MemModule
	for off := 0; off+4 <= len(data); {
		typ, ln := data[off], int(data[off+1])
		if ln < 4 || off+ln > len(data) {
			break
		}
		f := data[off : off+ln]
		// strings follow the formatted area and end with a double zero
		sOff := off + ln
		var strs []string
		end := sOff
		for end < len(data) {
			z := end
			for z < len(data) && data[z] != 0 {
				z++
			}
			if z == end {
				end++
				break
			}
			strs = append(strs, strings.TrimSpace(string(data[end:z])))
			end = z + 1
		}
		if end == sOff+1 && end < len(data) && data[end] == 0 {
			end++
		}
		str := func(i int) string {
			if i < len(f) && f[i] > 0 && int(f[i]) <= len(strs) {
				return strs[f[i]-1]
			}
			return ""
		}
		w16 := func(i int) int {
			if i+2 <= len(f) {
				return int(binary.LittleEndian.Uint16(f[i:]))
			}
			return 0
		}
		if typ == 17 && ln >= 0x15 {
			size := w16(0x0C)
			if size != 0 && size != 0xFFFF {
				mb := size & 0x7FFF
				if size&0x8000 != 0 {
					mb /= 1024
				}
				if size == 0x7FFF && ln >= 0x20 {
					mb = int(binary.LittleEndian.Uint32(f[0x1C:]) & 0x7FFFFFFF)
				}
				m := MemModule{Slot: str(0x10), SizeMB: mb, Type: memTypeName(f[0x12])}
				if ln >= 0x17 {
					m.Speed = w16(0x15)
				}
				if ln >= 0x1B {
					m.Maker, m.Part = str(0x17), str(0x1A)
				}
				if ln >= 0x22 {
					m.Configured = w16(0x20)
				}
				out = append(out, m)
			}
		}
		if typ == 127 {
			break
		}
		if end <= off {
			break
		}
		off = end
	}
	return out
}

func memTypeName(b byte) string {
	switch b {
	case 0x18:
		return "DDR3"
	case 0x1A:
		return "DDR4"
	case 0x1B:
		return "LPDDR"
	case 0x1E:
		return "LPDDR4"
	case 0x22:
		return "DDR5"
	case 0x23:
		return "LPDDR5"
	}
	return fmt.Sprintf("type %d", b)
}
