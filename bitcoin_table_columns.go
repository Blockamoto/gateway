package main

// The Table column format separates the *shape* of a range from its
// values. Counts partition child rows in original order. One output count
// addresses every retained output column of a transaction. No row carries
// its own copy of a transaction ID, block hash, or absolute byte position.
//
// Field masks are persisted. Keep the ten legacy bits unchanged. Each
// further bit is a stable schema key, never a user-visible display name.
import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"slices"
	"strings"
)

var bitcoinColumnNames = []string{
	"blocks.transaction_count",
	"transactions.version", "transactions.marker", "transactions.flag",
	"transactions.input_count", "transactions.output_count", "transactions.locktime",
	"transactions.txid", "transactions.offset",
	"inputs.prev_txid", "inputs.prev_vout", "inputs.sequence", "inputs.item_count", "inputs.script_sig",
	"outputs.value_sats", "outputs.script_pubkey",
	"witnesses.item_count", "witnesses.data",
	"script.token_bytes", "script.data",
	"expanded",
}

const (
	columnBase                      = 10
	columnMagic                     = "GWTBCOL1"
	columnReceiptSize               = len(columnMagic) + sha256.Size
	columnCountOnly   bitcoinFields = 1 | 1<<columnBase
)

func (f bitcoinFields) columnar() bool { return f>>columnBase != 0 }
func (f bitcoinFields) body() bool     { return f.has("block") || f.has("transactions") || f.columnar() }
func (f bitcoinFields) scope(name string) bool {
	if f.has(name) {
		return true
	}
	if !f.columnar() {
		return false
	}
	switch name {
	case "transactions":
		return f & ^(columnCountOnly|2|(1<<30)) != 0
	case "inputs":
		return f&(31<<19|15<<26) != 0
	case "outputs":
		return f&(3<<24|3<<28) != 0
	case "witnesses":
		return f&(3<<26|3<<28) != 0
	case "operations":
		return f&(3<<28) != 0
	}
	return false
}

func (f bitcoinFields) readMask() bitcoinFields {
	if !f.columnar() {
		return f
	}
	m := bitcoinFields(1)
	for i, name := range bitcoinFieldNames[:columnBase] {
		// The input/output script material needed to read a token is transient.
		if f.scope(name) || f.has("outputs."+name) || f.has("inputs."+name) ||
			f.scope("operations") && (name == "script_pubkey" || name == "script_sig") {
			m |= 1 << i
		}
	}
	return m
}

// What a source can actually answer. A sparse projection never acquires
// the capabilities of a whole group merely by carrying its row boundaries.
func (f bitcoinFields) columnKeys() map[string][]string {
	result := secondaryBitcoinColumns(1, false)
	result["header"] = append(result["header"], "transaction_count")
	for _, scope := range []string{"transactions", "inputs", "outputs", "witnesses", "operations"} {
		if !f.scope(scope) {
			continue
		}
		keys := []string{"height", "block_hash", "tx_index"}
		// The same stored parent ID can be projected onto each descendant.
		// Without it the ordinal still supplies an exact row address.
		if f.has("transactions.txid") {
			keys = append(keys, "txid")
		}
		switch scope {
		case "transactions":
			if f.scope("outputs") {
				keys = append(keys, "output_count")
			}
			if f.scope("inputs") {
				keys = append(keys, "input_count")
			}
		case "inputs":
			keys = append(keys, "input_index")
		case "outputs":
			keys = append(keys, "output_index")
		case "witnesses":
			keys = append(keys, "input_index", "item_index", "item_count")
		case "operations":
			keys = append(keys, "input_index", "output_index", "item_index", "token_index")
		}
		for _, name := range bitcoinColumnNames {
			prefix, key, _ := strings.Cut(name, ".")
			if prefix == "script" {
				prefix = "operations"
			}
			if prefix == scope && f.has(name) && !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
		}
		if scope == "inputs" && f.scope("witnesses") && !slices.Contains(keys, "item_count") {
			keys = append(keys, "item_count")
		}
		result[scope] = keys
	}
	return result
}

func (s *bitcoinFieldSet) columnRow(scope string, index uint32) bitcoinRow {
	return s.columnRowFor(scope, index, s.meta.Fields.columnKeys()[scope])
}

func (s *bitcoinFieldSet) columnRowFor(scope string, index uint32, keys []string) bitcoinRow {
	r := s.secondaryBitcoinRow(scope, index)
	out := r.locate()
	for _, key := range keys {
		if _, ok := out[key]; !ok {
			out[key] = r.value(key)
		}
	}
	return out
}

// The content-addressed segment hash authenticates these bytes. This
// additional receipt binds them to one precise network, range, field mask
// and selected header sequence without repeating any headers.
func (s *bitcoinFieldSet) columnReceipt() []byte {
	h := sha256.New()
	_ = binary.Write(h, binary.LittleEndian, s.meta)
	for i := range s.headers {
		h.Write(s.headers[i].Header[:])
	}
	return h.Sum([]byte(columnMagic))
}

func (s *bitcoinFieldSet) encodeColumns() ([]byte, error) {
	return s.writeColumns(nil)
}

func (s *bitcoinFieldSet) writeColumns(parts *columnParts) ([]byte, error) {
	f := s.meta.Fields
	if !bitcoinFieldBounds(s.meta.From, s.meta.To) || int64(len(s.headers)) != s.meta.To-s.meta.From+1 || !f.columnar() {
		return nil, errTableSegmentDamage
	}
	if f.has("block") || f.has("expanded") {
		return s.encodeFullColumns()
	}
	b := s.columnReceipt()
	if s.pruned != nil {
		if parts != nil || !nativeOutputColumns(f) || !s.validHoles() {
			return nil, errTableSegmentDamage
		}
		copy(b, sparseMagic)
	}
	pos := len(b)
	lane := func(i int) {
		if parts != nil && len(b) > pos {
			parts[i] = b[pos:len(b):len(b)]
		}
		pos = len(b)
	}
	u32 := func(n uint32) { b = binary.LittleEndian.AppendUint32(b, n) }
	count := func(n uint32) { b = binary.AppendUvarint(b, uint64(n)) }
	blob := func(r bitcoinScriptRecord) { count(r.Size); b = append(b, s.scriptBytes(r)...) }
	for _, h := range s.headers {
		if h.TxCount == 0 || h.TxCount > 100000 {
			return nil, errTableSegmentDamage
		}
		u32(h.TxCount)
	}
	lane(0)
	if !f.scope("transactions") {
		return b, nil
	}
	// Original positions are implicit in scope order. Save a shared
	// cardinality just once even if it is itself a requested field.
	if f.scope("inputs") || f.has("transactions.input_count") {
		for _, t := range s.transactions {
			count(t.InputCount)
		}
	}
	lane(1)
	if f.scope("outputs") || f.has("transactions.output_count") {
		for _, t := range s.transactions {
			count(t.OutputCount)
		}
	}
	lane(2)
	if f.scope("witnesses") || f.has("inputs.item_count") || f.has("witnesses.item_count") {
		for _, in := range s.inputs {
			count(in.Items)
		}
	}
	lane(3)
	if f.has("transactions.version") {
		for _, t := range s.transactions {
			u32(uint32(t.Version))
		}
	}
	lane(4)
	if f.has("transactions.marker") || f.has("transactions.flag") {
		for i, t := range s.transactions {
			if i%8 == 0 {
				b = append(b, 0)
			}
			if t.Stripped < t.Length {
				b[len(b)-1] |= 1 << (i % 8)
			}
		}
	}
	lane(5)
	if f.has("transactions.locktime") {
		for _, t := range s.transactions {
			u32(t.Locktime)
		}
	}
	lane(6)
	if f.has("transactions.txid") {
		for _, t := range s.transactions {
			b = append(b, t.TxID[:]...)
		}
	}
	lane(7)
	if f.has("transactions.offset") {
		for _, t := range s.transactions {
			u32(t.Offset)
		}
	}
	lane(8)
	if f.has("inputs.prev_txid") {
		for _, in := range s.inputs {
			b = append(b, in.Prev[:]...)
		}
	}
	lane(9)
	if f.has("inputs.prev_vout") {
		for _, in := range s.inputs {
			u32(in.Vout)
		}
	}
	lane(10)
	if f.has("inputs.sequence") {
		for _, in := range s.inputs {
			u32(in.Sequence)
		}
	}
	lane(11)
	if f.has("inputs.script_sig") || f.scope("operations") {
		for _, in := range s.inputs {
			blob(in.Script)
		}
	}
	lane(12)
	if s.pruned != nil {
		b = appendHoles(b, s.pruned)
	}
	if f.has("outputs.value_sats") {
		for j, v := range s.amounts {
			if s.prunedAt(j) {
				continue
			}
			b = binary.LittleEndian.AppendUint64(b, v)
		}
	}
	lane(13)
	if f.has("outputs.script_pubkey") || f.scope("operations") {
		for j, o := range s.outputs {
			if s.prunedAt(j) {
				continue
			}
			blob(o.Script)
		}
	}
	lane(14)
	if f.has("witnesses.data") || f.scope("operations") {
		for _, w := range s.witnesses {
			if f.scope("operations") {
				b = append(b, w.Candidate)
			}
			blob(w.Item)
		}
	}
	lane(15)
	if len(b) > bitcoinFieldMaxBytes {
		return nil, errBitcoinFieldSize
	}
	return b, nil
}

// Bounded, canonical reads. Validate all cardinalities before allocating
// child arrays, including when a corrupt length would be legal in uint32.
type columnReader struct {
	b   []byte
	bad bool
}

func (c *columnReader) take(n int) []byte {
	if c.bad || n < 0 || n > len(c.b) {
		c.bad = true
		return nil
	}
	p := c.b[:n:n]
	c.b = c.b[n:]
	return p
}
func (c *columnReader) u32() uint32 {
	if p := c.take(4); p != nil {
		return binary.LittleEndian.Uint32(p)
	}
	return 0
}
func (c *columnReader) count() uint32 {
	v, n := binary.Uvarint(c.b)
	if c.bad || n <= 0 || v > rawSegmentBlockBytes || n > 1 && c.b[n-1] == 0 {
		c.bad = true
		return 0
	}
	c.b = c.b[n:]
	return uint32(v)
}

func (p tableStorePin) openColumnsLocked(ctx context.Context, file io.ReaderAt, r tableSegmentRef, f bitcoinFields, n int) (*bitcoinFieldSet, error) {
	if !bitcoinFieldBounds(r.From, r.To) || p.app == nil || r.Bytes < int64(columnReceiptSize) || r.Bytes > bitcoinFieldMaxBytes {
		return nil, errTableSegmentDamage
	}
	raw, err := p.readColumnChunk(file, r, n)
	if err != nil {
		return nil, err
	}
	headers, err := p.app.tableHeaderBatchLocked(r.From, r.To)
	if err != nil {
		return nil, err
	}
	return p.decodeColumnImage(ctx, r, f, n, raw, headers)
}

// Both normal reads and a recovery read must authenticate the whole original
// column receipt and shape before exposing even one row.
func (p tableStorePin) decodeColumnImage(ctx context.Context, r tableSegmentRef, f bitcoinFields, n int, raw, headers []byte) (*bitcoinFieldSet, error) {
	if len(raw) < columnReceiptSize || int64(len(headers)) != (r.To-r.From+1)*80 {
		return nil, errTableSegmentDamage
	}
	s := &bitcoinFieldSet{meta: newBitcoinFieldMeta(r.From, r.To, f)}
	for len(headers) >= 80 {
		s.headers = append(s.headers, bitcoinHeaderRecord{Header: [80]byte(headers[:80])})
		headers = headers[80:]
	}
	receipt := s.columnReceipt()
	if string(raw[:len(columnMagic)]) == sparseMagic {
		if r.Shape != "" || p.book == nil || !nativeOutputColumns(f) || p.book.History == nil || p.book.History.Removed == 0 {
			return nil, errTableSegmentDamage
		}
		copy(receipt, sparseMagic)
		s.pruned = []byte{}
	}
	if r.Shape != "" {
		receipt = shapeReceipt(receipt, r.Shape)
	}
	if !bytes.Equal(receipt, raw[:columnReceiptSize]) {
		return nil, errTableReceiptChain
	}
	rawWithReceipt := raw
	raw = raw[columnReceiptSize:]
	if f.has("block") || f.has("expanded") {
		return p.openFullColumns(ctx, s, raw)
	}
	if err := s.decodeColumns(ctx, raw); err != nil {
		return nil, err
	}
	if r.Shape != "" {
		split, e := s.shapePrefix(rawWithReceipt)
		if e != nil || split != int(r.Bytes)-n {
			return nil, errTableSegmentDamage
		}
	}
	return s, nil
}

func (s *bitcoinFieldSet) decodeColumns(ctx context.Context, data []byte) error {
	c := columnReader{b: data}
	f := s.meta.Fields
	var nt, ni, no, nw uint32
	for i := range s.headers {
		h := &s.headers[i]
		h.TxCount = c.u32()
		if h.TxCount == 0 || h.TxCount > 100000 {
			return errTableSegmentDamage
		}
		if f.scope("transactions") {
			h.Start[0] = nt
			nt += h.TxCount
		}
	}
	if nt > bitcoinFieldMaxBytes/80 || c.bad {
		return errTableSegmentDamage
	}
	s.transactions = make([]bitcoinTxRecord, nt)
	for i, h := range s.headers {
		if err := ctx.Err(); err != nil {
			return err
		}
		if nt == 0 {
			continue
		}
		for j := range h.TxCount {
			t := &s.transactions[h.Start[0]+j]
			t.Index = j
			t.Block = uint32(i)
		}
	}
	if f.scope("inputs") || f.has("transactions.input_count") {
		for j := range s.transactions {
			t := &s.transactions[j]
			t.InputStart = ni
			t.InputCount = c.count()
			if t.InputCount == 0 || t.InputCount > 100000 {
				return errTableSegmentDamage
			}
			if f.scope("inputs") {
				ni += t.InputCount
				if ni > bitcoinFieldMaxBytes/72 {
					return errTableSegmentDamage
				}
			}
		}
	}
	if f.scope("outputs") || f.has("transactions.output_count") {
		for j := range s.transactions {
			t := &s.transactions[j]
			t.OutputStart = no
			t.OutputCount = c.count()
			if t.OutputCount == 0 || t.OutputCount > rawSegmentBlockBytes/9 {
				return errTableSegmentDamage
			}
			if f.scope("outputs") {
				no += t.OutputCount
				if no > bitcoinFieldMaxBytes/29 {
					return errTableSegmentDamage
				}
			}
		}
	}
	if c.bad || uint64(nt)*80+uint64(ni)*72+uint64(no)*29 > bitcoinFieldMaxBytes {
		return errTableSegmentDamage
	}
	s.inputs = make([]bitcoinInputRecord, ni)
	s.outputs = make([]bitcoinOutputRecord, no)
	items := f.scope("witnesses") || f.has("inputs.item_count") || f.has("witnesses.item_count")
	for j, t := range s.transactions {
		if t.Index == 0 {
			s.headers[t.Block].Start = [5]uint32{uint32(j), t.InputStart, t.OutputStart, nw, 0}
		}
		if ni > 0 {
			for k := range t.InputCount {
				in := &s.inputs[t.InputStart+k]
				in.Index = k
				in.Tx = uint32(j)
				if items {
					in.Items = c.count()
				}
				if f.scope("witnesses") {
					nw += in.Items
					if nw > bitcoinFieldMaxBytes/25 {
						return errTableSegmentDamage
					}
				}
			}
		}
		if no > 0 {
			for k := range t.OutputCount {
				o := &s.outputs[t.OutputStart+k]
				o.Index = k
				o.Tx = uint32(j)
			}
		}
	}
	if c.bad || s.size()+int(nw)*25 > bitcoinFieldMaxBytes {
		return errTableSegmentDamage
	}
	s.witnesses = make([]bitcoinWitnessRecord, nw)
	if f.has("transactions.version") {
		for j := range s.transactions {
			s.transactions[j].Version = int32(c.u32())
		}
	}
	if f.has("transactions.marker") || f.has("transactions.flag") {
		bits := c.take((int(nt) + 7) / 8)
		if c.bad || nt%8 != 0 && bits[len(bits)-1]>>(nt%8) != 0 {
			return errTableSegmentDamage
		}
		for j := range s.transactions {
			if bits[j/8]&(1<<(j%8)) != 0 {
				s.transactions[j].Length = 1
			}
		}
	}
	if f.has("transactions.locktime") {
		for j := range s.transactions {
			s.transactions[j].Locktime = c.u32()
		}
	}
	if f.has("transactions.txid") {
		for j := range s.transactions {
			copy(s.transactions[j].TxID[:], c.take(32))
		}
	}
	if f.has("transactions.offset") {
		var last uint32
		for j := range s.transactions {
			t := &s.transactions[j]
			t.Offset = c.u32()
			if t.Offset >= rawSegmentBlockBytes || t.Index == 0 && t.Offset != 80+bitcoinPrefixLength(s.headers[t.Block].TxCount) || t.Index > 0 && t.Offset <= last {
				return errTableSegmentDamage
			}
			last = t.Offset
		}
	}
	if f.has("inputs.prev_txid") {
		for j := range s.inputs {
			copy(s.inputs[j].Prev[:], c.take(32))
		}
	}
	if f.has("inputs.prev_vout") {
		for j := range s.inputs {
			s.inputs[j].Vout = c.u32()
		}
	}
	if f.has("inputs.sequence") {
		for j := range s.inputs {
			s.inputs[j].Sequence = c.u32()
		}
	}
	blob := func() bitcoinScriptRecord {
		n := c.count()
		v := bitcoinScriptRecord{Size: n, Blob: uint32(len(s.blobs))}
		s.blobs = append(s.blobs, c.take(int(n))...)
		return v
	}
	if f.has("inputs.script_sig") || f.scope("operations") {
		for j := range s.inputs {
			s.inputs[j].Script = blob()
		}
	}
	if s.pruned != nil && !s.readHoles(&c) {
		return errTableSegmentDamage
	}
	if f.has("outputs.value_sats") {
		s.amounts = make([]uint64, no)
		for j := range s.amounts {
			if s.prunedAt(j) {
				continue
			}
			if b := c.take(8); b != nil {
				s.amounts[j] = binary.LittleEndian.Uint64(b)
			}
		}
	}
	if f.has("outputs.script_pubkey") || f.scope("operations") {
		for j := range s.outputs {
			if s.prunedAt(j) {
				continue
			}
			s.outputs[j].Script = blob()
		}
	}
	if nw > 0 {
		var at uint32
		for j, in := range s.inputs {
			for k := range in.Items {
				w := &s.witnesses[at]
				at++
				w.Input = uint32(j)
				w.Index = k
				if f.scope("operations") {
					v := c.take(1)
					if c.bad || v[0] > 1 {
						return errTableSegmentDamage
					}
					w.Candidate = v[0]
				}
				if f.has("witnesses.data") || f.scope("operations") {
					w.Item = blob()
				}
			}
		}
	}
	if c.bad || len(c.b) != 0 || s.size() > bitcoinFieldMaxBytes {
		return errTableSegmentDamage
	}
	if f.scope("operations") {
		return s.restoreColumnOperations(ctx)
	}
	return ctx.Err()
}

func (s *bitcoinFieldSet) restoreColumnOperations(ctx context.Context) error {
	tokens := func(r bitcoinScriptRecord, source, index uint32) error {
		data := s.scriptBytes(r)
		for pos, k := 0, uint32(0); pos < len(data); k++ {
			if k%4096 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
				if s.size() > bitcoinFieldMaxBytes {
					return errBitcoinFieldSize
				}
			}
			s.operations = append(s.operations, index<<2|source, k, uint32(pos))
			v := recipeStreamScriptHeader(data, pos)
			if !v.valid {
				break
			}
			pos = v.end
		}
		return nil
	}
	var item uint32
	for _, t := range s.transactions {
		if t.Index == 0 {
			s.headers[t.Block].Start[4] = uint32(len(s.operations) / 3)
		}
		for k := range t.InputCount {
			i := t.InputStart + k
			if err := tokens(s.inputs[i].Script, bitcoinOpInput, i); err != nil {
				return err
			}
		}
		for k := range t.OutputCount {
			i := t.OutputStart + k
			if err := tokens(s.outputs[i].Script, bitcoinOpOutput, i); err != nil {
				return err
			}
		}
		for item < uint32(len(s.witnesses)) && s.witnesses[item].Input < t.InputStart+t.InputCount {
			if err := tokens(s.witnesses[item].Item, bitcoinOpWitness, item); err != nil {
				return err
			}
			item++
		}
	}
	return nil
}

func columnMask(id string) bitcoinFields {
	i := slices.Index(bitcoinColumnNames, id)
	if i < 0 || id == "expanded" {
		return 0
	}
	return 1 | 1<<(i+columnBase)
}

func (f bitcoinFields) validateColumns() error {
	if f.columnar() && (f&((1<<columnBase)-1)&^3 != 0 || f.has("expanded") && (f.has("block") || f == 1|1<<30)) {
		return fmt.Errorf("choose individual columns or a complete source group")
	}
	return nil
}
