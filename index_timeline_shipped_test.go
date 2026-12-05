package main

import (
	"context"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestTimelineShippedOnlyRetainedHeaderCoverage(t *testing.T) {
	a := independentTestApp(t)
	genesis, one := testGenesisBlockPayload(t), mainnetBlockOne(t)
	hashOnlyWorkbench(t, a, genesis, one, make([]byte, 80))
	defs := []indexDefinition{{ID: "headers"}, {ID: "blocks"}, {ID: blockHeightIndex}}
	snapshot := func() indexTimelineView {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			v := a.indexTimeline(defs, nil, nil)
			if timelineTrack(t, v, "blocks").RetainedCoverage.Complete {
				return v
			}
			if time.Now().After(deadline) {
				t.Fatal("retained coverage did not settle", v)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	check := func(v indexTimelineView, coverage, gaps []heightInterval) {
		t.Helper()
		if v.TipKnown || v.TipHeight != -1 || v.TipHash != "" || a.getStatus().HeaderCount != 0 {
			t.Fatal("sparse bodies advanced the header chain", v)
		}
		for _, id := range []string{"blocks", "headers"} {
			tr := timelineTrack(t, v, id)
			if !tr.CoverageComplete || !reflect.DeepEqual(tr.Coverage, coverage) || !reflect.DeepEqual(tr.Gaps, gaps) {
				t.Fatalf("unexpected %s inventory: %+v", id, tr)
			}
		}
		headers := timelineTrack(t, v, "headers")
		if len(headers.Sources[0].Ranges) != 0 || headers.Sources[0].Complete {
			t.Fatal("claimed independent header validation", headers)
		}
		if len(coverage) > 0 && (len(headers.Sources) != 2 || headers.Sources[1].Verification != "shipped_hash_match" || !reflect.DeepEqual(headers.Sources[1].Ranges, coverage)) {
			t.Fatal("missing sparse provenance", headers)
		}
	}
	check(snapshot(), []heightInterval{}, []heightInterval{{0, 2}})
	target, err := a.blockHashTarget(1)
	if err != nil {
		t.Fatal(err)
	}
	b, err := parseBlockAtTarget(target, one, "fixture", false)
	if err != nil || b.Verification.HeaderChainMatch {
		t.Fatal(err, b.Verification)
	}
	record, err := retainVerifiedRawBlock(context.Background(), a.dataDir, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	check(snapshot(), []heightInterval{{1, 1}}, []heightInterval{{0, 0}, {2, 2}})
	// A synced prefix may touch the sparse range without inheriting its provenance.
	timelineWrite(t, a.headersPath, genesis[:80])
	partial := snapshot()
	tr := timelineTrack(t, partial, "headers")
	if partial.TipHeight != 0 || !reflect.DeepEqual(tr.Coverage, []heightInterval{{0, 1}}) || !reflect.DeepEqual(tr.Sources[0].Ranges, []heightInterval{{0, 0}}) || !reflect.DeepEqual(tr.Sources[1].Ranges, []heightInterval{{1, 1}}) {
		t.Fatal(partial)
	}
	if err := os.Remove(a.headersPath); err != nil {
		t.Fatal(err)
	}
	prunes := rawSegmentPruneState{Schema: 3, Locations: []rawSegmentLocation{*record.RawBody.Segment}}
	prunes.Digest = indexDigest(prunes)
	if err := atomicWriteJSON(rawSegmentPrunePath(a.dataDir), prunes); err != nil {
		t.Fatal(err)
	}
	rawCoverageInvalidated(a.dataDir)
	check(snapshot(), []heightInterval{}, []heightInterval{{0, 2}})
}
