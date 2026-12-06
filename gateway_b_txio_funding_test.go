package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestBTXIOFundingEvidence(t *testing.T) {
	ctx := context.Background()
	a, blocks := transactionRunFixture(t)
	defer a.registerBRecipeRoutes(http.NewServeMux())()
	raw, _ := installBlockOneHeader063(t, a)
	save := func(id, recipe string) (bTrackEntry, *bTrackStore, bTrackResult) {
		t.Helper()
		e, err := a.saveBTrack(ctx, bTrackEntry{ID: id, Title: id, Recipe: "blocks\n" + recipe}, "")
		if err != nil {
			t.Fatal(err)
		}
		s, err := openBTrackStore(a.dataDir, e.ID, e.Revision)
		if err != nil {
			t.Fatal(err)
		}
		data, err := a.evaluateBTrack(ctx, e, blocks[1])
		if err != nil {
			t.Fatal(err)
		}
		var r bTrackResult
		if err = json.Unmarshal(data, &r); err != nil {
			t.Fatal(err)
		}
		return e, s, r
	}
	publish := func(s *bTrackStore, r bTrackResult) string {
		t.Helper()
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		unit, err := s.Publish(ctx, r.Height, r.Hash, b, bStoreTestGuard)
		if err != nil {
			t.Fatal(err)
		}
		return unit
	}
	link, ls, lr := save("link-inputs", "ingredient prev_txid\ncollect previous\ningredient prev_vout\ncollect vouts")
	source, ss, sr := save("link-values", "ingredient value_sats\ncollect amount\ningredient script_pubkey\ncollect locking")
	id := sr.Transactions[0].ID
	point := id + ":0"
	params := "&funding_recipe=" + source.ID + "&funding_revision=" + source.Revision
	// A synthetic spending projection at 101 refers to the genuine block-one
	// coinbase. Its recipe retained inputs only, with no creation in its window.
	tip := blockView{Height: 101}
	installRunProtocolHeader(t, a, &tip)
	relocate := func(r *bTrackResult, h int64, hash, coinbase string) {
		r.Height, r.Hash = h, hash
		r.Transactions[0].ID = coinbase
		for _, v := range r.Rows {
			v.Fields["height"], _ = json.Marshal(h)
			v.Fields["from_height"] = v.Fields["height"]
			v.Fields["block_hash"], _ = json.Marshal(hash)
			v.Fields["txid"], _ = json.Marshal(coinbase)
		}
	}
	relocate(&lr, 101, tip.Hash, indexDigest("cb101"))
	spend := indexDigest("spend")
	lr.Transactions = append(lr.Transactions, bTrackTransaction{Index: 1, ID: spend, Inputs: 1, Outputs: 1})
	lr.TransactionCount = 2
	for _, row := range lr.Rows {
		cols := make(map[string]json.RawMessage)
		for k, v := range row.Fields {
			cols[k] = v
		}
		row.Fields = cols
		n := 1
		row.Tx = &n
		cols["tx_index"] = json.RawMessage("1")
		cols["txid"], _ = json.Marshal(spend)
		switch string(cols["bottle"]) {
		case `"previous"`:
			cols["value"], _ = json.Marshal(id)
		case `"vouts"`:
			cols["value"] = json.RawMessage("0")
		}
		lr.Rows = append(lr.Rows, row)
	}
	publish(ls, lr)
	input := "from=101&to=101&height=101&tx_index=1&input_index=0"
	if v := txioTestQuery(t, a, link, input, 200); v.State != "spent" || v.Funding != nil || len(v.Creations) != 0 {
		t.Fatal(v)
	}
	if v := txioTestQuery(t, a, link, input+params, 200); v.Funding == nil || v.Funding.State != "unknown" || v.Funding.Output != nil {
		t.Fatal(v)
	}
	unit := publish(ss, sr)
	for _, key := range []string{input, "outpoint=" + point} {
		got := txioTestQuery(t, a, link, key+params, 200)
		f := got.Funding
		if got.State != "spent" || got.Covered != 1 || f == nil || f.State != "matched" || f.Recipe != source.ID || f.Revision != source.Revision || f.Unit != unit || f.From != 1 || f.To != 101 || f.Covered != 1 || f.Missing != 100 || f.FirstMissing == nil || *f.FirstMissing != 2 {
			t.Fatal(got, f)
		}
		o := f.Output
		if o == nil || o.ID != id || o.Height != 1 || o.Hash != blocks[1].Hash || o.Output == nil || *o.Output != 0 || o.Amount == nil || *o.Amount != 5000000000 || o.Script == nil || *o.Script == "" {
			t.Fatal(o)
		}
	}
	// The funding evidence by itself proves no live state.
	if v := txioTestQuery(t, a, link, "outpoint="+point+"&from=1&to=1"+params, 200); v.State != "unknown" || v.Funding.State != "matched" {
		t.Fatal(v)
	}
	txioTestQuery(t, a, link, "outpoint="+id+":1"+params, 409)
	for _, bad := range []string{"&funding_recipe=" + source.ID, "&funding_revision=" + source.Revision, params + params, "&funding_recipe=" + link.ID + "&funding_revision=" + link.Revision} {
		txioTestQuery(t, a, link, input+bad, 400)
	}
	txioTestQuery(t, a, link, input+"&funding_recipe="+source.ID+"&funding_revision="+indexDigest("unknown"), 404)
	// A direct amount column with reversed output order must join by vout.
	amount, as, ar := save("link-amount-only", "ingredient value_sats\ncollect funds")
	ar.Transactions[0].Outputs = 2
	second := ar.Rows[0]
	second.Fields = make(map[string]json.RawMessage)
	for k, v := range ar.Rows[0].Fields {
		second.Fields[k] = v
	}
	one := 1
	second.Output = &one
	second.Fields["output_index"] = json.RawMessage("1")
	second.Fields["value"] = json.RawMessage("123")
	ar.Rows = append([]bTrackRow{second}, ar.Rows...)
	publish(as, ar)
	amountParams := "&funding_recipe=" + amount.ID + "&funding_revision=" + amount.Revision
	match := txioTestQuery(t, a, link, "outpoint="+id+":1"+amountParams, 200).Funding
	if match == nil || match.Output == nil || match.Output.Amount == nil || *match.Output.Amount != 123 || match.Output.Script != nil || *match.Output.Output != 1 {
		t.Fatal(match)
	}
	funding, err := bTXIOFundingFields(source)
	if err != nil {
		t.Fatal(err)
	}
	zero, wrong := 0, uint64(1)
	conflict := bTXIOResult{Outpoint: point, Creations: []bTXIOFact{{Height: 1, Hash: blocks[1].Hash, ID: id, Output: &zero, bTXIOOutput: bTXIOOutput{Amount: &wrong}}}}
	if result, err := a.findBTXIOFunding(ctx, *funding, conflict, 1); err == nil || result != nil {
		t.Fatal("conflicting amount accepted", result)
	}
	// Whole transaction and whole output sources are also independently usable.
	for _, name := range []string{"decoded_tx", "decoded_output"} {
		provider, store, result := save("link-"+strings.ReplaceAll(name, "_", "-"), "ingredient "+name+"\ncollect data")
		publish(store, result)
		record := txioTestQuery(t, a, link, input+"&funding_recipe="+provider.ID+"&funding_revision="+provider.Revision, 200).Funding
		if record == nil || record.Output == nil || record.Output.Amount == nil || *record.Output.Amount != 5000000000 || record.Output.Script == nil || *record.Output.Script == "" {
			t.Fatal(name, record)
		}
	}
	// Duplicates must fail even when the requested vout is identical.
	relocate(&sr, 101, tip.Hash, id)
	publish(ss, sr)
	txioTestQuery(t, a, link, input+params, 409)
	// Reorg only the funding block, keeping the synthetic input header intact.
	raw[76] ^= 1
	f, err := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteAt(raw[:80], 80)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	txioTestQuery(t, a, link, "outpoint="+point+"&from=1&to=1"+params, 409)
}

func TestBTXIOFundingRequiresDirectFields(t *testing.T) {
	for _, recipe := range []string{"ingredient decoded_tx\nfilter origin normal\ncollect decoded_tx", "ingredient value_sats\nsum\ncollect value_sats", "ingredient witness_item\ncollect script_pubkey", "ingredient decoded_tx\nfield txid\ncollect decoded_output"} {
		if _, err := bTXIOFundingFields(bTrackEntry{Kind: "alchemy", Recipe: "blocks\n" + recipe}); err == nil {
			t.Fatal(recipe)
		}
	}
	for _, field := range strings.Fields("decoded_tx decoded_output script_pubkey value_sats") {
		src, err := bTXIOFundingFields(bTrackEntry{Kind: "alchemy", Recipe: "blocks\ningredient " + field + "\ncollect custom"})
		if err != nil || src.fields["custom"] != field {
			t.Fatal(field, err)
		}
	}
}
