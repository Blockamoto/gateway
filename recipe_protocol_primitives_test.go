package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRecipeCoreEncodingAndBooleanPrimitives(t *testing.T) {
	m := recipeOrderedMachine{ctx: context.Background()}
	call := func(name string, args ...recipeOrderedValue) recipeOrderedValue {
		t.Helper()
		v, known, err := m.protocolCall(name, args)
		if err != nil || !known {
			t.Fatal(name, err)
		}
		return v
	}
	if !call("and", rovBool(true), rovBool(true)).Bool || call("or", rovBool(false), rovBool(false)).Bool || call("bit_and", rovUint(255), rovUint(15)).Uint != 15 {
		t.Fatal("boolean or mask")
	}
	if !bytes.Equal(call("uint_bytes_le", rovUint(65535), rovUint(2)).Bytes, []byte{255, 255}) || call("uint_bytes_le", rovUint(256), rovUint(1)).Kind != "missing" || call("uint_bytes_le", rovUint(1), rovUint(9)).Kind != "missing" {
		t.Fatal("bounded encoding")
	}
	if !bytes.Equal(call("bytes_reverse", rovBytes([]byte{1, 2, 3})).Bytes, []byte{3, 2, 1}) || !bytes.Equal(call("bytes_trim_end", rovBytes([]byte{0, 1, 0, 0}), rovUint(0)).Bytes, []byte{0, 1}) {
		t.Fatal("byte ordering")
	}
	want := sha256.Sum256([]byte("abc"))
	if !bytes.Equal(call("bytes_sha256", rovBytes([]byte("abc"))).Bytes, want[:]) {
		t.Fatal("digest")
	}
	original := recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"a": rovUint(1)}}
	updated := call("object_set", original, rovText("a"), rovUint(2))
	if original.Object["a"].Uint != 1 || updated.Object["a"].Uint != 2 {
		t.Fatal("object aliases previous value")
	}
	if _, _, err := m.protocolCall("and", []recipeOrderedValue{rovUint(1), rovBool(true)}); err == nil {
		t.Fatal("wrong boolean type accepted")
	}
}

func TestRecipeCoreComposedInstructionBudget(t *testing.T) {
	makeProgram := func(bodySize int) recipeOrderedProgram {
		steps := []recipeOrderedInstruction{}
		for i := 0; i < 256; i++ {
			body := []recipeOrderedInstruction{}
			for j := 0; j < bodySize; j++ {
				body = append(body, recipeOrderedInstruction{Op: "let", Name: "value", Expr: roLit(rovUint(1))})
			}
			steps = append(steps, recipeOrderedInstruction{Op: "if", Expr: roLit(rovBool(true)), Body: body})
		}
		return recipeOrderedProgram{Steps: []recipeOrderedInstruction{{Op: "for_events", Body: steps}}}
	}
	if err := recipeOrderedProgramValidate(makeProgram(3), false); err != nil {
		t.Fatal("bounded composed control tree rejected", err)
	}
	if err := recipeOrderedProgramValidate(makeProgram(4), false); err == nil {
		t.Fatal("oversized control tree accepted")
	}
	listLoop := recipeOrderedProgram{Steps: []recipeOrderedInstruction{{Op: "for_events", Body: []recipeOrderedInstruction{{Op: "for_each", Name: "entry", Expr: roLit(recipeOrderedValue{Kind: "list", List: []recipeOrderedValue{}})}}}}}
	if err := recipeResumeProgramValidate(listLoop); err == nil {
		t.Fatal("experimental continuation accepted unsupported list frame")
	}
}

func coreFixture(t *testing.T, name string) *recipeProgram {
	t.Helper()
	raw, e := os.ReadFile(filepath.Join("recipes", "core", name+".json"))
	if e != nil {
		t.Fatal(e)
	}
	d, e := parseRecipe(raw)
	if e != nil {
		t.Fatal(e)
	}
	// Exercise the browser-authored graph through actual execution, not only
	// structural admission. Every core fixture has an independent shared graph.
	golden, e := os.ReadFile("recipes/flows/program-cases.json")
	if e != nil {
		t.Fatal(e)
	}
	var cases []struct {
		File       string
		Definition json.RawMessage
	}
	if e = json.Unmarshal(golden, &cases); e != nil {
		t.Fatal(e)
	}
	found := false
	for _, c := range cases {
		if c.File == "recipes/core/"+name+".json" {
			d, e = parseRecipe(c.Definition)
			if e != nil {
				t.Fatal(e)
			}
			found = true
			break
		}
	}
	if !found {
		t.Fatal("missing core browser graph", name)
	}
	p, e := compileRecipe(d)
	if e != nil {
		t.Fatal(e)
	}
	return p
}

func TestRecipeCoreScriptSyntax(t *testing.T) {
	for _, test := range []struct {
		hex  string
		op   uint64
		data string
		end  uint64
	}{
		{"00", 0, "", 1}, {"0161", 1, "61", 2}, {"4c026162", 76, "6162", 4}, {"4d02006162", 77, "6162", 5}, {"4e020000006162", 78, "6162", 7}, {"51", 81, "", 1}, {"ff", 255, "", 1},
	} {
		b, _ := hex.DecodeString(test.hex)
		tok := recipeScriptToken(b, 0).Object
		if tok["state"].Text != "token" || tok["opcode"].Uint != test.op || hex.EncodeToString(tok["data"].Bytes) != test.data || tok["end"].Uint != test.end || tok["push"].Bool != (test.op <= 78) {
			t.Fatal(test, tok)
		}
	}
	for _, s := range []string{"01", "4c", "4c02aa", "4d01", "4d0200aa", "4e010000", "4effffffff"} {
		b, _ := hex.DecodeString(s)
		if recipeScriptToken(b, 0).Object["state"].Text != "malformed" {
			t.Fatal(s)
		}
	}
	if recipeScriptToken(nil, 0).Object["state"].Text != "end" || recipeScriptToken(nil, ^uint64(0)).Object["state"].Text != "out_of_range" {
		t.Fatal("offset overflow")
	}
	m := recipeOrderedMachine{ctx: context.Background()}
	parsed, _, e := m.protocolCall("script_tokens", []recipeOrderedValue{rovBytes([]byte{0, 0x51, 2, 1})})
	if e != nil || parsed.Object["complete"].Bool || parsed.Object["error_offset"].Uint != 2 || len(parsed.Object["tokens"].List) != 2 {
		t.Fatal(parsed, e)
	}
	b := append([]byte{78, 0, 0, 1, 0}, bytes.Repeat([]byte{99}, 65536)...)
	if token := recipeScriptToken(b, 0); token.Object["state"].Text != "token" || len(token.Object["data"].Bytes) != 65536 {
		t.Fatal("large push truncated")
	}
	m.work = 0
	if _, _, e = m.protocolCall("script_tokens", []recipeOrderedValue{rovBytes(bytes.Repeat([]byte{0}, recipeOrderedMaxWork))}); e == nil {
		t.Fatal("unbounded token work")
	}
}

func TestRecipeCoreGenericPrimitives(t *testing.T) {
	m := recipeOrderedMachine{ctx: context.Background()}
	for _, test := range []struct {
		name string
		args []recipeOrderedValue
		want recipeOrderedValue
	}{
		{"bytes_u64_le", []recipeOrderedValue{rovBytes([]byte{255, 255, 255, 255, 255, 255, 255, 255})}, rovUint(^uint64(0))},
		{"bytes_u64_le", []recipeOrderedValue{rovBytes(make([]byte, 9))}, recipeOrderedValue{Kind: "missing"}},
		{"bytes_utf8", []recipeOrderedValue{rovBytes([]byte{255})}, recipeOrderedValue{Kind: "missing"}},
		{"bytes_utf8", []recipeOrderedValue{rovBytes([]byte("hello 世界"))}, rovText("hello 世界")},
		{"bytes_hex", []recipeOrderedValue{rovBytes([]byte{0, 255})}, rovText("00ff")},
		{"object_find", []recipeOrderedValue{{Kind: "object", Object: map[string]recipeOrderedValue{}}, rovText("absent")}, recipeOrderedValue{Kind: "missing"}},
	} {
		v, handled, e := m.protocolCall(test.name, test.args)
		if e != nil || !handled || !reflect.DeepEqual(v, test.want) {
			t.Fatal(test.name, v, e)
		}
	}
	original := recipeOrderedValue{Kind: "list", List: []recipeOrderedValue{rovUint(1)}}
	v, _, e := m.protocolCall("list_append", []recipeOrderedValue{original, rovUint(2)})
	if e != nil || len(v.List) != 2 || len(original.List) != 1 {
		t.Fatal(v, e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	m.ctx = ctx
	if _, _, e = m.protocolCall("script_tokens", []recipeOrderedValue{rovBytes(nil)}); e == nil {
		t.Fatal("cancel ignored")
	}
}

func TestRecipeCoreRealWitnessOwnershipAndRows(t *testing.T) {
	ctx := context.Background()
	block, _ := recipeDependencyReferenceBlock(t)
	inputs, witnesses := 0, 0
	if e := recipeBitcoinEventsFromBlock(ctx, block, func(v map[string]recipeOrderedValue) error {
		if v["kind"].Text != "input" {
			return nil
		}
		inputs++
		in := block.Transactions[v["tx_index"].Uint].Inputs[v["input_index"].Uint]
		if hex.EncodeToString(v["script_sig"].Bytes) != in.ScriptSig || len(v["witness"].List) != len(in.Witness) {
			t.Fatal("input bytes differ")
		}
		for i, item := range v["witness"].List {
			if hex.EncodeToString(item.Bytes) != in.Witness[i] {
				t.Fatal("witness bytes differ")
			}
			witnesses++
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	wantInputs := 0
	for _, tx := range block.Transactions {
		wantInputs += len(tx.Inputs)
	}
	if inputs != wantInputs || witnesses == 0 {
		t.Fatal(inputs, wantInputs, witnesses)
	}
	for _, name := range []string{"bitcoin-witnesses", "bitcoin-script-tokens"} {
		p := coreFixture(t, name)
		count := 0
		if e := p.evaluateOrderedSparseInto(ctx, block, func(row recipeRowProposal) error {
			count++
			if len(row.Value) == 0 {
				t.Fatal("empty row")
			}
			return nil
		}); e != nil {
			t.Fatal(name, e)
		}
		want := witnesses
		if strings.Contains(name, "script") {
			want = 0
			for _, tx := range block.Transactions {
				want += len(tx.Outputs)
			}
		}
		if count != want {
			t.Fatal(name, count, want)
		}
	}
	// Mutating decoded views cannot change the new source: it owns raw bytes.
	block.Transactions[0].Inputs[0].ScriptSig = "ff"
	if e := recipeBitcoinEventsFromBlock(ctx, block, func(v map[string]recipeOrderedValue) error {
		if v["kind"].Text == "input" && v["coinbase"].Bool && hex.EncodeToString(v["script_sig"].Bytes) == "ff" {
			t.Fatal("caller edits trusted")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}

func TestRecipeCoreStateRecoveryAndPublication(t *testing.T) {
	ctx := context.Background()
	p := coreFixture(t, "bitcoin-input-state")
	root := t.TempDir()
	g, e := openRecipeTablesGeneration(root, p)
	if e != nil {
		t.Fatal(e)
	}
	if e = g.create(ctx); e != nil {
		t.Fatal(e)
	}
	blocks := recipeCoordinatorSource(t)
	for _, height := range []int64{0, 1} {
		if e = g.apply(ctx, blocks[height], orderedGenerationTestGuard); e != nil {
			t.Fatal(e)
		}
	}
	check := func(want uint64) {
		_, point, e := g.snapshot(ctx)
		if e != nil {
			t.Fatal(e)
		}
		edit := newRecipeTablesEdit(ctx, g.profileRoot, point.Root, p.definition.Tables)
		v, e := edit.ReadOrdered(ctx, recipeStateKey{Table: "counts", Key: "inputs"})
		if e != nil || v.Uint != want {
			t.Fatal(v, e)
		}
		edit.AbortOrdered()
	}
	check(2)
	g, e = openRecipeTablesGeneration(root, p)
	if e != nil {
		t.Fatal(e)
	}
	check(2)
	if e = g.reconcile(ctx, 0, func(_ context.Context, h int64) (string, error) { return blocks[h].Hash, nil }, orderedGenerationTestGuard); e != nil {
		t.Fatal(e)
	}
	check(1)
	if e = g.apply(ctx, blocks[1], func(func() error) error { return nil }); e == nil {
		t.Fatal("publication without callback")
	}
	check(1)
	if e = g.apply(ctx, blocks[1], orderedGenerationTestGuard); e != nil {
		t.Fatal(e)
	}
	check(2)
	// Public reviewed scheduling recognizes both new sparse and state sources.
	a := runTestApp(t)
	a.indexRunSourceBlock = func(_ context.Context, target blockTarget, _ string) (blockView, error) {
		return blocks[target.Height], nil
	}
	choices := []indexRunSelection{}
	for _, name := range []string{"bitcoin-witnesses", "bitcoin-script-tokens", "bitcoin-input-state"} {
		d := coreFixture(t, name).definition
		d.Origin = 1
		raw, _ := recipeMarshalDocument(d)
		v := registryView(t, indexInterfaceCall(indexInterfaceHandler(a), "POST", "/api/v1/index/recipes", registryPayload(string(raw), "")))
		if !v.Runnable {
			t.Fatal("new core source not runnable")
		}
		choices = append(choices, indexRunSelection{Index: d.ID, Armed: true})
	}
	one := int64(1)
	req := indexRunRequest{In: &one, Out: &one, Consumers: choices}
	plan, e := a.planIndexRun(ctx, req)
	if e != nil || !plan.Ready {
		t.Fatal(plan, e)
	}
	if _, e = a.startIndexRun(ctx, req, plan.PlanID); e != nil {
		t.Fatal(e)
	}
	run := waitRun(t, a)
	if run.Run.State != "complete" || run.Run.Counts.SourceReads != 1 {
		t.Fatal(run.Run)
	}
}
