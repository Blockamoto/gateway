package main

// The Bitcoin-specific rule. It only decides what state a transaction
// creates or retires. The Table engine owns order, undo and persistence.
import (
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
	return statePolicy{ID: coinTrack, KeyBytes: 36, Depth: depth, Amounts: t.Amounts, Scripts: t.Scripts}
}
func coinKey(id string, n uint32) (string, error) {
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

func (batch *stateBatch) coins(b *blockView) (tableProjection, error) {
	return batch.coinProjection(context.Background(), b)
}

func (batch *stateBatch) coinProjection(ctx context.Context, b *blockView) (tableProjection, error) {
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
	var ins, outs, reward, fees uint64
	s.transaction = func(tx *transactionView) error {
		if tx.Coinbase != (tx.Index == 0) || tx.Index < 0 || tx.Index >= 1<<16 || len(tx.Inputs) == 0 || len(tx.Outputs) == 0 || tx.Coinbase && len(tx.Inputs) != 1 {
			return fmt.Errorf("unexpected transaction structure at block %d", b.Height)
		}
		outs = 0
		return nil
	}
	s.input = func(tx *transactionView, i int, in *inputView) error {
		if in.Coinbase != tx.Coinbase || in.N != i {
			return errStateData
		}
		if tx.Coinbase {
			return nil
		}
		k, e := coinKey(in.PrevTxID, in.PrevVout)
		if e != nil {
			return e
		}
		return q.add(k, func(v []byte) error {
			if v == nil {
				return fmt.Errorf("transaction %d input %d has no live previous output or spends it twice", tx.Index, i)
			}
			old, e := decodeCurrentCoin(p, v, b.Height)
			if e != nil {
				return e
			}
			if old.Tx == 0 && b.Height-old.Height < 100 {
				return fmt.Errorf("immature coinbase in transaction %d, input %d", tx.Index, i)
			}
			if old.Amount > utxoMaxMoney-ins || old.Amount > t.frame.Total {
				return fmt.Errorf("invalid previous amount in transaction %d", tx.Index)
			}
			ins += old.Amount
			t.frame.Total -= old.Amount
			return t.set(k, v, nil)
		})
	}
	s.output = func(tx *transactionView, i int, out *outputView) error {
		if out.N != i || out.ValueSats > utxoMaxMoney-outs {
			return fmt.Errorf("invalid output or amount in transaction %d", tx.Index)
		}
		outs += out.ValueSats
		at, length := out.scriptOffset, len(out.ScriptPubKey)/2
		if at < 0 || at > len(b.verifiedRaw)-length || len(out.ScriptPubKey)%2 != 0 {
			return errStateData
		}
		script := b.verifiedRaw[at : at+length]
		if !bitcoinOutputEligible(b.Height, script) {
			return nil
		}
		k, e := coinKey(tx.TxID, uint32(i))
		if e != nil {
			return e
		}
		return q.add(k, func(old []byte) error {
			if old != nil {
				prior, e := decodeCurrentCoin(p, old, b.Height)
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
				t.frame.Total += out.ValueSats
			}
			coin := currentCoin{b.Height, tx.Index, out.ValueSats, script}
			return t.set(k, old, coin.encode(p))
		})
	}
	s.endTx = func(tx *transactionView) error {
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
			if total > ins || ins-total > utxoMaxMoney-fees {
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
