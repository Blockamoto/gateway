package main

import (
	"context"
	_ "embed"
	"fmt"
	"strconv"
	"sync"
)

// The producer is the same ordinary, editable Bitcoin-byte graph used by saved
// recipes. The native adapter below only checks and encodes its typed proposals.
//
//go:embed recipes/protocols/bitmap-districts-from-bitcoin-v2.json
var nativeDistrictBitcoinJSON []byte

const nativeDistrictBitcoinAdapterProfile = "gateway-native-district-bitcoin-proposals-v1"
const nativeDistrictBitcoinPhysicalProfile = "gateway-bitmap-blocator-cow-candidates-v2"

// The v2 producer preserves native admission through explicit streaming
// builders and the inventory graph's whole-block limits.
const nativeDistrictBitcoinActive = true
const nativeDistrictBitcoinActivationBlocked = "native District producer inactive pending explicit admission-domain and physical equivalence review"
const nativeDistrictBitcoinEquivalentSemantic = "5e5ce7f47a021071830e1bed2ea74d98a3f0b667bc186904f55a31cc92a90111"

var nativeDistrictBitcoinOnce sync.Once
var nativeDistrictBitcoinProgram *recipeProgram
var nativeDistrictBitcoinSemantic string
var nativeDistrictBitcoinProjection recipeEventProjection
var nativeDistrictBitcoinError error

func nativeDistrictBitcoinRecipe() (*recipeProgram, error) {
	nativeDistrictBitcoinOnce.Do(func() {
		d, err := parseRecipe(nativeDistrictBitcoinJSON)
		if err == nil {
			nativeDistrictBitcoinProgram, err = compileRecipe(d)
		}
		if err != nil {
			nativeDistrictBitcoinError = err
			return
		}
		p := nativeDistrictBitcoinProgram
		nativeDistrictBitcoinProjection = recipeBitcoinEventsProjection(*p.ordered, "kind", "coinbase", "tx_index")
		if p.definition.ExecutionProfile != recipeOrderedStreamingProfile || p.definition.Source != recipeBitcoinEventsSource || p.definition.Storage != recipeTablesStorage || p.definition.Origin != bitmapDevelopmentStart || len(p.definition.Dependencies) != 0 || len(p.definition.Lookups) != 0 {
			nativeDistrictBitcoinError = fmt.Errorf("native District Bitcoin program has an unexpected source/storage contract")
			return
		}
		nativeDistrictBitcoinSemantic = indexDigest(struct {
			Source, Verifier, Adapter, Physical, NativeProfile, Program string
		}{recipeBitcoinEventsProfile, recipeVerifiedBlockParserProfile, nativeDistrictBitcoinAdapterProfile, nativeDistrictBitcoinPhysicalProfile, bitmapProfileHash(bitmapStandardProfile("district")), p.semanticHash()})
	})
	return nativeDistrictBitcoinProgram, nativeDistrictBitcoinError
}

// This checks the reviewed source/program/codec bundle. Public producer
// selection separately checks activation; checkpoint identities remain frozen.
func nativeDistrictBitcoinCheckEquivalence() error {
	if _, err := nativeDistrictBitcoinRecipe(); err != nil {
		return err
	}
	if nativeDistrictBitcoinSemantic != nativeDistrictBitcoinEquivalentSemantic {
		return fmt.Errorf("native District Bitcoin source/program/codec is not bound to this generation; explicit equivalence review required (actual %s)", nativeDistrictBitcoinSemantic)
	}
	return nil
}

// Unlike the frozen reveal-source adapter, this adapter receives proposals only
// from a pinned complete Bitcoin-byte program. It must never acquire authority
// from caller-provided inscription inventories or synthesize their receipts.
type nativeDistrictBitcoinState struct {
	*bitmapRecipeState
	event                   map[string]recipeOrderedValue
	lastTransaction, lastID int64
}

func (s *nativeDistrictBitcoinState) decode(value recipeOrderedValue) (bitmapDevelopmentCandidate, error) {
	fail := func() (bitmapDevelopmentCandidate, error) {
		return bitmapDevelopmentCandidate{}, fmt.Errorf("native Bitcoin District proposal differs from its bound source/schema")
	}
	if s.closed || value.Kind != "object" || len(value.Object) != 16 || s.event["kind"].Text != "input" || s.event["coinbase"].Bool {
		return fail()
	}
	v := value.Object
	for _, name := range []string{"kind", "ownership", "ref", "block", "content_hash", "decode_state", "eligibility", "selection", "reason"} {
		if v[name].Kind != "text" {
			return fail()
		}
	}
	for _, name := range []string{"height", "tx_index", "reveal_index", "parent_count", "district"} {
		if v[name].Kind != "uint" {
			return fail()
		}
	}
	if v["has_district"].Kind != "bool" || v["content"].Kind != "bytes" || v["kind"].Text != "district" || v["ownership"].Text != "unknown" || v["block"].Text != s.block.Hash || v["height"].Uint != uint64(s.block.Height) || v["tx_index"].Uint != s.event["tx_index"].Uint || v["tx_index"].Uint == 0 || v["tx_index"].Uint >= uint64(len(s.block.Transactions)) || v["reveal_index"].Uint > uint64(^uint32(0)) || v["parent_count"].Uint > inscriptionMaxPayloadItems || !validHash(v["content_hash"].Text) {
		return fail()
	}
	ref := inscriptionCoordinate(uint32(v["tx_index"].Uint), uint32(v["reveal_index"].Uint), s.block.Height)
	if v["ref"].Text != ref || len(v["content"].Bytes) > 128 || len(v["content"].Bytes) > 0 && recipeStoreHash(v["content"].Bytes) != v["content_hash"].Text || !v["has_district"].Bool && v["district"].Uint != 0 {
		return fail()
	}
	if v["decode_state"].Text != "pass" && v["decode_state"].Text != "fail" || v["eligibility"].Text != "eligible" && v["eligibility"].Text != "ineligible" || v["selection"].Text != "selected" && v["selection"].Text != "not-selected" {
		return fail()
	}
	// The native blocator codec deliberately excludes transient conventional IDs
	// and parent ID strings. Their retained count comes from the ordinary graph.
	c := bitmapDevelopmentCandidate{Blocator: ref, Kind: "district", RevealCoordinate: ref, RevealHeight: s.block.Height, RevealHash: s.block.Hash, TxIndex: int(v["tx_index"].Uint), InscriptionIndex: uint32(v["reveal_index"].Uint), ContentHash: v["content_hash"].Text, Content: string(v["content"].Bytes), DeclaredParentCount: int(v["parent_count"].Uint), Eligibility: v["eligibility"].Text, Selection: v["selection"].Text, Reason: v["reason"].Text, Ownership: "unknown", DecodeState: v["decode_state"].Text}
	if v["has_district"].Bool {
		district := v["district"].Uint
		c.District = &district
	}
	return c, nil
}

func (s *nativeDistrictBitcoinState) PutOrdered(ctx context.Context, key recipeStateKey, value recipeOrderedValue) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c, err := s.decode(value)
	if err != nil {
		return err
	}
	switch key.Table {
	case "winners":
		if c.District == nil || key.Key != strconv.FormatUint(*c.District, 10) || c.Selection != "selected" || c.Eligibility != "eligible" {
			return fmt.Errorf("invalid native Bitcoin District winner identity")
		}
		if err = s.winners.put(bitmapTargetKey(*c.District, nil), c); err != nil {
			return err
		}
		s.winnerRefs = append(s.winnerRefs, c.Blocator)
	case "candidates":
		if key.Key != c.Blocator || s.seen[key.Key] || int64(c.TxIndex) < s.lastTransaction || int64(c.TxIndex) == s.lastTransaction && int64(c.InscriptionIndex) <= s.lastID {
			return fmt.Errorf("duplicate or out-of-order native Bitcoin District candidate")
		}
		s.seen[key.Key] = true
		s.lastTransaction, s.lastID = int64(c.TxIndex), int64(c.InscriptionIndex)
		physical := bitmapCandidateKey(c)
		if err = s.candidates.put(physical, c); err != nil {
			return err
		}
		if c.District != nil {
			if err = s.targets.put(bitmapTargetKey(*c.District, nil)+physical, c); err != nil {
				return err
			}
		}
		s.writes++
	default:
		return fmt.Errorf("undeclared native Bitcoin District table")
	}
	return nil
}

func (s *bitmapRunConsumer) applyDistrictBitcoinRecipe(ctx context.Context, block blockView, h bitmapDevelopmentHead, row bitmapDevelopmentBlock, winners, candidates, targets, blocks *ordinalTree) error {
	if err := nativeDistrictBitcoinCheckEquivalence(); err != nil {
		return err
	}
	if s.instance.ProfileHash != bitmapProfileHash(bitmapStandardProfile("district")) {
		return fmt.Errorf("native Bitcoin District requires its exact equivalent Standard profile")
	}
	// Reuse an independently owned cohort parse, never caller-edited decoded
	// transactions or a parser inventory. Missing raw integrity is a hard error.
	var source *recipeOrderedOwnedSource
	if prepared := runPrepared(ctx); prepared != nil && prepared.block.Height == block.Height && prepared.block.Hash == block.Hash {
		if prepared.orderedErr != nil {
			return prepared.orderedErr
		}
		source = prepared.orderedSource
	}
	if source == nil {
		var err error
		source, err = recipeOrderedSourceFromBlock(ctx, block)
		if err != nil {
			return err
		}
	}
	return s.applyDistrictBitcoinEvents(ctx, source.block, h, row, winners, candidates, targets, blocks, func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsWalkProjected(ctx, source.block, nativeDistrictBitcoinProjection, sink)
	})
}

// The separate stream boundary permits controlled policy vectors without
// weakening the public method's exact raw-block admission.
func (s *bitmapRunConsumer) applyDistrictBitcoinEvents(ctx context.Context, block blockView, h bitmapDevelopmentHead, row bitmapDevelopmentBlock, winners, candidates, targets, blocks *ordinalTree, source func(func(map[string]recipeOrderedValue) error) error) error {
	if err := nativeDistrictBitcoinCheckEquivalence(); err != nil {
		return err
	}
	p := nativeDistrictBitcoinProgram
	state := &nativeDistrictBitcoinState{bitmapRecipeState: &bitmapRecipeState{block: block, winners: winners, candidates: candidates, targets: targets, winnerRefs: []string{}, seen: map[string]bool{}}, lastTransaction: -1, lastID: -1}
	defer state.AbortOrdered()
	err := recipeOrderedExecuteStateStream(ctx, *p.ordered, state, func(sink func(map[string]recipeOrderedValue) error) error {
		return source(func(event map[string]recipeOrderedValue) error { state.event = event; return sink(event) })
	}, nil)
	if err != nil {
		return err
	}
	row.CandidateCount, row.WinnerBlocators = int(state.writes), append([]string{}, state.winnerRefs...)
	h.WinnerCount += uint64(len(state.winnerRefs))
	h.CandidateCount += state.writes
	h.LastBlock = row
	if err = blocks.put(fmt.Sprintf("%016x", block.Height), row); err != nil {
		return err
	}
	if err = s.lockProfileEvidence(ctx); err != nil {
		return err
	}
	roots, err := flushBitmapTrees([4]*ordinalTree{winners, candidates, targets, blocks})
	if err != nil {
		return err
	}
	h.WinnerRoot, h.CandidateRoot, h.TargetRoot, h.BlockRoot = roots[0], roots[1], roots[2], roots[3]
	return s.publish(ctx, h)
}
