package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"strconv"
)

// N1 encodes a whole Alchemy value, including a single child selected from
// a sparse block. Parent row coordinates live in the surrounding DEX.
// The directory holds one uvarint byte length per column, then the columns
// in the order below. All numbers are little endian. End columns contain
// cumulative uint32 boundaries so a parent owns [previous end, current end).
// Equal consecutive ends preserve empty scripts and empty witness stacks.
const (
	bnHeaderVersion = iota
	bnHeader
	bnTxEnd
	bnVersion
	bnSegwit
	bnInputSegwit
	bnInputEnd
	bnOutputEnd
	bnLocktime
	bnPrevID
	bnPrevVout
	bnSigEnd
	bnSigBytes
	bnSequence
	bnWitnessEnd
	bnItemEnd
	bnItemBytes
	bnAmount
	bnScriptEnd
	bnScriptBytes
	bnColumns
)

var errNestedBitcoin = errors.New("invalid nested Bitcoin columns")

// The same schema walk both consumes and recreates the canonical, escaped
// JSON string. Unrecognised key order, aliases and representations fall back
// to the existing lossless store. Never coerce integers via float64.
type bNestedBitcoin struct {
	packing bool
	invalid bool
	raw     []byte
	limit   int
	cols    [bnColumns][]byte
	last    [bnColumns]uint32
}

func bPackNestedJSON(raw []byte) ([]byte, bool) {
	if len(raw) > bTrackResultMaxBytes || !bytes.HasPrefix(raw, []byte(`"{\"`)) {
		return nil, false
	}
	var root byte
	switch {
	case bytes.HasPrefix(raw, []byte(`"{\"header\":`)):
		root = 'B'
	case bytes.HasPrefix(raw, []byte(`"{\"version\":`)):
		root = 'T'
		if bytes.Contains(raw[:min(64, len(raw))], []byte(`,\"previous_hash\":`)) {
			root = 'H'
		}
	case bytes.HasPrefix(raw, []byte(`"{\"prev_txid\":`)):
		root = 'I'
	case bytes.HasPrefix(raw, []byte(`"{\"value_sats\":`)):
		root = 'O'
	case bytes.HasPrefix(raw, []byte(`"{\"data_length\":`)):
		root = 'W'
	default:
		return nil, false
	}
	c := bNestedBitcoin{packing: true, raw: raw}
	c.record(root)
	if c.invalid || len(c.raw) != 0 {
		return nil, false
	}
	header := binary.AppendUvarint([]byte{'N', 1, root}, uint64(len(raw)))
	total := 0
	for _, v := range c.cols {
		header = binary.AppendUvarint(header, uint64(len(v)))
		total += len(v)
	}
	if total+len(header) >= len(raw) {
		return nil, false
	}
	packed := make([]byte, 0, len(header)+total)
	packed = append(packed, header...)
	for _, v := range c.cols {
		packed = append(packed, v...)
	}
	return packed, true
}

func bUnpackNestedJSON(data []byte, limit int) ([]byte, error) {
	if len(data) < 4 || len(data) > bTrackResultMaxBytes || data[0] != 'N' || data[1] != 1 || limit <= 0 {
		return nil, errNestedBitcoin
	}
	root := data[2]
	n, k := binary.Uvarint(data[3:])
	if k <= 0 || n > uint64(min(limit, bTrackResultMaxBytes)) {
		return nil, errNestedBitcoin
	}
	data = data[3+k:]
	var widths [bnColumns]int
	for i := range widths {
		size, k := binary.Uvarint(data)
		if k <= 0 || size > uint64(len(data)-k) {
			return nil, errNestedBitcoin
		}
		widths[i] = int(size)
		data = data[k:]
	}
	c := bNestedBitcoin{limit: int(n)}
	for i, width := range widths {
		if width > len(data) {
			return nil, errNestedBitcoin
		}
		c.cols[i], data = data[:width], data[width:]
	}
	if len(data) != 0 {
		return nil, errNestedBitcoin
	}
	// Don't allocate from an unchecked declared length on a corrupt page.
	c.raw = make([]byte, 0, min(c.limit, 64<<10))
	c.record(root)
	if c.invalid || len(c.raw) != c.limit {
		return nil, errNestedBitcoin
	}
	for _, v := range c.cols {
		if len(v) != 0 {
			return nil, errNestedBitcoin
		}
	}
	return c.raw, nil
}

func (c *bNestedBitcoin) literal(s string) {
	if c.invalid {
		return
	}
	if c.packing {
		if !bytes.HasPrefix(c.raw, []byte(s)) {
			c.invalid = true
			return
		}
		c.raw = c.raw[len(s):]
	} else if len(s) <= c.limit-len(c.raw) {
		c.raw = append(c.raw, s...)
	} else {
		c.invalid = true
	}
}

func (c *bNestedBitcoin) take(col, size int) []byte {
	v := c.cols[col]
	if len(v) < size {
		c.invalid = true
		return nil
	}
	c.cols[col] = v[size:]
	return v[:size]
}

// Only version fields can be signed. For variable-sized fields the JSON
// count/length is derived from the boundaries rather than stored twice.
func (c *bNestedBitcoin) number(col int) int {
	if c.invalid {
		return 0
	}
	signed := col == bnVersion || col == bnHeaderVersion
	boundary := col == bnTxEnd || col == bnInputEnd || col == bnOutputEnd || col == bnSigEnd || col == bnWitnessEnd || col == bnItemEnd || col == bnScriptEnd
	width := 4
	if col == bnAmount {
		width = 8
	}
	var v uint64
	if c.packing {
		end := 0
		if signed && len(c.raw) > 0 && c.raw[0] == '-' {
			end++
		}
		begin := end
		for end < len(c.raw) && c.raw[end] >= '0' && c.raw[end] <= '9' {
			end++
		}
		if begin == end || end > 20 || c.raw[begin] == '0' && end > 1 {
			c.invalid = true
			return 0
		}
		var err error
		if signed {
			var num int64
			num, err = strconv.ParseInt(string(c.raw[:end]), 10, 32)
			v = uint64(uint32(num))
		} else {
			v, err = strconv.ParseUint(string(c.raw[:end]), 10, width*8)
		}
		if err != nil {
			c.invalid = true
			return 0
		}
		c.raw = c.raw[end:]
		if boundary {
			if v > uint64(bTrackResultMaxBytes)-uint64(c.last[col]) {
				c.invalid = true
				return 0
			}
			c.last[col] += uint32(v)
			c.cols[col] = binary.LittleEndian.AppendUint32(c.cols[col], c.last[col])
		} else if width == 8 {
			c.cols[col] = binary.LittleEndian.AppendUint64(c.cols[col], v)
		} else {
			c.cols[col] = binary.LittleEndian.AppendUint32(c.cols[col], uint32(v))
		}
	} else {
		src := c.take(col, width)
		if c.invalid {
			return 0
		}
		if width == 8 {
			v = binary.LittleEndian.Uint64(src)
		} else {
			v = uint64(binary.LittleEndian.Uint32(src))
		}
		if boundary {
			if v > uint64(bTrackResultMaxBytes) || uint32(v) < c.last[col] {
				c.invalid = true
				return 0
			}
			v, c.last[col] = v-uint64(c.last[col]), uint32(v)
		}
		var buf [20]byte
		var digits []byte
		if signed {
			digits = strconv.AppendInt(buf[:0], int64(int32(v)), 10)
		} else {
			digits = strconv.AppendUint(buf[:0], v, 10)
		}
		c.literal(string(digits))
	}
	if boundary && !c.invalid {
		return int(v)
	}
	return 0
}

func (c *bNestedBitcoin) blob(col, n int) {
	if c.invalid {
		return
	}
	if c.packing {
		if n > len(c.raw)/2 {
			c.invalid = true
			return
		}
		src := c.raw[:n*2]
		for _, ch := range src {
			if ch >= 'A' && ch <= 'F' {
				c.invalid = true
				return
			}
		}
		var err error
		c.cols[col], err = hex.AppendDecode(c.cols[col], src)
		if err != nil {
			c.invalid = true
			return
		}
		c.raw = c.raw[n*2:]
	} else {
		if n > (c.limit-len(c.raw))/2 {
			c.invalid = true
			return
		}
		c.raw = hex.AppendEncode(c.raw, c.take(col, n))
	}
}

func (c *bNestedBitcoin) option(col int, s string) bool {
	if c.invalid {
		return false
	}
	present := false
	if c.packing {
		present = bytes.HasPrefix(c.raw, []byte(s))
		flag := byte(0)
		if present {
			flag = 1
		}
		c.cols[col] = append(c.cols[col], flag)
	} else {
		v := c.take(col, 1)
		if c.invalid || v[0] > 1 {
			c.invalid = true
			return false
		}
		present = v[0] == 1
	}
	if present {
		c.literal(s)
	}
	return present
}

func (c *bNestedBitcoin) list(count int, item func()) {
	c.literal("[")
	for i := 0; i < count && !c.invalid; i++ {
		if i > 0 {
			c.literal(",")
		}
		item()
	}
	c.literal("]")
}

func (c *bNestedBitcoin) record(root byte) {
	c.literal(`"`)
	switch root {
	case 'B':
		c.literal(`{\"header\":`)
		c.header()
		c.literal(`,\"transaction_count\":`)
		n := c.number(bnTxEnd)
		c.literal(`,\"transactions\":`)
		c.list(n, c.transaction)
		c.literal("}")
	case 'H':
		c.header()
	case 'T':
		c.transaction()
	case 'I':
		c.input()
	case 'O':
		c.output()
	case 'W':
		c.item()
	default:
		c.invalid = true
	}
	c.literal(`"`)
}

func (c *bNestedBitcoin) header() {
	c.literal(`{\"version\":`)
	c.number(bnHeaderVersion)
	c.literal(`,\"previous_hash\":\"`)
	c.blob(bnHeader, 32)
	c.literal(`\",\"merkle_root\":\"`)
	c.blob(bnHeader, 32)
	c.literal(`\",\"timestamp\":`)
	c.number(bnHeader)
	c.literal(`,\"bits\":`)
	c.number(bnHeader)
	c.literal(`,\"nonce\":`)
	c.number(bnHeader)
	c.literal("}")
}
func (c *bNestedBitcoin) transaction() {
	c.literal(`{\"version\":`)
	c.number(bnVersion)
	c.option(bnSegwit, `,\"marker\":0,\"flag\":1`)
	c.literal(`,\"input_count\":`)
	n := c.number(bnInputEnd)
	c.literal(`,\"inputs\":`)
	c.list(n, c.input)
	c.literal(`,\"output_count\":`)
	n = c.number(bnOutputEnd)
	c.literal(`,\"outputs\":`)
	c.list(n, c.output)
	c.literal(`,\"locktime\":`)
	c.number(bnLocktime)
	c.literal("}")
}
func (c *bNestedBitcoin) input() {
	c.literal(`{\"prev_txid\":\"`)
	c.blob(bnPrevID, 32)
	c.literal(`\",\"prev_vout\":`)
	c.number(bnPrevVout)
	c.literal(`,\"script_length\":`)
	n := c.number(bnSigEnd)
	c.literal(`,\"script_sig\":\"`)
	c.blob(bnSigBytes, n)
	c.literal(`\",\"sequence\":`)
	c.number(bnSequence)
	if c.option(bnInputSegwit, `,\"witness_count\":`) {
		n = c.number(bnWitnessEnd)
		c.literal(`,\"witness\":`)
		c.list(n, c.item)
	} else {
		// Non-SegWit inputs still occupy a row in the witness directory.
		if c.packing {
			c.cols[bnWitnessEnd] = binary.LittleEndian.AppendUint32(c.cols[bnWitnessEnd], c.last[bnWitnessEnd])
		} else if !c.invalid {
			end := c.take(bnWitnessEnd, 4)
			if c.invalid || binary.LittleEndian.Uint32(end) != c.last[bnWitnessEnd] {
				c.invalid = true
			}
		}
	}
	c.literal("}")
}
func (c *bNestedBitcoin) output() {
	c.literal(`{\"value_sats\":`)
	c.number(bnAmount)
	c.literal(`,\"script_length\":`)
	n := c.number(bnScriptEnd)
	c.literal(`,\"script_pubkey\":\"`)
	c.blob(bnScriptBytes, n)
	c.literal(`\"}`)
}
func (c *bNestedBitcoin) item() {
	c.literal(`{\"data_length\":`)
	n := c.number(bnItemEnd)
	c.literal(`,\"data\":\"`)
	c.blob(bnItemBytes, n)
	c.literal(`\"}`)
}
