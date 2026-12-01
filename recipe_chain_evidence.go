package main

// Selected Bitcoin evidence for ordinary programs. This transport does not
// compute FIFO positions, fees, sat destinations or inscription relationships.
import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const recipeChainEvidenceSource = "bitcoin.chain_evidence"
const recipeChainEvidenceProfile = "gateway-selected-bitcoin-chain-evidence-v1"
const recipeChainEvidencePageSize = 256

var errRecipeChainEvidenceInvalid = errors.New("invalid owned Bitcoin chain evidence")

func recipeChainEvidenceLookupBindings() []recipeSourceLookup {
	var bindings []recipeSourceLookup
	for _, provider := range []string{"retained-raw", "tx-locators", "txio-links"} {
		d := recipeSourceLookup{Name: "chain_evidence", Source: recipeChainEvidenceSource, Provider: provider, Key: "chain_evidence_key", Type: "chain_evidence"}
		d.Revision = indexDigest(struct{ Profile, Source, Provider, Key, Type string }{recipeChainEvidenceProfile, d.Source, d.Provider, d.Key, d.Type})
		d.SemanticHash = indexDigest(struct {
			Revision, Network, Authority string
			Verifier                     int
		}{d.Revision, "bitcoin-mainnet", "owned-selected-raw-paged-transaction-spend-evidence-v1", blockVerifierVersion})
		bindings = append(bindings, d)
	}
	return append(bindings, recipeChainEvidenceCheckedDemandBinding080())
}

type recipeChainEvidenceReceipt struct {
	Profile   string
	Lookup    recipeSourceLookup
	Key       string
	ValueHash string
	Blocks    []parcelReplayBlock079
	Negative  *parcelReplayNegative079 `json:",omitempty"`
}

type recipeChainEvidenceResult struct {
	Value    recipeOrderedValue
	Evidence []recipeTablePointEvidence
	Blobs    []recipeSourceBlobInput
}

type recipeChainEvidenceKey struct {
	Kind                 string
	Height, Through      int64
	Hash, ThroughHash    string
	TxIndex, Page, Input int
	TxID                 string
	Vout                 uint32
	Offset               uint64
}

func recipeParseChainEvidenceKey(key string) (recipeChainEvidenceKey, error) {
	var k recipeChainEvidenceKey
	p := strings.Split(key, "/")
	bad := func() (recipeChainEvidenceKey, error) { return k, fmt.Errorf("invalid canonical chain evidence key") }
	if len(p) < 2 {
		return bad()
	}
	k.Kind = p[0]
	u := func(s string, bits int) (uint64, error) {
		v, e := strconv.ParseUint(s, 10, bits)
		if e != nil || strconv.FormatUint(v, 10) != s {
			return 0, fmt.Errorf("noncanonical chain evidence integer")
		}
		return v, nil
	}
	n, err := u(p[1], 63)
	if err != nil {
		return bad()
	}
	k.Height = int64(n)
	if k.Kind == "block" && len(p) == 2 {
		return k, nil
	}
	if len(p) < 3 || !validHash(p[2]) || p[2] != strings.ToLower(p[2]) {
		return bad()
	}
	k.Hash = p[2]
	switch k.Kind {
	case "anchor", "block":
		if len(p) != 3 {
			return bad()
		}
	case "transactions":
		if len(p) != 4 {
			return bad()
		}
		n, err = u(p[3], 31)
		k.Page = int(n)
	case "tx", "inputs", "outputs", "value":
		if len(p) != 4 && k.Kind == "tx" || len(p) != 5 && k.Kind != "tx" {
			return bad()
		}
		n, err = u(p[3], 31)
		k.TxIndex = int(n)
		if err == nil && k.Kind != "tx" {
			n, err = u(p[4], 31)
			k.Page, k.Input = int(n), int(n)
		}
	case "spend":
		if len(p) != 9 || !validHash(p[4]) || p[4] != strings.ToLower(p[4]) || !validHash(p[8]) || p[8] != strings.ToLower(p[8]) {
			return bad()
		}
		n, err = u(p[3], 31)
		k.TxIndex, k.TxID = int(n), p[4]
		if err == nil {
			n, err = u(p[5], 32)
			k.Vout = uint32(n)
		}
		if err == nil {
			k.Offset, err = u(p[6], 64)
		}
		if err == nil {
			n, err = u(p[7], 63)
			k.Through = int64(n)
		}
		k.ThroughHash = p[8]
	default:
		return bad()
	}
	if err != nil {
		return bad()
	}
	return k, nil
}

func recipeChainEvidenceObject(fields map[string]recipeOrderedValue) recipeOrderedValue {
	fields["ok"], fields["error"] = rovBool(true), rovText("")
	return recipeOrderedValue{Kind: "object", Object: fields}
}

func recipeChainEvidenceUnavailable(err error) (recipeOrderedValue, error) {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errRecipeChainEvidenceInvalid) || errors.Is(err, errRecipeStateBudget) || errors.Is(err, errParcelReplayBudget079) {
		return recipeOrderedValue{}, err
	}
	return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"ok": rovBool(false), "error": rovText(err.Error())}}, nil
}

func recipeChainEvidenceTx(tx transactionView, index int) recipeOrderedValue {
	return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{
		"txid": rovText(tx.TxID), "tx_index": rovUint(uint64(index)), "coinbase": rovBool(tx.Coinbase),
		"input_count": rovUint(uint64(len(tx.Inputs))), "output_count": rovUint(uint64(len(tx.Outputs))),
		"input_pages": rovUint(uint64((len(tx.Inputs) + 255) / 256)), "output_pages": rovUint(uint64((len(tx.Outputs) + 255) / 256)),
	}}
}

// Pure projection from independently checked raw blocks. It is also used when
// reopening owned facts; paging cannot turn an omitted tail into absence.
func recipeChainEvidenceRawValue(key string, blocks map[int64]blockView) (recipeOrderedValue, error) {
	k, err := recipeParseChainEvidenceKey(key)
	if err != nil {
		return recipeOrderedValue{}, err
	}
	b, have := blocks[k.Height]
	if !have || k.Hash != "" && b.Hash != k.Hash {
		return recipeOrderedValue{}, fmt.Errorf("chain evidence block unavailable")
	}
	f := map[string]recipeOrderedValue{"height": rovUint(uint64(k.Height)), "block": rovText(b.Hash)}
	if k.Kind == "anchor" {
		return recipeChainEvidenceObject(f), nil
	}
	if k.Kind == "block" {
		f["transaction_count"], f["transaction_pages"] = rovUint(uint64(len(b.Transactions))), rovUint(uint64((len(b.Transactions)+255)/256))
		return recipeChainEvidenceObject(f), nil
	}
	if k.Kind == "spend" {
		return recipeOrderedValue{}, fmt.Errorf("spend knowledge requires its explicit provider")
	}
	var tx transactionView
	if k.Kind != "transactions" {
		if k.TxIndex < 0 || k.TxIndex >= len(b.Transactions) {
			return recipeOrderedValue{}, fmt.Errorf("chain evidence transaction outside owned block")
		}
		tx = b.Transactions[k.TxIndex]
		f["tx_index"] = rovUint(uint64(k.TxIndex))
	}
	if k.Kind == "tx" {
		for name, v := range recipeChainEvidenceTx(tx, k.TxIndex).Object {
			f[name] = v
		}
		return recipeChainEvidenceObject(f), nil
	}
	if k.Kind == "value" {
		if k.Input < 0 || k.Input >= len(tx.Inputs) || tx.Inputs[k.Input].Coinbase {
			return recipeOrderedValue{}, fmt.Errorf("chain evidence amount requires an ordinary input")
		}
		in := tx.Inputs[k.Input]
		var parent *transactionView
		var parentBlock blockView
		var parentIndex int
		for height, candidate := range blocks {
			if height > k.Height {
				continue
			}
			for i := range candidate.Transactions {
				p := &candidate.Transactions[i]
				if p.TxID != in.PrevTxID || height == k.Height && i >= k.TxIndex {
					continue
				}
				if parent == nil || height > parentBlock.Height || height == parentBlock.Height && i > parentIndex {
					parent, parentBlock, parentIndex = p, candidate, i
				}
			}
		}
		if parent == nil {
			return recipeOrderedValue{}, fmt.Errorf("chain evidence previous transaction unavailable")
		}
		if uint64(in.PrevVout) >= uint64(len(parent.Outputs)) {
			return recipeOrderedValue{}, fmt.Errorf("prevout %s:%d does not exist", in.PrevTxID, in.PrevVout)
		}
		f["vin"], f["value"] = rovUint(uint64(k.Input)), rovUint(parent.Outputs[in.PrevVout].ValueSats)
		f["creation"], f["creation_height"], f["creation_block"] = rovText(outputCoordinate(int(in.PrevVout), parentIndex, parentBlock.Height)), rovUint(uint64(parentBlock.Height)), rovText(parentBlock.Hash)
		return recipeChainEvidenceObject(f), nil
	}
	total := len(b.Transactions)
	if k.Kind == "inputs" {
		total = len(tx.Inputs)
	}
	if k.Kind == "outputs" {
		total = len(tx.Outputs)
	}
	first := k.Page * recipeChainEvidencePageSize
	if first >= total && (first != 0 || total != 0) {
		return recipeOrderedValue{}, fmt.Errorf("chain evidence page outside owned inventory")
	}
	end := first + recipeChainEvidencePageSize
	if end > total {
		end = total
	}
	items := make([]recipeOrderedValue, 0, end-first)
	for i := first; i < end; i++ {
		switch k.Kind {
		case "transactions":
			items = append(items, recipeChainEvidenceTx(b.Transactions[i], i))
		case "inputs":
			in := tx.Inputs[i]
			items = append(items, recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"index": rovUint(uint64(i)), "coinbase": rovBool(in.Coinbase), "prev_txid": rovText(in.PrevTxID), "prev_vout": rovUint(uint64(in.PrevVout))}})
		case "outputs":
			out := tx.Outputs[i]
			script, e := hex.DecodeString(out.ScriptPubKey)
			if e != nil {
				return recipeOrderedValue{}, fmt.Errorf("%w: output script", errRecipeChainEvidenceInvalid)
			}
			head := script
			if len(head) > 1 {
				head = head[:1]
			}
			items = append(items, recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"index": rovUint(uint64(i)), "value": rovUint(out.ValueSats), "script_length": rovUint(uint64(len(script))), "script_first": rovBytes(head)}})
		}
	}
	f["page"], f["first_index"], f["total_count"], f["has_next"] = rovUint(uint64(k.Page)), rovUint(uint64(first)), rovUint(uint64(total)), rovBool(end < total)
	f["items"] = recipeOrderedValue{Kind: "list", List: items}
	return recipeChainEvidenceObject(f), nil
}

type recipeChainEvidenceTransport struct {
	ctx         context.Context
	resolver    *satlineResolver
	hashAt      func(int64) (string, error)
	through     int64
	throughHash string
	blocks      map[int64]blockView
	anchors     map[int64]string
	readBlocks  map[int64]blockView
	readAnchors map[int64]string
	bytes       int
}

func newRecipeChainEvidenceTransport(ctx context.Context, r *satlineResolver, hashAt func(int64) (string, error), through int64, hash string) (*recipeChainEvidenceTransport, error) {
	if ctx == nil || r == nil || hashAt == nil || through < 0 || !validHash(hash) {
		return nil, fmt.Errorf("checked Bitcoin evidence context required")
	}
	return &recipeChainEvidenceTransport{ctx: ctx, resolver: r, hashAt: hashAt, through: through, throughHash: hash, blocks: map[int64]blockView{}, anchors: map[int64]string{}}, nil
}

func (t *recipeChainEvidenceTransport) anchor(ctx context.Context, height int64, want string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := t.ctx.Err(); err != nil {
		return err
	}
	hash, err := t.hashAt(height)
	if err != nil {
		return fmt.Errorf("selected-chain authority unavailable at height %d: %w", height, err)
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = t.ctx.Err(); err != nil {
		return err
	}
	if !validHash(hash) {
		return fmt.Errorf("%w: selected header hash", errRecipeChainEvidenceInvalid)
	}
	if want != "" && !strings.EqualFold(hash, want) {
		return fmt.Errorf("block at height %d is not on the selected chain", height)
	}
	hash = strings.ToLower(hash)
	if old := t.anchors[height]; old != "" && old != hash {
		return fmt.Errorf("selected chain evidence anchor changed")
	}
	t.anchors[height], t.readAnchors[height] = hash, hash
	return nil
}

func (t *recipeChainEvidenceTransport) block(ctx context.Context, height int64, want string) (blockView, error) {
	if err := ctx.Err(); err != nil {
		return blockView{}, err
	}
	b, have := t.blocks[height]
	if !have {
		// Existing admitted resolver snapshots remain raw facts until an explicit
		// anchor read. A new acquisition must establish selected-chain authority.
		if _, cached := t.resolver.blocks[height]; !cached {
			if err := t.anchor(ctx, height, want); err != nil {
				return blockView{}, err
			}
		}
		acquired, err := t.resolver.block(height)
		if err != nil {
			return blockView{}, err
		}
		owned, err := recipeOrderedSourceFromBlock(ctx, acquired)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return blockView{}, err
			}
			return blockView{}, fmt.Errorf("%w: %v", errRecipeChainEvidenceInvalid, err)
		}
		b = owned.block
		if b.Height != height || want != "" && b.Hash != want {
			return blockView{}, fmt.Errorf("%w: selected raw block identity", errRecipeChainEvidenceInvalid)
		}
		if len(t.blocks) >= parcelReplayMaxBlocks079 || len(b.verifiedRaw) > parcelReplayMaxBytes079-t.bytes {
			return blockView{}, errParcelReplayBudget079
		}
		t.bytes += len(b.verifiedRaw)
		t.blocks[height] = b
		t.resolver.cacheBlock(b)
	}
	if want != "" && b.Hash != want {
		return blockView{}, fmt.Errorf("%w: cached raw block identity", errRecipeChainEvidenceInvalid)
	}
	if prior := t.anchors[height]; prior != "" && prior != b.Hash {
		return blockView{}, fmt.Errorf("%w: conflicting raw block anchors", errRecipeChainEvidenceInvalid)
	}
	t.anchors[height], t.readAnchors[height] = b.Hash, b.Hash
	t.readBlocks[height] = b
	return b, nil
}

func (t *recipeChainEvidenceTransport) Read(ctx context.Context, key string) (recipeOrderedValue, error) {
	if err := ctx.Err(); err != nil {
		return recipeOrderedValue{}, err
	}
	if err := t.ctx.Err(); err != nil {
		return recipeOrderedValue{}, err
	}
	// Providers and resolver callbacks belong to this execution's cancellation
	// scope. A shorter-lived read needs a new transport so its cancellation can
	// reach in-flight provider work, rather than merely checking after it ends.
	if ctx.Done() != t.ctx.Done() {
		return recipeOrderedValue{}, fmt.Errorf("chain evidence read requires its constructor cancellation scope")
	}
	t.readBlocks, t.readAnchors = map[int64]blockView{}, map[int64]string{}
	k, err := recipeParseChainEvidenceKey(key)
	if err != nil {
		return recipeOrderedValue{}, err
	}
	if k.Kind == "anchor" {
		if err = t.anchor(ctx, k.Height, k.Hash); err != nil {
			return recipeChainEvidenceUnavailable(err)
		}
		return recipeChainEvidenceObject(map[string]recipeOrderedValue{"height": rovUint(uint64(k.Height)), "block": rovText(k.Hash)}), nil
	}
	b, err := t.block(ctx, k.Height, k.Hash)
	if err != nil {
		return recipeChainEvidenceUnavailable(err)
	}
	if k.Kind == "spend" {
		if k.Height > k.Through || k.Through != t.through || k.ThroughHash != t.throughHash || k.TxIndex >= len(b.Transactions) || b.Transactions[k.TxIndex].TxID != k.TxID || uint64(k.Vout) >= uint64(len(b.Transactions[k.TxIndex].Outputs)) {
			return recipeOrderedValue{}, fmt.Errorf("chain evidence spend request differs from owned source incarnation")
		}
		point := satlinePoint{Height: k.Height, BlockHash: k.Hash, TxIndex: k.TxIndex, TxID: k.TxID, Vout: k.Vout, Offset: k.Offset}
		var spend spenderLookupView
		if backend, ok := t.resolver.backend.(interface {
			SpenderPoint(satlinePoint) (spenderLookupView, error)
		}); ok {
			spend, err = backend.SpenderPoint(point)
		} else {
			spend, err = t.resolver.backend.Spender(k.TxID, k.Vout)
		}
		if err != nil {
			return recipeChainEvidenceUnavailable(err)
		}
		f := map[string]recipeOrderedValue{"confirmed_state": rovText(spend.ConfirmedState), "note": rovText(spend.Note), "transaction_present": rovBool(spend.Transaction != nil), "transaction_txid": rovText(""), "height_present": rovBool(spend.Height >= 0), "height": rovUint(0), "block_hint": rovText(spend.BlockHash), "vin_present": rovBool(spend.SpendingVin >= 0), "vin": rovUint(0), "vin_display": rovText(strconv.Itoa(spend.SpendingVin)), "snapshot_present": rovBool(spend.Snapshot != nil), "snapshot_height": rovUint(0), "snapshot_hash": rovText(""), "provider": rovText(spend.Provider)}
		if spend.Transaction != nil {
			f["transaction_txid"] = rovText(strings.ToLower(spend.Transaction.TxID))
		}
		if spend.Height >= 0 {
			f["height"] = rovUint(uint64(spend.Height))
		}
		if spend.SpendingVin >= 0 {
			f["vin"] = rovUint(uint64(spend.SpendingVin))
		}
		if spend.Snapshot != nil {
			if spend.Snapshot.Height < 0 || !validHash(spend.Snapshot.Hash) {
				return recipeOrderedValue{}, fmt.Errorf("%w: spend snapshot", errRecipeChainEvidenceInvalid)
			}
			f["snapshot_height"], f["snapshot_hash"] = rovUint(uint64(spend.Snapshot.Height)), rovText(spend.Snapshot.Hash)
		}
		return recipeChainEvidenceObject(f), ctx.Err()
	}
	if k.Kind == "value" {
		if k.TxIndex >= len(b.Transactions) || k.Input >= len(b.Transactions[k.TxIndex].Inputs) || b.Transactions[k.TxIndex].Inputs[k.Input].Coinbase {
			return recipeOrderedValue{}, fmt.Errorf("chain evidence amount requires an ordinary owned input")
		}
		in := b.Transactions[k.TxIndex].Inputs[k.Input]
		evidence, e := t.resolver.transaction(in.PrevTxID, k.Height)
		if e != nil {
			return recipeChainEvidenceUnavailable(e)
		}
		if _, e = t.block(ctx, evidence.Height, evidence.BlockHash); e != nil {
			return recipeChainEvidenceUnavailable(e)
		}
	}
	v, err := recipeChainEvidenceRawValue(key, t.readBlocks)
	if err != nil {
		return recipeChainEvidenceUnavailable(err)
	}
	return v, ctx.Err()
}

// A raw page or selected header needs no complete historical producer prefix.
// Prepare that explicitly selected provider only for a missing amount or spend.
type recipeChainEvidenceLazyBackend struct {
	reader  *recipeTablePointLookups
	ctx     context.Context
	lookup  recipeSourceLookup
	capture *parcelCaptureBackend079
}

func (b *recipeChainEvidenceLazyBackend) ChainAuthority() chainAuthorityView {
	return b.reader.a.currentChainAuthority()
}
func (b *recipeChainEvidenceLazyBackend) BlockByHeight(h int64) (blockView, error) {
	return b.reader.loadBlock(b.ctx, h)
}
func (b *recipeChainEvidenceLazyBackend) prepare() error {
	if err := b.ctx.Err(); err != nil {
		return err
	}
	if b.capture != nil {
		return nil
	}
	var source inscriptionParentReplaySource
	var err error
	evidenceCtx := b.ctx
	if b.lookup.Provider == "checked-demand" {
		evidenceCtx = context.WithValue(context.WithValue(b.ctx, parcelEvidenceReadKey079{}, true), indexLocatorReadOnlyKey{}, true)
		source = inscriptionParentReplaySource{app: b.reader.a, root: b.reader.a.dataDir, blockAt: b.reader.loadBlock}
		source.hashAt = func(height int64) (string, error) { return b.reader.chainEvidenceHashAt(evidenceCtx, height) }
	} else {
		source, err = b.reader.parentSource(b.ctx, b.lookup.Provider)
		if err != nil {
			return err
		}
	}
	base := ordSelectedBackend{satlineBackend: ordContextBackend{contextSatlineBackend{appSatlineBackend{source.app}, evidenceCtx}}, canonical: source.hashAt}
	c := &parcelCaptureBackend079{satlineBackend: base, app: source.app, ctx: evidenceCtx, hashAt: source.hashAt, blockAt: source.blockAt, rawSpender: source.spender, rawTransaction: source.transaction, childHeight: b.reader.block.Height, blocks: map[int64]blockView{}}
	if err = c.capture(b.reader.block); err != nil {
		return err
	}
	b.capture = c
	return nil
}
func (b *recipeChainEvidenceLazyBackend) Transaction(id string, before int64) (satlineTxEvidence, error) {
	if err := b.prepare(); err != nil {
		return satlineTxEvidence{}, err
	}
	return b.capture.Transaction(id, before)
}
func (b *recipeChainEvidenceLazyBackend) Spender(id string, vout uint32) (spenderLookupView, error) {
	return spenderLookupView{}, fmt.Errorf("positional chain evidence spender request required")
}
func (b *recipeChainEvidenceLazyBackend) SpenderPoint(point satlinePoint) (spenderLookupView, error) {
	if err := b.prepare(); err != nil {
		return spenderLookupView{}, err
	}
	return b.capture.SpenderPoint(point)
}

func (r *recipeTablePointLookups) chainEvidenceHashAt(ctx context.Context, height int64) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	header, err := r.a.readSelectedHeader(height)
	if err != nil {
		return "", err
	}
	sum := hash256(header)
	return reverseHex(sum[:]), ctx.Err()
}

func (r *recipeTablePointLookups) chainTransport(ctx context.Context, lookup recipeSourceLookup) (*recipeChainEvidenceTransport, error) {
	if t := r.chainTransports[lookup.Provider]; t != nil {
		return t, nil
	}
	if r.a == nil {
		return nil, fmt.Errorf("selected chain evidence authority unavailable")
	}
	hashAt := func(height int64) (string, error) {
		return r.chainEvidenceHashAt(ctx, height)
	}
	resolver := newSatlineResolver(&recipeChainEvidenceLazyBackend{reader: r, ctx: ctx, lookup: lookup})
	resolver.ctx = ctx
	resolver.cacheBlock(r.block)
	t, err := newRecipeChainEvidenceTransport(ctx, resolver, hashAt, r.block.Height, r.block.Hash)
	if err != nil {
		return nil, err
	}
	if r.chainTransports == nil {
		r.chainTransports = map[string]*recipeChainEvidenceTransport{}
	}
	r.chainTransports[lookup.Provider] = t
	return t, nil
}

func (r *recipeTablePointLookups) recheckChainEvidenceAnchor(ctx context.Context, lookup recipeSourceLookup, key string) error {
	k, err := recipeParseChainEvidenceKey(key)
	if err != nil {
		return err
	}
	if k.Kind != "anchor" {
		return ctx.Err()
	}
	t, err := r.chainTransport(ctx, lookup)
	if err != nil {
		return err
	}
	if ctx.Done() != t.ctx.Done() {
		return fmt.Errorf("chain evidence read requires its original cancellation scope; create a new transport")
	}
	t.readAnchors = map[int64]string{}
	return t.anchor(ctx, k.Height, k.Hash)
}

func (r *recipeTablePointLookups) readChainEvidence(ctx context.Context, lookup recipeSourceLookup, key string) (recipeOrderedValue, error) {
	t, err := r.chainTransport(ctx, lookup)
	if err != nil {
		return recipeOrderedValue{}, err
	}
	value, err := t.Read(ctx, key)
	if err != nil {
		return recipeOrderedValue{}, err
	}
	result := recipeChainEvidenceResult{Value: value}
	// Retain the claimed checked snapshot as evidence; explicit controller
	// anchor reads choose relationship error precedence. Import/publication
	// independently rechecks every retained anchor before committing anything.
	if value.Object["confirmed_state"].Text == "unspent_at_snapshot" && value.Object["snapshot_present"].Bool {
		height, hash := int64(value.Object["snapshot_height"].Uint), value.Object["snapshot_hash"].Text
		if old := t.readAnchors[height]; old != "" && old != hash {
			return recipeOrderedValue{}, fmt.Errorf("conflicting no-spend snapshot anchor")
		}
		t.readAnchors[height] = hash
	}
	receipt := recipeChainEvidenceReceipt{Profile: recipeChainEvidenceProfile, Lookup: lookup, Key: key, ValueHash: indexDigest(value), Blocks: []parcelReplayBlock079{}}
	root := filepath.Join(r.a.dataDir, "indexes", "recipe-chain-evidence-v1")
	addBlob := func(role string, raw []byte) error {
		hash := recipeStoreHash(raw)
		folder := filepath.Join(root, "blobs")
		if err := recipeStorePutImmutable(folder, hash, raw); err != nil {
			return err
		}
		result.Blobs = append(result.Blobs, recipeSourceBlobInput{Ref: recipeSourceBlob{Role: role, Hash: hash, Bytes: int64(len(raw))}, Path: filepath.Join(folder, hash+".json")})
		return nil
	}
	heights := make([]int64, 0, len(t.readAnchors))
	for height := range t.readAnchors {
		heights = append(heights, height)
	}
	sort.Slice(heights, func(i, j int) bool { return heights[i] < heights[j] })
	for _, height := range heights {
		hash := t.readAnchors[height]
		if prior := r.anchors[height]; prior != "" && prior != hash {
			return recipeOrderedValue{}, fmt.Errorf("chain evidence source anchor changed")
		}
		r.anchors[height] = hash
		result.Evidence = append(result.Evidence, recipeTablePointEvidence{Height: height, BlockHash: hash})
	}
	heights = heights[:0]
	for height := range t.readBlocks {
		heights = append(heights, height)
	}
	sort.Slice(heights, func(i, j int) bool { return heights[i] < heights[j] })
	for _, height := range heights {
		b := t.readBlocks[height]
		raw, _, e := exactVerifiedBlockPayload(b)
		if e != nil {
			return recipeOrderedValue{}, e
		}
		receipt.Blocks = append(receipt.Blocks, parcelReplayBlock079{Height: height, Hash: b.Hash, SHA256: recipeStoreHash(raw)})
		if e = addBlob("block", raw); e != nil {
			return recipeOrderedValue{}, e
		}
	}
	if value.Object["confirmed_state"].Text == "unspent_at_snapshot" {
		capture, _ := t.resolver.backend.(*parcelCaptureBackend079)
		if lazy, ok := t.resolver.backend.(*recipeChainEvidenceLazyBackend); ok {
			capture = lazy.capture
		}
		if capture == nil || capture.negative == nil {
			return recipeOrderedValue{}, fmt.Errorf("complete selected no-spend attestation required")
		}
		receipt.Negative = capture.negative
		raw, e := os.ReadFile(parcelScanAttestationPath079(r.a.dataDir, capture.negative.Attestation))
		if e != nil {
			return recipeOrderedValue{}, e
		}
		if e = addBlob("attestation", raw); e != nil {
			return recipeOrderedValue{}, e
		}
	}
	raw, err := json.Marshal(receipt)
	if err != nil {
		return recipeOrderedValue{}, err
	}
	if err = addBlob("receipt", raw); err != nil {
		return recipeOrderedValue{}, err
	}
	if r.chainFacts == nil {
		r.chainFacts = map[string]recipeChainEvidenceResult{}
	}
	r.chainFacts[recipeParentPointCacheKey(lookup, key)] = result
	return value, ctx.Err()
}
