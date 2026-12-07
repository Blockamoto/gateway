package main

// The enclosing track authenticates the compressed bytes and the reconstructed
// logical result separately. Only the small block-level header remains JSON.
// Each field has its own stream, with gaps for omitted rows. Positions refer
// to the original block, never to the subset's ordinal in a filtered stream.
import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strconv"
	"unicode/utf8"
)

const (
	bColumnVersion      = 1
	bColumnMaxRows      = 100000 // engine.MAX_ROWS
	bColumnMaxProjected = 150000 // engine.MAX_PROJECTED_ROWS
	bColumnMaxFields    = 4096
	bColumnMaxCells     = 4_000_000
	bColumnBudget       = 2 * bTrackResultMaxBytes
)

var errColumnReceipt = errors.New("invalid or oversized column receipt")

type bColumnWriter []byte

func (w *bColumnWriter) number(n uint64) { *w = binary.AppendUvarint(*w, n) }
func (w *bColumnWriter) blob(p []byte)   { w.number(uint64(len(p))); *w = append(*w, p...) }
func (w *bColumnWriter) count(n int, missing bool) {
	if missing {
		w.number(0)
	} else {
		w.number(uint64(n) + 1)
	}
}

// A zero marker denotes an absent coordinate. Index zero encodes as one.
func columnCoord(row *bTrackRow, k int) **int {
	switch k {
	case 0:
		return &row.Tx
	case 1:
		return &row.Input
	case 2:
		return &row.Output
	default:
		return &row.Item
	}
}
func columnCoordKey(key string) int {
	switch key {
	case "tx_index":
		return 0
	case "input_index":
		return 1
	case "output_index":
		return 2
	case "item_index":
		return 3
	}
	return -1
}

const (
	columnNull = iota
	columnRepeat
	columnUint
	columnCoordinate
	columnNil
	columnLiteral
)

func bColumnRowLimit(r *bTrackResult) int {
	if r.Kind == "alchemy" && r.Schema["occurrence_index"] == "uint?" {
		return bColumnMaxProjected
	}
	return bColumnMaxRows
}

func bEncodeColumnReceipt(r *bDexReceipt) ([]byte, error) {
	if r == nil {
		return nil, errColumnReceipt
	}
	header := *r
	tx, rows := r.Result.Transactions, r.Result.Rows
	if len(tx) > bColumnMaxRows || len(rows) > bColumnRowLimit(&r.Result) {
		return nil, errColumnReceipt
	}
	header.Result.Transactions = nil
	header.Result.Rows = nil
	h, err := json.Marshal(header)
	if err != nil {
		return nil, err
	}
	if len(h) > bColumnBudget {
		return nil, errColumnReceipt
	}
	w := bColumnWriter{bColumnVersion}
	w.blob(h)
	w.count(len(tx), tx == nil)
	for _, t := range tx {
		if t.Index < 0 || t.Inputs < 0 || t.Outputs < 0 {
			return nil, errColumnReceipt
		}
		w.number(uint64(t.Index))
	}
	for _, t := range tx {
		v, err := strconv.ParseUint(t.ID, 10, 64)
		if err != nil || strconv.FormatUint(v, 10) != t.ID {
			return nil, errColumnReceipt
		}
		w.number(v)
	}
	for _, t := range tx {
		w.number(uint64(t.Inputs))
	}
	for _, t := range tx {
		w.number(uint64(t.Outputs))
	}
	w.count(len(rows), rows == nil)
	for k := 0; k < 4; k++ {
		for i := range rows {
			p := *columnCoord(&rows[i], k)
			if p == nil {
				w.number(0)
				continue
			}
			if *p < 0 {
				return nil, errColumnReceipt
			}
			w.number(uint64(*p) + 1)
		}
	}
	// Retain nil vs empty maps and avoid a rows x schema scan for sparse keys.
	columns := make(map[string][]int)
	cells, budget := 0, bColumnBudget-len(h)
	for i, row := range rows {
		w.count(len(row.Fields), row.Fields == nil)
		cells += len(row.Fields)
		if cells > bColumnMaxCells {
			return nil, errColumnReceipt
		}
		for key, val := range row.Fields {
			budget -= len(key) + len(val) + 4
			if budget < 0 {
				return nil, errColumnReceipt
			}
			columns[key] = append(columns[key], i)
		}
		if len(columns) > bColumnMaxFields {
			return nil, errColumnReceipt
		}
	}
	keys := make([]string, 0, len(columns))
	for key := range columns {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	w.number(uint64(len(keys)))
	for _, key := range keys {
		if !utf8.ValidString(key) {
			return nil, errColumnReceipt
		}
		w.blob([]byte(key))
		positions := columns[key]
		w.number(uint64(len(positions)))
		prev := -1
		var last json.RawMessage
		coord := columnCoordKey(key)
		for _, index := range positions {
			if len(positions) < len(rows) {
				w.number(uint64(index - prev - 1))
			}
			row := &rows[index]
			val := row.Fields[key]
			switch {
			case val == nil:
				w.number(columnNil)
			case string(val) == "null":
				w.number(columnNull)
			case last != nil && bytes.Equal(last, val):
				w.number(columnRepeat)
			default:
				if n, e := strconv.ParseUint(string(val), 10, 64); e == nil && (len(val) == 1 || val[0] != '0') {
					if coord >= 0 && *columnCoord(row, coord) != nil && n == uint64(**columnCoord(row, coord)) {
						w.number(columnCoordinate)
					} else {
						w.number(columnUint)
						w.number(n)
					}
				} else {
					if !json.Valid(val) {
						return nil, errColumnReceipt
					}
					w.number(columnLiteral + uint64(len(val)))
					w = append(w, val...)
				}
			}
			prev, last = index, val
		}
	}
	if len(w) > bColumnBudget {
		return nil, errColumnReceipt
	}
	return w, nil
}

// A sticky error means no malformed length or overflowing varint is ever used
// for allocation or slicing. Decoding publishes only a complete receipt.
type bColumnReader struct {
	data []byte
	bad  bool
}

func (rd *bColumnReader) number() uint64 {
	if rd.bad {
		return 0
	}
	n, size := binary.Uvarint(rd.data)
	if size <= 0 || size > 1 && rd.data[size-1] == 0 {
		rd.bad = true
		return 0
	}
	rd.data = rd.data[size:]
	return n
}
func (rd *bColumnReader) limit(max int) int {
	n := rd.number()
	if max < 0 || n > uint64(max) {
		rd.bad = true
		return 0
	}
	return int(n)
}
func (rd *bColumnReader) take(n uint64) []byte {
	if n > uint64(len(rd.data)) || rd.bad {
		rd.bad = true
		return nil
	}
	data := rd.data[:n:n]
	rd.data = rd.data[n:]
	return data
}

func bDecodeColumnReceipt(raw []byte, r *bDexReceipt) error {
	if r == nil || len(raw) < 2 || len(raw) > bColumnBudget || raw[0] != bColumnVersion {
		return errColumnReceipt
	}
	rd := bColumnReader{data: raw[1:]}
	var rec bDexReceipt
	h := rd.take(rd.number())
	if len(h) == 0 || h[0] != '{' || json.Unmarshal(h, &rec) != nil || rec.Result.Rows != nil || rec.Result.Transactions != nil {
		return errColumnReceipt
	}
	budget := bColumnBudget - len(h)
	if n := rd.limit(bColumnMaxRows + 1); n > 0 {
		if (n - 1) > len(rd.data)/4 {
			return errColumnReceipt
		}
		tx := make([]bTrackTransaction, n-1)
		for i := range tx {
			tx[i].Index = rd.limit(math.MaxInt)
		}
		for i := range tx {
			tx[i].ID = strconv.FormatUint(rd.number(), 10)
		}
		for i := range tx {
			tx[i].Inputs = rd.limit(math.MaxInt)
		}
		for i := range tx {
			tx[i].Outputs = rd.limit(math.MaxInt)
		}
		rec.Result.Transactions = tx
	}
	var rows []bTrackRow
	if n := rd.limit(bColumnRowLimit(&rec.Result) + 1); n > 0 {
		if n-1 > len(rd.data)/5 {
			return errColumnReceipt
		}
		rows = make([]bTrackRow, n-1)
	}
	for k := 0; k < 4; k++ {
		for i := range rows {
			n := rd.number()
			if n > 0 {
				if n-1 > math.MaxInt {
					return errColumnReceipt
				}
				v := int(n - 1)
				*columnCoord(&rows[i], k) = &v
			}
		}
	}
	expected := make([]int, len(rows))
	total := 0
	for i := range rows {
		if n := rd.limit(bColumnMaxFields + 1); n > 0 {
			expected[i] = n - 1
			total += n - 1
			if total > bColumnMaxCells {
				return errColumnReceipt
			}
			rows[i].Fields = make(map[string]json.RawMessage)
		}
	}
	if rd.bad || total > len(rd.data) {
		return errColumnReceipt
	}
	nkeys := rd.limit(bColumnMaxFields)
	var priorKey string
	for k := 0; k < nkeys; k++ {
		key := string(rd.take(rd.number()))
		if !utf8.ValidString(key) || (k > 0 && key <= priorKey) {
			return errColumnReceipt
		}
		priorKey = key
		count := rd.limit(len(rows))
		if rd.bad || count == 0 || count > total {
			return errColumnReceipt
		}
		total -= count
		coord := columnCoordKey(key)
		var last json.RawMessage
		index := -1
		for i := 0; i < count; i++ {
			index++
			if count < len(rows) {
				index += rd.limit(len(rows) - index - 1)
			}
			if rd.bad || index >= len(rows) || expected[index] <= 0 {
				return errColumnReceipt
			}
			row := &rows[index]
			expected[index]--
			var val json.RawMessage
			switch tag := rd.number(); tag {
			case columnNil:
			case columnNull:
				val = json.RawMessage("null")
			case columnRepeat:
				if last == nil {
					return errColumnReceipt
				}
				val = last
			case columnUint:
				val = strconv.AppendUint(nil, rd.number(), 10)
			case columnCoordinate:
				if coord < 0 || *columnCoord(row, coord) == nil {
					return errColumnReceipt
				}
				val = strconv.AppendInt(nil, int64(**columnCoord(row, coord)), 10)
			default:
				val = rd.take(tag - columnLiteral)
				if !json.Valid(val) {
					return errColumnReceipt
				}
			}
			budget -= len(key) + len(val) + 4
			if rd.bad || budget < 0 {
				return errColumnReceipt
			}
			row.Fields[key] = val
			last = val
		}
	}
	if rd.bad || len(rd.data) != 0 || total != 0 {
		return errColumnReceipt
	}
	rec.Result.Rows = rows
	*r = rec
	return nil
}
