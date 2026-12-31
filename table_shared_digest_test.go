package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

// Check a stopped, disposable candidate produced by test-shared-candidate.py.
// Unlike the direct engine replay, reconstruct every coin through the
// published Transactions data and the Chain State reader. No raw block or
// private recipe is used. Keep the probe out of ordinary fast test runs.
func TestRC12PublishedCoins(t *testing.T) {
	root := os.Getenv("GATEWAY_RC12_SHARED_DIGEST")
	if root == "" {
		t.Skip("set GATEWAY_RC12_SHARED_DIGEST to a stopped, disposable shared profile")
	}
	ctx := t.Context()
	height, err := strconv.ParseInt(os.Getenv("GATEWAY_ENGINE_LAST_HEIGHT"), 10, 64)
	if err != nil || height < 1 || height > 250000 || !filepath.IsAbs(root) {
		t.Fatal("require an absolute path and checkpoint height 1..250000")
	}
	marker, err := os.ReadFile(filepath.Join(root, candidateProfileFile))
	if err != nil || string(marker) != candidateProfileData {
		t.Fatal("unexpected candidate profile", err)
	}
	a := &app{dataDir: root, headersPath: filepath.Join(root, "headers", "headers.bin"), sourcesOnly: candidateStartsBlank()}
	p, err := a.pinTableStoreLocked()
	if err != nil || p.legacyTransactions {
		t.Fatal("expected shared profile", err)
	}
	if err = p.pinTransactions(); err != nil {
		t.Fatal(err)
	}
	if err = p.resolveTimeline(); err != nil {
		t.Fatal(err)
	}
	if p.book.commonThrough() != height || p.fromSources() && len(p.book.Roles) != 6 {
		t.Fatal("incomplete Transactions or missing assignments")
	}
	v, err := a.openBlockHashesLocked()
	if err != nil {
		t.Fatal(err)
	}
	defer v.close()
	type entry struct {
		key  [36]byte
		coin currentCoin
	}
	// Preserve wire-key order for the digest, visit positions in physical
	// order so the same saved column chunks can serve adjacent requests.
	var coins []entry
	var total, rows uint64
	err = p.readCoins(ctx, func(db *tableStateDB, h stateHead) error {
		if db == nil || !h.Policy.positionsOnly() || h.tip().Height != height || h.tip().Rows == 0 || h.tip().Rows > 10000000 {
			return fmt.Errorf("unexpected shared checkpoint")
		}
		if err := p.checkSecondary(ctx, h, v); err != nil {
			return err
		}
		total, rows = h.tip().Total, h.tip().Rows
		coins = make([]entry, 0, int(rows))
		it := db.db.NewIterator(nil, nil)
		defer it.Release()
		for it.Next() {
			if err := ctx.Err(); err != nil {
				return err
			}
			k := it.Key()
			if bytes.Equal(k, stateHeadKey) || len(k) == 5 && (k[0] == 'f' || k[0] == 'u') {
				continue
			}
			if len(k) != 36 || uint64(len(coins)) >= rows || len(coins) != 0 && bytes.Compare(coins[len(coins)-1].key[:], k) >= 0 {
				return fmt.Errorf("unexpected live key")
			}
			c, err := decodeCurrentCoin(h.Policy, it.Value(), height)
			if err != nil {
				return err
			}
			coins = append(coins, entry{[36]byte(k), c})
		}
		return it.Error()
	})
	if err != nil || uint64(len(coins)) != rows {
		t.Fatal("unexpected live row count", len(coins), rows, err)
	}
	order := make([]int, len(coins))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(i, j int) int {
		x, y := &coins[i].coin, &coins[j].coin
		if x.Height != y.Height {
			return int(x.Height - y.Height)
		}
		if x.Tx != y.Tx {
			return x.Tx - y.Tx
		}
		return i - j
	})
	reader := chainStateRows{pin: p}
	var amount uint64
	for n, i := range order {
		row := &coins[i]
		req := coinLookup{TxID: reverseHex(row.key[:32]), Vout: binary.BigEndian.Uint32(row.key[32:])}
		if err = reader.hydrate(ctx, v, &req, &row.coin); err != nil {
			t.Fatalf("creation %d/%d/%d: %v", row.coin.Height, row.coin.Tx, req.Vout, err)
		}
		if row.coin.Amount > utxoMaxMoney-amount {
			t.Fatal("amount exceeds range")
		}
		amount += row.coin.Amount
		if n != 0 && n%250000 == 0 {
			t.Logf("read %d/%d outputs at height %d", n, rows, row.coin.Height)
		}
	}
	hasher := sha256.New()
	for i := range coins {
		writeCoinDigest(hasher, coins[i].key[:], coins[i].coin)
	}
	hash := sha256.Sum256(hasher.Sum(nil))
	actual := reverseHex(hash[:])
	t.Logf("published height=%d rows=%d satoshis=%d hash_serialized_3=%s", height, rows, amount, actual)
	if total != amount {
		t.Fatal("saved total differs from sum of all output amounts")
	}
	if want := os.Getenv("GATEWAY_ENGINE_REFERENCE_DIGEST"); want != "" && want != actual {
		t.Fatal("published outputs differ from the supplied reference")
	}
}
