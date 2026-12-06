package main

import (
	"context"
	"fmt"
	"net/url"
)

// A position pins an exact source inside one collection. It is independent
// of surrounding search coverage or later additions to the same pack.
type bLookupPosition struct {
	Height           int64
	Tx               int
	Hash, TxID, Unit string
}

func parseBLookupPosition(q url.Values) (*bLookupPosition, error) {
	if !q.Has("position_height") && !q.Has("position_tx") && !q.Has("position_hash") && !q.Has("position_txid") && !q.Has("position_unit") {
		return nil, nil
	}
	h, err := bBrowserNumber(q, "position_height", -1)
	if err != nil {
		return nil, err
	}
	tx, err := bBrowserNumber(q, "position_tx", -1)
	if err != nil {
		return nil, err
	}
	p := &bLookupPosition{Height: h, Tx: int(tx), Hash: q.Get("position_hash"), TxID: q.Get("position_txid"), Unit: q.Get("position_unit")}
	if !p.valid() || q.Has("distinct") || q.Has("field") || q.Has("value") || q.Has("from") || q.Has("to") ||
		!readableBTrackID(q.Get("index")) || !recipeStoreHashValid(q.Get("revision")) || !bLookupField.MatchString(q.Get("bottle")) {
		return nil, fmt.Errorf("choose one saved collection, its revision, and a complete transaction position without search filters")
	}
	return p, nil
}

func (p *bLookupPosition) valid() bool {
	return p.Height >= 0 && p.Height <= 2147483647 && p.Tx >= 0 && p.Tx < 100000 && recipeStoreHashValid(p.Hash) && recipeStoreHashValid(p.TxID) && recipeStoreHashValid(p.Unit)
}

func (a *app) lookupBPosition(ctx context.Context, e bTrackEntry, q bLookupQuery) (bLookupResult, error) {
	var empty bLookupResult
	p := q.Position
	if !p.valid() || q.Field != "" || q.Value != "" || q.Distinct != "" || q.TXIO {
		return empty, fmt.Errorf("invalid saved transaction position")
	}
	snapshot := indexDigest([]any{"b-lookup-position-v1", e.ID, e.Revision, q.Bottle, *p})
	if q.Snapshot != "" && snapshot != q.Snapshot {
		return empty, fmt.Errorf("saved position changed, restart from the first page")
	}
	total := 0
	matches := []bLookupMatch{}
	coverage, err := a.scanBLookup(ctx, e, p.Height, p.Height, func(h int64, slot *bTrackPackSlot, s *bTrackStore) error {
		if slot.BlockHash != p.Hash || slot.Unit != p.Unit {
			return fmt.Errorf("saved block or result changed, repeat the transaction search")
		}
		r, err := readBLookupResult(ctx, e, h, slot, s)
		if err != nil {
			return err
		}
		return visitBLookupSourceRows(ctx, q.Bottle, r, func(i, j int) error {
			tx := r.Transactions[j]
			if tx.Index != p.Tx {
				return nil
			}
			if tx.ID != p.TxID {
				return fmt.Errorf("saved transaction ID differs at block %d", h)
			}
			m, err := bLookupRowIdentity(r, i)
			if err != nil {
				return err
			}
			total++
			if total <= q.Offset || len(matches) >= q.Limit {
				return nil
			}
			value, ok := lookupScalar(r.Rows[i].Fields["value"])
			if !ok {
				return fmt.Errorf("invalid saved value at row %d", i)
			}
			m.Value, m.TxID, m.Unit = value, tx.ID, slot.Unit
			m.preview()
			matches = append(matches, m)
			return nil
		})
	})
	if err != nil {
		return empty, err
	}
	if coverage.Covered != 1 || total == 0 {
		return empty, fmt.Errorf("no verified saved rows at this position, repeat the transaction search")
	}
	coverage.Total, coverage.Matches, coverage.Snapshot, coverage.FieldPresent = total, matches, snapshot, true
	return coverage, ctx.Err()
}
