package main

import (
	"os"
	"path/filepath"
)

// Both Live and finite column heads share these files with Spends. Keep an
// identity for verified prefixes across our own appends, including an append
// by another track. Unknown changes always create a fresh verification epoch.
func (p tableStorePin) transactionWatch() *segmentWatch {
	c := &p.app.txFiles
	c.mu.Lock()
	defer c.mu.Unlock()
	n := c.guard.refresh(p.rangesRoot(), false)
	if n != c.guard {
		c.guard, c.epoch = n, n
		c.byName = nil
	}
	return c.epoch
}

func (s *tableSegments) checkWrittenTx(pin tableStorePin, ref tableSegmentRef, mark *tableSegmentCheck) error {
	pin.txFields = true
	if mark.checked == 0 {
		mark.seal = s.segmentWatches(pin)
	}
	if err := pin.pinTransactions(); err != nil {
		return err
	}
	return pin.checkRangeColumn(ref)
}

// A named stream overlaps the old directory signal and the new one. The
// random temporary catalog name fences the writes after file sync. With no
// positive proof, the normal cold check runs again.
type txChangeProof struct {
	p             tableStorePin
	before, after *segmentWatch
	watch         liveAppendWatch
	marker        string
	names         map[string]bool
}

func (p tableStorePin) watchTransactionWrite() *txChangeProof {
	c := &p.app.txFiles
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.guard == nil || p.observeTemp != nil {
		return nil
	}
	w := openTxChangeWatch(p.transactionsRoot())
	if w == nil {
		return nil
	}
	if !c.guard.current(p.rangesRoot()) {
		w.close()
		return nil
	}
	return &txChangeProof{p: p, before: c.guard, watch: w, names: make(map[string]bool)}
}

func (b *txChangeProof) record(path, name string) {
	if path == b.p.transactionsPath() {
		b.marker = name
		b.after = (*segmentWatch)(nil).refresh(b.p.rangesRoot(), false)
	} else if path == filepath.Join(b.p.transactionsRoot(), txPendingFile) {
		b.names[name] = true
		b.names[txPendingFile] = true
	} else if filepath.Dir(path) == b.p.rangesRoot() {
		b.names[filepath.Join("ranges", name)] = true
	}
}

func (b *txChangeProof) finish() {
	if b.after == nil {
		return
	}
	c := &b.p.app.txFiles
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.guard != b.before || b.marker == "" || !os.SameFile(b.before.dir, b.after.dir) ||
		!b.watch.matches(b.marker, b.names) || !b.after.current(b.p.rangesRoot()) {
		b.after.close()
		return
	}
	c.guard = b.after
	b.before.close()
}
