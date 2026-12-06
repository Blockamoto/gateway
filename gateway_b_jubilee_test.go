package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"testing"
	"time"
)

// Run the same witness stacks and spends through the 0.7.9 numbering store and
// the editable Jubilee split recipe. The seed supplies known 100-sat prevouts,
// not a mainnet checkpoint. These are relative numbers from an empty history.
func TestBJubileeLegacyAndRecipe(t *testing.T) {
	const jubilee = 824544
	plain := inscriptionTestScript(nil, []byte("x"))
	pointer := inscriptionTestScript([]byte{2}, []byte{0}, nil, []byte("p"))
	even := inscriptionTestScript([]byte{4}, []byte{1}, nil, []byte("u"))
	repeat := func(id, source uint64) transactionView {
		tx := numberingTx(id, 1, 100, plain)
		tx.Inputs[0].PrevTxID = testID(source)
		return tx
	}
	groups := [][]transactionView{
		{numberingTx(300, 1, 0, plain), numberingTx(301, 1, 100, plain), numberingTx(302, 1, 100, pointer),
			numberingTx(303, 1, 100, append(append([]byte{}, plain...), plain...)), numberingTx(304, 1, 100, even),
			numberingTx(305, 2, 200, plain, plain)},
		{repeat(400, 301), repeat(401, 302), repeat(402, 303), numberingTx(403, 1, 100, even), numberingTx(404, 1, 100, pointer)},
		{repeat(500, 404), repeat(501, 401), repeat(502, 500)},
	}
	// Each row follows reveal order. The first reveal pays a fee and is
	// assigned only after regular transactions. Negative numbers never reset
	// or consume the positive counter. A lone cursed or vindicated predecessor
	// allows one plain repeat. A subsequent repeat is vindicated.
	want := [][]int64{{3, 0, -1, 1, -2, -3, 2, -4}, {4, 5, 6, 7, 8}, {9, 10, 11}}
	vindicated := map[string]bool{}
	for _, id := range []uint64{400, 402, 403, 404, 501, 502} {
		vindicated[testID(id)+"i0"] = true
	}
	store := numberingStore(t)
	var state *inscriptionNumberingSnapshot
	expected := map[string]numberedInscription{}
	var blocks [][]transactionView
	seedID := testID(99999)
	var seed []uint64
	for i, txs := range groups {
		h := int64(jubilee - 1 + i)
		for _, tx := range txs {
			for j := range tx.Inputs {
				in := &tx.Inputs[j]
				if in.PrevTxID >= testID(1000) {
					in.PrevTxID, in.PrevVout = seedID, uint32(len(seed))
					seed = append(seed, 100)
				}
			}
		}
		b, rows := numberingFixture(t, h, txs...)
		reward := subsidyAtHeight(h)
		if i == 0 {
			reward += 100
		}
		b.Transactions[0] = testCoinbase(b.Transactions[0].TxID, reward)
		blocks = append(blocks, b.Transactions)
		var err error
		state, err = store.deriveInscriptionNumberingWithBase(b, firstMainnetInscriptionHeight, rows, state)
		if err != nil || state.State != "complete" || len(rows) != len(want[i]) {
			t.Fatalf("legacy %d: %+v, %d rows, %v", h, state, len(rows), err)
		}
		tree := newOrdinalTree(store.ordinalPages(), state.RecordsRoot)
		for j, row := range rows {
			var n numberedInscription
			ok, err := tree.get(ordinalInscriptionKey(row.ID), &n)
			if err != nil || !ok || n.Number != want[i][j] || n.Vindicated != vindicated[row.ID] || !row.CanonicalNumberKnown || row.CanonicalNumber == nil || *row.CanonicalNumber != n.Number {
				t.Fatalf("legacy %d reveal %d: %+v expected %d, %v", h, j, n, want[i][j], err)
			}
			expected[row.ID] = n
		}
	}
	blocks = append([][]transactionView{{testCoinbase(seedID, seed...)}}, blocks...)
	python := os.Getenv("GATEWAY_B_PYTHON")
	if python == "" {
		python = "python3"
		if runtime.GOOS == "windows" {
			python = "python"
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Each invocation gets its own interpreter. Replay both sides of a fork
	// from the same serialized checkpoint, never mixing the two histories.
	type answer struct {
		State json.RawMessage
		Rows  []numberedInscription
	}
	replay := func(start int, txs [][]transactionView, saved json.RawMessage) answer {
		t.Helper()
		raw, err := json.Marshal(map[string]any{"start": start, "blocks": txs, "saved": saved})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, python, "-I", "-B", "-c", bJubileeCompare)
		cmd.Stdin = bytes.NewReader(raw)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("Jubilee recipe: %v\n%s", err, out)
		}
		var result answer
		if err = json.Unmarshal(out, &result); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return result
	}
	full := replay(jubilee-2, blocks, nil)
	before := replay(jubilee-2, blocks[:2], nil)
	other := replay(jubilee, [][]transactionView{blocks[2][:2]}, before.State)
	if len(other.Rows) != 1 || other.Rows[0].Number != 4 {
		t.Fatal("fork did not restart from the last positive count")
	}
	after := replay(jubilee, blocks[2:], before.State)
	got := append(before.Rows, after.Rows...)
	if !bytes.Equal(full.State, after.State) || !reflect.DeepEqual(got, full.Rows) {
		t.Fatal("restored branch differs from uninterrupted numbering")
	}
	for _, n := range got {
		old, ok := expected[n.ID]
		if !ok || old.Number != n.Number || old.Sequence != n.Sequence || old.Vindicated != n.Vindicated || old.Unbound != n.Unbound || old.Height != n.Height {
			t.Errorf("legacy %+v, recipe %+v", old, n)
		}
		delete(expected, n.ID)
	}
	if len(expected) != 0 {
		t.Fatalf("missing results: %v", expected)
	}
}

const bJubileeCompare = `
import base64, json, sys
sys.path.insert(0,"experiment-b")
import alchemy, alchemy_ord
from alchemy_ledger import KeyedState
from bitcoin import ParsedBlock
from engine import instructions
op = "number_positions " + base64.urlsafe_b64encode(json.dumps(alchemy_ord.DEFAULT_RULES).encode()).decode().rstrip("=")
recipe = "\n".join(["blocks","state from 0",
    "ingredient decoded_tx",op,"between 0 824543","collect before_jubilee",
    "ingredient decoded_tx",op,"between 824544 *","collect from_jubilee"])
steps, definition = alchemy.plan(instructions(recipe))
case=json.load(sys.stdin)
saved, results = case["saved"] or {}, []
for h, txs in enumerate(case["blocks"],case["start"]):
    b = ParsedBlock({"block_hash":f"{h:064x}"})
    for i, tx in enumerate(txs):
        b.transactions.append(dict(tx_index=i, txid=tx["txid"], coinbase=tx["coinbase"]))
        if i:
            for j, vin in enumerate(tx["inputs"]):
                b.inputs.append(dict(tx_index=i,input_index=j,prev_txid=vin["prev_txid"],prev_vout=vin["prev_vout"]))
                for k,data in enumerate(vin.get("witness",[])):
                    b.witness.append(dict(tx_index=i,input_index=j,item_index=k,data=data))
        for j, vout in enumerate(tx["outputs"]):
            b.outputs.append(dict(tx_index=i,txid=tx["txid"],output_index=j,value_sats=vout["value_sats"],script_pubkey="51"))
    state = KeyedState(lambda keys: {k:saved.get(k) for k in keys})
    rows = alchemy.run_block(steps,definition,b"",h,b,{},dict(work=500000,out=100000,bytes=32000000),state)
    saved.update(json.loads(json.dumps(state.changes)))
    for row in rows:
        assert row["bottle"] == ("before_jubilee" if h<824544 else "from_jubilee")
        v=json.loads(row["value"])
        results.append(dict(id=v["inscription_id"],number=v["inscription_number"],sequence=v["sequence_number"],
                            height=v["height"],vindicated=v["vindicated"],unbound=v["unbound"]))
print(json.dumps(dict(state=saved,rows=results),sort_keys=True))
`
