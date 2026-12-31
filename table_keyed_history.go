package main

import (
	"bytes"
	"encoding/binary"
	"errors"

	"./internal/tableexpr"
)

// Private history consists of retired block-start entries. Archive keys
// sort strictly after every possible live key, including MaxUint64. One
// snapshot per key and block matches the journal's first-touch semantics.
func priorEntryKey(k string, height int64) []byte {
	b := bytes.Repeat([]byte{255}, len(k))
	b = binary.BigEndian.AppendUint32(b, uint32(height))
	return append(b, k...)
}
func priorEntryPrefix(key []byte, w int) bool {
	return len(key) == 2*w+4 && bytes.Equal(key[:w], bytes.Repeat([]byte{255}, w))
}
func (b *stateBatch) hasHistory() bool {
	return b.program != nil && b.program.keyed != nil && b.program.keyed.retain != nil
}

// A false decision omits the optional historical copy. Recovery is always
// recorded separately, so an author cannot remove a live key or defeat Undo
// through a retention expression.
func (t *stateTransition) retainPrevious(k string, prior, next []byte) error {
	b := t.batch
	if !b.hasHistory() || prior == nil {
		return nil
	}
	old, e := decodeKeyed(prior, t.frame.Height-1)
	if e != nil {
		return e
	}
	var row tableexpr.Row
	row.Raw = old.data
	row.V[rvHeight] = uint64(t.frame.Height)
	row.V[kvOld] = old.value
	row.V[kvOldHeight] = uint64(old.height)
	row.V[kvOldTx] = uint64(old.tx)
	row.V[kvOldBytes] = uint64(len(old.data))
	row.V[rvAge] = uint64(t.frame.Height) - uint64(old.height)
	row.V[kvTotal] = t.frame.Total
	row.V[kvRows] = t.frame.Rows
	if next == nil {
		row.V[kvRemoved] = 1
	}
	if len(k) == 8 {
		row.V[kvNumber] = binary.BigEndian.Uint64([]byte(k))
	} else {
		row.V[kvNumber] = uint64(binary.BigEndian.Uint32([]byte(k)[32:]))
	}
	keep := b.program.keyed.retain(&row)
	if row.Err != nil {
		return errors.New("the retain formula failed before the block could be saved")
	}
	if keep == 0 {
		return nil
	}
	if b.history == nil {
		b.history = make(map[string][]byte)
	}
	id := string(priorEntryKey(k, t.frame.Height))
	b.charge += int64(len(id) + len(prior) + 32)
	if b.charge > stateBatchLimit {
		return errors.New("retained history exceeds the state batch budget")
	}
	b.history[id] = prior
	return nil
}
