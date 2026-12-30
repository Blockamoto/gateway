package main

import (
	"encoding/binary"
	"path/filepath"
	"strings"
	"syscall"
)

// Synchronised, nonblocking directory events bridge our own range appends.
// The catalog's newly-created temporary file is the end-of-batch fence.
type txInotify struct{ fd, parent, files int }

func openTxChangeWatch(path string) liveAppendWatch {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return nil
	}
	const mask = syscall.IN_MODIFY | syscall.IN_ATTRIB | syscall.IN_CLOSE_WRITE | syscall.IN_MOVED_FROM | syscall.IN_MOVED_TO | syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_MOVE_SELF | syscall.IN_DELETE_SELF | syscall.IN_ONLYDIR | syscall.IN_DONT_FOLLOW
	parent, err := syscall.InotifyAddWatch(fd, path, mask)
	if err != nil {
		syscall.Close(fd)
		return nil
	}
	files, err := syscall.InotifyAddWatch(fd, filepath.Join(path, "ranges"), mask)
	if err != nil {
		syscall.Close(fd)
		return nil
	}
	return txInotify{fd, parent, files}
}
func (w txInotify) close() { syscall.Close(w.fd) }
func (w txInotify) matches(marker string, names map[string]bool) bool {
	var buf [16384]byte
	seen := make(map[string]bool)
	for batch := 0; batch < 32; batch++ {
		n, err := syscall.Read(w.fd, buf[:])
		if err != nil || n <= 0 {
			return false
		}
		for records := buf[:n]; len(records) > 0; {
			if len(records) < 16 {
				return false
			}
			dir := int(binary.NativeEndian.Uint32(records))
			mask := binary.NativeEndian.Uint32(records[4:])
			size := int(binary.NativeEndian.Uint32(records[12:]))
			if size <= 0 || size > len(records)-16 {
				return false
			}
			name := strings.TrimRight(string(records[16:16+size]), "\x00")
			if dir == w.parent && name == marker {
				expected := uint32(syscall.IN_CREATE)
				if marker == txPendingFile {
					expected = syscall.IN_DELETE
				}
				return mask == expected && len(seen) == len(names)
			}
			path := filepath.Join("ranges", name)
			if dir == w.parent {
				path = name
			}
			if dir != w.files && dir != w.parent || !names[path] || mask & ^uint32(syscall.IN_CLOSE_WRITE|syscall.IN_MODIFY|syscall.IN_CREATE|syscall.IN_MOVED_FROM|syscall.IN_MOVED_TO|syscall.IN_DELETE) != 0 {
				return false
			}
			seen[path] = true
			records = records[16+size:]
		}
	}
	return false
}
