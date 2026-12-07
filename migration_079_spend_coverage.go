package main

import (
	"fmt"
	"sort"
)

// These counts describe the original index, including blocks missing from
// the stage. A declared fact layer is not proof of its external page contents.
type migration079SpendCoverage struct {
	MatchedFunding, UnavailableFunding                               int64
	FullyPositionedBlocks, UnresolvedInputs                          int64
	DeclaredValueBlocks, DeclaredScriptBlocks                        int64
	VerifiedValues, VerifiedScripts, ComparedValues, ComparedScripts int64
}

func (layer *migration079ComparisonLayer) checkSpendCoverage(head indexHead, b indexBatch, reader *indexStore, txs []bTXIOTx, continuous bool) error {
	if layer.SpendEvidence == nil {
		layer.SpendEvidence = &migration079SpendCoverage{}
	}
	e := layer.SpendEvidence
	links, values, scripts := txioLayerAvailability(b.Spenders)
	if head.TXIOLayersSchema == 1 {
		h := b.Checkpoint.Height
		contains := func(id string) bool {
			ranges := head.TXIOLayers[id]
			i := sort.Search(len(ranges), func(i int) bool { return ranges[i].To >= h })
			return i < len(ranges) && ranges[i].From <= h
		}
		declared := contains("txio-links")
		if declared && !links || head.TXIOLayersComplete && links && !declared {
			return fmt.Errorf("inconsistent TXIO link coverage")
		}
		// Additional values or scripts may have been published as enrichment.
		v, s := contains("txio-values"), contains("txio-scripts")
		if head.TXIOLayersComplete && (values && !v || scripts && !s) {
			return fmt.Errorf("incomplete TXIO output coverage")
		}
		values, scripts = values || v, scripts || s
	}
	if links {
		e.FullyPositionedBlocks++
	} else {
		for _, row := range b.Spenders.Rows {
			if row.Output == "" {
				e.UnresolvedInputs++
			}
		}
	}
	// Sparse output evidence belongs to the independent value and script receipts.
	if !continuous {
		return nil
	}
	if values {
		e.DeclaredValueBlocks++
	}
	if scripts {
		e.DeclaredScriptBlocks++
	}
	return e.verifyOutputs(reader, b, txs, values, scripts)
}
