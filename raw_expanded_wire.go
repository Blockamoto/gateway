package main

// Reversible full-block layout. The header and transaction count stay at
// their Bitcoin offsets. The six counted partitions contain the original
// CompactSize bytes (and the SegWit marker/flag in the input partition).
// Only selected payloads move into their own ordered lanes. Everything
// else stays in wire order in the remainder. No offsets, delimiters, row
// identifiers or lengths are added to the Bitcoin payload.
import (
	"bytes"
	"encoding/binary"
	"errors"
)

var errExpansion = errors.New("invalid expanded block structure")

const (
	laneInputs = iota
	laneOutputs
	laneSigSizes
	laneKeySizes
	laneWitnessCounts
	laneItemSizes
	laneRemainder
	laneVersion
	lanePrevTx
	lanePrevN
	laneSig
	laneSequence
	laneValue
	laneKey
	laneItem
	laneLock
	laneEnd
)

var columnLaneName = [laneEnd]string{
	laneVersion: "transactions.version", lanePrevTx: "inputs.prev_txid", lanePrevN: "inputs.prev_vout", laneSig: "inputs.script_sig",
	laneSequence: "inputs.sequence", laneValue: "outputs.value_sats", laneKey: "outputs.script_pubkey", laneItem: "witnesses.data", laneLock: "transactions.locktime",
}

type wireColumns struct {
	src    byteParser
	lanes  [laneEnd]byteParser
	to     [laneEnd]int
	decode bool
	out    []byte
	bad    bool
}

func (w *wireColumns) transfer(lane, size int) {
	if w.bad {
		return
	}
	dest := &w.lanes[w.to[lane]]
	if !w.decode {
		b, err := w.src.read(size)
		if err != nil {
			w.bad = true
			return
		}
		dest.b = append(dest.b, b...)
	} else {
		b, err := dest.read(size)
		if err != nil {
			w.bad = true
			return
		}
		w.out = append(w.out, b...)
	}
}
func (w *wireColumns) number(lane int) int {
	if w.bad {
		return 0
	}
	p := &w.src
	if w.decode {
		p = &w.lanes[lane]
	}
	n, b, err := p.varIntRaw()
	if err != nil || n > rawSegmentBlockBytes {
		w.bad = true
		return 0
	}
	if w.decode {
		w.out = append(w.out, b...)
	} else {
		w.lanes[lane].b = append(w.lanes[lane].b, b...)
	}
	return int(n)
}

func (w *wireColumns) move(n int) error {
	for range n {
		w.transfer(laneVersion, 4)
		inputs := w.number(laneInputs)
		witness := inputs == 0
		if witness {
			if w.number(laneInputs) != 1 {
				return errExpansion
			}
			inputs = w.number(laneInputs)
		}
		if w.bad || inputs < 1 || inputs > rawSegmentBlockBytes/41 {
			return errExpansion
		}
		for range inputs {
			w.transfer(lanePrevTx, 32)
			w.transfer(lanePrevN, 4)
			w.transfer(laneSig, w.number(laneSigSizes))
			w.transfer(laneSequence, 4)
			if w.bad {
				return errExpansion
			}
		}
		outputs := w.number(laneOutputs)
		if outputs < 1 || outputs > rawSegmentBlockBytes/9 {
			return errExpansion
		}
		for range outputs {
			w.transfer(laneValue, 8)
			w.transfer(laneKey, w.number(laneKeySizes))
			if w.bad {
				return errExpansion
			}
		}
		if witness {
			for range inputs {
				items := w.number(laneWitnessCounts)
				if w.bad {
					return errExpansion
				}
				for range items {
					w.transfer(laneItem, w.number(laneItemSizes))
					if w.bad {
						return errExpansion
					}
				}
			}
		}
		w.transfer(laneLock, 4)
		if w.bad {
			return errExpansion
		}
	}
	return nil
}

// Derive lane boundaries from the same prefixes, in dependency order.
// All memory use is bounded by one Bitcoin body even for a dense witness.
func (w *wireColumns) partition(n int) error {
	var sizes [laneEnd]int
	var inputs, outputs, stacks, items int
	for lane := laneInputs; lane <= laneItemSizes; lane++ {
		start := w.src.off
		rows := []int{n, n, inputs, outputs, stacks, items}[lane]
		if rows < 0 || rows > w.src.remaining() {
			return errExpansion
		}
		for range rows {
			v, _, err := w.src.varIntRaw()
			if err != nil || v > rawSegmentBlockBytes {
				return errExpansion
			}
			switch lane {
			case laneInputs:
				if v == 0 {
					flag, e := w.src.u8Wire()
					if e != nil || flag != 1 {
						return errExpansion
					}
					v, _, err = w.src.varIntRaw()
					if err != nil || v > rawSegmentBlockBytes {
						return errExpansion
					}
					stacks += int(v)
				}
				inputs += int(v)
				if v == 0 || inputs > rawSegmentBlockBytes/41 {
					return errExpansion
				}
			case laneOutputs:
				outputs += int(v)
				if v == 0 || outputs > rawSegmentBlockBytes/9 {
					return errExpansion
				}
			case laneSigSizes:
				sizes[w.to[laneSig]] += int(v)
			case laneKeySizes:
				sizes[w.to[laneKey]] += int(v)
			case laneWitnessCounts:
				items += int(v)
				if items > rawSegmentBlockBytes {
					return errExpansion
				}
			case laneItemSizes:
				sizes[w.to[laneItem]] += int(v)
			}
		}
		w.lanes[lane].b = w.src.b[start:w.src.off:w.src.off]
	}
	sizes[w.to[laneVersion]] += 4 * n
	sizes[w.to[laneLock]] += 4 * n
	sizes[w.to[lanePrevTx]] += 32 * inputs
	sizes[w.to[lanePrevN]] += 4 * inputs
	sizes[w.to[laneSequence]] += 4 * inputs
	sizes[w.to[laneValue]] += 8 * outputs
	for lane := laneRemainder; lane < laneEnd; lane++ {
		if sizes[lane] < 0 || sizes[lane] > w.src.remaining() {
			return errExpansion
		}
		w.lanes[lane].b, _ = w.src.read(sizes[lane])
	}
	if w.src.remaining() != 0 {
		return errExpansion
	}
	return nil
}
func (p *byteParser) u8Wire() (byte, error) {
	b, err := p.read(1)
	if err != nil {
		return 0, err
	}
	return b[0], nil
}

func expandedWire(raw []byte, f bitcoinFields, decode bool) ([]byte, error) {
	if len(raw) < 81 || len(raw) > rawSegmentBlockBytes || !f.columnar() {
		return nil, errExpansion
	}
	w := wireColumns{src: byteParser{b: raw, off: 80}, decode: decode}
	tx, _, err := w.src.varIntRaw()
	if err != nil || tx == 0 || tx > 100000 {
		return nil, errExpansion
	}
	w.out = append(make([]byte, 0, len(raw)), raw[:w.src.off]...)
	for lane, name := range columnLaneName {
		w.to[lane] = lane
		if name != "" && !f.has(name) {
			w.to[lane] = laneRemainder
		}
	}
	if decode {
		if err = w.partition(int(tx)); err != nil {
			return nil, err
		}
	}
	if err = w.move(int(tx)); err != nil || w.src.remaining() != 0 {
		return nil, errExpansion
	}
	for i := range w.lanes {
		if decode {
			if w.lanes[i].remaining() != 0 {
				return nil, errExpansion
			}
		} else {
			w.out = append(w.out, w.lanes[i].b...)
		}
	}
	if len(w.out) != len(raw) {
		return nil, errExpansion
	}
	return w.out, nil
}

const columnFrameMagic = "GWC9"

func rawFrameMask(frame []byte) (bitcoinFields, bool) {
	if len(frame) < 8 {
		return 0, false
	}
	if bytes.Equal(frame[:8], rawSegmentMagic[:]) {
		return 0, true
	}
	if string(frame[:4]) != columnFrameMagic {
		return 0, false
	}
	f := bitcoinFields(binary.LittleEndian.Uint32(frame[4:8]))
	return f, f&((1<<columnBase)-1) == 1 && f>>30 == 0 && f.columnar()
}
func validRawFrame(frame []byte) bool { _, ok := rawFrameMask(frame); return ok }
func logicalRaw(frame, body []byte) ([]byte, error) {
	fields, ok := rawFrameMask(frame)
	if !ok {
		return nil, errExpansion
	}
	if fields == 0 {
		return body, nil
	}
	return expandedWire(body, fields, true)
}
