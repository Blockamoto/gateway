package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
)

// These are complete ordinary programs: Bitcoin tokenization/inventory and
// Parcel selection are visible in each editable document. The point lookup
// binds the separately replayable ordinary V4 parent composition.
//
//go:embed recipes/protocols/bitmap-parcels-from-bitcoin-v4-retained-raw.json
var nativeParcelBitcoinRawJSON []byte

//go:embed recipes/protocols/bitmap-parcels-from-bitcoin-v4-tx-locators.json
var nativeParcelBitcoinLocatorJSON []byte

//go:embed recipes/protocols/bitmap-parcels-from-bitcoin-v4-txio-links.json
var nativeParcelBitcoinTXIOJSON []byte

const nativeParcelBitcoinAdapterProfile = "gateway-native-parcel-bitcoin-proposals-v4"
const nativeParcelBitcoinPhysicalProfile = "gateway-bitmap-blocator-cow-parcel-v4"
// The first public recipe format nests documents under gateway.recipe. That
// changes the parent policy's pinned template bytes and the three lookup
// fingerprints, while the audited executable value tokens remain unchanged.
const nativeParcelBitcoinEquivalentSemantic = "ee6e43f755fd825c643891a17a7ab13702a5eca2916cdb82ab670c7c0f1d2713"

var nativeParcelBitcoinOnce sync.Once
var nativeParcelBitcoinPrograms map[string]*recipeProgram
var nativeParcelBitcoinProjections map[string]recipeEventProjection
var nativeParcelBitcoinSemantic string
var nativeParcelBitcoinError error

func nativeParcelBitcoinRecipeBytes(provider string) []byte {
	switch provider {
	case "retained-raw":
		return nativeParcelBitcoinRawJSON
	case "tx-locators":
		return nativeParcelBitcoinLocatorJSON
	case "txio-links":
		return nativeParcelBitcoinTXIOJSON
	}
	return nil
}

func nativeParcelBitcoinRecipe(provider string) (*recipeProgram, error) {
	nativeParcelBitcoinOnce.Do(func() {
		nativeParcelBitcoinPrograms = map[string]*recipeProgram{}
		nativeParcelBitcoinProjections = map[string]recipeEventProjection{}
		programs := []struct{ Provider, Program string }{}
		bindings := recipeInscriptionParentLookupBindings080()
		for _, route := range []string{"retained-raw", "tx-locators", "txio-links"} {
			d, err := parseRecipe(nativeParcelBitcoinRecipeBytes(route))
			var p *recipeProgram
			if err == nil {
				p, err = compileRecipe(d)
			}
			if err != nil {
				nativeParcelBitcoinError = err
				return
			}
			if d.Source != recipeBitcoinEventsSource || d.ExecutionProfile != recipeOrderedStreamingProfile || d.Storage != recipeTablesStorage || d.Origin != bitmapDevelopmentStart || len(d.Dependencies) != 1 || d.Dependencies[0].Instance != bitmapStandardDistrictID || len(d.Lookups) != 3 || len(d.Tables) != 3 {
				nativeParcelBitcoinError = fmt.Errorf("native V4 Parcel program has an unexpected source/storage contract")
				return
			}
			bound := false
			for _, binding := range bindings {
				binding.Name = "parent_replay"
				if binding.Provider == route && d.Lookups[2] == binding {
					bound = true
				}
			}
			if !bound {
				nativeParcelBitcoinError = fmt.Errorf("native V4 Parcel parent lookup is not bound to its ordinary policy")
				return
			}
			nativeParcelBitcoinPrograms[route] = p
			nativeParcelBitcoinProjections[route] = recipeBitcoinEventsProjection(*p.ordered, "kind", "coinbase", "tx_index")
			programs = append(programs, struct{ Provider, Program string }{route, p.semanticHash()})
		}
		profile, err := bitmapReplayParcelV4Profile()
		if err != nil {
			nativeParcelBitcoinError = err
			return
		}
		nativeParcelBitcoinSemantic = indexDigest(struct {
			Source, Verifier, Adapter, Physical, Profile string
			Programs                                     []struct{ Provider, Program string }
		}{recipeBitcoinEventsProfile, recipeVerifiedBlockParserProfile, nativeParcelBitcoinAdapterProfile, nativeParcelBitcoinPhysicalProfile, bitmapProfileHash(profile), programs})
	})
	if nativeParcelBitcoinError != nil {
		return nil, nativeParcelBitcoinError
	}
	p := nativeParcelBitcoinPrograms[provider]
	if p == nil {
		return nil, fmt.Errorf("explicit native V4 Parcel provider required")
	}
	return p, nil
}

func nativeParcelBitcoinCheckEquivalence() error {
	if _, err := nativeParcelBitcoinRecipe("retained-raw"); err != nil {
		return err
	}
	if nativeParcelBitcoinSemantic != nativeParcelBitcoinEquivalentSemantic {
		return fmt.Errorf("native V4 Parcel source/program/codec changed; explicit equivalence review required (actual %s)", nativeParcelBitcoinSemantic)
	}
	return nil
}

// The full pinned program supplies proposals. This codec checks schema,
// current raw-input coordinates and native storage constraints, without a
// second parser inventory or a caller-supplied parser authority.
type nativeParcelBitcoinState struct {
	*recipeParcelState
	event             map[string]recipeOrderedValue
	parentAuthorities map[string]nativeParcelParentAuthority080
}

func (s *nativeParcelBitcoinState) selectCurrent(ref string) error {
	position, ok := parseBODCoordinate(ref)
	if s.closed || !ok || !bitmapValidInscriptionBlocator(ref) || position.Height != s.block.Height || position.TxIndex <= 0 || position.TxIndex >= len(s.block.Transactions) || s.event["kind"].Text != "input" || s.event["coinbase"].Bool || uint64(position.TxIndex) != s.event["tx_index"].Uint {
		return fmt.Errorf("native V4 Parcel proposal differs from its current raw input")
	}
	if ref != s.current {
		if previous, ok := parseBODCoordinate(s.current); ok && (position.TxIndex < previous.TxIndex || position.TxIndex == previous.TxIndex && position.InscriptionIndex <= previous.InscriptionIndex) {
			return fmt.Errorf("out-of-order native V4 Parcel proposal")
		}
		s.current = ref
		// Parent transport needs only the child locator. The V4 pipeline derives
		// its own complete inventory from owned raw; this is never a receipt.
		s.occurrences = map[string]inscriptionOccurrence{ref: {ID: fmt.Sprintf("%si%d", s.block.Transactions[position.TxIndex].TxID, position.InscriptionIndex), TxIndex: position.TxIndex, Index: uint32(position.InscriptionIndex)}}
	}
	return nil
}

func (s *nativeParcelBitcoinState) decode(value recipeOrderedValue) (bitmapDevelopmentCandidate, error) {
	fail := func() (bitmapDevelopmentCandidate, error) {
		return bitmapDevelopmentCandidate{}, fmt.Errorf("native V4 Parcel proposal differs from its bound schema")
	}
	if value.Kind != "object" || len(value.Object) != 23 {
		return fail()
	}
	v := value.Object
	for _, name := range []string{"kind", "ownership", "ref", "block", "content_hash", "decode_state", "eligibility", "selection", "reason", "parent_ref"} {
		if v[name].Kind != "text" {
			return fail()
		}
	}
	for _, name := range []string{"height", "tx_index", "reveal_index", "parent_count", "district", "transaction"} {
		if v[name].Kind != "uint" {
			return fail()
		}
	}
	for _, name := range []string{"has_district", "has_transaction", "syntax_valid", "selected_parent_declared"} {
		if v[name].Kind != "bool" {
			return fail()
		}
	}
	if v["content"].Kind != "bytes" || v["provenance"].Kind != "bytes" || v["unresolved_dependencies"].Kind != "list" || v["unresolved_dependencies"].List == nil || v["kind"].Text != "parcel" || v["ownership"].Text != "unknown" || v["block"].Text != s.block.Hash || v["height"].Uint != uint64(s.block.Height) || v["tx_index"].Uint != s.event["tx_index"].Uint || v["reveal_index"].Uint > uint64(^uint32(0)) || v["parent_count"].Uint > inscriptionMaxPayloadItems || !validHash(v["content_hash"].Text) {
		return fail()
	}
	if v["ref"].Text != inscriptionCoordinate(uint32(v["tx_index"].Uint), uint32(v["reveal_index"].Uint), s.block.Height) || len(v["content"].Bytes) > 128 || len(v["content"].Bytes) > 0 && recipeStoreHash(v["content"].Bytes) != v["content_hash"].Text || !v["has_district"].Bool && v["district"].Uint != 0 || !v["has_transaction"].Bool && v["transaction"].Uint != 0 {
		return fail()
	}
	if v["decode_state"].Text != "pass" && v["decode_state"].Text != "fail" || v["eligibility"].Text != "eligible" && v["eligibility"].Text != "ineligible" && v["eligibility"].Text != "unresolved" || v["selection"].Text != "selected" && v["selection"].Text != "not-selected" {
		return fail()
	}
	if err := s.selectCurrent(v["ref"].Text); err != nil {
		return bitmapDevelopmentCandidate{}, err
	}
	c := bitmapDevelopmentCandidate{ID: s.occurrences[s.current].ID, Blocator: s.current, Kind: "parcel", RevealCoordinate: s.current, RevealHeight: s.block.Height, RevealHash: s.block.Hash, TxIndex: int(v["tx_index"].Uint), InscriptionIndex: uint32(v["reveal_index"].Uint), ContentHash: v["content_hash"].Text, Content: string(v["content"].Bytes), DeclaredParentCount: int(v["parent_count"].Uint), Eligibility: v["eligibility"].Text, Selection: v["selection"].Text, Reason: v["reason"].Text, Ownership: "unknown", DecodeState: v["decode_state"].Text, SelectedParentDeclared: v["selected_parent_declared"].Bool}
	if v["has_district"].Bool {
		n := v["district"].Uint
		c.District = &n
	}
	if v["has_transaction"].Bool {
		n := v["transaction"].Uint
		c.Transaction = &n
	}
	if v["parent_ref"].Text != "" {
		if !bitmapValidInscriptionBlocator(v["parent_ref"].Text) {
			return fail()
		}
		c.ParentBlocators = []string{v["parent_ref"].Text}
	}
	if len(v["provenance"].Bytes) > 0 {
		var proof bitmapParentProof
		if json.Unmarshal(v["provenance"].Bytes, &proof) != nil || proof.ReplayVersion != 4 || proof.ChildBlocator != c.Blocator || proof.ChildBlockHash != c.RevealHash || proof.ParentBlocator != v["parent_ref"].Text {
			return fail()
		}
		c.Provenance = &proof
	}
	for _, dep := range v["unresolved_dependencies"].List {
		if dep.Kind != "text" {
			return fail()
		}
		c.UnresolvedDependencies = append(c.UnresolvedDependencies, dep.Text)
	}
	return c, nil
}

func (s *nativeParcelBitcoinState) PutOrdered(ctx context.Context, key recipeStateKey, value recipeOrderedValue) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if key.Table == "evaluation" {
		if err := s.selectCurrent(key.Key); err != nil {
			return err
		}
		return s.recipeParcelState.PutOrdered(ctx, key, value)
	}
	c, err := s.decode(value)
	if err != nil {
		return err
	}
	switch key.Table {
	case "candidates":
		if key.Key != s.current {
			return fmt.Errorf("native V4 Parcel candidate key differs")
		}
		if _, have := s.staged[key.Key]; !have {
			s.order = append(s.order, key.Key)
		}
		s.staged[key.Key] = c
		return nil
	case "winners":
		district, tx, err := recipeParcelWinnerKey(key.Key)
		if err != nil {
			return err
		}
		if c.District == nil || c.Transaction == nil || district != *c.District || tx != *c.Transaction || c.Selection != "selected" || c.Eligibility != "eligible" {
			return fmt.Errorf("native V4 Parcel winner key/status differs")
		}
		c.RuleResults = bitmapRuleAudits(s.s.instance.Profile, c)
		if err = s.winners.put(bitmapTargetKey(district, &tx), c); err != nil {
			return err
		}
		s.winnerRefs = append(s.winnerRefs, c.Blocator)
		return nil
	}
	return fmt.Errorf("undeclared native V4 Parcel mutation")
}

func (s *nativeParcelBitcoinState) DeleteOrdered(ctx context.Context, key recipeStateKey) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.selectCurrent(key.Key); err != nil {
		return err
	}
	return s.recipeParcelState.DeleteOrdered(ctx, key)
}

func (s *bitmapRunConsumer) applyParcelBitcoinRecipe(ctx context.Context, block blockView, h bitmapDevelopmentHead, row bitmapDevelopmentBlock, winners, candidates, targets, blocks *ordinalTree) error {
	if err := nativeParcelBitcoinCheckEquivalence(); err != nil {
		return err
	}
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
	provider := s.parcelRecipeProvider
	if provider == "" {
		provider = "retained-raw"
	}
	return s.applyParcelBitcoinEvents(ctx, source.block, h, row, winners, candidates, targets, blocks, func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsWalkProjected(ctx, source.block, nativeParcelBitcoinProjections[provider], sink)
	})
}

// Controlled stream tests use this boundary; public callers must own raw bytes.
func (s *bitmapRunConsumer) applyParcelBitcoinEvents(ctx context.Context, block blockView, h bitmapDevelopmentHead, row bitmapDevelopmentBlock, winners, candidates, targets, blocks *ordinalTree, source func(func(map[string]recipeOrderedValue) error) error) error {
	if err := nativeParcelBitcoinCheckEquivalence(); err != nil {
		return err
	}
	provider := s.parcelRecipeProvider
	if provider == "" {
		provider = "retained-raw"
	}
	p, err := nativeParcelBitcoinRecipe(provider)
	if err != nil {
		return err
	}
	native, ok := bitmapCanonicalInstance(bitmapReplayParcelID)
	if !ok || s.id != bitmapReplayParcelID || s.instance.ProfileHash != native.ProfileHash {
		return fmt.Errorf("native V4 Parcel requires its exact ordinary policy profile")
	}
	r := &recipeParcelState{s: s, block: block, program: p, occurrences: map[string]inscriptionOccurrence{}, identities: map[string]bitmapDevelopmentCandidate{}, winners: winners, candidates: candidates, targets: targets, staged: map[string]bitmapDevelopmentCandidate{}, order: []string{}, winnerRefs: []string{}, hints: map[string]recipeParcelHint{}}
	state := &nativeParcelBitcoinState{recipeParcelState: r}
	defer state.AbortOrdered()
	err = recipeOrderedExecuteStateStream(ctx, *p.ordered, state, func(sink func(map[string]recipeOrderedValue) error) error {
		return source(func(event map[string]recipeOrderedValue) error { state.event = event; return sink(event) })
	}, nil)
	if err != nil {
		if hint, have := r.hints[r.current]; have && errors.Is(err, errRecipeDependencyUnavailable) {
			note := hint.Note
			if hint.AppendError {
				note += err.Error()
			}
			return s.pending(ctx, block, nil, note)
		}
		return err
	}
	for _, ref := range r.order {
		c := r.staged[ref]
		c.RuleResults = bitmapRuleAudits(s.instance.Profile, c)
		key := bitmapCandidateKey(c)
		if err = candidates.put(key, c); err != nil {
			return err
		}
		if c.District != nil {
			if err = targets.put(bitmapTargetKey(*c.District, c.Transaction)+key, c); err != nil {
				return err
			}
		}
	}
	row.CandidateCount, row.WinnerBlocators = len(r.order), append([]string{}, r.winnerRefs...)
	h.WinnerCount += uint64(len(r.winnerRefs))
	h.CandidateCount += uint64(len(r.order))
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
	return s.publish(state.publicationContext(ctx), h)
}
