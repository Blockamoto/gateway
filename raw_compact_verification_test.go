package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Both modes run the same parser. A private retention view must never need
// non-coinbase display data to verify, publish and re-open the exact block.
func TestRawCompactVerificationParity(t *testing.T) {
	for _, f := range []struct {
		height int64
		path   string
	}{
		{792435, filepath.Join("docs", "bitmap-evidence", "genesis-block.raw")},
		{434499, os.Getenv("GATEWAY_QA_434499")},
		{761249, os.Getenv("GATEWAY_QA_761249")},
	} {
		t.Run(fmt.Sprint(f.height), func(t *testing.T) {
			if f.path == "" {
				t.Skip("optional historical fixture")
			}
			b, e := os.ReadFile(f.path)
			if e != nil || len(b) < 81 {
				t.Fatal(e)
			}
			h := hash256(b[:80])
			target := blockTarget{Height: f.height, HashRaw: h, HashDisplay: reverseHex(h[:]), ExpectedHeader: bytes.Clone(b[:80]), LocalHeader: true}
			full, e := parseBlockAtTarget(target, b, "fixture", false)
			if e != nil {
				t.Fatal(e)
			}
			slim, e := parseBlockWithDetails(target, b, "fixture", false, false)
			if e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(full.Verification, slim.Verification) || !reflect.DeepEqual(full.verifiedRawProof, slim.verifiedRawProof) || full.Weight != slim.Weight || full.TotalOutputSats != slim.TotalOutputSats || full.TransactionCount != slim.TransactionCount {
				t.Fatal("different verification")
			}
			for i, f := range full.Transactions {
				s := slim.Transactions[i]
				if s.WTxID != f.WTxID || s.TxID != f.TxID || s.StrippedSize != f.StrippedSize || s.InputCount != f.InputCount || s.OutputCount != f.OutputCount || s.Weight != f.Weight || s.Coinbase != f.Coinbase || s.Segwit != f.Segwit || s.OutputSats != f.OutputSats || (i > 0 && (s.Inputs != nil || s.Outputs != nil)) {
					t.Fatal("transaction inventory", i)
				}
			}
			ctx := context.Background()
			root := t.TempDir()
			rec, e := retainVerifiedRawBlock(ctx, root, slim, ctx.Err)
			if e != nil {
				t.Fatal(e)
			}
			saved, restored, e := readRawSegment(root, target, rec.RawBody)
			if e != nil || !bytes.Equal(saved, b) || !reflect.DeepEqual(restored.Transactions, full.Transactions) {
				t.Fatal("reopen full view failed", e)
			}
			bad := bytes.Clone(b)
			bad[len(b)-1] ^= 1
			for _, payload := range [][]byte{b[:len(b)-1], bad, append(bytes.Clone(b), 0)} {
				if _, e := parseBlockWithDetails(target, payload, "invalid", false, false); e == nil {
					t.Fatal("invalid body accepted")
				}
			}
			if f.height == 761249 {
				changed := bytes.Clone(b)
				changed[full.Transactions[121].Inputs[0].witnessOffset+5+500001+1] ^= 1
				if _, e := parseBlockWithDetails(target, changed, "changed witness", false, false); e == nil || !strings.Contains(e.Error(), "witness commitment") {
					t.Fatal("changed witness", e)
				}
			}
			if f.height == 434499 {
				unbound := target
				unbound.ExpectedHeader = nil
				if _, e := parseBlockWithDetails(unbound, b, "no anchor", false, false); e == nil || !strings.Contains(e.Error(), "coinbase witness") {
					t.Fatal("missing context", e)
				}
			}
		})
	}
}
