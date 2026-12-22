package main

import (
	"bytes"
	"context"
	"os"
	"slices"
	"testing"
)

func TestRC9Retention(t *testing.T) {
	for _, mode := range []string{"extract", "collapse", "drop-blocks"} {
		t.Run(mode, func(t *testing.T) {
			a, _, b, _ := tablePeerFixture(t)
			m := fieldTest(t, a)
			ctx := context.Background()
			if mode == "extract" {
				fieldTestBlocks(t, a, b, 1, 2, 3)
			} else {
				for _, j := range []int{1, 2, 3} {
					v, e := parseBlockAtTarget(columnTarget(int64(j), b[j][:80]), b[j], "test", false)
					if e != nil {
						t.Fatal(e)
					}
					if _, e = retainVerifiedRawBlock(ctx, a.dataDir, v, nil); e != nil {
						t.Fatal(e)
					}
				}
			}
			x := fieldSelect(t, a, "outputs.value_sats", 1, 3, false)
			y := fieldSelect(t, a, "outputs.script_pubkey", 1, 3, false)
			if mode != "extract" {
				x.Fields = append(x.Fields, "expanded")
				y.Fields = append(y.Fields, "expanded")
			}
			fieldPost(t, m, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{x, y}}, 200)
			fieldWait(t, a, func(s *fieldRunView) bool { return s.State == "complete" })
			service := a.fieldRun.service
			q := retentionRequest{Action: "review", Tracks: []string{"outputs.script_pubkey"}}
			if mode == "drop-blocks" {
				q.Tracks = []string{"source.block"}
			}
			v, err := service.retention(ctx, q)
			if err != nil || len(v.Ranges) == 0 || len(v.Blockers) > 0 {
				t.Fatal(v, err)
			}
			if mode == "extract" {
				rng := v.Ranges[0]
				h := windowPin(t, a)
				h.live = false
				head, e := h.readHead(rng.ID)
				if e != nil {
					t.Fatal(e)
				}
				lookup := secondaryRequest{Source: secondarySource{Kind: "segments", ID: rng.ID, Revision: head.revision()}, Table: "outputs", Field: "value_sats"}
				ix := secondaryBuildTest(t, m, lookup, "")
				blocked, err := service.retention(ctx, q)
				if err != nil || len(blocked.Blockers) == 0 {
					t.Fatal("missing dependent lookup", blocked, err)
				}
				lookup.Action, lookup.Previous = "remove", ix.ETag
				secondaryCall(t, m, lookup, 200, nil)
			}
			q.Action = "remove"
			q.Previous = genesisHashDisplay
			if _, err = service.retention(ctx, q); err == nil {
				t.Fatal("stale review")
			}
			q.Previous = v.Revision
			if v, err = service.retention(ctx, q); err != nil || !v.Removed {
				t.Fatal(v, err)
			}
			p := windowPin(t, a)
			p.live = false
			ids, err := p.listHeads()
			if err != nil || len(ids) != 1 {
				t.Fatal(ids, err)
			}
			h, err := p.readHead(ids[0])
			if err != nil || h.Plan.Fields.has("outputs.script_pubkey") != (mode == "drop-blocks") || h.Plan.Fields.has("expanded") != (mode == "collapse") {
				t.Fatal(h, err)
			}
			part, _, err := h.openChunk(ctx, p, 0)
			if err != nil || !slices.Equal(part.amounts, []uint64{5000000000, 5000000000, 5000000000}) {
				t.Fatal(err)
			}
			if mode == "drop-blocks" {
				if _, e := os.Stat(rawSegmentDir(a.dataDir)); !os.IsNotExist(e) {
					t.Fatal("archive still retained", e)
				}
				return
			}
			if mode == "collapse" {
				target := columnTarget(1, b[1][:80])
				receipt, err := rawBodyCatalogReceipt(ctx, a.dataDir, target)
				if err != nil || receipt == nil {
					t.Fatal(err)
				}
				raw, _, err := readRawSegment(a.dataDir, target, receipt)
				if err != nil || !bytes.Equal(raw, b[1]) {
					t.Fatal("lost full block", err)
				}
			}
			q = retentionRequest{Action: "review", Tracks: []string{"outputs.value_sats"}}
			v, err = service.retention(ctx, q)
			if err != nil {
				t.Fatal(err)
			}
			q.Action = "remove"
			q.Previous = v.Revision
			if _, err = service.retention(ctx, q); err != nil {
				t.Fatal(err)
			}
			ids, err = p.listHeads()
			if err != nil || len(ids) != 0 {
				t.Fatal(ids, err)
			}
		})
	}
}
