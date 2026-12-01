package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

type chainEvidenceCountingBackend struct {
	*memorySatlineBackend
	amountRequests int
	blockHook      func()
}

func (b *chainEvidenceCountingBackend) BlockByHeight(h int64) (blockView, error) {
	if b.blockHook != nil {
		b.blockHook()
	}
	return b.memorySatlineBackend.BlockByHeight(h)
}

func (b *chainEvidenceCountingBackend) Transaction(id string, before int64) (satlineTxEvidence, error) {
	b.amountRequests++
	return b.memorySatlineBackend.Transaction(id, before)
}

func TestRecipeChainEvidenceCanonicalPaging(t *testing.T) {
	hash := strings.Repeat("a", 64)
	for _, key := range []string{"", "other/1/" + hash, "block/01", "block/-1", "tx/1/" + hash + "/01", "outputs/1/" + hash + "/0/2147483648", "block/1/" + strings.ToUpper(hash), "spend/1/" + hash + "/0/" + hash + "/0/0/2/" + hash + "/extra"} {
		if _, err := recipeParseChainEvidenceKey(key); err == nil {
			t.Fatal("accepted malformed key", key)
		}
	}
	tx := transactionView{TxID: strings.Repeat("b", 64)}
	for i := 0; i < 513; i++ {
		tx.Inputs = append(tx.Inputs, inputView{N: i, PrevTxID: strings.Repeat("c", 64), PrevVout: uint32(i)})
		tx.Outputs = append(tx.Outputs, outputView{ValueSats: uint64(i), ScriptPubKey: "6a51"})
	}
	blocks := map[int64]blockView{1: {Height: 1, Hash: hash, Transactions: []transactionView{tx}}}
	for _, kind := range []string{"inputs", "outputs"} {
		for page, count := range []int{256, 256, 1} {
			key := fmt.Sprintf("%s/1/%s/0/%d", kind, hash, page)
			v, err := recipeChainEvidenceRawValue(key, blocks)
			if err != nil || len(v.Object["items"].List) != count || v.Object["first_index"].Uint != uint64(page*256) || v.Object["total_count"].Uint != 513 || v.Object["has_next"].Bool != (page < 2) {
				t.Fatal(key, v, err)
			}
			for i, item := range v.Object["items"].List {
				if item.Object["index"].Uint != uint64(page*256+i) {
					t.Fatal("page skipped raw ordinal")
				}
			}
		}
		if _, err := recipeChainEvidenceRawValue(fmt.Sprintf("%s/1/%s/0/3", kind, hash), blocks); err == nil {
			t.Fatal("out-of-range page became empty absence")
		}
	}
}

func TestRecipeChainEvidenceOwnedRawLazyAmountsAndAnchors(t *testing.T) {
	block, _ := recipeDependencyReferenceBlock(t)
	original := block.Transactions[0].Outputs[0].ValueSats
	changed := block
	changed.Transactions = append([]transactionView(nil), block.Transactions...)
	changed.Transactions[0].Outputs = append([]outputView(nil), block.Transactions[0].Outputs...)
	changed.Transactions[0].Outputs[0].ValueSats++
	backend := &chainEvidenceCountingBackend{memorySatlineBackend: &memorySatlineBackend{blocks: map[int64]blockView{block.Height: changed}, tip: block.Height}}
	resolver := newSatlineResolver(backend)
	ctx := context.Background()
	resolver.ctx = ctx
	resolver.cacheBlock(changed)
	selected := block.Hash
	transport, err := newRecipeChainEvidenceTransport(ctx, resolver, func(h int64) (string, error) {
		if h != block.Height {
			return "", fmt.Errorf("no selected fixture header")
		}
		return selected, nil
	}, block.Height, block.Hash)
	if err != nil {
		t.Fatal(err)
	}
	prefix := strconv.FormatInt(block.Height, 10) + "/" + block.Hash
	read := func(key string) recipeOrderedValue {
		t.Helper()
		v, e := transport.Read(ctx, key)
		if e != nil || !v.Object["ok"].Bool {
			t.Fatal(key, v, e)
		}
		return v
	}
	read("anchor/" + prefix)
	page := read("outputs/" + prefix + "/0/0")
	if page.Object["items"].List[0].Object["value"].Uint != original {
		t.Fatal("mutable decoded value replaced owned raw Bitcoin value")
	}
	read("transactions/" + prefix + "/0")
	read("inputs/" + prefix + "/1/0")
	if backend.amountRequests != 0 {
		t.Fatal("metadata/page reads acquired unrelated amounts")
	}
	positions := map[string]bool{}
	for _, tx := range block.Transactions {
		positions[tx.TxID] = true
	}
	requested := false
	for ti, tx := range block.Transactions {
		for vi, in := range tx.Inputs {
			if !in.Coinbase && !positions[in.PrevTxID] && !requested {
				v, e := transport.Read(ctx, fmt.Sprintf("value/%s/%d/%d", prefix, ti, vi))
				if e != nil || v.Object["ok"].Bool || v.Object["error"].Text == "" || backend.amountRequests != 1 {
					t.Fatal("unavailable amount is explicit knowledge", v, e, backend.amountRequests)
				}
				requested = true
			}
		}
	}
	if !requested {
		t.Fatal("fixture did not exercise missing historical amount")
	}
	selected = strings.Repeat("f", 64)
	read("outputs/" + prefix + "/0/0") // admitted immutable raw fact; no implicit policy recheck
	v, e := transport.Read(ctx, "anchor/"+prefix)
	if e != nil || v.Object["ok"].Bool || v.Object["error"].Text != fmt.Sprintf("block at height %d is not on the selected chain", block.Height) {
		t.Fatal("explicit selected recheck did not detect replacement", v, e)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, e = transport.Read(canceled, "block/"+prefix); !errors.Is(e, context.Canceled) {
		t.Fatal("cancellation became evidence absence", e)
	}
	copyBlock := changed
	copyBlock.verifiedRaw = nil
	copyBlock.verifiedRawProof = nil
	badResolver := newSatlineResolver(&memorySatlineBackend{blocks: map[int64]blockView{block.Height: copyBlock}})
	badResolver.ctx = ctx
	badResolver.cacheBlock(copyBlock)
	bad, err := newRecipeChainEvidenceTransport(ctx, badResolver, func(int64) (string, error) { return block.Hash, nil }, block.Height, block.Hash)
	if err != nil {
		t.Fatal(err)
	}
	if _, e = bad.Read(ctx, "block/"+prefix); !errors.Is(e, errRecipeChainEvidenceInvalid) {
		t.Fatal("forged reconstructed source supplied checked chain evidence", e)
	}
}

func TestRecipeChainEvidenceMidProviderCancellation(t *testing.T) {
	block, _ := recipeDependencyReferenceBlock(t)
	ctx, cancel := context.WithCancel(context.Background())
	backend := &chainEvidenceCountingBackend{memorySatlineBackend: &memorySatlineBackend{blocks: map[int64]blockView{block.Height: block}}, blockHook: cancel}
	resolver := newSatlineResolver(backend)
	resolver.ctx = ctx
	transport, err := newRecipeChainEvidenceTransport(ctx, resolver, func(int64) (string, error) { return block.Hash, nil }, block.Height, block.Hash)
	if err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("block/%d/%s", block.Height, block.Hash)
	if value, err := transport.Read(ctx, key); !errors.Is(err, context.Canceled) || value.Kind != "" {
		t.Fatal("provider cancellation lost identity or produced fact", value, err)
	}
	base := context.Background()
	resolver = newSatlineResolver(backend)
	transport, err = newRecipeChainEvidenceTransport(base, resolver, func(int64) (string, error) { return block.Hash, nil }, block.Height, block.Hash)
	if err != nil {
		t.Fatal(err)
	}
	shorter, stop := context.WithCancel(base)
	defer stop()
	if _, err = transport.Read(shorter, key); err == nil || !strings.Contains(err.Error(), "constructor cancellation scope") {
		t.Fatal("silently admitted non-propagating read cancellation scope", err)
	}
}
