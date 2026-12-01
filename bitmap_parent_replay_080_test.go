package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func parcelReplayV4MainnetFixture(t *testing.T) (*app, map[int64]blockView, []blockView, map[string][]byte, inscriptionParentReplayReference, inscriptionParentReplayReference, func(int64) (string, error)) {
	t.Helper()
	dir := filepath.Join("docs", "bitmap-evidence", "parcel-0-0")
	encoded, err := os.ReadFile(filepath.Join(dir, "source-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest parcelMainnetEvidence
	if json.Unmarshal(encoded, &manifest) != nil || manifest.ParentID != parcelMainnetParent || manifest.ChildID != parcelMainnetChild {
		t.Fatal("v4 fixture identity")
	}
	blocks, raw := map[int64]blockView{}, map[string][]byte{}
	for _, ref := range manifest.Sources {
		body, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(ref.File)))
		if err != nil || len(body) != ref.Bytes || recipeStoreHash(body) != ref.SHA256 {
			t.Fatal("v4 fixture raw extent", ref.Height, err)
		}
		block, err := parseBlockDetailed(ref.Height, ref.BlockHash, body[:80], body, "v4 bounded mainnet evidence", false)
		if err != nil || !integrityVerified(block) {
			t.Fatal("v4 raw integrity", ref.Height, err)
		}
		blocks[ref.Height], raw[ref.SHA256] = block, body
	}
	a := runTestApp(t)
	parcelMainnetHeaders(t, a, blocks)
	list := make([]blockView, 0, len(blocks))
	for _, block := range blocks {
		list = append(list, block)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Height < list[j].Height })
	parent := inscriptionParentReplayReference{ID: parcelMainnetParent, Ref: parcelMainnetParentRef, Height: 792435, BlockHash: blocks[792435].Hash, TxIndex: 953, Index: 0}
	child := inscriptionParentReplayReference{ID: parcelMainnetChild, Ref: parcelMainnetChildRef, Height: 843701, BlockHash: blocks[843701].Hash, TxIndex: 1362, Index: 0}
	hashAt := func(height int64) (string, error) {
		header, err := a.readSelectedHeader(height)
		if err != nil {
			return "", err
		}
		digest := hash256(header)
		return reverseHex(digest[:]), nil
	}
	return a, blocks, list, raw, parent, child, hashAt
}

func TestParcelReplayV4MainnetProducerAndOwnedReopen(t *testing.T) {
	ctx := context.Background()
	a, blocks, list, raw, parent, child, hashAt := parcelReplayV4MainnetFixture(t)
	backend := &parcelReplayBackend079{blocks: blocks, through: child.Height, ctx: ctx, hashAt: hashAt}
	pipelineStarted := time.Now()
	result, err := runOrdParentPipeline080(ctx, backend, hashAt, blocks[parent.Height], blocks[child.Height], parent, child, "retained-raw")
	if err != nil || result.State != "verified" {
		t.Fatal("ordinary v4 producer", result, err)
	}
	t.Logf("v4_single_pipeline_elapsed=%s", time.Since(pipelineStarted))
	// A frozen v3 receipt remains independently readable and byte-identical
	// after v4 publication. New raw extents do not point into its namespace.
	oldHash, err := storeParcelReplay079(ctx, a.dataDir, parent.ID, child.ID, parent.Ref, child.Ref, "verified", list, hashAt)
	if err != nil {
		t.Fatal("frozen v3 fixture", err)
	}
	oldBytes, err := os.ReadFile(parcelReplayReceiptPath079(a.dataDir, oldHash))
	if err != nil {
		t.Fatal(err)
	}
	hash, err := storeParcelReplay080(ctx, a.dataDir, parent, child, "retained-raw", result, list, hashAt, nil, nil)
	if err != nil {
		t.Fatal("v4 publish", err)
	}
	var receipt parcelReplayReceipt080
	if err = readBitmapJSON(ctx, parcelReplayReceiptPath080(a.dataDir, hash), &receipt); err != nil || receipt.Schema != 4 || receipt.State != result.State || receipt.Negative != nil || indexDigest(receipt.Binding) != indexDigest(result.Binding) {
		t.Fatal("v4 saved policy contract", receipt, err)
	}
	parcelReplayVerifiedCache080.Lock()
	parcelReplayVerifiedCache080.entries = map[string]uint64{}
	parcelReplayVerifiedCache080.hits = 0
	parcelReplayVerifiedCache080.Unlock()
	coldStarted := time.Now()
	if err = loadParcelReplay080(ctx, a.dataDir, hash, parent.ID, child.ID, parent.Ref, child.Ref, "verified", hashAt); err != nil {
		t.Fatal("v4 owned reopen", err)
	}
	coldElapsed := time.Since(coldStarted)
	warmStarted := time.Now()
	if err = loadParcelReplay080(ctx, a.dataDir, hash, parent.ID, child.ID, parent.Ref, child.Ref, "verified", hashAt); err != nil {
		t.Fatal("v4 exact-evidence warm reopen", err)
	}
	warmElapsed := time.Since(warmStarted)
	parcelReplayVerifiedCache080.Lock()
	cacheHits := parcelReplayVerifiedCache080.hits
	parcelReplayVerifiedCache080.Unlock()
	if cacheHits != 1 {
		t.Fatal("cold/warm receipt did not prove one independently verified hit", cacheHits)
	}
	t.Logf("v4_single_reopen_cold=%s warm=%s; both reread/hash all owned bytes and fence all policy/raw anchors", coldElapsed, warmElapsed)
	if err = loadParcelReplay079(ctx, a.dataDir, oldHash, parent.ID, child.ID, parent.Ref, child.Ref, "verified", hashAt); err != nil {
		t.Fatal("v3 reader changed", err)
	}
	after, err := os.ReadFile(parcelReplayReceiptPath079(a.dataDir, oldHash))
	if err != nil || !bytes.Equal(oldBytes, after) {
		t.Fatal("v3 bytes changed", err)
	}
	// Detached v4 needs only its own raw namespace and selected headers; it
	// does not consult the v3 receipt or source producer paths.
	foreign := t.TempDir()
	for _, ref := range receipt.Blocks {
		if err = atomicWriteBytes(parcelReplayBlockPath080(foreign, ref.SHA256), raw[ref.SHA256]); err != nil {
			t.Fatal(err)
		}
	}
	if err = writeBitmapChainJSON(ctx, parcelReplayReceiptPath080(foreign, hash), receipt); err != nil {
		t.Fatal(err)
	}
	if err = loadParcelReplay080(ctx, foreign, hash, parent.ID, child.ID, parent.Ref, child.Ref, "verified", hashAt); err != nil {
		t.Fatal("independent positive v4 reopen", err)
	}
	for _, ref := range receipt.Blocks {
		if _, err = os.Stat(parcelReplayBlockPath079(foreign, ref.SHA256)); !os.IsNotExist(err) {
			t.Fatal("v4 created a v3 raw dependency", err)
		}
	}
	t.Run("public_point_producer_and_owned_import", func(t *testing.T) {
		d := recipeTablesTestProgram(t, "ordinary-parent-v4-owned", child.Height, true).definition
		d.Source, d.ExecutionProfile = recipeBitcoinEventsSource, recipeOrderedStreamingProfile
		d.Lookups = recipeInscriptionParentLookupBindings080()[:1]
		key := child.Ref + ";" + parent.Ref
		program := recipeOrderedProgram{Steps: []recipeOrderedInstruction{{Op: "for_events", Body: []recipeOrderedInstruction{
			{Op: "read", Name: "relationship", Table: d.Lookups[0].Name, Key: roLit(rovText(key))},
			{Op: "put", Table: "counts", Key: roLit(rovText("relationship")), Expr: roVar("relationship")},
		}}}}
		d.Ordered, _ = recipeOrderedProgramJSON(program)
		p, err := compileRecipe(d)
		if err != nil {
			t.Fatal(err)
		}
		reader := recipeChainImportReader(t, a, p, blocks[child.Height])
		reader.parentSources = map[string]inscriptionParentReplaySource{"retained-raw": {
			app: a, root: a.dataDir, hashAt: hashAt,
			blockAt: func(_ context.Context, height int64) (blockView, error) {
				block, have := blocks[height]
				if !have {
					return blockView{}, fmt.Errorf("bounded v4 fixture height unavailable")
				}
				return block, nil
			},
			spender: func(_ context.Context, point satlinePoint, _ int64, _ parcelScanObserver079) (spenderLookupView, error) {
				return backend.SpenderPoint(point)
			},
			transaction: func(_ context.Context, id string, before int64) (satlineTxEvidence, error) {
				return backend.Transaction(id, before)
			},
		}}
		g, err := openRecipeTablesGeneration(a.dataDir, p)
		if err != nil {
			t.Fatal(err)
		}
		if err = g.create(ctx); err != nil {
			t.Fatal(err)
		}
		edit := newRecipeTablesEdit(ctx, g.profileRoot, "", p.definition.Tables)
		defer edit.AbortOrdered()
		imports := newRecipeTablesImportState(ctx, g.profileRoot, "", edit, recipeChainImportSet(a, reader))
		defer imports.AbortOrdered()
		stateKey := recipeStateKey{Table: d.Lookups[0].Name, Key: key}
		value, err := imports.ReadOrdered(ctx, stateKey)
		if err != nil || value.Kind != "object" || value.Object["state"].Text != "verified" {
			t.Fatal("v4 point producer/import", value, err)
		}
		var proof bitmapParentProof
		if json.Unmarshal(value.Object["proof"].Bytes, &proof) != nil || proof.ReplayVersion != 4 || proof.EvaluationKind != "selected-chain-ordinary-parent-replay-v4" {
			t.Fatal("point returned frozen proof", proof)
		}
		importRoot, err := imports.facts.flush()
		if err != nil || importRoot == "" {
			t.Fatal("v4 import root", err)
		}
		// No injected acquisition route exists on reopen. The child owns the
		// evidence and replays against its installation/header authority.
		reopenedReader := recipeChainImportReader(t, a, p, blocks[child.Height])
		reopenedEdit := newRecipeTablesEdit(ctx, g.profileRoot, "", p.definition.Tables)
		defer reopenedEdit.AbortOrdered()
		reopened := newRecipeTablesImportState(ctx, g.profileRoot, importRoot, reopenedEdit, recipeChainImportSet(a, reopenedReader))
		defer reopened.AbortOrdered()
		got, err := reopened.ReadOrdered(ctx, stateKey)
		if err != nil || indexDigest(got) != indexDigest(value) {
			t.Fatal("v4 imported replay needs original producer", got, err)
		}
	})
	if err = loadParcelReplay080(ctx, foreign, hash, child.ID, parent.ID, parent.Ref, child.Ref, "verified", hashAt); err == nil {
		t.Fatal("unrelated candidate accepted v4 proof")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err = loadParcelReplay080(canceled, foreign, hash, parent.ID, child.ID, parent.Ref, child.Ref, "verified", hashAt); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled v4 replay", err)
	}
	replaced := func(height int64) (string, error) {
		if height == parent.Height {
			return strings.Repeat("f", 64), nil
		}
		return hashAt(height)
	}
	if err = loadParcelReplay080(ctx, foreign, hash, parent.ID, child.ID, parent.Ref, child.Ref, "verified", replaced); err == nil {
		t.Fatal("v4 reopened on a replaced parent")
	}
	parentReads := 0
	midHitFork := func(height int64) (string, error) {
		if height == parent.Height {
			parentReads++
			if parentReads > 1 {
				return strings.Repeat("f", 64), nil
			}
		}
		return hashAt(height)
	}
	if err = parcelReplayCached080(ctx, receipt, raw, midHitFork, nil, foreign, nil); err == nil || parentReads != 2 {
		t.Fatal("warm receipt skipped its second selected-anchor fence", err, parentReads)
	}
	for _, test := range []struct {
		name   string
		change func(*parcelReplayReceipt080)
	}{
		{"provider", func(r *parcelReplayReceipt080) { r.Provider, r.Binding.Provider = "unreviewed", "unreviewed" }},
		{"source", func(r *parcelReplayReceipt080) { r.Binding.SourceProfile = "unreviewed-source" }},
		{"template", func(r *parcelReplayReceipt080) {
			r.Binding.ControllerRequest.TemplateJSONSHA256 = strings.Repeat("a", 64)
		}},
		{"placement_edge", func(r *parcelReplayReceipt080) {
			r.Binding.Placement.Position++
			r.Binding.OriginRequest.Placement = r.Binding.Placement
		}},
		{"start_edge", func(r *parcelReplayReceipt080) {
			r.Binding.Origin.Point.Offset++
			r.Binding.ControllerRequest.Start = r.Binding.Origin.Point
		}},
		{"result", func(r *parcelReplayReceipt080) {
			r.Reason = "self-consistent forged result"
			r.Binding.Outcome.Reason = r.Reason
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			encoded, _ := json.Marshal(receipt)
			var forged parcelReplayReceipt080
			if json.Unmarshal(encoded, &forged) != nil {
				t.Fatal("receipt clone")
			}
			test.change(&forged)
			// Rehashing the altered transcript cannot authenticate a different
			// upstream computation or change which public policy is executed.
			if err := replayParcelParent080(ctx, forged, raw, hashAt, nil, foreign, nil); err == nil {
				t.Fatal("forged v4 transcript accepted")
			}
		})
	}
	lateRoot := t.TempDir()
	lateFork := func(height int64) (string, error) {
		if height == parent.Height {
			if _, err := os.Stat(parcelReplayBlockPath080(lateRoot, receipt.Blocks[0].SHA256)); err == nil {
				return strings.Repeat("f", 64), nil
			}
		}
		return hashAt(height)
	}
	if _, err = storeParcelReplay080(ctx, lateRoot, parent, child, "retained-raw", result, list, lateFork, nil, nil); err == nil {
		t.Fatal("late fork published v4 receipt")
	}
	if files, err := filepath.Glob(filepath.Join(lateRoot, "indexes", "bitmap-parent-replay-v4", "receipts", "*", "*.json")); err != nil || len(files) != 0 {
		t.Fatal("failed late fence exposed a receipt", files, err)
	}
	canceledRoot := t.TempDir()
	if _, err = storeParcelReplay080(canceled, canceledRoot, parent, child, "retained-raw", result, list, hashAt, nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled producer published", err)
	}
	if _, err = os.Stat(filepath.Join(canceledRoot, "indexes", "bitmap-parent-replay-v4")); !os.IsNotExist(err) {
		t.Fatal("canceled producer wrote evidence", err)
	}
	t.Run("candidate_version_and_reorg_context", func(t *testing.T) {
		parcelReplayV4CandidateContextChecks(t, a, blocks, parent, child, hash, oldHash, hashAt)
	})
	first := receipt.Blocks[0]
	corrupt := append([]byte(nil), raw[first.SHA256]...)
	corrupt[len(corrupt)-1] ^= 1
	if err = os.WriteFile(parcelReplayBlockPath080(foreign, first.SHA256), corrupt, 0600); err != nil {
		t.Fatal(err)
	}
	if err = loadParcelReplay080(ctx, foreign, hash, parent.ID, child.ID, parent.Ref, child.Ref, "verified", hashAt); err == nil {
		t.Fatal("corrupt v4 owned raw accepted")
	}
	t.Logf("v4 bounded positive: blocks=%d receipt=%s pipeline_binding=%s structural_policy=%s; authentic raw, selected-header mode reported above", len(receipt.Blocks), hash, indexDigest(receipt.Binding), receipt.Binding.PolicyFingerprint)
}

func TestParcelReplayV4NegativeLocalAuthorityAndFullAudit(t *testing.T) {
	ctx := context.Background()
	blocks := recipeCoordinatorSource(t)
	point := satlinePoint{Height: 0, BlockHash: blocks[0].Hash, TxID: blocks[0].Transactions[0].TxID, TxIndex: 0, Vout: 0}
	selected := func(height int64) (string, error) {
		block, have := blocks[height]
		if !have {
			return "", fmt.Errorf("fixture selected height unavailable")
		}
		return block.Hash, nil
	}
	root := t.TempDir()
	journal, err := newParcelReplayJournal079(ctx, root, point, 1, selected)
	if err != nil {
		t.Fatal(err)
	}
	for height := int64(0); height <= 1; height++ {
		if err = journal.Scanned(blocks[height]); err != nil {
			t.Fatal(err)
		}
	}
	digest, err := journal.Finalize(root)
	if err != nil {
		t.Fatal(err)
	}
	negative := &parcelReplayNegative079{Point: point, Through: 1, Attestation: digest}
	attestation, err := os.ReadFile(parcelScanAttestationPath079(root, digest))
	if err != nil {
		t.Fatal(err)
	}
	if err = parcelReplayWriteMetadata080(ctx, parcelReplayAttestationPath080(root, digest), attestation); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(parcelScanAttestationPath079(root, digest)); err != nil {
		t.Fatal(err)
	}
	if err = verifyParcelScanAttestation080(ctx, root, negative, attestation, selected); err != nil {
		t.Fatal("v4-owned local attestation depended on v3 blob", err)
	}
	newBackend := func(install string, scan []byte) *parcelReplayBackend080 {
		return &parcelReplayBackend080{parcelReplayBackend079: &parcelReplayBackend079{blocks: map[int64]blockView{0: blocks[0]}, through: 1, ctx: ctx, hashAt: selected}, root: install, ownedScan: scan, negativeV4: negative}
	}
	local := newBackend(root, attestation)
	if value, err := local.SpenderPoint(point); err != nil || value.ConfirmedState != "unspent_at_snapshot" || !local.negativeUsed {
		t.Fatal("local v4 negative", value, err)
	}
	unknown := newBackend(root, nil)
	unknown.negativeV4 = nil
	if value, err := unknown.SpenderPoint(point); err != nil || value.ConfirmedState != "unknown" {
		t.Fatal("sparse omission established a negative", value, err)
	}
	foreign := t.TempDir()
	if _, err = newBackend(foreign, attestation).SpenderPoint(point); err == nil {
		t.Fatal("foreign local attestation supplied authority")
	}
	if _, err = os.Stat(filepath.Join(foreign, "indexes", "bitmap-parent-replay-v3", "local-attestation.key")); !os.IsNotExist(err) {
		t.Fatal("v4 verifier created a local key", err)
	}
	if _, err = parcelScanKey079(foreign, true); err != nil {
		t.Fatal(err)
	}
	if _, err = newBackend(foreign, attestation).SpenderPoint(point); err == nil {
		t.Fatal("different installation MAC supplied authority")
	}
	audit := newBackend(foreign, nil)
	reads := 0
	audit.readRaw = func(ctx context.Context, height int64, hash string) (*blockView, error) {
		reads++
		block := blocks[height]
		return &block, ctx.Err()
	}
	if value, err := audit.SpenderPoint(point); err != nil || value.ConfirmedState != "unspent_at_snapshot" || !audit.negativeUsed || reads == 0 {
		t.Fatal("independent complete Raw audit", value, err, reads)
	}
	var changed parcelScanAttestation079
	if json.Unmarshal(attestation, &changed) != nil {
		t.Fatal("attestation fixture")
	}
	changed.HashListDigest = strings.Repeat("a", 64)
	forged := *negative
	forged.Attestation = indexDigest(changed)
	encoded, _ := json.Marshal(changed)
	if err = verifyParcelScanAttestation080(ctx, root, &forged, encoded, selected); err == nil {
		t.Fatal("rehashed forged attestation accepted")
	}
	replaced := func(height int64) (string, error) {
		if height == 1 {
			return strings.Repeat("f", 64), nil
		}
		return selected(height)
	}
	if err = verifyParcelScanAttestation080(ctx, root, negative, attestation, replaced); err == nil {
		t.Fatal("replaced no-spend endpoint accepted")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err = verifyParcelScanAttestation080(canceled, root, negative, attestation, selected); !errors.Is(err, context.Canceled) {
		t.Fatal("local verification ignored cancellation", err)
	}
}
