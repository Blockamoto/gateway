package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"testing"
	"time"
)

func locatorFixture(t *testing.T, ids ...string) (*app, [][]byte, tableStorePin) {
	t.Helper()
	a, _, bodies := readyFixture(t, 170)
	m := fieldTest(t, a)
	ctx := context.Background()
	for _, h := range []int64{169, 168, 170} {
		b, err := parseBlockAtTarget(columnTarget(h, bodies[h][:80]), bodies[h], "sample", false)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = retainVerifiedRawBlock(ctx, a.dataDir, b, nil); err != nil {
			t.Fatal(err)
		}
	}
	before, err := os.ReadFile(rawSegmentPath(a.dataDir, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) == 0 {
		ids = locatorIDs[:]
	}
	req := fieldRunRequest{Action: "start"}
	for _, id := range ids {
		req.Tracks = append(req.Tracks, fieldSelect(t, a, id, 168, 170, false))
	}
	fieldPost(t, m, req, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	after, err := os.ReadFile(rawSegmentPath(a.dataDir, 0))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("block file changed: %v", err)
	}
	p := windowPin(t, a)
	p.live = false
	return a, bodies, p
}

func TestLocatorNativeTimeline(t *testing.T) {
	a, bodies, p := locatorFixture(t)
	ctx := context.Background()
	fieldRestart(t, a)
	for _, id := range locatorIDs {
		h, err := readLocatorHead(p, id)
		if err != nil || len(h.Pieces) != 1 || h.Pieces[0].From != 168 || h.Pieces[0].To != 170 {
			t.Fatalf("reopen %s: %+v %v", id, h, err)
		}
		target := columnTarget(170, bodies[170][:80])
		b, err := parseBlockAtTarget(target, bodies[170], "fixture", false)
		if err != nil {
			t.Fatal(err)
		}
		positions, err := h.position(ctx, p, target)
		if err != nil {
			t.Fatal(err)
		}
		if err = positions.matches(target, bodies[170]); err != nil {
			t.Fatal(err)
		}
		for i, tx := range b.Transactions {
			if id == locatorTransactions {
				off, end, _, e := positions.at(i, 0)
				if e != nil || off != tx.wireOffset || end-off != tx.Size {
					t.Errorf("transaction %d %d: %v", off, end, e)
				}
			}
			if id == locatorOutputs {
				for j, out := range tx.Outputs {
					off, _, n, e := positions.at(i, j)
					if e != nil || off != out.wireOffset || n != len(tx.Outputs) {
						t.Errorf("output %d: %v", j, e)
					}
				}
				if _, _, _, e := positions.at(i, len(tx.Outputs)); !errors.Is(e, errLocatorOrdinal) {
					t.Error(e)
				}
			}
			if id == locatorInputs {
				for j, in := range tx.Inputs {
					off, _, n, e := positions.at(i, j)
					if e != nil || off != in.wireOffset || n != len(tx.Inputs) {
						t.Errorf("input %d: %v", j, e)
					}
				}
			}
		}
		if id == locatorSpenders && positions.rows != 1 {
			t.Errorf("coinbase counted as a spend")
		}
	}
	if files, err := p.listHeads(); err != nil || len(files) != 0 {
		t.Fatalf("locator tracks created regular columns: %v %v", files, err)
	}
}

func TestLocatorIndependentSparseAndRemoval(t *testing.T) {
	a, _, p := locatorFixture(t, locatorOutputs)
	ctx := context.Background()
	none, err := readLocatorHead(p, locatorTransactions)
	if err != nil || len(none.Pieces) != 0 {
		t.Fatal(none, err)
	}
	h, err := readLocatorHead(p, locatorOutputs)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := a.blockHashTarget(167)
	if _, err = h.position(ctx, p, other); !errors.Is(err, errLocatorMissing) {
		t.Fatalf("gap %v", err)
	}
	wrong, _ := a.blockHashTarget(169)
	wrong.HashRaw[0] ^= 1
	if _, err = h.position(ctx, p, wrong); !errors.Is(err, errLocatorStale) {
		t.Fatal("reorg guard", err)
	}
	req := retentionRequest{Action: "review", Tracks: []string{locatorOutputs}}
	review, err := a.fieldRun.service.retention(ctx, req)
	if err != nil || len(review.Ranges) != 1 || review.Ranges[0].Kind != "locator" || len(review.Blockers) > 0 {
		t.Fatalf("%+v %v", review, err)
	}
	req.Action = "remove"
	req.Previous = indexDigest("obsolete")
	if _, err := a.fieldRun.service.retention(ctx, req); err == nil {
		t.Fatal("removed without valid review")
	}
	req.Previous = review.Revision
	if _, err := a.fieldRun.service.retention(ctx, req); err != nil {
		t.Fatal(err)
	}
	if q, e := readLocatorHead(p, locatorOutputs); e != nil || len(q.Pieces) != 0 {
		t.Fatal(e)
	}
	if _, err := os.Stat(rawSegmentPath(a.dataDir, 0)); err != nil {
		t.Fatal("removed raw block", err)
	}
}

func TestLocatorConcurrentRaw(t *testing.T) {
	a, peer, bodies := readyFixture(t, 170)
	m := fieldTest(t, a)
	replies := sharedReplies(peer, bodies[168:171]...)
	raw := rawRunRequest(t, a, 168, 170)
	req := fieldRunRequest{Action: "start", Raw: &raw}
	for _, id := range locatorIDs {
		r := fieldSelect(t, a, id, 168, 170, false)
		r.AllowPeers = true
		req.Tracks = append(req.Tracks, r)
	}
	fieldPost(t, m, req, 200)
	select {
	case err := <-replies:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("capture stalled")
	}
	v := fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	for _, r := range v.Tracks {
		if r.Through != 170 {
			t.Fatal(r)
		}
	}
	for n := int64(168); n <= 170; n++ {
		rawWindowReceipt(t, a, n, bodies[n])
	}
}

func TestLocatorCorruptionIsRejected(t *testing.T) {
	a, bodies, p := locatorFixture(t, locatorOutputs)
	ctx := context.Background()
	h, _ := readLocatorHead(p, locatorOutputs)
	r := h.Pieces[0]
	path := locatorPath(p, h.ID, r.Name+".loc")
	orig, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	target, _ := a.blockHashTarget(168)
	// Walk the checked directory to attribute each mutation to the
	// correct block. A one-output group now has no boundary vector.
	reader, e := r.open(p, h.ID)
	if e != nil {
		t.Fatal(e)
	}
	cases := map[int]int64{0: 168, len(orig) - 1: 168}
	groupStart := len(locatorMagic)
	for height := r.From; height <= r.To; height++ {
		group, err := reader.block(height)
		if err != nil {
			reader.close()
			t.Fatal(err)
		}
		for _, delta := range []int{0, 3, locatorBlockHeader - r.omit(h.ID), len(group) - r.omit(h.ID) - 1} {
			cases[groupStart+delta] = height
		}
		groupStart += len(group) - r.omit(h.ID)
	}
	reader.close()
	for at, height := range cases {
		checked, err := a.blockHashTarget(height)
		if err != nil {
			t.Fatal(err)
		}
		d := bytes.Clone(orig)
		d[at] ^= 1
		if e = os.WriteFile(path, d, 0600); e != nil {
			t.Fatal(e)
		}
		if _, err := h.position(ctx, p, checked); !errors.Is(err, errLocatorDamage) {
			t.Errorf("changed bit at %d for height %d: %v", at, height, err)
		}
	}
	if e = os.WriteFile(path, orig, 0600); e != nil {
		t.Fatal(e)
	}
	b, e := h.position(ctx, p, target)
	if e != nil {
		t.Fatal(e)
	}
	body := bytes.Clone(bodies[168])
	body[len(body)-1] ^= 1
	if b.matches(target, body) == nil || b.digest != sha256.Sum256(bodies[168]) {
		t.Fatal("bad source accepted")
	}
}

func TestLocatorPointAndOutpoint(t *testing.T) {
	a, blocks, p := locatorFixture(t)
	ctx := context.Background()
	height := int64(170)
	tx, child := 1, 1
	block, err := parseBlockAtTarget(columnTarget(height, blocks[height][:80]), blocks[height], "fixture", false)
	if err != nil {
		t.Fatal(err)
	}
	target := block.Transactions[1]
	for _, verify := range []bool{false, true} {
		q := locatorQuery{ID: locatorOutputs, Height: &height, Tx: &tx, Child: &child, Verify: verify}
		got, err := a.readLocator(ctx, q)
		if err != nil || got.Output == nil || got.Output.ValueSats != target.Outputs[1].ValueSats || got.Output.ScriptPubKey != target.Outputs[1].ScriptPubKey || got.Offset != target.Outputs[1].wireOffset {
			t.Fatalf("output %+v %v", got, err)
		}
		q.AmountOnly = true
		value, err := a.readLocator(ctx, q)
		if err != nil || value.Length != 8 || value.Output != nil || value.Value == nil || *value.Value != target.Outputs[1].ValueSats {
			t.Fatalf("amount %+v %v", value, err)
		}
		q.AmountOnly = false
		q.ID = locatorInputs
		vin := 0
		q.Child = &vin
		input, err := a.readLocator(ctx, q)
		if err != nil || input.Input == nil || input.Input.PrevTxID != target.Inputs[0].PrevTxID || input.Input.PrevVout != target.Inputs[0].PrevVout || input.Input.Sequence != target.Inputs[0].Sequence || input.Input.ScriptSig != target.Inputs[0].ScriptSig {
			t.Fatalf("input %+v %v", input, err)
		}
		q.Child = nil
		q.ID = locatorTransactions
		item, err := a.readLocator(ctx, q)
		if err != nil || item.Transaction == nil || item.Transaction.TxID != target.TxID || item.Length != target.Size {
			t.Fatalf("transaction %+v %v", item, err)
		}
		if verify != (got.Verification == "body_checked") {
			t.Fatalf("unexpected verification: %s", got.Verification)
		}
	}
	ids, _, err := a.locatorSearch(ctx, locatorTransactions, target.TxID, nil)
	if err != nil || len(ids) != 1 || ids[0].Height != 170 || ids[0].Tx != 1 || *ids[0].Offset != target.wireOffset {
		t.Fatalf("id hits %+v %v", ids, err)
	}
	in := target.Inputs[0]
	spends, _, err := a.locatorSearch(ctx, locatorSpenders, in.PrevTxID, &in.PrevVout)
	if err != nil || len(spends) != 1 || spends[0].Tx != 1 || *spends[0].Input != 0 {
		t.Fatalf("spends %+v %v", spends, err)
	}
	match, err := a.explorerTXID(ctx, target.TxID)
	if err != nil || match == nil || match.Source.Kind != "locators" || match.Location.Height != 170 {
		t.Fatalf("explorer %+v %v", match, err)
	}
	inv, err := a.locatorInventory(ctx)
	if err != nil || len(inv) != 4 || inv[0].OffsetBytes != 12 || inv[2].OffsetBytes != 15 || inv[3].Rows != 1 {
		t.Fatalf("inventory %+v %v", inv, err)
	}
	h, e := readLocatorHead(p, locatorSpenders)
	if e != nil {
		t.Fatal(e)
	}
	file := locatorPath(p, locatorSpenders, h.Runs[0].Name+".loc")
	data, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	data[len(locatorMagic)+int(h.Runs[0].Data)] ^= 1
	if e = os.WriteFile(file, data, 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e := a.locatorSearch(ctx, locatorSpenders, in.PrevTxID, &in.PrevVout); !errors.Is(e, errLocatorDamage) {
		t.Fatal("damaged lookup page", e)
	}
}

func TestLocatorSingleFieldNoRawAndNoReacquisition(t *testing.T) {
	a, peer, bodies := readyFixture(t, 170)
	m := fieldTest(t, a)
	replies := sharedReplies(peer, bodies[170])
	r := fieldSelect(t, a, locatorOutputs, 170, 170, false)
	r.AllowPeers = true
	fieldPost(t, m, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{r}}, 200)
	fieldWait(t, a, func(v *fieldRunView) bool { return v.State == "complete" })
	if e := <-replies; e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	height := int64(170)
	tx, child := 1, 1
	target, _ := a.blockHashTarget(height)
	if receipt, e := rawBodyCatalogReceipt(ctx, a.dataDir, target); e != nil || receipt != nil {
		t.Fatal("unexpected retention", receipt, e)
	}
	fieldRestart(t, a)
	q := locatorQuery{ID: locatorOutputs, Height: &height, Tx: &tx, Child: &child, AmountOnly: true}
	r1, e := a.readLocator(ctx, q)
	if e != nil || r1.Source != "location_only" || r1.Value != nil || r1.Offset == 0 {
		t.Fatalf("bytes unavailable %+v %v", r1, e)
	}
	fieldTestBlocks(t, a, bodies, 170)
	r2, e := a.readLocator(ctx, q)
	if e != nil || r2.Source == "location_only" || r2.Value == nil || r2.Offset != r1.Offset {
		t.Fatalf("bytes restored %+v %v", r2, e)
	}
}

func TestLocatorExplicitPeerFetchAfterDiscard(t *testing.T) {
	a, peer, bodies := readyFixture(t, 170)
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	p := windowPin(t, a)
	p.live = false
	id := locatorOutputs
	h, e := readLocatorHead(p, id)
	if e != nil {
		t.Fatal(e)
	}
	if e = h.append(ctx, p, fieldRunTrack{ID: id, From: 170, To: 170}, locatorBatchForTest(t, bodies, id, 170, 170)); e != nil {
		t.Fatal(e)
	}
	before, e := readLocatorHead(p, id)
	if e != nil {
		t.Fatal(e)
	}
	height := int64(170)
	tx, child := 1, 1
	q := locatorQuery{ID: id, Height: &height, Tx: &tx, Child: &child, AmountOnly: true}
	first, e := a.readLocator(ctx, q)
	if e != nil || first.Verification != "location_only" || first.Offset != 410 || first.Value != nil {
		t.Fatal(first, e)
	}
	q.Fetch = true
	if _, e = a.readLocator(ctx, q); e == nil {
		t.Fatal("unbound fetch accepted")
	}
	q.Hash = indexDigest("different chain")
	if _, e = a.readLocator(ctx, q); !errors.Is(e, errLocatorStale) {
		t.Fatal("replaced target", e)
	}
	q.Hash = first.Hash
	q.Verify = true
	done := sharedReplies(peer, bodies[height])
	got, e := a.readLocator(ctx, q)
	if e != nil || got.Verification != "body_checked" || got.Length != 8 || got.Offset != 410 || got.Value == nil || *got.Value != 4000000000 {
		t.Fatal("on demand", got, e)
	}
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	target, _ := a.blockHashTarget(height)
	if receipt, e := rawBodyCatalogReceipt(ctx, a.dataDir, target); e != nil || receipt != nil {
		t.Fatal("one-off retrieval armed raw storage", receipt, e)
	}
	after, e := readLocatorHead(p, id)
	if e != nil || after.Revision != before.Revision {
		t.Fatal(e)
	}
}
