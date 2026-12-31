package main

import "os"

// A single, ordered Chain State transition can spend thousands of outputs
// from a handful of historical parts. Keep handles only for this projection
// or replay. Never cache a value. Each read still checks its frame, then the
// page digest over counts, amounts and any pruning mask.
const amountFileLimit = 32

type amountFiles struct {
	byID    map[string]*amountPart
	tick    uint64
	scratch []byte
}
type amountPart struct {
	volume txRange
	file   *os.File
	used   uint64
}

func (b *stateBatch) withAmountFiles(read func() error) (err error) {
	if b == nil || b.source == nil || b.source.pin.book == nil || b.source.pin.book.Format != transactionsFormat {
		return read()
	}
	r := b.source
	if r.files != nil {
		return errStateChanged
	}
	w := &amountFiles{}
	r.files = w
	defer func() {
		r.files = nil
		for _, entry := range w.byID {
			if e := entry.close(r.pin, err == nil); err == nil {
				err = e
			}
		}
	}()
	return read()
}

func (w *amountFiles) buffer(n int) []byte {
	if w == nil || n > 128<<10 {
		return make([]byte, n)
	}
	if cap(w.scratch) < n {
		w.scratch = make([]byte, n)
	}
	return w.scratch[:n]
}

func (w *amountFiles) open(p tableStorePin, v txRange) (*os.File, error) {
	if w == nil {
		return p.openVolume(v)
	}
	w.tick++
	if old := w.byID[v.Generation]; old != nil {
		old.used = w.tick
		return old.file, nil
	}
	if len(w.byID) >= amountFileLimit {
		var oldest *amountPart
		for _, entry := range w.byID {
			if oldest == nil || entry.used < oldest.used {
				oldest = entry
			}
		}
		delete(w.byID, oldest.volume.Generation)
		if err := oldest.close(p, true); err != nil {
			return nil, err
		}
	}
	f, e := p.openVolume(v)
	if e != nil {
		return nil, e
	}
	if w.byID == nil {
		w.byID = make(map[string]*amountPart)
	}
	w.byID[v.Generation] = &amountPart{volume: v, file: f, used: w.tick}
	return f, nil
}

// A range can grow while the earlier prefix is being consumed. Check that
// the same file and its committed prefix are still in place before allowing
// the result to publish. Close every handle on cancellation or failure.
func (entry *amountPart) close(p tableStorePin, check bool) error {
	if !check {
		return entry.file.Close()
	}
	info, err := entry.file.Stat()
	closeErr := entry.file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	f, err := p.openVolume(entry.volume)
	if err != nil {
		return err
	}
	defer f.Close()
	now, err := f.Stat()
	if err != nil || !os.SameFile(info, now) {
		return errStateChanged
	}
	return nil
}
