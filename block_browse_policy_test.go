package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTimelineArmOwnsBrowseConsentAndLegacyAlias(t *testing.T) {
	a, _, bodies, _ := tablePeerFixture(t)
	legacy := filepath.Join(a.dataDir, "indexes", "browse-policy.json")
	if err := atomicWriteJSON(legacy, map[string]any{"schema": 1, "policies": map[string]bool{"tx-locator": true, "inscriptions": true}}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(legacy)
	if err != nil {
		t.Fatal(err)
	}
	block := *stateViewTest(t, bodies, 2)
	if got := a.indexBrowsedBlock(t.Context(), block, nil); len(got) != 0 {
		t.Fatal("obsolete browse switches overrode an unconfigured timeline", got)
	}
	in := int64(1)
	if _, err := a.prepareIndexRun(indexRunRequest{In: &in, Consumers: []indexRunSelection{{Index: "blocks", Armed: true}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.setIndexBrowsePolicy(t.Context(), indexBrowseRequest{Index: "tx-locator", Enabled: boolPointer(true)}); err == nil {
		t.Fatal("obsolete browse alias accepted a locator write")
	}
	doc := a.indexRunSnapshot()
	raw, _ := runSelection(doc.Prepared, "blocks")
	if doc.Run != nil || doc.Prepared.In == nil || *doc.Prepared.In != in || !raw.Armed || indexRunOptionalWorkAllowed(a.dataDir, "tx-locator") {
		t.Fatal("rejected request changed consent or started a build", doc)
	}
	if got := a.indexBrowsedBlock(t.Context(), block, nil); len(got) != 1 || got[0].Index != "blocks" || got[0].State != "indexed" {
		t.Fatal("Raw was the only selected consumer", got)
	}
	if _, err := a.prepareIndexRun(indexRunRequest{}); err != nil {
		t.Fatal(err)
	}
	if got := a.indexBrowsedBlock(t.Context(), *stateViewTest(t, bodies, 3), nil); len(got) != 0 {
		t.Fatal("Off continued optional writes", got)
	}
	target := columnTarget(2, bodies[2][:80])
	if got, _, err := readIndexedRawBody(a.dataDir, target, nil); err != nil || !bytes.Equal(got, bodies[2]) {
		t.Fatal("Off hid retained raw bytes", err)
	}
	if after, err := os.ReadFile(legacy); err != nil || !bytes.Equal(before, after) {
		t.Fatal("obsolete browse policy was rewritten", err)
	}
}

func TestTimelineBrowsePublicationRechecksArm(t *testing.T) {
	a, _, bodies, _ := tablePeerFixture(t)
	req := indexRunRequest{Consumers: []indexRunSelection{{Index: "blocks", Armed: true}}}
	if _, err := a.prepareIndexRun(req); err != nil {
		t.Fatal(err)
	}
	block := *stateViewTest(t, bodies, 2)
	target := columnTarget(2, bodies[2][:80])
	revoked := false
	ctx := context.WithValue(t.Context(), indexRunPublicationKey{}, func() error {
		if info, err := os.Stat(rawSegmentPath(a.dataDir, 0)); err == nil && info.Size() > 0 && !revoked {
			revoked = true
			_, err := a.prepareIndexRun(indexRunRequest{})
			return err
		}
		return nil
	})
	if got := a.indexBrowsedBlock(ctx, block, nil); !revoked || len(got) != 0 {
		t.Fatal("Off did not stop publication of the staged frame", got, revoked)
	}
	if receipt, err := rawBodyCatalogReceipt(t.Context(), a.dataDir, target); err != nil || receipt != nil {
		t.Fatal("revoked bytes became visible", receipt, err)
	}
	if _, err := a.prepareIndexRun(req); err != nil {
		t.Fatal(err)
	}
	if got := a.indexBrowsedBlock(t.Context(), block, nil); len(got) != 1 || got[0].State != "indexed" {
		t.Fatal("retry after explicit Arm failed", got)
	}
	if raw, _, err := readIndexedRawBody(a.dataDir, target, nil); err != nil || !bytes.Equal(raw, bodies[2]) {
		t.Fatal("retry did not publish the expected body", err)
	}
}

func TestTimelineBrowseReusesCompleteIndexMembership(t *testing.T) {
	a, bodies, p := locatorFixture(t, locatorTransactions)
	before, err := readLocatorHead(p, locatorTransactions)
	if err != nil || len(before.Pieces) != 1 {
		t.Fatal("expected one committed locator range", before, err)
	}
	height, tx := int64(170), 1
	block := stateViewTest(t, bodies, height)
	want := block.Transactions[tx]
	for range 2 {
		if got := a.indexBrowsedBlock(t.Context(), *block, nil); len(got) != 0 {
			t.Fatal("navigation created a new consumer", got)
		}
		item, err := a.readLocator(t.Context(), locatorQuery{ID: locatorTransactions, Height: &height, Tx: &tx})
		if err != nil || item.Transaction == nil || item.Transaction.TxID != want.TxID || item.Offset != want.wireOffset {
			t.Fatal("saved transaction lookup failed", item, err)
		}
		hits, _, err := a.locatorSearch(t.Context(), locatorTransactions, want.TxID, nil)
		if err != nil || len(hits) != 1 || hits[0].Height != height || hits[0].Tx != tx {
			t.Fatal("missing or duplicate locator membership", hits, err)
		}
	}
	if after, err := readLocatorHead(p, locatorTransactions); err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("browsing changed the committed range", err)
	}
	if _, err := os.Stat(filepath.Join(a.dataDir, "indexes", "browse", "tx-locator")); !os.IsNotExist(err) {
		t.Fatal("navigation created a duplicate singleton store", err)
	}
}
