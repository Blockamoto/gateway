//go:build linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

type segmentSignal int

// Blobs and manifest pages always live in exactly one of 256 buckets.
// Watch the parent for creation, deletion or replacement of any bucket.
// No recursive directory walk and no per-segment descriptor is needed.
func watchSegmentDirectory(path string, tree bool) (segmentSignal, bool) {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return 0, false
	}
	const mask = syscall.IN_MODIFY | syscall.IN_ATTRIB | syscall.IN_CLOSE_WRITE |
		syscall.IN_MOVED_FROM | syscall.IN_MOVED_TO | syscall.IN_CREATE | syscall.IN_DELETE |
		syscall.IN_DELETE_SELF | syscall.IN_MOVE_SELF | syscall.IN_ONLYDIR | syscall.IN_DONT_FOLLOW
	if _, err = syscall.InotifyAddWatch(fd, path, mask); err == nil && tree {
		for i := 0; i < 256; i++ {
			_, err = syscall.InotifyAddWatch(fd, filepath.Join(path, fmt.Sprintf("%02x", i)), mask)
			if err != nil && !os.IsNotExist(err) {
				break
			}
			err = nil
		}
	}
	if err != nil {
		syscall.Close(fd)
		return 0, false
	}
	return segmentSignal(fd), true
}

func (n segmentSignal) clean() bool {
	var buf [4096]byte
	_, err := syscall.Read(int(n), buf[:])
	// Any event, queue overflow, watch loss or failure revokes the seal.
	return err == syscall.EAGAIN
}
func (n segmentSignal) close() { syscall.Close(int(n)) }
