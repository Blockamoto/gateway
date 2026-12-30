package main

import (
	"./internal/updateapply"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
)

type locatorMatch struct {
	Height int64  `json:"height"`
	Hash   string `json:"block_hash"`
	Tx     int    `json:"tx_index"`
	Input  *int   `json:"input_index,omitempty"`
	Offset *int   `json:"offset,omitempty"`
	From   int64  `json:"from"`
	To     int64  `json:"to"`
}

// Index hits name the spending transaction *and* its input. There may be
// repeated transaction IDs at different heights. Do not collapse those, or
// return the first one as an unambiguous answer.
func (h locatorHead) search(ctx context.Context, p tableStorePin, v blockHashLookup, txid string, vout *uint32) ([]locatorMatch, error) {
	return h.searchWithin(ctx, p, v, txid, vout, undoColumnView{})
}

func (h locatorHead) searchWithin(ctx context.Context, p tableStorePin, v blockHashLookup, txid string, vout *uint32, recovered undoColumnView) ([]locatorMatch, error) {
	rows := []locatorMatch{}
	width := locatorKeyWidth(h.ID)
	if width == 0 || (h.ID == locatorSpenders) != (vout != nil) || !recipeStoreHashValid(txid) {
		return nil, fmt.Errorf("select a transaction ID or outpoint")
	}
	key, err := hex.DecodeString(txid)
	if err != nil {
		return nil, err
	}
	if vout != nil {
		key = binary.BigEndian.AppendUint32(key, *vout)
	}
	seen := make(map[[3]int64]bool)
	if recovered.db == nil {
		if err = h.checkSearchTip(v); err != nil {
			return nil, err
		}
	} else if h.ID != locatorSpenders || p.book == nil || p.book.Spends.Revision != h.Revision || recovered.through != v.headerCount-1 {
		return nil, errLocatorStale
	}
	err = h.visitSearch(ctx, p, key, func(data []byte) error {
		height := int64(binary.BigEndian.Uint32(data[width:]))
		if recovered.db != nil && height > recovered.through {
			return nil
		}
		tx := int(binary.BigEndian.Uint16(data[width+4:]))
		piece, err := h.searchPiece(height)
		if err != nil {
			return err
		}
		t, err := v.at(height)
		if err != nil || !t.LocalHeader {
			return errLocatorStale
		}
		part, err := piece.open(p, h.ID)
		if err != nil {
			return err
		}
		group, err := part.block(height, t)
		part.close()
		if err != nil {
			return err
		}
		b, err := decodeLocatorBlock(h.ID, group)
		if err != nil {
			return err
		}
		if tx >= b.transactions {
			return errLocatorDamage
		}
		if t.HashRaw != b.hash {
			return errLocatorStale
		}
		row := locatorMatch{Height: height, Hash: t.HashDisplay, Tx: tx, From: piece.From, To: piece.To}
		if recovered.db != nil {
			row.To = min(row.To, recovered.through)
		}
		child := -1
		if vout != nil {
			child = int(binary.BigEndian.Uint16(data[width+6:]))
			if child >= b.size/41 || tx == 0 {
				return errLocatorDamage
			}
			row.Input = &child
		} else {
			off, _, _, e := b.at(tx, 0)
			if e != nil {
				return e
			}
			row.Offset = &off
		}
		identity := [3]int64{height, int64(tx), int64(child)}
		if seen[identity] {
			return nil
		}
		seen[identity] = true
		if len(rows) >= 256 {
			return fmt.Errorf("multiple occurrences. Narrow the search to a known block")
		}
		rows = append(rows, row)
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(rows, func(a, b locatorMatch) int {
		if a.Height != b.Height {
			return int(a.Height - b.Height)
		}
		return a.Tx - b.Tx
	})
	return rows, nil
}

// No body acquisition or network activity while holding the chain or folder
// locks. The result may outlive the lock, so the caller rechecks its target.
func (a *app) locatorSearch(ctx context.Context, id, txid string, vout *uint32) ([]locatorMatch, locatorStatus, error) {
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	var status locatorStatus
	p, err := a.pinTableStoreLocked()
	if err != nil {
		return nil, status, err
	}
	h, err := readLocatorHead(p, id)
	if err != nil || len(h.Pieces) == 0 {
		return []locatorMatch{}, h.status(), err
	}
	v, err := a.openBlockHashesLocked()
	if err != nil {
		return nil, status, err
	}
	defer v.close()
	rows, err := h.search(ctx, p, v, txid, vout)
	status = h.status()
	if errors.Is(err, errLocatorStale) && p.sharedSpends(id) {
		if e := p.pinTransactions(); e != nil {
			return nil, status, e
		}
		err = p.withUndoPrefix(ctx, v, func(u undoColumnView) error {
			status = h.recoveredStatus(u.through)
			var e error
			rows, e = h.searchWithin(ctx, p, v, txid, vout, u)
			return e
		})
	}
	return rows, status, err
}

type locatorRead struct {
	ID           string           `json:"id"`
	Height       int64            `json:"height"`
	Hash         string           `json:"block_hash"`
	Tx           int              `json:"tx_index"`
	Child        int              `json:"child_index"`
	Offset       int              `json:"offset"`
	Length       int              `json:"length"`
	Count        int              `json:"child_count,omitempty"`
	Source       string           `json:"source"`
	Verification string           `json:"verification"`
	Message      string           `json:"message"`
	Transaction  *transactionView `json:"transaction,omitempty"`
	Input        *inputView       `json:"input,omitempty"`
	Output       *outputView      `json:"output,omitempty"`
	Value        *uint64          `json:"value_sats,omitempty"`
}

type locatorQuery struct {
	ID         string  `json:"id"`
	TxID       string  `json:"txid,omitempty"`
	Vout       *uint32 `json:"vout,omitempty"`
	Height     *int64  `json:"height,omitempty"`
	Hash       string  `json:"block_hash,omitempty"`
	Tx         *int    `json:"tx_index,omitempty"`
	Child      *int    `json:"child_index,omitempty"`
	AmountOnly bool    `json:"amount_only,omitempty"`
	Fetch      bool    `json:"fetch,omitempty"`
	Verify     bool    `json:"verify,omitempty"`
}

func (q locatorQuery) validate() error {
	invalid := fmt.Errorf("specify one transaction ID, outpoint or block position")
	if !isLocator(q.ID) {
		return invalid
	}
	if q.TxID != "" {
		if !recipeStoreHashValid(q.TxID) || locatorKeyWidth(q.ID) == 0 || (q.ID == locatorSpenders) != (q.Vout != nil) || q.Height != nil || q.Tx != nil || q.Child != nil || q.Fetch || q.Hash != "" || q.AmountOnly || q.Verify {
			return invalid
		}
		return nil
	}
	if q.Height == nil || *q.Height < 0 || *q.Height > math.MaxInt32 || q.Hash != "" && !recipeStoreHashValid(q.Hash) || q.Tx == nil || *q.Tx < 0 || *q.Tx >= 100000 ||
		q.Vout != nil || q.ID == locatorSpenders || (q.Child == nil) != (q.ID == locatorTransactions) || q.Child != nil && (*q.Child < 0 || *q.Child >= 100000) || q.AmountOnly && q.ID != locatorOutputs || q.Fetch && q.Hash == "" {
		return invalid
	}
	return nil
}

func (a *app) savedLocator(ctx context.Context, id string, target blockTarget) (locatorBlock, error) {
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	var b locatorBlock
	p, e := a.pinTableStoreLocked()
	if e != nil {
		return b, e
	}
	h, e := readLocatorHead(p, id)
	if e != nil {
		return b, e
	}
	return h.position(ctx, p, target)
}

// The extra bytes before an input or output are irrelevant. Bound a read by
// the next known start, then decode the one CompactSize inside the record.
// With amount_only, the only payload read is eight bytes.
func (r *locatorRead) decode(src io.ReaderAt, upper int, amountOnly bool) error {
	if r.Offset < 81 || upper <= r.Offset || upper > coreBlockMessageBytes {
		return errLocatorDamage
	}
	read := func(off, n int) ([]byte, error) {
		if n < 0 || off < r.Offset || off > upper-n {
			return nil, errLocatorDamage
		}
		b := make([]byte, n)
		if n > 0 {
			if _, err := src.ReadAt(b, int64(off)); err != nil {
				return nil, err
			}
		}
		return b, nil
	}
	if r.ID == locatorTransactions {
		raw, err := read(r.Offset, upper-r.Offset)
		if err != nil {
			return err
		}
		p := byteParser{b: raw}
		tx, err := parseTransaction(&p, r.Tx)
		if err != nil || p.remaining() != 0 {
			return errLocatorDamage
		}
		r.Transaction = &tx
		r.Length = len(raw)
		return nil
	}
	fixed, tail := 8, 0
	if r.ID == locatorInputs {
		fixed, tail = 36, 4
	}
	data, err := read(r.Offset, fixed)
	if err != nil {
		return err
	}
	if r.ID == locatorOutputs {
		amount := binary.LittleEndian.Uint64(data)
		if amount > 21_000_000*100_000_000 {
			return errLocatorDamage
		}
		r.Value = &amount
		if amountOnly {
			r.Length = 8
			return nil
		}
	}
	prefix, err := read(r.Offset+fixed, min(9, upper-r.Offset-fixed))
	if err != nil {
		return err
	}
	parser := byteParser{b: prefix}
	length, _, err := parser.varIntRaw()
	if err != nil || length > uint64(upper-r.Offset-fixed) || length > coreBlockMessageBytes {
		return errLocatorDamage
	}
	start := r.Offset + fixed + parser.off
	bytes, err := read(start, int(length)+tail)
	if err != nil {
		return err
	}
	r.Length = fixed + parser.off + len(bytes)
	if r.ID == locatorInputs {
		vout := binary.LittleEndian.Uint32(data[32:])
		r.Input = &inputView{N: r.Child, ScriptSig: hex.EncodeToString(bytes[:length]), Sequence: binary.LittleEndian.Uint32(bytes[length:]), Coinbase: isZero(data[:32]) && vout == math.MaxUint32}
		if !r.Input.Coinbase {
			r.Input.PrevTxID = reverseHex(data[:32])
			r.Input.PrevVout = vout
		}
	} else {
		r.Output = &outputView{N: r.Child, ValueSats: *r.Value, ScriptPubKey: hex.EncodeToString(bytes)}
	}
	return nil
}

func (r *locatorRead) direct(ctx context.Context, a *app, t blockTarget, b locatorBlock, end int, amountOnly bool) (bool, error) {
	root, source := a.dataDir, "gateway-raw-segment-v3"
	receipt, err := rawBodyCatalogReceipt(ctx, root, t)
	if err == nil && receipt == nil {
		root, source = a.gatewaySourceRoot(), gatewaySourceKey
		receipt, err = gatewaySourceReceipt(ctx, root, t)
		if err != nil {
			return false, fmt.Errorf("%w: %w", errGatewaySource, err)
		}
	}
	if err != nil || receipt == nil {
		return false, err
	}
	rawSegmentSnapshotMu.RLock()
	defer rawSegmentSnapshotMu.RUnlock()
	pos := receipt.Segment
	if pos == nil || pos.Offset < 0 || receipt.Bytes != b.size || pos.Offset > rawSegmentBytes-int64(b.size)-rawSegmentFrameBytes ||
		receipt.SHA256 != hex.EncodeToString(b.digest[:]) || receipt.Header != hex.EncodeToString(t.ExpectedHeader) {
		return false, errLocatorDamage
	}
	if removed, e := rawSegmentPruned(ctx, root, *pos); removed || e != nil {
		return false, e
	}
	path := rawSegmentPath(root, pos.File)
	if err = updateapply.CheckPath(path); err != nil {
		return false, err
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	prefix := make([]byte, rawSegmentFrameBytes+80)
	if _, err = f.ReadAt(prefix, pos.Offset); err != nil {
		return false, err
	}
	if !rawSegmentFrameMatches(prefix[:rawSegmentFrameBytes], t, receipt) || !bytes.Equal(prefix[rawSegmentFrameBytes:], t.ExpectedHeader) {
		return false, errLocatorDamage
	}
	if mask, _ := rawFrameMask(prefix); mask != 0 {
		return false, nil
	}
	body := io.NewSectionReader(f, pos.Offset+rawSegmentFrameBytes, int64(b.size))
	if err = r.decode(body, end, amountOnly); err != nil {
		return false, err
	}
	if source == gatewaySourceKey && a.gatewaySourceRoot() != root {
		return false, fmt.Errorf("%w changed during read", errGatewaySource)
	}
	r.Source = source
	r.Verification = "position_checked"
	r.Message = "Read directly from the local block. The header and locator match. Verify the full block to recheck its contents."
	return true, nil
}

func (a *app) readLocator(ctx context.Context, q locatorQuery) (locatorRead, error) {
	var r locatorRead
	if err := q.validate(); err != nil || q.TxID != "" {
		return r, fmt.Errorf("select a valid position")
	}
	t, err := a.blockHashTarget(*q.Height)
	if err != nil || !t.LocalHeader || q.Hash != "" && t.HashDisplay != q.Hash {
		return r, errLocatorStale
	}
	b, err := a.savedLocator(ctx, q.ID, t)
	if err != nil {
		return r, err
	}
	r = locatorRead{ID: q.ID, Height: t.Height, Hash: t.HashDisplay, Tx: *q.Tx}
	if q.Child != nil {
		r.Child = *q.Child
	}
	var end int
	r.Offset, end, r.Count, err = b.at(r.Tx, r.Child)
	if err != nil {
		return r, err
	}
	if !q.Verify && !q.Fetch {
		hit, e := r.direct(ctx, a, t, b, end, q.AmountOnly)
		if e != nil {
			return r, e
		}
		if hit {
			return r, a.checkWorkbenchSelectedTarget(ctx, t)
		}
	}
	// A recovered source may live on another drive, be a rolling block or
	// arrive on demand. Offsets are valid only for the same serialized body.
	var body workbenchSourceBlock
	if q.Verify {
		saved, e := rawBodyCatalogReceipt(ctx, a.dataDir, t)
		if e != nil {
			return r, e
		}
		if saved != nil {
			_, body.view, err = readRawSegment(a.dataDir, t, saved)
			if err != nil {
				return r, err
			}
			body.storage = "gateway-raw-segment-v3"
		}
	}
	var hint nativeTableHint
	if body.view.Hash == "" {
		body, err = a.tableOpenBlock(ctx, t, false)
		if errors.Is(err, errTableMissing) {
			body, err = a.openSavedBitcoinTableBlock(ctx, t, &hint)
		}
		if errors.Is(err, errTableMissing) && q.Fetch {
			body, err = a.tableOpenBlock(ctx, t, true)
		}
	}
	if errors.Is(err, errTableMissing) {
		r.Source = "location_only"
		r.Verification = "location_only"
		r.Message = "The position is saved. Supply the block locally or request it from a connected provider."
		return r, a.checkWorkbenchSelectedTarget(ctx, t)
	}
	if err != nil {
		return r, err
	}
	if err = b.matches(t, body.view.verifiedRaw); err != nil {
		return r, err
	}
	if err = r.decode(bytes.NewReader(body.view.verifiedRaw), end, q.AmountOnly); err != nil {
		return r, err
	}
	if r.Tx >= len(body.view.Transactions) {
		return r, errLocatorDamage
	}
	tx := &body.view.Transactions[r.Tx]
	switch q.ID {
	case locatorTransactions:
		if tx.wireOffset != r.Offset || tx.TxID != r.Transaction.TxID || tx.Size != r.Length {
			return r, errLocatorDamage
		}
	case locatorInputs:
		if r.Child >= len(tx.Inputs) || tx.Inputs[r.Child].wireOffset != r.Offset {
			return r, errLocatorDamage
		}
	case locatorOutputs:
		if r.Child >= len(tx.Outputs) || tx.Outputs[r.Child].wireOffset != r.Offset {
			return r, errLocatorDamage
		}
	}
	if e := hint.confirm(a); e != nil {
		return r, e
	}
	r.Source = body.storage
	if r.Source == "" {
		r.Source = "temporary"
	}
	r.Verification = "body_checked"
	r.Message = "Checked the full block against its header, saved body digest and original row position."
	return r, a.checkWorkbenchSelectedTarget(ctx, t)
}
