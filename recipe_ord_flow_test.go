package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestRecipeProtocolGraphAdmission(t *testing.T) {
	files, err := filepath.Glob("recipes/protocols/*.json")
	if err != nil || len(files) != 17 {
		t.Fatal(files, err)
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			d, err := parseRecipe(raw)
			if err != nil {
				t.Fatal(err)
			}
			p, err := compileRecipe(d)
			if err != nil {
				t.Fatal(err)
			}
			if p.definition.Source != recipeBitcoinEventsSource {
				t.Fatal("protocol parser leaked into source")
			}
			document, err := recipeMarshalDocument(d)
			if err != nil {
				t.Fatal(err)
			}
			payload, _ := json.Marshal(map[string]any{"recipe": json.RawMessage(document)})
			if len(payload) > recipeRegistryMaxRequest {
				t.Fatal("request exceeds existing limit")
			}
		})
	}
}

func TestRecipeProtocolTablesRealParityAndReviewedCohort(t *testing.T) {
	ctx := context.Background()
	block, _ := recipeDependencyReferenceBlock(t)
	block.Verification.HeaderChainMatch = true
	core := []*recipeProgram{}
	for _, name := range []string{"bitmap-districts", "bitmap-parcel-claims"} {
		read := func(path string) *recipeProgram {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			d, err := parseRecipe(raw)
			if err != nil {
				t.Fatal(err)
			}
			p, err := compileRecipe(d)
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		baseline := read("recipes/builtins/" + name + "-standard-v1.json")
		p := read("recipes/protocols/" + name + "-from-bitcoin.json")
		core = append(core, p)
		roots := []string{}
		for _, program := range []*recipeProgram{baseline, p} {
			g, err := openRecipeTablesGeneration(t.TempDir(), program)
			if err != nil {
				t.Fatal(err)
			}
			if err = g.create(ctx); err != nil {
				t.Fatal(err)
			}
			if err = g.apply(ctx, block, orderedGenerationTestGuard); err != nil {
				t.Fatal(err)
			}
			_, point, err := g.snapshot(ctx)
			if err != nil {
				t.Fatal(err)
			}
			roots = append(roots, point.Root)
			g, err = openRecipeTablesGeneration(g.root, program)
			if err != nil {
				t.Fatal(err)
			}
			_, reopened, err := g.snapshot(ctx)
			if err != nil || reopened.Root != point.Root {
				t.Fatal("protocol state reopen", reopened, err)
			}
		}
		if roots[0] != roots[1] {
			t.Fatal(name, "typed state root differs from existing reveal-source program", roots)
		}
	}
	a := runTestApp(t)
	raw, _, err := exactVerifiedBlockPayload(block)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteAt(raw[:80], block.Height*80)
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	// This is a selected-local-header test fixture, not a fabricated full chain.
	a.setStatus(func(s *appStatus) {
		s.HeaderCount = block.Height + 1
		s.HeaderHeight = block.Height
		s.TipHash = block.Hash
	})
	block.Verification.HeaderChainMatch = true
	block.inscriptionExtraction = nil
	a.indexRunSourceBlock = func(_ context.Context, target blockTarget, _ string) (blockView, error) {
		if target.Height != block.Height {
			t.Error("hidden protocol prefix", target.Height)
		}
		return block, nil
	}
	p := recipeOrdFlowFixture(t)
	p.definition.Origin = block.Height
	core = append(core, p)
	properties := recipePropertiesFlowFixture(t)
	properties.definition.Origin = block.Height
	core = append(core, properties)
	metadataRaw, err := os.ReadFile("recipes/protocols/ord-metadata-from-bitcoin.json")
	if err != nil {
		t.Fatal(err)
	}
	metadataDefinition, err := parseRecipe(metadataRaw)
	if err != nil {
		t.Fatal(err)
	}
	metadataDefinition.Origin = block.Height
	metadata, err := compileRecipe(metadataDefinition)
	if err != nil {
		t.Fatal(err)
	}
	core = append(core, metadata)
	choices := []indexRunSelection{}
	views := []recipeRegistryView{}
	for _, p := range core {
		document, err := recipeMarshalDocument(p.definition)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(map[string]any{"recipe": json.RawMessage(document)})
		v := registryView(t, indexInterfaceCall(indexInterfaceHandler(a), "POST", "/api/v1/index/recipes", string(raw)))
		views = append(views, v)
		choices = append(choices, indexRunSelection{Index: v.Recipe.ID, Armed: true})
	}
	height := block.Height
	req := indexRunRequest{In: &height, Out: &height, Consumers: choices}
	plan, err := a.planIndexRun(ctx, req)
	if err != nil || !plan.Ready {
		t.Fatal(plan, err)
	}
	if _, err = a.startIndexRun(ctx, req, plan.PlanID); err != nil {
		t.Fatal(err)
	}
	run := waitRecipeSparseLargeRun(t, a)
	if run.Run.State != "complete" || run.Run.Counts.SourceReads != 1 || run.Run.Counts.InscriptionExtractions != 0 {
		t.Fatal(run.Run)
	}
	for _, v := range views {
		out, _, err := a.readRecipeOutput(ctx, v.Recipe.ID, v.Revision, v.SemanticHash, height, 0, 5, "")
		if err != nil || out["state"] != "covered" {
			t.Fatal(out, err)
		}
	}
	plan, err = a.planIndexRun(ctx, req)
	if err != nil || !plan.Ready {
		t.Fatal(plan, err)
	}
	if _, err = a.startIndexRun(ctx, req, plan.PlanID); err != nil {
		t.Fatal(err)
	}
	if run = waitRecipeSparseLargeRun(t, a); run.Run.State != "complete" || run.Run.Counts.SourceReads != 0 {
		t.Fatal("protocol coverage reuse", run.Run)
	}
}

func recipeOrdFlowFixture(t *testing.T) *recipeProgram {
	t.Helper()
	raw, err := os.ReadFile("recipes/protocols/ord-reveals-from-bitcoin.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	p, err := compileRecipe(d)
	if err != nil {
		t.Fatal(err)
	}
	if d.Source != "bitcoin.events" || d.Flow == nil {
		t.Fatal("protocol must be ordinary Bitcoin graph")
	}
	return p
}

func recipeOrdCompareRows(t *testing.T, rows []recipeOrderedValue, want *inscriptionBlockResult) {
	t.Helper()
	if len(rows) != len(want.Occurrences) {
		t.Fatalf("occurrence count: got %d want %d", len(rows), len(want.Occurrences))
	}
	for i, row := range rows {
		got := row.Object
		w := want.Occurrences[i]
		env := w.Envelope
		texts := map[string]string{"id": w.ID, "txid": w.TxID, "wtxid": w.WTxID, "block": w.BlockHash, "script_sha256": w.ScriptSHA256, "content_hash": w.ContentSHA256, "ref": inscriptionCoordinate(uint32(w.TxIndex), w.Index, w.BlockHeight)}
		for k, v := range texts {
			if got[k].Kind != "text" || got[k].Text != v {
				t.Fatalf("row %d %s: %v want %s", i, k, got[k], v)
			}
		}
		for k, v := range map[string]uint64{"height": uint64(w.BlockHeight), "tx_index": uint64(w.TxIndex), "input_index": uint64(w.InputIndex), "reveal_index": uint64(w.Index), "envelope_index": uint64(w.EnvelopeIndex), "block_order": uint64(i), "witness_script_index": uint64(w.WitnessScriptIndex), "script_offset": uint64(w.ScriptOffset)} {
			if got[k].Kind != "uint" || got[k].Uint != v {
				t.Fatalf("row %d %s: %v want %d", i, k, got[k], v)
			}
		}
		for k, v := range map[string]bool{"has_body": env.HasBody, "has_content_type": w.HasContentType, "pushnum": env.Pushnum, "stutter": env.Stutter, "duplicate_fields": env.Duplicate, "incomplete_field": env.Incomplete, "unrecognized_even_field": env.Unbound} {
			if got[k].Kind != "bool" || got[k].Bool != v {
				t.Fatalf("row %d %s: %v want %v", i, k, got[k], v)
			}
		}
		meta, _ := hex.DecodeString(env.Metadata)
		for k, v := range map[string][]byte{"body": w.Body, "content_type": []byte(env.ContentType), "content_encoding": []byte(env.ContentEncoding), "metadata": meta} {
			if got[k].Kind != "bytes" || !bytes.Equal(got[k].Bytes, v) {
				t.Fatalf("row %d %s differs", i, k)
			}
		}
		if env.Pointer == nil {
			if got["has_pointer"].Bool || got["pointer"].Uint != 0 {
				t.Fatal("invented pointer")
			}
		} else if !got["has_pointer"].Bool || got["pointer"].Kind != "uint" || got["pointer"].Uint != *env.Pointer {
			t.Fatal("pointer differs")
		}
		if env.Delegate == "" {
			if got["has_delegate"].Bool || got["delegate"].Text != "" {
				t.Fatal("invented delegate")
			}
		} else if !got["has_delegate"].Bool || got["delegate"].Text != env.Delegate {
			t.Fatal("delegate differs")
		}
		parents := []string{}
		for _, v := range got["parents"].List {
			parents = append(parents, v.Text)
		}
		if !reflect.DeepEqual(parents, append([]string{}, env.Parents...)) {
			t.Fatal("parents differ")
		}
		payload := []string{}
		for _, v := range got["payload"].List {
			payload = append(payload, hex.EncodeToString(v.Bytes))
		}
		if !reflect.DeepEqual(payload, append([]string{}, w.PayloadHex...)) {
			t.Fatal("payload differs")
		}
		fields := map[string][]string{}
		for tag, vs := range got["fields"].Object {
			for _, v := range vs.List {
				fields[tag] = append(fields[tag], hex.EncodeToString(v.Bytes))
			}
		}
		if !reflect.DeepEqual(fields, env.Fields) {
			t.Fatal("tag fields differ")
		}
	}
}

func TestRecipeOrdFlowRealBlockParity(t *testing.T) {
	p := recipeOrdFlowFixture(t)
	block, want := recipeDependencyReferenceBlock(t)
	if len(want.Occurrences) == 0 {
		t.Fatal("positive real Ord fixture required")
	}
	rows := []recipeOrderedValue{}
	err := p.evaluateOrderedSparseTypedEventsInto(context.Background(), func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsFromBlock(context.Background(), block, sink)
	}, func(table, key string, value recipeOrderedValue) error {
		if table != "reveals" || key != value.Object["ref"].Text {
			t.Fatal("row identity")
		}
		rows = append(rows, value)
		plain, err := recipeOrderedRowValue(value)
		if err != nil {
			return err
		}
		if _, err = json.Marshal(plain); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	recipeOrdCompareRows(t, rows, want)
	t.Logf("matched %d actual block-792435 envelopes, fields and payloads", len(rows))
}

// Controlled events isolate parser policy. Only the test above uses the owned
// authenticated raw source; these are not consensus or chain-coverage evidence.
func TestRecipeOrdFlowScannerAndFields(t *testing.T) {
	p := recipeOrdFlowFixture(t)
	valid := inscriptionTestScript([]byte{1}, []byte("text/plain"), nil, []byte("body"))
	parent := append(bytes.Repeat([]byte{2}, 32), 1)
	cases := []struct {
		name string
		tx   transactionView
	}{
		{"multiple-inputs", inscriptionTestTx(append(append([]byte{}, valid...), valid...), valid)},
		{"invalid-later-push-discards-input", inscriptionTestTx(append(append([]byte{}, valid...), 0x4c), valid)},
		{"invalid-opcode-consumed", inscriptionTestTx(append([]byte{0, 99, 3, 'o', 'r', 'd', 0xac}, valid...))},
		{"unterminated", inscriptionTestTx(valid[:len(valid)-1])},
		{"stutter", inscriptionTestTx(append([]byte{0}, valid...))},
		{"nonminimal-empty", inscriptionTestTx(append([]byte{76, 0}, valid[1:]...))},
		{"pushnums", inscriptionTestTx([]byte{0, 99, 3, 'o', 'r', 'd', 81, 79, 0, 82, 96, 104})},
		{"duplicate-incomplete", inscriptionTestTx(inscriptionTestScript([]byte{1}, []byte("x"), []byte{1}, []byte("y"), []byte{17}))},
		{"fields", inscriptionTestTx(inscriptionTestScript([]byte{3}, parent, []byte{3}, append(bytes.Repeat([]byte{3}, 32), 0), []byte{11}, parent, []byte{2}, append([]byte{3}, make([]byte, 12)...), []byte{5}, []byte{0xa1}, []byte{5}, []byte{1, 2}, []byte{4}, nil, nil, []byte{0xff, 0}))},
		{"empty-value-versus-body", inscriptionTestTx(inscriptionTestScript([]byte{1}, nil, []byte{2}, nil, nil))},
		{"duplicate-pointer", inscriptionTestTx(inscriptionTestScript([]byte{2}, []byte{1}, []byte{2}, []byte{2}, nil))},
	}
	for _, size := range []int{0, 75, 76, 255, 256, 65535, 65536} {
		cases = append(cases, struct {
			name string
			tx   transactionView
		}{"large-push-" + strconv.Itoa(size), inscriptionTestTx(inscriptionTestScript(nil, bytes.Repeat([]byte{0xff}, size)))})
	}
	for _, control := range []string{"", "00", "c1", strings.Repeat("ff", 33)} {
		tx := inscriptionTestTx(valid)
		tx.Inputs[0].Witness[1] = control
		tx.Inputs[0].Witness = append(tx.Inputs[0].Witness, "5001")
		cases = append(cases, struct {
			name string
			tx   transactionView
		}{"annex-" + control, tx})
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			block := inscriptionTestBlock(c.tx)
			want, err := extractInscriptionOccurrences(block)
			if err != nil {
				t.Fatal(err)
			}
			rows := []recipeOrderedValue{}
			err = p.evaluateOrderedSparseTypedEventsInto(context.Background(), func(sink func(map[string]recipeOrderedValue) error) error {
				for ti, tx := range block.Transactions {
					base := map[string]recipeOrderedValue{"kind": rovText("tx_begin"), "block": rovText(block.Hash), "height": rovUint(uint64(block.Height)), "txid": rovText(tx.TxID), "wtxid": rovText(tx.WTxID), "tx_index": rovUint(uint64(ti)), "coinbase": rovBool(tx.Coinbase)}
					if e := sink(base); e != nil {
						return e
					}
					for vin, in := range tx.Inputs {
						event := map[string]recipeOrderedValue{}
						for k, v := range base {
							event[k] = v
						}
						event["kind"] = rovText("input")
						event["input_index"] = rovUint(uint64(vin))
						items := []recipeOrderedValue{}
						for _, hexItem := range in.Witness {
							item, _ := hex.DecodeString(hexItem)
							items = append(items, rovBytes(item))
						}
						event["witness"] = recipeOrderedValue{Kind: "list", List: items}
						if e := sink(event); e != nil {
							return e
						}
					}
				}
				return nil
			}, func(_, _ string, v recipeOrderedValue) error { rows = append(rows, v); return nil })
			if err != nil {
				t.Fatal(err)
			}
			recipeOrdCompareRows(t, rows, &want)
		})
	}
}
