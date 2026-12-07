package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"./internal/updateapply"
)

// Check the ordered IDs against the selected header even where no body was
// retained. This authenticates the list, not a staged answer or reverse index.
func migration079LocatorRoot(rows []transactionLocatorEntry, header []byte) error {
	if len(header) != 80 || len(rows) == 0 || len(rows) > 100000 {
		return fmt.Errorf("invalid locator transaction count")
	}
	hashes := make([][32]byte, len(rows))
	for i, row := range rows {
		if int(row.TxIndex) != i || !recipeStoreHashValid(row.TxID) {
			return fmt.Errorf("invalid transaction at position %d", i)
		}
		id, err := displayHashRaw(row.TxID)
		if err != nil {
			return fmt.Errorf("invalid locator transaction ID at position %d", i)
		}
		hashes[i] = id
	}
	root := merkleRoot(hashes)
	if !bytes.Equal(root[:], header[36:68]) || merkleMutated(hashes) {
		return fmt.Errorf("ordered transaction IDs do not match the selected Merkle root or contain a mutated tree")
	}
	return nil
}

// The native head is a local visibility boundary even if peer publishing is
// disabled. Never open a live store here. Opening one can repair its indexes.
func migration079ContinuousHead(dir, id string) (indexHead, string, error) {
	var head indexHead
	path := filepath.Join(dir, "head.json")
	if err := updateapply.CheckPath(path); err != nil {
		return head, "", fmt.Errorf("unsafe index head path")
	}
	stat, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return head, "", nil
	}
	if err != nil || !stat.Mode().IsRegular() {
		return head, "", fmt.Errorf("unreadable index head")
	}
	raw, err := recipeStoreReadBounded(path, 16<<20)
	var pointer struct{ Commitment *string }
	if err != nil || json.Unmarshal(raw, &head) != nil || json.Unmarshal(raw, &pointer) != nil || pointer.Commitment == nil || head.Commitment != "" && !recipeStoreHashValid(head.Commitment) {
		return head, "", fmt.Errorf("invalid index head")
	}
	if head.LocatorLayout != "" && (id != "tx-locator" || head.LocatorLayout != indexLocatorPackedLayout) || head.Mode != "" && head.Mode != "lean" && head.Mode != "full" {
		return head, "", fmt.Errorf("unsupported index layout or mode")
	}
	if len(head.SatSavepoints) != 0 || head.SatSavepointsHash != "" {
		return head, "", fmt.Errorf("unexpected sat checkpoint metadata")
	}
	if id == "tx-locator" && (head.TXIOLayersSchema != 0 || head.TXIOLayersHash != "" || len(head.TXIOLayers) != 0 || head.TXIOLayersComplete) {
		return head, "", fmt.Errorf("unexpected TXIO head metadata")
	}
	if id == "txo-spender" && head.TXIOLayersSchema != 0 && head.Commitment == "" {
		if err := validateTXIOLayerCoverage(head, nil); err != nil {
			return head, "", err
		}
	}
	return head, recipeStoreHash(raw), nil
}

// Walk back one immutable checkpoint at a time. Requiring height to decrease
// by exactly one bounds the walk and detects cycles without a chain-sized map.
func migration079Continuous(id string, m migration079Manifest, headers []byte, staged *bTrackStore, fields bTXIOFields, layer *migration079ComparisonLayer) error {
	dir := filepath.Join(m.Source, "indexes", id)
	head, digest, err := migration079ContinuousHead(dir, id)
	if err != nil {
		return err
	}
	if m.Legacy != nil {
		var recorded string
		for _, o := range m.Legacy.Observed {
			if o.ID == id {
				recorded = o.HeadSHA256
				break
			}
		}
		if recorded != digest {
			return fmt.Errorf("head differs from staged inventory")
		}
	}
	if head.Commitment == "" {
		layer.State = "unavailable"
		layer.StageOnlyBlocks = m.Evidence.BodyCount
		return nil
	}
	d, err := findIndexDefinition(id)
	if err != nil {
		return err
	}
	if err := recipeNativeCheckStoreDefinition(d); err != nil {
		return err
	}
	reader := &indexStore{profileRoot: m.Source, dir: dir, definition: d, head: head}
	var reverse migration079ReverseSample
	var active migration079Active
	layer.MembershipDigest = head.Commitment
	next := head.Commitment
	var from, height int64
	for {
		if !recipeStoreHashValid(next) {
			return fmt.Errorf("missing or invalid predecessor commitment")
		}
		path := filepath.Join(dir, "commits", next+".json")
		if err := updateapply.CheckPath(path); err != nil {
			return fmt.Errorf("unsafe index checkpoint path")
		}
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("missing or unsafe index checkpoint %s", next)
		}
		data, err := recipeStoreReadBounded(path, 64<<20)
		if err != nil {
			return fmt.Errorf("unreadable index checkpoint %s", next)
		}
		b, err := reader.validateBatchBytes(next, data)
		if err != nil {
			return fmt.Errorf("index checkpoint %s: %w", next, err)
		}
		c := b.Checkpoint
		if layer.LegacyBlocks == 0 {
			from, height = c.From, c.Height
			if id == "txo-spender" && head.TXIOLayersSchema != 0 {
				if err := validateTXIOLayerCoverage(head, &c); err != nil {
					return err
				}
			}
		}
		if c.From != from || c.Height != height || height < 0 || height >= int64(len(headers)/80) || from < 0 || from > height {
			return fmt.Errorf("checkpoint gap or invalid range at height %d", height)
		}
		if layer.LegacyBlocks == 0 {
			active, err = migration079ReadActive(reader, &c)
			if err != nil {
				return err
			}
			layer.Active = &active.report
		}
		if err := active.check(height, next); err != nil {
			return err
		}
		header := headers[height*80 : height*80+80]
		hash := hash256(header)
		if reverseHex(hash[:]) != c.BlockHash || b.PreviousBlockHash != reverseHex(header[4:36]) {
			return fmt.Errorf("checkpoint ancestry differs at height %d", height)
		}
		var expected string
		if b.TransactionLocator != nil {
			expected = indexDigest(struct{ Block, Selection, Source string }{c.BlockHash, b.TransactionLocator.Selection, b.TransactionLocator.SourceCommitment})
		} else if b.Spenders != nil || (b.Bitcoin != nil && b.Numbering == nil && reusableBitcoinEvidence(b.Bitcoin) && (b.Bitcoin.TransactionCount == 0 || b.Bitcoin.TransactionCount == uint64(len(b.Bitcoin.TxIDs)))) {
			// Frozen dependency identity of both native spend and Bitcoin.TxIDs checkpoints.
			// Sparse spend receipts hash creation anchors instead.
			expected = indexDigest(struct{ Block, Parser, Reference string }{c.BlockHash, "gateway-inscription-occurrence-v1", "03c9b87b14fe1e2c38191b860a08988345ec4e5f"})
		} else {
			return fmt.Errorf("unsupported locator payload at height %d", height)
		}
		if c.DependencyFingerprint != expected {
			return fmt.Errorf("checkpoint dependency identity differs at height %d", height)
		}
		var checkOutputs func([]bTXIOTx) error
		if b.Spenders != nil {
			checkOutputs = func(txs []bTXIOTx) error { return layer.checkSpendCoverage(head, b, reader, txs) }
		}
		hit, n, err := migration079CompareBatch(reader, staged, fields, b, headers, m.Evidence.BodyRanges, checkOutputs)
		if err != nil {
			return fmt.Errorf("height %d: %w", height, err)
		}
		layer.LegacyBlocks++
		if hit {
			if id == "tx-locator" {
				reverse.add(b)
			}
			layer.ComparedBlocks++
			layer.ComparedRows += int64(n)
		} else {
			h := height
			layer.FirstLegacyOnly = &h
			layer.LegacyOnlyBlocks++
		}
		if height == from {
			if c.PreviousCommitment != "" {
				return fmt.Errorf("unexpected predecessor at start height %d", from)
			}
			break
		}
		next = c.PreviousCommitment
		height--
	}
	if id == "tx-locator" {
		layer.Reverse, err = reverse.verify(reader)
		if err != nil {
			return err
		}
	}
	_, after, err := migration079ContinuousHead(dir, id)
	if err != nil || after != digest {
		return fmt.Errorf("index head changed during comparison")
	}
	layer.finish(m.Evidence.BodyCount)
	return nil
}
