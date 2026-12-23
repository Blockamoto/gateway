package main

import (
	"./internal/updateapply"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"os"
)

// V4 stores the block's body digest, length and counts. The directory digest
// still covers the complete logical v3 record, including the selected header
// hash. A different branch therefore cannot supply the missing bytes.
func (r locatorPiece) magic() string {
	if r.Compact {
		return locatorV4Magic
	}
	return locatorMagic
}
func (r locatorPiece) omit(id string) int {
	if !r.Compact || r.Search {
		return 0
	}
	if id == locatorTransactions {
		return 36
	} // one row per transaction
	return 32
}
func (r locatorPiece) logicalData(id string) int64 {
	return r.Data + int64(r.count()*r.omit(id))
}
func (r locatorPiece) keyBytes(id string) int64 {
	if r.Packed > 0 {
		return r.Packed
	}
	return r.Rows * int64(r.width(id))
}

// Merges use a bounded contiguous view of the pinned header chain. Normal
// point lookups already have the selected header and pay no further disk I/O.
type locatorHeaderWindow struct {
	path  string
	file  *os.File
	first int64
	data  []byte
}

func (r *locatorPart) restore(buf []byte, height int64, target []blockTarget) error {
	if len(target) != 0 {
		t := target[0]
		if height != t.Height || !t.LocalHeader || len(t.ExpectedHeader) != 80 || hash256(t.ExpectedHeader) != t.HashRaw {
			return errLocatorStale
		}
		copy(buf[:32], t.HashRaw[:])
	} else {
		w := &r.headers
		if w.file == nil {
			if err := updateapply.CheckPath(w.path); err != nil {
				return err
			}
			f, err := os.Open(w.path)
			if err != nil {
				return errLocatorStale
			}
			w.file = f
		}
		if height < w.first || height >= w.first+int64(len(w.data)/80) {
			n := int(min(512, r.To-height+1)) * 80
			if cap(w.data) < n {
				w.data = make([]byte, n)
			}
			w.data = w.data[:n]
			if _, e := w.file.ReadAt(w.data, height*80); e != nil {
				w.data = nil
				return errLocatorStale
			}
			w.first = height
		}
		hash := hash256(w.data[(height-w.first)*80:][:80])
		copy(buf[:32], hash[:])
	}
	if r.id == locatorTransactions {
		// The stored tx count fills the last four bytes of this range.
		// Shifting it left four also leaves the identical row count in place.
		copy(buf[32:72], buf[36:76])
	}
	return nil
}

// One bit per logical row. A set bit reuses the preceding full 32-byte TXID
// within this page only. Bytes after the ID, including vout, are always exact.
// Leave pages without repeats in their original fixed-width representation.
const spenderMaskBytes = locatorPageRows / 8

func packSpenderPage(rows []byte, width int, scratch []byte) []byte {
	var mask [spenderMaskBytes]byte
	repeated := 0
	for off, i := width, 1; off < len(rows); off, i = off+width, i+1 {
		if bytes.Equal(rows[off:off+32], rows[off-width:off-width+32]) {
			mask[i>>3] |= 1 << uint(i&7)
			repeated++
		}
	}
	if repeated == 0 {
		return rows
	}
	if cap(scratch) < len(rows) {
		scratch = make([]byte, 0, locatorPageRows*width)
	}
	out := append(scratch[:0], mask[:]...)
	for off, i := 0, 0; off < len(rows); off, i = off+width, i+1 {
		start := off
		if mask[i>>3]&(1<<uint(i&7)) != 0 {
			start += 32
		}
		out = append(out, rows[start:off+width]...)
	}
	return out
}

// A fixed-width page has no mask. Otherwise decode exactly one checked page
// and reject unused bits, a reference to a previous page or trailing bytes.
func (r *locatorPart) expandPage(i int, data, scratch []byte) ([]byte, error) {
	width := r.width(r.id)
	rows := int(min(locatorPageRows, r.Rows-int64(i)*locatorPageRows))
	n := width * rows
	if len(data) == n {
		return data, nil
	}
	if r.Packed <= 0 || r.id != locatorSpenders || width < 32 || rows < 2 || len(data) <= spenderMaskBytes || len(data) > n || data[0]&1 != 0 {
		return nil, errLocatorDamage
	}
	mask := data[:spenderMaskBytes]
	data = data[spenderMaskBytes:]
	for j := rows; j < locatorPageRows; j++ {
		if mask[j>>3]&(1<<uint(j&7)) != 0 {
			return nil, errLocatorDamage
		}
	}
	if cap(scratch) < n {
		scratch = make([]byte, n)
	}
	out := scratch[:n]
	for j := 0; j < rows; j++ {
		dst := out[j*width : (j+1)*width]
		if mask[j>>3]&(1<<uint(j&7)) != 0 {
			copy(dst[:32], out[(j-1)*width:][:32])
			dst = dst[32:]
		}
		if len(data) < len(dst) {
			return nil, errLocatorDamage
		}
		copy(dst, data[:len(dst)])
		data = data[len(dst):]
	}
	if len(data) != 0 {
		return nil, errLocatorDamage
	}
	return out, nil
}

// Binary search needs the last prefix only. V4 spender pages use the other
// four directory bytes for the exclusive end within the key section. Both
// ends are read from the same authenticated directory as the page digest.
func (r *locatorPart) keySpan(i int) (start, end int64, digest [sha256.Size]byte, err error) {
	if r.file == nil || i < 0 || i >= r.pages(r.id) {
		err = errLocatorDamage
		return
	}
	width := int64(r.width(r.id))
	first := int64(i) * locatorPageRows
	expected := min(locatorPageRows, r.Rows-first) * width
	start = first * width
	end = start + expected
	if r.Packed > 0 {
		start = 0
		if i > 0 {
			// A point lookup may already have loaded the target leaf. Keep
			// it while checking the previous leaf for the first page's start.
			keys, middle := r.keys, r.middle
			prev, e := r.pageEntry(i - 1)
			if i%locatorDirectoryFanout == 0 && keys.data != nil && keys.number == i/locatorDirectoryFanout {
				r.keys, r.middle = keys, middle
			}
			if e != nil {
				err = e
				return
			}
			start = int64(binary.LittleEndian.Uint32(prev))
		}
	}
	entry, e := r.pageEntry(i)
	if e != nil {
		err = e
		return
	}
	if r.Packed > 0 {
		end = int64(binary.LittleEndian.Uint32(entry))
		if end <= start || end > r.Packed || end-start > expected || (i+1 == r.pages(r.id) && end != r.Packed) {
			err = errLocatorDamage
			return
		}
	}
	digest = [sha256.Size]byte(entry[8:])
	return
}
