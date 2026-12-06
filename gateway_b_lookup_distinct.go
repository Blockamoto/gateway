package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
)

const bDistinctTransaction = "transaction"

var errBLookupDistinct = errors.New("use distinct=transaction with @source_txid and one exact lowercase transaction ID")

func (q bLookupQuery) validDistinct() bool {
	return q.Distinct == bDistinctTransaction && q.Field == bSourceTxID && !q.List && !q.TXIO && recipeStoreHashValid(q.Value)
}

// Separate both the disposable index and snapshot namespace. The slash is
// forbidden in user field names. Existing row-mode identities stay unchanged.
func (q bLookupQuery) indexField() string {
	if q.Distinct == bDistinctTransaction {
		return bSourceTxID + "/transaction"
	}
	return q.Field
}

// Transactions is an ordered, possibly sparse inventory. Its slice offset is
// not the Bitcoin transaction index. Validate every contributing row, even
// repeated ones, before accepting a distinct transaction or its saved rows.
// Never consult the collected message's own "txid" field.
func visitBLookupSourceRows(ctx context.Context, bottle string, r bTrackResult, visit func(int, int) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	invalid := fmt.Errorf("invalid source transaction inventory at height %d", r.Height)
	size := r.TransactionCount
	if size == 0 {
		size = len(r.Transactions)
	}
	if size < len(r.Transactions) || size > 100000 {
		return invalid
	}
	byIndex := make(map[int]int, len(r.Transactions))

	last := -1
	for i, tx := range r.Transactions {
		if err := ctx.Err(); err != nil {
			return err
		}
		if tx.Index <= last || tx.Index >= size || !recipeStoreHashValid(tx.ID) || tx.Inputs < 1 || tx.Outputs < 1 {
			return invalid
		}
		last = tx.Index
		byIndex[tx.Index] = i
	}
	encoded := strconv.Quote(bottle)
	for i, row := range r.Rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		if row.Tx == nil || string(row.Fields["bottle"]) != encoded {
			continue
		}
		j, ok := byIndex[*row.Tx]
		if !ok {
			return invalid
		}
		tx := r.Transactions[j]
		if row.Input != nil && (*row.Input < 0 || *row.Input >= tx.Inputs || row.Output != nil) || row.Output != nil && (*row.Output < 0 || *row.Output >= tx.Outputs) || row.Item != nil && row.Input == nil {
			return invalid
		}
		if id := row.Fields["txid"]; len(id) != 0 && string(id) != "null" {
			if len(id) != 66 || id[0] != '"' || id[65] != '"' || string(id[1:65]) != tx.ID {
				return invalid
			}
		}
		if err := visit(i, j); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func visitBLookupTransactions(ctx context.Context, bottle string, r bTrackResult, visit func(bLookupMatch) error) error {
	if len(r.Transactions) > 100000 {
		return fmt.Errorf("invalid source transaction count at height %d", r.Height)
	}
	first := make([]int, len(r.Transactions))
	if err := visitBLookupSourceRows(ctx, bottle, r, func(i, j int) error {
		if first[j] == 0 {
			first[j] = i + 1
		}
		return nil
	}); err != nil {
		return err
	}
	for i, n := range first {
		if n == 0 {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		tx := r.Transactions[i]
		if err := visit(bLookupMatch{Height: r.Height, Hash: r.Hash, Row: n - 1, TxIndex: r.Rows[n-1].Tx, TxID: tx.ID, Value: tx.ID}); err != nil {
			return err
		}
	}
	return ctx.Err()
}
