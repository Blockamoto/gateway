package main

import (
	"context"
	"fmt"
)

// Funding is separately pinned output evidence. Its coverage and its values
// must never be presented as spend coverage or as a proof of unspent status.
type bTXIOFunding struct {
	Recipe       string      `json:"recipe"`
	Revision     string      `json:"revision"`
	Bottles      bTXIOFields `json:"bottles"`
	State        string      `json:"state"`
	From         int64       `json:"from"`
	To           int64       `json:"to"`
	Covered      int64       `json:"covered"`
	Missing      int64       `json:"missing"`
	FirstMissing *int64      `json:"first_missing,omitempty"`
	Unit         string      `json:"unit,omitempty"`
	Output       *bTXIOFact  `json:"output,omitempty"`
}
type bTXIOFundingSource struct {
	entry  bTrackEntry
	fields bTXIOFields
	bottle string
}

func bTXIOFundingFields(e bTrackEntry) (*bTXIOFundingSource, error) {
	src := &bTXIOFundingSource{entry: e, fields: bTXIOFields{}}
	for _, field := range []string{"decoded_tx", "decoded_output", "value_sats", "script_pubkey"} {
		if bottle := e.directFieldBottle(field); bottle != "" {
			if src.bottle == "" {
				src.bottle = bottle
			}
			src.fields[bottle] = field
		}
	}
	if src.bottle == "" {
		return nil, fmt.Errorf("choose direct Transactions, Outputs, Amount or Output script collections without filters")
	}
	return src, nil
}

func (a *app) findBTXIOFunding(ctx context.Context, src bTXIOFundingSource, links bTXIOResult, to int64) (*bTXIOFunding, error) {
	e := src.entry
	out := &bTXIOFunding{Recipe: e.ID, Revision: e.Revision, Bottles: src.fields, State: "unknown", From: -1, To: to}
	if links.Outpoint == "" {
		return out, nil
	}
	if links.State == "ambiguous" || len(links.Creations) > 1 || len(links.Spends) > 1 {
		return nil, fmt.Errorf("ambiguous funding outpoint")
	}
	id, n, err := recipeUTXOOutpoint(links.Outpoint)
	if err != nil {
		return nil, err
	}
	if len(links.Spends) == 1 {
		to = links.Spends[0].Height
	}
	// An input window can begin well after the funding transaction. Search
	// the source's own saved range through the spending block, inclusive.
	q := bLookupQuery{Bottle: src.bottle, Field: bSourceTxID, Value: id}
	coverage, err := a.scanBLookupPacks(ctx, e, -1, to, func(p bTrackPackIndex, s *bTrackStore, first, last int64) error {
		counts, _, err := lookupPackCounts(ctx, s, e, p, q, first, last)
		if err != nil {
			return err
		}
		for i, want := range counts.Rows {
			if want == 0 {
				continue
			}
			slot, h := p.Slots[i], p.First+int64(i)
			result, err := readBLookupResult(ctx, e, h, slot, s)
			if err != nil {
				return err
			}
			txs, err := bTXIOReadRows(ctx, result, src.fields, false)
			if err != nil {
				return err
			}
			seen := 0
			for j, tx := range txs {
				if result.Transactions[j].ID != id {
					continue
				}
				if src.fields[src.bottle] == "decoded_tx" {
					seen++
				} else {
					seen += len(tx.Outputs)
				}
				if uint64(n) >= uint64(len(tx.Outputs)) {
					return fmt.Errorf("funding output does not exist at height %d", h)
				}
				if out.Output != nil {
					return fmt.Errorf("ambiguous funding transaction ID")
				}
				vout := int(n)
				out.Output = &bTXIOFact{Height: h, Hash: slot.BlockHash, Tx: j, ID: id, Output: &vout, bTXIOOutput: tx.Outputs[n]}
				out.Unit = slot.Unit
			}
			if seen != want {
				return fmt.Errorf("funding lookup differs from saved output inventory at height %d", h)
			}
		}
		return ctx.Err()
	})
	if err != nil {
		return nil, err
	}
	out.From, out.To, out.Covered, out.Missing, out.FirstMissing = coverage.From, coverage.To, coverage.Covered, coverage.Missing, coverage.FirstMissing
	if out.Output == nil {
		return out, nil
	}
	c := out.Output
	if c.Tx == 0 {
		if replacement, ok := bip30ReplacementHeight(c.Height); ok && (to < 0 || to >= replacement) {
			return nil, fmt.Errorf("ambiguous or superseded funding coinbase")
		}
	}
	if len(links.Creations) == 1 {
		old := links.Creations[0]
		if old.Height != c.Height || old.Hash != c.Hash || old.Tx != c.Tx || old.ID != id || old.Output == nil || *old.Output != int(n) || !old.bTXIOOutput.merge(c.bTXIOOutput) {
			return nil, fmt.Errorf("funding evidence conflicts with saved creation")
		}
	}
	// Reuse the spend-order and unspendable-output checks. The separate
	// evidence never supplies a state for the original recipe.
	check := bTXIOResult{Creations: []bTXIOFact{*c}, Spends: links.Spends}
	check.classify()
	if check.State == "ambiguous" || check.State == "unspendable" && links.State == "unspent" {
		return nil, fmt.Errorf("saved output cannot fund this spend")
	}
	out.State = "matched"
	return out, ctx.Err()
}
