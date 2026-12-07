package main

import (
	"context"
	"net/http"
	"testing"
)

func TestAlchemyDirectFieldBottle(t *testing.T) {
	for _, tc := range []struct{ steps, want string }{
		{"ingredient value_sats\ncollect amounts", "amounts"},
		{"ingredient value_sats\ncollect all\nbranch all\ncollect alias", "all"},
		{"ingredient value_sats\ncollect running_sum running\ncollect exact", "exact"},
		{"ingredient value_sats\ncollect running_sum running", ""},
		{"ingredient value_sats\nfilter ge 10\ncollect value_sats", ""},
		{"ingredient value_sats\nbetween 1 *\ncollect value_sats", ""},
		{"ingredient value_sats\nsum by tx\ncollect value_sats", ""},
		{"ingredient value_sats\nbtc\ncollect value_sats", ""},
		{"ingredient value_sats\nunrecognized\ncollect value_sats", ""},
		{"ingredient nonce\ncollect value_sats", ""},
		{"ingredient decoded_tx\ncollect a field prev_vout\ncollect b field value_sats", "b"},
		{"ingredient decoded_output\ncollect a field script_pubkey\ncollect b field value_sats", "b"},
		{"ingredient decoded_output\nsince 1\ncollect b field value_sats", ""},
		{"ingredient decoded_tx\nparse json abc\ncollect b field value_sats", ""},
		{"ingredient value_sats\nfilter ge 10\ncollect filtered\ningredient value_sats\ncollect all", "all"},
	} {
		e := bTrackEntry{Kind: "alchemy", Recipe: "blocks\n" + tc.steps}
		if got := e.directFieldBottle("value_sats"); got != tc.want {
			t.Fatalf("%s got %q, want %q", tc.steps, got, tc.want)
		}
	}
}

func TestAlchemySavedFieldRead(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	closeWorker := a.registerBRecipeRoutes(http.NewServeMux())
	defer closeWorker()
	e, err := a.saveBTrack(ctx, bTrackEntry{ID: "field-reader", Title: "Original", Recipe: "blocks\ningredient nonce\ncollect header_nonce\ningredient value_sats\ncollect amounts\nbranch amounts\ncollect duplicate\ningredient witness_item\ncollect stack\ningredient txid\nfilter origin normal\ncollect normal"}, "")
	if err != nil {
		t.Fatal(err)
	}
	b := blocks[0]
	store, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	get := func(revision, field, hash string) (bSavedFieldInput, error) {
		return a.bSavedFieldRows(ctx, e.ID, revision, field, b.Height, hash)
	}
	if _, err = get(e.Revision, "value_sats", b.Hash); err == nil {
		t.Fatal("missing receipt")
	}
	body, err := a.evaluateBTrack(ctx, e, b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Publish(ctx, b.Height, b.Hash, body, bStoreTestGuard); err != nil {
		t.Fatal(err)
	}
	// Change the head before reading. The exact source revision remains pinned.
	current, err := a.saveBTrack(ctx, bTrackEntry{ID: e.ID, Title: "Current", Recipe: "blocks\ningredient value_sats\ncollect amounts"}, e.Revision)
	if err != nil {
		t.Fatal(err)
	}
	got, err := get(e.Revision, "value_sats", b.Hash)
	if err != nil || got.Bottle != "amounts" || got.Ingredient != "value_sats" || got.Hash != b.Hash || got.Height != 0 || len(got.Transactions) != 1 || len(got.Rows) != 1 {
		t.Fatal(got, err)
	}
	row := got.Rows[0]
	if row.Output == nil || *row.Output != 0 || row.Tx == nil || *row.Tx != 0 || string(row.Fields["value"]) != "5000000000" || string(row.Fields["group"]) != "\"output\"" || string(row.Fields["txid"]) != "\""+got.Transactions[0].ID+"\"" {
		t.Fatal(row)
	}
	empty, err := get(e.Revision, "witness_item", b.Hash)
	if err != nil || empty.Rows == nil || len(empty.Rows) != 0 {
		t.Fatal("empty collection is covered", empty, err)
	}
	for _, q := range [][3]string{{e.Revision, "txid", b.Hash}, {e.Revision, "value_sats", indexDigest("wrong chain")}, {"", "value_sats", b.Hash}, {current.Revision, "value_sats", b.Hash}} {
		if _, err = get(q[0], q[1], q[2]); err == nil {
			t.Fatal("accepted unavailable field", q)
		}
	}
	// A checksum-valid payload with the wrong revision inside is invalid.
	currentStore, err := openBTrackStore(a.dataDir, e.ID, current.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = currentStore.Publish(ctx, b.Height, b.Hash, body, bStoreTestGuard); err != nil {
		t.Fatal(err)
	}
	if _, err = get(current.Revision, "value_sats", b.Hash); err == nil {
		t.Fatal("unbound payload")
	}
}
