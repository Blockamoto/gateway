package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

// This optional raw fixture is the same bounded reference used by the legacy
// metadata test. The public run below uses a selected-local-header fixture;
// it does not reconstruct or claim a complete validated header chain.
func TestRecipeProtocolReferenceMetadata908657(t *testing.T) {
	path := os.Getenv("GATEWAY_RECIPE_REFERENCE_BLOCK")
	if path == "" {
		t.Skip("set GATEWAY_RECIPE_REFERENCE_BLOCK to the pinned raw block")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	if len(raw) != 1569487 || hex.EncodeToString(digest[:]) != "be1ff6065182bd4e96c73f74ca0d61d23a32c599c555c33d4ea3252ecf19fb4d" {
		t.Fatal("reference raw bytes differ")
	}
	ctx := context.Background()
	const hash = "00000000000000000001d253a31be91698f02d4851078e3cd5b4e29048219d26"
	block, err := recipeVerifiedParse(ctx, 908657, hash, raw)
	if err != nil || !block.Verification.WitnessCommitment || block.Verification.HeaderChainMatch {
		t.Fatal("reference integrity", block.Verification, err)
	}
	definition, err := os.ReadFile("recipes/protocols/ord-metadata-from-bitcoin.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseRecipe(definition)
	if err != nil {
		t.Fatal(err)
	}
	d.Origin = block.Height
	p, err := compileRecipe(d)
	if err != nil || d.Source != recipeBitcoinEventsSource {
		t.Fatal("ordinary metadata admission", err)
	}
	const targetRef = "2201i0.908657"
	const targetID = "466756833f52c39fc5d4ec239180be003d85caf33f86971a6bec9082c5a478aai0"
	const expectedValue = "b1d57d7e45e8bbe30107bb082a374db5a644be0be6b06ab3c604a36b15eaf358"
	expectedRaw := append([]byte{0xa1, 0x67}, []byte("labitbu")...)
	expectedRaw = append(expectedRaw, 0x78, 0x40)
	expectedRaw = append(expectedRaw, []byte(expectedValue)...)
	rows, found := 0, false
	err = p.evaluateOrderedSparseTypedEventsInto(ctx, func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsFromBlock(ctx, block, sink)
	}, func(table, key string, row recipeOrderedValue) error {
		rows++
		if table != "metadata" || key != row.Object["ref"].Text {
			t.Fatal("row identity", table, key)
		}
		if key != targetRef {
			return nil
		}
		if found {
			t.Fatal("duplicate reference row")
		}
		found = true
		metadata := row.Object["metadata"].Object
		item := metadata["item"].Object
		if row.Object["id"].Text != targetID || metadata["status"].Text != "known" || item["state"].Text != "value" || item["kind"].Text != "map" || item["indefinite"].Bool || len(item["rest"].Bytes) != 0 || !bytes.Equal(item["raw"].Bytes, expectedRaw) {
			t.Fatal("reference metadata descriptor differs", row)
		}
		pairs := item["pairs"].List
		if len(pairs) != 1 {
			t.Fatal("reference CBOR pair count", len(pairs))
		}
		machine := recipeOrderedMachine{ctx: ctx}
		for field, expected := range map[string]string{"key": "labitbu", "value": expectedValue} {
			decoded, handled, e := machine.protocolCall("cbor_item", []recipeOrderedValue{pairs[0].Object[field], rovBool(false)})
			if e != nil || !handled || decoded.Object["state"].Text != "value" || decoded.Object["kind"].Text != "text" || decoded.Object["text"].Text != expected {
				t.Fatal("generic child CBOR differs", field, e)
			}
		}
		native, e := recipeCBORDecode(item["raw"].Bytes)
		if e != nil {
			return e
		}
		value, status := recipeCBORLookupKey(native, recipeCBORValue{Kind: recipeCBORText, Text: "labitbu"})
		if status != recipeCBORFound || value.Kind != recipeCBORText || value.Text != expectedValue {
			t.Fatal("legacy CBOR interpretation differs")
		}
		return nil
	})
	if err != nil || rows != 56 || !found {
		t.Fatal("ordinary reference rows", rows, found, err)
	}
	// Exercise the actual reviewed public source path to assert the host
	// inscription-extraction counter, rather than inferring it from row parity.
	a := runTestApp(t)
	file, err := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteAt(raw[:80], block.Height*80)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	a.setStatus(func(s *appStatus) {
		s.HeaderCount = block.Height + 1
		s.HeaderHeight = block.Height
		s.TipHash = block.Hash
	})
	block.Verification.HeaderChainMatch = true
	a.indexRunSourceBlock = func(_ context.Context, target blockTarget, _ string) (blockView, error) {
		if target.Height != block.Height {
			t.Error("hidden reference prefix", target.Height)
		}
		return block, nil
	}
	document, err := recipeMarshalDocument(d)
	if err != nil {
		t.Fatal(err)
	}
	requestJSON, err := json.Marshal(map[string]any{"recipe": json.RawMessage(document)})
	if err != nil {
		t.Fatal(err)
	}
	v := registryView(t, indexInterfaceCall(indexInterfaceHandler(a), "POST", "/api/v1/index/recipes", string(requestJSON)))
	height := block.Height
	req := indexRunRequest{In: &height, Out: &height, Consumers: []indexRunSelection{{Index: v.Recipe.ID, Armed: true}}}
	plan, err := a.planIndexRun(ctx, req)
	if err != nil || !plan.Ready {
		t.Fatal(plan, err)
	}
	if _, err = a.startIndexRun(ctx, req, plan.PlanID); err != nil {
		t.Fatal(err)
	}
	run := waitRecipeSparseLargeRun(t, a)
	if run.Run.State != "complete" || run.Run.Counts.SourceReads != 1 || run.Run.Counts.InscriptionExtractions != 0 {
		t.Fatal("ordinary source counters", run.Run)
	}
	out, _, err := a.readRecipeOutput(ctx, v.Recipe.ID, v.Revision, v.SemanticHash, height, 0, 100, "")
	if err != nil || out["state"] != "covered" || out["row_count"] != 56 {
		t.Fatal("committed reference output", out, err)
	}
	t.Logf("56 ordinary rows; exact %s CBOR/raw/key/value; public run 1 source read, 0 host inscription extractions", targetRef)
}
