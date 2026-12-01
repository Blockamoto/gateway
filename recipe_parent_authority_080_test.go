package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// CONTROLLED AUTHORITY FIXTURE: these authentic endpoints have a real positive
// movement path elsewhere in the retained evidence. This unit fixture omits
// those movements and signs a deliberately test-authored local evaluator
// statement. It tests the installation-MAC trust boundary, not an authentic
// mainnet negative, a completed scan, or complete-prefix acceptance. The actual
// ordinary pipeline derives the rejected result; no intermediate result or
// verification-cache entry is injected.
func recipeParentControlledNegative080(t *testing.T) (*app, *recipeProgram, *recipeTablesGeneration, string, recipeStateKey, recipeOrderedValue, blockView, []byte) {
	t.Helper()
	ctx := context.Background()
	a, all, _, _, parent, child, hashAt := parcelReplayV4MainnetFixture(t)
	blocks := map[int64]blockView{parent.Height: all[parent.Height], child.Height: all[child.Height]}
	point := satlinePoint{TxID: parent.ID[:64], Height: parent.Height, BlockHash: parent.BlockHash, TxIndex: parent.TxIndex, Vout: 0, Offset: 0}
	key, err := parcelScanKey079(a.dataDir, true)
	if err != nil {
		t.Fatal(err)
	}
	attestation := parcelScanAttestation079{Schema: 1, Point: point, Through: child.Height, EndHash: child.BlockHash, HashListDigest: indexDigest("controlled test evaluator statement; not a mainnet scan"), BlockCount: child.Height - parent.Height + 1, Evaluation: "locally_evaluated_complete_no_spend_v1"}
	attestation.MAC = parcelScanMAC079(attestation, key)
	negative := &parcelReplayNegative079{Point: point, Through: child.Height, Attestation: indexDigest(attestation)}
	encodedAttestation, _ := json.Marshal(attestation)
	if err = atomicWriteBytes(parcelScanAttestationPath079(a.dataDir, negative.Attestation), encodedAttestation); err != nil {
		t.Fatal(err)
	}
	backend := &parcelReplayBackend080{parcelReplayBackend079: &parcelReplayBackend079{blocks: blocks, through: child.Height, ctx: ctx, hashAt: hashAt}, root: a.dataDir, ownedScan: encodedAttestation, negativeV4: negative}
	result, err := runOrdParentPipeline080(ctx, backend, hashAt, blocks[parent.Height], blocks[child.Height], parent, child, "retained-raw")
	if err != nil || result.State != "rejected" || result.Reason != "The parent output remained unspent through the reveal block." || !backend.negativeUsed {
		t.Fatal("controlled ordinary rejection", result.State, result.Reason, err)
	}
	hash, err := storeParcelReplay080(ctx, a.dataDir, parent, child, "retained-raw", result, []blockView{blocks[parent.Height], blocks[child.Height]}, hashAt, negative, nil)
	if err != nil {
		t.Fatal("controlled negative receipt", err)
	}
	var receipt parcelReplayReceipt080
	if err = readBitmapJSON(ctx, parcelReplayReceiptPath080(a.dataDir, hash), &receipt); err != nil {
		t.Fatal(err)
	}
	from, through := parent.Height, child.Height
	proof := bitmapParentProof{ReplayVersion: 4, ParentID: parent.ID, ChildID: child.ID, ParentBlocator: parent.Ref, ChildBlocator: child.Ref, ChildBlockHash: child.BlockHash, RelationState: result.State, EvaluationKind: "local-selected-raw-no-spend-attestation-v2", Verified: true, EvidenceHash: hash, ScanFrom: &from, ScanThrough: &through}
	proofBytes, _ := json.Marshal(proof)
	value := recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"child_ref": rovText(child.Ref), "parent_ref": rovText(parent.Ref), "state": rovText(result.State), "proof": rovBytes(proofBytes)}}
	d := recipeTablesTestProgram(t, "controlled-v4-negative-authority", child.Height, true).definition
	d.Source, d.ExecutionProfile = recipeBitcoinEventsSource, recipeOrderedStreamingProfile
	d.Lookups = recipeInscriptionParentLookupBindings080()[:1]
	stateKey := recipeStateKey{Table: d.Lookups[0].Name, Key: child.Ref + ";" + parent.Ref}
	program := recipeOrderedProgram{Steps: []recipeOrderedInstruction{{Op: "for_events", Body: []recipeOrderedInstruction{
		{Op: "read", Name: "relationship", Table: stateKey.Table, Key: roLit(rovText(stateKey.Key))},
		{Op: "put", Table: "counts", Key: roLit(rovText("relationship")), Expr: roVar("relationship")},
	}}}}
	d.Ordered, _ = recipeOrderedProgramJSON(program)
	p, err := compileRecipe(d)
	if err != nil {
		t.Fatal(err)
	}
	g, err := openRecipeTablesGeneration(a.dataDir, p)
	if err != nil {
		t.Fatal(err)
	}
	if err = g.create(ctx); err != nil {
		t.Fatal(err)
	}
	lookup := p.definition.Lookups[0]
	fact := recipeImportedFact{Schema: 2, Key: stateKey.Key, Lookup: &lookup, Value: value, Snapshot: recipeDependencyReceipt{Name: lookup.Name, Instance: lookup.Source, SemanticHash: lookup.SemanticHash, Height: child.Height, BlockHash: child.BlockHash, Unit: recipeTablePointUnit(lookup, blocks[child.Height])}}
	resultBlobs := recipeParentPointResult{}
	if err = recipeParentPointAddBlob080(ctx, &resultBlobs, "receipt", parcelReplayReceiptPath080(a.dataDir, hash)); err != nil {
		t.Fatal(err)
	}
	for _, block := range receipt.Blocks {
		fact.Evidence = append(fact.Evidence, recipeTablePointEvidence{Height: block.Height, BlockHash: block.Hash})
		if err = recipeParentPointAddBlob080(ctx, &resultBlobs, "block", parcelReplayBlockPath080(a.dataDir, block.SHA256)); err != nil {
			t.Fatal(err)
		}
	}
	if err = recipeParentPointAddBlob080(ctx, &resultBlobs, "attestation", parcelReplayAttestationPath080(a.dataDir, negative.Attestation)); err != nil {
		t.Fatal(err)
	}
	for _, input := range resultBlobs.Blobs {
		if err = recipeOwnSourceBlob(ctx, g.profileRoot, input); err != nil {
			t.Fatal(err)
		}
		fact.Blobs = append(fact.Blobs, input.Ref)
	}
	fact.Checksum = recipeImportedFactDigest(fact)
	encoded, _ := json.Marshal(fact)
	ref := recipeImportedFactRef{Bytes: uint64(len(encoded))}
	if len(encoded) <= recipeTablesInlineBytes {
		ref.Inline = encoded
	} else {
		ref.Blob = recipeStoreHash(encoded)
		if err = recipeStorePutImmutable(filepath.Dir(recipeImportedFactPath(g.profileRoot, ref.Blob)), ref.Blob, encoded); err != nil {
			t.Fatal(err)
		}
	}
	tree := recipeTablesTree(ctx, g.path("pages"), "")
	if err = tree.put(recipeImportedFactKey(fact), ref); err != nil {
		t.Fatal(err)
	}
	root, err := tree.flush()
	if err != nil {
		t.Fatal(err)
	}
	return a, p, g, root, stateKey, value, blocks[child.Height], key
}

func TestRecipeParentV4NegativeAuthorityCacheAndPublication(t *testing.T) {
	ctx := context.Background()
	a, p, g, importRoot, stateKey, expected, block, originalKey := recipeParentControlledNegative080(t)
	keyPath := filepath.Join(a.dataDir, "indexes", "bitmap-parent-replay-v3", "local-attestation.key")
	for _, change := range []string{"remove", "rotate"} {
		for _, phase := range []string{"cache_hit", "publication"} {
			t.Run(change+"_"+phase, func(t *testing.T) {
				if err := os.WriteFile(keyPath, originalKey, 0600); err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := os.WriteFile(keyPath, originalKey, 0600); err != nil {
						t.Fatal(err)
					}
				}()
				reader := recipeChainImportReader(t, a, p, block)
				set := recipeChainImportSet(a, reader)
				edit := newRecipeTablesEdit(ctx, g.profileRoot, "", p.definition.Tables)
				defer edit.AbortOrdered()
				imports := newRecipeTablesImportState(ctx, g.profileRoot, importRoot, edit, set)
				defer imports.AbortOrdered()
				got, err := imports.ReadOrdered(ctx, stateKey)
				if err != nil || indexDigest(got) != indexDigest(expected) || len(reader.parentAuthorities080) != 1 {
					t.Fatal("cold owned negative read", got.Kind, err)
				}
				if got, err = imports.ReadOrdered(ctx, stateKey); err != nil || indexDigest(got) != indexDigest(expected) {
					t.Fatal("warm valid negative read", got.Kind, err)
				}
				changeKey := func() {
					if change == "remove" {
						if err := os.Remove(keyPath); err != nil {
							t.Fatal(err)
						}
						return
					}
					rotated := append([]byte(nil), originalKey...)
					rotated[0] ^= 1
					if err := os.WriteFile(keyPath, rotated, 0600); err != nil {
						t.Fatal(err)
					}
				}
				if phase == "cache_hit" {
					changeKey()
					if got, err = imports.ReadOrdered(ctx, stateKey); err == nil || got.Kind != "" {
						t.Fatal("outer cache reused removed/rotated local authority", got.Kind, err)
					}
				} else {
					before, err := os.ReadFile(g.path("table-head.json"))
					if err != nil {
						t.Fatal(err)
					}
					prior, err := g.head(ctx)
					if err != nil {
						t.Fatal(err)
					}
					err = g.publish(context.WithValue(ctx, recipeTableDependenciesKey{}, set), prior, prior, func(publish func() error) error {
						changeKey()
						if err := set.checkRegistryLocked(ctx); err != nil {
							return err
						}
						return publish()
					})
					if err == nil {
						t.Fatal("changed negative authority published")
					}
					after, err := os.ReadFile(g.path("table-head.json"))
					if err != nil || !bytes.Equal(before, after) {
						t.Fatal("failed negative authority fence changed head", err)
					}
				}
			})
		}
	}
	t.Log("controlled local evaluator only: real ordinary rejected result, real owned import reads; no authentic mainnet negative or complete-prefix claim")
}
