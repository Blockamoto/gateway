package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Real serialized blocks, synthetic previous membership. These fixtures
// exercise large fan-out and SegWit layout without importing a snapshot or
// claiming full-chain validation. Earlier amounts are deliberately unknown.
func TestProjectionModernMembership(t *testing.T) {
	root := os.Getenv("GATEWAY_ENGINE_BLOCK_FIXTURES")
	if root == "" {
		t.Skip("optional large public block fixtures")
	}
	for _, height := range []int64{434499, 761249} {
		t.Run(fmt.Sprint(height), func(t *testing.T) {
			id := filepath.Join(root, fmt.Sprint(height))
			raw, e := os.ReadFile(id + ".block")
			if e != nil {
				t.Fatal(e)
			}
			hdr, e := os.ReadFile(id + ".header")
			if e != nil || len(hdr) != 80 || len(raw) < 81 || !bytes.Equal(hdr, raw[:80]) {
				t.Fatal("block and header mismatch", e)
			}
			v, e := parseBlockAtTarget(columnTarget(height, hdr), raw, "offline transition fixture", false)
			if e != nil {
				t.Fatal(e)
			}
			db := stateMemory(t)
			p := fieldRunTrack{Scripts: true}.coinPolicy()
			prev := stateFrame{Height: height - 1, Hash: v.PreviousBlockHash, Receipt: stateTestID(height)}
			start := &stateBatch{head: stateHead{Network: "mainnet", Schema: 1, Policy: p}, dirty: map[string]stateEdit{}}
			eligible := map[string]string{}
			witness, localSpends := 0, 0
			for _, tx := range v.Transactions {
				if tx.Segwit {
					witness++
				}
				for _, input := range tx.Inputs {
					if tx.Coinbase {
						continue
					}
					k, e := coinKey(input.PrevTxID, input.PrevVout)
					if e != nil {
						t.Fatal(e)
					}
					if _, local := eligible[k]; local {
						delete(eligible, k)
						localSpends++
					} else {
						start.dirty[k] = stateEdit{value: currentCoin{Height: height - 1, Tx: 1, Script: []byte{0x51}}.encode(p)}
					}
				}
				for _, out := range tx.Outputs {
					if len(out.ScriptPubKey) > 20000 || len(out.ScriptPubKey) >= 2 && out.ScriptPubKey[:2] == "6a" {
						continue
					}
					k, e := coinKey(tx.TxID, uint32(out.N))
					if e != nil {
						t.Fatal(e)
					}
					eligible[k] = out.ScriptPubKey
				}
			}
			if height == 761249 && witness < 1 {
				t.Fatal("expected witness transactions")
			}
			prev.Rows = uint64(len(start.dirty))
			start.head.Frames = []stateFrame{prev}
			initial := stateCommitTest(t, db, start)
			b, e := newStateBatch(db, initial, p)
			if e != nil {
				t.Fatal(e)
			}
			rule, e := b.coins(&v)
			if e != nil {
				t.Fatal(e)
			}
			var locs []*locatorBatch
			for _, name := range locatorIDs {
				locs = append(locs, &locatorBatch{ID: name, From: height})
			}
			if e = projectCheckedBlock(t.Context(), &v, locs, rule); e != nil {
				t.Fatal(e)
			}
			head := stateCommitTest(t, db, b)
			if head.tip().Rows != uint64(len(eligible)) || !bytes.Equal(v.verifiedRaw, raw) {
				t.Fatal("membership count or wire bytes changed")
			}
			for k, script := range eligible {
				raw, e := db.Get([]byte(k), nil)
				if e != nil {
					t.Fatal(e)
				}
				c, e := decodeCurrentCoin(p, raw, height)
				if e != nil || fmt.Sprintf("%x", c.Script) != script || c.Height != height {
					t.Fatal("wrong saved script", e)
				}
			}
			b, e = newStateBatch(db, head, p)
			if e != nil {
				t.Fatal(e)
			}
			if e = b.rewind(t.Context()); e != nil {
				t.Fatal(e)
			}
			if restored := stateCommitTest(t, db, b); restored.Revision != initial.Revision {
				t.Fatal("prior checkpoint did not restore")
			}
			for k, want := range start.dirty {
				if row, e := db.Get([]byte(k), nil); e != nil || !bytes.Equal(row, want.value) {
					t.Fatal("missing restored row")
				}
			}
			t.Logf("witness tx=%d previous keys=%d same-block spends=%d checked scripts=%d", witness, prev.Rows, localSpends, len(eligible))
		})
	}
}
