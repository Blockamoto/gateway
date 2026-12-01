package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The diagnostic-ordinal correction changes the complete inventory contract,
// hence its parent policy and current V4 generation. Preview receipts must not
// be silently relabelled even though the native physical row codec is unchanged.
func TestBitmapParcelV4InventoryRepinRejectsPreviewBindings(t *testing.T) {
	oldSemantic := map[string]string{
		"retained-raw": "4e1fdb71f4d36f55d2d321ea0ab0e02319f1126f95828ec91d2566d2042621e0",
		"tx-locators":  "840a5dc38fce25b36ef290a845a641d00cb32766059a9aadb2229cc3e2fb8551",
		"txio-links":   "65849a8a748357da21a22fef8a8b45102a49e720b9dc4b33c3feef137699e2c6",
	}
	bindings := recipeInscriptionParentLookupBindings080()
	if len(bindings) != len(oldSemantic) {
		t.Fatal("current parent bindings unavailable")
	}
	for _, binding := range bindings {
		if recipeInscriptionParentLookupVersion(&binding) != 4 || binding.SemanticHash == oldSemantic[binding.Provider] {
			t.Fatal("current parent binding did not change", binding.Provider)
		}
		binding.SemanticHash = oldSemantic[binding.Provider]
		if recipeInscriptionParentLookupVersion(&binding) != 0 {
			t.Fatal("old preview binding became current or legacy authority", binding.Provider)
		}
	}
	for _, binding := range recipeInscriptionParentLookupBindings() {
		if recipeInscriptionParentLookupVersion(&binding) != 3 {
			t.Fatal("frozen V3 parent binding changed")
		}
	}

	ctx, root := context.Background(), t.TempDir()
	instance, ok := bitmapCanonicalInstance(bitmapReplayParcelID)
	if !ok {
		t.Fatal("current Parcel generation unavailable")
	}
	h := bitmapDevelopmentHead{
		Schema: 1, Index: instance.ID, Profile: instance.Profile, ProfileHash: instance.ProfileHash,
		Height: instance.StartHeight, SegmentStart: instance.StartHeight, BlockHash: strings.Repeat("a", 64),
		DistrictInstance: instance.DistrictInstance,
	}
	h.LastBlock = bitmapDevelopmentBlock{Height: h.Height, BlockHash: h.BlockHash, BlockEvaluated: true, CompleteScope: true, WinnerBlocators: []string{}, OrderedWinnerIDs: []string{}}
	write := func(head bitmapDevelopmentHead) string {
		head.Commitment = bitmapDevelopmentDigest(head)
		path := filepath.Join(bitmapDevelopmentDir(root, head.Index), "commits", head.Commitment[:2], head.Commitment+".json")
		if err := atomicWriteJSON(path, head); err != nil {
			t.Fatal(err)
		}
		return head.Commitment
	}
	if _, err := readBitmapDevelopmentCommit(ctx, root, h.Index, write(h)); err != nil {
		t.Fatal("current profile fixture must authenticate before testing old identity", err)
	}
	h.Profile.ParentPolicy = "tag3-selected-district-ordinary-satpoint-v4:12a6f9b278ba5d445d674629d7b90e14c3c681f569ae4381e9b46461ce5bf0a2"
	h.ProfileHash = bitmapProfileHash(h.Profile)
	if h.ProfileHash != "1d00c992d58b15a9c5798088713283d9a1b89917011ff2939fa745d75b97bceb" || h.ProfileHash == instance.ProfileHash {
		t.Fatal("fixture does not reproduce the old R10/R11 current V4 profile", h.ProfileHash)
	}
	commit := write(h)
	path := filepath.Join(bitmapDevelopmentDir(root, h.Index), "commits", commit[:2], commit+".json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readBitmapDevelopmentCommit(ctx, root, h.Index, commit); err == nil || !strings.Contains(err.Error(), "profile mismatch") {
		t.Fatal("self-consistent old preview checkpoint accepted under current identity", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("rejected preview checkpoint was rewritten", err)
	}
}
