package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Frozen singleton JSON, generated independently from the 60a085a wire
// layouts using SHA-256 over compact JSON and the mainnet block vectors.
// Keep these commitments independent of the application writer.
const (
	migration079Locator0      = `{"transactions":{"block":{"height":0,"tx count":1,"tx":[{"0":"4a5e1e4baab89f3a32518a88c31bc87f618f76673e2cc77ab2127b7afdeda33b"}]},"completeness":"complete","selection":"all"},"checkpoint":{"schema":1,"definition":"tx-locator","version":2,"rule_hash":"bd3006d8a88506a3d90933ec6487315a760c2852d6a63ebb3aeb3aafe671c6f5","network":"bitcoin-mainnet","from":0,"height":0,"block_hash":"000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f","previous_commitment":"","dependency_fingerprint":"83ae777a472360c8621a6488e667b0c9caae7126617a2cc272295a77f931bb97","records_hash":"25aa681d2e2ef586f0c8fc6663ff04378c96a80df43e36d02238c3de12beb123","commitment":"007b897caacc34fcc3383418e0b43d17bbd9851a299674d0831590c0746d0414"},"previous_block_hash":"0000000000000000000000000000000000000000000000000000000000000000"}`
	migration079Locator1      = `{"transactions":{"block":{"height":1,"tx count":1,"tx":[{"0":"0e3e2357e806b6cdb1f70b54c3a3a17b6714ee1f0e68bebb44a74b1efd512098"}]},"completeness":"complete","selection":"all"},"checkpoint":{"schema":1,"definition":"tx-locator","version":2,"rule_hash":"bd3006d8a88506a3d90933ec6487315a760c2852d6a63ebb3aeb3aafe671c6f5","network":"bitcoin-mainnet","from":1,"height":1,"block_hash":"00000000839a8e6886ab5951d76f411475428afc90947ee320161bbf18eb6048","previous_commitment":"","dependency_fingerprint":"428823df15218ea8fdf6eb504e45d1ad971c6141d63aee59ac5334c91cd8ef6b","records_hash":"6b8f46474a99241d428790cbca9ef89c75ffd23d352596b92fc9c3693bf7dbea","commitment":"459213013a7e1028138854a79083dbb3e643ae4d6268a2ec784ce8ed10811081"},"previous_block_hash":"000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f"}`
	migration079Locator1Wrong = `{"transactions":{"block":{"height":1,"tx count":1,"tx":[{"0":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}]},"completeness":"complete","selection":"all"},"checkpoint":{"schema":1,"definition":"tx-locator","version":2,"rule_hash":"bd3006d8a88506a3d90933ec6487315a760c2852d6a63ebb3aeb3aafe671c6f5","network":"bitcoin-mainnet","from":1,"height":1,"block_hash":"00000000839a8e6886ab5951d76f411475428afc90947ee320161bbf18eb6048","previous_commitment":"","dependency_fingerprint":"428823df15218ea8fdf6eb504e45d1ad971c6141d63aee59ac5334c91cd8ef6b","records_hash":"f410e6834fa0c3ec9a8bf503dc98a70fbc9531cbca9bec6a2b3b5417b985abfa","commitment":"53ef364786b7a37074e632a3352251c5c9d5bdeb150381c7496fc9eb46610bc0"},"previous_block_hash":"000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f"}`
	migration079Bridge1       = `{"schema":1,"height":1,"block_hash":"00000000839a8e6886ab5951d76f411475428afc90947ee320161bbf18eb6048","transactions":[{"txid":"0e3e2357e806b6cdb1f70b54c3a3a17b6714ee1f0e68bebb44a74b1efd512098","tx_index":0,"output_count":1,"coinbase":true}]}`
	migration079Spender1      = `{"spenders":{"version":3,"rows":[],"transaction_count":1,"output_counts":[1],"locator_ref":"d243c48c57c7ff944bab4eda35499c35119145a01b73285e86ef478dbf05b697"},"checkpoint":{"schema":1,"definition":"txo-spender","version":1,"rule_hash":"ee7c456419630faab86e3794fdeaebf4e3b1fca14e15d1ef3933133aa7dc2cce","network":"bitcoin-mainnet","from":1,"height":1,"block_hash":"00000000839a8e6886ab5951d76f411475428afc90947ee320161bbf18eb6048","previous_commitment":"","dependency_fingerprint":"44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a","records_hash":"d23a4958b70eca2a1d939dbaf4b3295a1c15be30326527dd57e5a0dfadac967a","commitment":"e88d87c180a26eb836a548b2bd52eb4c817616ce01fadd1cac8231eb1a63c4b5"},"previous_block_hash":"000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f"}`
	migration079Bridge170     = `{"schema":1,"height":170,"block_hash":"00000000d1145790a8694403d4063f323d499e655c83426834d4ce2f8dd4a2ee","transactions":[{"txid":"b1fea52486ce0c62bb442b530a3f0132b826c74e473d1f2c220bfa78111c5082","tx_index":0,"output_count":1,"coinbase":true},{"txid":"f4184fc596403b9d638783cf57adfe4c75c605f6356fbc91338530e9831e9e16","tx_index":1,"output_count":2}]}`
	migration079Spender170    = `{"spenders":{"version":3,"rows":[{"vout":0,"tx_index":1,"vin":0}],"transaction_count":2,"output_counts":[1,2],"locator_ref":"f331a0b26561a129978efa6a55184a92702db2424e11d8715184d64400c12056","pending_translations":[{"row":0,"prev_txid":"0437cd7f8525ceed2324359c2d0ba26006d92d856a9c20fa0241106ee5a597c9"}]},"checkpoint":{"schema":1,"definition":"txo-spender","version":1,"rule_hash":"ee7c456419630faab86e3794fdeaebf4e3b1fca14e15d1ef3933133aa7dc2cce","network":"bitcoin-mainnet","from":170,"height":170,"block_hash":"00000000d1145790a8694403d4063f323d499e655c83426834d4ce2f8dd4a2ee","previous_commitment":"","dependency_fingerprint":"44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a","records_hash":"49c9c0edfb8b465faa05e45461133ddf2f6a529fe130271065ab524c6361c162","commitment":"a570d71a159b2331c12c8e1bc55a61626d432edfa08cfe77cae85f3b483c4cc3"},"previous_block_hash":"000000002a22cfee1f2c846adbd12b3e183d4f97683f85dad08a79780a84bd55"}`
)

func migration079WriteFrozen(t *testing.T, root, raw string, point bool) indexBatch {
	t.Helper()
	var b indexBatch
	if err := json.Unmarshal([]byte(raw), &b); err != nil {
		t.Fatal(err)
	}
	c := b.Checkpoint
	folder := filepath.Join(root, "indexes", "browse", c.Definition)
	if err := os.MkdirAll(filepath.Join(folder, "commits"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "commits", c.Commitment+".json"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	if point {
		p := indexBrowseTXPoint{Schema: 2, Height: c.Height, BlockHash: c.BlockHash, Commitment: c.Commitment, Packed: true}
		p.Digest = browseTXPointDigest(p)
		w := indexBrowseTXPointWindow{Schema: 3, Window: 0, Points: []indexBrowseTXPoint{p}}
		w.Digest = browseTXPointWindowDigest(w)
		if err := atomicWriteJSON(browseTXPointWindowPath(root, c.Height), w); err != nil {
			t.Fatal(err)
		}
	} else {
		key := map[int64]string{0: "0", 1: "1", 170: "170"}[c.Height]
		if err := atomicWriteJSON(filepath.Join(folder, "head.json"), indexBrowseHead{Schema: 1, Blocks: map[string]string{key: c.Commitment}}); err != nil {
			t.Fatal(err)
		}
	}
	if b.Spenders != nil {
		rawBridge := map[int64]string{1: migration079Bridge1, 170: migration079Bridge170}[c.Height]
		dir := filepath.Join(root, "indexes", "tx-locator", "txio-translation-v1", "commits")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, b.Spenders.LocatorRef+".json"), []byte(rawBridge), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return b
}
func TestMigration079CompareSparse(t *testing.T) {
	a := migration079Fixture(t)
	migration079RetainOne(t, a)
	migration079WriteFrozen(t, a.dataDir, migration079Locator0, false)
	migration079WriteFrozen(t, a.dataDir, migration079Locator1, true)
	spender := migration079WriteFrozen(t, a.dataDir, migration079Spender1, false)
	before := migration079Files(t, a.dataDir)
	stage := filepath.Join(t.TempDir(), "comparison")
	run := func(action string, out io.Writer) error {
		return runMigration079([]string{action, "-source", a.dataDir, "-stage", stage}, out)
	}
	if err := run("stage", io.Discard); err != nil {
		t.Fatal(err)
	}
	baseline := migration079Files(t, stage)
	var out bytes.Buffer
	if err := run("compare", &out); err != nil {
		t.Fatal(err)
	}
	var report migration079Comparison
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	l, s := report.Locator, report.Spender
	if l.State != "partial" || l.ComparedRows != 1 || l.ComparedBlocks != 1 || l.LegacyOnlyBlocks != 1 || l.FirstLegacyOnly == nil || *l.FirstLegacyOnly != 0 ||
		s.State != "matched" || s.ComparedBlocks != 1 || s.ComparedRows != 0 || s.StageOnlyBlocks != 0 {
		t.Fatal(report)
	}
	if !reflect.DeepEqual(before, migration079Files(t, a.dataDir)) || !reflect.DeepEqual(baseline, migration079Files(t, stage)) {
		t.Fatal("comparison changed a profile")
	}
	// A correctly rehashed singleton with the wrong answer must still fail.
	migration079WriteFrozen(t, a.dataDir, migration079Locator1Wrong, true)
	if err := run("compare", io.Discard); err == nil {
		t.Fatal("accepted a conflicting locator")
	}
	migration079WriteFrozen(t, a.dataDir, migration079Locator1, true)
	if err := os.WriteFile(filepath.Join(a.dataDir, "indexes", "tx-locator", "txio-translation-v1", "commits", spender.Spenders.LocatorRef+".json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run("compare", io.Discard); err == nil {
		t.Fatal("accepted corrupted translation")
	}
	if !reflect.DeepEqual(baseline, migration079Files(t, stage)) {
		t.Fatal("failed comparison modified staging")
	}
	if err := runMigration079([]string{"rollback", "-stage", stage}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := run("compare", io.Discard); err == nil {
		t.Fatal("retired receipt used")
	}
}

func TestMigration079CompareMalformed(t *testing.T) {
	a := migration079Fixture(t)
	raw := mainnetBlockOne(t)
	headers, err := os.ReadFile(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	reader := &indexStore{profileRoot: a.dataDir, dir: a.dataDir}
	for _, commit := range []string{"../other", "", strings.Repeat("x", 64)} {
		if _, _, err := migration079CompareHeight(reader, nil, nil, migration079Member{Commit: commit}, headers, 1, nil, nil); err == nil {
			t.Fatal("invalid commitment accepted")
		}
	}
	sum := hash256(raw[:80])
	r := bTrackResult{Height: 1, Hash: reverseHex(sum[:]), Transactions: []bTrackTransaction{{Index: 0, ID: indexDigest("a")}}}
	txs := []bTXIOTx{{}}
	for _, p := range []*indexSpenderBlock{
		nil, {Version: 0, Origins: []txioOrigin{{}, {}}}, {Version: 2}, {Version: 3, TransactionCount: 1, LocatorRef: indexDigest("bad")}, {Version: 3, TransactionCount: 1, OutputCounts: []uint32{1}, LocatorRef: "../x"},
	} {
		if migration079CompareSpends(reader, indexBatch{Spenders: p}, r, txs, headers, nil) == nil {
			t.Fatal("accepted malformed spend inventory", p)
		}
	}
	if migration079CompareSpends(reader, indexBatch{Spenders: &indexSpenderBlock{}}, r, append(txs, bTXIOTx{}), headers, nil) == nil {
		t.Fatal("missing transaction inventory accepted")
	}
}
