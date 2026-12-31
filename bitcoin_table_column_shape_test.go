package main

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

// Separate runs over a busy mainnet block. Use only the original header and
// public block bytes from the sample. Every write is in a new profile.
func TestRC9SharedShape(t *testing.T) {
	const at = 908657
	original := rc9ArchiveSample(t, at)
	ctx := context.Background()
	for _, name := range []string{"finite", "live"} {
		t.Run(name, func(t *testing.T) {
			a, _ := tableBodyFixture(t, 0)
			testBitcoinHeaders(t, a, os.Getenv("GATEWAY_TABLE_TEST_HEADERS"), at)
			installTableBody(t, a, original.verifiedRaw)
			mux := fieldTest(t, a)
			p := windowPin(t, a)
			p.live = name == "live"
			service := a.fieldRun.service
			build := func(field string) (tableSegmentHead, tableSegmentRef) {
				fields := []string{"header", field}
				var st tableSegmentStatus
				if !p.live {
					st = createSegment(t, mux, at, at, fields)
					st = segmentCall(t, mux, st.step("advance"), 200)
				} else {
					digest := hash256(original.verifiedRaw[:80])
					hash := reverseHex(digest[:])
					body, _ := json.Marshal(map[string]any{"action": "append", "previous": "", "from": at, "to": at, "fields": fields, "from_hash": hash, "to_hash": hash})
					st = liveCall(t, mux, string(body), 200)
				}
				if st.State != "ready" {
					t.Fatal(st)
				}
				head, err := p.readHead(st.ID)
				if err != nil {
					t.Fatal(err)
				}
				part, ref, err := head.openChunk(ctx, p, 0)
				if err != nil || len(part.transactions) != len(original.Transactions) || ref.Shape == "" {
					t.Fatalf("reopen failed %+v %v", ref, err)
				}
				return head, ref
			}
			amount, x := build("outputs.value_sats")
			_, y := build("outputs.script_pubkey")
			if x.Shape != y.Shape || x.Hash == y.Hash {
				t.Fatal("expected one shared hierarchy and two distinct field chunks", x, y)
			}
			shape := fixtureBlob(t, p, x.Shape)
			if shape.offset == 0 {
				t.Fatal("unpacked output shape")
			}
			for _, v := range []tableSegmentRef{x, y} {
				column := fixtureBlob(t, p, v.Hash)
				if column.path != shape.path || int64(column.size+shape.size) != v.Bytes {
					t.Fatalf("shape %v and column %v did not share a range, logical size %d", shape, column, v.Bytes)
				}
			}
			t.Logf("%d bytes of output boundaries shared across %d transactions", shape.size, len(original.Transactions))
			remove := func(field string) {
				q := retentionRequest{Action: "review", Tracks: []string{field}}
				v, err := service.retention(ctx, q)
				if err != nil || len(v.Ranges) != 1 || len(v.Blockers) != 0 {
					t.Fatal(v, err)
				}
				q.Action = "remove"
				q.Previous = v.Revision
				if _, err = service.retention(ctx, q); err != nil {
					t.Fatal(err)
				}
			}
			remove("outputs.script_pubkey")
			if s, _, e := amount.openChunk(ctx, p, 0); e != nil || s.amounts[0] != uint64(original.Transactions[0].Outputs[0].ValueSats) {
				t.Fatal("removing one column affected its sibling", e)
			}
			// Reclamation can move the surviving shape to a different generation.
			shape = fixtureBlob(t, p, x.Shape)
			shape.change(t, shape.size-1)
			if _, _, e := amount.openChunk(ctx, p, 0); e == nil {
				t.Fatal("accepted a changed shape")
			}
			if e := p.checkRangeColumn(x); e == nil {
				t.Fatal("trusted changed counts")
			}
			shape.change(t, shape.size-1)
			remove("outputs.value_sats")
			if _, e := os.Stat(shape.path); !os.IsNotExist(e) {
				t.Fatal("last owner left its hierarchy behind", e)
			}
		})
	}
}
