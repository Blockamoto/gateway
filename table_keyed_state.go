package main

// The only state operations a recipe can request are keep, put, delete
// and reject. The journal sees the resulting key edits and has no knowledge
// of Bitcoin validation rules, balances, or the meaning of a stored byte.
import (
	"context"
	"encoding/binary"
	"fmt"
	"math"

	"./internal/tableexpr"
)

const keyedPrefix = 16

type keyedRecord struct {
	height, tx uint32
	value      uint64
	data       []byte
}

func (record keyedRecord) encode() []byte {
	b := make([]byte, 0, keyedPrefix+len(record.data))
	b = binary.BigEndian.AppendUint32(b, record.height)
	b = binary.BigEndian.AppendUint32(b, record.tx)
	b = binary.BigEndian.AppendUint64(b, record.value)
	return append(b, record.data...)
}
func decodeKeyed(raw []byte, height int64) (keyedRecord, error) {
	if len(raw) < keyedPrefix || len(raw) > 1<<20 || int64(binary.BigEndian.Uint32(raw)) > height {
		return keyedRecord{}, errStateData
	}
	return keyedRecord{binary.BigEndian.Uint32(raw), binary.BigEndian.Uint32(raw[4:]), binary.BigEndian.Uint64(raw[8:]), raw[keyedPrefix:]}, nil
}
func addStateValue(sum *uint64, n uint64) error {
	if n > math.MaxUint64-*sum {
		return tableexpr.ErrBounds
	}
	*sum += n
	return nil
}

func (t *stateTransition) exposeState(r *indexRows) {
	r.V[kvTotal] = t.frame.Total
	r.V[kvRows] = t.frame.Rows
}

func (t *stateTransition) applyRule(r *indexRows, rule *keyRule, id string, input bool) error {
	spec := r.program.keyed
	k, e := spec.keyAt(r, rule, id)
	if e != nil || k == "" {
		return e
	}
	raw, e := t.batch.read(k)
	if e != nil {
		return e
	}
	t.exposeState(r)
	r.V[kvExists], r.V[kvOld], r.V[kvOldHeight], r.V[kvOldTx], r.V[kvOldReward], r.V[rvAge] = 0, 0, 0, 0, 0, 0
	var old keyedRecord
	if raw != nil {
		old, e = decodeKeyed(raw, t.frame.Height)
		if e != nil {
			return e
		}
		r.V[kvExists], r.V[kvOld], r.V[kvOldHeight], r.V[kvOldTx] = 1, old.value, uint64(old.height), uint64(old.tx)
		if old.tx == 0 {
			r.V[kvOldReward] = 1
		}
		r.V[rvAge] = uint64(t.frame.Height) - uint64(old.height)
		if input {
			if e = addStateValue(&r.V[rvSpent], old.value); e != nil {
				return e
			}
		}
	}
	action := rule.action(&r.Row)
	if r.Err != nil {
		return r.Err
	}
	var next []byte
	if old.value > t.frame.Total {
		return errStateData
	}
	total := t.frame.Total - old.value
	switch action {
	case actionSkip:
		return nil
	case actionReject:
		return fmt.Errorf("recipe rejected this event")
	case actionErase:
		if raw == nil {
			return fmt.Errorf("cannot remove a missing key")
		}
	case actionWrite:
		n, at, size := rule.value(&r.Row), rule.start(&r.Row), rule.length(&r.Row)
		if r.Err != nil || at > uint64(len(r.Raw)) || size > uint64(len(r.Raw))-at || size > 1<<20-keyedPrefix || r.V[rvTxIndex] > math.MaxUint32 {
			return tableexpr.ErrBounds
		}
		if e = addStateValue(&total, n); e != nil {
			return e
		}
		next = keyedRecord{uint32(t.frame.Height), uint32(r.V[rvTxIndex]), n, r.Raw[at : at+size]}.encode()
	default:
		return fmt.Errorf("action must return skip, write, erase or reject")
	}
	if e = t.set(k, raw, next); e != nil {
		return e
	}
	t.frame.Total = total
	return nil
}

// This path gets only checked events and the private batch for the selected
// recipe revision. It has no dependency on another index or saved result.
func (batch *stateBatch) keyedProjection(ctx context.Context, b *blockView) (tableProjection, error) {
	var s tableProjection
	prog := batch.program
	if prog == nil || prog.keyed == nil || batch.head.Policy != prog.keyedPolicy(batch.head.Policy.Depth) || len(b.Transactions) == 0 {
		return s, errStateData
	}
	spec := prog.keyed
	t, e := batch.begin(b.Height, b.Hash, b.PreviousBlockHash)
	if e != nil {
		return s, e
	}
	r := beginIndex(b, prog)
	if e = r.bindStateBlock(b); e != nil {
		return s, e
	}
	s.transaction = func(tx *transactionView) error {
		if tx.Coinbase != (tx.Index == 0) {
			return errStateData
		}
		r.tx(tx)
		r.V[rvSpent], r.V[rvCreated] = 0, 0
		return ctx.Err()
	}
	if spec.input != nil {
		s.input = func(tx *transactionView, i int, in *inputView) error {
			r.input(i, in)
			if e := t.applyRule(r, spec.input, in.PrevTxID, true); e != nil {
				return fmt.Errorf("transaction %d input %d: %w", tx.Index, i, e)
			}
			r.V[rvPriorInput] += uint64(in.wireBytes)
			return nil
		}
	}
	s.output = func(tx *transactionView, i int, out *outputView) error {
		r.output(i, out)
		if r.Err != nil {
			return r.Err
		}
		if e := addStateValue(&r.V[rvCreated], out.ValueSats); e != nil {
			return e
		}
		if e := t.applyRule(r, spec.output, tx.TxID, false); e != nil {
			return fmt.Errorf("transaction %d output %d: %w", tx.Index, i, e)
		}
		r.V[rvPriorOutput] += uint64(out.wireBytes)
		return nil
	}
	s.endTx = func(tx *transactionView) error {
		t.exposeState(r)
		if spec.txCheck(&r.Row) == 0 || r.Err != nil {
			return fmt.Errorf("transaction %d failed its recipe check", tx.Index)
		}
		if tx.Coinbase {
			r.V[kvReward] = r.V[rvCreated]
		} else {
			if e := addStateValue(&r.V[kvInputs], r.V[rvSpent]); e != nil {
				return e
			}
			if e := addStateValue(&r.V[kvOutputs], r.V[rvCreated]); e != nil {
				return e
			}
		}
		r.V[rvTxBefore] += uint64(tx.Size)
		return nil
	}
	s.finish = func() error {
		t.exposeState(r)
		if spec.blockCheck(&r.Row) == 0 || r.Err != nil {
			return fmt.Errorf("block failed its recipe check")
		}
		return t.finish()
	}
	return s, nil
}
func (batch *stateBatch) stateProjection(ctx context.Context, b *blockView) (tableProjection, error) {
	if batch.program != nil && batch.program.keyed != nil {
		return batch.keyedProjection(ctx, b)
	}
	return batch.coinProjection(ctx, b)
}
