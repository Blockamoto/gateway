package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Synthetic committed receipts isolate lookup identity and selection; they do
// not claim to revalidate the real historical Bitcoin blocks in this test.
func contextualTransactionFixture(t *testing.T, from, to int64, counts map[string]int, duplicates map[int64]bool) (*app, string, map[int64]string) {
	t.Helper()
	root := t.TempDir()
	id := testID(990001)
	headers := make([]byte, (to+1)*80)
	blocks := make([]blockView, 0, to-from+1)
	hashes := map[int64]string{}
	previous := ""
	for h := from; h <= to; h++ {
		header := headers[h*80 : (h+1)*80]
		header[0], header[1], header[2] = byte(h), byte(h>>8), byte(h>>16)
		hash := hash256(header)
		txid := testID(uint64(h) + 1000000)
		if duplicates[h] {
			txid = id
		}
		block := satIndexTestBlock(h, previous, testCoinbase(txid, 100))
		block.Hash = reverseHex(hash[:])
		blocks = append(blocks, block)
		hashes[h] = block.Hash
		previous = block.Hash
	}
	for index, count := range counts {
		store, err := openIndexStore(root, index)
		if err != nil {
			t.Fatal(err)
		}
		for _, block := range blocks[:count] {
			if index == "blocks" {
				// These fabricated headers isolate BIP30 identity selection. Save
				// an explicit legacy decoded receipt; they are not raw wire blocks.
				ids := make([]string, len(block.Transactions))
				for i, tx := range block.Transactions {
					ids[i] = tx.TxID
				}
				err = store.commitPreparedIndexBatch(indexBatch{PreviousBlockHash: block.PreviousBlockHash, Bitcoin: &bitcoinIndexBlock{VerifierVersion: blockVerifierVersion, TxIDs: ids, Transactions: block.Transactions}}, block.Height, block.Hash, from, "ephemeral")
			} else {
				err = archiveLocatorBlock064(store, block)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		if index == "blocks" {
			installLegacyRawLocators(t, store)
		}
	}
	path := filepath.Join(root, "headers.bin")
	if err := os.WriteFile(path, headers, 0600); err != nil {
		t.Fatal(err)
	}
	a := &app{dataDir: root, headersPath: path, settings: appSettings{CoreDisabled: true, CoreMountDisabled: true, NetworkDisabled: true}, status: appStatus{HeaderCount: to + 1, HeaderHeight: to}, cacheIndex: newCacheIndex()}
	return a, id, hashes
}

// The public locator is retired. Verify the independently supported, read-only
// archive lookup and the available decoded evidence at that exact position.
func checkArchivedCoinbase065(t *testing.T, a *app, id string, height int64, hash string, decoded bool) {
	t.Helper()
	ctx := context.Background()
	loc, ok, err := a.indexedInscriptionTransactionContext(ctx, strings.ToUpper(id), hash)
	if err != nil || !ok || loc.Height != height || loc.BlockHash != hash || loc.TxIndex != 0 || loc.TxID != id {
		t.Fatal("archive lost the block-qualified transaction", loc, ok, err)
	}
	store, err := indexStoreHead(a.dataDir, "blocks")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := store.bitcoinLocatorRecordsReadOnly(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, r := range rows {
		batch, current, err := a.validatedLocatorBatch(ctx, store, r)
		if err != nil {
			t.Fatal(err)
		}
		if !current || r.Height != loc.Height {
			continue
		}
		block, err := a.decodedIndexBlockContext(ctx, store, batch)
		if err != nil || block.Height != loc.Height || block.Hash != loc.BlockHash || block.SourceNetwork != "local_index" || len(block.Transactions) != 1 || block.Transactions[0].TxID != id || !block.Transactions[0].Coinbase {
			t.Fatal("wrong retained coinbase bytes", r, err)
		}
		count++
	}
	if (count == 1) != decoded || count > 1 {
		t.Fatalf("height %d has %d matching decoded transactions, expected availability %v", height, count, decoded)
	}
}

func Test065ContextualBIP30LookupPreservesPublicAmbiguity(t *testing.T) {
	const first, replacement = int64(91812), int64(91842)
	a, id, hashes := contextualTransactionFixture(t, first, replacement, map[string]int{"blocks": int(replacement - first + 1)}, map[int64]bool{first: true, replacement: true})
	if _, found, err := a.indexedInscriptionTransactionContext(context.Background(), id, ""); !found || err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatal("unqualified archive lookup chose an incarnation", found, err)
	}
	checkArchivedCoinbase065(t, a, id, first, hashes[first], true)
	checkArchivedCoinbase065(t, a, id, replacement, hashes[replacement], true)
	if !releaseFeatureAvailable("tx-locator") {
		assertNoPublicTXLocator064(t, a, id, -1)
	} else if _, found, err := a.indexedTransaction(id); !found || err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatal("public txid-only lookup chose an incarnation", found, err)
	}
	for _, tc := range []struct{ before, want int64 }{{first, first}, {replacement - 1, first}, {replacement, replacement}, {replacement + 10, replacement}} {
		for _, h := range []int64{first, replacement} {
			if transactionFitsHeightContext(h, true, tc.before) != (h == tc.want) {
				t.Fatalf("at %d: wrong eligibility for %d, expected only %d", tc.before, h, tc.want)
			}
		}
		if !releaseFeatureAvailable("tx-locator") {
			assertNoPublicTXLocator064(t, a, id, tc.before)
			if evidence, err := (contextSatlineBackend{appSatlineBackend{a}, context.Background()}).Transaction(id, tc.before); err == nil || evidence.BlockHash != "" {
				t.Fatal("retired provider exposed a historical incarnation", evidence, err)
			}
			continue
		}
		r, found, err := a.indexedTransactionBeforeContext(context.Background(), strings.ToUpper(id), tc.before)
		if err != nil || !found || !r.TransactionVerified || r.Height != tc.want || r.BlockHash != hashes[tc.want] || r.Transaction.TxID != id {
			t.Fatalf("before %d: %+v found=%v err=%v", tc.before, r, found, err)
		}
		// The production Satline provider must use the same contextual route,
		// with both raw-block storage and all network providers absent.
		evidence, err := (contextSatlineBackend{appSatlineBackend{a}, context.Background()}).Transaction(id, tc.before)
		if err != nil || evidence.Height != tc.want || evidence.BlockHash != hashes[tc.want] || evidence.Source != "local_index" {
			t.Fatalf("provider before %d: %+v err=%v", tc.before, evidence, err)
		}
	}
	if _, found, err := a.indexedTransactionBeforeContext(context.Background(), id, first-1); err != nil || found {
		t.Fatal("future incarnation escaped consuming height", found, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (appSatlineBackend{a}).transactionContext(ctx, id, replacement); !errors.Is(err, context.Canceled) {
		t.Fatal("contextual provider ignored cancellation", err)
	}
}

// Exercise the live Table lookup through a reopened partial backfill. Use the
// block 1 coinbase twice with a synthetic parent link in the second projection.
// The projected TXIDs and their Merkle roots match. This models a historical
// collision, not a claim that these headers form a proof-of-work chain.
func tableRepeatedCoinbase065(t *testing.T, fields []string, completeAt int64) *bitcoinFieldSet {
	t.Helper()
	ctx := context.Background()
	raw, err := os.ReadFile("experiment-b/fixtures/1.raw")
	if err != nil {
		t.Fatal(err)
	}
	digest := hash256(raw[:80])
	project := func(from, to int64, selection []string) *bitcoinFieldSet {
		t.Helper()
		f, err := parseBitcoinFields(selection)
		if err != nil {
			t.Fatal(err)
		}
		s := &bitcoinFieldSet{meta: newBitcoinFieldMeta(from, to, f)}
		for h := from; h <= to; h++ {
			s.headers = append(s.headers, bitcoinHeaderRecord{Header: [80]byte(raw), Start: s.cursor()})
			if f.has("transactions") {
				block, err := parseBlockDetailed(h, reverseHex(digest[:]), raw[:80], raw, "fixture", false)
				if err != nil {
					t.Fatal(err)
				}
				if err := s.addBody(ctx, &block); err != nil {
					t.Fatal(err)
				}
			}
			if h == 2 {
				copy(s.headers[len(s.headers)-1].Header[4:36], digest[:])
			}
		}
		s.txOrder = bitcoinOrder(len(s.transactions), s.txLess)
		s.inputOrder = bitcoinOrder(len(s.inputs), s.inputLess)
		return s
	}
	s := project(1, 2, fields)
	if completeAt > 0 {
		p := project(completeAt, completeAt, []string{"header", "transactions", "inputs", "outputs", "value_sats"})
		s.segments = map[int64]*bitcoinFieldSet{completeAt: p}
		s.additional = p.meta.Fields &^ s.meta.Fields
	}
	buf, err := s.encode()
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := decodeBitcoinFields(ctx, buf)
	if err != nil {
		t.Fatal(err)
	}
	return reopened
}

func Test065ContextualLookupDoesNotAttachOlderDecodedIncarnation(t *testing.T) {
	for _, h := range []int64{1, 2} {
		s := tableRepeatedCoinbase065(t, []string{"header", "transactions", "inputs"}, h)
		q := bitcoinFieldQuery{height: -1, lookup: true, txid: s.transactions[0].TxID, vout: -1}
		txs := emptyBitcoinResult()
		if err := s.query(q, &txs); err != nil || len(txs.Rows) != 2 || txs.Rows[0]["height"] != int64(1) || txs.Rows[1]["height"] != int64(2) || txs.Rows[0]["block_hash"] == txs.Rows[1]["block_hash"] {
			t.Fatal("duplicate transactions lost their distinct positions", txs, err)
		}
		q.vout = 0
		out := emptyBitcoinResult()
		if err := s.query(q, &out); err != nil || len(out.Rows) != 1 || out.Rows[0]["height"] != h || len(out.Spends) != 0 {
			t.Fatal("outpoint attached the wrong saved evidence", out, err)
		}
		if out.SpendStatus != "ambiguous" {
			t.Errorf("two saved TXIDs with output backfilled only at %d reported %q, want ambiguous", h, out.SpendStatus)
		}
	}
	a, id, hashes := contextualTransactionFixture(t, 0, 1, map[string]int{"blocks": 1, "tx-locator": 2}, map[int64]bool{0: true, 1: true})
	checkArchivedCoinbase065(t, a, id, 0, hashes[0], true)
	checkArchivedCoinbase065(t, a, id, 1, hashes[1], false)
	if !releaseFeatureAvailable("tx-locator") {
		assertNoPublicTXLocator064(t, a, id, 0)
		assertNoPublicTXLocator064(t, a, id, 1)
		return
	}
	r, found, err := a.indexedTransactionBeforeContext(context.Background(), id, 1)
	if err != nil || !found || r.Height != 1 || r.BlockHash != hashes[1] || r.TransactionVerified || r.Transaction.TxID != "" || r.ResolutionState != "located_bytes_unavailable" {
		t.Fatal("new locator inherited old decoded evidence", r, found, err)
	}
	r, found, err = a.indexedTransactionBeforeContext(context.Background(), id, 0)
	if err != nil || !found || !r.TransactionVerified || r.Height != 0 || r.BlockHash != hashes[0] {
		t.Fatal("older bounded lookup lost its own retained bytes", r, found, err)
	}
}

func Test065ContextualPartialIndexCannotResurrectDisplacedCoinbase(t *testing.T) {
	const first, replacement = int64(91812), int64(91842)
	a, id, hashes := contextualTransactionFixture(t, first, first, map[string]int{"blocks": 1}, map[int64]bool{first: true})
	checkArchivedCoinbase065(t, a, id, first, hashes[first], true)
	if !transactionFitsHeightContext(first, true, replacement-1) || transactionFitsHeightContext(first, true, replacement) || !transactionFitsHeightContext(first, false, replacement) {
		t.Fatal("BIP30 must displace only the older coinbase, starting at replacement")
	}
	// With headers but no transaction rows in the later block, Table
	// cannot rule out a replacement or a spend. Keep the known row and gap.
	s := tableRepeatedCoinbase065(t, []string{"header"}, 1)
	older, _ := s.at(1)
	out := emptyBitcoinResult()
	s.summary(&out)
	if err := s.query(bitcoinFieldQuery{height: -1, lookup: true, txid: older.transactions[0].TxID, vout: 0}, &out); err != nil {
		t.Fatal(err)
	}
	if out.SpendStatus != "unknown" || out.State != "partial" || out.AsOf == nil || *out.AsOf != 2 || len(out.Rows) != 1 || out.Rows[0]["height"] != int64(1) || len(out.Gaps) != 1 || out.Gaps[0] != (bitcoinSpan{2, 2}) {
		t.Fatal("missing transaction history allowed an unverified spend status", out)
	}
	if _, found, err := a.indexedTransactionBeforeContext(context.Background(), id, replacement); err != nil || found {
		t.Fatal("partial coverage invented the pre-BIP30 incarnation after replacement", found, err)
	}
	if !releaseFeatureAvailable("tx-locator") {
		assertNoPublicTXLocator064(t, a, id, replacement-1)
	} else if _, found, err := a.indexedTransactionBeforeContext(context.Background(), id, replacement-1); err != nil || !found {
		t.Fatal("valid pre-replacement context lost", found, err)
	}
	if evidence, err := (contextSatlineBackend{appSatlineBackend{a}, context.Background()}).Transaction(id, replacement); err == nil {
		t.Fatal("provider fallback resurrected displaced incarnation", evidence)
	}
}
