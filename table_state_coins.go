package main

// The outpoint storage adapter. The compiled fields choose keys, retained
// values and spend conditions. Order, undo and atomicity belong to Table.
import (
	"./internal/tableexpr"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"slices"
)

const coinTrack = "state.utxo"

func (t fieldRunTrack) coinPolicy() statePolicy {
	depth := utxoRecoveryTransitions
	if t.NoUndo {
		depth = 0
	}
	if t.UndoLimit != nil {
		depth = *t.UndoLimit
	}
	return statePolicy{ID: coinTrack, KeyBytes: 36, Depth: depth, Amounts: t.Amounts, Scripts: t.Scripts}
}
func coinKey(id string, n uint32) (string, error) { return outpointKey(id, n) }
func outpointKey(id string, n uint32) (string, error) {
	var key [36]byte
	if len(id) != 64 {
		return "", errStateData
	}
	if _, e := hex.Decode(key[:32], []byte(id)); e != nil {
		return "", errStateData
	}
	// Bitcoin's wire hash followed by a numeric-sort output number. The
	// iterator can stream a Core-compatible coin digest without re-sorting.
	slices.Reverse(key[:32])
	binary.BigEndian.PutUint32(key[32:], n)
	return string(key[:]), nil
}

type currentCoin struct {
	Height int64
	Tx     int
	Amount uint64
	Script []byte
}

func (c currentCoin) encode(p statePolicy) []byte {
	if p.positionsOnly() {
		p.Amounts, p.Scripts = false, false
	}
	n := 6
	if p.Amounts {
		n += 8
	}
	if p.Scripts {
		n += len(c.Script)
	}
	data := make([]byte, 6, n)
	binary.LittleEndian.PutUint32(data, uint32(c.Height))
	binary.LittleEndian.PutUint16(data[4:], uint16(c.Tx))
	if p.Amounts {
		data = binary.LittleEndian.AppendUint64(data, c.Amount)
	}
	if p.Scripts {
		data = append(data, c.Script...)
	}
	return data
}
func decodeCurrentCoin(p statePolicy, d []byte, height int64) (currentCoin, error) {
	var c currentCoin
	if len(d) < 6 {
		return c, errStateData
	}
	c.Height = int64(binary.LittleEndian.Uint32(d))
	c.Tx = int(binary.LittleEndian.Uint16(d[4:]))
	d = d[6:]
	if c.Height < 1 || c.Height > height {
		return c, errStateData
	}
	if p.positionsOnly() {
		if len(d) != 0 {
			return c, errStateData
		}
		return c, nil
	}
	if p.Amounts {
		if len(d) < 8 {
			return c, errStateData
		}
		c.Amount = binary.LittleEndian.Uint64(d)
		if c.Amount > utxoMaxMoney {
			return c, errStateData
		}
		d = d[8:]
	}
	if p.Scripts {
		if !bitcoinOutputEligible(c.Height, d) {
			return c, errStateData
		}
		c.Script = d
	} else if len(d) != 0 {
		return c, errStateData
	}
	return c, nil
}

func (batch *stateBatch) previousCoin(ctx context.Context, k string, data []byte, height int64) (currentCoin, error) {
	p := batch.head.Policy
	coin, e := decodeCurrentCoin(p, data, height)
	if e != nil || !p.positionsOnly() {
		return coin, e
	}
	if amount, ok := batch.amounts[k]; ok {
		coin.Amount = amount
		return coin, nil
	}
	if batch.source == nil || len(k) != 36 {
		return coin, errStateData
	}
	coin.Amount, e = batch.source.amount(ctx, coin, binary.BigEndian.Uint32([]byte(k[32:])))
	if coin.Amount > utxoMaxMoney {
		return coin, errStateData
	}
	return coin, e
}

func (batch *stateBatch) coins(b *blockView) (tableProjection, error) {
	return batch.coinProjection(context.Background(), b)
}

func (batch *stateBatch) coinProjection(ctx context.Context, b *blockView) (tableProjection, error) {
	return batch.orderedCoinProjection(ctx, b, b.verifiedRaw)
}
func (batch *stateBatch) orderedCoinProjection(ctx context.Context, b *blockView, scripts []byte) (tableProjection, error) {
	var s tableProjection
	p := batch.head.Policy
	t, e := batch.begin(b.Height, b.Hash, b.PreviousBlockHash)
	if e != nil {
		return s, e
	}
	if len(b.Transactions) == 0 {
		return s, errStateData
	}
	// Each input except the coinbase can retire a row. Each output can
	// add one. Eligibility and ordering are still checked for every row.
	rows := b.InputCount + b.OutputCount - 1
	t.reserve(rows)
	q := batch.readQueue(ctx, rows)
	plan := batch.program
	if plan == nil {
		plan = reviewedPrograms[coinTrack]
	}
	if plan == nil || plan.id != coinTrack {
		return s, errStateData
	}
	r := beginIndex(b, plan)
	r.Raw = scripts
	// The ordered lookup queue flushes after row traversal. These formula
	// bindings cannot refer to a later mutation of the projection's cursor.
	var checks tableexpr.Row
	var ins, outs, reward, fees uint64
	s.transaction = func(tx *transactionView) error {
		if tx.Coinbase != (tx.Index == 0) || tx.Index < 0 || tx.Index >= 1<<16 || len(tx.Inputs) == 0 || len(tx.Outputs) == 0 || tx.Coinbase && len(tx.Inputs) != 1 {
			return fmt.Errorf("unexpected transaction structure at block %d", b.Height)
		}
		r.tx(tx)
		outs = 0
		return nil
	}
	s.input = func(tx *transactionView, i int, in *inputView) error {
		if in.Coinbase != tx.Coinbase || in.N != i {
			return errStateData
		}
		r.input(i, in)
		spending := plan.spend(&r.Row) != 0
		if plan.timeline && spending == tx.Coinbase {
			return errTimelineResult
		}
		if !spending || r.Err != nil {
			r.V[rvPriorInput] += uint64(in.wireBytes)
			return r.Err
		}
		prev, e := r.uint32(plan.previous)
		if e != nil {
			return e
		}
		r.V[rvPriorInput] += uint64(in.wireBytes)
		if plan.timeline && prev != in.PrevVout {
			return errTimelineResult
		}
		k, e := coinKey(in.PrevTxID, prev)
		if e != nil {
			return e
		}
		return q.add(k, func(v []byte) error {
			if v == nil {
				return fmt.Errorf("transaction %d input %d has no live previous output or spends it twice", tx.Index, i)
			}
			old, e := batch.previousCoin(ctx, k, v, b.Height)
			if e != nil {
				return e
			}
			checks.V[rvReward] = 0
			if old.Tx == 0 {
				checks.V[rvReward] = 1
			}
			checks.V[rvAge] = uint64(b.Height - old.Height)
			allowed := plan.allowed(&checks)
			if checks.Err != nil {
				return checks.Err
			}
			if plan.timeline && (allowed != 0) != (old.Tx != 0 || b.Height-old.Height >= 100) {
				return errTimelineResult
			}
			if allowed == 0 {
				return fmt.Errorf("immature coinbase in transaction %d, input %d", tx.Index, i)
			}
			if old.Amount > utxoMaxMoney-ins || old.Amount > t.frame.Total {
				return fmt.Errorf("invalid previous amount in transaction %d", tx.Index)
			}
			ins += old.Amount
			t.frame.Total -= old.Amount
			delete(batch.amounts, k)
			return t.set(k, v, nil)
		})
	}
	s.output = func(tx *transactionView, i int, out *outputView) error {
		r.output(i, out)
		amount := plan.value(&r.Row)
		if r.Err != nil {
			return r.Err
		}
		if out.N != i || amount > utxoMaxMoney-outs || len(out.ScriptPubKey)%2 != 0 {
			return fmt.Errorf("invalid output or amount in transaction %d", tx.Index)
		}
		outs += amount
		keep := plan.include(&r.Row) != 0
		if plan.timeline {
			length := len(out.ScriptPubKey) / 2
			if out.scriptOffset < 0 || out.scriptOffset > len(r.Raw)-length || amount != out.ValueSats || keep != bitcoinOutputEligible(b.Height, r.Raw[out.scriptOffset:out.scriptOffset+length]) {
				return errTimelineResult
			}
		}
		if !keep || r.Err != nil {
			r.V[rvPriorOutput] += uint64(out.wireBytes)
			return r.Err
		}
		number, e := r.uint32(plan.number)
		if e != nil {
			return e
		}
		at, length := plan.scriptAt(&r.Row), plan.scriptLen(&r.Row)
		r.V[rvPriorOutput] += uint64(out.wireBytes)
		if r.Err != nil || at > uint64(len(r.Raw)) || length > uint64(len(r.Raw))-at {
			return tableexpr.ErrBounds
		}
		if plan.timeline && (number != uint32(i) || at != uint64(out.scriptOffset) || length != uint64(len(out.ScriptPubKey)/2)) {
			return errTimelineResult
		}
		script := r.Raw[at : at+length]
		if b.Height == 0 || p.Scripts && !bitcoinOutputEligible(b.Height, script) {
			return errStateData
		}
		k, e := coinKey(tx.TxID, number)
		if e != nil {
			return e
		}
		return q.add(k, func(old []byte) error {
			if old != nil {
				prior, e := batch.previousCoin(ctx, k, old, b.Height)
				if e != nil {
					return e
				}
				h, ok := bip30ReplacementHeight(prior.Height)
				if !ok || !tx.Coinbase || prior.Tx != 0 || h != b.Height || !bitcoinBIP30Repeat(b.Height, b.Hash) || prior.Amount > t.frame.Total {
					return fmt.Errorf("a live outpoint would be overwritten at transaction %d, output %d", tx.Index, i)
				}
				t.frame.Total -= prior.Amount
			}
			// A miner's fees may be credited before the inputs are debited. Check
			// the aggregate bound at the end of the block, after processing all fees.
			if p.Amounts {
				t.frame.Total += amount
			}
			if p.positionsOnly() {
				if batch.amounts == nil {
					batch.amounts = make(map[string]uint64)
				}
				batch.amounts[k] = amount
			}
			coin := currentCoin{b.Height, tx.Index, amount, script}
			return t.set(k, old, coin.encode(p))
		})
	}
	s.endTx = func(tx *transactionView) error {
		r.V[rvTxBefore] += uint64(tx.Size)
		if tx.Coinbase {
			reward = outs
			return nil
		}
		if !p.Amounts {
			return nil
		}
		// Output totals are known as soon as the row is visited. Input
		// totals are known only after its queued lookups have been applied.
		total := outs
		return q.add("", func([]byte) error {
			checks.V[rvSpent], checks.V[rvCreated] = ins, total
			balanced := plan.balanced(&checks)
			if checks.Err != nil {
				return checks.Err
			}
			if plan.timeline && (balanced != 0) != (total <= ins) {
				return errTimelineResult
			}
			if balanced == 0 || total > ins || ins-total > utxoMaxMoney-fees {
				return fmt.Errorf("transaction %d spends more than its inputs or exceeds the fee limit", tx.Index)
			}
			fees += ins - total
			ins = 0
			return nil
		})
	}
	s.finish = func() error {
		if e := q.flush(); e != nil {
			return e
		}
		if p.Amounts && (reward > subsidyAtHeight(b.Height)+fees || t.frame.Total > utxoMaxMoney) {
			return fmt.Errorf("invalid block reward or unspent total")
		}
		return t.finish()
	}
	return s, nil
}
