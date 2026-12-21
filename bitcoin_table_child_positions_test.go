package main

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
)

// A transaction can contain token zero at input zero, output zero and
// witness zero. All three have distinct parents even when the other
// coordinates repeat. Missing trailing positions can be omitted by Vectors.
func TestChildPositions(t *testing.T) {
	zero := uint32(0)
	check := func(parent, raw string, tx bool, within *childParentScope) ([]bool, error) {
		t.Helper()
		identity := map[string]any{"height": json.Number("0"), "start": json.Number("0"), "block_hash": genesisHashDisplay}
		if tx {
			identity["tx_index"], identity["txid"] = json.Number("0"), genesisHashDisplay
		}
		v := secondaryVector{Layout: "columns", Parents: []map[string]any{identity}}
		if err := json.Unmarshal([]byte(raw), &v.Fields); err != nil {
			t.Fatal(err)
		}
		var count []uint32
		if err := json.Unmarshal(v.Fields["occurrence"], &count); err != nil {
			t.Fatal(err)
		}
		v.Length = len(count)
		if _, err := v.fields(0, 0); err != nil {
			t.Fatal(err)
		}
		block := &childPageBlock{size: v.Length, columns: map[string]childPageColumn{}}
		windows := []childPageWindow{{height: 0, end: v.Length, block: block}}
		err := childPositions(context.Background(), &v, windows, childPagePin{}, parent, map[int64]string{}, within)
		return block.within, err
	}
	const script = `{"input_index":[0,0,null,null,0,0],"output_index":[null,null,0,0],"item_index":[null,null,null,null,0,0],
		"token_index":[0,0,0,0,0,0],"occurrence":[0,1,0,1,0,1],"transaction_ordinal":[0,1,2,3,4,5]}`
	for i, ancestor := range []childParentScope{
		{Tx: &zero, Input: &zero, Token: &zero},
		{Tx: &zero, Output: &zero, Token: &zero},
		{Tx: &zero, Input: &zero, Witness: &zero, Token: &zero},
	} {
		ancestor.Hash = genesisHashDisplay
		got, err := check("script", script, true, &ancestor)
		want := make([]bool, 6)
		want[2*i], want[2*i+1] = true, true
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("script family %d, matches %v, error %v", i, got, err)
		}
	}
	for _, tc := range []struct {
		parent, fields string
		tx, valid      bool
	}{
		{"blocks", `{"occurrence":[0,1],"transaction_ordinal":[0,1]}`, false, true},
		{"transactions", `{"occurrence":[0,1],"transaction_ordinal":[0,1]}`, true, true},
		{"inputs", `{"input_index":[1,4],"occurrence":[0,0],"transaction_ordinal":[0,1]}`, true, true},
		{"outputs", `{"output_index":[0,3],"occurrence":[0,0],"transaction_ordinal":[0,1]}`, true, true},
		{"blocks", `{"occurrence":[0],"transaction_ordinal":[0]}`, true, false},
		{"transactions", `{"input_index":[0],"occurrence":[0],"transaction_ordinal":[0]}`, true, false},
		{"inputs", `{"input_index":[0],"output_index":[0],"occurrence":[0],"transaction_ordinal":[0]}`, true, false},
		{"outputs", `{"output_index":[1,0],"occurrence":[0,0],"transaction_ordinal":[0,1]}`, true, false},
		{"witnesses", `{"input_index":[0,0],"item_index":[3,2],"occurrence":[0,0],"transaction_ordinal":[0,1]}`, true, false},
		{"script", `{"token_index":[0],"occurrence":[0],"transaction_ordinal":[0]}`, true, false},
		{"script", `{"output_index":[0],"item_index":[0],"token_index":[0],"occurrence":[0],"transaction_ordinal":[0]}`, true, false},
		{"script", `{"input_index":[0,0],"token_index":[2,1],"occurrence":[0,0],"transaction_ordinal":[0,1]}`, true, false},
		{"script", `{"input_index":[0],"token_index":[null],"occurrence":[0],"transaction_ordinal":[0]}`, true, false},
	} {
		if _, err := check(tc.parent, tc.fields, tc.tx, nil); (err == nil) != tc.valid {
			t.Errorf("%s with %s, valid=%t, error %v", tc.parent, tc.fields, tc.valid, err)
		}
	}
}
