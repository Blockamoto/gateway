package main

// The common address is (height, tx_index, vout), never a chunk-relative
// row. Independent ranges and column selections can have different chunk
// boundaries. A row is joined only after its block and shape agree.
import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"time"
)

const outputRowRoute = "/api/v1/table/output-row"

type outputQuery struct {
	Hash   string `json:"block_hash,omitempty"`
	Height *int64 `json:"height"`
	Tx     *int   `json:"tx_index"`
	Vout   *int   `json:"vout"`
}

type outputRow struct {
	Height int64  `json:"height"`
	Hash   string `json:"block_hash"`
	Tx     int    `json:"tx_index"`
	Vout   int    `json:"vout"`
	TxID   string `json:"txid,omitempty"`
	// Row is local to this block, never a global counter or raw byte offset.
	Row            int           `json:"row"`
	Mask           byte          `json:"columns"`
	Pruned         byte          `json:"pruned,omitempty"`
	Value          *uint64       `json:"value_sats,omitempty"`
	Script         *string       `json:"script_pubkey,omitempty"`
	Spend          *locatorMatch `json:"spend,omitempty"`
	Through        *int64        `json:"spends_through,omitempty"`
	Tip            int64         `json:"header_tip"`
	State          string        `json:"state"`
	Detail         string        `json:"detail,omitempty"`
	PositionSource string        `json:"position_source"`
	Offset         *int          `json:"offset,omitempty"`

	txCount, outputCount, children int
	excluded                       bool
}

func (r *outputRow) attach(row, count, txs, total int, id, source string) error {
	if row < r.Vout || count <= r.Vout || r.Tx >= txs || row-r.Vout+count > total ||
		r.PositionSource != "" && (r.Row != row || r.children != count || r.txCount != txs || r.outputCount != total) ||
		r.TxID != "" && id != "" && r.TxID != id {
		return errTableSegmentDamage
	}
	if id != "" {
		r.TxID = id
	}
	if r.PositionSource == "" {
		r.Row, r.children, r.txCount, r.outputCount, r.PositionSource = row, count, txs, total, source
	}
	return nil
}

func (r *outputRow) column(s *bitcoinFieldSet) error {
	i := r.Height - s.meta.From
	if i < 0 || i >= int64(len(s.headers)) {
		return errTableSegmentDamage
	}
	b := s.headers[i]
	if r.Tx >= int(b.TxCount) {
		return errLocatorOrdinal
	}
	t := s.transactions[int(b.Start[0])+r.Tx]
	if r.Vout >= int(t.OutputCount) {
		return errLocatorOrdinal
	}
	j := int(t.OutputStart) + r.Vout
	end := len(s.outputs)
	if i+1 < int64(len(s.headers)) {
		end = int(s.headers[i+1].Start[2])
	}
	if j >= end || end > len(s.outputs) || s.outputs[j].Tx != b.Start[0]+uint32(r.Tx) || s.outputs[j].Index != uint32(r.Vout) {
		return errTableSegmentDamage
	}
	id := ""
	if s.meta.Fields.has("transactions.txid") {
		id = reverseHex(t.TxID[:])
	}
	if err := r.attach(j-int(b.Start[2]), int(t.OutputCount), int(b.TxCount), end-int(b.Start[2]), id, "columns"); err != nil {
		return err
	}
	roles := outputColumnRoles(s.meta.Fields)
	if s.prunedAt(j) {
		r.Pruned |= roles &^ r.Mask
		return nil
	}
	r.Pruned &^= roles
	if roles&outputValue != 0 {
		v := s.amounts[j]
		if r.Value != nil && *r.Value != v {
			return errTableSegmentDamage
		}
		r.Value = &v
	}
	if roles&outputScript != 0 {
		raw := s.scriptBytes(s.outputs[j].Script)
		r.excluded = !bitcoinOutputEligible(r.Height, raw)
		script := hex.EncodeToString(raw)
		if r.Script != nil && *r.Script != script {
			return errTableSegmentDamage
		}
		r.Script = &script
	}
	r.Mask |= roles
	return nil
}

// Authenticate only the selected immutable objects. This is a point read,
// never a trigger for the cold history recheck, a download or a run.
func (r *outputRow) readColumns(ctx context.Context, p tableStorePin, recovered undoColumnView) error {
	var budget int64 = 256 << 20
	for _, live := range []bool{true, false} {
		p.live = live
		ids, e := p.listHeads()
		if e != nil {
			return e
		}
		for _, id := range ids {
			if e := ctx.Err(); e != nil {
				return e
			}
			h, e := p.readHead(id)
			if e != nil {
				return e
			}
			f := h.Plan.Fields
			if outputColumnRoles(f) == 0 || f.has("expanded") || f.has("block") || r.Height < h.Plan.From || r.Height > h.Through {
				continue
			}
			n, e := h.findHeight(p, r.Height)
			if e != nil {
				return e
			}
			ref, e := h.ref(p, n)
			if e != nil {
				return e
			}
			budget -= ref.Bytes
			if budget < 0 {
				return fmt.Errorf("overlapping output ranges exceed the local read budget")
			}
			s, e := recovered.open(ctx, p, &h, ref)
			if e != nil {
				return e
			}
			if _, e = s.verifyLocked(ctx, p.app); e != nil {
				return e
			}
			if e = r.column(s); e != nil {
				return e
			}
		}
	}
	return nil
}

func (r *outputRow) join(ctx context.Context, p tableStorePin, v blockHashLookup, t blockTarget, spends locatorHead, recovered undoColumnView) error {
	s, e := spends.position(ctx, p, t)
	if e != nil && !errors.Is(e, errLocatorMissing) {
		return e
	}
	d := s.outputs
	out, e := readLocatorHead(p, locatorOutputs)
	if e != nil {
		return e
	}
	o, e := out.position(ctx, p, t)
	if e == nil {
		off, _, _, err := o.at(r.Tx, r.Vout)
		if err != nil {
			return err
		}
		if s.transactions != 0 && (s.transactions != o.transactions || s.digest != o.digest || s.size != o.size) {
			return errLocatorDamage
		}
		first := o.boundary(r.Tx)
		if e = r.attach(first+r.Vout, o.boundary(r.Tx+1)-first, o.transactions, o.rows, "", "locators"); e != nil {
			return e
		}
		r.Offset = &off
	} else if !errors.Is(e, errLocatorMissing) {
		return e
	}

	if d.mask != 0 && !d.compact() {
		row, count, id, e := d.at(r.Tx, r.Vout)
		if e != nil {
			return e
		}
		if e = r.attach(row, count, s.transactions, d.count, id, "spends"); e != nil {
			return e
		}
	}
	if e = r.readColumns(ctx, p, recovered); e != nil {
		return e
	}
	if r.PositionSource == "" {
		return errLocatorMissing
	}
	if d.mask != 0 && (d.count != r.outputCount || s.transactions != r.txCount) {
		return errLocatorDamage
	}
	if d.compact() {
		// A saved hint can outlive a cleared locator. Without a verified
		// source return the columns we do have and no inferred spend.
		tx, e := readLocatorHead(p, locatorTransactions)
		if e != nil {
			return e
		}
		piece, e := tx.searchPiece(t.Height)
		if e == nil && piece.Owner == "" {
			b, e := tx.position(ctx, p, t)
			if e != nil {
				return e
			}
			if b.digest != s.digest || b.size != s.size || b.transactions != r.txCount {
				return errLocatorDamage
			}
			id, e := tx.reverseTransaction(ctx, p, t, r.Tx, d.keys[r.Tx*4:][:4])
			if e != nil {
				return e
			}
			if r.TxID != "" && r.TxID != id {
				return errLocatorDamage
			}
			r.TxID = id
		}
	}
	return r.resolveSpend(ctx, p, v, spends, recovered)
}

func (r *outputRow) resolveSpend(ctx context.Context, p tableStorePin, v blockHashLookup, h locatorHead, recovered undoColumnView) error {
	r.State = "unknown"
	if r.Height == 0 || r.excluded {
		r.State = "excluded"
		r.Detail = "This output is excluded from the unspent set."
	}
	if r.TxID == "" || len(h.Pieces) == 0 {
		if r.State == "unknown" {
			r.Detail = "No saved Spends link can be checked at this position."
		}
		return nil
	}
	if recovered.db == nil {
		if e := h.checkCoverage(ctx, p, v); e != nil {
			return e
		}
	}
	n := uint32(r.Vout)
	matches, e := h.searchWithin(ctx, p, v, r.TxID, &n, recovered)
	if e != nil {
		return e
	}
	for _, span := range h.coverage() {
		if span.From <= r.Height && r.Height <= span.To {
			through := min(span.To, r.Tip)
			r.Through = &through
			r.Mask |= outputSpend
			break
		}
	}
	// The earlier coin in each historical repeat ceases to exist at
	// replacement. A later spend belongs to the second occurrence.
	if at, ok := bip30ReplacementHeight(r.Height); ok && r.Tx == 0 && at <= r.Tip {
		next, e := v.at(at)
		if e != nil {
			return e
		}
		if bitcoinBIP30Repeat(at, next.HashDisplay) {
			r.State = "replaced"
			r.Detail = fmt.Sprintf("A repeated coinbase replaced this output at block %d.", at)
			return nil
		}
	}
	for i := range matches {
		m := &matches[i]
		if m.Height < r.Height || m.Height == r.Height && m.Tx <= r.Tx {
			continue
		}
		if r.Spend != nil {
			return errLocatorDamage
		}
		r.Spend = m
	}
	if r.State == "excluded" {
		if r.Spend != nil {
			return errLocatorDamage
		}
		return nil
	}
	if r.Spend != nil {
		r.Mask |= outputSpend
		r.State = "spent"
		return nil
	}
	if r.Through == nil || *r.Through < r.Tip {
		r.Detail = "Spends has a gap or has not reached the checked tip."
	} else if r.Script == nil {
		r.Detail = "No spend was found. Eligibility needs the locking script."
	} else {
		r.State = "unspent"
	}
	return nil
}

func (a *app) savedOutput(ctx context.Context, height int64, tx, vout int) (outputRow, error) {
	var row outputRow
	if height < 0 || tx < 0 || vout < 0 || height > 1<<31-1 || tx >= 100000 || vout >= coreBlockMessageBytes/9 {
		return row, errLocatorOrdinal
	}
	select {
	case bitcoinFieldReaders <- struct{}{}:
		defer func() { <-bitcoinFieldReaders }()
	case <-ctx.Done():
		return row, ctx.Err()
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	p, e := a.pinTableStoreLocked()
	if e != nil {
		return row, e
	}
	v, e := a.openBlockHashesLocked()
	if e != nil {
		return row, e
	}
	defer v.close()
	t, e := v.at(height)
	if e != nil || !t.LocalHeader {
		return row, errLocatorStale
	}
	if e = p.pinTransactions(); e != nil {
		return row, e
	}
	h, e := readLocatorHead(p, locatorSpenders)
	if e != nil {
		return row, e
	}
	row = outputRow{Height: height, Tx: tx, Vout: vout, Hash: t.HashDisplay, Tip: v.headerCount - 1}
	if p.book != nil && p.book.commonThrough() > row.Tip {
		e = p.withUndoPrefix(ctx, v, func(u undoColumnView) error { return row.join(ctx, p, v, t, h, u) })
	} else {
		e = row.join(ctx, p, v, t, h, undoColumnView{})
	}
	if e != nil {
		return outputRow{}, e
	}
	return row, nil
}

func (a *app) handleOutputRow(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !localTableRequest(req) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if !indexMethod(w, req, http.MethodPost) {
		return
	}
	if req.URL.RawQuery != "" {
		jsonError(w, 400, fmt.Errorf("no URL parameters expected"))
		return
	}
	if mt, _, _ := mime.ParseMediaType(req.Header.Get("Content-Type")); mt != "application/json" {
		jsonError(w, 415, fmt.Errorf("JSON required"))
		return
	}
	var body json.RawMessage
	if !boundedIndexRequestBody(w, req, &body, 4096) {
		return
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	var q outputQuery
	if recipeValidateJSON(body) != nil || dec.Decode(&q) != nil || q.Height == nil || q.Tx == nil || q.Vout == nil || q.Hash != "" && !recipeStoreHashValid(q.Hash) {
		jsonError(w, 400, fmt.Errorf("enter a block height, transaction index and output number"))
		return
	}
	ctx, cancel := context.WithTimeout(req.Context(), 30*time.Second)
	defer cancel()
	row, e := a.savedOutput(ctx, *q.Height, *q.Tx, *q.Vout)
	if e != nil {
		switch {
		case errors.Is(e, errLocatorMissing):
			jsonError(w, 404, fmt.Errorf("no saved output positions cover this block"))
		case errors.Is(e, errLocatorOrdinal):
			jsonError(w, 400, fmt.Errorf("the block, transaction or output number is out of range"))
		case errors.Is(e, errLocatorStale):
			jsonError(w, 409, fmt.Errorf("the saved range does not match the selected headers"))
		default:
			jsonError(w, 503, fmt.Errorf("could not verify the saved output. Check the Transactions and Locators tracks"))
		}
		return
	}
	if q.Hash != "" && row.Hash != q.Hash {
		jsonError(w, 409, fmt.Errorf("the selected block changed. Look up this position again"))
		return
	}
	writeJSON(w, row)
}
