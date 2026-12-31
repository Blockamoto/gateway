package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
)

// State is an access path over the checked Transactions prefix. Its only
// payload is six bytes (creation height, transaction ordinal). The output
// number is already in the key. Never synthesize a missing value or script.
func (b *transactionsBook) commonThrough() int64 {
	end := int64(-1)
	for _, r := range b.Spends.Pieces {
		if r.Owner != "" {
			continue
		}
		if r.From != end+1 {
			break
		}
		end = r.To
	}
	for _, role := range []byte{outputValue, outputScript} {
		last := int64(-1)
		for {
			next := last
			for i := range b.Columns {
				h := &b.Columns[i]
				// Rolling data can serve a point read while present, but it cannot
				// promise continuous coverage for the live set after its next slide.
				if h.transactionColumns() && h.Plan.From <= last+1 && h.Through > next && outputColumnRoles(h.Plan.Fields)&role != 0 {
					next = h.Through
				}
			}
			if next == last {
				break
			}
			last = next
		}
		end = min(end, last)
	}
	return end
}

var errIncompleteTransactions = errors.New("Chain State needs continuous Spends, Value and Locking Script coverage from genesis. Restore the missing fields under Transactions")

// A page is ordered by outpoint. Multiple outputs of the same transaction
// often appear together. Hold at most the current pair of checked column
// chunks and one position group, and drop them at the end of this request.
// Never reuse data across folder changes, writes or separate HTTP requests.
type chainStateRows struct {
	pin       tableStorePin
	undo      undoColumnView
	directory transactionCache
	chunks    [2]struct {
		plan *tableSegmentHead
		set  *bitcoinFieldSet
	}
	transactions *locatorHead
	group        locatorBlock
	height       int64
	tx           int
	id           string
}

func (r *chainStateRows) fields(ctx context.Context, row *outputRow) error {
	p := r.pin
	var budget int64 = 256 << 20
	for i := range p.book.Columns {
		h := &p.book.Columns[i]
		if !h.transactionColumns() || row.Height < h.Plan.From || row.Height > h.Through {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		p.live = h.Live != ""
		ref, err := r.directory.at(ctx, h, p, row.Height)
		if err != nil {
			return err
		}
		budget -= ref.Bytes
		if budget < 0 {
			return fmt.Errorf("overlapping output ranges exceed the local read budget")
		}
		slot := &r.chunks[0]
		if outputColumnRoles(h.Plan.Fields) == outputScript {
			slot = &r.chunks[1]
		}
		if slot.plan != h || slot.set == nil || slot.set.meta.From != ref.From || slot.set.meta.To < row.Height {
			slot.plan, slot.set = nil, nil
			set, err := r.undo.open(ctx, p, h, ref)
			if err != nil {
				return err
			}
			if _, err = set.verifyLocked(ctx, p.app); err != nil {
				return err
			}
			slot.plan, slot.set = h, set
		}
		if err = row.column(slot.set); err != nil {
			return err
		}
	}
	return nil
}

func (p tableStorePin) hydrate(ctx context.Context, v blockHashLookup, m *coinLookup, c *currentCoin) error {
	return (&chainStateRows{pin: p}).hydrate(ctx, v, m, c)
}

func (r *chainStateRows) hydrate(ctx context.Context, v blockHashLookup, m *coinLookup, c *currentCoin) error {
	p := r.pin
	if p.book == nil {
		return errIncompleteTransactions
	}
	row := outputRow{Height: c.Height, Tx: c.Tx, Vout: int(m.Vout), TxID: m.TxID}
	if err := r.fields(ctx, &row); err != nil {
		return err
	}
	if row.Value == nil || row.Script == nil || row.excluded || *row.Value > utxoMaxMoney {
		return errTableSegmentDamage
	}
	script, e := hex.DecodeString(*row.Script)
	if e != nil || !bitcoinOutputEligible(c.Height, script) {
		return errTableSegmentDamage
	}
	// Check the link to this exact occurrence. In particular the two
	// historical duplicate coinbase IDs do not identify a unique height.
	target, e := v.at(c.Height)
	if e != nil || !target.LocalHeader {
		return errLocatorStale
	}
	if r.height != c.Height || r.group.transactions == 0 {
		group, e := p.book.Spends.position(ctx, p, target)
		if e != nil {
			return e
		}
		if group.hash != target.HashRaw {
			return errLocatorDamage
		}
		r.group, r.height, r.id = group, c.Height, ""
	}
	group := &r.group
	d := group.outputs
	if d.compact() {
		if c.Tx < 0 || c.Tx >= group.transactions || len(d.keys) != 4*group.transactions ||
			group.transactions != row.txCount || d.count != row.outputCount {
			return errLocatorDamage
		}
		// A four-byte hint narrows the search. Only a full transaction
		// key at this height and ordinal identifies the output.
		if r.transactions == nil {
			tx, e := readLocatorHead(p, locatorTransactions)
			if e != nil {
				return e
			}
			r.transactions = &tx
		}
		if r.id == "" || r.tx != c.Tx {
			id, e := r.transactions.reverseTransaction(ctx, p, target, c.Tx, d.keys[c.Tx*4:][:4])
			if e != nil {
				return e
			}
			r.id, r.tx = id, c.Tx
		}
		if r.id != m.TxID {
			return errLocatorDamage
		}
	} else {
		index, count, id, e := d.at(c.Tx, int(m.Vout))
		if e != nil || id != m.TxID || index != row.Row || count != row.children {
			return errLocatorDamage
		}
	}
	c.Amount = *row.Value
	c.Script = script
	return nil
}

func (p tableStorePin) checkSecondary(ctx context.Context, h stateHead, v blockHashLookup) error {
	if !h.Policy.positionsOnly() {
		return nil
	}
	if p.book == nil || p.book.commonThrough() < h.tip().Height {
		return errIncompleteTransactions
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	// Check at the saved frame, not an unrelated or later incomplete tip.
	at, e := v.at(h.tip().Height)
	if e != nil || !at.LocalHeader || at.HashDisplay != h.tip().Hash {
		return errLocatorStale
	}
	group, e := p.book.Spends.position(ctx, p, at)
	if e != nil {
		return e
	}
	if group.hash != at.HashRaw || group.outputs.count == 0 {
		return fmt.Errorf("%w at block %d", errIncompleteTransactions, at.Height)
	}
	return nil
}
