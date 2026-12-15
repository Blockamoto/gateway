//go:build windows

package main

import (
	"errors"
	"syscall"
	"unsafe"
)

var tableFreeSpace = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW")

func tableSpaceError(err error) bool {
	// Win32 writes can return these native error codes in an os.PathError.
	const (
		handleDiskFull    = syscall.Errno(39)
		diskFull          = syscall.Errno(112)
		diskQuotaExceeded = syscall.Errno(1295)
	)
	return errors.Is(err, handleDiskFull) || errors.Is(err, diskFull) ||
		errors.Is(err, diskQuotaExceeded) || errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}

// The caller's available space honours quotas, unlike total free bytes.
func tableAvailableSpace(path string) (uint64, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var available uint64
	ok, _, err := tableFreeSpace.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&available)), 0, 0)
	if ok == 0 {
		return 0, err
	}
	return available, nil
}
