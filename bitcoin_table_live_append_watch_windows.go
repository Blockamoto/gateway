package main

import (
	"encoding/binary"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	liveWatchEvent  = segmentKernel.NewProc("CreateEventW")
	liveWatchReset  = segmentKernel.NewProc("ResetEvent")
	liveWatchResult = segmentKernel.NewProc("GetOverlappedResult")
)

// One handle, one request at a time. The change queue belongs to the same
// open directory for the entire append. No goroutine, long-lived per-chunk
// handle, polling loop or dependency on an NTFS volume journal is needed.
type winLiveAppendWatch struct {
	dir, event syscall.Handle
	block      *syscall.Overlapped
	data       *[16384]uint32
	pins       runtime.Pinner
	active     bool
}

func openLiveAppendWatch(path string) liveAppendWatch {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil
	}
	h, err := syscall.CreateFile(p, syscall.FILE_LIST_DIRECTORY, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS|syscall.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil
	}
	e, _, _ := liveWatchEvent.Call(0, 1, 0, 0)
	if e == 0 {
		syscall.CloseHandle(h)
		return nil
	}
	w := &winLiveAppendWatch{dir: h, event: syscall.Handle(e), block: new(syscall.Overlapped), data: new([16384]uint32)}
	w.pins.Pin(w.block)
	w.pins.Pin(w.data)
	if !w.start() {
		w.close()
		return nil
	}
	return w
}
func (w *winLiveAppendWatch) start() bool {
	if ok, _, _ := liveWatchReset.Call(uintptr(w.event)); ok == 0 {
		return false
	}
	*w.block = syscall.Overlapped{HEvent: w.event}
	const filter = syscall.FILE_NOTIFY_CHANGE_FILE_NAME | syscall.FILE_NOTIFY_CHANGE_DIR_NAME | syscall.FILE_NOTIFY_CHANGE_ATTRIBUTES | syscall.FILE_NOTIFY_CHANGE_SIZE | syscall.FILE_NOTIFY_CHANGE_LAST_WRITE | syscall.FILE_NOTIFY_CHANGE_CREATION
	err := syscall.ReadDirectoryChanges(w.dir, (*byte)(unsafe.Pointer(w.data)), uint32(unsafe.Sizeof(*w.data)), true, filter, nil, w.block, 0)
	w.active = err == nil || err == syscall.ERROR_IO_PENDING
	return w.active
}
func (w *winLiveAppendWatch) finish() int {
	var n uint32
	ok, _, _ := liveWatchResult.Call(uintptr(w.dir), uintptr(unsafe.Pointer(w.block)), uintptr(unsafe.Pointer(&n)), 1)
	w.active = false
	if ok == 0 || n > uint32(unsafe.Sizeof(*w.data)) {
		return 0
	}
	return int(n)
}
func (w *winLiveAppendWatch) close() {
	if w.active {
		// Cancellation can race a completed request. Wait for its actual
		// completion before releasing either buffer or closing the handles.
		_ = syscall.CancelIoEx(w.dir, w.block)
		w.finish()
	}
	w.pins.Unpin()
	syscall.CloseHandle(w.dir)
	syscall.CloseHandle(w.event)
}

func (w *winLiveAppendWatch) matches(marker string, expected map[string]bool) bool {
	seen := map[string]bool{}
	parents := map[string]bool{}
	for path := range expected {
		parents[filepath.Dir(path)] = true
	}
	for batch := 0; batch < 32; batch++ {
		status, e := syscall.WaitForSingleObject(w.event, 20)
		if e != nil || status != syscall.WAIT_OBJECT_0 {
			return false
		}
		n := w.finish()
		if n == 0 {
			return false
		} // includes notification buffer overflow
		buf := unsafe.Slice((*byte)(unsafe.Pointer(w.data)), n)
		for {
			if len(buf) < 12 {
				return false
			}
			next := int(binary.LittleEndian.Uint32(buf))
			action := binary.LittleEndian.Uint32(buf[4:])
			size := int(binary.LittleEndian.Uint32(buf[8:]))
			if size < 2 || size%2 != 0 || size > len(buf)-12 || size > 512 {
				return false
			}
			// The service writes only ASCII names under this data directory.
			// Reject unexpected Unicode, short names and malformed records.
			name := make([]byte, size/2)
			for i := range name {
				b := binary.LittleEndian.Uint16(buf[12+2*i:])
				if b < 32 || b >= 127 {
					return false
				}
				name[i] = byte(b)
			}
			path := string(name)
			if path == marker && ((marker != txPendingFile && action == syscall.FILE_ACTION_ADDED) || (marker == txPendingFile && action == syscall.FILE_ACTION_REMOVED)) {
				return len(seen) == len(expected)
			}
			if expected[path] && action >= syscall.FILE_ACTION_ADDED && action <= syscall.FILE_ACTION_RENAMED_NEW_NAME {
				seen[path] = true
			} else if !parents[path] || action != syscall.FILE_ACTION_MODIFIED {
				// Windows also reports last-write changes to a containing bucket.
				// Only its metadata may change. confirm separately checks identity.
				return false
			}
			if next == 0 {
				break
			}
			if next < 12+size || next%4 != 0 || next > len(buf) {
				return false
			}
			buf = buf[next:]
		}
		if !w.start() {
			return false
		}
	}
	return false
}
