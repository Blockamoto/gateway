package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Numbering is a historical observation. Neither a known block position nor
// a modern envelope count is a substitute for a missing numbering snapshot.
func (j *import079Job) numberedState(c indexCheckpoint, n *inscriptionNumberingSnapshot) error {
	if n.Profile == "" || n.Blessed < 0 || n.Cursed < 0 || uint64(n.Blessed)+uint64(n.Cursed) != n.Sequence || !validHash(n.RecordsRoot) || n.StateRoot != "" && !validHash(n.StateRoot) {
		return fmt.Errorf("inconsistent inscription numbering checkpoint")
	}
	pages := filepath.Join(j.source, "indexes", c.Definition, "ordinal-pages")
	records := newOrdinalTree(pages, n.RecordsRoot).withContext(j.ctx)
	list := j.writer("inscription_numbers", "Saved inscription numbers", "The newest complete saved numbering snapshot for each source. A missing number remains unknown.", "inscription_id number sequence height block_hash vindicated unbound sat_number source profile snapshot_height", "inscription_id number sequence")
	list.span(c.From, c.Height)
	var count uint64
	if e := import079Walk(records, func(row ordinalKV) error {
		var r numberedInscription
		if json.Unmarshal(row.Value, &r) != nil || !isInscriptionID(r.ID) || ordinalInscriptionKey(r.ID) != row.Key || r.Height > c.Height || j.anchor(r.Height, r.BlockHash) != nil || r.Sequence >= n.Sequence || r.Number >= n.Blessed || r.Number < -n.Cursed {
			return fmt.Errorf("inconsistent saved number")
		}
		count++
		if count%1024 == 0 {
			if e := j.event("Check numbering", "Saved numbering and coordinates", int64(count), int64(n.Sequence)); e != nil {
				return e
			}
		}
		return list.row(r.ID, r.Number, r.Sequence, r.Height, r.BlockHash, r.Vindicated, r.Unbound, r.Sat, c.Definition, n.Profile, c.Height)
	}); e != nil {
		return e
	}
	if count != n.Sequence {
		return fmt.Errorf("different number of inscription records and sequence positions")
	}
	if n.StateRoot == "" {
		return nil
	}
	outputs := j.writer("numbering_positions", "Saved inscription positions", "Each output key is the original one-way lookup key. The source snapshot does not store the outpoint text.", "inscription_id output_key offset sequence value_sats source snapshot_height", "inscription_id output_key")
	outputs.span(c.Height, c.Height)
	return import079Walk(newOrdinalTree(pages, n.StateRoot).withContext(j.ctx), func(row ordinalKV) error {
		var item inscriptionNumberingOutput
		if !validHash(row.Key) || json.Unmarshal(row.Value, &item) != nil || len(item.Inscriptions) == 0 {
			return fmt.Errorf("incomplete numbering output")
		}
		for _, p := range item.Inscriptions {
			var r numberedInscription
			ok, e := records.get(ordinalInscriptionKey(p.ID), &r)
			if e != nil || !ok || r.ID != p.ID || r.Sequence != p.Sequence || p.Offset >= item.Value {
				return fmt.Errorf("numbering output and saved position disagree")
			}
			if e := outputs.row(p.ID, row.Key, p.Offset, p.Sequence, item.Value, c.Definition, c.Height); e != nil {
				return e
			}
		}
		return nil
	})
}

func import079TraceFile(rel string) bool {
	return (strings.HasPrefix(rel, "sats/") || strings.HasPrefix(rel, "satpoints/")) && strings.HasSuffix(rel, ".json")
}
func (j *import079Job) satlineTraces() error {
	base := filepath.Join(j.source, "satline")
	if _, err := os.Lstat(base); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	a := &app{dataDir: j.source}
	return import079CheckTree(j.ctx, base, func(rel string, _ os.FileInfo) error {
		if !import079TraceFile(rel) {
			return nil
		}
		path := filepath.Join(base, filepath.FromSlash(rel))
		var rec satlineRecord
		if err := import079JSON(path, import079MaxRow, &rec); err != nil {
			return err
		}
		r := rec.Result
		input := rec.OriginalInput
		if input == "" && rec.Kind == "sat" {
			input = rec.Key
		}
		q, err := parseSatlineQuery(input)
		if err != nil || q.Kind != rec.Kind || q.key() != rec.Key || rec.Schema != satlineStorageSchema || a.satlineRecordPath(q.Kind, q.key()) != path || r.Mode != q.Kind || r.HopCount != len(r.Hops) {
			return fmt.Errorf("invalid trace identity or length")
		}
		if q.Kind == "sat" && r.SatNumber != nil && strconv.FormatUint(*r.SatNumber, 10) != rec.Key {
			return fmt.Errorf("trace sat number differs")
		}
		check := checkSatlineRecord(rec, j.hashAt)
		if check.Status == anchorConflict {
			return fmt.Errorf("trace has a replaced block at %d", check.Height)
		}
		if check.Status == anchorUnavailable || !check.StartValid || r.State == "INVALID" {
			j.note("Incomplete historical traces have no confirmed continuation. Their status is preserved.")
		}
		traces := j.writer("satline_traces", "Saved Satline traces", "Original trace results at their recorded snapshots. No trace is resumed or used as current ownership.", "request kind sat_number state anchors checked_hops total_hops start birth current snapshot lost_height lost_hash issuance verification record_key verifier", "request sat_number record_key")
		points := []*satlinePoint{r.StartSatpoint, r.BirthSatpoint, r.CurrentSatpoint}
		for _, p := range points {
			if p == nil || p.BlockHash == "" {
				continue
			}
			if err := j.anchor(p.Height, p.BlockHash); err != nil {
				return err
			}
			traces.span(p.Height, p.Height)
		}
		if r.Snapshot != nil && r.Snapshot.Hash != "" {
			if err := j.anchor(r.Snapshot.Height, r.Snapshot.Hash); err != nil {
				return err
			}
			traces.span(r.Snapshot.Height, r.Snapshot.Height)
		}
		var lost any
		if r.LostAtBlockHash != "" {
			if err := j.anchor(r.LostAtHeight, r.LostAtBlockHash); err != nil {
				return err
			}
			lost = r.LostAtHeight
		}
		if e := traces.row(q.Input, q.Kind, r.SatNumber, r.State, check.Status, check.ValidHops, len(r.Hops), r.StartSatpoint, r.BirthSatpoint, r.CurrentSatpoint, r.Snapshot, lost, import079Optional(r.LostAtBlockHash), r.Issuance, r.VerificationState, rec.Key, rec.VerifierVersion); e != nil {
			return e
		}
		for i, h := range r.Hops {
			if e := j.anchor(h.BlockHeight, h.BlockHash); e != nil {
				return e
			}
			for _, point := range []satlinePoint{h.Source, h.Destination} {
				if point.BlockHash != "" {
					if e := j.anchor(point.Height, point.BlockHash); e != nil {
						return e
					}
				}
			}
			movements := j.writer("satline_hops", "Saved Satline movements", "Historical hop order and anchored source positions. No inference beyond the end of the saved trace.", "request position height block_hash source destination spending_txid source_observation", "request height spending_txid")
			movements.span(h.BlockHeight, h.BlockHeight)
			if err := movements.row(q.Input, i, h.BlockHeight, h.BlockHash, h.Source, h.Destination, import079Optional(h.SpendingTxID), h); err != nil {
				return err
			}
		}
		return nil
	})
}
