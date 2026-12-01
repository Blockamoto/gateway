package main

// The ordinary inventory producer is bound to the frozen native representation
// by reviewed physical and maximal-admission comparisons. Source ownership and
// final receipt issuance remain outside protocol parsing.
import (
	"context"
	_ "embed"
	"encoding/hex"
	"fmt"
	"strconv"
	"sync"
)

//go:embed recipes/protocols/ord-inventory-from-bitcoin.json
var nativeInventoryBitcoinJSON []byte

// Preserve the reviewed profile bytes, including their historical candidate
// label. Activation is expressed separately and is not part of this identity.
const nativeInventoryBitcoinAdapterProfile = "gateway-native-inventory-bitcoin-candidate-v2"
const nativeInventoryBitcoinActive = true
const nativeInventoryBitcoinCandidateSemantic = "9fdca1c36a1e6317f778c76add2d69b5f2d8c554248a3809fac4b3482e83fcac"
const nativeInventoryBitcoinActivationBlocked = "native complete inventory producer inactive pending explicit admission-domain and physical equivalence review"

var nativeInventoryBitcoinOnce sync.Once
var nativeInventoryBitcoinProgram *recipeProgram
var nativeInventoryBitcoinError error
var nativeInventoryBitcoinSemantic string
var nativeInventoryBitcoinProjection recipeEventProjection

func nativeInventoryBitcoinRecipe() (*recipeProgram, error) {
	nativeInventoryBitcoinOnce.Do(func() {
		d, err := parseRecipe(nativeInventoryBitcoinJSON)
		if err == nil {
			nativeInventoryBitcoinProgram, err = compileRecipe(d)
		}
		if err == nil && (d.ExecutionProfile != recipeOrderedStreamingProfile || d.Source != recipeBitcoinEventsSource || d.Storage != recipeOrderedSparseStorage || d.Origin != 0 || len(d.Tables) != 2 || d.Tables[0].Name != "reveals" || d.Tables[1].Name != "diagnostics" || len(d.Lookups) != 0 || len(d.Dependencies) != 0) {
			err = fmt.Errorf("unexpected complete inventory contract")
		}
		if err == nil {
			nativeInventoryBitcoinProjection = recipeBitcoinEventsProjection(*nativeInventoryBitcoinProgram.ordered, "kind", "coinbase", "tx_index", "input_index")
			nativeInventoryBitcoinSemantic = indexDigest(struct{ Source, Verifier, Adapter, Parser, Reference, Projection, Program string }{recipeBitcoinEventsProfile, recipeVerifiedBlockParserProfile, nativeInventoryBitcoinAdapterProfile, inscriptionParserProfile, inscriptionReferenceCommit, builtinInscriptionEquivalentSemantic, nativeInventoryBitcoinProgram.semanticHash()})
			if nativeInventoryBitcoinSemantic != nativeInventoryBitcoinCandidateSemantic {
				err = fmt.Errorf("complete inventory bundle changed; explicit review required (actual %s)", nativeInventoryBitcoinSemantic)
			}
		}
		nativeInventoryBitcoinError = err
	})
	return nativeInventoryBitcoinProgram, nativeInventoryBitcoinError
}

// Active production requires the exact reviewed source/converter/projection
// bundle. Frozen native profiles and checkpoint definitions remain intact.
func nativeInventoryBitcoinCheckEquivalence() error {
	if !nativeInventoryBitcoinActive {
		return fmt.Errorf("%s", nativeInventoryBitcoinActivationBlocked)
	}
	_, err := nativeInventoryBitcoinRecipe()
	return err
}

// This is the current producer boundary. Frozen parser entry points remain
// explicit compatibility/oracle code; a failed ordinary execution never falls
// back to them. Existing complete process-local receipts can be reused only
// after independently owned raw identity validation.
func extractInscriptionOccurrencesContext(ctx context.Context, block blockView) (inscriptionBlockResult, error) {
	if !nativeInventoryBitcoinActive {
		return extractInscriptionOccurrences(block)
	}
	if err := nativeInventoryBitcoinCheckEquivalence(); err != nil {
		return inscriptionBlockResult{}, err
	}
	if ctx == nil {
		return inscriptionBlockResult{}, fmt.Errorf("complete inventory context required")
	}
	if err := ctx.Err(); err != nil {
		return inscriptionBlockResult{}, err
	}
	var source *recipeOrderedOwnedSource
	if prepared := runPrepared(ctx); prepared != nil && prepared.block.Height == block.Height && prepared.block.Hash == block.Hash {
		if prepared.orderedErr != nil {
			return inscriptionBlockResult{}, prepared.orderedErr
		}
		source = prepared.orderedSource
	}
	if source == nil {
		var err error
		source, err = recipeOrderedSourceFromBlock(ctx, block)
		if err != nil {
			return inscriptionBlockResult{}, err
		}
	}
	owned := source.block
	owned.Verification = block.Verification
	if err := ctx.Err(); err != nil {
		return inscriptionBlockResult{}, err
	}
	if block.inscriptionExtraction != nil && validateCompleteInscriptionInventory(owned, block.inscriptionExtraction) == nil && nativeInventoryVerificationMatches(owned, block.inscriptionExtraction) {
		if err := ctx.Err(); err != nil {
			return inscriptionBlockResult{}, err
		}
		return *block.inscriptionExtraction, nil
	}
	if err := ctx.Err(); err != nil {
		return inscriptionBlockResult{}, err
	}
	result, err := nativeInventoryBitcoinCollect(ctx, owned, func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsWalkProjected(ctx, source.block, nativeInventoryBitcoinProjection, sink)
	})
	if err != nil {
		return inscriptionBlockResult{}, err
	}
	digest := inscriptionInventoryDigest(result)
	if err := ctx.Err(); err != nil {
		return inscriptionBlockResult{}, err
	}
	result.inventoryReceipt = &inscriptionInventoryReceipt{producerProfile: nativeInventoryBitcoinAdapterProfile, TransactionCount: owned.TransactionCount, OccurrenceCount: len(result.Occurrences), DiagnosticCount: len(result.Diagnostics), Digest: digest}
	return result, nil
}

func nativeInventoryVerificationMatches(block blockView, result *inscriptionBlockResult) bool {
	state := "pending_header_validation"
	if block.Verification.ConsensusValidated {
		state = "consensus_validated"
	} else if block.Verification.HeaderChainMatch {
		state = "header_anchored"
	}
	for _, occurrence := range result.Occurrences {
		if occurrence.Verification != block.Verification || occurrence.VerificationState != state {
			return false
		}
	}
	return true
}

type nativeInventoryBitcoinCollector struct {
	block  blockView
	event  map[string]recipeOrderedValue
	result inscriptionBlockResult
}

func (s *nativeInventoryBitcoinCollector) emit(table, key string, value recipeOrderedValue) error {
	if value.Kind != "object" || s.event["kind"].Text != "input" || s.event["coinbase"].Bool {
		return fmt.Errorf("complete inventory row outside non-coinbase input")
	}
	v := value.Object
	if table == "diagnostics" {
		if len(v) != 6 || v["ordinal"].Kind != "text" || v["ordinal"].Text != key || v["tx_index"].Kind != "uint" || v["input_index"].Kind != "uint" || v["has_offset"].Kind != "bool" || v["offset"].Kind != "uint" || v["code"].Kind != "text" || key != strconv.Itoa(len(s.result.Diagnostics)) || v["tx_index"].Uint != s.event["tx_index"].Uint || v["input_index"].Uint != s.event["input_index"].Uint {
			return fmt.Errorf("invalid inventory diagnostic schema/order")
		}
		offset := -1
		if v["has_offset"].Bool {
			offset = int(v["offset"].Uint)
		} else if v["offset"].Uint != 0 {
			return fmt.Errorf("invalid absent diagnostic offset")
		}
		switch v["code"].Text {
		case "malformed_script":
			if offset != -1 {
				return fmt.Errorf("invalid malformed-script diagnostic")
			}
		case "unterminated_envelope", "non_push_envelope_opcode":
			if offset < 0 {
				return fmt.Errorf("missing diagnostic offset")
			}
		default:
			return fmt.Errorf("unknown complete inventory diagnostic")
		}
		s.result.Diagnostics = append(s.result.Diagnostics, inscriptionExtractionDiagnostic{TxIndex: int(v["tx_index"].Uint), InputIndex: int(v["input_index"].Uint), ScriptOffset: offset, Code: v["code"].Text})
		return nil
	}
	if table != "reveals" {
		return fmt.Errorf("undeclared inventory output")
	}
	// Check all fields before conversion. The adapter does no envelope parsing;
	// byte fields remain bytes until their frozen native representation is built.
	schema := map[string][]string{
		"text":  {"kind", "id", "txid", "wtxid", "block", "script_sha256", "content_hash", "ref", "delegate"},
		"uint":  {"height", "tx_index", "input_index", "reveal_index", "envelope_index", "block_order", "witness_script_index", "script_offset", "parent_count", "pointer"},
		"bool":  {"has_body", "has_content_type", "pushnum", "stutter", "duplicate_fields", "incomplete_field", "incomplete_fields", "unrecognized_even_field", "has_pointer", "has_delegate"},
		"bytes": {"body", "content_type", "content_encoding", "metadata"}, "list": {"parents", "payload", "fields"},
	}
	count := 0
	for kind, names := range schema {
		for _, name := range names {
			count++
			if v[name].Kind != kind {
				return fmt.Errorf("invalid inventory field %s", name)
			}
		}
	}
	if len(v) != count {
		return fmt.Errorf("unexpected inventory fields")
	}
	ti, vin := v["tx_index"].Uint, v["input_index"].Uint
	if ti != s.event["tx_index"].Uint || vin != s.event["input_index"].Uint || ti >= uint64(len(s.block.Transactions)) || vin >= uint64(len(s.block.Transactions[ti].Inputs)) || v["kind"].Text != "reveal" || v["block"].Text != s.block.Hash || v["height"].Uint != uint64(s.block.Height) || v["txid"].Text != s.block.Transactions[ti].TxID || v["wtxid"].Text != s.block.Transactions[ti].WTxID || v["block_order"].Uint != uint64(len(s.result.Occurrences)) || v["reveal_index"].Uint > uint64(^uint32(0)) {
		return fmt.Errorf("inventory identity differs from owned source")
	}
	index := uint32(v["reveal_index"].Uint)
	if key != inscriptionCoordinate(uint32(ti), index, s.block.Height) || v["ref"].Text != key || v["id"].Text != fmt.Sprintf("%si%d", v["txid"].Text, index) || !validHash(v["script_sha256"].Text) || recipeStoreHash(v["body"].Bytes) != v["content_hash"].Text || v["parent_count"].Uint != uint64(len(v["parents"].List)) || v["incomplete_fields"].Bool != v["incomplete_field"].Bool {
		return fmt.Errorf("invalid inventory occurrence commitments")
	}
	env := ordEnvelope{Input: int(vin), Offset: int(v["envelope_index"].Uint), Body: append([]byte(nil), v["body"].Bytes...), HasBody: v["has_body"].Bool, ContentType: string(v["content_type"].Bytes), ContentEncoding: string(v["content_encoding"].Bytes), Metadata: hex.EncodeToString(v["metadata"].Bytes), Fields: map[string][]string{}, Pushnum: v["pushnum"].Bool, Stutter: v["stutter"].Bool, Duplicate: v["duplicate_fields"].Bool, Incomplete: v["incomplete_field"].Bool, Unbound: v["unrecognized_even_field"].Bool}
	for _, group := range v["fields"].List {
		if group.Kind != "object" || len(group.Object) != 2 || group.Object["key"].Kind != "text" || group.Object["value"].Kind != "list" {
			return fmt.Errorf("invalid inventory grouped field entry")
		}
		tag, values := group.Object["key"].Text, group.Object["value"]
		decoded, err := hex.DecodeString(tag)
		if err != nil || len(decoded) == 0 || hex.EncodeToString(decoded) != tag || len(values.List) == 0 || env.Fields[tag] != nil {
			return fmt.Errorf("invalid inventory field group")
		}
		for _, item := range values.List {
			if item.Kind != "bytes" {
				return fmt.Errorf("invalid inventory field value")
			}
			env.Fields[tag] = append(env.Fields[tag], hex.EncodeToString(item.Bytes))
		}
	}
	for _, parent := range v["parents"].List {
		if parent.Kind != "text" {
			return fmt.Errorf("invalid inventory parent")
		}
		env.Parents = append(env.Parents, parent.Text)
	}
	if v["has_pointer"].Bool {
		n := v["pointer"].Uint
		env.Pointer = &n
	} else if v["pointer"].Uint != 0 {
		return fmt.Errorf("invented absent pointer")
	}
	if v["has_delegate"].Bool {
		env.Delegate = v["delegate"].Text
	} else if v["delegate"].Text != "" {
		return fmt.Errorf("invented absent delegate")
	}
	payload := make([]string, len(v["payload"].List))
	for i, item := range v["payload"].List {
		if item.Kind != "bytes" {
			return fmt.Errorf("invalid inventory payload")
		}
		payload[i] = hex.EncodeToString(item.Bytes)
	}
	flags := []string{}
	for _, name := range []string{"pushnum", "stutter", "duplicate_fields", "incomplete_field", "unrecognized_even_field"} {
		if v[name].Bool {
			flags = append(flags, name)
		}
	}
	state := "pending_header_validation"
	if s.block.Verification.ConsensusValidated {
		state = "consensus_validated"
	} else if s.block.Verification.HeaderChainMatch {
		state = "header_anchored"
	}
	s.result.Occurrences = append(s.result.Occurrences, inscriptionOccurrence{ID: v["id"].Text, TxID: v["txid"].Text, WTxID: v["wtxid"].Text, Index: index, TxIndex: int(ti), InputIndex: int(vin), EnvelopeIndex: env.Offset, BlockOrder: len(s.result.Occurrences), BlockHeight: s.block.Height, BlockHash: s.block.Hash, WitnessScriptIndex: int(v["witness_script_index"].Uint), ScriptOffset: int(v["script_offset"].Uint), ScriptSHA256: v["script_sha256"].Text, Envelope: env, PayloadHex: payload, Body: append([]byte{}, env.Body...), ContentSHA256: v["content_hash"].Text, HasContentType: v["has_content_type"].Bool, ParserFlags: flags, ParserProfile: inscriptionParserProfile, Verification: s.block.Verification, VerificationState: state})
	return nil
}

// This review-only execution returns complete data but deliberately no native
// receipt. Only a reviewed, pinned equivalent producer may issue that authority.
func nativeInventoryBitcoinCollect(ctx context.Context, block blockView, source func(func(map[string]recipeOrderedValue) error) error) (inscriptionBlockResult, error) {
	p, err := nativeInventoryBitcoinRecipe()
	if err != nil {
		return inscriptionBlockResult{}, err
	}
	s := nativeInventoryBitcoinCollector{block: block, result: inscriptionBlockResult{BlockHeight: block.Height, BlockHash: block.Hash, ParserProfile: inscriptionParserProfile, ReferenceCommit: inscriptionReferenceCommit, Occurrences: []inscriptionOccurrence{}}}
	err = p.evaluateOrderedSparseTypedEventsInto(ctx, func(sink func(map[string]recipeOrderedValue) error) error {
		return source(func(event map[string]recipeOrderedValue) error { s.event = event; return sink(event) })
	}, s.emit)
	if err != nil {
		return inscriptionBlockResult{}, err
	}
	return s.result, nil
}

func nativeInventoryBitcoinCandidate(ctx context.Context, block blockView) (inscriptionBlockResult, error) {
	source, err := recipeOrderedSourceFromBlock(ctx, block)
	if err != nil {
		return inscriptionBlockResult{}, err
	}
	// The raw source owns identities and bytes. The original admitted block owns
	// chain/transport verification flags; reparsing must not downgrade Full rows.
	owned := source.block
	owned.Verification = block.Verification
	return nativeInventoryBitcoinCollect(ctx, owned, func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsWalkProjected(ctx, source.block, nativeInventoryBitcoinProjection, sink)
	})
}
