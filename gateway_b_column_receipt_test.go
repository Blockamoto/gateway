package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestBColumnReceiptSparseRoundTrip(t *testing.T) {
	zero, four, nine := 0, 4, 9
	r := bDexReceipt{
		Pages: []bDexPage{{Height: 2, Range: true, Extent: bTrackPackSlot{Length: 40, Unit: "page"}}},
		Result: bTrackResult{Kind: "alchemy", Height: 2, Index: "sparse", Schema: map[string]string{"value": "scalar", "custom": "text"},
			TransactionCount: 20, Transactions: []bTrackTransaction{{Index: 0, ID: "0", Inputs: 1, Outputs: 2}, {Index: 9, ID: "18446744073709551615", Inputs: 2, Outputs: 5}},
			Checkpoint: &bTrackCheckpoint{Values: map[string]uint64{"max": ^uint64(0)}},
			Rows: []bTrackRow{
				{Tx: &nine, Output: &four, Fields: map[string]json.RawMessage{"output_index": []byte("4"), "tx_index": []byte("9"), "value": []byte("0"), "custom": []byte("null")}},
				{Tx: &zero, Input: &zero, Item: &four, Fields: map[string]json.RawMessage{"tx_index": []byte("0"), "value": []byte("18446744073709551615"), "custom": []byte("null")}},
				{Tx: &nine, Fields: map[string]json.RawMessage{"value": []byte("18446744073709551615"), "extra": []byte("-0.0100e+2"), "tx_index": []byte("88")}},
				{Fields: map[string]json.RawMessage{"empty": nil, "extra": []byte("{ \"x\": true }"), "custom": []byte("\"0042\"")}},
				{Fields: map[string]json.RawMessage{}}, {},
			}},
	}
	raw, err := bEncodeColumnReceipt(&r)
	if err != nil {
		t.Fatal(err)
	}
	var got bDexReceipt
	if err = bDecodeColumnReceipt(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, r) {
		t.Fatalf("unequal columns: %+v", got)
	}
	again, err := bEncodeColumnReceipt(&got)
	if err != nil || !bytes.Equal(raw, again) {
		t.Fatal("non-deterministic encoding", err)
	}
	for i := 0; i < len(raw); i++ {
		var dst bDexReceipt
		if bDecodeColumnReceipt(raw[:i], &dst) == nil || dst.Result.Index != "" {
			t.Fatalf("accepted a partial receipt at %d", i)
		}
	}
	for _, bad := range [][]byte{append(bytes.Clone(raw), 0), append([]byte{0xff}, raw[1:]...), {1, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}} {
		if bDecodeColumnReceipt(bad, &got) == nil {
			t.Fatal("accepted malformed bytes")
		}
	}
}

func TestBColumnReceiptLimits(t *testing.T) {
	r := bDexReceipt{}
	raw, err := bEncodeColumnReceipt(&r)
	if err != nil {
		t.Fatal(err)
	}
	var got bDexReceipt
	if err = bDecodeColumnReceipt(raw, &got); err != nil || !reflect.DeepEqual(r, got) {
		t.Fatal(err, got)
	}
	// Empty transaction and row streams are distinct from nil.
	r.Result.Rows = []bTrackRow{}
	r.Result.Transactions = []bTrackTransaction{}
	raw, err = bEncodeColumnReceipt(&r)
	if err != nil {
		t.Fatal(err)
	}
	if err = bDecodeColumnReceipt(raw, &got); err != nil || !reflect.DeepEqual(r, got) {
		t.Fatal(err, got)
	}
	count := bColumnWriter(raw[:len(raw)-2])
	count.number(bColumnMaxRows + 2)
	if bDecodeColumnReceipt(count, &got) == nil {
		t.Fatal("unbounded row allocation")
	}
	n := -1
	r.Result.Rows = []bTrackRow{{Tx: &n}}
	if _, err = bEncodeColumnReceipt(&r); err == nil {
		t.Fatal("negative position")
	}
}
