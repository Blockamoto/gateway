package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeParcelBitcoinNegativeAuthorityPublication080(t *testing.T) {
	ctx := context.Background()
	// This is the explicitly controlled local-evaluator fixture documented in
	// recipeParentControlledNegative080: a real ordinary rejected result and
	// owned receipt, not an authentic mainnet negative or a complete Raw scan.
	a, _, _, _, _, value, block, originalKey := recipeParentControlledNegative080(t)
	var proof bitmapParentProof
	if err := json.Unmarshal(value.Object["proof"].Bytes, &proof); err != nil {
		t.Fatal(err)
	}
	stateKey := recipeStateKey{Table: "parent_replay", Key: proof.ChildBlocator + ";" + proof.ParentBlocator}
	keyPath := filepath.Join(a.dataDir, "indexes", "bitmap-parent-replay-v3", "local-attestation.key")
	s := bitmapTestConsumer(t, a.dataDir, bitmapReplayParcelID)
	defer s.Close()
	s.a = a
	s.hashAt = func(height int64) (string, error) {
		header, err := a.readSelectedHeader(height)
		if err != nil {
			return "", err
		}
		digest := hash256(header)
		return reverseHex(digest[:]), nil
	}
	// Establish a durable native head with the controlled empty event stream.
	// The proof fence below is exercised through the real native head writer.
	empty := utxoFixtureBlock(block.Height, block.PreviousBlockHash, utxoFixtureCoinbase(123456, subsidyAtHeight(block.Height)))
	empty.Hash = block.Hash
	if err := applyNativeParcelControlledEvents(t, s, ctx, empty); err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"unchanged", "remove", "rotate", "parent_anchor", "outer_guard", "cancel"} {
		t.Run(change, func(t *testing.T) {
			if err := os.WriteFile(keyPath, originalKey, 0600); err != nil {
				t.Fatal(err)
			}
			defer func() {
				a.parcelEvidenceHooks079 = nil
				if err := os.WriteFile(keyPath, originalKey, 0600); err != nil {
					t.Fatal(err)
				}
			}()
			originalHashAt := s.hashAt
			defer func() { s.hashAt = originalHashAt }()
			state := &nativeParcelBitcoinState{recipeParcelState: &recipeParcelState{s: s, block: block}}
			// This is the exact registration invoked by native ReadOrdered after
			// its completed parent read, with no fake verification cache entry.
			if err := state.rememberParentAuthority(ctx, stateKey, value); err != nil {
				t.Fatal("completed native parent read", err)
			}
			if len(state.parentAuthorities) != 1 || !state.parentAuthorities[stateKey.Key].Local {
				t.Fatal("rejected local proof was not registered")
			}
			before, err := os.ReadFile(filepath.Join(s.dir, "head.json"))
			if err != nil {
				t.Fatal(err)
			}
			beforeCommit := s.head.Commitment
			deny, hookCalled := false, false
			outerErr := errors.New("outer native publication denied")
			callCtx, cancel := context.WithCancel(ctx)
			defer cancel()
			outer := context.WithValue(callCtx, indexRunPublicationKey{}, func() error {
				if deny {
					return outerErr
				}
				return nil
			})
			a.parcelEvidenceHooks079 = &parcelEvidenceHooks079{BeforeParcelHead: func(int64) {
				hookCalled = true
				switch change {
				case "remove":
					if err := os.Remove(keyPath); err != nil {
						t.Fatal(err)
					}
				case "rotate":
					rotated := append([]byte(nil), originalKey...)
					rotated[0] ^= 1
					if err := os.WriteFile(keyPath, rotated, 0600); err != nil {
						t.Fatal(err)
					}
				case "parent_anchor":
					s.hashAt = func(height int64) (string, error) {
						if height == *proof.ScanFrom {
							return strings.Repeat("f", 64), nil
						}
						return originalHashAt(height)
					}
				case "outer_guard":
					deny = true
				case "cancel":
					cancel()
				}
			}}
			proposed := *s.head
			proposed.Previous = beforeCommit
			// A final authority check must not invoke the cold/cache replay
			// helper, even if its completed-verification entry was evicted.
			parcelReplayVerifiedCache080.Lock()
			parcelReplayVerifiedCache080.entries = map[string]uint64{}
			clockBefore := parcelReplayVerifiedCache080.clock
			parcelReplayVerifiedCache080.Unlock()
			err = s.publish(state.publicationContext(outer), proposed)
			parcelReplayVerifiedCache080.Lock()
			clockAfter := parcelReplayVerifiedCache080.clock
			parcelReplayVerifiedCache080.Unlock()
			if !hookCalled || clockAfter != clockBefore {
				t.Fatal("publication fence did not reach hook or replayed cold policy", hookCalled, clockBefore, clockAfter)
			}
			after, readErr := os.ReadFile(filepath.Join(s.dir, "head.json"))
			if readErr != nil {
				t.Fatal(readErr)
			}
			if change == "unchanged" {
				if err != nil || bytes.Equal(before, after) || s.head.Commitment == beforeCommit {
					t.Fatal("valid completed authority did not publish", err)
				}
				return
			}
			if err == nil || !bytes.Equal(before, after) || s.head.Commitment != beforeCommit {
				t.Fatal("changed authority published a native head", err)
			}
			if change == "outer_guard" && !errors.Is(err, outerErr) {
				t.Fatal("outer publication guard was replaced", err)
			}
			if change == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatal("publication cancellation was lost", err)
			}
		})
	}
}

func TestNativeParcelBitcoinParentAuthorityReadBinding080(t *testing.T) {
	ctx := context.Background()
	a, _, _, _, _, value, block, _ := recipeParentControlledNegative080(t)
	s := bitmapTestConsumer(t, a.dataDir, bitmapReplayParcelID)
	defer s.Close()
	s.a = a
	s.hashAt = func(height int64) (string, error) {
		header, err := a.readSelectedHeader(height)
		if err != nil {
			return "", err
		}
		digest := hash256(header)
		return reverseHex(digest[:]), nil
	}
	key := recipeStateKey{Table: "parent_replay", Key: value.Object["child_ref"].Text + ";" + value.Object["parent_ref"].Text}
	state := &nativeParcelBitcoinState{recipeParcelState: &recipeParcelState{s: s, block: block}}
	for _, change := range []string{"endpoint", "state", "receipt", "provider", "generation"} {
		t.Run(change, func(t *testing.T) {
			encoded, _ := json.Marshal(value)
			var changed recipeOrderedValue
			if err := json.Unmarshal(encoded, &changed); err != nil {
				t.Fatal(err)
			}
			var proof bitmapParentProof
			if err := json.Unmarshal(changed.Object["proof"].Bytes, &proof); err != nil {
				t.Fatal(err)
			}
			switch change {
			case "endpoint":
				proof.ParentID = strings.Repeat("f", 64) + "i0"
			case "state":
				changed.Object["state"] = rovText("verified")
			case "receipt":
				proof.EvidenceHash = strings.Repeat("f", 64)
			case "provider":
				s.parcelRecipeProvider = "tx-locators"
				defer func() { s.parcelRecipeProvider = "" }()
			case "generation":
				s.id = bitmapReplayParcelLegacyID
				defer func() { s.id = bitmapReplayParcelID }()
			}
			encoded, _ = json.Marshal(proof)
			changed.Object["proof"] = rovBytes(encoded)
			if err := state.rememberParentAuthority(ctx, key, changed); err == nil || len(state.parentAuthorities) != 0 {
				t.Fatal("invalid read registered native authority", err)
			}
		})
	}
}
