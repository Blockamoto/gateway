package main

// Versioned, nonpublishing composition for v4 parent evidence. Every protocol
// decision is derived by a pinned ordinary graph. The pipeline owns source,
// identifier/coordinate codecs, stage wiring and final selected-anchor fences.
import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const ordParentPipelineProfile080 = "gateway-ordinary-parent-pipeline-v4"
const ordParentPipelineInventoryJSONSHA256080 = "c529d5ddf40b3c9334753d664e88b67519be92cfc7c7b0145082827b625e24ee"

type ordParentPipelineInventoryBinding080 struct {
	Bundle, JSONSHA256, ProgramSemanticHash, Adapter, Parser, Reference string
}

type ordParentPipelineEndpoint080 struct {
	Reference                                        inscriptionParentReplayReference
	RawSHA256, InventoryDigest, OccurrenceDigest     string
	TxID, WTxID, ScriptSHA256, ContentSHA256         string
	InputIndex, EnvelopeIndex, WitnessScriptIndex    int
	ScriptOffset                                     int
	Pushnum, Stutter, Duplicate, Incomplete, Unbound bool
	HasPointer                                       bool
	Pointer                                          uint64
	ParserFlags                                      []string
	Verification                                     verificationView
}

type ordParentPipelineOutcome080 struct {
	State, Reason string
	Vin           int
	Point         satlinePoint
}

type ordParentPipelineBinding080 struct {
	Profile, PolicyFingerprint, Provider, Mode                                    string
	SourceProfile, VerifierProfile, IdentityCodec, ExecutionProfile, OrdReference string
	Inventory                                                                     ordParentPipelineInventoryBinding080
	InputLookup, ChainLookup                                                      recipeSourceLookup
	Parent, Child                                                                 ordParentPipelineEndpoint080
	DeclarationRequest                                                            nativeOrdSameTransactionBitcoinRequest
	Declaration                                                                   nativeOrdSameTransactionBitcoinDecision
	PlacementRequest                                                              nativeOrdPlacementBitcoinRequest
	Placement                                                                     inscriptionInitialPlacement
	OriginRequest                                                                 nativeOrdFeeOriginBitcoinRequest
	Origin                                                                        nativeOrdFeeOriginBitcoinResult
	ControllerRequest                                                             nativeOrdParentControllerRequest
	Outcome                                                                       ordParentPipelineOutcome080
	Anchors                                                                       []recipeTablePointEvidence
}

type ordParentPipelineResult080 struct {
	State, Reason string
	Vin           int
	Point         satlinePoint
	Binding       ordParentPipelineBinding080
}

// This policy fingerprint is independent of endpoints, supplied evidence and
// per-request outputs. Lookup semantics can bind it without inventing a recipe
// revision or granting authority to a caller-supplied Start/Placement digest.
func nativeOrdParentPipelinePolicyFingerprint080() (string, error) {
	for _, template := range []struct {
		data     []byte
		expected string
	}{
		{nativeInventoryBitcoinJSON, ordParentPipelineInventoryJSONSHA256080},
		{nativeOrdSameTransactionBitcoinJSON, nativeOrdSameTransactionBitcoinTemplateSHA256},
		{nativeOrdPlacementBitcoinJSON, nativeOrdPlacementBitcoinTemplateSHA256},
		{nativeOrdFeeOriginBitcoinJSON, nativeOrdFeeOriginBitcoinTemplateSHA256},
		{nativeOrdParentControllerJSON, nativeOrdParentControllerTemplateSHA256},
	} {
		if recipeStoreHash(template.data) != template.expected {
			return "", fmt.Errorf("ordinary parent pipeline template changed")
		}
	}
	return indexDigest(struct {
		Profile, InventoryBundle, InventoryJSON, InventoryAdapter, InventoryParser, InventoryReference string
		Source, Verifier, Codec, Execution, Reference, Declaration, Placement, Origin, Controller      string
		DeclarationProfile, PlacementProfile, OriginProfile, ControllerProfile                         string
		Input                                                                                          recipeSourceLookup
		Chain                                                                                          []recipeSourceLookup
	}{ordParentPipelineProfile080, nativeInventoryBitcoinCandidateSemantic, ordParentPipelineInventoryJSONSHA256080, nativeInventoryBitcoinAdapterProfile, inscriptionParserProfile, inscriptionReferenceCommit,
		recipeBitcoinEventsProfile, recipeVerifiedBlockParserProfile, nativeOrdSameTransactionIdentityCodec, recipeOrderedStreamingProfile, ordParentReference,
		nativeOrdSameTransactionBitcoinTemplateSHA256, nativeOrdPlacementBitcoinTemplateSHA256, nativeOrdFeeOriginBitcoinTemplateSHA256, nativeOrdParentControllerTemplateSHA256,
		nativeOrdSameTransactionBitcoinRequestProfile, nativeOrdPlacementBitcoinSelectionProfile, nativeOrdFeeOriginBitcoinRequestProfile, nativeOrdParentControllerSelectionProfile,
		recipeInputValueLookupBinding(), recipeChainEvidenceLookupBindings()}), nil
}

func ordParentPipelineLookup080(provider string) (recipeSourceLookup, error) {
	for _, lookup := range recipeChainEvidenceLookupBindings() {
		if lookup.Provider == provider {
			return lookup, nil
		}
	}
	return recipeSourceLookup{}, fmt.Errorf("unsupported ordinary parent evidence provider")
}

// Cheap version/source/template checks precede expensive detached replay. Full
// request/output equality is established by executing the pipeline again, not
// by treating these well-formed hashes as proof of their stated computation.
func nativeOrdParentPipelineCheckBinding(b ordParentPipelineBinding080) error {
	if err := nativeInventoryBitcoinCheckEquivalence(); err != nil {
		return err
	}
	fingerprint, err := nativeOrdParentPipelinePolicyFingerprint080()
	if err != nil {
		return err
	}
	lookup, err := ordParentPipelineLookup080(b.Provider)
	if err != nil {
		return err
	}
	if b.Profile != ordParentPipelineProfile080 || b.PolicyFingerprint != fingerprint || b.SourceProfile != recipeBitcoinEventsProfile || b.VerifierProfile != recipeVerifiedBlockParserProfile || b.IdentityCodec != nativeOrdSameTransactionIdentityCodec || b.ExecutionProfile != recipeOrderedStreamingProfile || b.OrdReference != ordParentReference || b.InputLookup != recipeInputValueLookupBinding() || b.ChainLookup != lookup || b.Inventory != (ordParentPipelineInventoryBinding080{nativeInventoryBitcoinSemantic, recipeStoreHash(nativeInventoryBitcoinJSON), nativeInventoryBitcoinProgram.semanticHash(), nativeInventoryBitcoinAdapterProfile, inscriptionParserProfile, inscriptionReferenceCommit}) {
		return fmt.Errorf("ordinary parent pipeline policy/source binding changed")
	}
	if b.DeclarationRequest.TemplateJSONSHA256 != nativeOrdSameTransactionBitcoinTemplateSHA256 || b.DeclarationRequest.Profile != nativeOrdSameTransactionBitcoinRequestProfile || b.DeclarationRequest.SourceProfile != recipeBitcoinEventsProfile || b.DeclarationRequest.VerifierProfile != recipeVerifiedBlockParserProfile || b.DeclarationRequest.IdentityCodec != nativeOrdSameTransactionIdentityCodec || !recipeStoreHashValid(b.DeclarationRequest.SpecializedSemanticHash) || !recipeStoreHashValid(b.DeclarationRequest.SpecializedJSONSHA256) {
		return fmt.Errorf("ordinary parent declaration binding changed")
	}
	parent, child := b.Parent.Reference, b.Child.Reference
	d := b.DeclarationRequest
	if d.ParentID != parent.ID || d.ChildID != child.ID || d.ChildTxID != b.Child.TxID || d.ChildIndex != int(child.Index) || d.TxIndex != child.TxIndex || d.ChildHeight != child.Height || d.Height != child.Height || d.BlockHash != child.BlockHash || d.ParentHeightPresent || d.ParentHeight != 0 || b.Declaration.DeclarationError != "" || b.Declaration.AdmissionState != "" || b.Declaration.AdmissionReason != "" || b.Declaration.Relationship.Reference != ordParentReference {
		return fmt.Errorf("ordinary parent declaration endpoint binding changed")
	}
	switch b.Mode {
	case "same_transaction":
		if parent.Height != child.Height || parent.BlockHash != child.BlockHash || parent.TxIndex != child.TxIndex || b.Parent.TxID != b.Child.TxID || b.PlacementRequest != (nativeOrdPlacementBitcoinRequest{}) || b.Placement != (inscriptionInitialPlacement{}) || b.OriginRequest != (nativeOrdFeeOriginBitcoinRequest{}) || b.Origin != (nativeOrdFeeOriginBitcoinResult{}) || b.ControllerRequest != (nativeOrdParentControllerRequest{}) {
			return fmt.Errorf("unexpected movement stages in same-transaction binding")
		}
		if b.Outcome != (ordParentPipelineOutcome080{State: b.Declaration.Relationship.State, Reason: b.Declaration.Relationship.Reason, Vin: -1}) {
			return fmt.Errorf("ordinary parent same-transaction output changed")
		}
	case "cross_transaction":
		if b.PlacementRequest.TemplateJSONSHA256 != nativeOrdPlacementBitcoinTemplateSHA256 || b.PlacementRequest.Profile != nativeOrdPlacementBitcoinSelectionProfile || b.PlacementRequest.IdentityCodec != nativeOrdSameTransactionIdentityCodec || b.OriginRequest.TemplateJSONSHA256 != nativeOrdFeeOriginBitcoinTemplateSHA256 || b.OriginRequest.Profile != nativeOrdFeeOriginBitcoinRequestProfile || b.OriginRequest.SourceProfile != recipeBitcoinEventsProfile || b.OriginRequest.VerifierProfile != recipeVerifiedBlockParserProfile || b.ControllerRequest.TemplateJSONSHA256 != nativeOrdParentControllerTemplateSHA256 || b.ControllerRequest.Profile != nativeOrdParentControllerSelectionProfile || b.ControllerRequest.Provider != b.Provider {
			return fmt.Errorf("ordinary parent movement stage binding changed")
		}
		p, o, c := b.PlacementRequest, b.OriginRequest, b.ControllerRequest
		if b.Parent.TxID == b.Child.TxID || p.CanonicalID != parent.ID || p.Height != parent.Height || p.BlockHash != parent.BlockHash || p.TxIndex != parent.TxIndex || o.Height != parent.Height || o.BlockHash != parent.BlockHash || o.TxIndex != parent.TxIndex || o.TxID != b.Parent.TxID || o.TxCount <= o.TxIndex || o.Placement != b.Placement || c.Start != b.Origin.Point || c.Height != child.Height || c.BlockHash != child.BlockHash || c.ChildTxIndex != child.TxIndex || c.ChildTxID != b.Child.TxID {
			return fmt.Errorf("ordinary parent movement stage wiring changed")
		}
		for _, hash := range []string{p.SpecializedSemanticHash, p.SpecializedJSONSHA256, o.SpecializedSemanticHash, o.SpecializedJSONSHA256, c.SpecializedSemanticHash, c.SpecializedJSONSHA256} {
			if !recipeStoreHashValid(hash) {
				return fmt.Errorf("ordinary parent movement stage identity changed")
			}
		}
	default:
		return fmt.Errorf("unsupported ordinary parent pipeline mode")
	}
	for _, endpoint := range []ordParentPipelineEndpoint080{b.Parent, b.Child} {
		if err := ordParentPipelineReference080(endpoint.Reference); err != nil {
			return err
		}
		txid, _, _ := inscriptionParts(endpoint.Reference.ID)
		if endpoint.TxID != txid || !recipeStoreHashValid(endpoint.RawSHA256) || !recipeStoreHashValid(endpoint.InventoryDigest) || !recipeStoreHashValid(endpoint.OccurrenceDigest) || !endpoint.Verification.WitnessCommitment || !endpoint.Verification.HeaderChainMatch {
			return fmt.Errorf("ordinary parent endpoint evidence binding changed")
		}
	}
	last := int64(-1)
	endpoints := map[int64]string{parent.Height: parent.BlockHash, child.Height: child.BlockHash}
	for _, anchor := range b.Anchors {
		if anchor.Height <= last || !validHash(anchor.BlockHash) || anchor.BlockHash != strings.ToLower(anchor.BlockHash) {
			return fmt.Errorf("ordinary parent anchor binding changed")
		}
		last = anchor.Height
		if endpoints[anchor.Height] == anchor.BlockHash {
			delete(endpoints, anchor.Height)
		}
	}
	if len(endpoints) != 0 {
		return fmt.Errorf("ordinary parent endpoint anchors missing")
	}
	return nil
}

func ordParentPipelineReference080(ref inscriptionParentReplayReference) error {
	txid, index, err := inscriptionParts(ref.ID)
	if err != nil || ref.ID != txid+"i"+strconv.Itoa(index) || ref.Index != uint32(index) || ref.TxIndex < 0 || ref.Height < 0 || !validHash(ref.BlockHash) || ref.BlockHash != strings.ToLower(ref.BlockHash) || ref.Ref != inscriptionCoordinate(uint32(ref.TxIndex), ref.Index, ref.Height) {
		return fmt.Errorf("canonical authenticated parent endpoint reference required")
	}
	return nil
}

func ordParentPipelineEndpoint080From(ref inscriptionParentReplayReference, source *recipeOrderedOwnedSource, inventory inscriptionBlockResult) (ordParentPipelineEndpoint080, inscriptionOccurrence, error) {
	var empty ordParentPipelineEndpoint080
	if err := ordParentPipelineReference080(ref); err != nil {
		return empty, inscriptionOccurrence{}, err
	}
	if source.block.Height != ref.Height || source.block.Hash != ref.BlockHash || ref.TxIndex >= len(source.block.Transactions) {
		return empty, inscriptionOccurrence{}, fmt.Errorf("authenticated parent endpoint coordinates changed")
	}
	for _, occurrence := range inventory.Occurrences {
		if occurrence.ID != ref.ID {
			continue
		}
		if occurrence.TxIndex != ref.TxIndex || occurrence.Index != ref.Index || occurrence.TxID != source.block.Transactions[ref.TxIndex].TxID {
			return empty, inscriptionOccurrence{}, fmt.Errorf("authenticated parent endpoint identity changed")
		}
		pointer := uint64(0)
		if occurrence.Envelope.Pointer != nil {
			pointer = *occurrence.Envelope.Pointer
		}
		return ordParentPipelineEndpoint080{Reference: ref, RawSHA256: recipeStoreHash(source.block.verifiedRaw), InventoryDigest: inscriptionInventoryDigest(inventory), OccurrenceDigest: indexDigest(occurrence),
			TxID: occurrence.TxID, WTxID: occurrence.WTxID, ScriptSHA256: occurrence.ScriptSHA256, ContentSHA256: occurrence.ContentSHA256,
			InputIndex: occurrence.InputIndex, EnvelopeIndex: occurrence.EnvelopeIndex, WitnessScriptIndex: occurrence.WitnessScriptIndex, ScriptOffset: occurrence.ScriptOffset,
			Pushnum: occurrence.Envelope.Pushnum, Stutter: occurrence.Envelope.Stutter, Duplicate: occurrence.Envelope.Duplicate, Incomplete: occurrence.Envelope.Incomplete, Unbound: occurrence.Envelope.Unbound,
			HasPointer: occurrence.Envelope.Pointer != nil, Pointer: pointer, ParserFlags: append([]string(nil), occurrence.ParserFlags...), Verification: occurrence.Verification}, occurrence, nil
	}
	return empty, inscriptionOccurrence{}, fmt.Errorf("inscription absent from authenticated witness")
}

// Captured evidence may include prefetched blocks not consumed by a graph.
// Fence them too, but do not add incidental provider acquisitions to the stable
// per-request transcript. A v4 wrapper can expose its captured anchors here.
func ordParentPipelineCapturedAnchors080(backend satlineBackend) []recipeTablePointEvidence {
	if b, ok := backend.(interface {
		OrdParentPipelineAnchors080() []recipeTablePointEvidence
	}); ok {
		return b.OrdParentPipelineAnchors080()
	}
	var blocks map[int64]blockView
	switch b := backend.(type) {
	case *parcelCaptureBackend079:
		blocks = b.blocks
	case *parcelReplayBackend079:
		blocks = b.blocks
	}
	var anchors []recipeTablePointEvidence
	for height, block := range blocks {
		anchors = append(anchors, recipeTablePointEvidence{Height: height, BlockHash: block.Hash})
	}
	return anchors
}

func runOrdParentPipeline080(ctx context.Context, backend satlineBackend, hashAt func(int64) (string, error), parentBlock, childBlock blockView, parent, child inscriptionParentReplayReference, provider string) (ordParentPipelineResult080, error) {
	empty := ordParentPipelineResult080{Vin: -1}
	if ctx == nil || backend == nil || hashAt == nil {
		return empty, fmt.Errorf("ordinary parent pipeline context and checked source required")
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if err := nativeInventoryBitcoinCheckEquivalence(); err != nil {
		return empty, err
	}
	fingerprint, err := nativeOrdParentPipelinePolicyFingerprint080()
	if err != nil {
		return empty, err
	}
	lookup, err := ordParentPipelineLookup080(provider)
	if err != nil {
		return empty, err
	}
	for _, ref := range []inscriptionParentReplayReference{parent, child} {
		if err := ordParentPipelineReference080(ref); err != nil {
			return empty, err
		}
	}
	anchors := map[int64]string{}
	selected := func(height int64, want string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		actual, err := hashAt(height)
		if err != nil {
			return err
		}
		if !validHash(actual) || actual != want {
			return fmt.Errorf("ordinary parent source at height %d changed selected chain", height)
		}
		if previous := anchors[height]; previous != "" && previous != want {
			return fmt.Errorf("ordinary parent source has conflicting anchors")
		}
		anchors[height] = want
		return ctx.Err()
	}
	sources := map[int64]*recipeOrderedOwnedSource{}
	inventories := map[int64]inscriptionBlockResult{}
	for _, endpoint := range []struct {
		block blockView
		ref   inscriptionParentReplayReference
	}{{parentBlock, parent}, {childBlock, child}} {
		if endpoint.block.Height != endpoint.ref.Height || endpoint.block.Hash != endpoint.ref.BlockHash {
			return empty, fmt.Errorf("ordinary parent supplied endpoint block changed")
		}
		if err := selected(endpoint.ref.Height, endpoint.ref.BlockHash); err != nil {
			return empty, err
		}
		source, err := recipeOrderedSourceFromBlock(ctx, endpoint.block)
		if err != nil {
			return empty, err
		}
		if existing := sources[endpoint.ref.Height]; existing != nil {
			if existing.block.Hash != endpoint.ref.BlockHash || recipeStoreHash(existing.block.verifiedRaw) != recipeStoreHash(source.block.verifiedRaw) {
				return empty, fmt.Errorf("ordinary parent endpoint block conflict")
			}
			continue
		}
		// The exact selected hash was checked above; never copy mutable caller
		// verification/numbering flags into this independently parsed inventory.
		source.block.Verification.HeaderChainMatch = true
		if !source.block.Verification.WitnessCommitment {
			return empty, fmt.Errorf("authenticated parent and child reveals required")
		}
		inventory, err := nativeInventoryBitcoinCollect(ctx, source.block, func(yield func(map[string]recipeOrderedValue) error) error {
			return recipeBitcoinEventsWalkProjected(ctx, source.block, nativeInventoryBitcoinProjection, yield)
		})
		if err != nil {
			return empty, err
		}
		sources[endpoint.ref.Height], inventories[endpoint.ref.Height] = source, inventory
	}
	parentSource, childSource := sources[parent.Height], sources[child.Height]
	parentEndpoint, _, err := ordParentPipelineEndpoint080From(parent, parentSource, inventories[parent.Height])
	if err != nil {
		return empty, err
	}
	childEndpoint, childOccurrence, err := ordParentPipelineEndpoint080From(child, childSource, inventories[child.Height])
	if err != nil {
		return empty, err
	}
	binding := ordParentPipelineBinding080{Profile: ordParentPipelineProfile080, PolicyFingerprint: fingerprint, Provider: provider, SourceProfile: recipeBitcoinEventsProfile, VerifierProfile: recipeVerifiedBlockParserProfile, IdentityCodec: nativeOrdSameTransactionIdentityCodec, ExecutionProfile: recipeOrderedStreamingProfile, OrdReference: ordParentReference,
		Inventory: ordParentPipelineInventoryBinding080{nativeInventoryBitcoinSemantic, recipeStoreHash(nativeInventoryBitcoinJSON), nativeInventoryBitcoinProgram.semanticHash(), nativeInventoryBitcoinAdapterProfile, inscriptionParserProfile, inscriptionReferenceCommit}, InputLookup: recipeInputValueLookupBinding(), ChainLookup: lookup, Parent: parentEndpoint, Child: childEndpoint}
	childRecord := ordRecord{ID: childOccurrence.ID, TxID: childOccurrence.TxID, Index: int(childOccurrence.Index), Height: childOccurrence.BlockHeight}
	declarationProgram, declarationRequest, err := nativeOrdSameTransactionBitcoinSpecialize(childRecord, parent.ID, child.Height, child.BlockHash, child.TxIndex)
	if err != nil {
		return empty, err
	}
	declaration, err := nativeOrdSameTransactionBitcoinRunDecision(ctx, declarationProgram, declarationRequest, func(yield func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsWalkProjected(ctx, childSource.block, recipeBitcoinEventsProjection(*declarationProgram.ordered), yield)
	})
	if err != nil {
		return empty, err
	}
	if declaration.DeclarationError != "" {
		return empty, fmt.Errorf("%s", declaration.DeclarationError)
	}
	binding.DeclarationRequest, binding.Declaration = declarationRequest, declaration
	outcome := ordParentPipelineOutcome080{Vin: -1}
	var transport *recipeChainEvidenceTransport
	if parentEndpoint.TxID == childEndpoint.TxID {
		binding.Mode = "same_transaction"
		outcome.State, outcome.Reason = declaration.Relationship.State, declaration.Relationship.Reason
	} else {
		binding.Mode = "cross_transaction"
		resolver := newSatlineResolver(backend)
		resolver.ctx = ctx
		for _, source := range sources {
			resolver.cacheBlock(source.block)
		}
		transport, err = newRecipeChainEvidenceTransport(ctx, resolver, hashAt, child.Height, child.BlockHash)
		if err != nil {
			return empty, err
		}
		amount := func(tx, vin int) (uint64, error) {
			// Coordinates address the SAME privately owned raw transaction used
			// by placement/origin. Transport derives its prevout from those bytes.
			if tx < 0 || tx >= len(parentSource.block.Transactions) || vin < 0 || vin >= len(parentSource.block.Transactions[tx].Inputs) {
				return 0, fmt.Errorf("ordinary parent checked input coordinate unavailable")
			}
			value, err := transport.Read(ctx, fmt.Sprintf("value/%d/%s/%d/%d", parent.Height, parent.BlockHash, tx, vin))
			if err != nil {
				return 0, err
			}
			if value.Kind != "object" || value.Object["ok"].Kind != "bool" || !value.Object["ok"].Bool {
				return 0, fmt.Errorf("%s", value.Object["error"].Text)
			}
			if value.Object["value"].Kind != "uint" {
				return 0, fmt.Errorf("ordinary parent amount shape changed")
			}
			return value.Object["value"].Uint, nil
		}
		placementProgram, placementRequest, err := nativeOrdPlacementBitcoinSpecialize(parent.ID, parent.Height, parent.BlockHash, parent.TxIndex)
		if err != nil {
			return empty, err
		}
		placement, err := nativeOrdPlacementBitcoinRun(ctx, placementProgram, placementRequest, len(parentSource.block.Transactions[parent.TxIndex].Inputs), func(vin int) (uint64, error) { return amount(parent.TxIndex, vin) }, func(yield func(map[string]recipeOrderedValue) error) error {
			return recipeBitcoinEventsWalkProjected(ctx, parentSource.block, recipeBitcoinEventsProjection(*placementProgram.ordered, "kind", "tx_index"), func(event map[string]recipeOrderedValue) error {
				if event["kind"].Text == "tx_begin" || int(event["tx_index"].Uint) == parent.TxIndex {
					return yield(event)
				}
				return nil
			})
		})
		if err != nil {
			return empty, &ordParentPipelineInitialError080{err}
		}
		binding.PlacementRequest, binding.Placement = placementRequest, placement
		originProgram, originRequest, err := nativeOrdFeeOriginBitcoinSpecialize(parent.Height, parent.BlockHash, len(parentSource.block.Transactions), parent.TxIndex, parentEndpoint.TxID, placement)
		if err != nil {
			return empty, err
		}
		origin, err := nativeOrdFeeOriginBitcoinRun(ctx, originProgram, originRequest, parentSource.block, amount, func(yield func(map[string]recipeOrderedValue) error) error {
			return recipeBitcoinEventsWalkProjected(ctx, parentSource.block, recipeBitcoinEventsProjection(*originProgram.ordered), yield)
		})
		if err != nil {
			return empty, &ordParentPipelineInitialError080{err}
		}
		binding.OriginRequest, binding.Origin = originRequest, origin
		controllerProgram, controllerRequest, err := nativeOrdParentControllerSpecialize(origin.Point, child.Height, child.BlockHash, child.TxIndex, childEndpoint.TxID, provider)
		if err != nil {
			return empty, err
		}
		controller, err := nativeOrdParentControllerRun(ctx, controllerProgram, controllerRequest, func(yield func(map[string]recipeOrderedValue) error) error {
			return recipeBitcoinEventsWalkProjected(ctx, childSource.block, recipeBitcoinEventsProjection(*controllerProgram.ordered), yield)
		}, transport.Read)
		if err != nil {
			return empty, err
		}
		binding.ControllerRequest = controllerRequest
		outcome = ordParentPipelineOutcome080{controller.State, controller.Reason, controller.Vin, controller.Point}
		for height, hash := range transport.anchors {
			if err := selected(height, hash); err != nil {
				return empty, err
			}
		}
	}
	// Final fences include both endpoints and every graph/amount anchor. Extra
	// captured blocks are fenced without making provider prefetch order semantic.
	for _, anchor := range ordParentPipelineCapturedAnchors080(backend) {
		if err := ctx.Err(); err != nil {
			return empty, err
		}
		actual, err := hashAt(anchor.Height)
		if err != nil {
			return empty, err
		}
		if actual != anchor.BlockHash {
			return empty, fmt.Errorf("ordinary parent captured anchor changed at %d", anchor.Height)
		}
	}
	heights := make([]int64, 0, len(anchors))
	for height := range anchors {
		heights = append(heights, height)
	}
	sort.Slice(heights, func(i, j int) bool { return heights[i] < heights[j] })
	for _, height := range heights {
		if err := selected(height, anchors[height]); err != nil {
			return empty, err
		}
		binding.Anchors = append(binding.Anchors, recipeTablePointEvidence{Height: height, BlockHash: anchors[height]})
	}
	binding.Outcome = outcome
	if err := nativeOrdParentPipelineCheckBinding(binding); err != nil {
		return empty, err
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	return ordParentPipelineResult080{State: outcome.State, Reason: outcome.Reason, Vin: outcome.Vin, Point: outcome.Point, Binding: binding}, nil
}
