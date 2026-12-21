//go:build windows

package main

import (
	"fmt"
	"os"
	"syscall"
)

// An OPEN_EXISTING read handle denies the old writer's exclusive access.
// Never create or update a lock marker in a source profile.
func import079ReadLock(p string) (*os.File, error) {
	n, e := syscall.UTF16PtrFromString(p)
	if e != nil {
		return nil, e
	}
	h, e := syscall.CreateFile(n, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	return os.NewFile(uintptr(h), p), nil
}
func import079Link(p string, st os.FileInfo) bool {
	v, ok := st.Sys().(*syscall.Win32FileAttributeData)
	return !ok || v.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
func import079Unique(p string, st os.FileInfo) error {
	f, e := os.Open(p)
	if e != nil {
		return e
	}
	defer f.Close()
	var info syscall.ByHandleFileInformation
	if e = syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &info); e != nil {
		return e
	}
	if info.NumberOfLinks != 1 {
		return fmt.Errorf("linked destination file: %s", p)
	}
	return nil
}
