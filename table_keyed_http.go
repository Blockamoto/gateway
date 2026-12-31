package main

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strconv"

	"./internal/leveldb"
	"./internal/leveldb/opt"
)

// Numbers exposed to the browser are decimal strings so a full 64-bit key
// or value survives round trips even above the JavaScript safe integer range.
type keyedQuery struct {
	Before   *int64  `json:"before,omitempty"`
	Number   *string `json:"number,omitempty"`
	TxID     string  `json:"txid,omitempty"`
	Vout     *uint32 `json:"vout,omitempty"`
	After    string  `json:"after,omitempty"`
	Revision string  `json:"revision,omitempty"`
}
type keyedEntry struct {
	Key    string `json:"key"`
	Height uint32 `json:"height"`
	Tx     uint32 `json:"tx_index"`
	Value  string `json:"value"`
	Data   string `json:"data"`
}
type keyedReport struct {
	coinReport
	Sum     string       `json:"total,omitempty"`
	Entries []keyedEntry `json:"entries,omitempty"`
	Next    string       `json:"next,omitempty"`
}

func (r *keyedReport) appendEntry(key, raw []byte) error {
	v, e := decodeKeyed(raw, r.Height)
	if e != nil {
		return e
	}
	name := strconv.FormatUint(binary.BigEndian.Uint64(key), 10)
	if len(key) == 36 {
		name = reverseHex(key[:32]) + ":" + strconv.FormatUint(uint64(binary.BigEndian.Uint32(key[32:])), 10)
	}
	r.Entries = append(r.Entries, keyedEntry{name, v.height, v.tx, strconv.FormatUint(v.value, 10), hex.EncodeToString(v.data)})
	return nil
}
func (q keyedQuery) read(ctx context.Context, r *keyedReport, d *tableStateDB, h stateHead) error {
	w := h.Policy.KeyBytes
	if q.Number != nil || q.TxID != "" || q.Vout != nil {
		if q.After != "" || q.Revision != "" {
			return errors.New("choose either a key or a page")
		}
		var key string
		switch {
		case w == 36 && q.Number == nil && q.Vout != nil && recipeStoreHashValid(q.TxID):
			k, e := outpointKey(q.TxID, *q.Vout)
			if e != nil {
				return e
			}
			key = k
		case w == 8 && q.Number != nil && q.TxID == "" && q.Vout == nil:
			n, e := strconv.ParseUint(*q.Number, 10, 64)
			if e != nil || strconv.FormatUint(n, 10) != *q.Number {
				return errors.New("enter an unsigned 64-bit decimal key")
			}
			key = numericStateKey(n)
		default:
			return errors.New("choose a key matching the saved recipe")
		}
		query := []byte(key)
		if q.Before != nil {
			if *q.Before < 1 || *q.Before > h.tip().Height {
				return errors.New("select a change block inside the saved range")
			}
			query = priorEntryKey(key, *q.Before)
		}
		raw, e := d.db.Get(query, nil)
		if errors.Is(e, leveldb.ErrNotFound) {
			return nil
		}
		if e != nil {
			return e
		}
		if q.Before != nil {
			if _, e := decodeKeyed(raw, *q.Before-1); e != nil {
				return e
			}
		}
		return r.appendEntry([]byte(key), raw)
	}
	if q.Before != nil {
		return errors.New("supply one key for a historical lookup")
	}
	if (q.After != "") != (q.Revision != "") || q.Revision != "" && (q.Revision != h.Revision || len(q.After) != 2*w) {
		return errStateChanged
	}
	it := d.db.NewIterator(nil, &opt.ReadOptions{Strict: opt.StrictAll, DontFillCache: true})
	defer it.Release()
	if q.After != "" {
		after, err := hex.DecodeString(q.After)
		if err != nil || !it.Seek(after) || string(it.Key()) != string(after) {
			return errStateChanged
		}
	}
	last := ""
	size := 0
	for it.Next() {
		if e := ctx.Err(); e != nil {
			return e
		}
		k := it.Key()
		if priorEntryPrefix(k, w) {
			break
		}
		if len(k) != w {
			if string(k) == string(stateHeadKey) || len(k) == 5 && (k[0] == 'u' || k[0] == 'f') {
				continue
			}
			return errStateData
		}
		if len(r.Entries) >= chainStatePageSize || size >= 1<<20 {
			r.Next = last
			break
		}
		if e := r.appendEntry(k, it.Value()); e != nil {
			return e
		}
		last = hex.EncodeToString(k)
		size += len(it.Value())
	}
	if e := it.Error(); e != nil {
		return e
	}
	if q.After == "" && (uint64(len(r.Entries)) > r.Rows || (r.Next == "") != (uint64(len(r.Entries)) == r.Rows)) {
		return errStateData
	}
	return nil
}

func (a *app) readKeyedReport(ctx context.Context, revision string, q *keyedQuery) (keyedReport, error) {
	r := keyedReport{coinReport: coinReport{ID: keyedTrack, State: "empty", Height: -1, Earliest: -1, Tip: -1, Coverage: []bitcoinSpan{}, Message: "No results yet. Run this recipe from block 0."}}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	p, e := a.pinTableStoreLocked()
	if e != nil {
		return keyedReport{}, e
	}
	if e = p.bindProgram(keyedTrack, revision); e != nil {
		return keyedReport{}, e
	}
	v, e := a.openBlockHashesLocked()
	if e != nil {
		return keyedReport{}, e
	}
	defer v.close()
	if q != nil && q.Before != nil && p.customState().keyed.retain == nil {
		return keyedReport{}, errors.New("this revision keeps no extra history")
	}
	r.Tip = v.headerCount - 1
	e = p.readCoinData(ctx, q == nil, func(d *tableStateDB, h stateHead) error {
		r.UndoMax = maxStateUndo
		r.UndoLimit = p.recoveryPolicy(h).Depth
		if q == nil && p.writable() == nil {
			r.UndoReview = p.undoReview(h)
		}
		if h.Revision != "" {
			r.Revision = h.Revision
			if q == nil && !p.legacyTransactions {
				r.Bytes = h.logicalBytes
			} else if q == nil {
				size, e := managedBytes(ctx, statePath(p))
				if errors.Is(e, os.ErrNotExist) {
					size, e = managedBytes(ctx, statePath(p))
				}
				if e != nil {
					return e
				}
				r.Bytes = size
			}
		}
		if len(h.Frames) == 0 {
			return nil
		}
		tip := h.tip()
		r.Height, r.Hash = tip.Height, tip.Hash
		r.Earliest = h.Frames[0].Height
		r.Depth = r.Height - r.Earliest
		common, e := h.common(v)
		if e != nil {
			// Keep a reviewable result when the selected chain has moved
			// beyond its window. No row, total or resize token is usable.
			if q == nil && errors.Is(e, errStateBranch) {
				r.State, r.Message, r.UndoReview = "unavailable", e.Error(), ""
				return nil
			}
			return e
		}
		if common < r.Height {
			r.State, r.UndoReview = "recovery", ""
			r.RecoverTo = &common
			r.Message = fmt.Sprintf("Resume this recipe to recover through block %d. Results are unavailable until recovery.", common)
			return nil
		}
		r.State = "ready"
		r.Rows = tip.Rows
		r.Sum = strconv.FormatUint(tip.Total, 10)
		r.Coverage = []bitcoinSpan{{0, r.Height}}
		r.Current = r.Height == r.Tip
		r.Message = fmt.Sprintf("Current keys through block %d in this recipe only.", r.Height)
		if q != nil {
			if d == nil {
				return errStateChanged
			}
			return q.read(ctx, &r, d, h)
		}
		return nil
	})
	if e != nil {
		return keyedReport{}, e
	}
	return r, nil
}
