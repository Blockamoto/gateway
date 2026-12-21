package main

import (
	"encoding/json"
	"fmt"
)

// Materialize the old checkpoint's saved ranges, never infer the state of
// an unsaved earlier block. Endpoints are half-open sat ordinals.
func (j *import079Job) satState() error {
	store, e := j.store("sat-state")
	if e != nil || store == nil {
		return e
	}
	b, e := j.batch(store, store.head.Commitment)
	if e != nil {
		return fmt.Errorf("sat-state checkpoint: %w", e)
	}
	cp, s := b.Checkpoint, b.Sats
	store.checkpoint = &cp
	if e = store.validateSatSavepointData077(j.ctx, func(id string) (indexBatch, error) { return j.batch(store, id) }); e != nil {
		return e
	}
	if e = store.validateSatRoots077(j.ctx, *s); e != nil {
		return e
	}
	if e = j.stateCheckpoint("sat-state", cp.Height, cp.BlockHash, cp.Commitment, s.Outputs, nil, struct {
		Profile                   string
		Savepoints                []satSavepoint077
		Identity, Output, History []heightInterval
		Live, Lost, Destroyed     uint64
		HistoryRetained           bool
		IdentityState             string
	}{s.Profile, store.head.SatSavepoints, s.IdentityCoverage, s.OutputCoverage, s.HistoryCoverage, s.LiveOutputs, s.LostSats, s.DestroyedSats, s.RetainHistory, s.InscriptionState}); e != nil {
		return e
	}
	editor := newSatEditor077(j.ctx, store, *s)
	outputs := j.writer("sat_outputs", "Sat outputs", "Original output positions and ordered ranges at the saved checkpoint. Historical rows need not be unspent.", "height block_hash tx_index output_index coordinate txid value_sats ranges state snapshot_height", "coordinate")
	ranges := j.writer("sat_ranges", "Sat ranges", "Intervals include the first sat and exclude the end. A historical row records an earlier owner, never a second live owner.", "start end_exclusive coordinate offset range_number state height block_hash snapshot_height", "start coordinate")
	outputs.span(0, cp.Height)
	ranges.span(0, cp.Height)
	var active, live, starts uint64
	add := func(k ordinalKV, history bool) error {
		var o satIndexOutput
		if e := json.Unmarshal(k.Value, &o); e != nil {
			return e
		}
		key, e := satOutputKey077(o.Output)
		if e != nil || k.Key != key || o.FactRef == nil {
			return fmt.Errorf("invalid sat output %s", o.Output)
		}
		pos, _ := satPosition077(o.Output)
		f, e := editor.facts.read(*o.FactRef)
		if e != nil {
			return e
		}
		if f.Height != pos.Height || f.TxIndex != pos.TxIndex || int(f.Vout) != pos.IOIndex || f.Height > cp.Height || o.RangeCount > f.ValueSats {
			return fmt.Errorf("invalid sat output facts")
		}
		if e = j.anchor(f.Height, f.BlockHash); e != nil {
			return e
		}
		var txid any
		if history {
			if o.State != "historical" {
				return fmt.Errorf("unexpected historical sat state")
			}
			var current satIndexOutput
			same, err := editor.outputs.get(k.Key, &current)
			if err != nil {
				return err
			}
			if same {
				current.State = "historical"
				if indexDigest(o) != indexDigest(current) {
					return fmt.Errorf("current and historical sat facts conflict at %s", o.Output)
				}
				return nil
			}
		} else {
			if e = editor.hydrate(&o); e != nil {
				return e
			}
			txid = o.Point.TxID
			active++
			if o.State == "unspent" {
				live++
			}
			if active > s.Outputs {
				return fmt.Errorf("unexpected sat output")
			}
		}
		if e = outputs.row(f.Height, f.BlockHash, f.TxIndex, f.Vout, o.Output, txid, f.ValueSats, o.RangeCount, o.State, cp.Height); e != nil {
			return e
		}
		var offset uint64
		for n := uint64(0); n < o.RangeCount; {
			chunk, err := satRangePage077(j.ctx, store.ordinalPages(), o, n, 512)
			if err != nil {
				return err
			}
			if len(chunk) == 0 {
				return fmt.Errorf("sat range page has no data")
			}
			for _, r := range chunk {
				if r.End <= r.Start || r.End > firstSatAtHeight(cp.Height+1) || r.End-r.Start > f.ValueSats-offset {
					return fmt.Errorf("sat range bounds differ at %s", o.Output)
				}
				if !history {
					var loc satIndexLocation
					ok, err := editor.locations.get(satRangeKey(r.Start), &loc)
					if err != nil || !ok || loc.Start != r.Start || loc.End != r.End || loc.Offset != offset || loc.State != o.State || loc.Output != o.Output {
						return fmt.Errorf("sat reverse lookup failed at %d", r.Start)
					}
					starts++
				}
				if e = ranges.row(r.Start, r.End, o.Output, offset, n, o.State, f.Height, f.BlockHash, cp.Height); e != nil {
					return e
				}
				offset += r.End - r.Start
				n++
			}
		}
		if offset != f.ValueSats {
			return fmt.Errorf("sat amount differs at %s", o.Output)
		}
		if outputs.t.Rows%2048 == 0 {
			return j.event("Read sat ranges", "Current and historical positions", outputs.t.Rows, -1)
		}
		return nil
	}
	if e = j.event("Read sat ranges", "Cross-check every output", 0, int64(s.Outputs)); e != nil {
		return e
	}
	if e = import079Walk(editor.outputs, func(k ordinalKV) error { return add(k, false) }); e != nil {
		return fmt.Errorf("sat outputs: %w", e)
	}
	if active != s.Outputs || live != s.LiveOutputs {
		return fmt.Errorf("sat output counts differ")
	}
	if e = import079Walk(editor.history, func(k ordinalKV) error { return add(k, true) }); e != nil {
		return fmt.Errorf("sat history: %w", e)
	}
	var next, lost, seen uint64
	if e = import079Walk(editor.locations, func(k ordinalKV) error {
		var loc satIndexLocation
		if json.Unmarshal(k.Value, &loc) != nil || satRangeKey(loc.Start) != k.Key || loc.Start != next || loc.End <= loc.Start || loc.End > firstSatAtHeight(cp.Height+1) {
			return fmt.Errorf("incomplete or overlapping sat locations at %d", next)
		}
		next = loc.End
		if loc.State == "lost" {
			if loc.Output != "" || loc.LostHeight > cp.Height || j.anchor(loc.LostHeight, loc.LostHash) != nil {
				return fmt.Errorf("invalid lost sat receipt")
			}
			lost += loc.End - loc.Start
			return ranges.row(loc.Start, loc.End, nil, loc.Offset, nil, "lost", loc.LostHeight, loc.LostHash, cp.Height)
		}
		seen++
		return nil
	}); e != nil {
		return e
	}
	if next != firstSatAtHeight(cp.Height+1) || lost != s.LostSats || seen != starts {
		return fmt.Errorf("sat range coverage differs from checkpoint")
	}
	if s.InscriptionRoot != "" {
		links := j.writer("sat_reveals", "Sat inscription links", "Only the recorded identity coverage. Unknown sat associations remain empty.", "inscription_id sat_number height block_hash known state profile", "inscription_id sat_number")
		links.span(0, cp.Height)
		if e = import079Walk(editor.ids, func(k ordinalKV) error {
			var id inscriptionSatResult
			if json.Unmarshal(k.Value, &id) != nil || k.Key != ordinalInscriptionKey(id.ID) || id.RevealHeight > cp.Height || j.anchor(id.RevealHeight, id.RevealHash) != nil {
				return fmt.Errorf("invalid sat identity")
			}
			if id.Known {
				if id.SatNumber == nil || *id.SatNumber >= next {
					return fmt.Errorf("invalid inscription sat number")
				}
				var rev inscriptionSatResult
				ok, e := editor.bySat.get(satRangeKey(*id.SatNumber)+k.Key, &rev)
				if e != nil || !ok || indexDigest(rev) != indexDigest(id) {
					return fmt.Errorf("sat identity reverse lookup differs")
				}
			}
			return links.row(id.ID, id.SatNumber, id.RevealHeight, id.RevealHash, id.Known, id.State, id.Profile)
		}); e != nil {
			return e
		}
	}
	return nil
}
