package main

import (
	"os"
	"path/filepath"
	"runtime"

	"./internal/updateapply"
)

// One pair of short-lived, level-triggered guards per Table service. They
// observe only the blob tree and selected header directory. Saving a result
// or checkpoint must not dirty them. No event is a proof of correctness:
// a guard may only extend a full SHA-256 check performed after it was armed.
// A change, a lost watch, or a replaced directory retires that generation.
type segmentWatch struct {
	path   string
	dir    os.FileInfo
	event  segmentSignal
	closed bool
}

func (w *segmentWatch) close() {
	if !w.closed {
		w.closed = true
		w.event.close()
	}
}

func (w *segmentWatch) current(path string) bool {
	if w == nil || w.closed || w.path != path || updateapply.CheckPath(path) != nil {
		return false
	}
	cur, err := os.Stat(path)
	return err == nil && os.SameFile(w.dir, cur) && w.event.clean()
}

func (w *segmentWatch) refresh(path string, tree bool) *segmentWatch {
	if w.current(path) {
		return w
	}
	if w != nil {
		w.close()
	}
	if updateapply.CheckPath(path) != nil {
		return nil
	}
	// Use an open handle to capture the directory's identity now. On
	// Windows a path-only Stat can defer its file ID lookup until SameFile.
	dir, err := os.Open(path)
	if err != nil {
		return nil
	}
	info, err := dir.Stat()
	dir.Close()
	if err != nil || !info.IsDir() {
		return nil
	}
	event, ok := watchSegmentDirectory(path, tree)
	if !ok {
		return nil
	}
	next := &segmentWatch{path: path, dir: info, event: event}
	runtime.SetFinalizer(next, (*segmentWatch).close)
	return next
}

type segmentSeal struct {
	data, headers *segmentWatch
	live          [16]*segmentWatch
}

func (s *tableSegments) segmentWatches(pin tableStorePin) segmentSeal {
	if pin.txFields {
		s.watches.headers = s.watches.headers.refresh(filepath.Dir(s.app.headersPath), false)
		return segmentSeal{data: pin.transactionWatch(), headers: s.watches.headers}
	}
	if pin.live {
		return s.liveSegmentWatches(pin)
	}
	s.watches.data = s.watches.data.refresh(filepath.Join(pin.segmentsDir(), "data"), true)
	s.watches.headers = s.watches.headers.refresh(filepath.Dir(s.app.headersPath), false)
	return s.watches
}
