package main

// Everything that touches Windows goes through System. The real version lives
// in sys_windows.go; sys_fake.go is a stand-in used for testing on other OSes.

type RawProc struct {
	PID, PPID int
	Name      string
	PrivBytes uint64 // private working set, same figure Task Manager shows
}

type RawSvc struct {
	Name, Display, State string
	PID                  int
}

type RawDisk struct {
	Name      string
	Media     int // 3 = HDD, 4 = SSD, 5 = SCM
	Bus       int // 17 = NVMe
	SizeBytes uint64
}

type RawSnapshot struct {
	Procs  []RawProc
	Svcs   []RawSvc
	Disks  []RawDisk
	Source string // where the process list came from
	Note   string // anything that had to be worked around
}

type System interface {
	IsAdmin() bool
	Memory() (totalMB, availMB float64, err error)
	UptimeSeconds() uint64
	RegGet(h Hive, path, name string) RegValue
	RegSet(h Hive, path, name string, kind uint32, data []byte) error
	RegDelete(h Hive, path, name string) error
	RegSubKeys(h Hive, path string) []string
	RegNames(h Hive, path string) []string
	Snapshot() (*RawSnapshot, error)
	SvcSetStart(name string, start uint32, delayed bool) error
	SvcStop(name string) error
	PowerPlan() string
	// RestorePoint makes sure there is a restore point from the last day. The
	// text is why it failed, or when the one that was kept was made.
	RestorePoint(enableProtection bool) (string, error)
	ListDir(dir string) []string
	DataDir() string
	Getenv(key string) string

	// Added in version 3
	RegDeleteKeyIfEmpty(h Hive, path string) bool
	RegKeyExists(h Hive, path string) bool
	TaskQuery(path string) (exists, enabled bool, err error)
	TaskSetEnabled(path string, enabled bool) error
	PowerList() ([]PowerScheme, string, error)
	PowerSetActive(guid string) error
	PowerDuplicate(src string) (string, error)
	SetHibernate(on bool) error
	MMAgentGet() (map[string]bool, error)
	MMAgentSet(feature string, on bool) error
	HostsRead() (string, error)
	HostsWrite(content string) error
	FlushDNS() error
	SetDNS(guid string, v4, v6 []string) error
	CPUTimes() (idle, kernel, user uint64, err error)
	Perf() (PerfInfo, error)
	SMBIOS() ([]byte, error)
	NvidiaSMI() (string, error)
	DiskHealth() []DiskHealth
	Volumes() []Volume
	Battery() bool
	UpdateHistory() ([]byte, error)
	RunTool(id string) error
}

var sysx System
