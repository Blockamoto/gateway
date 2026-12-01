package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBitmapParcelV4SeparateIdentityAndFrozenV3(t *testing.T) {
	ctx, root := context.Background(), t.TempDir()
	old, ok := bitmapCanonicalInstance(bitmapReplayParcelLegacyID)
	if old.ProfileHash != "b321d48429c33dc20cec4e495365c40d979edebd052314ae7a4fe6bee9444221" {
		t.Fatal("frozen V3 profile changed", old.ProfileHash)
	}
	if !ok || !old.Legacy || old.Classification != "legacy" || old.Profile.FingerprintSchema != bitmapStandardProfileSchema || old.Profile.ParentPolicy != "tag3-selected-district-replayed-satpoint-v3" || bitmapBuiltinExecutionAvailable(old.ID) || !bitmapParcelExecutionDeferred(old.ID) {
		t.Fatal("frozen V3 inspection identity changed", old)
	}
	current, ok := bitmapCanonicalInstance(bitmapReplayParcelID)
	policy, err := nativeOrdParentPipelinePolicyFingerprint080()
	if err != nil || !ok || current.Legacy || current.ID == old.ID || current.ProfileHash == old.ProfileHash || current.Profile.FingerprintSchema != bitmapReplayParcelProfileSchema || !strings.HasSuffix(current.Profile.ParentPolicy, ":"+policy) || !bitmapBuiltinExecutionAvailable(current.ID) || bitmapParcelExecutionDeferred(current.ID) {
		t.Fatal("current V4 policy is not separately bound", current, err)
	}
	changed := current.Profile
	changed.ParentPolicy += "-changed"
	if bitmapProfileHash(changed) == current.ProfileHash {
		t.Fatal("V4 fingerprint omitted the ordinary parent policy")
	}
	for _, provider := range []string{"retained-raw", "tx-locators", "txio-links"} {
		if _, err := builtinParcelRecipe(provider); err != nil {
			t.Fatal(err)
		}
	}
	// This pre-existing pin includes all three frozen JSON programs and the
	// original native profile hash; changing either side breaks compatibility.
	if err := recipeParcelCheckEquivalence(recipeParcelCompositionSemantic()); err != nil {
		t.Fatal("V3 profile/program bytes changed", err)
	}
	instances, err := bitmapProfileInstances(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, instance := range instances {
		counts[instance.ID]++
	}
	if counts[old.ID] != 1 || counts[current.ID] != 1 || bitmapDevelopmentDir(root, old.ID) == bitmapDevelopmentDir(root, current.ID) {
		t.Fatal("generation enumeration/storage alias", counts)
	}
	for _, instance := range []bitmapProfileInstance{old, current} {
		definition, ok := bitmapFixedIndexDefinition(instance.ID)
		if !ok || definition.ProfileHash != instance.ProfileHash || definition.Buildable == instance.Legacy {
			t.Fatal("catalogue generation routing", instance.ID, definition)
		}
	}
	t.Logf("V3 profile %s; V4 profile %s; policy %s", old.ProfileHash, current.ProfileHash, policy)
}

func TestBitmapParcelV4DoesNotAdoptOrRewriteV3Store(t *testing.T) {
	ctx, root := context.Background(), t.TempDir()
	block := bitmapDevelopmentFixtureBlock(bitmapDevelopmentStart, "", "0.bitmap", "0.0.bitmap")
	district := bitmapTestConsumer(t, root, bitmapStandardDistrictID)
	if err := district.Apply(ctx, block, nil); err != nil {
		t.Fatal(err)
	}
	old := bitmapTestConsumer(t, root, bitmapReplayParcelLegacyID)
	old.SetBlockSource(func(_ context.Context, height int64) (blockView, error) {
		return utxoFixtureBlock(height, "", utxoFixtureCoinbase(uint64(99000+height), subsidyAtHeight(height))), nil
	})
	if err := old.Apply(ctx, block, nil); err != nil {
		t.Fatal(err)
	}
	// This is a controlled storage-isolation fixture, not a validated mainnet
	// Parcel relationship. Populate a winner page explicitly so preservation
	// exercises real candidate/winner page contents rather than an empty head.
	pages := filepath.Join(old.dir, "pages")
	candidates := newOrdinalTree(pages, old.head.CandidateRoot).withContext(ctx)
	coordinate := fmt.Sprintf("2i0.%d", block.Height)
	candidateKey := bitmapCandidateKey(bitmapDevelopmentCandidate{RevealHeight: block.Height, TxIndex: 2})
	var candidate bitmapDevelopmentCandidate
	if found, err := candidates.get(candidateKey, &candidate); err != nil || !found || candidate.District == nil || candidate.Transaction == nil {
		t.Fatal("controlled V3 candidate missing", err)
	}
	candidate.Selection, candidate.Eligibility, candidate.Reason = "selected", "eligible", ""
	if err := candidates.put(candidateKey, candidate); err != nil {
		t.Fatal(err)
	}
	winners := newOrdinalTree(pages, old.head.WinnerRoot).withContext(ctx)
	target := bitmapTargetKey(*candidate.District, candidate.Transaction)
	if err := winners.put(target, candidate); err != nil {
		t.Fatal(err)
	}
	targets := newOrdinalTree(pages, old.head.TargetRoot).withContext(ctx)
	if err := targets.put(target+candidateKey, candidate); err != nil {
		t.Fatal(err)
	}
	controlled := *old.head
	var err error
	if controlled.CandidateRoot, err = candidates.flush(); err != nil {
		t.Fatal(err)
	}
	if controlled.WinnerRoot, err = winners.flush(); err != nil {
		t.Fatal(err)
	}
	if controlled.TargetRoot, err = targets.flush(); err != nil {
		t.Fatal(err)
	}
	controlled.WinnerCount = 1
	controlled.LastBlock.OrderedWinnerIDs = []string{candidate.ID}
	controlled.LastBlock.WinnerBlocators = []string{coordinate}
	blocks := newOrdinalTree(pages, controlled.BlockRoot).withContext(ctx)
	if err := blocks.put(fmt.Sprintf("%016x", block.Height), controlled.LastBlock); err != nil {
		t.Fatal(err)
	}
	if controlled.BlockRoot, err = blocks.flush(); err != nil {
		t.Fatal(err)
	}
	if err := old.publish(ctx, controlled); err != nil {
		t.Fatal(err)
	}
	assertLegacyReadable := func() {
		t.Helper()
		head, err := readBitmapDevelopmentHead(ctx, root, bitmapReplayParcelLegacyID)
		if err != nil || head == nil || head.Commitment != old.head.Commitment || head.CandidateCount == 0 || head.WinnerCount != 1 {
			t.Fatal("populated V3 checkpoint no longer readable", head, err)
		}
		for name, lookup := range map[string]struct{ root, key string }{
			"candidate": {head.CandidateRoot, candidateKey}, "winner": {head.WinnerRoot, target},
		} {
			var saved bitmapDevelopmentCandidate
			found, err := newOrdinalTree(pages, lookup.root).withContext(ctx).get(lookup.key, &saved)
			if err != nil || !found || !reflect.DeepEqual(saved, candidate) {
				t.Fatal("populated V3 page changed", name, saved, err)
			}
		}
	}
	assertLegacyReadable()
	before := recipeDependencyFiles(t, old.dir)
	if h, err := readBitmapDevelopmentHead(ctx, root, bitmapReplayParcelID); err != nil || h != nil {
		t.Fatal("V4 silently adopted V3", h, err)
	}
	if _, err := os.Stat(bitmapDevelopmentDir(root, bitmapReplayParcelID)); !os.IsNotExist(err) {
		t.Fatal("inspection materialized a V4 store", err)
	}
	if _, err := openBitmapRunConsumer(ctx, &app{dataDir: root}, bitmapReplayParcelLegacyID); err == nil {
		t.Fatal("legacy replay resumed")
	}
	copiedRoot := t.TempDir()
	copyDir := bitmapDevelopmentDir(copiedRoot, bitmapReplayParcelID)
	commit := old.head.Commitment
	// Copy the entire populated generation, including all immutable pages, so
	// refusal cannot be attributed merely to missing candidate/winner data.
	for path := range before {
		relative, err := filepath.Rel(old.dir, path)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := atomicWriteBytes(filepath.Join(copyDir, relative), data); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := readBitmapDevelopmentCommit(ctx, copiedRoot, bitmapReplayParcelID, commit); err == nil || !strings.Contains(err.Error(), "authentication/profile mismatch") {
		t.Fatal("copied populated V3 checkpoint did not fail V4 identity authentication", err)
	}
	assertLegacyReadable()
	if !reflect.DeepEqual(before, recipeDependencyFiles(t, old.dir)) {
		t.Fatal("inspection or refusal rewrote V3 files")
	}
}
