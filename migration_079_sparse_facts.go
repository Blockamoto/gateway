package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"

	"./internal/updateapply"
)

// A sparse layer owns just its advertised field. Values and scripts can each
// exist without a spender index, even when a shared page contains both.
func migration079SparseFacts(id string, m migration079Manifest, headers []byte, staged *bTrackStore, fields bTXIOFields, layer *migration079ComparisonLayer) error {
	if id != "txio-values" && id != "txio-scripts" {
		return fmt.Errorf("unknown sparse output layer")
	}
	limit := int64(len(headers) / 80)
	members, err := migration079Membership(m.Source, id, limit)
	if err != nil {
		return err
	}
	heights := make([]int64, 0, len(members))
	for h := range members {
		heights = append(heights, h)
	}
	sort.Slice(heights, func(i, j int) bool { return heights[i] < heights[j] })
	layer.MembershipDigest = indexDigest(members)
	layer.LegacyBlocks = int64(len(members))
	for _, h := range heights {
		digest := members[h].Commit
		path := filepath.Join(sparseOutputLayerDir(m.Source, id), "commits", digest+".json")
		if err := updateapply.CheckPath(path); err != nil {
			return err
		}
		if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("missing or unsafe sparse output receipt at height %d", h)
		}
		r, err := readSparseOutputLayer(m.Source, id, digest)
		if err != nil {
			return fmt.Errorf("height %d: %w", h, err)
		}
		sum := hash256(headers[h*80 : h*80+80])
		if r.Height != h || r.BlockHash != reverseHex(sum[:]) {
			return fmt.Errorf("sparse output receipt differs from selected header at height %d", h)
		}
		_, txs, err := migration079StagedTXIO(staged, fields, h, r.BlockHash, m.Evidence.BodyRanges)
		if err != nil {
			return fmt.Errorf("height %d: %w", h, err)
		}
		v, s, err := migration079VerifyFacts(m.Source, h, r.BlockHash, nil, txs, migration079FactSet{values: id == "txio-values", scripts: id == "txio-scripts", refs: r.OutputFacts})
		if err != nil {
			return fmt.Errorf("height %d: %w", h, err)
		}
		if txs == nil {
			// Without a body we can validate the referenced facts but cannot
			// establish how many outputs the original block contained.
			if layer.FirstLegacyOnly == nil {
				height := h
				layer.FirstLegacyOnly = &height
			}
			layer.LegacyOnlyBlocks++
			continue
		}
		layer.ComparedBlocks++
		layer.ComparedRows += v + s
	}
	after, err := migration079Membership(m.Source, id, limit)
	if err != nil || !reflect.DeepEqual(members, after) {
		return fmt.Errorf("sparse output membership changed during comparison")
	}
	layer.finish(m.Evidence.BodyCount)
	return nil
}
