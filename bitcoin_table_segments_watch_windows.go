//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	segmentKernel      = syscall.NewLazyDLL("kernel32.dll")
	segmentFirstChange = segmentKernel.NewProc("FindFirstChangeNotificationW")
	segmentCloseChange = segmentKernel.NewProc("FindCloseChangeNotification")
)

type segmentSignal syscall.Handle

func watchSegmentDirectory(path string, tree bool) (segmentSignal, bool) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, false
	}
	var recurse uintptr
	if tree {
		recurse = 1
	}
	const mask = syscall.FILE_NOTIFY_CHANGE_FILE_NAME | syscall.FILE_NOTIFY_CHANGE_DIR_NAME |
		syscall.FILE_NOTIFY_CHANGE_ATTRIBUTES | syscall.FILE_NOTIFY_CHANGE_SIZE |
		syscall.FILE_NOTIFY_CHANGE_LAST_WRITE | syscall.FILE_NOTIFY_CHANGE_CREATION
	h, _, _ := segmentFirstChange.Call(uintptr(unsafe.Pointer(p)), recurse, mask)
	return segmentSignal(h), syscall.Handle(h) != syscall.InvalidHandle && h != 0
}

func (n segmentSignal) clean() bool {
	status, err := syscall.WaitForSingleObject(syscall.Handle(n), 0)
	return err == nil && status == syscall.WAIT_TIMEOUT
}
func (n segmentSignal) close() { segmentCloseChange.Call(uintptr(n)) }
