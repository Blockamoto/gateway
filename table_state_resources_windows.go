//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var stateMemoryStatus = syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

func stateSystemResources() (uint64, uint64) {
	// MEMORYSTATUSEX. File handles on Windows do not use RLIMIT_NOFILE.
	var status struct {
		size, load                                        uint32
		total, available                                  uint64
		pageTotal, pageAvailable                          uint64
		virtualTotal, virtualAvailable, extendedAvailable uint64
	}
	status.size = uint32(unsafe.Sizeof(status))
	ok, _, _ := stateMemoryStatus.Call(uintptr(unsafe.Pointer(&status)))
	if ok == 0 {
		return 0, 8192
	}
	return status.available, 8192
}
