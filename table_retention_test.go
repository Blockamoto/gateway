package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
)

func TestRC9Retention(t *testing.T) {
	for _, mode := range []string{"extract", "retain-blocks", "drop-blocks"} {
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
			// RC10 always writes the selected columns separately. With raw
			// blocks selected, either side must remain usable after removal
			// of the other. There is no layout transition to perform.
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
			if err != nil || h.Plan.Fields.has("outputs.script_pubkey") != (mode == "drop-blocks") || h.Plan.Fields.has("expanded") {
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
			if mode == "retain-blocks" {
				target := columnTarget(1, b[1][:80])
				receipt, err := rawBodyCatalogReceipt(ctx, a.dataDir, target)
				if err != nil || receipt == nil {
					t.Fatal(err)
				}
				frame, err := os.ReadFile(rawSegmentPath(a.dataDir, receipt.Segment.File))
				if err != nil {
					t.Fatal(err)
				}
				if mask, ok := rawFrameMask(frame[receipt.Segment.Offset:]); !ok || mask != 0 {
					t.Fatal("retention rewrote the block layout")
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

// A multi-column child receipt is indivisible. Removing one Timeline row
// must never delete its sibling or make a previous review sufficient.
func TestRC9SharedChildRemoval(t *testing.T) {
	a, headers, _ := tableHashFixture(t)
	h := indexInterfaceHandler(a)
	src := bitcoinFieldsCall(t, h, "", bitcoinSaveJSON(0, 2, []string{"header"}, ""), 200)
	digest := hash256(headers[:80])
	hash := reverseHex(digest[:])
	r := makeRunExample("fields", "My child", hash, 0)
	r.scope = `"from":0,"to":0`
	r.definition = fmt.Sprintf(`{"format":"gateway.table-run/1","runtime":"table-scan/1","mode":"fields","name":"My child","recipe":{"format":"gateway.table/1","runtime":"quickjs-wasm-0.32.0/table-js-1","expressions":"table-expression-v1","fingerprint":%q,"dependencies":[],"recipe":{"child":{"name":"Example","parent":"witnesses","fields":["ID = parent_tx.txid","Amount = 7"],"count":"2","functions":[],"project":["ID","Amount"]}}}}`, recipeStoreHash([]byte("child fields")))
	r.values = fmt.Sprintf(`{"head":{"height":0,"block_hash":%q},"summary":{},"tables":{"witnesses":{"layout":"columns","length":2,"parents":[{"height":0,"block_hash":%q,"start":0,"tx_index":1,"txid":%q}],"fields":{"input_index":[0,0],"item_index":[1,1],"occurrence":[0,1],"transaction_ordinal":[0,1],"ID":["one","two"],"Amount":[7,7]}}}}`, hash, hash, hash)
	saved := runCall(t, h, tableRunsRoute, r.request("", src.Revision), 200)
	call := func(q retentionRequest, expected int) retentionReview {
		t.Helper()
		raw, _ := json.Marshal(q)
		w := indexInterfaceCall(h, "POST", "/api/v1/table/retention", string(raw))
		var v retentionReview
		if w.Code != expected || expected == 200 && json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatalf("review %d: %s", w.Code, w.Body)
		}
		return v
	}
	one := retentionRequest{Action: "review", Results: []string{saved.ID}, Members: map[string][]string{saved.ID: {"ID"}}}
	check := call(one, 200)
	if len(check.Blockers) == 0 || len(check.Ranges) != 1 || !slices.Equal(check.Ranges[0].Members, []string{"ID", "Amount"}) {
		t.Fatal(check)
	}
	one.Action = "remove"
	one.Previous = check.Revision
	call(one, 409)
	one.Members[saved.ID] = []string{"ID", "Amount"}
	call(one, 409)
	one.Action = "review"
	one.Previous = ""
	full := call(one, 200)
	if len(full.Blockers) > 0 || len(full.Ranges) != 1 {
		t.Fatal(full)
	}
	one.Action = "remove"
	one.Previous = full.Revision
	if !call(one, 200).Removed {
		t.Fatal("explicit removal failed")
	}
	if len(call(retentionRequest{Action: "list"}, 200).Ranges) > 0 {
		t.Fatal("receipt remained listed")
	}
}
