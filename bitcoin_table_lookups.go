package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"sort"
	"strconv"
)

type bitcoinSpan struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}
type bitcoinRow = map[string]any
type bitcoinFieldResult struct {
	FieldCoverage map[string][]bitcoinSpan `json:"field_coverage"`
	State         string                   `json:"state"`
	Network       string                   `json:"network"`
	Message       string                   `json:"message"`
	Revision      string                   `json:"revision"`
	Bytes         int                      `json:"bytes"`
	From          int64                    `json:"from"`
	To            int64                    `json:"to"`
	Fields        []string                 `json:"fields"`
	Counts        map[string]int           `json:"counts"`
	Coverage      []bitcoinSpan            `json:"coverage"`
	Gaps          []bitcoinSpan            `json:"gaps"`
	Rows          []bitcoinRow             `json:"rows"`
	Total         int                      `json:"total"`
	Next          int                      `json:"next_offset,omitempty"`
	Spends        []bitcoinRow             `json:"spends"`
	Input         bitcoinRow               `json:"input,omitempty"`
	SpendStatus   string                   `json:"spend_status,omitempty"`
	AsOf          *int64                   `json:"as_of,omitempty"`
}

func emptyBitcoinResult() bitcoinFieldResult {
	return bitcoinFieldResult{FieldCoverage: map[string][]bitcoinSpan{}, State: "empty", Network: "mainnet", Message: "No Bitcoin fields saved yet.", To: -1, Fields: []string{}, Counts: map[string]int{},
		Coverage: []bitcoinSpan{}, Gaps: []bitcoinSpan{}, Rows: []bitcoinRow{}, Spends: []bitcoinRow{}}
}
func addBitcoinHeight(spans *[]bitcoinSpan, h int64) {
	n := len(*spans)
	if n > 0 && (*spans)[n-1].To == h-1 {
		(*spans)[n-1].To = h
		return
	}
	*spans = append(*spans, bitcoinSpan{h, h})
}
func (s *bitcoinFieldSet) window(i int, scope string) (uint32, uint32) {
	if !s.available(i).scope(scope) {
		return 0, 0
	}
	var kind int
	switch scope {
	case "header", "block":
		return uint32(i), 1
	case "transactions":
		kind = 0
	case "inputs", "script_sig":
		kind = 1
	case "outputs", "script_pubkey", "value_sats":
		kind = 2
	case "witnesses":
		kind = 3
	case "operations":
		kind = 4
	default:
		return 0, 0
	}
	start := s.headers[i].Start[kind]
	end := s.cursor()[kind]
	if i+1 < len(s.headers) {
		end = s.headers[i+1].Start[kind]
	}
	return start, end - start
}

func (s *bitcoinFieldSet) summary(out *bitcoinFieldResult) {
	out.State = "ready"
	out.Message = "Verified against the selected local headers."
	requested := s.selected()
	out.From, out.To, out.Fields = s.meta.From, s.meta.To, requested.names()
	for _, scope := range bitcoinFieldNames {
		out.Counts[scope] = 0
	}
	for _, field := range out.Fields {
		out.FieldCoverage[field] = []bitcoinSpan{}
	}
	for height := s.meta.From; height <= s.meta.To; height++ {
		part, i := s.at(height)
		available := part.available(i)
		for _, field := range out.Fields {
			if !available.has(field) {
				continue
			}
			ranges := out.FieldCoverage[field]
			addBitcoinHeight(&ranges, height)
			out.FieldCoverage[field] = ranges
			_, size := part.window(i, field)
			out.Counts[field] += int(size)
		}
		if available == requested {
			addBitcoinHeight(&out.Coverage, height)
		} else {
			addBitcoinHeight(&out.Gaps, height)
		}
	}
	if len(out.Gaps) > 0 {
		out.State = "partial"
		out.Message = "All headers verified. Some heights lack one or more selected fields."
	}
}

func (s *bitcoinFieldSet) headerRow(i uint32, includeBody bool) bitcoinRow {
	h := &s.headers[i]
	raw := h.Header[:]
	digest := hash256(raw)
	u32 := binary.LittleEndian.Uint32
	r := bitcoinRow{"height": s.meta.From + int64(i), "block_hash": reverseHex(digest[:]), "header_hex": hex.EncodeToString(raw),
		"version": int32(u32(raw)), "previous_hash": reverseHex(raw[4:36]), "merkle_root": reverseHex(raw[36:68]),
		"timestamp": u32(raw[68:72]), "bits": u32(raw[72:76]), "nonce": u32(raw[76:80])}
	if s.meta.Fields.columnar() {
		r["transaction_count"] = h.TxCount
	} else if h.Length > 0 {
		r["length"], r["transaction_count"] = h.Length, h.TxCount
	}
	if includeBody {
		r["block_hex"] = hex.EncodeToString(s.blobs[h.BodyStart : h.BodyStart+h.Length])
	}
	return r
}

func (s *bitcoinFieldSet) txIdentity(i uint32) bitcoinRow {
	tx := &s.transactions[i]
	digest := hash256(s.headers[tx.Block].Header[:])
	r := bitcoinRow{"height": s.meta.From + int64(tx.Block), "block_hash": reverseHex(digest[:]), "tx_index": tx.Index}
	if !s.meta.Fields.columnar() || s.meta.Fields.has("transactions.txid") {
		r["txid"] = reverseHex(tx.TxID[:])
	}
	return r
}
func (s *bitcoinFieldSet) txRow(i uint32) bitcoinRow {
	tx := &s.transactions[i]
	r := s.txIdentity(i)
	r["version"], r["locktime"], r["coinbase"], r["has_witness"] = tx.Version, tx.Locktime, tx.Index == 0, tx.Stripped < tx.Length
	r["input_count"], r["output_count"] = tx.InputCount, tx.OutputCount
	r["offset"], r["length"], r["stripped_size"] = tx.Offset, tx.Length, tx.Stripped
	return r
}
func (s *bitcoinFieldSet) scriptBytes(v bitcoinScriptRecord) []byte {
	return s.blobs[v.Blob : v.Blob+v.Size]
}
func (s *bitcoinFieldSet) inputRow(i uint32) bitcoinRow {
	in := &s.inputs[i]
	r := s.txIdentity(in.Tx)
	r["input_index"], r["prev_txid"], r["prev_vout"] = in.Index, reverseHex(in.Prev[:]), in.Vout
	r["offset"], r["length"], r["sequence"], r["coinbase"] = in.Offset, in.Length, in.Sequence, s.transactions[in.Tx].Index == 0
	r["script_offset"], r["script_length"], r["item_count"] = in.Script.Offset, in.Script.Size, in.Items
	if s.meta.Fields.has("script_sig") {
		r["script_sig"] = hex.EncodeToString(s.scriptBytes(in.Script))
	}
	return r
}
func (s *bitcoinFieldSet) outputRow(i uint32) bitcoinRow {
	o := &s.outputs[i]
	r := s.txIdentity(o.Tx)
	r["output_index"], r["offset"], r["length"] = o.Index, o.Offset, o.Length
	if s.prunedAt(int(i)) {
		r["pruned"] = true
		return r
	}
	r["script_offset"], r["script_length"], r["spendable"] = o.Script.Offset, o.Script.Size, o.Eligible == 1
	if s.meta.Fields.has("value_sats") {
		r["value_sats"] = s.amounts[i]
	}
	if s.meta.Fields.has("script_pubkey") {
		r["script_pubkey"] = hex.EncodeToString(s.scriptBytes(o.Script))
	}
	return r
}
func (s *bitcoinFieldSet) witnessRow(i uint32) bitcoinRow {
	w := &s.witnesses[i]
	in := &s.inputs[w.Input]
	r := s.txIdentity(in.Tx)
	r["input_index"], r["item_index"], r["item_count"] = in.Index, w.Index, in.Items
	r["offset"], r["length"] = w.Offset, w.Item.Offset-w.Offset+w.Item.Size
	r["data_offset"], r["data_length"], r["data"] = w.Item.Offset, w.Item.Size, hex.EncodeToString(s.scriptBytes(w.Item))
	r["script_candidate"] = w.Candidate == 1
	return r
}
func (s *bitcoinFieldSet) operationRow(i uint32) bitcoinRow {
	op := s.operations[3*i : 3*i+3]
	parent := op[0] >> 2
	var field bitcoinScriptRecord
	var r bitcoinRow
	switch op[0] & 3 {
	case bitcoinOpInput:
		in := &s.inputs[parent]
		r = s.txIdentity(in.Tx)
		field, r["input_index"] = in.Script, in.Index
	case bitcoinOpOutput:
		out := &s.outputs[parent]
		r = s.txIdentity(out.Tx)
		field, r["output_index"] = out.Script, out.Index
	case bitcoinOpWitness:
		w := &s.witnesses[parent]
		in := &s.inputs[w.Input]
		r = s.txIdentity(in.Tx)
		field, r["input_index"], r["item_index"] = w.Item, in.Index, w.Index
	}
	sheet := tableSheet{script: s.scriptBytes(field), scriptStart: int(field.Offset), tokenStarts: op[2:3]}
	for name, col := range tableSheetColumns["script"] {
		r[name] = col.read(&sheet, 0)
	}
	r["token_index"] = op[1]
	return r
}

type bitcoinFieldQuery struct {
	revision, scope   string
	offset, limit     int
	height, tx, input int64
	txid              [32]byte
	lookup            bool
	vout              int64
	span              *bitcoinSpan
}

func parseBitcoinFieldQuery(query string) (bitcoinFieldQuery, error) {
	return parseBitcoinFieldPage(query, 500)
}

func parseBitcoinFieldPage(query string, pageLimit int) (bitcoinFieldQuery, error) {
	q := bitcoinFieldQuery{height: -1, tx: -1, input: -1, vout: -1, limit: 30}
	if query == "" {
		return q, nil
	}
	params, err := url.ParseQuery(query)
	if err != nil {
		return q, fmt.Errorf("invalid Bitcoin field query")
	}
	bad := fmt.Errorf("use a saved revision and one scope, TXID, outpoint, or input position")
	for k, v := range params {
		if len(v) != 1 || v[0] == "" {
			return q, bad
		}
		switch k {
		case "revision":
			q.revision = v[0]
			if !recipeStoreHashValid(q.revision) {
				return q, fmt.Errorf("invalid Bitcoin fields revision")
			}
		case "scope":
			q.scope = v[0]
		case "txid":
			q.txid, err = displayHashRaw(v[0])
			if err != nil || !validHash(v[0]) {
				return q, fmt.Errorf("expected a 64-digit TXID")
			}
			q.lookup = true
		case "from", "to", "height", "tx_index", "input_index", "vout", "offset", "limit":
			n, e := strconv.ParseUint(v[0], 10, 32)
			if e != nil {
				return q, fmt.Errorf("invalid %s", k)
			}
			switch k {
			case "from", "to":
				if q.span == nil {
					q.span = new(bitcoinSpan)
				}
				if k == "from" {
					q.span.From = int64(n)
				} else {
					q.span.To = int64(n)
				}
			case "height":
				q.height = int64(n)
			case "tx_index":
				q.tx = int64(n)
			case "input_index":
				q.input = int64(n)
			case "vout":
				q.vout = int64(n)
			case "offset":
				q.offset = int(n)
			case "limit":
				q.limit = int(n)
			}
		default:
			return q, fmt.Errorf("unknown Bitcoin field parameter %q", k)
		}
	}
	if q.revision == "" {
		return q, fmt.Errorf("check the saved revision before reading Bitcoin fields")
	}
	if q.span != nil && (!params.Has("from") || !params.Has("to") || q.span.To < q.span.From || q.height >= 0 || q.scope == "") {
		return q, fmt.Errorf("use both from and to with one scope and no height or lookup")
	}
	switch {
	case q.scope != "":
		if q.lookup || q.vout >= 0 || q.tx >= 0 || q.input >= 0 || q.limit < 1 || q.limit > pageLimit || q.offset < 0 {
			return q, bad
		}
		switch q.scope {
		case "header", "block", "transactions", "inputs", "outputs", "witnesses", "operations":
		default:
			return q, bad
		}
	case params.Has("limit") || params.Has("offset"):
		return q, bad
	case q.lookup:
		if q.height >= 0 || q.input >= 0 || q.tx >= 0 {
			return q, bad
		}
	case q.height >= 0 && q.input >= 0 && q.tx >= 0 && q.vout < 0:
	case len(params) == 1:
	default:
		return q, bad
	}
	return q, nil
}

func (s *bitcoinFieldSet) query(q bitcoinFieldQuery, out *bitcoinFieldResult) error {
	if q.span != nil && (q.span.From < s.meta.From || q.span.To > s.meta.To) {
		return fmt.Errorf("block interval outside this saved range")
	}
	if q.height >= 0 && (q.height < s.meta.From || q.height > s.meta.To) {
		return fmt.Errorf("height outside this saved range")
	}
	switch {
	case q.scope != "":
		if !s.selected().scope(q.scope) {
			return fmt.Errorf("%s was not saved in this range", q.scope)
		}
		s.page(q, out)
	case q.lookup:
		if !s.selected().has("transactions") {
			return fmt.Errorf("the transactions field is required for a TXID lookup")
		}
		if q.vout < 0 {
			for _, hit := range s.hits(q.txid, nil) {
				out.Rows = append(out.Rows, hit.set.txRow(hit.row))
			}
			out.Total = len(out.Rows)
		} else {
			if !s.selected().has("outputs") && !s.selected().has("inputs") {
				return fmt.Errorf("include outputs or inputs to look up an outpoint")
			}
			s.outpoint(q.txid, uint32(q.vout), out)
		}
	case q.input >= 0:
		if !s.selected().has("inputs") {
			return fmt.Errorf("the inputs field was not saved")
		}
		part, slot := s.at(q.height)
		h := part.headers[slot]
		if !part.available(slot).has("inputs") {
			out.SpendStatus = "unknown"
			out.Message = "Input references are missing at this height."
			return nil
		}
		if q.tx >= int64(h.TxCount) {
			return fmt.Errorf("transaction outside the saved block")
		}
		tx := part.transactions[h.Start[0]+uint32(q.tx)]
		if q.input >= int64(tx.InputCount) {
			return fmt.Errorf("input outside the saved transaction")
		}
		idx := tx.InputStart + uint32(q.input)
		out.Input = part.inputRow(idx)
		if tx.Index == 0 {
			out.SpendStatus = "unknown"
			out.Message = "A coinbase input does not reference an earlier output."
			return nil
		}
		in := part.inputs[idx]
		s.outpoint(in.Prev, in.Vout, out)
	}
	return nil
}

// A height filter changes the paging window only. All persisted identifiers
// and byte locations continue to refer to the containing Bitcoin block.
func (s *bitcoinFieldSet) page(q bitcoinFieldQuery, out *bitcoinFieldResult) {
	// A page can straddle many backfilled segments. Skip complete heights via
	// the stored scope offsets, without projecting rows from preceding pages.
	from, to := s.meta.From, s.meta.To
	out.Total = out.Counts[q.scope]
	if q.span != nil {
		from, to = q.span.From, q.span.To
		out.Total = 0
		for height := from; height <= to; height++ {
			p, slot := s.at(height)
			_, n := p.window(slot, q.scope)
			out.Total += int(n)
		}
	} else if q.height >= 0 {
		from, to = q.height, q.height
		p, i := s.at(q.height)
		_, n := p.window(i, q.scope)
		out.Total = int(n)
	}
	var projection bitcoinFields
	var keys []string
	skip := q.offset
	budget := 8 << 20
	for h := from; h <= to && len(out.Rows) < q.limit && budget > 0; h++ {
		p, i := s.at(h)
		start, n := p.window(i, q.scope)
		if skip >= int(n) {
			skip -= int(n)
			continue
		}
		for j := uint32(skip); j < n && len(out.Rows) < q.limit && budget > 0; j++ {
			index := start + j
			var r bitcoinRow
			if p.meta.Fields.columnar() && q.scope != "header" && q.scope != "block" {
				if p.meta.Fields != projection {
					projection = p.meta.Fields
					keys = projection.columnKeys()[q.scope]
				}
				r = p.columnRowFor(q.scope, index, keys)
			} else {
				switch q.scope {
				case "header", "block":
					r = p.headerRow(index, q.scope == "block")
				case "transactions":
					r = p.txRow(index)
				case "inputs":
					r = p.inputRow(index)
				case "outputs":
					r = p.outputRow(index)
				case "witnesses":
					r = p.witnessRow(index)
				case "operations":
					r = p.operationRow(index)
				}
			}
			for _, v := range r {
				if str, ok := v.(string); ok {
					budget -= len(str)
				}
			}
			out.Rows = append(out.Rows, r)
		}
		skip = 0
	}
	if next := q.offset + len(out.Rows); next < out.Total {
		out.Next = next
	}
}
func (s *bitcoinFieldSet) matchingTransactions(id [32]byte) []uint32 {
	start := sort.Search(len(s.txOrder), func(i int) bool { return bytes.Compare(s.transactions[s.txOrder[i]].TxID[:], id[:]) >= 0 })
	end := start
	for end < len(s.txOrder) && s.transactions[s.txOrder[end]].TxID == id {
		end++
	}
	return s.txOrder[start:end]
}
func (s *bitcoinFieldSet) matchingInputs(id [32]byte, vout uint32) []uint32 {
	start := sort.Search(len(s.inputOrder), func(i int) bool {
		in := &s.inputs[s.inputOrder[i]]
		if in.Prev != id {
			return bytes.Compare(in.Prev[:], id[:]) >= 0
		}
		return in.Vout >= vout
	})
	end := start
	for end < len(s.inputOrder) {
		in := &s.inputs[s.inputOrder[end]]
		if in.Prev != id || in.Vout != vout {
			break
		}
		end++
	}
	return s.inputOrder[start:end]
}

// Even a sparse Table has the chain's headers. The funding row and the
// later input alone cannot identify the spent coinbase when the intervening
// replacement was omitted. Keep both observations available for inspection.
func (s *bitcoinFieldSet) displacedCoinbase(fundedAt, spentAt int64, createTx uint32) bool {
	if createTx != 0 {
		return false
	}
	height, ok := bip30ReplacementHeight(fundedAt)
	if !ok || height > spentAt {
		return false
	}
	part, slot := s.at(height)
	hash := hash256(part.headers[slot].Header[:])
	return bitcoinBIP30Repeat(height, reverseHex(hash[:]))
}

func (s *bitcoinFieldSet) outpoint(id [32]byte, vout uint32, out *bitcoinFieldResult) {
	out.AsOf = &s.meta.To
	out.SpendStatus = "unknown"
	var fundedAt, spentAt int64
	var createTx, spendTx uint32
	var eligible bool
	// The transaction directory can include an occurrence whose outputs
	// have not yet been backfilled. Its absence from the displayed rows
	// cannot prove that another occurrence owns this outpoint.
	creations := s.hits(id, nil)
	for _, hit := range creations {
		p := hit.set
		t := p.transactions[hit.row]
		if !p.meta.Fields.has("outputs") || vout >= t.OutputCount {
			continue
		}
		idx := t.OutputStart + vout
		fundedAt, createTx, eligible = hit.height, t.Index, p.outputs[idx].Eligible == 1
		out.Rows = append(out.Rows, p.outputRow(idx))
	}
	out.Total = len(out.Rows)
	for _, hit := range s.hits(id, &vout) {
		p := hit.set
		spentAt, spendTx = hit.height, p.transactions[p.inputs[hit.row].Tx].Index
		out.Spends = append(out.Spends, p.inputRow(hit.row))
	}
	switch {
	case len(creations) > 1 || len(out.Spends) > 1 || len(out.Rows) == 1 && len(out.Spends) == 1 && (spentAt < fundedAt || spentAt == fundedAt && spendTx <= createTx):
		out.SpendStatus = "ambiguous"
		out.Message = "Multiple or conflicting saved positions. Inspect the individual occurrences."
	case len(out.Rows) == 1 && len(out.Spends) == 1 && s.displacedCoinbase(fundedAt, spentAt, createTx):
		out.SpendStatus = "ambiguous"
		out.Message = "A later coinbase repeated this transaction ID before the spend. The replacement output is missing from this index."
	case len(out.Spends) == 1:
		out.SpendStatus = "spent"
		if len(out.Rows) == 0 {
			out.Message = "The spend is recorded. The funding output is not in this index."
		}
	case len(out.Rows) == 0:
		out.Message = "The funding output is not in this index."
	case !s.selected().has("inputs"):
		out.Message = "Input references were not saved."
	case !eligible:
		out.Message = "This output is excluded from the spendable set."
	default:
		for h := fundedAt; h <= s.meta.To; h++ {
			p, i := s.at(h)
			if !p.available(i).has("inputs") {
				out.Message = "Missing spending history after the funding transaction."
				return
			}
		}
		out.SpendStatus = "unspent"
	}
}
