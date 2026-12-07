package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"

	"./internal/updateapply"
)

// Compare sparse and continuous receipts separately. A missing retained block is a
// coverage difference, never an empty answer and never a reason to fetch.
type migration079Comparison struct {
	Receipt                                                string
	Locator, Spender, ContinuousLocator, ContinuousSpender migration079ComparisonLayer
	SparseValues, SparseScripts                            migration079ComparisonLayer
}
type migration079ComparisonLayer struct {
	Active                                                                        *migration079ActiveReport  `json:",omitempty"`
	Reverse                                                                       *migration079ReverseReport `json:",omitempty"`
	State, MembershipDigest                                                       string
	SpendEvidence                                                                 *migration079SpendCoverage `json:",omitempty"`
	LegacyBlocks, ComparedBlocks, LegacyOnlyBlocks, StageOnlyBlocks, ComparedRows int64
	FirstLegacyOnly                                                               *int64
}
type migration079Member struct{ Commit, Hash string }

func migration079Membership(root, id string, limit int64) (map[int64]migration079Member, error) {
	out := map[int64]migration079Member{}
	path := filepath.Join(root, "indexes", "browse", id, "head.json")
	if err := updateapply.CheckPath(path); err != nil {
		return nil, err
	}
	if stat, err := os.Lstat(path); err == nil {
		if !stat.Mode().IsRegular() {
			return nil, fmt.Errorf("invalid sparse head")
		}
		raw, err := recipeStoreReadBounded(path, indexBrowseBudget)
		var head indexBrowseHead
		if err != nil || json.Unmarshal(raw, &head) != nil || head.Schema != 1 || head.Blocks == nil {
			return nil, fmt.Errorf("invalid sparse head")
		}
		for key, commit := range head.Blocks {
			h, err := strconv.ParseInt(key, 10, 64)
			if err != nil || h < 0 || h >= limit || strconv.FormatInt(h, 10) != key || !recipeStoreHashValid(commit) {
				return nil, fmt.Errorf("invalid sparse member %q", key)
			}
			out[h] = migration079Member{Commit: commit}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if id == "tx-locator" {
		// This is the original point visibility order, with windows taking
		// precedence over older leaves and both superseding head membership.
		err := walkBrowseTXPoints(context.Background(), root, func(p indexBrowseTXPoint) error {
			if p.Height < 0 || p.Height >= limit || !recipeStoreHashValid(p.Commitment) || !recipeStoreHashValid(p.BlockHash) {
				return fmt.Errorf("invalid locator point at %d", p.Height)
			}
			out[p.Height] = migration079Member{p.Commitment, p.BlockHash}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func migration079Compare(m migration079Manifest, headers []byte) (migration079Comparison, error) {
	report := migration079Comparison{Receipt: m.Checksum}
	var staged *bTrackStore
	var fields bTXIOFields
	if m.Projection != nil {
		var err error
		staged, err = openBTrackStore(filepath.Join(m.Stage, "profile"), m.Projection.ID, m.Projection.Revision)
		if err != nil {
			return report, err
		}
		fields, err = bTXIOSources(*m.Projection)
		if err != nil {
			return report, err
		}
	}
	for _, id := range []string{"tx-locator", "txo-spender"} {
		layer := &report.Locator
		if id == "txo-spender" {
			layer = &report.Spender
		}
		members, err := migration079Membership(m.Source, id, m.Evidence.HeaderCount)
		if err != nil {
			return report, fmt.Errorf("%s: %w", id, err)
		}
		layer.MembershipDigest = indexDigest(members)
		layer.LegacyBlocks = int64(len(members))
		heights := make([]int64, 0, len(members))
		for h := range members {
			heights = append(heights, h)
		}
		sort.Slice(heights, func(i, j int) bool { return heights[i] < heights[j] })
		d, err := findIndexDefinition(id)
		if err != nil {
			return report, err
		}
		reader := &indexStore{profileRoot: m.Source, dir: filepath.Join(m.Source, "indexes", "browse", id), definition: d}
		check := &migration079SpendCheck{layer: layer}
		for _, height := range heights {
			hit, n, err := migration079CompareHeight(reader, staged, fields, members[height], headers, height, m.Evidence.BodyRanges, check)
			if err != nil {
				return report, fmt.Errorf("%s at height %d: %w", id, height, err)
			}
			if hit {
				layer.ComparedBlocks++
				layer.ComparedRows += int64(n)
			} else {
				if layer.FirstLegacyOnly == nil {
					v := height
					layer.FirstLegacyOnly = &v
				}
				layer.LegacyOnlyBlocks++
			}
		}
		layer.finish(m.Evidence.BodyCount)
		after, err := migration079Membership(m.Source, id, m.Evidence.HeaderCount)
		if err != nil || !reflect.DeepEqual(members, after) {
			return report, fmt.Errorf("%s sparse membership changed", id)
		}
	}
	if err := migration079Continuous("tx-locator", m, headers, staged, fields, &report.ContinuousLocator); err != nil {
		return report, fmt.Errorf("continuous tx-locator: %w", err)
	}
	if err := migration079Continuous("txo-spender", m, headers, staged, fields, &report.ContinuousSpender); err != nil {
		return report, fmt.Errorf("continuous txo-spender: %w", err)
	}
	for _, id := range []string{"txio-values", "txio-scripts"} {
		layer := &report.SparseValues
		if id == "txio-scripts" {
			layer = &report.SparseScripts
		}
		if err := migration079SparseFacts(id, m, headers, staged, fields, layer); err != nil {
			return report, fmt.Errorf("sparse %s: %w", id, err)
		}
	}
	return report, nil
}

func (layer *migration079ComparisonLayer) finish(bodyCount int64) {
	layer.StageOnlyBlocks = bodyCount - layer.ComparedBlocks
	switch {
	case layer.ComparedBlocks == 0:
		layer.State = "no_overlap"
	case layer.LegacyOnlyBlocks != 0 || layer.StageOnlyBlocks != 0:
		layer.State = "partial"
	default:
		layer.State = "matched"
	}
}

func migration079CompareHeight(reader *indexStore, staged *bTrackStore, fields bTXIOFields, member migration079Member, headers []byte, h int64, ranges []bTrackRange, check *migration079SpendCheck) (bool, int, error) {
	if reader == nil || h < 0 || h >= int64(len(headers)/80) || !recipeStoreHashValid(member.Commit) {
		return false, 0, fmt.Errorf("invalid sparse commitment or height")
	}
	path := filepath.Join(reader.dir, "commits", member.Commit+".json")
	if err := updateapply.CheckPath(path); err != nil {
		return false, 0, err
	}
	if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() {
		return false, 0, fmt.Errorf("missing or unsafe sparse commit")
	}
	raw, err := recipeStoreReadBounded(path, indexBrowseBudget)
	if err != nil {
		return false, 0, err
	}
	b, err := reader.validateBatchBytes(member.Commit, raw)
	if err != nil {
		return false, 0, err
	}
	c := b.Checkpoint
	header := headers[h*80 : h*80+80]
	sum := hash256(header)
	if c.Height != h || c.From != h || c.PreviousCommitment != "" || c.BlockHash != reverseHex(sum[:]) ||
		member.Hash != "" && member.Hash != c.BlockHash || b.PreviousBlockHash != reverseHex(header[4:36]) {
		return false, 0, fmt.Errorf("sparse receipt does not match the selected header")
	}
	var expected string
	if b.TransactionLocator != nil {
		expected = indexDigest(struct{ Block, Selection, Source string }{c.BlockHash, b.TransactionLocator.Selection, b.TransactionLocator.SourceCommitment})
	} else if b.Spenders != nil {
		anchors := b.Spenders.CreationAnchors
		// The original V3 writer hashed its allocated empty map before
		// omitempty removed it from the checkpoint payload.
		if anchors == nil && b.Spenders.Version == 3 {
			anchors = map[string]string{}
		}
		expected = indexDigest(anchors)
	} else {
		return false, 0, fmt.Errorf("unsupported sparse payload")
	}
	if c.DependencyFingerprint != expected {
		return false, 0, fmt.Errorf("sparse dependency identity differs")
	}
	return migration079CompareBatch(reader, staged, fields, b, headers, ranges, check)
}

func migration079StagedTXIO(staged *bTrackStore, fields bTXIOFields, h int64, hash string, ranges []bTrackRange) (bTrackResult, []bTXIOTx, error) {
	i := sort.Search(len(ranges), func(i int) bool { return ranges[i].End >= h })
	if i == len(ranges) || ranges[i].Start > h {
		return bTrackResult{Height: h, Hash: hash}, nil, nil
	}
	if staged == nil {
		return bTrackResult{}, nil, fmt.Errorf("missing staged recipe")
	}
	ctx := context.Background()
	body, _, found, err := staged.Read(ctx, h, hash)
	var result bTrackResult
	if err != nil || !found || json.Unmarshal(body, &result) != nil || result.Height != h || result.Hash != hash || result.Index != staged.trackID || result.Revision != staged.revision {
		return bTrackResult{}, nil, fmt.Errorf("missing or damaged staged answer")
	}
	txs, err := bTXIORows(ctx, result, fields)
	if err != nil {
		return bTrackResult{}, nil, err
	}
	return result, txs, nil
}

func migration079CompareBatch(reader *indexStore, staged *bTrackStore, fields bTXIOFields, b indexBatch, headers []byte, ranges []bTrackRange, check *migration079SpendCheck) (bool, int, error) {
	c := b.Checkpoint
	h := c.Height
	var rows []transactionLocatorEntry
	if reader.definition.ID == "tx-locator" {
		rows = transactionBatchEntries(b)
		if err := migration079LocatorRoot(rows, headers[h*80:h*80+80]); err != nil {
			return false, 0, err
		}
	}
	result, txs, err := migration079StagedTXIO(staged, fields, h, c.BlockHash, ranges)
	if err != nil {
		return false, 0, err
	}
	if rows != nil && txs == nil {
		return false, 0, nil
	}
	if rows != nil {
		if len(rows) != len(txs) || len(rows) != len(result.Transactions) {
			return false, 0, fmt.Errorf("transaction count differs")
		}
		for i, r := range rows {
			if int(r.TxIndex) != i || result.Transactions[i].Index != i || r.TxID != result.Transactions[i].ID {
				return false, 0, fmt.Errorf("transaction %d identity differs", i)
			}
		}
		return true, len(rows), nil
	}
	if check == nil || check.layer == nil {
		return false, 0, fmt.Errorf("missing spend comparison context")
	}
	var refs []migration079Funding
	if err := migration079CompareSpends(reader, b, result, txs, headers, &refs); err != nil {
		return false, 0, err
	}
	if err := check.layer.checkSpendCoverage(reader.head, b, reader, txs, check.continuous); err != nil {
		return false, 0, err
	}
	err = check.layer.SpendEvidence.checkFunding(refs, result, func(height int64) ([]bTrackTransaction, error) {
		return check.inventory(height, func(h int64) ([]bTrackTransaction, error) {
			if len(ranges) == 0 {
				return nil, nil
			}
			hash := hash256(headers[h*80 : h*80+80])
			funding, _, err := migration079StagedTXIO(staged, fields, h, reverseHex(hash[:]), ranges)
			return funding.Transactions, err
		})
	})
	if err != nil {
		return false, 0, err
	}
	if txs == nil {
		return false, 0, nil
	}
	return true, len(b.Spenders.Rows), nil
}

// Resolve the immutable translation exactly once per batch. Avoid any live
// locator API here as the original index can attempt automatic repair.
func migration079CompareSpends(reader *indexStore, b indexBatch, r bTrackResult, txs []bTXIOTx, headers []byte, funding *[]migration079Funding) error {
	p := b.Spenders
	compare := txs != nil
	if p == nil || r.Height < 0 || r.Height >= int64(len(headers)/80) || compare && (len(txs) == 0 || len(txs) != len(r.Transactions)) {
		return fmt.Errorf("incomplete staged transaction inventory")
	}
	if p.Version != 3 && (p.TransactionCount != 0 || len(p.OutputCounts) != 0 || p.LocatorRef != "" || len(p.PendingTranslations) != 0 || len(p.OutputFacts) != 0 || p.Values || p.Scripts) {
		return fmt.Errorf("unexpected positional spend metadata")
	}
	switch p.Version {
	case 0:
		if len(p.Origins) != 0 || len(p.CreationAnchors) != 0 || len(p.PreviousTransactions) != 0 {
			return fmt.Errorf("unexpected legacy spender origins")
		}
	case 2:
		if len(p.Origins) == 0 {
			return fmt.Errorf("missing TXIO origins")
		}
	case 3:
		if reader == nil || !recipeStoreHashValid(p.LocatorRef) || len(p.OutputCounts) == 0 || uint64(p.TransactionCount) != uint64(len(p.OutputCounts)) {
			return fmt.Errorf("invalid TXIO catalogue reference or dimensions")
		}
	default:
		return fmt.Errorf("unsupported TXIO version")
	}
	origins := p.Origins
	pending := map[uint32]string{}
	parents := map[string]txioTranslationParent{}
	if p.Version == 3 {
		file := filepath.Join(reader.txioTranslationStore().dir, "commits", p.LocatorRef+".json")
		if err := updateapply.CheckPath(file); err != nil {
			return err
		}
		if fi, err := os.Lstat(file); err != nil || !fi.Mode().IsRegular() {
			return fmt.Errorf("missing or unsafe TXIO translation")
		}
		bridge, err := reader.readTXIOTranslation(context.Background(), p.LocatorRef)
		if err != nil {
			return err
		}
		if bridge.Height != r.Height || bridge.BlockHash != r.Hash || len(bridge.Transactions) != len(p.OutputCounts) {
			return fmt.Errorf("TXIO translation identity differs")
		}
		origins = bridge.Transactions
		for _, v := range bridge.Parents {
			parents[v.Output] = v
		}
		for _, v := range p.PendingTranslations {
			pending[v.Row] = v.PrevTxID
		}
	}
	if p.Version != 0 {
		if compare && len(origins) != len(txs) {
			return fmt.Errorf("TXIO origin count differs")
		}
		ids := make([]transactionLocatorEntry, len(origins))
		for i, o := range origins {
			if o.TxIndex != i || o.Outputs == 0 || p.Version == 3 && p.OutputCounts[i] != o.Outputs || compare && (o.TxID != r.Transactions[i].ID || r.Transactions[i].Index != i || int(o.Outputs) != len(txs[i].Outputs)) {
				return fmt.Errorf("TXIO origin %d differs", i)
			}
			ids[i] = transactionLocatorEntry{TxIndex: uint32(i), TxID: o.TxID}
		}
		if err := migration079LocatorRoot(ids, headers[80*r.Height:80*r.Height+80]); err != nil {
			return err
		}
	}
	for k, anchor := range p.CreationAnchors {
		h, err := strconv.ParseInt(k, 10, 64)
		if err != nil || h < 0 || h > r.Height || h >= int64(len(headers)/80) {
			return fmt.Errorf("invalid creation anchor")
		}
		sum := hash256(headers[80*h : 80*h+80])
		if reverseHex(sum[:]) != anchor {
			return fmt.Errorf("creation anchor differs at %d", h)
		}
	}
	// Every non-coinbase transaction must have an ordered, nonempty input list.
	lastTx, lastVin := 0, -1
	type outpoint struct {
		id string
		n  uint32
	}
	spent := make(map[outpoint]bool, len(p.Rows))
	for n, row := range p.Rows {
		i, vin := row.TxIndex, row.Vin
		if i < 1 || i != lastTx && i != lastTx+1 || i != lastTx && vin != 0 || i == lastTx && vin != lastVin+1 || p.Version != 0 && i >= len(origins) {
			return fmt.Errorf("discontinuous spend at row %d", n)
		}
		lastTx, lastVin = i, vin
		var pos bodCoordinate
		if row.Output != "" && (p.Version == 3 || funding != nil) {
			var err error
			pos, err = parseTXIOPosition("output", row.Output)
			if err != nil || pos.Height < 0 || pos.Height > r.Height || pos.TxIndex < 0 || uint64(pos.IOIndex) != uint64(row.Vout) || pos.Height == r.Height && (pos.TxIndex >= i || p.Version != 0 && row.Vout >= origins[pos.TxIndex].Outputs) {
				return fmt.Errorf("invalid funding position at row %d", n)
			}
		}
		if p.Version == 3 {
			row.TxID = origins[i].TxID
			row.PrevTxID = pending[uint32(n)]
			if row.Output != "" {
				if parent, ok := parents[row.Output]; ok {
					if parent.BlockHash != p.CreationAnchors[strconv.FormatInt(pos.Height, 10)] || pos.Height == r.Height && parent.TxID != origins[pos.TxIndex].TxID {
						return fmt.Errorf("parent anchor differs")
					}
					row.PrevTxID = parent.TxID
					delete(parents, row.Output)
				} else if pos.Height == r.Height {
					row.PrevTxID = origins[pos.TxIndex].TxID
				}
			}
		} else {
			row = txioSpendRow(p, n)
		}
		key := outpoint{row.PrevTxID, row.Vout}
		if !validHash(row.PrevTxID) || spent[key] {
			return fmt.Errorf("missing or duplicate outpoint at row %d", n)
		}
		spent[key] = true
		if funding != nil && row.Output != "" {
			if pos.Height == r.Height && p.Version == 2 && origins[pos.TxIndex].TxID != row.PrevTxID {
				return fmt.Errorf("same-block funding differs at row %d", n)
			}
			*funding = append(*funding, migration079Funding{pos.Height, pos.TxIndex, pos.IOIndex, row.PrevTxID})
		}
		if compare {
			if i >= len(txs) || vin < 0 || vin >= len(txs[i].Inputs) {
				return fmt.Errorf("unexpected spend %d:%d", i, vin)
			}
			in := txs[i].Inputs[vin]
			if in.N == nil || row.TxID != r.Transactions[i].ID || row.PrevTxID != in.ID || row.Vout != *in.N {
				return fmt.Errorf("spend differs at transaction %d input %d", i, vin)
			}
		}
	}
	if len(parents) != 0 || p.Version != 0 && lastTx+1 != len(origins) {
		return fmt.Errorf("unmatched TXIO parents or missing spends")
	}
	if compare {
		count := 0
		for _, tx := range txs[1:] {
			count += len(tx.Inputs)
		}
		if count != len(p.Rows) || lastTx+1 != len(txs) {
			return fmt.Errorf("incomplete spend inventory")
		}
	}
	return nil
}
