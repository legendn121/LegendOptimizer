//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	ntdll                     = syscall.NewLazyDLL("ntdll.dll")
	pNtQuerySystemInformation = ntdll.NewProc("NtQuerySystemInformation")
	pOpenSCManagerW           = advapi32.NewProc("OpenSCManagerW")
	pEnumServicesStatusExW    = advapi32.NewProc("EnumServicesStatusExW")
	pCloseServiceHandle       = advapi32.NewProc("CloseServiceHandle")
)

// nativeProcesses asks Windows for the process list directly. This is the same
// source Task Manager uses, and it needs no helper program, so the act of
// measuring does not add to the memory being measured.
func nativeProcesses() (procs []RawProc, err error) {
	defer func() {
		if r := recover(); r != nil {
			procs, err = nil, fmt.Errorf("process list: %v", r)
		}
	}()
	size := 1 << 20
	for try := 0; try < 6; try++ {
		buf := make([]byte, size)
		var ret uint32
		st, _, _ := pNtQuerySystemInformation.Call(5, uintptr(unsafe.Pointer(&buf[0])), uintptr(size), uintptr(unsafe.Pointer(&ret)))
		switch uint32(st) {
		case 0:
			return parseProcesses(buf, uint64(uintptr(unsafe.Pointer(&buf[0]))))
		case 0xC0000004, 0x80000005, 0xC0000023:
			next := int(ret) + (1 << 18)
			if next < size*2 {
				next = size * 2
			}
			size = next
		default:
			return nil, fmt.Errorf("Windows answered 0x%X", uint32(st))
		}
	}
	return nil, errors.New("the process list kept growing")
}

// nativeServices lists Windows services and whether each is running.
func nativeServices() (svcs []RawSvc, err error) {
	defer func() {
		if r := recover(); r != nil {
			svcs, err = nil, fmt.Errorf("service list: %v", r)
		}
	}()
	h, _, e := pOpenSCManagerW.Call(0, 0, 0x0004) // SC_MANAGER_ENUMERATE_SERVICE
	if h == 0 {
		return nil, e
	}
	defer pCloseServiceHandle.Call(h)
	size := 256 * 1024
	for try := 0; try < 5; try++ {
		buf := make([]byte, size)
		var needed, returned, resume uint32
		r, _, e := pEnumServicesStatusExW.Call(h, 0, 0x30, 3, // SC_ENUM_PROCESS_INFO, SERVICE_WIN32, SERVICE_STATE_ALL
			uintptr(unsafe.Pointer(&buf[0])), uintptr(size),
			uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)), uintptr(unsafe.Pointer(&resume)), 0)
		if r != 0 {
			return parseServices(buf, uint64(uintptr(unsafe.Pointer(&buf[0]))), int(returned))
		}
		if errnoIs(e, errMoreData) {
			size = int(needed) + 64*1024
			continue
		}
		return nil, e
	}
	return nil, errors.New("the service list kept growing")
}

const (
	ioctlStorageQueryProperty = 0x002D1400
	ioctlDiskGetLengthInfo    = 0x0007405C
)

func storageQuery(h syscall.Handle, propertyID uint32, out []byte) bool {
	q := make([]byte, 12)
	q[0] = byte(propertyID) // STORAGE_PROPERTY_QUERY: PropertyId, then QueryType 0 = standard
	var n uint32
	err := syscall.DeviceIoControl(h, ioctlStorageQueryProperty, &q[0], uint32(len(q)), &out[0], uint32(len(out)), &n, nil)
	return err == nil && n > 0
}

func cString(b []byte, off uint32) string {
	if off == 0 || int(off) >= len(b) {
		return ""
	}
	end := int(off)
	for end < len(b) && b[end] != 0 {
		end++
	}
	return strings.TrimSpace(string(b[off:end]))
}

// nativeDisks reads each physical drive's type: whether it is a hard drive or
// solid state, and how it is connected.
func nativeDisks() (disks []RawDisk) {
	defer func() {
		if r := recover(); r != nil {
			disks = nil
		}
	}()
	misses := 0
	for i := 0; i < 32 && misses < 4; i++ {
		p, _ := syscall.UTF16PtrFromString(fmt.Sprintf(`\\.\PhysicalDrive%d`, i))
		h, err := syscall.CreateFile(p, 0, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
		if err != nil {
			misses++
			continue
		}
		misses = 0
		func() {
			defer syscall.CloseHandle(h)
			desc := make([]byte, 1024)
			if !storageQuery(h, 0, desc) { // StorageDeviceProperty
				return
			}
			bus := int(le32(desc, 28))
			if bus == 14 || bus == 15 { // virtual or file-backed drives are not real hardware
				return
			}
			d := RawDisk{Bus: bus, Name: strings.TrimSpace(cString(desc, le32(desc, 12)) + " " + cString(desc, le32(desc, 16)))}
			seek := make([]byte, 16)
			if storageQuery(h, 7, seek) { // StorageDeviceSeekPenaltyProperty
				if seek[8] != 0 {
					d.Media = 3
				} else {
					d.Media = 4
				}
			}
			var length [8]byte
			var n uint32
			if syscall.DeviceIoControl(h, ioctlDiskGetLengthInfo, nil, 0, &length[0], 8, &n, nil) == nil {
				d.SizeBytes = le64(length[:], 0)
			}
			disks = append(disks, d)
		}()
	}
	return disks
}

func validProcs(p []RawProc) bool {
	if len(p) < 20 {
		return false
	}
	self := os.Getpid()
	exe, _ := os.Executable()
	want := strings.ToLower(strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe)))
	for _, r := range p {
		if r.PID == self {
			mb := mbOf(r.PrivBytes)
			return strings.ToLower(r.Name) == want && mb >= 1 && mb < 4096
		}
	}
	return false
}

func validSvcs(s []RawSvc) bool {
	if len(s) < 20 {
		return false
	}
	for _, v := range s {
		if strings.EqualFold(v.Name, "RpcSs") {
			return v.State == "Running" && v.PID > 0
		}
	}
	return false
}
