package main

// Build a missing or lagging secondary from the saved fields alone. The
// ordinary hot path shares the parser traversal. Recovery of a missed
// publication (including separately built fields) must work with no raw
// block source, no outgoing connection and no prior coin database.
import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"slices"
	"sort"
	"time"
)

// Runs are sorted by lookup key, so one small replay batch may need pages
// from an entire run. Keep adjacent heights from those same authenticated
// reads. This window belongs to one worker and expires on a revision change,
// when caught up or when the worker exits. It creates no files.
type replayKeys struct {
	id, revision  string
	from, through int64
	rows          []locatorKey
}

// Two lanes, at most 44 MiB each. A normal shared projection needs neither.
const replayKeysLimit = 1 << 20

func (w *replayKeys) visit(ctx context.Context, p tableStorePin, h locatorHead, from, to, end int64, visit func(int64, []byte) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if w == nil || h.Revision == "" || (from == end && w.id == "") {
		return h.visitStoredRange(ctx, p, from, to, visit)
	}
	k := locatorKeyWidth(h.ID)
	if k == 0 || from < 0 || to < from || end < to {
		return errLocatorDamage
	}
	height := func(key *locatorKey) int64 { return int64(binary.BigEndian.Uint32(key[k:])) }
	if w.id != h.ID || w.revision != h.Revision || from < w.from || to > w.through {
		// Never open another run for speculative look-ahead. Before the
		// next untouched span starts the runs we need already cover every
		// candidate key for these heights.
		upper := min(end, from+65535)
		size := int64(0)
		for _, span := range h.Runs {
			if span.From > to {
				upper = min(upper, span.From-1)
			} else if span.To >= from {
				size = min(replayKeysLimit, size+span.Rows)
			}
		}
		rows := w.rows[:0]
		*w = replayKeys{}
		if int64(cap(rows)) < size {
			rows = make([]locatorKey, 0, size)
		}
		err := h.visitStoredRange(ctx, p, from, upper, func(n int64, key []byte) error {
			if n > upper {
				return nil
			}
			// Dense ranges fit fewer future heights. Narrow the window
			// without discarding any part of the requested batch.
			for len(rows) == cap(rows) {
				if upper == to {
					return errLocatorDamage
				}
				upper = to + (upper-to)/2
				rows = slices.DeleteFunc(rows, func(a locatorKey) bool { return height(&a) > upper })
				if n > upper {
					return nil
				}
			}
			var row locatorKey
			copy(row[:], key)
			rows = append(rows, row)
			return nil
		})
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		// Preserve the cursor's byte-for-byte order within each height.
		slices.SortStableFunc(rows, func(a, b locatorKey) int { return bytes.Compare(a[k:k+4], b[k:k+4]) })
		*w = replayKeys{id: h.ID, revision: h.Revision, from: from, through: upper, rows: rows}
	}
	start := sort.Search(len(w.rows), func(i int) bool { return height(&w.rows[i]) >= from })
	width := locatorRecordWidth(h.ID)
	for i := start; i < len(w.rows); i++ {
		if (i-start)&4095 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		n := height(&w.rows[i])
		if n > to {
			break
		}
		if e := visit(n, w.rows[i][:width]); e != nil {
			return e
		}
	}
	return ctx.Err()
}

type storedTransactionBlock struct {
	target blockTarget
	links  locatorBlock
	ids    [][32]byte
	filled []bool
	inputs []locatorKey
}

func (h locatorHead) visitStoredRange(ctx context.Context, p tableStorePin, from, to int64, visit func(int64, []byte) error) error {
	k := locatorKeyWidth(h.ID)
	if k == 0 {
		return errLocatorDamage
	}
	for _, span := range h.Runs {
		if span.From > to || span.To < from {
			continue
		}
		part, e := span.open(p, h.ID)
		if e != nil {
			return e
		}
		e = func() error {
			defer part.close()
			cursor := locatorCursor{part: part}
			for {
				if cursor.row&4095 == 0 {
					if e := ctx.Err(); e != nil {
						return e
					}
				}
				if e := cursor.advance(); e != nil {
					return e
				}
				key := cursor.next
				if key == nil {
					return nil
				}
				height := int64(binary.BigEndian.Uint32(key[k:]))
				if height >= from && height <= to {
					if e := visit(height, key); e != nil {
						return e
					}
				}
			}
		}()
		if e != nil {
			return e
		}
	}
	return nil
}

func (r *transactionReader) storedBlocks(ctx context.Context, from, end int64) ([]storedTransactionBlock, error) {
	p := r.pin
	var blocks []storedTransactionBlock
	var loc locatorHead
	var needsIDs bool
	e := func() error {
		p.app.headerChainMu.RLock()
		defer p.app.headerChainMu.RUnlock()
		gatewayIndexFolderMu.RLock()
		defer gatewayIndexFolderMu.RUnlock()
		v, e := p.app.openBlockHashesLocked()
		if e != nil {
			return e
		}
		defer v.close()
		rows := 0
		for height := from; height <= end && height-from < 128; height++ {
			if e := ctx.Err(); e != nil {
				return e
			}
			t, e := v.at(height)
			if e != nil || !t.LocalHeader || len(t.ExpectedHeader) != 80 {
				return errLocatorStale
			}
			t.ExpectedHeader = bytes.Clone(t.ExpectedHeader)
			links, e := p.book.Spends.position(ctx, p, t)
			if e != nil {
				return e
			}
			if links.outputs.count < links.transactions || links.hash != t.HashRaw {
				return errLocatorDamage
			}
			rows += links.rows + links.transactions + links.outputs.count
			if rows > 140000 && height > from {
				break
			}
			b := storedTransactionBlock{target: t, links: links}
			if links.outputs.compact() {
				if !needsIDs {
					loc, e = readLocatorHead(p, locatorTransactions)
					if e != nil {
						return e
					}
					needsIDs = true
				}
				group, e := loc.position(ctx, p, t)
				if e != nil {
					return e
				}
				if group.transactions != links.transactions || group.digest != links.digest || group.size != links.size {
					return errLocatorDamage
				}
				b.ids = make([][32]byte, links.transactions)
				b.filled = make([]bool, links.transactions)
			}
			blocks = append(blocks, b)
		}
		return nil
	}()
	if e != nil {
		return nil, e
	}
	if len(blocks) == 0 {
		return nil, errIncompleteTransactions
	}
	through := end
	end = blocks[len(blocks)-1].target.Height
	if needsIDs {
		e = r.txKeys.visit(ctx, p, loc, from, end, through, func(n int64, k []byte) error {
			b := &blocks[n-from]
			if !b.links.outputs.compact() {
				return nil
			}
			tx := int(binary.BigEndian.Uint16(k[36:]))
			if tx >= len(b.ids) || b.filled[tx] || !bytes.Equal(k[:4], b.links.outputs.keys[4*tx:][:4]) {
				return errLocatorDamage
			}
			b.ids[tx] = [32]byte(k[:32])
			b.filled[tx] = true
			return nil
		})
		if e != nil {
			return nil, e
		}
	}
	e = r.spendKeys.visit(ctx, p, p.book.Spends, from, end, through, func(n int64, k []byte) error {
		b := &blocks[n-from]
		if len(b.inputs) >= b.links.rows {
			return errLocatorDamage
		}
		var row locatorKey
		copy(row[:], k)
		b.inputs = append(b.inputs, row)
		return nil
	})
	return blocks, e
}

type replayColumns struct {
	values, scripts *bitcoinFieldSet
}

func (r *transactionReader) readColumnSet(ctx context.Context, height int64, role byte, s *bitcoinFieldSet) (*bitcoinFieldSet, error) {
	if s != nil && height >= s.meta.From && height <= s.meta.To && outputColumnRoles(s.meta.Fields)&role != 0 {
		return s, nil
	}
	p := r.pin
	for i := range p.book.Columns {
		h := &p.book.Columns[i]
		if !h.transactionColumns() || height < h.Plan.From || height > h.Through || outputColumnRoles(h.Plan.Fields)&role == 0 {
			continue
		}
		p.live = h.Live != ""
		ref, e := r.cache.at(ctx, h, p, height)
		if e != nil {
			return nil, e
		}
		p.app.headerChainMu.RLock()
		defer p.app.headerChainMu.RUnlock()
		gatewayIndexFolderMu.RLock()
		defer gatewayIndexFolderMu.RUnlock()
		s, e := r.undo.open(ctx, p, h, ref)
		if e != nil {
			return nil, e
		}
		if _, e = s.verifyLocked(ctx, p.app); e != nil {
			return nil, e
		}
		if s.meta.To == ref.To {
			r.cache.remember(ref, s)
		}
		return s, nil
	}
	return nil, errIncompleteTransactions
}

// The row executor needs ordered input keys and script slices. Supply only
// those fields. This projection is never a reconstructed or verified block.
func (b *storedTransactionBlock) project(ctx context.Context, batch *stateBatch, col *replayColumns) error {
	n, links := b.target.Height, b.links
	if len(b.inputs) != links.rows {
		return errLocatorDamage
	}
	sort.Slice(b.inputs, func(i, j int) bool { return bytes.Compare(b.inputs[i][40:44], b.inputs[j][40:44]) < 0 })
	var e error
	col.values, e = batch.source.readColumnSet(ctx, n, outputValue, col.values)
	if e != nil {
		return e
	}
	if outputColumnRoles(col.values.meta.Fields)&outputScript != 0 {
		col.scripts = col.values
	}
	col.scripts, e = batch.source.readColumnSet(ctx, n, outputScript, col.scripts)
	if e != nil {
		return e
	}
	values, scripts := col.values, col.scripts
	v, s := values.headers[n-values.meta.From], scripts.headers[n-scripts.meta.From]
	if !bytes.Equal(v.Header[:], b.target.ExpectedHeader) || s.Header != v.Header || int(v.TxCount) != links.transactions || s.TxCount != v.TxCount {
		return errTableSegmentDamage
	}
	view := blockView{Height: n, Hash: b.target.HashDisplay, PreviousBlockHash: reverseHex(v.Header[4:36]), TransactionCount: uint64(v.TxCount), InputCount: 1 + links.rows, OutputCount: links.outputs.count, Transactions: make([]transactionView, links.transactions)}
	var payload []byte
	cursor, outputs := 0, 0
	counts := columnReader{b: links.outputs.counts}
	for i := range view.Transactions {
		if e := ctx.Err(); e != nil {
			return e
		}
		a := values.transactions[int(v.Start[0])+i]
		d := scripts.transactions[int(s.Start[0])+i]
		if a.OutputCount != d.OutputCount || a.OutputCount == 0 ||
			a.OutputStart != v.Start[2]+uint32(outputs) || d.OutputStart != s.Start[2]+uint32(outputs) {
			return errTableSegmentDamage
		}
		var key []byte
		if links.outputs.compact() {
			if !b.filled[i] {
				return errLocatorDamage
			}
			key = b.ids[i][:]
		} else {
			if counts.count() != a.OutputCount || counts.bad {
				return errLocatorDamage
			}
			key = links.outputs.keys[32*i:][:32]
		}
		tx := &view.Transactions[i]
		tx.Index, tx.TxID, tx.Coinbase = i, hex.EncodeToString(key), i == 0
		if values.meta.Fields.has("transactions.txid") && tx.TxID != reverseHex(a.TxID[:]) ||
			scripts.meta.Fields.has("transactions.txid") && tx.TxID != reverseHex(d.TxID[:]) {
			return errLocatorDamage
		}
		if i == 0 {
			tx.Inputs = []inputView{{Coinbase: true}}
		}
		for cursor < len(b.inputs) {
			k := b.inputs[cursor]
			if int(binary.BigEndian.Uint16(k[40:])) != i {
				break
			}
			if i == 0 || int(binary.BigEndian.Uint16(k[42:])) != len(tx.Inputs) {
				return errLocatorDamage
			}
			tx.Inputs = append(tx.Inputs, inputView{N: len(tx.Inputs), PrevTxID: hex.EncodeToString(k[:32]), PrevVout: binary.BigEndian.Uint32(k[32:])})
			cursor++
		}
		tx.Outputs = make([]outputView, int(a.OutputCount))
		for j := range tx.Outputs {
			if scripts.prunedAt(int(d.OutputStart)+j) || values.prunedAt(int(a.OutputStart)+j) {
				return errPrunedOutput
			}
			raw := scripts.scriptBytes(scripts.outputs[int(d.OutputStart)+j].Script)
			tx.Outputs[j] = outputView{N: j, ValueSats: values.amounts[int(a.OutputStart)+j], ScriptPubKey: hex.EncodeToString(raw), scriptOffset: len(payload)}
			payload = append(payload, raw...)
		}
		outputs += len(tx.Outputs)
	}
	if cursor != links.rows || outputs != links.outputs.count {
		return errLocatorDamage
	}
	sink, e := batch.orderedCoinProjection(ctx, &view, payload)
	if e != nil {
		return e
	}
	return projectTableRows(ctx, &view, sink)
}

func (f *fieldRunner) replayTransactions(ctx context.Context, batch *stateBatch, from, end int64) error {
	blocks, e := batch.source.storedBlocks(ctx, from, end)
	if e != nil {
		return e
	}
	var col replayColumns
	deadline := time.Now().Add(2 * time.Second)
	for i := range blocks {
		if e := blocks[i].project(ctx, batch, &col); e != nil {
			return fmt.Errorf("replay Transactions at block %d: %w", blocks[i].target.Height, e)
		}
		if batch.charge >= 16<<20 || time.Now().After(deadline) {
			break
		}
	}
	return nil
}
