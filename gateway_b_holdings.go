package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"
)

func (a *app) handleBHoldings(w http.ResponseWriter, r *http.Request) {
	a.handleBSavedBalances(w, r, true)
}

// A positive checkpoint holding means a recognised address has unspent
// outputs here. No history is inferred for addresses absent from the tree.
type bHoldingsScan struct {
	Root, After string
	Scanned     int64
}

// Verify pack coverage against the selected prefix without materialising
// historical changes. Only the target and its parent need their payloads.
func (b *bBalanceSweep) advanceHoldings(ctx context.Context, a *app, s *bTrackStore, e bTrackEntry, to int64, slot *bTrackPackSlot) error {
	if b.Sorted != nil {
		return nil
	}
	deadline := time.Now().Add(500 * time.Millisecond)
	if b.Holdings == nil {
		r, err := readBLookupResult(ctx, e, to, slot, s)
		if err != nil {
			return err
		}
		prior, err := a.bTrackPrior(ctx, s, e, to)
		if err != nil {
			return err
		}
		if prior.Hash != r.Checkpoint.ParentHash || prior.Unit != r.Checkpoint.ParentUnit {
			return fmt.Errorf("holdings checkpoint is disconnected at block %d", to)
		}
		b.Holdings = &bHoldingsScan{Root: r.Checkpoint.Root}
		b.Unit = slot.Unit
	}
	for n := 0; b.Next <= to; n++ {
		first := bTrackFirst(b.Next)
		lock := s.groupLock(first)
		lock.RLock()
		pack, _, err := s.readLockedIndex(ctx, first)
		lock.RUnlock()
		if err != nil {
			return err
		}
		last := min(to, first+bTrackPackHeights-1)
		for h := b.Next; h <= last; h++ {
			if pack.Slots[h-first] == nil {
				return fmt.Errorf("missing saved coverage at block %d", h)
			}
		}
		if err = a.checkBLookupPack(ctx, pack, b.Next, last, b.Next-1, b.Parent); err != nil {
			return err
		}
		b.Parent = pack.Slots[last-first].BlockHash
		b.Next = last + 1
		if n >= 127 || time.Now().After(deadline) {
			return nil
		}
	}
	tree, err := s.keyedTree(ctx, b.Holdings.Root)
	if err != nil {
		return err
	}
	return b.walkHoldings(ctx, tree, to, deadline)
}

func (b *bBalanceSweep) walkHoldings(ctx context.Context, tree *ordinalTree, to int64, deadline time.Time) error {
	stop := errors.New("resume holdings walk")
	scanned, used := 0, 0
	err := tree.walkAfter(b.Holdings.After, func(kv ordinalKV) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if scanned > 0 && (scanned >= 32768 || used >= 32<<20 || time.Now().After(deadline)) {
			return stop
		}
		scanned++
		used += len(kv.Value)
		b.Holdings.Scanned++
		b.Holdings.After = kv.Key
		if len(kv.Value) == 0 || kv.Value[0] != '{' {
			return nil
		}
		var coin struct {
			Outpoint, Txid, State, Address string
			Vout                           *uint32
			Sats                           *int64  `json:"value_sats"`
			Script                         *string `json:"script_pubkey"`
			Height                         *int64
		}
		// Other memory operations also store objects. Require a coin namespace
		// match before including any amount in this projection.
		var identity struct{ Outpoint string }
		if json.Unmarshal(kv.Value, &identity) != nil {
			return fmt.Errorf("invalid keyed checkpoint object")
		}
		if identity.Outpoint == "" || recipeStoreHash([]byte("coin/"+identity.Outpoint)) != kv.Key {
			return nil
		}
		if json.Unmarshal(kv.Value, &coin) != nil {
			return fmt.Errorf("malformed checkpoint coin")
		}
		txid, vout, err := recipeUTXOOutpoint(coin.Outpoint)
		if err != nil || coin.Txid != txid || coin.Vout == nil || *coin.Vout != vout || coin.State != "unspent" || coin.Height == nil || *coin.Height <= 0 || *coin.Height > to || coin.Sats == nil || *coin.Sats < 0 || *coin.Sats > 2100000000000000 || coin.Script == nil || len(*coin.Script) > 20000 {
			return fmt.Errorf("inconsistent address checkpoint coin")
		}
		script, err := hex.DecodeString(*coin.Script)
		if err != nil || len(script) > 0 && script[0] == 0x6a {
			return fmt.Errorf("invalid unspent output script")
		}
		_, address := describeDestinationScript(script)
		if address != coin.Address {
			return fmt.Errorf("checkpoint destination differs from output script")
		}
		if address == "" || b.Filter != "" && address != b.Filter {
			return nil
		}
		row, exists := b.Holders[address]
		if !exists {
			b.Bytes += 2*len(address) + 400
			if b.Bytes > 96<<20 {
				return fmt.Errorf("holdings exceed the in-memory limit. Filter by address or choose an earlier height")
			}
			row.Key = []string{address}
		}
		total, _ := strconv.ParseInt(row.Total, 10, 64)
		total += *coin.Sats
		if total > 2100000000000000 {
			return fmt.Errorf("inconsistent address total")
		}
		row.Total = strconv.FormatInt(total, 10)
		row.Outputs++
		b.Holders[address] = row
		b.Changes++
		return nil
	})
	if errors.Is(err, stop) {
		return nil
	}
	if err != nil {
		return err
	}
	b.Sorted = make([]string, 0, len(b.Holders))
	for key := range b.Holders {
		b.Sorted = append(b.Sorted, key)
	}
	sort.Strings(b.Sorted)
	return ctx.Err()
}
