package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"

	"./internal/updateapply"
)

type migration079FactSet struct {
	values, scripts bool
	refs            map[string]outputFactRef
}

// Read each immutable page once per batch. Keep only small equality keys
// between pages, including when multiple owners reference the same output.
func migration079VerifyFacts(root string, h int64, hash string, counts []uint32, txs []bTXIOTx, sets ...migration079FactSet) (int64, int64, error) {
	type request struct {
		pos             string
		row             uint32
		values, scripts bool
	}
	pages := map[string][]request{}
	var expected uint64
	if counts != nil {
		for _, n := range counts {
			expected += uint64(n)
		}
	} else if txs != nil {
		for _, tx := range txs {
			expected += uint64(len(tx.Outputs))
		}
	}
	for _, set := range sets {
		if !set.values && !set.scripts || len(set.refs) == 0 || (counts != nil || txs != nil) && uint64(len(set.refs)) != expected {
			return 0, 0, fmt.Errorf("incomplete output fact inventory")
		}
		for pos, ref := range set.refs {
			pages[ref.Page] = append(pages[ref.Page], request{pos, ref.Row, set.values, set.scripts})
		}
	}
	values := map[string]uint64{}
	scripts := map[string][32]byte{}
	for digest, requests := range pages {
		path, err := outputFactPath(root, digest)
		if err != nil {
			return 0, 0, err
		}
		if err = updateapply.CheckPath(path); err != nil {
			return 0, 0, err
		}
		if fi, e := os.Lstat(path); e != nil || !fi.Mode().IsRegular() {
			return 0, 0, fmt.Errorf("missing or unsafe output fact page %s", digest)
		}
		page, err := readOutputFactPageContext(context.Background(), root, digest)
		if err != nil {
			return 0, 0, err
		}
		if page.Height != h || page.BlockHash != hash {
			return 0, 0, fmt.Errorf("output page belongs to another block")
		}
		for _, req := range requests {
			if uint64(req.row) >= uint64(len(page.Rows)) {
				return 0, 0, fmt.Errorf("missing output row at %s", req.pos)
			}
			row := page.Rows[req.row]
			i, n := row.TxIndex, row.Vout
			if outputCoordinate(int(n), i, h) != req.pos || counts != nil && (i >= len(counts) || n >= counts[i]) || txs != nil && (i >= len(txs) || uint64(n) >= uint64(len(txs[i].Outputs))) {
				return 0, 0, fmt.Errorf("output position differs at %s", req.pos)
			}
			var out bTXIOOutput
			if txs != nil {
				out = txs[i].Outputs[n]
			}
			if req.values {
				prior, seen := values[req.pos]
				if row.Value == nil || seen && prior != *row.Value || txs != nil && (out.Amount == nil || *out.Amount != *row.Value) {
					return 0, 0, fmt.Errorf("missing or conflicting output value at %s", req.pos)
				}
				values[req.pos] = *row.Value
			}
			if req.scripts {
				if row.Script == nil {
					return 0, 0, fmt.Errorf("missing output script at %s", req.pos)
				}
				key := sha256.Sum256([]byte(*row.Script))
				prior, seen := scripts[req.pos]
				if seen && prior != key || txs != nil && (out.Script == nil || *out.Script != *row.Script) {
					return 0, 0, fmt.Errorf("conflicting output script at %s", req.pos)
				}
				scripts[req.pos] = key
			}
		}
	}
	return int64(len(values)), int64(len(scripts)), nil
}

func migration079Enrichment(reader *indexStore, c indexCheckpoint) (txioOutputEnrichment, error) {
	path, err := reader.txioEnrichmentPath(c.Height, c.BlockHash)
	if err != nil {
		return txioOutputEnrichment{}, err
	}
	if err = updateapply.CheckPath(path); err != nil {
		return txioOutputEnrichment{}, err
	}
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return txioOutputEnrichment{}, nil
	}
	if err != nil || !fi.Mode().IsRegular() {
		return txioOutputEnrichment{}, fmt.Errorf("unsafe enrichment file")
	}
	p, found, err := reader.txioEnrichmentContext(context.Background(), c.Height, c.BlockHash)
	if err != nil {
		return p, err
	}
	if !found {
		return p, fmt.Errorf("output enrichment disappeared")
	}
	return p, nil
}

func (e *migration079SpendCoverage) verifyOutputs(reader *indexStore, b indexBatch, txs []bTXIOTx, needValues, needScripts bool) error {
	c, p := b.Checkpoint, b.Spenders
	extra, err := migration079Enrichment(reader, c)
	if err != nil {
		return err
	}
	if needValues && !p.Values && !extra.Values || needScripts && !p.Scripts && !extra.Scripts {
		return fmt.Errorf("declared output layer is missing")
	}
	var sets []migration079FactSet
	if p.Values || p.Scripts {
		sets = append(sets, migration079FactSet{p.Values, p.Scripts, p.OutputFacts})
	}
	if extra.Values || extra.Scripts {
		sets = append(sets, migration079FactSet{extra.Values, extra.Scripts, extra.OutputFacts})
	}
	if len(sets) == 0 {
		return nil
	}
	counts := p.OutputCounts
	if p.Version == 2 {
		for _, o := range p.Origins {
			counts = append(counts, o.Outputs)
		}
	}
	v, s, err := migration079VerifyFacts(reader.profileRoot, c.Height, c.BlockHash, counts, txs, sets...)
	if err != nil {
		return err
	}
	after, err := migration079Enrichment(reader, c)
	if err != nil || after.Checksum != extra.Checksum {
		return fmt.Errorf("output enrichment changed during comparison")
	}
	e.VerifiedValues += v
	e.VerifiedScripts += s
	if txs != nil {
		e.ComparedValues += v
		e.ComparedScripts += s
	}
	return nil
}
