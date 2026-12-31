package main

// The recovery base is an actual checkpoint, independent of both the
// configured Undo limit and the creation date of an output. Materialise that
// checkpoint in memory only. Never rewind or mutate the user's live set.
import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"

	"./internal/leveldb/opt"
	"./internal/tableexpr"
)

const historyQuestion = `OPTION_BOOL("prune_spent","Prune spent output history?",false)`
const historyFunction = `KEEP_SPENT(prune, spent) = !prune || !spent`
const historyField = `KEEP_SPENT(OPTION("prune_spent"),removed)`

// Bind the same option and custom function that a blank event recipe can
// declare. Only the engine can supply the protected set and publish files.
func historyChoice(enable bool) (indexOption, bool, error) {
	d, opts, e := indexOptionSource(streamDefinition{
		Functions: []string{historyQuestion, historyFunction}, Answers: optionAnswers{"prune_spent": enable},
		Fields: map[string]string{"retain": historyField},
	})
	if e != nil || len(opts) != 1 {
		return indexOption{}, false, errStateData
	}
	lib, e := tableexpr.New(d.Functions)
	if e != nil {
		return indexOption{}, false, e
	}
	keep, e := lib.Compile(d.Fields["retain"], map[string]int{"removed": kvRemoved})
	if e != nil {
		return indexOption{}, false, e
	}
	var row tableexpr.Row
	if keep(&row) == 0 || row.Err != nil {
		return indexOption{}, false, errStateData
	}
	row.V[kvRemoved] = 1
	prune := keep(&row) == 0
	return opts[0], prune, row.Err
}

var errHistoryWaiting = errors.New("finish building Spends, Value, Locking Script and Chain State through the same block before pruning")
var errHistoryLayout = errors.New("pruning requires one continuous copy of each native Transactions field. Keep the current history until overlapping or mixed plans are separated")

// Each checkpoint pin identifies one output position. Keys, transaction
// IDs, amounts and scripts are never copied into a new persistent store.
type historyPlan struct {
	identities                                historyIdentities
	base                                      stateFrame
	pins                                      [][]uint64
	touched                                   []byte
	separate                                  map[int64]*historyPositions
	protected, total, spent, previous, values uint64
}

type historyPositions struct {
	shape [32]byte
	gaps  []byte
}

func prepareHistory(ctx context.Context, db *tableStateDB, h stateHead) (*historyPlan, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if db == nil || len(h.Frames) == 0 || !h.Policy.positionsOnly() {
		return nil, errHistoryWaiting
	}
	b, e := newStateBatch(db.db, h, h.Policy)
	if e != nil {
		return nil, e
	}
	for len(b.head.Frames) > 1 {
		if e = b.rewind(ctx); e != nil {
			return nil, e
		}
		if len(b.dirty) > 24_000_000 {
			return nil, errors.New("the saved changes exceed the in-memory pruning budget. Full history is intact")
		}
	}
	base := b.head.tip()
	if base.Height < 0 || base.Height > 16_000_000 || base.Rows > 500_000_000 {
		return nil, errStateData
	}
	plan := &historyPlan{base: base, pins: make([][]uint64, int(base.Height)+1), touched: make([]byte, int(base.Height)+1), separate: make(map[int64]*historyPositions)}
	var rows uint64
	pin := func(k, raw []byte) error {
		coin, e := decodeCurrentCoin(h.Policy, raw, base.Height)
		if e != nil || len(k) != 36 || rows >= base.Rows {
			return errStateData
		}
		v := uint64(coin.Tx)<<32 | uint64(binary.BigEndian.Uint32(k[32:]))
		var display [32]byte
		copy(display[:], k[:32])
		slices.Reverse(display[:])
		plan.identities.add(display[:], coin.Height, v)
		plan.pins[coin.Height] = append(plan.pins[coin.Height], v)
		rows++
		return nil
	}
	iter := db.db.NewIterator(nil, &opt.ReadOptions{Strict: opt.StrictAll, DontFillCache: true, NoSeekCompaction: true})
	defer iter.Release()
	var current uint64
	for iter.Next() {
		k := iter.Key()
		if len(k) != 36 {
			continue
		}
		current++
		if current&4095 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if _, replaced := b.dirty[string(k)]; replaced {
			continue
		}
		if e = pin(k, iter.Value()); e != nil {
			return nil, e
		}
	}
	if e = iter.Error(); e != nil {
		return nil, e
	}
	for key, edit := range b.dirty {
		if edit.value != nil {
			if e = pin([]byte(key), edit.value); e != nil {
				return nil, e
			}
		}
	}
	if rows != base.Rows || current != h.tip().Rows {
		return nil, errStateData
	}
	for _, list := range plan.pins {
		slices.Sort(list)
	}
	return plan, nil
}

// The script lane decides eligibility, including genesis, unspendable
// scripts and the historical repeated coinbases. If the two fields were
// indexed separately, hold a temporary mask until Value has corroborated
// the exact transaction and output boundaries.
func (p *historyPlan) selectGaps(ctx context.Context, s *bitcoinFieldSet) (bool, error) {
	roles := outputColumnRoles(s.meta.Fields)
	hasScript, hasValue := roles&outputScript != 0, roles&outputValue != 0
	changed := false
	for i, block := range s.headers {
		if e := ctx.Err(); e != nil {
			return false, e
		}
		n := s.meta.From + int64(i)
		if n > p.base.Height {
			break
		}
		if p.touched[n]&roles != 0 {
			return false, errHistoryLayout
		}
		p.touched[n] |= roles
		pins := p.pins[n]
		pos := p.separate[n]
		// Compare split lanes by block. Keeping every transaction count until
		// the second pass could take several gigabytes on a full archive.
		var shape [32]byte
		if !hasValue || !hasScript {
			wire := make([]byte, 0, 4*int(block.TxCount))
			for tx := uint32(0); tx < block.TxCount; tx++ {
				wire = binary.LittleEndian.AppendUint32(wire, s.transactions[block.Start[0]+tx].OutputCount)
			}
			shape = sha256.Sum256(wire)
		}
		if !hasValue {
			end := len(s.outputs)
			if i+1 < len(s.headers) {
				end = int(s.headers[i+1].Start[2])
			}
			pos = &historyPositions{shape: shape, gaps: make([]byte, (end-int(block.Start[2])+7)/8)}
			p.separate[n] = pos
		}
		if !hasScript && (pos == nil || shape != pos.shape) {
			return false, errHistoryLayout
		}
		repeat, replaced := bip30ReplacementHeight(n)
		for index := uint32(0); index < block.TxCount; index++ {
			tx := s.transactions[block.Start[0]+index]
			for j := uint32(0); j < tx.OutputCount; j++ {
				k := int(tx.OutputStart + j)
				at := uint64(index)<<32 | uint64(j)
				live := len(pins) != 0 && pins[0] == at
				if live {
					pins = pins[1:]
				}
				gone := s.prunedAt(k)
				if live && gone {
					return false, errStateData
				}
				if live && hasValue {
					if s.amounts[k] > utxoMaxMoney-p.total {
						return false, errStateData
					}
					p.total += s.amounts[k]
					p.protected++
				}
				gap := false
				offset := k - int(block.Start[2])
				if hasScript {
					eligible := gone || bitcoinOutputEligible(n, s.scriptBytes(s.outputs[k].Script))
					if live && !eligible {
						return false, errStateData
					}
					gap = eligible && !live && !(index == 0 && replaced && repeat <= p.base.Height)
					if gone {
						p.previous++
					}
					if gap {
						p.spent++
					}
					if !hasValue && gap {
						pos.gaps[offset>>3] |= 1 << uint(offset&7)
					}
				} else {
					gap = pos.gaps[offset>>3]&(1<<uint(offset&7)) != 0
				}
				if gone && !gap || gap && live {
					return false, errStateData
				}
				if hasValue && gap {
					p.values++
				}
				if gap && !gone {
					s.pruneAt(k)
					changed = true
				}
			}
		}
		if len(pins) != 0 {
			return false, errStateData
		}
		if !hasScript {
			delete(p.separate, n)
		}
	}
	return changed, nil
}

func (p *historyPlan) check(expected, previous uint64) error {
	for _, f := range p.touched {
		if f != outputValue|outputScript {
			return errHistoryLayout
		}
	}
	if len(p.separate) != 0 || p.protected != p.base.Rows || p.total != p.base.Total || p.values != p.spent || p.previous != previous || p.spent != expected {
		return fmt.Errorf("the saved outputs disagree with the recovery checkpoint or Spends. Preserved the previous catalog")
	}
	return nil
}
