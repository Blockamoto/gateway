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
	Receipt                             string
	Locator, Spender, ContinuousLocator migration079ComparisonLayer
}
type migration079ComparisonLayer struct {
	State, MembershipDigest                                                       string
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
		for _, height := range heights {
			hit, n, err := migration079CompareHeight(reader, staged, fields, members[height], headers, height, m.Evidence.BodyRanges)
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
	if err := migration079ContinuousLocator(m, headers, staged, fields, &report.ContinuousLocator); err != nil {
		return report, fmt.Errorf("continuous tx-locator: %w", err)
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

func migration079CompareHeight(reader *indexStore, staged *bTrackStore, fields bTXIOFields, member migration079Member, headers []byte, h int64, ranges []bTrackRange) (bool, int, error) {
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
	return migration079CompareBatch(reader, staged, fields, b, headers, ranges)
}

func migration079CompareBatch(reader *indexStore, staged *bTrackStore, fields bTXIOFields, b indexBatch, headers []byte, ranges []bTrackRange) (bool, int, error) {
	c := b.Checkpoint
	h := c.Height
	var rows []transactionLocatorEntry
	if reader.definition.ID == "tx-locator" {
		rows = transactionBatchEntries(b)
		if err := migration079LocatorRoot(rows, headers[h*80:h*80+80]); err != nil {
			return false, 0, err
		}
	}
	i := sort.Search(len(ranges), func(i int) bool { return ranges[i].End >= h })
	if i == len(ranges) || ranges[i].Start > h {
		return false, 0, nil
	}
	if staged == nil {
		return false, 0, fmt.Errorf("missing staged recipe")
	}
	ctx := context.Background()
	body, _, found, err := staged.Read(ctx, h, c.BlockHash)
	var result bTrackResult
	if err != nil || !found || json.Unmarshal(body, &result) != nil || result.Height != h || result.Hash != c.BlockHash || result.Index != staged.trackID || result.Revision != staged.revision {
		return false, 0, fmt.Errorf("missing or damaged staged answer")
	}
	txs, err := bTXIORows(ctx, result, fields)
	if err != nil {
		return false, 0, err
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
	if err := migration079CompareSpends(reader, b, result, txs, headers); err != nil {
		return false, 0, err
	}
	return true, len(b.Spenders.Rows), nil
}

// Resolve the immutable translation exactly once per batch. Avoid any live
// locator API here as the original index can attempt automatic repair.
func migration079CompareSpends(reader *indexStore, b indexBatch, r bTrackResult, txs []bTXIOTx, headers []byte) error {
	p := b.Spenders
	if p == nil || len(txs) == 0 || len(txs) != len(r.Transactions) || r.Height < 0 || r.Height >= int64(len(headers)/80) {
		return fmt.Errorf("incomplete staged transaction inventory")
	}
	switch p.Version {
	case 0:
		if len(p.Origins) != 0 {
			return fmt.Errorf("unexpected legacy spender origins")
		}
	case 2:
		if len(p.Origins) != len(txs) {
			return fmt.Errorf("incomplete TXIO origins")
		}
	case 3:
		if reader == nil || !recipeStoreHashValid(p.LocatorRef) || len(p.OutputCounts) != len(txs) || uint64(p.TransactionCount) != uint64(len(txs)) {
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
		if bridge.Height != r.Height || bridge.BlockHash != r.Hash || len(bridge.Transactions) != len(txs) || len(p.OutputCounts) != len(txs) {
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
	if p.Version != 0 && len(origins) != len(txs) {
		return fmt.Errorf("TXIO origin count differs")
	}
	for i, o := range origins {
		if i >= len(txs) || i >= len(r.Transactions) || o.TxIndex != i || o.TxID != r.Transactions[i].ID || int(o.Outputs) != len(txs[i].Outputs) ||
			p.Version == 3 && (i >= len(p.OutputCounts) || p.OutputCounts[i] != o.Outputs) {
			return fmt.Errorf("TXIO origin %d differs", i)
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
	n := 0
	for i := 1; i < len(txs); i++ {
		for vin, in := range txs[i].Inputs {
			if n >= len(p.Rows) || in.N == nil {
				return fmt.Errorf("missing spend %d:%d", i, vin)
			}
			row := p.Rows[n]
			if p.Version == 3 {
				row.TxID = origins[i].TxID
				row.PrevTxID = pending[uint32(n)]
				if row.Output != "" {
					pos, ok := parseBODCoordinate(row.Output)
					if !ok || pos.Kind != coordOutput || pos.IOIndex < 0 || uint64(pos.IOIndex) != uint64(row.Vout) || pos.Height < 0 || pos.Height > r.Height || pos.TxIndex < 0 ||
						pos.Height == r.Height && (pos.TxIndex >= i || pos.TxIndex >= len(origins) || row.Vout >= origins[pos.TxIndex].Outputs) {
						return fmt.Errorf("invalid predecessor")
					}
					if parent, ok := parents[row.Output]; ok {
						if parent.BlockHash != p.CreationAnchors[strconv.FormatInt(pos.Height, 10)] || pos.Height == r.Height && parent.TxID != origins[pos.TxIndex].TxID {
							return fmt.Errorf("parent anchor differs")
						}
						row.PrevTxID = parent.TxID
					} else if pos.Height == r.Height {
						row.PrevTxID = origins[pos.TxIndex].TxID
					}
				}
			} else {
				row = txioSpendRow(p, n)
			}
			if row.TxIndex != i || row.Vin != vin || row.TxID != r.Transactions[i].ID || row.PrevTxID != in.ID || row.Vout != *in.N {
				return fmt.Errorf("spend differs at transaction %d input %d", i, vin)
			}
			n++
		}
	}
	if n != len(p.Rows) {
		return fmt.Errorf("unexpected extra spend")
	}
	return nil
}
