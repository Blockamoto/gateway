package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func nativeInventoryBitcoinTestProgram(t *testing.T) *recipeProgram {
	t.Helper()
	raw, err := os.ReadFile("recipes/protocols/ord-inventory-from-bitcoin.json")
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

func TestNativeInventoryBitcoinCandidateBinding(t *testing.T) {
	p, err := nativeInventoryBitcoinRecipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Log("candidate bundle", nativeInventoryBitcoinSemantic, "program", p.semanticHash())
	d, err := findIndexDefinition("inscriptions")
	if err != nil {
		t.Fatal(err)
	}
	legacy := legacyIndexDefinition(d)
	if d.RuleHash != builtinInscriptionLegacyV2Rule || legacy.RuleHash != builtinInscriptionLegacyV1Rule || d.ExecutableEquivalence == nil || d.ExecutableEquivalence.Status != "active-reviewed" || !bytes.Equal(d.ExecutableRecipe, nativeInventoryBitcoinJSON) || len(d.ExecutableRecipeVariants) != 5 || !strings.Contains(d.ExecutableRecipeVariants[0].Name, "Current producer") {
		t.Fatal("candidate changed active native contract", d)
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var copy indexDefinition
	if err = json.Unmarshal(raw, &copy); err != nil || legacyIndexDefinition(copy).RuleHash != builtinInscriptionLegacyV1Rule {
		t.Fatal("candidate metadata changed frozen identity", err)
	}
}

// Retain the frozen-v1 rejection evidence while proving the explicit v2 graph
// closes that individual boundary. Maximal admission remains a separate gate.
func TestNativeInventoryBitcoinLegacySupportedWorkBoundary(t *testing.T) {
	p := recipeOrdFlowFixture(t)
	script := append([]byte{0, 99, 3, 'o', 'r', 'd'}, bytes.Repeat([]byte{0}, 3000)...)
	script = append(script, 104)
	block := inscriptionTestBlock(inscriptionTestTx(script))
	want, err := extractInscriptionOccurrences(block)
	if err != nil || len(want.Occurrences) != 1 || len(want.Occurrences[0].PayloadHex) != 3000 {
		t.Fatal("legacy supported fixture", len(want.Occurrences), err)
	}
	rows := 0
	err = p.evaluateOrderedSparseTypedEventsInto(context.Background(), func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeFlowControlledEvents(block, sink)
	}, func(_, _ string, _ recipeOrderedValue) error { rows++; return nil })
	if err == nil {
		t.Fatalf("work boundary changed: graph now accepts legacy fixture (%d rows); review native admission gate", rows)
	}
	t.Logf("legacy accepted 3000 pushes (%d script bytes); ordinary graph rejected before receipt: %v", len(script), err)
	got, err := nativeInventoryBitcoinCollect(context.Background(), block, func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeFlowControlledEvents(block, sink)
	})
	if err != nil {
		t.Fatal("v2 inventory still rejects prior work boundary", err)
	}
	compareNativeInventoryCandidate(t, block, got)
}

func TestNativeInventoryBitcoinLegacySupportedFieldBoundary(t *testing.T) {
	parts := [][]byte{}
	for i := 1; i <= 65; i++ {
		parts = append(parts, []byte{byte(i)}, []byte{1})
	}
	block := inscriptionTestBlock(inscriptionTestTx(inscriptionTestScript(parts...)))
	want, err := extractInscriptionOccurrences(block)
	if err != nil || len(want.Occurrences) != 1 || len(want.Occurrences[0].Envelope.Fields) != 65 {
		t.Fatal("legacy field fixture", err)
	}
	p := recipeOrdFlowFixture(t)
	err = p.evaluateOrderedSparseTypedEventsInto(context.Background(), func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeFlowControlledEvents(block, sink)
	}, func(_, _ string, _ recipeOrderedValue) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "object") {
		t.Fatal("frozen v1 field boundary changed", err)
	}
	t.Log("legacy accepted 65 distinct tags; frozen v1 graph rejected:", err)
	got, err := nativeInventoryBitcoinCollect(context.Background(), block, func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeFlowControlledEvents(block, sink)
	})
	if err != nil {
		t.Fatal("v2 inventory still rejects prior field boundary", err)
	}
	compareNativeInventoryCandidate(t, block, got)
}

func compareNativeInventoryCandidate(t *testing.T, block blockView, got inscriptionBlockResult) {
	t.Helper()
	want, err := extractInscriptionOccurrences(block)
	if err != nil {
		t.Fatal(err)
	}
	if got.inventoryReceipt != nil {
		t.Fatal("inactive candidate acquired native receipt")
	}
	if inscriptionInventoryDigest(got) != want.inventoryReceipt.Digest {
		a, _ := json.Marshal(got)
		b, _ := json.Marshal(want)
		t.Fatalf("complete inventory digest differs\nactual %s\nlegacy %s", a, b)
	}
	want.inventoryReceipt = nil
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("native nil/empty or private field representation differs\nactual %#v\nlegacy %#v", got, want)
	}
	if validateCompleteInscriptionInventory(block, &got) == nil {
		t.Fatal("candidate acquired authority without native equivalence")
	}
	// This receipt is explicit test-only authority for proving the unchanged
	// physical retention projections. Production candidates cannot issue it.
	for _, result := range []*inscriptionBlockResult{&got, &want} {
		result.inventoryReceipt = &inscriptionInventoryReceipt{TransactionCount: block.TransactionCount, OccurrenceCount: len(result.Occurrences), DiagnosticCount: len(result.Diagnostics), Digest: inscriptionInventoryDigest(*result)}
	}
	for _, mode := range []string{"lean", "full"} {
		for _, ids := range []bool{false, true} {
			a, err := inscriptionPayloadFromRecipes(context.Background(), block, &got, mode, ids)
			if err != nil {
				t.Fatal(err)
			}
			b, err := inscriptionPayloadFromRecipes(context.Background(), block, &want, mode, ids)
			if err != nil {
				t.Fatal(err)
			}
			left, _ := json.Marshal(a)
			right, _ := json.Marshal(b)
			if !bytes.Equal(left, right) {
				t.Fatalf("%s IDs=%v physical payload differs", mode, ids)
			}
		}
	}
}

func TestNativeInventoryBitcoinCandidateRealAndVerificationParity(t *testing.T) {
	block, _ := recipeDependencyReferenceBlock(t)
	for _, state := range []string{"pending", "anchored", "consensus"} {
		block.Verification.HeaderChainMatch = state != "pending"
		block.Verification.ConsensusValidated = state == "consensus"
		block.Verification.P2PChecksum = true
		got, err := nativeInventoryBitcoinCandidate(context.Background(), block)
		if err != nil {
			t.Fatal(state, err)
		}
		compareNativeInventoryCandidate(t, block, got)
	}
	changed := block
	changed.Transactions = append([]transactionView(nil), block.Transactions...)
	changed.Transactions[1].TxID = strings.Repeat("f", 64)
	got, err := nativeInventoryBitcoinCandidate(context.Background(), changed)
	if err != nil {
		t.Fatal(err)
	}
	compareNativeInventoryCandidate(t, block, got)
	if err := nativeInventoryBitcoinCheckEquivalence(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeInventoryBitcoinCandidateDiagnosticsAndFields(t *testing.T) {
	valid := inscriptionTestScript([]byte{1}, []byte("text/plain"), nil, []byte("body"))
	parent := append(bytes.Repeat([]byte{2}, 32), 1)
	cases := map[string]transactionView{
		"multiple":              inscriptionTestTx(append(append([]byte{}, valid...), valid...), valid),
		"malformed-after-valid": inscriptionTestTx(append(append([]byte{}, valid...), 0x4c), valid),
		"diagnostic-order":      inscriptionTestTx(append(append([]byte{0, 99, 3, 'o', 'r', 'd', 0xac}, valid...), valid[:len(valid)-1]...)),
		"stutter":               inscriptionTestTx(append([]byte{0}, valid...)),
		"pushnums":              inscriptionTestTx([]byte{0, 99, 3, 'o', 'r', 'd', 81, 79, 0, 82, 96, 104}),
		"fields":                inscriptionTestTx(inscriptionTestScript([]byte{1}, []byte{0xff}, []byte{1}, nil, []byte{3}, parent, []byte{11}, parent, []byte{2}, []byte{1, 0, 0}, []byte{5}, []byte{0xff}, []byte{5}, []byte{0}, []byte{4}, nil, nil, []byte{0xff, 0})),
		"incomplete":            inscriptionTestTx(inscriptionTestScript([]byte{1})),
		"empty":                 inscriptionTestTx(inscriptionTestScript()),
		"partial-prefix":        inscriptionTestTx([]byte{0, 99}),
	}
	for name, tx := range cases {
		t.Run(name, func(t *testing.T) {
			block := inscriptionTestBlock(tx)
			got, err := nativeInventoryBitcoinCollect(context.Background(), block, func(sink func(map[string]recipeOrderedValue) error) error {
				return recipeFlowControlledEvents(block, sink)
			})
			if err != nil {
				t.Fatal(err)
			}
			compareNativeInventoryCandidate(t, block, got)
		})
	}
}

func TestNativeInventoryBitcoinCandidateFailureDoesNotIssueReceipt(t *testing.T) {
	block := inscriptionTestBlock(inscriptionTestTx(inscriptionTestScript(nil, []byte("body"))))
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := nativeInventoryBitcoinCollect(cancelled, block, func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeFlowControlledEvents(block, sink)
	})
	if !errors.Is(err, context.Canceled) || got.inventoryReceipt != nil || len(got.Occurrences) != 0 {
		t.Fatal(got, err)
	}
	stop := errors.New("incomplete source")
	got, err = nativeInventoryBitcoinCollect(context.Background(), block, func(sink func(map[string]recipeOrderedValue) error) error {
		if err := recipeFlowControlledEvents(block, sink); err != nil {
			return err
		}
		return stop
	})
	if !errors.Is(err, stop) || got.inventoryReceipt != nil || len(got.Occurrences) != 0 {
		t.Fatal(got, err)
	}
	if _, err = nativeInventoryBitcoinCandidate(context.Background(), block); err == nil {
		t.Fatal("controlled decoded data acquired owned-raw authority")
	}
}

func TestNativeInventoryBitcoinDispatcherOwnedReceiptAndCancellation(t *testing.T) {
	ctx := context.Background()
	block, _ := recipeDependencyReferenceBlock(t)
	block.Verification.HeaderChainMatch = true
	want, err := extractInscriptionOccurrences(block)
	if err != nil {
		t.Fatal(err)
	}
	got, err := extractInscriptionOccurrencesContext(ctx, block)
	if err != nil {
		t.Fatal(err)
	}
	if got.inventoryReceipt == nil || got.inventoryReceipt.producerProfile != nativeInventoryBitcoinAdapterProfile || got.inventoryReceipt.Digest != want.inventoryReceipt.Digest {
		t.Fatal("ordinary producer lost compatible complete receipt")
	}
	if err = validateCompleteInscriptionInventory(block, &got); err != nil {
		t.Fatal(err)
	}
	block.inscriptionExtraction = &got
	source, err := recipeOrderedSourceFromBlock(ctx, block)
	if err != nil {
		t.Fatal(err)
	}
	prepared := &indexRunPrepared{block: block, orderedSource: source, orderedAttempted: true}
	ctx = context.WithValue(ctx, indexRunPreparedKey{}, prepared)
	reused, err := extractInscriptionOccurrencesContext(ctx, block)
	if err != nil || reused.inventoryReceipt != got.inventoryReceipt {
		t.Fatal("valid owned inventory was reparsed", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if result, err := extractInscriptionOccurrencesContext(cancelled, block); !errors.Is(err, context.Canceled) || result.inventoryReceipt != nil {
		t.Fatal("cancelled cached path returned authority", err)
	}
	changed := block
	changed.Verification.HeaderChainMatch = false
	changed.Verification.ConsensusValidated = false
	changed.Verification.P2PChecksum = !block.Verification.P2PChecksum
	fresh, err := extractInscriptionOccurrencesContext(ctx, changed)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.inventoryReceipt == got.inventoryReceipt || !nativeInventoryVerificationMatches(changed, &fresh) {
		t.Fatal("stale admitted verification metadata reused")
	}
	legacyChanged, err := extractInscriptionOccurrences(changed)
	if err != nil || inscriptionInventoryDigest(fresh) != legacyChanged.inventoryReceipt.Digest {
		t.Fatal("current verification flags changed native bytes", err)
	}
	fake := inscriptionTestBlock(inscriptionTestTx(inscriptionTestScript(nil, []byte("body"))))
	frozen, err := extractInscriptionOccurrences(fake)
	if err != nil {
		t.Fatal(err)
	}
	fake.inscriptionExtraction = &frozen
	if result, err := extractInscriptionOccurrencesContext(context.Background(), fake); err == nil || result.inventoryReceipt != nil {
		t.Fatal("decoded-only receipt bypassed owned raw", err)
	}
}

// Lower only the three numeric admission thresholds for bounded accounting
// vectors. The production graph keeps the exact frozen whole-block limits.
func TestNativeInventoryBitcoinOrdinaryAdmissionAccounting(t *testing.T) {
	base := nativeInventoryBitcoinTestProgram(t)
	run := func(t *testing.T, block blockView, limits map[string]uint64) error {
		t.Helper()
		raw, err := recipeOrderedProgramJSON(*base.ordered)
		if err != nil {
			t.Fatal(err)
		}
		program, err := parseOrderedRecipeProgram(raw, true, base.definition.ExecutionProfile)
		if err != nil {
			t.Fatal(err)
		}
		found := map[string]uint64{}
		var visit func([]recipeOrderedInstruction)
		visit = func(steps []recipeOrderedInstruction) {
			for i := range steps {
				s := &steps[i]
				if s.Op == "require" && strings.HasPrefix(s.Name, "inventory_") {
					found[s.Name] = s.Expr.Args[1].Literal.Uint
					if limit, ok := limits[s.Name]; ok {
						s.Expr.Args[1].Literal.Uint = limit
					}
				}
				visit(s.Body)
				visit(s.Else)
			}
		}
		visit(program.Steps)
		if !reflect.DeepEqual(found, map[string]uint64{"inventory_witness_bytes_limit": inscriptionMaxWitnessBytes, "inventory_payload_items_limit": inscriptionMaxPayloadItems, "inventory_occurrence_limit": inscriptionMaxOccurrences}) {
			t.Fatal("production counters diverged", found)
		}
		p := *base
		p.ordered = &program
		return p.evaluateOrderedSparseTypedEventsInto(context.Background(), func(sink func(map[string]recipeOrderedValue) error) error {
			return recipeFlowControlledEvents(block, sink)
		}, func(_, _ string, _ recipeOrderedValue) error { return nil })
	}
	coinbase := inscriptionTestBlock()
	coinbase.Transactions[0].Inputs = []inputView{{Coinbase: true, Witness: []string{"", "00"}}}
	if err := run(t, coinbase, map[string]uint64{"inventory_witness_bytes_limit": 3}); err != nil {
		t.Fatal("exact witness boundary", err)
	}
	if err := run(t, coinbase, map[string]uint64{"inventory_witness_bytes_limit": 2}); err == nil || !strings.Contains(err.Error(), "inventory_witness_bytes_limit") {
		t.Fatal("coinbase witness/prefix was not charged", err)
	}
	valid := inscriptionTestScript([]byte{1})
	aborted := append([]byte{0, 99, 3, 'o', 'r', 'd', 1, 1, 0xac}, valid...)
	block := inscriptionTestBlock(inscriptionTestTx(aborted, valid))
	if err := run(t, block, map[string]uint64{"inventory_payload_items_limit": 3}); err != nil {
		t.Fatal("payload exact bound", err)
	}
	if err := run(t, block, map[string]uint64{"inventory_payload_items_limit": 2}); err == nil || !strings.Contains(err.Error(), "inventory_payload_items_limit") {
		t.Fatal("aborted payload not charged across inputs", err)
	}
	malformed := append(append([]byte{}, aborted...), 0x4c)
	if err := run(t, inscriptionTestBlock(inscriptionTestTx(malformed, valid)), map[string]uint64{"inventory_payload_items_limit": 1}); err != nil {
		t.Fatal("malformed whole script charged partial payload", err)
	}
	if err := run(t, block, map[string]uint64{"inventory_occurrence_limit": 1}); err == nil || !strings.Contains(err.Error(), "inventory_occurrence_limit") {
		t.Fatal("completed occurrences not charged across inputs", err)
	}
}

func TestNativeInventoryBitcoinCandidatePhysicalBytesAndLegacyContinuation(t *testing.T) {
	ctx := context.Background()
	first := bitmapDevelopmentFixtureBlock(bitmapDevelopmentStart, "", "0.bitmap", "ordinary")
	legacyFirst, err := extractInscriptionOccurrences(first)
	if err != nil {
		t.Fatal(err)
	}
	candidateFirst, err := nativeInventoryBitcoinCollect(ctx, first, func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeFlowControlledEvents(first, sink)
	})
	if err != nil {
		t.Fatal(err)
	}
	next := bitmapDevelopmentFixtureBlock(first.Height+1, first.Hash, "1.bitmap", "ordinary")
	// These bounded controlled blocks isolate native locator/commit bytes. The
	// separate real-block test proves authenticated raw inventory/payload parity.
	next.Transactions[1].Inputs[0].Witness = ordWitness050(append(inscriptionTestScript(nil, []byte("body")), 0x4c))
	legacyNext, err := extractInscriptionOccurrences(next)
	if err != nil {
		t.Fatal(err)
	}
	candidateNext, err := nativeInventoryBitcoinCollect(ctx, next, func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeFlowControlledEvents(next, sink)
	})
	if err != nil {
		t.Fatal(err)
	}
	// Test-only receipts let the unchanged writer verify physical parity. The
	// inactive production adapter deliberately cannot create these receipts.
	for i, result := range []*inscriptionBlockResult{&candidateFirst, &candidateNext} {
		block := first
		if i == 1 {
			block = next
		}
		result.inventoryReceipt = &inscriptionInventoryReceipt{TransactionCount: block.TransactionCount, OccurrenceCount: len(result.Occurrences), DiagnosticCount: len(result.Diagnostics), Digest: inscriptionInventoryDigest(*result)}
	}
	files := func(root string) map[string]string {
		out := map[string]string{}
		for path, digest := range recipeDependencyFiles(t, root) {
			relative, err := filepath.Rel(root, path)
			if err != nil {
				t.Fatal(err)
			}
			out[relative] = digest
		}
		return out
	}
	for _, mode := range []string{"lean", "full"} {
		t.Run(mode, func(t *testing.T) {
			stores := []*indexStore{}
			roots := []string{}
			for _, inventory := range []*inscriptionBlockResult{&legacyFirst, &candidateFirst, &legacyFirst} {
				root := t.TempDir()
				store, err := openIndexStore(root, "inscriptions")
				if err != nil {
					t.Fatal(err)
				}
				store.head.Mode = mode
				if err = store.appendPreparedBlock(first, first.Height, "ephemeral", inventory); err != nil {
					t.Fatal(err)
				}
				stores = append(stores, store)
				roots = append(roots, root)
			}
			if !reflect.DeepEqual(files(stores[0].dir), files(stores[1].dir)) {
				t.Fatal("candidate initial native files differ")
			}
			before := files(stores[2].dir)
			activeBefore, err := os.ReadFile(stores[2].locatorActivePath())
			if err != nil {
				t.Fatal(err)
			}
			firstCommit := stores[2].head.Commitment
			stores[2], err = openIndexStore(roots[2], "inscriptions")
			if err != nil {
				t.Fatal("frozen native reader rejected seed", err)
			}
			for i, store := range stores {
				inventory := &candidateNext
				if i == 0 {
					inventory = &legacyNext
				}
				if err = store.appendPreparedBlock(next, first.Height, "ephemeral", inventory); err != nil {
					t.Fatal(err)
				}
			}
			for _, store := range stores[1:] {
				if !reflect.DeepEqual(files(stores[0].dir), files(store.dir)) {
					t.Fatal("candidate continuation native files differ")
				}
			}
			after := files(stores[2].dir)
			for path, digest := range before {
				if strings.HasPrefix(path, "commits"+string(filepath.Separator)) && after[path] != digest {
					t.Fatal("continuation rewrote legacy bytes", path)
				}
			}
			activeAfter, err := os.ReadFile(stores[2].locatorActivePath())
			if err != nil {
				t.Fatal(err)
			}
			if len(activeAfter) != len(activeBefore)+indexLocatorActiveBytes || !bytes.Equal(activeAfter[:len(activeBefore)], activeBefore) {
				t.Fatal("native active locator did not preserve exact prefix plus one commit")
			}
			if commit, have, err := stores[2].activeLocatorCommit(next.Height); err != nil || !have || commit != stores[2].head.Commitment {
				t.Fatal("appended locator slot is not the expected commit", commit, have, err)
			}
			reopened, err := openIndexStore(roots[2], "inscriptions")
			if err != nil || reopened.head.Commitment != stores[0].head.Commitment {
				t.Fatal("frozen reader lost continued commitment", err)
			}
			secondCommit := reopened.head.Commitment
			for _, store := range stores {
				if err = store.reconcile(func(height int64) (string, error) {
					if height == first.Height {
						return first.Hash, nil
					}
					return strings.Repeat("e", 64), nil
				}); err != nil {
					t.Fatal(err)
				}
			}
			for _, store := range stores {
				if store.head.Commitment != firstCommit {
					t.Fatal("native reorg lost legacy seed")
				}
				if _, err = store.readBatch(secondCommit); err != nil {
					t.Fatal("reorg removed immutable disconnected audit batch", err)
				}
			}
			for _, store := range stores[1:] {
				if !reflect.DeepEqual(files(stores[0].dir), files(store.dir)) {
					t.Fatal("candidate native bytes diverged after reorg")
				}
			}
		})
	}
}

func TestNativeInventoryBitcoinGroupedProposalRejectsInvalidShape(t *testing.T) {
	block := inscriptionTestBlock(inscriptionTestTx(inscriptionTestScript([]byte{1}, []byte("text/plain"), nil, []byte("body"))))
	p := nativeInventoryBitcoinTestProgram(t)
	var row recipeOrderedValue
	var event map[string]recipeOrderedValue
	var key string
	err := p.evaluateOrderedSparseTypedEventsInto(context.Background(), func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeFlowControlledEvents(block, func(current map[string]recipeOrderedValue) error { event = current; return sink(current) })
	}, func(table, k string, value recipeOrderedValue) error {
		if table == "reveals" {
			var err error
			row, err = recipeTablesCloneValue(value)
			key = k
			return err
		}
		return nil
	})
	if err != nil || row.Kind != "object" {
		t.Fatal(err)
	}
	mutations := map[string]func(map[string]recipeOrderedValue){
		"old-object-shape": func(v map[string]recipeOrderedValue) {
			v["fields"] = recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{}}
		},
		"duplicate-key": func(v map[string]recipeOrderedValue) {
			groups := v["fields"]
			groups.List = append(groups.List, groups.List[0])
			v["fields"] = groups
		},
		"noncanonical-key": func(v map[string]recipeOrderedValue) {
			groups := v["fields"]
			groups.List[0].Object["key"] = rovText("0A")
			v["fields"] = groups
		},
		"empty-values": func(v map[string]recipeOrderedValue) {
			groups := v["fields"]
			groups.List[0].Object["value"] = recipeOrderedValue{Kind: "list", List: []recipeOrderedValue{}}
			v["fields"] = groups
		},
		"wrong-value-type": func(v map[string]recipeOrderedValue) {
			groups := v["fields"]
			groups.List[0].Object["value"] = recipeOrderedValue{Kind: "list", List: []recipeOrderedValue{rovText("text/plain")}}
			v["fields"] = groups
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			copy, err := recipeTablesCloneValue(row)
			if err != nil {
				t.Fatal(err)
			}
			mutate(copy.Object)
			collector := nativeInventoryBitcoinCollector{block: block, event: event}
			if err = collector.emit("reveals", key, copy); err == nil || len(collector.result.Occurrences) != 0 {
				t.Fatal("invalid typed group acquired native record", err)
			}
		})
	}
}

// The maximal-domain vectors are intentionally opt-in so an ordinary unit-test
// run does not silently allocate two full 100k-occurrence inventories or scan
// four million instructions. Native activation requires their recorded pass.
func TestNativeInventoryBitcoinAdmissionDomainBoundaries(t *testing.T) {
	if os.Getenv("GATEWAY_RECIPE_NATIVE_BOUNDARIES") != "1" {
		t.Skip("set GATEWAY_RECIPE_NATIVE_BOUNDARIES=1 for isolated maximal native-admission review")
	}
	cases := []struct {
		name            string
		script          func() []byte
		wantOccurrences int
		wantError       string
	}{
		{"maximum-witness-no-envelopes", func() []byte { return bytes.Repeat([]byte{0}, inscriptionMaxWitnessBytes-35) }, 0, ""},
		{"witness-over-budget", func() []byte { return bytes.Repeat([]byte{0}, inscriptionMaxWitnessBytes-34) }, 0, "inventory_witness_bytes_limit"},
		{"maximum-payload", func() []byte {
			s := append([]byte{0, 99, 3, 'o', 'r', 'd'}, bytes.Repeat([]byte{0}, inscriptionMaxPayloadItems)...)
			return append(s, 104)
		}, 1, ""},
		{"maximum-distinct-fields", func() []byte {
			s := []byte{0, 99, 3, 'o', 'r', 'd'}
			for i := 0; i < inscriptionMaxPayloadItems/2; i++ {
				s = append(s, 3, byte(i), byte(i>>8), byte(i>>16), 1, 1)
			}
			return append(s, 104)
		}, 1, ""},
		{"payload-over-budget", func() []byte {
			s := append([]byte{0, 99, 3, 'o', 'r', 'd'}, bytes.Repeat([]byte{0}, inscriptionMaxPayloadItems+1)...)
			return append(s, 104)
		}, 0, "inventory_payload_items_limit"},
		{"maximum-occurrences", func() []byte { return bytes.Repeat([]byte{0, 99, 3, 'o', 'r', 'd', 104}, inscriptionMaxOccurrences) }, inscriptionMaxOccurrences, ""},
		{"occurrences-over-budget", func() []byte { return bytes.Repeat([]byte{0, 99, 3, 'o', 'r', 'd', 104}, inscriptionMaxOccurrences+1) }, 0, "inventory_occurrence_limit"},
		{"maximum-diagnostics", func() []byte {
			// A non-push opcode ends each envelope without consuming the
			// payload/occurrence budgets. This stresses the corrected ordinal
			// field at the full admitted witness extent, not just valid rows.
			s := bytes.Repeat([]byte{0, 99, 3, 'o', 'r', 'd', 0xac}, (inscriptionMaxWitnessBytes-35)/7)
			return append(s, bytes.Repeat([]byte{0x61}, inscriptionMaxWitnessBytes-35-len(s))...)
		}, 0, ""},
		{"combined-maxima", func() []byte {
			s := make([]byte, 0, inscriptionMaxWitnessBytes-35)
			for i := 0; i < inscriptionMaxOccurrences; i++ {
				s = append(s, 0, 99, 3, 'o', 'r', 'd', 1, 1, 1, 1)
				if i >= 75000 {
					s = append(s, 1, 2, 1, 1)
				}
				s = append(s, 104)
			}
			return append(s, bytes.Repeat([]byte{0x61}, inscriptionMaxWitnessBytes-35-len(s))...)
		}, inscriptionMaxOccurrences, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			block := inscriptionTestBlock(inscriptionTestTx(c.script()))
			started := time.Now()
			want, legacyErr := extractInscriptionOccurrences(block)
			legacyTime := time.Since(started)
			started = time.Now()
			got, err := nativeInventoryBitcoinCollect(context.Background(), block, func(sink func(map[string]recipeOrderedValue) error) error {
				return recipeFlowControlledEvents(block, sink)
			})
			elapsed := time.Since(started)
			if c.wantError != "" {
				if legacyErr == nil || err == nil || !strings.Contains(err.Error(), c.wantError) || got.inventoryReceipt != nil || len(got.Occurrences) != 0 {
					t.Fatalf("legacy=%v candidate=%v rows=%d", legacyErr, err, len(got.Occurrences))
				}
			} else {
				if legacyErr != nil || err != nil || len(want.Occurrences) != c.wantOccurrences || len(got.Occurrences) != c.wantOccurrences {
					t.Fatalf("legacy=%v candidate=%v counts=%d/%d", legacyErr, err, len(want.Occurrences), len(got.Occurrences))
				}
				if inscriptionInventoryDigest(got) != want.inventoryReceipt.Digest {
					t.Fatal("maximal-domain complete inventory digest differs")
				}
				if c.name == "maximum-diagnostics" && len(got.Diagnostics) != (inscriptionMaxWitnessBytes-35)/7 {
					t.Fatal("maximal diagnostic extent was not exercised", len(got.Diagnostics))
				}
			}
			t.Logf("legacy %s; candidate %s; occurrences %d; diagnostics %d; digest %s; candidate error %v", legacyTime, elapsed, len(got.Occurrences), len(got.Diagnostics), inscriptionInventoryDigest(got), err)
		})
	}
}
