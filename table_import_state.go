package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
)

func import079Walk(t *ordinalTree, visit func(ordinalKV) error) error {
	var previous string
	return t.walk(func(row ordinalKV) error {
		if row.Key == "" || row.Key <= previous {
			return fmt.Errorf("invalid ordered source key")
		}
		previous = row.Key
		return visit(row)
	})
}
func (j *import079Job) convertState() error {
	u := &utxoStore{dir: filepath.Join(j.source, "indexes", "utxo-state"), root: j.source}
	if e := u.readUTXOHeadData(j.ctx); e != nil {
		return fmt.Errorf("UTXO checkpoint: %w", e)
	}
	if u.head != nil {
		if e := j.unspent(u); e != nil {
			return fmt.Errorf("UTXO state: %w", e)
		}
	}
	cp, e := readAddressStateData(j.ctx, j.source)
	if e == nil {
		if e = j.balances(cp, u); e != nil {
			return fmt.Errorf("address balances: %w", e)
		}
	} else if !errors.Is(e, ErrAddressStateMissing) {
		return e
	}
	hist, e := readAddressHistoryData(j.ctx, j.source)
	if e != nil {
		return e
	}
	if hist.head.Commitment != "" {
		if e = j.history(hist); e != nil {
			return fmt.Errorf("address history: %w", e)
		}
	}
	return j.satState()
}
func (j *import079Job) stateCheckpoint(family string, h int64, hash, commit string, count, sats any, details any) error {
	if e := j.anchor(h, hash); e != nil {
		return e
	}
	w := j.writer("state_checkpoints", "State checkpoints", "Each source keeps its own height. State is a historical snapshot, with no authority to resume a producer.", "family height block_hash commitment count value_sats evidence", "")
	w.span(h, h)
	return w.row(family, h, hash, commit, count, sats, details)
}
func (j *import079Job) unspent(u *utxoStore) error {
	cp := u.head.Checkpoint
	if e := j.anchor(cp.Height, cp.BlockHash); e != nil {
		return e
	}
	if e := j.anchor(u.head.RecoveryBoundaryHeight, u.head.RecoveryBoundaryHash); e != nil {
		return e
	}
	for _, k := range u.head.Recovery {
		if e := j.anchor(k.Height, k.BlockHash); e != nil {
			return e
		}
	}
	if e := u.validateRootPages(j.ctx); e != nil {
		return e
	}
	trees := u.trees(j.ctx, cp)
	reader := newUTXOFactReader(j.ctx, j.source)
	w := j.writer("unspent_outputs", "Unspent outputs", fmt.Sprintf("Unspent at height %d under the original checkpoint. Later blocks are outside this snapshot.", cp.Height), "height block_hash tx_index output_index coordinate txid outpoint value_sats script_pubkey coinbase snapshot_height", "coordinate outpoint txid")
	w.span(0, cp.Height)
	var count, value uint64
	err := import079Walk(trees["live"], func(k ordinalKV) error {
		if count%2048 == 0 {
			if e := j.event("Check unspent outputs", "Verify membership and output facts", int64(count), int64(cp.LiveOutputs)); e != nil {
				return e
			}
		}
		var m utxoMember
		if e := json.Unmarshal(k.Value, &m); e != nil {
			return e
		}
		coin, e := u.coinUsingReader(j.ctx, trees, m, reader)
		if e != nil {
			return e
		}
		if coin.Height < 0 || coin.Height > cp.Height || utxoPositionKey(coin.Height, coin.TxIndex, int(coin.Vout)) != k.Key || count >= cp.LiveOutputs || coin.ValueSats > cp.TotalValueSats-value {
			return fmt.Errorf("coin identity, amount or count mismatch at %s", m.Position)
		}
		if e = j.anchor(coin.Height, coin.BlockHash); e != nil {
			return e
		}
		found, ok, e := u.memberForOutpoint(trees, coin.TxID, coin.Vout)
		if e != nil || !ok || m != found {
			return fmt.Errorf("outpoint lookup differs at %s", m.Position)
		}
		count++
		value += coin.ValueSats
		return w.row(coin.Height, coin.BlockHash, coin.TxIndex, coin.Vout, coin.Position, coin.TxID, fmt.Sprintf("%s:%d", coin.TxID, coin.Vout), coin.ValueSats, coin.ScriptPubKey, coin.Coinbase, cp.Height)
	})
	if err != nil {
		return err
	}
	if count != cp.LiveOutputs || value != cp.TotalValueSats {
		return fmt.Errorf("source totals differ from imported unspent outputs")
	}
	return j.stateCheckpoint("utxo-state", cp.Height, cp.BlockHash, cp.Commitment, count, value, cp)
}
func (j *import079Job) balances(c *addressStateCheckpoint, u *utxoStore) error {
	if e := j.anchor(c.Height, c.BlockHash); e != nil {
		return e
	}
	if u.head == nil || u.head.Checkpoint.Commitment != c.Source.Commitment {
		j.note("Address balances have their own historical checkpoint. They do not describe the current UTXO selection.")
	}
	dir := addressStatePages(j.source, c.PageGeneration)
	tree := newOrdinalTree(dir, c.Root).withContext(j.ctx)
	var total, value uint64
	reader := newUTXOFactReader(j.ctx, j.source)
	live := u.trees(j.ctx, c.Source)["live"]
	w := j.writer("address_balances", "Address balances", fmt.Sprintf("Saved balances at block %d. Only destinations represented in that generation are included.", c.Height), "address value_sats output_count script_type script_pubkey height block_hash utxo_commitment", "address")
	w.span(c.Height, c.Height)
	links := j.writer("address_outputs", "Address outputs", "Saved membership of each address at its balance checkpoint.", "address coordinate height block_hash tx_index output_index value_sats snapshot_height", "address coordinate")
	links.span(0, c.Height)
	err := import079Walk(tree, func(k ordinalKV) error {
		var b addressStateBucket
		if e := json.Unmarshal(k.Value, &b); e != nil {
			return e
		}
		if validateAddressBucket(b) != nil || b.Count == 0 || b.Count > c.OutputCount-total || b.ValueSats > c.ValueSats-value {
			return fmt.Errorf("invalid address bucket")
		}
		members := newOrdinalTree(dir, b.Root).withContext(j.ctx)
		var count, sum uint64
		var script, kind, address string
		err := addressWalkBucketAfter(members, b, "", func(row ordinalKV) error {
			var m utxoMember
			if e := json.Unmarshal(row.Value, &m); e != nil {
				return e
			}
			key, e := addressMemberKey(m)
			if e != nil || key != row.Key {
				return fmt.Errorf("incorrect balance position")
			}
			if u.head != nil && u.head.Checkpoint.Commitment == c.Source.Commitment {
				var checked utxoMember
				ok, e := live.get(key, &checked)
				if e != nil || !ok || m != checked {
					return fmt.Errorf("address member does not match UTXO checkpoint")
				}
			}
			f, e := reader.read(m.FactRef)
			if e != nil {
				return e
			}
			if e = j.anchor(f.Height, f.BlockHash); e != nil {
				return e
			}
			if addressStateScriptKey(f.ScriptPubKey) != k.Key || f.Height > c.Height || m.Position != outputCoordinate(int(f.Vout), f.TxIndex, f.Height) || count >= b.Count || f.ValueSats > b.ValueSats-sum {
				return fmt.Errorf("balance output anchor or value mismatch")
			}
			if count == 0 {
				script = f.ScriptPubKey
				kind, address, e = addressStateScript(script)
				if e != nil || address == "" {
					return fmt.Errorf("unsupported balance destination")
				}
			} else if script != f.ScriptPubKey {
				return fmt.Errorf("more than one script in one balance bucket")
			}
			count++
			sum += f.ValueSats
			return links.row(address, m.Position, f.Height, f.BlockHash, f.TxIndex, f.Vout, f.ValueSats, c.Height)
		})
		if err != nil {
			return err
		}
		if count != b.Count || sum != b.ValueSats {
			return fmt.Errorf("incomplete account %s", address)
		}
		total += count
		value += sum
		if e := j.event("Check address balances", "Match outputs to checkpoint", int64(total), int64(c.OutputCount)); e != nil {
			return e
		}
		return w.row(address, sum, count, kind, script, c.Height, c.BlockHash, c.UTXOCommitment)
	})
	if err != nil {
		return err
	}
	if total != c.OutputCount || value != c.ValueSats {
		return fmt.Errorf("address-state totals differ")
	}
	return j.stateCheckpoint("address-state", c.Height, c.BlockHash, c.Commitment, total, value, c)
}
func (j *import079Job) history(s *addressHistoryStore) error {
	head := s.head
	if e := j.anchor(head.Height, head.BlockHash); e != nil {
		return e
	}
	if e := j.anchor(head.LastHeight, head.LastBlockHash); e != nil {
		return e
	}
	blocks := s.tree("blocks", head.BlocksRoot, j.ctx)
	w := j.writer("address_history", "Address history", "Recorded outputs only. A receipt alone says nothing about a subsequent spend.", "address height block_hash tx_index output_index coordinate value_sats script_type script_pubkey", "address coordinate")
	coverage := j.writer("address_coverage", "Address history coverage", "Saved blocks, including explicitly checked blocks with no address outputs.", "height block_hash records destination_version", "height")
	var expected uint64
	var left int64
	for _, span := range head.Coverage {
		if span.To > head.Height {
			return fmt.Errorf("invalid history coverage")
		}
		w.span(span.From, span.To)
		coverage.span(span.From, span.To)
		left += span.To - span.From + 1
	}
	i := 0
	err := import079Walk(blocks, func(k ordinalKV) error {
		var b addressHistoryBlock
		if e := json.Unmarshal(k.Value, &b); e != nil {
			return e
		}
		for i < len(head.Coverage) && head.Coverage[i].To < b.Height {
			i++
		}
		if i == len(head.Coverage) || b.Height < head.Coverage[i].From || k.Key != addressHistoryHeightKey(b.Height) || b.AddressOutputs > 4000000 {
			return fmt.Errorf("invalid address coverage row")
		}
		if e := j.anchor(b.Height, b.BlockHash); e != nil {
			return e
		}
		left--
		expected += b.AddressOutputs
		return coverage.row(b.Height, b.BlockHash, b.AddressOutputs, b.DestinationVersion)
	})
	if err != nil {
		return err
	}
	if left != 0 {
		return fmt.Errorf("missing checked block in address coverage")
	}
	var count uint64
	facts := newUTXOFactReader(j.ctx, j.source)
	err = import079Walk(s.tree("addresses", head.AddressRoot, j.ctx), func(k ordinalKV) error {
		var b addressHistoryBucket
		if e := json.Unmarshal(k.Value, &b); e != nil {
			return e
		}
		if k.Key != addressHistoryAddressKey(b.Address) || !validHash(b.RowsRoot) || b.OutputCount == 0 || b.OutputCount > expected-count {
			return fmt.Errorf("invalid history bucket")
		}
		var n, sum uint64
		if e := import079Walk(s.tree("rows", b.RowsRoot, j.ctx), func(k ordinalKV) error {
			var row addressHistoryRow
			if e := json.Unmarshal(k.Value, &row); e != nil {
				return e
			}
			key, e := addressHistoryPositionKey(row.Output)
			if e != nil || key != k.Key {
				return fmt.Errorf("history identity mismatch")
			}
			f, e := facts.read(row.Fact)
			if e != nil {
				return e
			}
			typ, address, e := addressStateScript(f.ScriptPubKey)
			if e != nil || address != b.Address || typ != b.ScriptType || f.BlockHash != row.BlockHash || row.Output != outputCoordinate(int(f.Vout), f.TxIndex, f.Height) || n >= b.OutputCount || f.ValueSats > b.ValueSats-sum {
				return fmt.Errorf("history output fact mismatch")
			}
			var block addressHistoryBlock
			exists, e := blocks.get(addressHistoryHeightKey(f.Height), &block)
			if e != nil || !exists || block.BlockHash != row.BlockHash {
				return fmt.Errorf("history position is absent from coverage")
			}
			n++
			sum += f.ValueSats
			return w.row(address, f.Height, f.BlockHash, f.TxIndex, f.Vout, row.Output, f.ValueSats, typ, f.ScriptPubKey)
		}); e != nil {
			return e
		}
		if n != b.OutputCount || sum != b.ValueSats {
			return fmt.Errorf("history balance mismatch")
		}
		count += n
		return j.event("Check address history", "Read saved outputs", int64(count), int64(expected))
	})
	if err != nil {
		return err
	}
	if count != expected {
		return fmt.Errorf("missing historical address rows")
	}
	return j.stateCheckpoint("address-history", head.Height, head.BlockHash, head.Commitment, count, nil, struct{ Coverage, BarePublicKeys []heightInterval }{head.Coverage, head.P2PKCoverage})
}
