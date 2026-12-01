package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNativeDistrictBitcoinBinding(t *testing.T) {
	if err := nativeDistrictBitcoinCheckEquivalence(); err != nil {
		t.Fatal(err)
	}
	legacyRevision, legacySemantic, err := recipeNativeBitmapDistrictRevision()
	if err != nil {
		t.Fatal(err)
	}
	definition, ok := bitmapFixedIndexDefinition(bitmapStandardDistrictID)
	if !ok || definition.RuleHash != bitmapProfileHash(bitmapStandardProfile("district")) || definition.ExecutableRecipeHash != nativeDistrictBitcoinProgram.semanticHash() || definition.ExecutableEquivalence == nil || definition.ExecutableEquivalence.Status != "active-reviewed" || definition.ExecutableEquivalence.CheckpointRevision != legacyRevision || definition.ExecutableEquivalence.CheckpointSemanticHash != legacySemantic {
		t.Fatal("native execution and frozen checkpoint view were conflated", definition)
	}
	if nativeDistrictBitcoinProgram.semanticHash() == legacySemantic {
		t.Fatal("new source acquired the legacy executable identity")
	}
	raw, err := json.Marshal(definition)
	if err != nil {
		t.Fatal(err)
	}
	var roundtrip indexDefinition
	if err = json.Unmarshal(raw, &roundtrip); err != nil || roundtrip.RuleHash != definition.RuleHash || roundtrip.ProfileHash != definition.ProfileHash || roundtrip.ExecutableEquivalence == nil || roundtrip.ExecutableEquivalence.CheckpointRevision != legacyRevision || len(roundtrip.ExecutableRecipeVariants) != 2 || !strings.Contains(roundtrip.ExecutableRecipeVariants[0].Name, "Current producer") || !strings.Contains(roundtrip.ExecutableRecipeVariants[1].Name, "Frozen") {
		t.Fatal("catalogue serialization changed native/query authority", roundtrip, err)
	}
	withoutExecution := definition
	withoutExecution.ExecutableRecipe, withoutExecution.ExecutableRecipeHash, withoutExecution.ExecutableRecipeVariants, withoutExecution.ExecutableEquivalence = nil, "", nil, nil
	if legacyIndexDefinition(definition).RuleHash != legacyIndexDefinition(withoutExecution).RuleHash {
		t.Fatal("execution display metadata changed frozen legacy identity serialization")
	}
	dep := recipeDependency{Scope: "builtin", Instance: bitmapStandardDistrictID, Revision: legacyRevision, SemanticHash: legacySemantic}
	if _, err := recipeResolveBuiltinDefinition(dep); err != nil {
		t.Fatal("frozen dependency definition lost authority", err)
	}
	dep.SemanticHash = nativeDistrictBitcoinProgram.semanticHash()
	if _, err := recipeResolveBuiltinDefinition(dep); err == nil {
		t.Fatal("new execution hash silently replaced the frozen dependency pin")
	}
}

func assertNativeDistrictPhysicalEqual(t *testing.T, left, right *bitmapRunConsumer) {
	t.Helper()
	files := func(root string) map[string]string {
		out := map[string]string{}
		for path, digest := range recipeDependencyFiles(t, root) {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				t.Fatal(err)
			}
			out[rel] = digest
		}
		return out
	}
	if !reflect.DeepEqual(files(left.dir), files(right.dir)) {
		a, _ := json.Marshal(left.head)
		b, _ := json.Marshal(right.head)
		t.Fatalf("native District head/page/commit bytes differ\nactual %s\nlegacy %s", a, b)
	}
}

func TestNativeDistrictBitcoinPublicCohortAndLegacyQueries(t *testing.T) {
	ctx := context.Background()
	a := runTestApp(t)
	block, _ := recipeDependencyReferenceBlock(t)
	raw, _, err := exactVerifiedBlockPayload(block)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteAt(raw[:80], block.Height*80)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	// Sparse local selected-header fixture, not a consensus-validated chain.
	a.setStatus(func(s *appStatus) {
		s.HeaderCount = block.Height + 1
		s.HeaderHeight = block.Height
		s.TipHash = block.Hash
	})
	block.Verification.HeaderChainMatch = true
	block.inscriptionExtraction = nil
	a.indexRunSourceBlock = func(_ context.Context, target blockTarget, _ string) (blockView, error) {
		if target.Height != block.Height || target.HashDisplay != block.Hash {
			t.Error("unexpected native District source target", target)
		}
		return block, nil
	}
	height := block.Height
	req := indexRunRequest{In: &height, Out: &height, Consumers: []indexRunSelection{{Index: bitmapStandardDistrictID, Armed: true}, {Index: "inscriptions", Armed: true, indexRunOptions: indexRunOptions{Mode: "lean", ConventionalIDs: boolPointer(false)}}}}
	for pass := 0; pass < 2; pass++ {
		plan, err := a.planIndexRun(ctx, req)
		if err != nil || !plan.Ready {
			t.Fatal(plan, err)
		}
		if _, err = a.startIndexRun(ctx, req, plan.PlanID); err != nil {
			t.Fatal(err)
		}
		done := waitRecipeSparseLargeRun(t, a)
		want := int64(1 - pass)
		if done.Run.State != "complete" || done.Run.Counts.SourceReads != want || done.Run.Counts.OrderedSourceVerifications != want || done.Run.Counts.InscriptionExtractions != 0 {
			t.Fatal("native source execution/reuse changed", done.Run)
		}
	}
	legacy := bitmapTestConsumer(t, a.dataDir, bitmapStandardDistrictID)
	if legacy.head == nil || legacy.head.CandidateCount != 1 || legacy.head.WinnerCount != 1 {
		t.Fatal("legacy reader lost native District output", legacy.head)
	}
	for _, id := range []string{"utxo-state", "sat-state", inscriptionLocatorIndex} {
		if _, err := os.Stat(filepath.Join(a.dataDir, "indexes", id)); !os.IsNotExist(err) {
			t.Fatal("native District started unrelated writer", id, err)
		}
	}
}

func TestNativeDistrictBitcoinRealPhysicalParityAndSourceOwnership(t *testing.T) {
	ctx := context.Background()
	block, _ := recipeDependencyReferenceBlock(t)
	block.Verification.HeaderChainMatch = true
	actual, err := openBitmapRunConsumer(ctx, &app{dataDir: t.TempDir()}, bitmapStandardDistrictID)
	if err != nil {
		t.Fatal(err)
	}
	left := actual.(*bitmapRunConsumer)
	if !left.districtBitcoin {
		t.Fatal("reviewed ordinary producer not active")
	}
	right := bitmapTestConsumer(t, t.TempDir(), bitmapStandardDistrictID)
	if err = right.applyBitmapOracle(ctx, block, nil); err != nil {
		t.Fatal(err)
	}
	// The raw source must replace caller-modified decoded data and ignore a
	// counterfeit legacy inventory. It does not inherit either source authority.
	changed := block
	changed.Transactions = append([]transactionView(nil), block.Transactions...)
	changed.Transactions[1].TxID = strings.Repeat("f", 64)
	changed.inscriptionExtraction = &inscriptionBlockResult{}
	if err = left.Apply(ctx, changed, &inscriptionBlockResult{}); err != nil {
		t.Fatal(err)
	}
	if left.head.CandidateCount == 0 || left.head.WinnerCount == 0 {
		t.Fatal("positive real District fixture required", left.head)
	}
	assertNativeDistrictPhysicalEqual(t, left, right)
	before := recipeDependencyFiles(t, left.dir)
	reopened := bitmapTestConsumer(t, left.root, bitmapStandardDistrictID)
	if reopened.head.Commitment != left.head.Commitment {
		t.Fatal("legacy reader rejected Bitcoin-produced native head")
	}
	revision, semantic, err := recipeNativeBitmapDistrictRevision()
	if err != nil {
		t.Fatal(err)
	}
	reader, err := (&app{dataDir: left.root}).openRecipeTableDependency(ctx, recipeDependency{Name: "districts", Scope: "builtin", Instance: bitmapStandardDistrictID, Revision: revision, SemanticHash: semantic, Export: "winners", Coverage: "snapshot", Type: "typed"}, block.Height, block.Hash)
	if err != nil {
		t.Fatal("legacy exact checkpoint dependency rejected equivalent output", err)
	}
	if value, err := reader.read(ctx, "0"); err != nil || value.Kind != "object" || value.Object["district"].Uint != 0 {
		t.Fatal("legacy District point query changed", value, err)
	}
	if !reflect.DeepEqual(before, recipeDependencyFiles(t, left.dir)) {
		t.Fatal("legacy reads rewrote Bitcoin-produced evidence")
	}
}

// Controlled event streams isolate parser/policy/state equivalence. They never
// enter the public raw-block source or claim independently authenticated blocks.
func applyNativeDistrictControlledEvents(t *testing.T, s *bitmapRunConsumer, ctx context.Context, block blockView) error {
	t.Helper()
	h := bitmapDevelopmentHead{Schema: 1, Index: s.id, Profile: s.instance.Profile, ProfileHash: s.instance.ProfileHash, Height: block.Height, BlockHash: block.Hash, SegmentStart: s.instance.StartHeight, PreviousBlockHash: block.PreviousBlockHash, DistrictInstance: s.instance.DistrictInstance}
	if s.head != nil {
		h = *s.head
		h.Height, h.BlockHash, h.Previous, h.PreviousBlockHash = block.Height, block.Hash, s.head.Commitment, block.PreviousBlockHash
	}
	row := bitmapDevelopmentBlock{Height: block.Height, BlockHash: block.Hash, BlockEvaluated: true, OrderedWinnerIDs: []string{}, WinnerBlocators: []string{}, CompleteScope: true, PreviousCommitment: h.Previous}
	tree := func(root string) *ordinalTree {
		return newOrdinalTree(filepath.Join(s.dir, "pages"), root).withContext(ctx)
	}
	return s.applyDistrictBitcoinEvents(ctx, block, h, row, tree(h.WinnerRoot), tree(h.CandidateRoot), tree(h.TargetRoot), tree(h.BlockRoot), func(sink func(map[string]recipeOrderedValue) error) error {
		for ti, tx := range block.Transactions {
			base := map[string]recipeOrderedValue{"kind": rovText("tx_begin"), "block": rovText(block.Hash), "height": rovUint(uint64(block.Height)), "txid": rovText(tx.TxID), "wtxid": rovText(tx.WTxID), "tx_index": rovUint(uint64(ti)), "coinbase": rovBool(tx.Coinbase)}
			if err := sink(base); err != nil {
				return err
			}
			for vin, in := range tx.Inputs {
				event := map[string]recipeOrderedValue{}
				for name, value := range base {
					event[name] = value
				}
				event["kind"], event["input_index"] = rovText("input"), rovUint(uint64(vin))
				items := []recipeOrderedValue{}
				for _, encoded := range in.Witness {
					item, err := hex.DecodeString(encoded)
					if err != nil {
						return err
					}
					items = append(items, rovBytes(item))
				}
				event["witness"] = recipeOrderedValue{Kind: "list", List: items}
				if err := sink(event); err != nil {
					return err
				}
			}
		}
		return ctx.Err()
	})
}

func TestNativeDistrictBitcoinPolicyPhysicalParityAndLegacyContinuation(t *testing.T) {
	ctx := context.Background()
	left := bitmapTestConsumer(t, t.TempDir(), bitmapStandardDistrictID)
	right := bitmapTestConsumer(t, t.TempDir(), bitmapStandardDistrictID)
	first := bitmapDevelopmentFixtureBlock(bitmapDevelopmentStart, "", "0.bitmap", "0.bitmap", "01.bitmap", "792436.bitmap", "0.BITMAP", "0.bitmap\n", " 0.bitmap", "0.bitmap.bitmap", "0.0.bitmap", "18446744073709551615.bitmap", "18446744073709551616.bitmap", ".bitmap", strings.Repeat("1", 129)+".bitmap", "\xff.bitmap", "unrelated")
	first.Transactions[1].Inputs[0].Witness = ordWitness050(inscriptionTestScript([]byte{1}, []byte("TEXT/PLAIN; charset=utf-16; x=y"), []byte{11}, []byte{1}, nil, []byte("0.bitmap")))
	first.Transactions[2].Inputs[0].Witness = ordWitness050(inscriptionTestScript([]byte{1}, []byte("image/png"), nil, []byte("0.bitmap")))
	// The first checkpoint is deliberately written by the frozen implementation.
	for _, s := range []*bitmapRunConsumer{left, right} {
		if err := s.applyBitmapOracle(ctx, first, nil); err != nil {
			t.Fatal(err)
		}
	}
	prior := recipeDependencyFiles(t, left.dir)
	next := bitmapDevelopmentFixtureBlock(first.Height+1, first.Hash, "0.bitmap", "1.bitmap", "1.bitmap", "792436.bitmap", "1..bitmap", "not-a-claim")
	if err := applyNativeDistrictControlledEvents(t, left, ctx, next); err != nil {
		t.Fatal(err)
	}
	if err := right.applyBitmapOracle(ctx, next, nil); err != nil {
		t.Fatal(err)
	}
	assertNativeDistrictPhysicalEqual(t, left, right)
	for path, before := range prior {
		if filepath.Base(path) == "head.json" {
			continue
		}
		if after := recipeDependencyFiles(t, left.dir)[path]; !reflect.DeepEqual(before, after) {
			t.Fatal("continuation rewrote retained legacy bytes", path)
		}
	}
	// Also compare every adversarial claim through the new parser path from an
	// empty generation, not only through the legacy seed above.
	newFirst := bitmapTestConsumer(t, t.TempDir(), bitmapStandardDistrictID)
	oldFirst := bitmapTestConsumer(t, t.TempDir(), bitmapStandardDistrictID)
	if err := applyNativeDistrictControlledEvents(t, newFirst, ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := oldFirst.applyBitmapOracle(ctx, first, nil); err != nil {
		t.Fatal(err)
	}
	assertNativeDistrictPhysicalEqual(t, newFirst, oldFirst)
	for _, s := range []*bitmapRunConsumer{left, right} {
		if err := s.Reconcile(ctx, func(height int64) (string, error) {
			if height == first.Height {
				return first.Hash, nil
			}
			return testID(790901), nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	assertNativeDistrictPhysicalEqual(t, left, right)
}

func TestNativeDistrictBitcoinRawBoundaryAndDeniedPublication(t *testing.T) {
	ctx := context.Background()
	value, err := openBitmapRunConsumer(ctx, &app{dataDir: t.TempDir()}, bitmapStandardDistrictID)
	if err != nil {
		t.Fatal(err)
	}
	s := value.(*bitmapRunConsumer)
	if !s.districtBitcoin {
		t.Fatal("reviewed ordinary producer not active")
	}
	fake := bitmapDevelopmentFixtureBlock(bitmapDevelopmentStart, "", "0.bitmap")
	if err := s.Apply(ctx, fake, nil); err == nil {
		t.Fatal("synthetic decoded fields acquired raw-source authority")
	}
	if s.head != nil {
		t.Fatal("failed source published a native head")
	}
	block, _ := recipeDependencyReferenceBlock(t)
	block.Verification.HeaderChainMatch = true
	denied := errors.New("denied publication")
	guarded := context.WithValue(ctx, indexRunPublicationKey{}, func() error { return denied })
	if err := s.Apply(guarded, block, nil); !errors.Is(err, denied) {
		t.Fatal(err)
	}
	if s.head != nil {
		t.Fatal("denied publication advanced native state")
	}
	if _, err := os.Stat(filepath.Join(s.dir, "head.json")); !os.IsNotExist(err) {
		t.Fatal("denied head exists", err)
	}
}

func TestNativeDistrictBitcoinLegacySupportedInputs(t *testing.T) {
	parts := [][]byte{}
	for i := 1; i <= 65; i++ {
		parts = append(parts, []byte{byte(i)}, []byte{1})
	}
	heavy := append([]byte{0, 99, 3, 'o', 'r', 'd'}, bytes.Repeat([]byte{0}, 3000)...)
	heavy = append(heavy, 104)
	for name, script := range map[string][]byte{"payload-work": heavy, "field-capacity": inscriptionTestScript(parts...)} {
		t.Run(name, func(t *testing.T) {
			block := bitmapDevelopmentFixtureBlock(bitmapDevelopmentStart, "", "0.bitmap")
			block.Transactions[1].Inputs[0].Witness = ordWitness050(script)
			legacy := bitmapTestConsumer(t, t.TempDir(), bitmapStandardDistrictID)
			if err := legacy.Apply(context.Background(), block, nil); err != nil {
				t.Fatal("frozen producer rejects supported fixture", err)
			}
			candidate := bitmapTestConsumer(t, t.TempDir(), bitmapStandardDistrictID)
			if err := applyNativeDistrictControlledEvents(t, candidate, context.Background(), block); err != nil {
				t.Fatal("v2 producer rejected legacy-supported input", err)
			}
			assertNativeDistrictPhysicalEqual(t, candidate, legacy)
		})
	}
}

func TestNativeDistrictBitcoinIncidentalAcquisitionUsesActiveContract(t *testing.T) {
	a := runTestApp(t)
	if _, err := a.prepareIndexRun(indexRunRequest{Consumers: []indexRunSelection{{Index: bitmapStandardDistrictID, Armed: true}}}); err != nil {
		t.Fatal(err)
	}
	block, _ := recipeDependencyReferenceBlock(t)
	block.inscriptionExtraction = nil
	prepareResolvedBlockExtraction(context.Background(), a.dataDir, &block)
	if resolvedNeedsInventory(bitmapStandardDistrictID) || block.inscriptionExtraction != nil {
		t.Fatal("incidental District acquisition invoked a host inventory parser")
	}
}
