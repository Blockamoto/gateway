package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

func recipeChainEvidenceShape(v recipeOrderedValue, fields map[string]string) error {
	if v.Kind != "object" || len(v.Object) != len(fields) {
		return fmt.Errorf("owned chain evidence object shape changed")
	}
	for name, kind := range fields {
		if v.Object[name].Kind != kind {
			return fmt.Errorf("owned chain evidence field %s changed", name)
		}
	}
	return nil
}

func recipeCheckChainEvidenceFact(f recipeImportedFact) error {
	if f.Lookup == nil || f.Lookup.Source != recipeChainEvidenceSource {
		return fmt.Errorf("owned chain evidence source changed")
	}
	k, err := recipeParseChainEvidenceKey(f.Key)
	if err != nil {
		return err
	}
	if k.Kind == "spend" && (k.Through != f.Snapshot.Height || k.ThroughHash != f.Snapshot.BlockHash) {
		return fmt.Errorf("owned spend observation snapshot changed")
	}
	anchors := map[int64]string{}
	last := int64(-1)
	for _, e := range f.Evidence {
		if e.Height <= last || !validHash(e.BlockHash) || e.BlockHash != strings.ToLower(e.BlockHash) {
			return fmt.Errorf("owned chain evidence anchors changed")
		}
		last, anchors[e.Height] = e.Height, e.BlockHash
	}
	v := f.Value
	if v.Kind != "object" || v.Object["ok"].Kind != "bool" || v.Object["error"].Kind != "text" {
		return fmt.Errorf("owned chain evidence result shape changed")
	}
	if !v.Object["ok"].Bool {
		if len(v.Object) != 2 || v.Object["error"].Text == "" {
			return fmt.Errorf("unavailable chain evidence contains authority fields")
		}
		return nil
	}
	if v.Object["error"].Text != "" {
		return fmt.Errorf("successful chain evidence contains an error")
	}
	fields := map[string]string{"ok": "bool", "error": "text"}
	add := func(kind string, names ...string) {
		for _, name := range names {
			fields[name] = kind
		}
	}
	if k.Kind != "spend" {
		add("uint", "height")
		add("text", "block")
		if v.Object["height"].Uint != uint64(k.Height) || !validHash(v.Object["block"].Text) || k.Hash != "" && v.Object["block"].Text != k.Hash || anchors[k.Height] != v.Object["block"].Text {
			return fmt.Errorf("owned chain evidence block differs from its key/anchor")
		}
	}
	pageCount := func(n uint64) uint64 {
		pages := n / recipeChainEvidencePageSize
		if n%recipeChainEvidencePageSize != 0 {
			pages++
		}
		return pages
	}
	switch k.Kind {
	case "anchor":
	case "block":
		add("uint", "transaction_count", "transaction_pages")
		if v.Object["transaction_count"].Uint == 0 || v.Object["transaction_pages"].Uint != pageCount(v.Object["transaction_count"].Uint) {
			return fmt.Errorf("owned block inventory count changed")
		}
	case "tx":
		add("text", "txid")
		add("bool", "coinbase")
		add("uint", "tx_index", "input_count", "output_count", "input_pages", "output_pages")
		if v.Object["tx_index"].Uint != uint64(k.TxIndex) || !validHash(v.Object["txid"].Text) || v.Object["input_pages"].Uint != pageCount(v.Object["input_count"].Uint) || v.Object["output_pages"].Uint != pageCount(v.Object["output_count"].Uint) {
			return fmt.Errorf("owned transaction coordinates/counts changed")
		}
	case "transactions", "inputs", "outputs":
		if k.Kind != "transactions" {
			add("uint", "tx_index")
			if v.Object["tx_index"].Uint != uint64(k.TxIndex) {
				return fmt.Errorf("owned page transaction changed")
			}
		}
		add("uint", "page", "first_index", "total_count")
		add("bool", "has_next")
		add("list", "items")
		first, total := uint64(k.Page)*recipeChainEvidencePageSize, v.Object["total_count"].Uint
		items := v.Object["items"].List
		if v.Object["page"].Uint != uint64(k.Page) || v.Object["first_index"].Uint != first || first > total || first == total && total != 0 || len(items) > recipeChainEvidencePageSize || uint64(len(items)) > total-first || uint64(len(items)) != minChainEvidencePage(total-first) || v.Object["has_next"].Bool != (first+uint64(len(items)) < total) {
			return fmt.Errorf("owned page extent/completeness changed")
		}
		for i, item := range items {
			name := "index"
			if k.Kind == "transactions" {
				name = "tx_index"
			}
			if item.Kind != "object" || item.Object[name].Kind != "uint" || item.Object[name].Uint != first+uint64(i) {
				return fmt.Errorf("owned page row order changed")
			}
		}
	case "value":
		add("uint", "tx_index", "vin", "value", "creation_height")
		add("text", "creation", "creation_block")
		if v.Object["tx_index"].Uint != uint64(k.TxIndex) || v.Object["vin"].Uint != uint64(k.Input) || v.Object["creation_height"].Uint > uint64(k.Height) || anchors[int64(v.Object["creation_height"].Uint)] != v.Object["creation_block"].Text {
			return fmt.Errorf("owned input amount creation changed")
		}
	case "spend":
		add("text", "confirmed_state", "note", "transaction_txid", "block_hint", "vin_display", "snapshot_hash", "provider")
		add("bool", "transaction_present", "height_present", "vin_present", "snapshot_present")
		add("uint", "height", "vin", "snapshot_height")
		vin, parseErr := strconv.Atoi(v.Object["vin_display"].Text)
		if parseErr != nil || strconv.Itoa(vin) != v.Object["vin_display"].Text || v.Object["vin_present"].Bool != (vin >= 0) || vin >= 0 && v.Object["vin"].Uint != uint64(vin) || vin < 0 && v.Object["vin"].Uint != 0 {
			return fmt.Errorf("owned spender input hint changed")
		}
		if !v.Object["transaction_present"].Bool && v.Object["transaction_txid"].Text != "" || !v.Object["height_present"].Bool && v.Object["height"].Uint != 0 || !v.Object["snapshot_present"].Bool && (v.Object["snapshot_height"].Uint != 0 || v.Object["snapshot_hash"].Text != "") || v.Object["snapshot_present"].Bool && (v.Object["snapshot_height"].Uint > uint64(^uint64(0)>>1) || !validHash(v.Object["snapshot_hash"].Text)) || anchors[k.Height] != k.Hash {
			return fmt.Errorf("owned spender optional context changed")
		}
	default:
		return fmt.Errorf("unsupported owned chain evidence kind")
	}
	return recipeChainEvidenceShape(v, fields)
}

func minChainEvidencePage(n uint64) uint64 {
	if n > recipeChainEvidencePageSize {
		return recipeChainEvidencePageSize
	}
	return n
}

// Imported metadata is not a substitute for its original Bitcoin extents.
// Every successful deterministic projection is re-derived from independently
// reparsed owned raw blocks; provider spend knowledge remains an explicit hint.
func recipeCheckChainEvidenceBlobs(ctx context.Context, root string, f recipeImportedFact, verified map[string]int64) error {
	if err := recipeCheckChainEvidenceFact(f); err != nil {
		return err
	}
	var receipt recipeChainEvidenceReceipt
	var attestation *parcelScanAttestation079
	blockBlobs, seen := map[string]recipeSourceBlob{}, map[string]bool{}
	receipts, total := 0, int64(0)
	for _, blob := range f.Blobs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := recipeCheckSourceBlobRef(blob); err != nil {
			return err
		}
		if seen[blob.Role+":"+blob.Hash] {
			return fmt.Errorf("duplicate owned chain evidence")
		}
		seen[blob.Role+":"+blob.Hash] = true
		if blob.Role == "block" {
			if blob.Bytes > parcelReplayMaxBytes079-total {
				return fmt.Errorf("oversized owned raw chain evidence")
			}
			total += blob.Bytes
		}
		if prior, have := verified[blob.Hash]; have && prior != blob.Bytes {
			return fmt.Errorf("conflicting owned chain evidence extent")
		}
		if verified[blob.Hash] == 0 {
			if err := recipeVerifySourceBlob(ctx, root, blob); err != nil {
				return err
			}
			if verified != nil {
				verified[blob.Hash] = blob.Bytes
			}
		}
		switch blob.Role {
		case "block":
			blockBlobs[blob.Hash] = blob
		case "receipt":
			receipts++
			if err := utxoReadJSON(ctx, recipeSourceBlobPath(root, blob.Hash), 1<<20, &receipt); err != nil {
				return err
			}
		case "attestation":
			if attestation != nil {
				return fmt.Errorf("duplicate chain evidence attestation")
			}
			attestation = &parcelScanAttestation079{}
			if err := utxoReadJSON(ctx, recipeSourceBlobPath(root, blob.Hash), 64<<10, attestation); err != nil {
				return err
			}
		}
	}
	if receipts != 1 || receipt.Profile != recipeChainEvidenceProfile || receipt.Lookup != *f.Lookup || receipt.Key != f.Key || receipt.ValueHash != indexDigest(f.Value) || len(receipt.Blocks) != len(blockBlobs) || len(receipt.Blocks) > parcelReplayMaxBlocks079 {
		return fmt.Errorf("owned chain evidence receipt binding changed")
	}
	anchors := map[int64]string{}
	for _, anchor := range f.Evidence {
		anchors[anchor.Height] = anchor.BlockHash
	}
	blocks, used := map[int64]blockView{}, map[string]bool{}
	last := int64(-1)
	for _, ref := range receipt.Blocks {
		blob, have := blockBlobs[ref.SHA256]
		if !have || used[ref.SHA256] || ref.Height <= last || !validHash(ref.Hash) || anchors[ref.Height] != ref.Hash {
			return fmt.Errorf("owned raw chain evidence binding changed")
		}
		used[ref.SHA256], last = true, ref.Height
		raw, err := recipeStoreReadBounded(recipeSourceBlobPath(root, ref.SHA256), parcelReplayMaxBytes079)
		if err != nil || len(raw) < 81 || int64(len(raw)) != blob.Bytes {
			return fmt.Errorf("owned raw chain evidence unavailable: %v", err)
		}
		block, err := parseBlockDetailed(ref.Height, ref.Hash, raw[:80], raw, "owned ordinary chain evidence", false)
		if err != nil || !integrityVerified(block) {
			return fmt.Errorf("owned raw chain evidence integrity: %v", err)
		}
		blocks[ref.Height] = block
	}
	k, _ := recipeParseChainEvidenceKey(f.Key)
	if f.Value.Object["ok"].Bool {
		if k.Kind == "anchor" {
			if len(blocks) != 0 || anchors[k.Height] != k.Hash {
				return fmt.Errorf("owned anchor has unexpected raw evidence")
			}
			blocks[k.Height] = blockView{Height: k.Height, Hash: k.Hash}
		}
		if k.Kind == "spend" {
			block, have := blocks[k.Height]
			if !have || block.Hash != k.Hash || k.TxIndex >= len(block.Transactions) || block.Transactions[k.TxIndex].TxID != k.TxID || uint64(k.Vout) >= uint64(len(block.Transactions[k.TxIndex].Outputs)) {
				return fmt.Errorf("owned spend source incarnation unavailable")
			}
		} else {
			value, err := recipeChainEvidenceRawValue(f.Key, blocks)
			if err != nil || indexDigest(value) != indexDigest(f.Value) {
				return fmt.Errorf("owned chain evidence differs from raw projection: %v", err)
			}
		}
	}
	negative := f.Value.Object["ok"].Bool && k.Kind == "spend" && f.Value.Object["confirmed_state"].Text == "unspent_at_snapshot"
	if !negative {
		if receipt.Negative != nil || attestation != nil {
			return fmt.Errorf("unexpected negative chain evidence")
		}
		return ctx.Err()
	}
	n := receipt.Negative
	point := satlinePoint{Height: k.Height, BlockHash: k.Hash, TxIndex: k.TxIndex, TxID: k.TxID, Vout: k.Vout, Offset: k.Offset}
	if n == nil || attestation == nil || !f.Value.Object["snapshot_present"].Bool || n.Point != point || n.Through < k.Through || n.Through != int64(f.Value.Object["snapshot_height"].Uint) || attestation.Schema != 1 || indexDigest(*attestation) != n.Attestation || attestation.Point != point || attestation.Through != n.Through || attestation.BlockCount != n.Through-point.Height+1 || attestation.Evaluation != "locally_evaluated_complete_no_spend_v1" || !validHash(attestation.HashListDigest) || !validHash(attestation.MAC) || anchors[n.Through] != attestation.EndHash || attestation.EndHash != f.Value.Object["snapshot_hash"].Text {
		return fmt.Errorf("owned complete no-spend chain evidence changed")
	}
	return ctx.Err()
}
