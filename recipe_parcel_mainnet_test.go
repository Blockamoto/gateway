package main

// This is bounded positive evidence, not a production-prefix admission test.
// The District row is derived by the candidate Bitcoin-source origin program. The
// complete legacy and ordinary Bitcoin Parcel programs consume the parent's
// spent satpoint ancestry, with an injected positive-only proof source.
import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

const parcelMainnetParent = "86539aff946c437af8088955827b7e6ff48fc6192836d4071b697b5359b7a732i0"
const parcelMainnetChild = "fc7856f1f55a4451c87a1148400e2e6dae160ef15a590e21b607288721b7c8cbi0"
const parcelMainnetParentRef = "953i0.792435"
const parcelMainnetChildRef = "1362i0.843701"

type parcelMainnetEvidence struct {
	ParentID string `json:"parent_id"`
	ChildID  string `json:"child_id"`
	Sources  []struct {
		Height    int64  `json:"height"`
		BlockHash string `json:"block_hash"`
		File      string `json:"file"`
		Bytes     int    `json:"bytes"`
		SHA256    string `json:"sha256"`
	} `json:"sources"`
	Movement []struct {
		TxID              string `json:"txid"`
		Height            int64  `json:"height"`
		TxIndex           int    `json:"transaction_index"`
		Input             int    `json:"spending_input"`
		SourceOutpoint    string `json:"source_outpoint"`
		SourceOffset      uint64 `json:"source_offset"`
		DestinationOutput uint32 `json:"destination_output"`
		DestinationOffset uint64 `json:"destination_offset"`
	} `json:"parent_movement"`
}

// Opt-in full-header mode copies exactly the needed prefix and validates every
// header from the pinned mainnet genesis, including links, work, retargets and
// median time past. The caller's source can append; it is never modified.
func parcelMainnetHeaders(t *testing.T, a *app, blocks map[int64]blockView) {
	t.Helper()
	const through = int64(843701)
	if path := os.Getenv("GATEWAY_PARCEL_MAINNET_HEADERS"); path != "" {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		prefix := make([]byte, (through+1)*80)
		if _, err = io.ReadFull(f, prefix); err != nil {
			t.Fatal("complete mainnet header prefix required", err)
		}
		genesis := hash256(prefix[:80])
		if reverseHex(genesis[:]) != genesisHashDisplay {
			t.Fatal("header prefix does not start at mainnet genesis")
		}
		read := func(h int64) ([]byte, error) {
			if h < 0 || h > through {
				return nil, fmt.Errorf("header outside copied prefix")
			}
			return prefix[h*80 : (h+1)*80], nil
		}
		for h := int64(0); h <= through; h++ {
			if err = verifyConnectedHeaderWithReader(read, h, prefix[h*80:(h+1)*80]); err != nil {
				t.Fatalf("header %d: %v", h, err)
			}
		}
		if err = os.WriteFile(a.headersPath, prefix, 0600); err != nil {
			t.Fatal(err)
		}
		t.Logf("validated mainnet header prefix: count=%d sha256=%s", through+1, recipeStoreHash(prefix))
	} else {
		// Ordinary offline CI exercises raw evidence with explicit selected
		// fixture slots; it must not claim connected-header validation.
		f, err := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		for h, b := range blocks {
			raw, _, e := exactVerifiedBlockPayload(b)
			if e == nil {
				_, e = f.WriteAt(raw[:80], h*80)
			}
			if e != nil {
				f.Close()
				t.Fatal(e)
			}
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
		t.Log("sparse selected-header fixture only; set GATEWAY_PARCEL_MAINNET_HEADERS for connected mainnet validation")
	}
	for h, b := range blocks {
		header, err := a.readSelectedHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		digest := hash256(header)
		if reverseHex(digest[:]) != b.Hash {
			t.Fatalf("evidence block %d is not in the supplied selected chain", h)
		}
		b.Verification.HeaderChainMatch = true
		blocks[h] = b
	}
	a.setStatus(func(s *appStatus) {
		s.HeaderCount, s.HeaderHeight, s.TipHash = through+1, through, blocks[through].Hash
	})
}

func TestRecipeParcelMainnetBoundedAncestry(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join("docs", "bitmap-evidence", "parcel-0-0")
	manifestBytes, err := os.ReadFile(filepath.Join(dir, "source-manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var evidence parcelMainnetEvidence
	if err = json.Unmarshal(manifestBytes, &evidence); err != nil {
		t.Fatal(err)
	}
	if evidence.ParentID != parcelMainnetParent || evidence.ChildID != parcelMainnetChild || len(evidence.Sources) != 11 || len(evidence.Movement) != 11 {
		t.Fatal("bounded evidence identity changed")
	}
	blocks := map[int64]blockView{}
	inventories := map[int64]inscriptionBlockResult{}
	var parent, child inscriptionOccurrence
	totalBytes := 0
	for _, ref := range evidence.Sources {
		raw, e := os.ReadFile(filepath.Join(dir, filepath.FromSlash(ref.File)))
		if e != nil || len(raw) != ref.Bytes || recipeStoreHash(raw) != ref.SHA256 {
			t.Fatal("retained raw evidence differs", ref.Height, e)
		}
		b, e := parseBlockDetailed(ref.Height, ref.BlockHash, raw[:80], raw, "bounded mainnet Parcel evidence", false)
		if e != nil || !integrityVerified(b) {
			t.Fatal("raw block integrity", ref.Height, e)
		}
		if _, duplicate := blocks[ref.Height]; duplicate {
			t.Fatal("duplicate evidence height")
		}
		blocks[ref.Height] = b
		totalBytes += len(raw)
		inventory, e := extractInscriptionOccurrences(b)
		if e != nil {
			t.Fatal(e)
		}
		inventories[ref.Height] = inventory
		for _, o := range inventory.Occurrences {
			if o.ID == parcelMainnetParent {
				parent = o
			}
			if o.ID == parcelMainnetChild {
				child = o
			}
		}
	}
	if totalBytes != 17303589 || len(blocks[0].Transactions) != 1 || string(parent.Body) != "0.bitmap" || string(child.Body) != "0.0.bitmap" || parent.TxIndex != 953 || child.TxIndex != 1362 || parent.Index != 0 || child.Index != 0 {
		t.Fatal("unexpected authentic endpoint or target block")
	}
	if child.Envelope.Input != 1 || child.Envelope.Pointer == nil || *child.Envelope.Pointer != 546 || len(child.Envelope.Parents) != 1 || child.Envelope.Parents[0] != parcelMainnetParent {
		t.Fatal("authentic child fields changed", child.Envelope)
	}
	a := runTestApp(t)
	a.settingsMu.Lock()
	a.settings.NetworkDisabled, a.settings.CoreDisabled, a.settings.CoreMountDisabled = true, true, true
	a.settingsMu.Unlock()
	a.updateBackgroundWork.Wait()
	parcelMainnetHeaders(t, a, blocks)
	hashAt := func(h int64) (string, error) {
		header, e := a.readSelectedHeader(h)
		if e != nil {
			return "", e
		}
		digest := hash256(header)
		return reverseHex(digest[:]), nil
	}
	// These retained points allow the production block-count and historical
	// inscription-identity readers to acquire their exact bytes without network.
	for _, h := range []int64{0, 792435} {
		if _, err = retainVerifiedRawBlock(ctx, a.dataDir, blocks[h], nil); err != nil {
			t.Fatal(err)
		}
	}
	backend := &parcelReplayBackend079{blocks: blocks, through: 843701}
	resolver := newSatlineResolver(backend)
	resolver.ctx = ctx
	parentBlock, childBlock := blocks[792435], blocks[843701]
	resolver.cacheBlock(parentBlock)
	parentTx := parentBlock.Transactions[parent.TxIndex]
	placement, err := deriveOrdProvenancePlacement(ctx, parentTx, parent.Envelope, func(i int) (uint64, error) {
		in := parentTx.Inputs[i]
		return resolver.prevoutValue(in.PrevTxID, in.PrevVout, parentBlock.Height)
	})
	if err != nil || placement.State != "verified_reveal_output" || placement.OutputIndex != 0 || placement.Offset != 0 {
		t.Fatal("parent placement", placement, err)
	}
	point := satlinePoint{TxID: parent.TxID, Vout: 0, Offset: 0, Height: parentBlock.Height, BlockHash: parentBlock.Hash, TxIndex: parent.TxIndex}
	ancestry := map[string]bool{parent.TxID: true}
	for _, expected := range evidence.Movement {
		if expected.SourceOutpoint != fmt.Sprintf("%s:%d", point.TxID, point.Vout) || expected.SourceOffset != point.Offset {
			t.Fatal("manifest skips or changes a satpoint", expected.TxID)
		}
		result := resolver.traverse(point, 1)
		if len(result.Hops) != 1 {
			t.Fatal("incomplete positive ancestry", expected.TxID, result.State, result.Note)
		}
		hop := result.Hops[0]
		if hop.Type != "output_to_output" || hop.SpendingTxID != expected.TxID || hop.SpendingVin != expected.Input || hop.BlockHeight != expected.Height || hop.Destination.TxIndex != expected.TxIndex || hop.Destination.Vout != expected.DestinationOutput || hop.Destination.Offset != expected.DestinationOffset {
			t.Fatal("checked FIFO movement differs from retained evidence", expected.TxID, hop)
		}
		ancestry[hop.SpendingTxID] = true
		point = hop.Destination
	}
	if point.TxID != child.TxID || len(ancestry) != 12 {
		t.Fatal("ancestry did not reach the Parcel reveal")
	}
	// Explicit candidate native District execution at its first activation block.
	// Public activation remains gated on the broader source-equivalence domain.
	// Its immutable first winner is a positive fact, not a fabricated later head.
	if err = nativeDistrictBitcoinCheckEquivalence(); err != nil {
		t.Fatal(err)
	}
	district, err := openBitmapStoredConsumer(ctx, a, bitmapStandardDistrictID)
	if err != nil {
		t.Fatal(err)
	}
	defer district.Close()
	district.(*bitmapRunConsumer).districtBitcoin = true
	if err = district.Apply(ctx, parentBlock, nil); err != nil {
		t.Fatal(err)
	}
	p, err := builtinParcelRecipe("retained-raw")
	if err != nil {
		t.Fatal(err)
	}
	ordinaryRaw, err := os.ReadFile(filepath.Join("recipes", "protocols", "bitmap-parcels-from-bitcoin-retained-raw.json"))
	if err != nil {
		t.Fatal(err)
	}
	ordinaryDefinition, err := parseRecipe(ordinaryRaw)
	if err != nil {
		t.Fatal(err)
	}
	ordinary, err := compileRecipe(ordinaryDefinition)
	if err != nil || ordinary.definition.Source != recipeBitcoinEventsSource || ordinary.definition.Flow == nil {
		t.Fatal("ordinary Parcel Bitcoin graph required", err)
	}
	districtSource, err := a.openRecipeTableDependency(ctx, p.definition.Dependencies[0], parentBlock.Height, parentBlock.Hash)
	if err != nil {
		t.Fatal(err)
	}
	districtWinner, err := districtSource.read(ctx, "0")
	if err != nil || districtWinner.Object["ref"].Text != parcelMainnetParentRef || districtWinner.Object["selection"].Text != "selected" {
		t.Fatal("real District program did not derive the expected winner", districtWinner, err)
	}
	// Sparse positive evidence cannot satisfy either production coverage gate.
	if _, err = a.openRecipeTableDependency(ctx, p.definition.Dependencies[0], childBlock.Height, childBlock.Hash); !errors.Is(err, errRecipeDependencyUnavailable) {
		t.Fatal("origin District checkpoint was misrepresented as child-height coverage", err)
	}
	owned, err := recipeOrderedSourceFromBlock(ctx, childBlock)
	if err != nil {
		t.Fatal(err)
	}
	unadmitted, err := newRecipeTablePointLookups(a, p.definition, owned)
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{"retained-raw", "tx-locators", "txio-links"} {
		if _, err = unadmitted.parentSource(ctx, route); !errors.Is(err, errRecipeDependencyUnavailable) {
			t.Fatal("bounded evidence admitted as complete production prefix", route, err)
		}
	}
	// The fixture boundary supplies the genuine origin winner and a checked
	// positive-only source. No production head, coverage, or receipt is forged.
	source := inscriptionParentReplaySource{app: a, root: a.dataDir, hashAt: hashAt,
		blockAt: func(_ context.Context, h int64) (blockView, error) {
			b, have := blocks[h]
			if !have {
				return b, fmt.Errorf("outside bounded evidence")
			}
			return b, nil
		}, spender: func(_ context.Context, point satlinePoint, _ int64, _ parcelScanObserver079) (spenderLookupView, error) {
			return backend.Spender(point.TxID, point.Vout)
		}, transaction: func(_ context.Context, txid string, before int64) (satlineTxEvidence, error) {
			return backend.Transaction(txid, before)
		}}
	heights := make([]int64, 0, len(blocks))
	for h := range blocks {
		heights = append(heights, h)
	}
	sort.Slice(heights, func(i, j int) bool { return heights[i] < heights[j] })
	seen := map[string]inscriptionOccurrence{}
	for _, h := range heights {
		inventory := inventories[h]
		for _, o := range inventory.Occurrences {
			if ancestry[o.TxID] {
				seen[o.ID] = o
			}
		}
	}
	if len(seen) != 4 || seen[parcelMainnetParent].ID == "" || seen[parcelMainnetChild].ID == "" || seen["cf499b79ab83898fbc64a9df1b801f083f971524723c5631cfa2003aea747feei0"].Envelope.ContentType != "image/png" || seen["cc3cb09c6722b484ad04495c73860e64f817ab58f9ecdae3626ca93f1a83a447i0"].Envelope.ContentType != "text/html;charset=utf-8" {
		t.Fatal("creation and movement envelope inventory changed", len(seen))
	}
	var baseline map[recipeStateKey]recipeOrderedValue
	var state *recipeParcelPolicyState
	var finalReader *recipeTablePointLookups
	proofReads := 0
	for _, program := range []*recipeProgram{p, ordinary} {
		state = &recipeParcelPolicyState{values: map[recipeStateKey]recipeOrderedValue{}}
		proofReads = 0
		txBegins, ancestryBegins, inputEvents := 0, 0, 0
		for _, h := range heights {
			b := blocks[h]
			owned, e := recipeOrderedSourceFromBlock(ctx, b)
			if e != nil {
				t.Fatal(e)
			}
			if program == ordinary && owned.block.inscriptionExtraction != nil {
				t.Fatal("ordinary Bitcoin source unexpectedly acquired host Ord inventory")
			}
			reader, e := newRecipeTablePointLookups(a, program.definition, owned)
			if e != nil {
				t.Fatal(e)
			}
			reader.parentSources = map[string]inscriptionParentReplaySource{"retained-raw": source}
			state.read = func(key recipeStateKey) (recipeOrderedValue, error) {
				if key.Table == "districts" {
					if key.Key != "0" {
						return recipeOrderedValue{}, fmt.Errorf("outside bounded District fact")
					}
					return districtWinner, nil
				}
				lookup, have := reader.declarations[key.Table]
				if !have {
					return recipeOrderedValue{}, fmt.Errorf("undeclared bounded point source")
				}
				if lookup.Source == "bitcoin.inscription_parent" {
					proofReads++
				}
				return reader.read(ctx, lookup, key.Key)
			}
			err = recipeOrderedExecuteStateStream(ctx, *program.ordered, state, func(sink func(map[string]recipeOrderedValue) error) error {
				filter := func(event map[string]recipeOrderedValue) error {
					inAncestry := ancestry[owned.block.Transactions[event["tx_index"].Uint].TxID]
					if !inAncestry && event["kind"].Text != "tx_begin" {
						return nil
					}
					if event["kind"].Text == "tx_begin" {
						txBegins++
						if inAncestry {
							ancestryBegins++
						}
					}
					if event["kind"].Text == "input" {
						inputEvents++
					}
					return sink(event)
				}
				if program == ordinary {
					// Keep every tx_begin, including the coinbase initialization of
					// block counters. All other events are scoped to ancestry, with
					// every input and its original index preserved.
					// No host inventory or reveal event enters this source path.
					return recipeBitcoinEventsWalk(ctx, owned.block, filter)
				}
				inventory := inventories[h]
				admitted, e := recipeAdmitInscriptionSource(ctx, owned.block, &inventory)
				if e != nil {
					return e
				}
				return recipeRevealInventoryWalk(ctx, owned.block, admitted.inventory, filter)
			}, nil)
			if err != nil {
				t.Fatal("complete Parcel JSON on authentic ancestry", program.definition.Source, h, err)
			}
			if h < childBlock.Height {
				if _, have := state.values[recipeStateKey{Table: "winners", Key: "0.0"}]; have {
					t.Fatal("earlier qualifying Parcel exists on authenticated parent ancestry", program.definition.Source, h)
				}
			} else {
				finalReader = reader
			}
		}
		if proofReads != 1 {
			t.Fatal("unexpected relationship reads", program.definition.Source, proofReads)
		}
		if program == p {
			baseline = state.values
		} else {
			if !reflect.DeepEqual(baseline, state.values) {
				t.Fatal("ordinary Bitcoin Parcel state/proof bytes differ from legacy reveal-source JSON")
			}
			wantInputs, wantBegins := 0, 0
			for _, b := range blocks {
				wantBegins += len(b.Transactions)
				for _, tx := range b.Transactions {
					if ancestry[tx.TxID] {
						wantInputs += len(tx.Inputs)
					}
				}
			}
			if txBegins != wantBegins || ancestryBegins != len(ancestry) || inputEvents != wantInputs {
				t.Fatal("ordinary source lost block/transaction resets or inputs", txBegins, ancestryBegins, inputEvents, wantBegins, wantInputs)
			}
			t.Logf("ordinary Bitcoin graph matched all typed state/proof bytes: %d tx_begin controls, %d ancestry transactions, %d ancestry input events", txBegins, ancestryBegins, inputEvents)
		}
	}
	winner := state.values[recipeStateKey{Table: "winners", Key: "0.0"}]
	if proofReads != 1 || winner.Object["ref"].Text != parcelMainnetChildRef || winner.Object["parent_ref"].Text != parcelMainnetParentRef || winner.Object["selection"].Text != "selected" || winner.Object["eligibility"].Text != "eligible" || winner.Object["reason"].Text != "first_qualifying_canonical_reveal" || !bytes.Equal(winner.Object["content"].Bytes, []byte("0.0.bitmap")) {
		t.Fatal("full Parcel program did not select the authentic positive claim", proofReads, winner)
	}
	var proof bitmapParentProof
	if err = json.Unmarshal(winner.Object["provenance"].Bytes, &proof); err != nil || proof.RelationState != "verified" || !proof.Verified || proof.ParentID != parcelMainnetParent || proof.ChildID != parcelMainnetChild || proof.EvaluationKind != "selected-chain-satpoint-replay-v3" {
		t.Fatal("missing checked positive relationship", proof, err)
	}
	if err = loadParcelReplay079(ctx, a.dataDir, proof.EvidenceHash, parcelMainnetParent, parcelMainnetChild, parcelMainnetParentRef, parcelMainnetChildRef, "verified", hashAt); err != nil {
		t.Fatal("detached raw receipt replay", err)
	}
	var receipt parcelReplayReceipt079
	if err = readBitmapJSON(ctx, parcelReplayReceiptPath079(a.dataDir, proof.EvidenceHash), &receipt); err != nil || receipt.Negative != nil || len(receipt.Blocks) != 10 {
		t.Fatal("unexpected proof scope", receipt, err)
	}
	if err = finalReader.checkHeadersLocked(ctx); err != nil {
		t.Fatal(err)
	}
	replaced := func(h int64) (string, error) {
		if h == 835677 {
			return testID(843701), nil
		}
		return hashAt(h)
	}
	if err = loadParcelReplay079(ctx, a.dataDir, proof.EvidenceHash, parcelMainnetParent, parcelMainnetChild, parcelMainnetParentRef, parcelMainnetChildRef, "verified", replaced); err == nil {
		t.Fatal("replaced intermediate ancestry anchor accepted")
	}
	t.Logf("bounded positive Parcel: %s, %d ancestry transactions, %d envelopes, %d proof blocks, receipt=%s", parcelMainnetChildRef, len(ancestry), len(seen), len(receipt.Blocks), proof.EvidenceHash)
}
