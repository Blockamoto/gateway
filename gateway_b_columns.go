package main

// Column pages are immutable. A physical reference contains the column and
// its dictionary slot, never the logical Bitcoin position. Different fields
// may share a value, even when their own rows have different coordinates.
import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
)

const (
	bColumnMagic      = "GWC2"
	bColumnBits       = 20
	bColumnRows       = 1 << bColumnBits
	bColJSON     byte = iota
	bColUint
	bColNegative
	bColBytes
	bColHash
	bColNested
)

var errBColumn = errors.New("invalid Gateway column page")

type bColumnKey struct {
	field string
	kind  byte
}
type bColumn struct {
	kind       byte
	count      uint32
	ends, data []byte
}
type bColumns struct {
	byField map[bColumnKey]int
	list    []bColumn
	size    int
}

func bColumnEncode(raw []byte) (byte, []byte) {
	if len(raw) > 0 && raw[0] >= '0' && raw[0] <= '9' {
		if u, err := strconv.ParseUint(string(raw), 10, 64); err == nil {
			return bColUint, binary.LittleEndian.AppendUint64(nil, u)
		}
	}
	if len(raw) > 1 && raw[0] == '-' && raw[1] != '0' {
		if i, err := strconv.ParseInt(string(raw), 10, 64); err == nil {
			return bColNegative, binary.LittleEndian.AppendUint64(nil, uint64(i))
		}
	}
	if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
		if raw[1] == '{' {
			if data, ok := bPackNestedJSON(raw); ok && len(data) < len(raw) {
				return bColNested, data
			}
		}
		// Only canonical lowercase hex round-trips without changing the logical digest.
		if len(raw)%2 == 0 {
			b := raw[1 : len(raw)-1]
			for _, v := range b {
				if !(v >= '0' && v <= '9' || v >= 'a' && v <= 'f') {
					return bColJSON, raw
				}
			}
			decoded := make([]byte, len(b)/2)
			if _, err := hex.Decode(decoded, b); err == nil {
				if len(decoded) == 32 {
					return bColHash, decoded
				}
				return bColBytes, decoded
			}
		}
	}
	return bColJSON, raw
}

func bColumnWidth(kind byte) int {
	switch kind {
	case bColUint, bColNegative:
		return 8
	case bColHash:
		return 32
	case bColBytes, bColJSON, bColNested:
		return 0
	}
	return -1
}

func (cols *bColumns) add(field string, raw []byte) (uint32, error) {
	kind, data := bColumnEncode(raw)
	if cols.byField == nil {
		cols.byField = make(map[bColumnKey]int)
		cols.size = 4
	}
	key := bColumnKey{field, kind}
	id, ok := cols.byField[key]
	if !ok || cols.list[id].count >= bColumnRows {
		id = len(cols.list)
		if id >= 1<<(32-bColumnBits) {
			return 0, errBColumn
		}
		cols.byField[key] = id
		cols.list = append(cols.list, bColumn{kind: kind})
		cols.size += 9
	}
	c := &cols.list[id]
	pos := uint32(id)<<bColumnBits | c.count
	cols.size += len(data)
	if bColumnWidth(kind) == 0 {
		cols.size += 4
		c.ends = binary.LittleEndian.AppendUint32(c.ends, uint32(len(c.data)+len(data)))
	}
	if cols.size > bTrackResultMaxBytes {
		return 0, errors.New("DEX column page exceeds byte budget")
	}
	c.data = append(c.data, data...)
	c.count++
	return pos, nil
}

func (cols *bColumns) encode() []byte {
	data := make([]byte, 0, cols.size)
	data = append(data, bColumnMagic...)
	for _, c := range cols.list {
		data = append(data, c.kind)
		data = binary.LittleEndian.AppendUint32(data, c.count)
		data = binary.LittleEndian.AppendUint32(data, uint32(len(c.data)))
		data = append(data, c.ends...)
		data = append(data, c.data...)
	}
	return data
}

// Fixed-width vectors need no offsets. For byte strings each end is relative
// to the start of the byte pool, so an empty witness item is unambiguous.
func bOpenColumns(data []byte) ([]bColumn, error) {
	if !bytes.HasPrefix(data, []byte(bColumnMagic)) {
		return nil, errBColumn
	}
	data = data[len(bColumnMagic):]
	var cols []bColumn
	for len(data) > 0 {
		if len(data) < 9 || len(cols) >= 1<<(32-bColumnBits) {
			return nil, errBColumn
		}
		c := bColumn{kind: data[0], count: binary.LittleEndian.Uint32(data[1:])}
		n := int(binary.LittleEndian.Uint32(data[5:]))
		data = data[9:]
		width := bColumnWidth(c.kind)
		if c.count == 0 || c.count > bColumnRows || width < 0 || n < 0 || n > len(data) {
			return nil, errBColumn
		}
		if width == 0 {
			k := int(c.count) * 4
			if k > len(data)-n {
				return nil, errBColumn
			}
			c.ends, data = data[:k], data[k:]
			if int(binary.LittleEndian.Uint32(c.ends[k-4:])) != n {
				return nil, errBColumn
			}
		} else if int(c.count)*width != n {
			return nil, errBColumn
		}
		c.data, data = data[:n], data[n:]
		cols = append(cols, c)
	}
	if len(cols) == 0 {
		return nil, errBColumn
	}
	return cols, nil
}

func (c bColumn) value(row uint32, limit int) (json.RawMessage, error) {
	if row >= c.count || limit <= 0 {
		return nil, errBColumn
	}
	width := bColumnWidth(c.kind)
	start, end := int(row)*width, int(row+1)*width
	if width == 0 {
		if row > 0 {
			start = int(binary.LittleEndian.Uint32(c.ends[(row-1)*4:]))
		}
		end = int(binary.LittleEndian.Uint32(c.ends[row*4:]))
	}
	if start < 0 || end < start || end > len(c.data) {
		return nil, errBColumn
	}
	b := c.data[start:end]
	switch c.kind {
	case bColUint:
		return strconv.AppendUint(nil, binary.LittleEndian.Uint64(b), 10), nil
	case bColNegative:
		return strconv.AppendInt(nil, int64(binary.LittleEndian.Uint64(b)), 10), nil
	case bColBytes, bColHash:
		if len(b)*2+2 > limit {
			return nil, errBColumn
		}
		raw := make([]byte, len(b)*2+2)
		raw[0] = '"'
		raw[len(raw)-1] = '"'
		hex.Encode(raw[1:], b)
		return raw, nil
	case bColNested:
		return bUnpackNestedJSON(b, limit)
	case bColJSON:
		if len(b) > 0 && len(b) <= limit {
			return b, nil
		}
	}
	return nil, errBColumn
}

func (w *bDexWriter) discoverColumns(ctx context.Context, data []byte, page int) error {
	cols, err := bOpenColumns(data)
	if err != nil {
		return err
	}
	budget := bTrackResultMaxBytes
	for i, c := range cols {
		for j := uint32(0); j < c.count; j++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			raw, err := c.value(j, budget)
			if err != nil {
				return err
			}
			budget -= len(raw)
			w.existing[sha256.Sum256(raw)] = bDexCell{page, uint32(i)<<bColumnBits | j}
		}
	}
	return nil
}
