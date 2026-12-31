package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sort"
)

// As for Find, hold the service slot and chain and index-folder read locks
// through the last part read. Resolving a source never advances or repairs it.
func (s *tableSegments) secondaryBitcoinLocked(ctx context.Context, pin tableStorePin, src secondarySource) (secondaryData, error) {
	var data secondaryData
	if err := ctx.Err(); err != nil {
		return data, err
	}
	if !recipeStoreHashValid(src.Revision) || pin.app == nil || pin.app != s.app {
		return data, fmt.Errorf("select a saved Bitcoin source and its current revision")
	}
	if err := pin.check(); err != nil {
		return data, err
	}
	switch src.Kind {
	case "bitcoin":
		return s.secondaryFixedBitcoinLocked(ctx, src)
	case "segments", "live":
		pin.live = src.Kind == "live"
	default:
		return data, fmt.Errorf("unknown saved Bitcoin source")
	}
	head, err := pin.readHead(src.ID)
	if err != nil {
		return data, err
	}
	if head.revision() != src.Revision {
		return data, fmt.Errorf("saved progress changed. Reopen this range")
	}
	status := s.status(pin, &head)
	if status.State != "ready" && !status.secondaryPrefix() {
		return data, fmt.Errorf("check the saved chunks before indexing. %s", status.Message)
	}
	if err = s.confirmSavedContent(ctx, pin, &head, s.segmentWatches, !s.requiresSegmentWatch(&head)); err != nil {
		return data, err
	}
	return s.secondarySegmentData(ctx, pin, &head, status)
}

func (s *tableSegments) secondarySegmentData(ctx context.Context, pin tableStorePin, head *tableSegmentHead, status tableSegmentStatus) (secondaryData, error) {
	if status.ID != head.id() || status.Revision != head.revision() || status.Checked != head.segments() ||
		status.VerifiedThrough != head.Through || status.State != "ready" && !status.secondaryPrefix() {
		return secondaryData{}, errTableSegmentDamage
	}
	data := secondaryData{From: head.Plan.From, To: head.Through, Scope: status.secondaryCoverage()}
	mask := head.Plan.Fields
	columns := secondaryBitcoinColumns(mask, mask.has("transactions") || mask.has("block"))
	data.Fields = columns
	// Share the checked head across closures. A large range needs just an
	// ordinal per opener. openChunk rechecks both the reference page and
	// the selected data file, even when a directory watch is warm.
	open := func(ctx context.Context, chunk int) (*bitcoinFieldSet, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		set, _, err := head.openChunk(ctx, pin, chunk)
		if err == nil {
			_, err = set.verifyLocked(ctx, s.app)
		}
		if err != nil {
			if ctx.Err() == nil {
				delete(s.checks, status.ID)
			}
			return nil, err
		}
		return set, nil
	}
	partFor := func(chunk int, ref tableSegmentRef) secondaryPart {
		return secondaryPart{Revision: ref.Hash, blocks: bitcoinSpan{ref.From, ref.To}, Open: func(ctx context.Context, table, field string) (secondaryRows, error) {
			if !slices.Contains(columns[table], field) {
				return secondaryRows{}, errSecondaryBitcoinField
			}
			set, err := open(ctx, chunk)
			if err != nil {
				return secondaryRows{}, err
			}
			return set.secondaryBitcoinRows(ctx, table, field)
		}, batch: func(ctx context.Context) (func(context.Context, string, string) (secondaryRows, error), error) {
			set, err := open(ctx, chunk)
			if err != nil {
				return nil, err
			}
			return set.secondaryBitcoinRows, nil
		}}
	}
	// Rolling windows are bounded and use a different release protocol.
	// Only append-only heads have stable full-page digests. The status
	// check above covers the complete prefix, including height/byte totals.
	if head.Window == nil && head.segments() > 2*tableSegmentPageSize {
		var cached tableChunkReader
		mark := s.checks[status.ID]
		if mark.revision != head.Checksum || mark.checked != head.segments() || len(mark.secondaryProofs) > len(head.Pages) {
			return secondaryData{}, errTableSegmentDamage
		}
		mark.secondaryProofs = extendSecondaryProofs(mark.secondaryProofs, head.Pages)
		s.checks[status.ID] = mark
		data.sequence = &secondarySequence{count: head.segments(), pages: head.Pages, proofs: mark.secondaryProofs, at: func(chunk int) (secondaryPart, error) {
			ref, err := cached.ref(head, pin, chunk)
			if err != nil {
				delete(s.checks, status.ID)
				return secondaryPart{}, err
			}
			return partFor(chunk, ref), nil
		}}
		return data, nil
	}
	data.Parts = make([]secondaryPart, 0, head.segments())
	// Bind each part to the immutable object digest. A Live append or
	// window slide preserves the digests of every retained chunk.
	next, size := data.From, int64(0)
	for page := 0; page <= len(head.Pages); page++ {
		if err := ctx.Err(); err != nil {
			return secondaryData{}, err
		}
		refs, err := head.refs(pin, page)
		if err != nil {
			delete(s.checks, status.ID)
			return secondaryData{}, err
		}
		for _, ref := range refs {
			if ref.From != next {
				delete(s.checks, status.ID)
				return secondaryData{}, errTableSegmentDamage
			}
			next, size = ref.To+1, size+ref.Bytes
			chunk := len(data.Parts)
			data.Parts = append(data.Parts, partFor(chunk, ref))
		}
	}
	if next != data.To+1 || size != head.Bytes {
		delete(s.checks, status.ID)
		return secondaryData{}, errTableSegmentDamage
	}
	return data, nil
}

func (s *tableSegments) secondaryFixedBitcoinLocked(ctx context.Context, src secondarySource) (secondaryData, error) {
	var data secondaryData
	if src.ID != "" {
		return data, fmt.Errorf("the fixed Bitcoin range has no identifier")
	}
	path, err := s.app.bitcoinFieldPath()
	if err != nil {
		return data, err
	}
	file, revision, size, err := openBitcoinFieldFile(path)
	if err != nil {
		return data, err
	}
	if file == nil {
		return data, fmt.Errorf("the saved Bitcoin range is missing")
	}
	defer file.Close()
	if revision != src.Revision {
		return data, fmt.Errorf("the saved Bitcoin range changed. Reopen it before indexing")
	}
	set, err := loadBitcoinFieldSnapshot(ctx, file, revision, size)
	if err != nil {
		return data, err
	}
	if _, err = set.verifyLocked(ctx, s.app); err != nil {
		return data, err
	}
	data.From, data.To = set.meta.From, set.meta.To
	columns, scope, spans := set.secondaryFixedCoverage()
	data.Fields, data.Scope, data.FieldCoverage = columns, scope, spans
	data.Parts = []secondaryPart{{Revision: revision, Open: func(ctx context.Context, table, field string) (secondaryRows, error) {
		if !slices.Contains(columns[table], field) {
			return secondaryRows{}, errSecondaryBitcoinField
		}
		return set.secondaryCoveredRows(ctx, table, field, spans[table+"."+field])
	}}}
	return data, nil
}

// These are the native saved row keys. The raw block is a source of
// metadata only. Never turn an unavailable count or amount into zero.
func secondaryBitcoinColumns(f bitcoinFields, body bool) map[string][]string {
	if f.columnar() {
		return f.columnKeys()
	}
	fields := map[string][]string{"header": {"height", "block_hash", "header_hex", "version", "previous_hash", "merkle_root", "timestamp", "bits", "nonce"}}
	if body {
		fields["header"] = append(fields["header"], "length", "transaction_count")
	}
	add := func(table string, keys ...string) {
		if f.has(table) {
			fields[table] = append([]string{"height", "block_hash", "tx_index", "txid"}, keys...)
		}
	}
	add("transactions", "version", "locktime", "coinbase", "has_witness", "marker", "flag", "input_count", "output_count", "offset", "length", "stripped_size", "weight")
	// Witness IDs require every transaction byte, including the stacks.
	// Bare transaction summaries store the base ID only.
	if f.has("transactions") && (f.has("block") || f.nativeCandidate() && f.has("witnesses")) {
		fields["transactions"] = append(fields["transactions"], "wtxid")
	}
	add("inputs", "input_index", "prev_txid", "prev_vout", "offset", "length", "sequence", "coinbase", "script_offset", "script_length", "item_count")
	add("outputs", "output_index", "offset", "length", "script_offset", "script_length", "spendable")
	add("witnesses", "input_index", "item_index", "item_count", "offset", "length", "data_offset", "data_length", "data", "script_candidate")
	if f.has("script_sig") {
		fields["inputs"] = append(fields["inputs"], "script_sig")
	}
	for _, key := range []string{"value_sats", "script_pubkey"} {
		if f.has(key) {
			fields["outputs"] = append(fields["outputs"], key)
		}
	}
	if f.has("operations") {
		add("operations")
		if f.has("script_sig") || f.has("witnesses") {
			fields["operations"] = append(fields["operations"], "input_index")
		}
		if f.has("script_pubkey") {
			fields["operations"] = append(fields["operations"], "output_index")
		}
		if f.has("witnesses") {
			fields["operations"] = append(fields["operations"], "item_index")
		}
		var keys []string
		for name := range tableSheetColumns["script"] {
			keys = append(keys, name)
		}
		slices.Sort(keys)
		fields["operations"] = append(fields["operations"], keys...)
	}
	return fields
}

var errSecondaryBitcoinField = errors.New("choose a Bitcoin field with saved rows in this range")

// Map the logical ordinal to the effective vectors. A normal chunk uses a
// single span. Backfills can split one fixed snapshot at most once per height.
func (s *bitcoinFieldSet) secondaryBitcoinRows(ctx context.Context, table, field string) (secondaryRows, error) {
	return s.secondaryCoveredRows(ctx, table, field, nil)
}

func (s *bitcoinFieldSet) secondaryCoveredRows(ctx context.Context, table, field string, coverage []bitcoinSpan) (secondaryRows, error) {
	if err := ctx.Err(); err != nil {
		return secondaryRows{}, err
	}
	type span struct {
		set                *bitcoinFieldSet
		from, until, start uint32
	}
	var spans []span
	var count uint32
	if coverage == nil {
		coverage = []bitcoinSpan{{From: s.meta.From, To: s.meta.To}}
	}
	for _, spanRange := range coverage {
		for h := spanRange.From; h <= spanRange.To; h++ {
			part, i := s.at(h)
			start, n := part.window(i, table)
			if n == 0 {
				continue
			}
			if k := len(spans); k > 0 && spans[k-1].set == part && spans[k-1].start+count-spans[k-1].from == start {
				spans[k-1].until += n
			} else {
				spans = append(spans, span{part, count, count + n, start})
			}
			count += n
		}
	}
	lookup := func(row uint32) (secondaryBitcoinRow, error) {
		if err := ctx.Err(); err != nil {
			return secondaryBitcoinRow{}, err
		}
		if row >= count {
			return secondaryBitcoinRow{}, fmt.Errorf("row outside the saved Bitcoin part")
		}
		p := spans[0]
		if row >= p.until {
			p = spans[sort.Search(len(spans), func(i int) bool { return row < spans[i].until })]
		}
		return p.set.secondaryBitcoinRow(table, p.start+(row-p.from)), nil
	}
	return secondaryRows{Count: count, order: func(i uint32) (globalPosition, error) {
		r, err := lookup(i)
		if err != nil {
			return globalPosition{}, err
		}
		return r.globalPosition(), nil
	}, At: func(i uint32) (any, error) {
		r, err := lookup(i)
		if err != nil {
			return nil, err
		}
		return r.value(field), nil
	}, Locate: func(i uint32) (bitcoinRow, error) {
		r, err := lookup(i)
		if err != nil {
			return nil, err
		}
		return r.locate(), nil
	}}, nil
}

// Keep just the original ordinals and parent pointers for one projection.
// Sorting by an amount must not encode scripts or render unrelated columns.
type secondaryBitcoinRow struct {
	set              *bitcoinFieldSet
	index, block, tx uint32
	header           bool
	input            *bitcoinInputRecord
	output           *bitcoinOutputRecord
	witness          *bitcoinWitnessRecord
	op               []uint32
}

func (s *bitcoinFieldSet) secondaryBitcoinRow(table string, i uint32) secondaryBitcoinRow {
	r := secondaryBitcoinRow{set: s, index: i}
	switch table {
	case "header":
		r.header, r.block = true, i
		return r
	case "transactions":
		r.tx = i
	case "inputs":
		r.input = &s.inputs[i]
	case "outputs":
		r.output = &s.outputs[i]
	case "witnesses":
		r.witness = &s.witnesses[i]
	case "operations":
		r.op = s.operations[3*i : 3*i+3]
		parent := r.op[0] >> 2
		switch r.op[0] & 3 {
		case bitcoinOpInput:
			r.input = &s.inputs[parent]
		case bitcoinOpOutput:
			r.output = &s.outputs[parent]
		case bitcoinOpWitness:
			r.witness = &s.witnesses[parent]
		}
	}
	if r.witness != nil {
		r.input = &s.inputs[r.witness.Input]
	}
	if r.input != nil {
		r.tx = r.input.Tx
	}
	if r.output != nil {
		r.tx = r.output.Tx
	}
	r.block = s.transactions[r.tx].Block
	return r
}

func (r *secondaryBitcoinRow) locate() bitcoinRow {
	if r.header {
		return bitcoinRow{"height": r.value("height"), "block_hash": r.value("block_hash")}
	}
	row := r.set.txIdentity(r.tx)
	if r.input != nil {
		row["input_index"] = r.input.Index
	}
	if r.output != nil {
		row["output_index"] = r.output.Index
	}
	if r.witness != nil {
		row["item_index"] = r.witness.Index
	}
	if r.op != nil {
		row["token_index"] = r.op[1]
	}
	return row
}

func (r *secondaryBitcoinRow) value(field string) any {
	s := r.set
	switch field {
	case "height":
		return s.meta.From + int64(r.block)
	case "block_hash":
		digest := hash256(s.headers[r.block].Header[:])
		return reverseHex(digest[:])
	}
	if r.header {
		return s.headerRow(r.index, false)[field]
	}
	tx := &s.transactions[r.tx]
	switch field {
	case "txid":
		return reverseHex(tx.TxID[:])
	case "wtxid":
		if tx.Stripped == tx.Length {
			return reverseHex(tx.TxID[:])
		}
		var raw []byte
		if s.meta.Fields.has("block") {
			start := s.headers[tx.Block].BodyStart + tx.Offset
			raw = s.blobs[start : start+tx.Length]
		} else {
			w := uint32(sort.Search(len(s.witnesses), func(i int) bool { return s.witnesses[i].Input >= tx.InputStart }))
			raw = s.appendBitcoinTransaction(make([]byte, 0, tx.Length), *tx, &w)
		}
		digest := hash256(raw)
		return reverseHex(digest[:])
	case "tx_index":
		return tx.Index
	case "coinbase":
		return tx.Index == 0
	case "input_index":
		if r.input != nil {
			return r.input.Index
		}
		return nil
	case "output_index":
		if r.output != nil {
			return r.output.Index
		}
		return nil
	case "item_index":
		if r.witness != nil {
			return r.witness.Index
		}
		return nil
	case "item_count":
		return r.input.Items
	}
	if r.op != nil {
		if field == "token_index" {
			return r.op[1]
		}
		var script bitcoinScriptRecord
		switch {
		case r.witness != nil:
			script = r.witness.Item
		case r.input != nil:
			script = r.input.Script
		case r.output != nil:
			script = r.output.Script
		}
		sheet := tableSheet{script: s.scriptBytes(script), scriptStart: int(script.Offset), tokenStarts: r.op[2:3]}
		return tableSheetColumns["script"][field].read(&sheet, 0)
	}
	if w := r.witness; w != nil {
		switch field {
		case "offset":
			return w.Offset
		case "length":
			return w.Item.Offset - w.Offset + w.Item.Size
		case "data_offset":
			return w.Item.Offset
		case "data_length":
			return w.Item.Size
		case "data":
			return hex.EncodeToString(s.scriptBytes(w.Item))
		case "script_candidate":
			return w.Candidate == 1
		}
	}
	if o := r.output; o != nil {
		if s.prunedAt(int(r.index)) {
			return nil
		}
		switch field {
		case "value_sats":
			return s.amounts[r.index]
		case "offset":
			return o.Offset
		case "length":
			return o.Length
		case "script_offset":
			return o.Script.Offset
		case "script_length":
			return o.Script.Size
		case "script_pubkey":
			return hex.EncodeToString(s.scriptBytes(o.Script))
		case "spendable":
			return o.Eligible == 1
		}
	}
	if in := r.input; in != nil {
		switch field {
		case "offset":
			return in.Offset
		case "length":
			return in.Length
		case "prev_txid":
			return reverseHex(in.Prev[:])
		case "prev_vout":
			return in.Vout
		case "sequence":
			return in.Sequence
		case "script_offset":
			return in.Script.Offset
		case "script_length":
			return in.Script.Size
		case "script_sig":
			return hex.EncodeToString(s.scriptBytes(in.Script))
		}
	}
	switch field {
	case "version":
		return tx.Version
	case "locktime":
		return tx.Locktime
	case "has_witness":
		return tx.Stripped < tx.Length
	case "marker", "flag":
		if tx.Stripped == tx.Length {
			return nil
		}
		if field == "marker" {
			return 0
		}
		return 1
	case "weight":
		return int(tx.Stripped)*3 + int(tx.Length)
	case "input_count":
		return tx.InputCount
	case "output_count":
		return tx.OutputCount
	case "offset":
		return tx.Offset
	case "length":
		return tx.Length
	case "stripped_size":
		return tx.Stripped
	}
	return nil
}
