package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"strconv"
)

// Only the canonical, complete, ordered output vectors produced by the fields
// worker are candidates. Other result shapes keep their explicit identities.
// Positional metadata is regenerated on read. The calculation itself, its
// typed values and all bytes after the output ordinal vector stay untouched.
const (
	tableRunOutputMagic           = "GWTCAL03"
	tableRunSegmentOutputMagic    = "GWTCAL04"
	tableRunOutputIDsMagic        = "GWTCAL05"
	tableRunSegmentOutputIDsMagic = "GWTCAL06"
	outputVectorStart             = `{"tables":{"outputs":{"layout":"columns","length":`
	outputParentsStart            = `,"parents":[`
	outputOrdinalsStart           = `],"fields":{"output_index":[`
)

type outputVectorParent struct {
	Start  int    `json:"start"`
	Height int64  `json:"height"`
	Hash   string `json:"block_hash"`
	TxID   string `json:"txid"`
	Tx     int    `json:"tx_index"`
}

// Count JSON cells without allocating copies of the values or converting
// large integers to floats. Their original bytes are in the preserved suffix.
type outputVectorCell struct{}

func (*outputVectorCell) UnmarshalJSON([]byte) error { return nil }

type packedOutputGroups struct {
	data    []byte
	withIDs bool
}

func (s tableRunSummary) compactOutputs() *packedOutputGroups {
	raw := s.Values
	if len(raw) > tableRunRequestBytes || !bytes.HasPrefix(raw, []byte(outputVectorStart)) || s.From < 0 || s.To < s.From || s.To > 1<<31-1 {
		return nil
	}
	var definition struct {
		Mode   string
		Recipe struct{ Child, Filter, Match, Projection json.RawMessage }
	}
	if json.Unmarshal(s.Definition, &definition) != nil || definition.Mode != "fields" {
		return nil
	}
	for _, special := range []json.RawMessage{definition.Recipe.Child, definition.Recipe.Filter, definition.Recipe.Match, definition.Recipe.Projection} {
		if len(special) != 0 && !bytes.Equal(special, []byte("null")) {
			return nil
		}
	}
	var shape struct {
		Tables map[string]struct {
			Length int
			Fields map[string][]outputVectorCell
		}
	}
	if json.Unmarshal(raw, &shape) != nil || len(shape.Tables) != 1 {
		return nil
	}
	out := shape.Tables["outputs"]
	if out.Length < 1 || out.Length > len(raw)/2 || len(out.Fields) < 2 {
		return nil
	}
	for _, cells := range out.Fields {
		if len(cells) != out.Length {
			return nil
		}
	}
	left := bytes.Index(raw, []byte(outputParentsStart))
	right := bytes.Index(raw, []byte(outputOrdinalsStart))
	if left < 0 || right <= left+len(outputParentsStart) {
		return nil
	}
	rest := raw[right+len(outputOrdinalsStart):]
	last := bytes.IndexByte(rest, ']')
	if last < 0 {
		return nil
	}

	// Original byte length, row count, then for each consecutive height
	// a 32-byte hash, a transaction count and one cumulative end per tx.
	// Preserve a worker-supplied ID once per transaction, directly before
	// its end. Do not require a separate transaction index for reassembly.
	data := binary.LittleEndian.AppendUint32(nil, uint32(len(raw)))
	data = binary.LittleEndian.AppendUint32(data, uint32(out.Length))
	dec := json.NewDecoder(bytes.NewReader(raw[left+len(outputParentsStart)-1 : right+1]))
	if token, e := dec.Token(); e != nil || token != json.Delim('[') {
		return nil
	}
	height := s.From - 1
	var hash string
	var withIDs bool
	countAt, tx, start := 0, 0, -1
	for dec.More() {
		var p outputVectorParent
		if dec.Decode(&p) != nil || p.Start <= start || p.Start >= out.Length {
			return nil
		}
		if start < 0 {
			withIDs = p.TxID != ""
			if p.Start != 0 {
				return nil
			}
		} else {
			data = binary.LittleEndian.AppendUint32(data, uint32(p.Start))
		}
		if p.Height != height || start < 0 {
			if p.Height != height+1 || p.Height > s.To || !recipeStoreHashValid(p.Hash) {
				return nil
			}
			if start >= 0 {
				binary.LittleEndian.PutUint32(data[countAt:], uint32(tx))
			}
			hash, height, tx = p.Hash, p.Height, 0
			id, err := hex.DecodeString(hash)
			if err != nil || len(id) != 32 {
				return nil
			}
			data = append(data, id...)
			countAt = len(data)
			data = binary.LittleEndian.AppendUint32(data, 0)
		}
		if p.Tx != tx || p.Hash != hash {
			return nil
		}
		if withIDs != (p.TxID != "") {
			return nil
		}
		if withIDs {
			if !recipeStoreHashValid(p.TxID) {
				return nil
			}
			var err error
			data, err = hex.AppendDecode(data, []byte(p.TxID))
			if err != nil {
				return nil
			}
		}
		start = p.Start
		tx++
	}
	if start < 0 || height != s.To || hash != s.BlockHash {
		return nil
	}
	binary.LittleEndian.PutUint32(data[countAt:], uint32(tx))
	data = binary.LittleEndian.AppendUint32(data, uint32(out.Length))
	if len(data)+len(rest)-last-1+sha256.Size >= len(raw) {
		return nil
	}
	data = append(data, rest[last+1:]...)
	// This verifies every implied ordinal, name, property order, hash and
	// numeric spelling. A sparse or rearranged result must round-trip exactly
	// or use its original representation.
	if !bytes.Equal(raw, restoreOutputGroups(data, s.From, s.To, withIDs)) {
		return nil
	}
	return &packedOutputGroups{data: data, withIDs: withIDs}
}

// Fail closed before expanding corrupt row counts. The first pass emits
// parents, the second emits the output numbers. No Bitcoin data is needed.
func restoreOutputGroups(data []byte, from, to int64, withIDs bool) []byte {
	stride := 4
	if withIDs {
		stride += 32
	}
	if len(data) < 8 || from < 0 || to < from || to > 1<<31-1 || to-from+1 > int64((len(data)-8)/(36+stride)) {
		return nil
	}
	size := int(binary.LittleEndian.Uint32(data))
	rows := int(binary.LittleEndian.Uint32(data[4:]))
	if size <= len(data) || size > tableRunRequestBytes || rows < 1 || rows > size/2 {
		return nil
	}
	out := make([]byte, 0, size)
	out = append(out, outputVectorStart...)
	out = strconv.AppendInt(out, int64(rows), 10)
	out = append(out, outputParentsStart...)
	for pass := 0; pass < 2; pass++ {
		src := data[8:]
		start := 0
		for h := from; h <= to; h++ {
			if len(src) < 36 {
				return nil
			}
			hash := src[:32]
			count := int(binary.LittleEndian.Uint32(src[32:]))
			src = src[36:]
			if count <= 0 || count > len(src)/stride || count > rows-start {
				return nil
			}
			for tx := 0; tx < count; tx++ {
				id := src[:stride-4]
				end := int(binary.LittleEndian.Uint32(src[stride-4:]))
				src = src[stride:]
				if end <= start || end > rows || len(out) > size {
					return nil
				}
				if pass == 0 {
					if start != 0 {
						out = append(out, ',')
					}
					out = append(out, `{"start":`...)
					out = strconv.AppendInt(out, int64(start), 10)
					out = append(out, `,"height":`...)
					out = strconv.AppendInt(out, h, 10)
					out = append(out, `,"block_hash":"`...)
					out = hex.AppendEncode(out, hash)
					if withIDs {
						out = append(out, `","txid":"`...)
						out = hex.AppendEncode(out, id)
					}
					out = append(out, `","tx_index":`...)
					out = strconv.AppendInt(out, int64(tx), 10)
					out = append(out, '}')
				} else {
					for i := start; i < end; i++ {
						if len(out) >= size {
							return nil
						}
						if i > 0 {
							out = append(out, ',')
						}
						out = strconv.AppendInt(out, int64(i-start), 10)
					}
				}
				start = end
			}
		}
		if start != rows {
			return nil
		}
		if pass == 0 {
			out = append(out, outputOrdinalsStart...)
		} else {
			if len(out)+1+len(src) != size {
				return nil
			}
			out = append(out, ']')
			out = append(out, src...)
		}
	}
	return out
}
