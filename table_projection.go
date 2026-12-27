package main

import (
	"context"
	"fmt"
)

// A projection consumes the original Bitcoin hierarchy in wire order. It can
// choose a different physical representation (columns, positions, keys, or
// current state). No sink owns acquisition, ordering, or raw block retention.
// Callers stage a bounded group privately and publish only completed results.
type tableProjection struct {
	transaction func(*transactionView) error
	input       func(*transactionView, int, *inputView) error
	output      func(*transactionView, int, *outputView) error
	endTx       func(*transactionView) error
	finish      func() error
	failure     *error
}

// One dispatch per requested row. Skip an entire child collection if no
// selected field needs it. Shared producers still get exactly one end event.
func projectTableRows(ctx context.Context, b *blockView, sinks ...tableProjection) error {
	var inputs, outputs, ends []tableProjection
	for _, s := range sinks {
		if s.input != nil {
			inputs = append(inputs, s)
		}
		if s.output != nil {
			outputs = append(outputs, s)
		}
		if s.endTx != nil {
			ends = append(ends, s)
		}
	}
	for i := range b.Transactions {
		if e := ctx.Err(); e != nil {
			return e
		}
		tx := &b.Transactions[i]
		if tx.Index != i {
			return fmt.Errorf("invalid transaction order at block %d", b.Height)
		}
		for _, s := range sinks {
			if s.transaction != nil {
				if e := s.transaction(tx); e != nil {
					if s.failure != nil {
						*s.failure = e
					}
					return e
				}
			}
		}
		if len(inputs) > 0 {
			for j := range tx.Inputs {
				if j&255 == 0 && ctx.Err() != nil {
					return ctx.Err()
				}
				for _, s := range inputs {
					if e := s.input(tx, j, &tx.Inputs[j]); e != nil {
						if s.failure != nil {
							*s.failure = e
						}
						return e
					}
				}
			}
		}
		if len(outputs) > 0 {
			for j := range tx.Outputs {
				if j&255 == 0 && ctx.Err() != nil {
					return ctx.Err()
				}
				for _, s := range outputs {
					if e := s.output(tx, j, &tx.Outputs[j]); e != nil {
						if s.failure != nil {
							*s.failure = e
						}
						return e
					}
				}
			}
		}
		for _, s := range ends {
			if e := s.endTx(tx); e != nil {
				if s.failure != nil {
					*s.failure = e
				}
				return e
			}
		}
	}
	for _, s := range sinks {
		if s.finish != nil {
			if e := s.finish(); e != nil {
				if s.failure != nil {
					*s.failure = e
				}
				return e
			}
		}
	}
	return ctx.Err()
}
