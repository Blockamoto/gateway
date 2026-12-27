package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"./internal/leveldb"
)

func stateTestID(n int64) string { return fmt.Sprintf("%064x", n+1000000) }

// These test transitions start from synthetic selected data. The independent
// archive test covers real Bitcoin parsing, header and receipt checks.
func stateRuleApply(batch *stateBatch, b blockView) error {
	sink, e := batch.coins(&b)
	if e != nil {
		return e
	}
	return projectTableRows(context.Background(), &b, sink)
}
func stateRuleBlock(n int64) blockView {
	block := blockView{Height: n, Hash: stateTestID(n), PreviousBlockHash: stateTestID(n - 1)}
	if n == 0 {
		block.Hash, block.PreviousBlockHash = genesisHashDisplay, zeroHashDisplay
	}
	if n == 1 {
		block.PreviousBlockHash = genesisHashDisplay
	}
	block.Transactions = []transactionView{{Coinbase: true, TxID: stateTestID(n * 10), Inputs: []inputView{{Coinbase: true}}, Outputs: []outputView{{ValueSats: 5}}}}
	return block
}

func TestRetentionSpendBoundaries(t *testing.T) {
	db := stateMemory(t)
	policy := fieldRunTrack{Amounts: true, Scripts: true}.coinPolicy()
	batch, _ := newStateBatch(db, stateHead{}, policy)
	for i := int64(0); i <= 99; i++ {
		b := stateRuleBlock(i)
		if i == 1 {
			b.verifiedRaw = append([]byte{0x6a}, make([]byte, 10001)...)
			b.Transactions[0].Outputs = append(b.Transactions[0].Outputs,
				outputView{N: 1}, outputView{N: 2, ScriptPubKey: "6a"},
				outputView{N: 3, scriptOffset: 1, ScriptPubKey: string(bytes.Repeat([]byte("00"), 10001))},
				outputView{N: 4, scriptOffset: 1, ScriptPubKey: string(bytes.Repeat([]byte("00"), 10000))})
		}
		if e := stateRuleApply(batch, b); e != nil {
			t.Fatal(i, e)
		}
	}
	h99 := stateCommitTest(t, db, batch)
	if h99.tip().Rows != 101 {
		t.Fatal(h99.tip())
	}
	for i, admitted := range []bool{true, true, false, false, true} {
		k, _ := coinKey(stateTestID(10), uint32(i))
		raw, e := db.Get([]byte(k), nil)
		if (e == nil) != admitted {
			t.Fatal(i, e)
		}
		if i == 1 {
			coin, e := decodeCurrentCoin(policy, raw, 99)
			if e != nil || coin.Amount != 0 || len(coin.Script) != 0 {
				t.Fatal(e)
			}
		}
	}
	spend := transactionView{Index: 1, TxID: stateTestID(10001), Inputs: []inputView{{PrevTxID: stateTestID(10)}}, Outputs: []outputView{{ValueSats: 5}}}
	b := stateRuleBlock(100)
	b.Transactions = append(b.Transactions, spend)
	batch, _ = newStateBatch(db, h99, policy)
	if e := stateRuleApply(batch, b); e == nil {
		t.Fatal("accepted coinbase at age 99")
	}
	if _, e := batch.encode(t.Context()); e == nil {
		t.Fatal("published an unfinished block")
	}
	batch, _ = newStateBatch(db, h99, policy)
	if e := stateRuleApply(batch, stateRuleBlock(100)); e != nil {
		t.Fatal(e)
	}
	h100 := stateCommitTest(t, db, batch)
	for _, test := range []string{"valid", "repeat", "missing", "overspend", "overpay", "wrong parent", "wrong height"} {
		t.Run(test, func(t *testing.T) {
			batch, _ := newStateBatch(db, h100, policy)
			b := stateRuleBlock(101)
			second := transactionView{Index: 2, TxID: stateTestID(10002), Inputs: []inputView{{PrevTxID: spend.TxID}}, Outputs: []outputView{{ValueSats: 4}}}
			b.Transactions = append(b.Transactions, spend, second)
			switch test {
			case "repeat":
				second.Inputs[0].PrevTxID = spend.Inputs[0].PrevTxID
			case "missing":
				second.Inputs[0].PrevVout = 3
			case "overspend":
				second.Outputs[0].ValueSats = 6
			case "overpay":
				b.Transactions[0].Outputs[0].ValueSats = subsidyAtHeight(101) + 2
			case "wrong parent":
				b.PreviousBlockHash = zeroHashDisplay
			case "wrong height":
				b.Height = 102
			}
			err := stateRuleApply(batch, b)
			if test != "valid" {
				if err == nil {
					t.Fatal("invalid transition accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			transient, _ := coinKey(spend.TxID, 0)
			if _, exists := batch.dirty[transient]; exists || bytes.Contains(batch.logs[101], []byte(transient)) {
				t.Fatal("intra-block output retained")
			}
			if batch.head.tip().Total != 504 || batch.head.tip().Rows != 103 {
				t.Fatal(batch.head.tip())
			}
			if e := batch.rewind(t.Context()); e != nil || batch.head.digest() != h100.Revision {
				t.Fatal(e)
			}
		})
	}
}

func TestRetentionExactRepeatAndRepair(t *testing.T) {
	for _, tc := range []struct {
		at, prior int64
		hash      string
	}{
		{91842, 91812, "00000000000a4d0a398161ffc163c503763b1f4360639393e0e4c8e300e0caec"},
		{91880, 91722, "00000000000743f190a18c5577a3c2d2a1f610ae9601ac046a38084ccb7cd721"}} {
		db := stateMemory(t)
		policy := fieldRunTrack{Amounts: true, Scripts: true}.coinPolicy()
		base := stateHead{Schema: 1, Network: "mainnet", Policy: policy, Frames: []stateFrame{{Height: tc.at - 1, Hash: stateTestID(tc.at - 1), Receipt: stateTestID(tc.at), Rows: 1, Total: 5}}}
		base.Revision = base.digest()
		v := stateRuleBlock(tc.at)
		key, _ := coinKey(v.Transactions[0].TxID, 0)
		old := currentCoin{Height: tc.prior, Amount: 5}.encode(policy)
		if e := db.Put([]byte(key), old, nil); e != nil {
			t.Fatal(e)
		}
		// Seed the matching historical checkpoint alongside the fixture coin.
		stateCommitTest(t, db, &stateBatch{head: base})
		bad, _ := newStateBatch(db, base, policy)
		if e := stateRuleApply(bad, v); e == nil {
			t.Fatal("permitted replacement on wrong hash")
		}
		b, _ := newStateBatch(db, base, policy)
		v.Hash = tc.hash
		if e := stateRuleApply(b, v); e != nil {
			t.Fatal(e)
		}
		head := stateCommitTest(t, db, b)
		if head.tip().Total != 5 || head.tip().Rows != 1 {
			t.Fatal(head.tip())
		}
		rev, _ := newStateBatch(db, head, policy)
		if err := rev.rewind(t.Context()); err != nil {
			t.Fatal(err)
		}
		if val, _ := rev.read(key); !bytes.Equal(val, old) {
			t.Fatal("lost displaced coin")
		}
		// Even a validly encoded but different row must fail the change receipt.
		if err := db.Put([]byte(key), old, nil); err != nil {
			t.Fatal(err)
		}
		rev, _ = newStateBatch(db, head, policy)
		if !errors.Is(rev.rewind(t.Context()), errStateData) || len(rev.dirty) != 0 {
			t.Fatal("accepted changed after-image")
		}
	}
}

func TestRetentionMissingAnchor(t *testing.T) {
	db := stateMemory(t)
	if err := db.Put([]byte("test note"), []byte("test"), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := readStateHead(db); !errors.Is(err, errStateData) {
		t.Fatal("non-empty set has no anchor", err)
	}
	if err := db.Delete([]byte("test note"), nil); err != nil && err != leveldb.ErrNotFound {
		t.Fatal(err)
	}
}

func TestRetentionDamagedJournal(t *testing.T) {
	for _, remove := range []bool{false, true} {
		a, _, blocks := readyFixture(t, 15)
		mux := fieldTest(t, a)
		stateFillSources(t, a, blocks, -1)
		f := projectionRunner(t, a, 15, coinTrack)
		if _, e := f.turn(t.Context()); e != nil {
			t.Fatal(e)
		}
		f.closeCoins()
		if r := currentReply(t, mux, ""); !r.Current || r.Rows != 15 {
			t.Fatal("could not read summary", r)
		}
		warm := a.currentOutputs.preview
		if r := currentReply(t, mux, ""); !r.Current || r.Rows != 15 || warm == nil || a.currentOutputs.preview != warm {
			t.Fatal("idle status reopened the database", r)
		}
		files, e := filepath.Glob(filepath.Join(statePath(f.pin), "*.log"))
		if e != nil || len(files) != 1 {
			t.Fatal(e, files)
		}
		if remove {
			e = os.Remove(files[0])
		} else {
			var data []byte
			data, e = os.ReadFile(files[0])
			if e != nil || len(data) < 100 {
				t.Fatal(e)
			}
			data[len(data)/2] ^= 1
			e = os.WriteFile(files[0], data, 0600)
			if e == nil {
				changed := time.Now().Add(time.Minute)
				e = os.Chtimes(files[0], changed, changed)
			}
		}
		if e != nil {
			t.Fatal(e)
		}
		report := currentReply(t, mux, "")
		if report.State != "unavailable" || report.Total != nil || report.Current || len(report.Coverage) != 0 {
			t.Fatal(report)
		}
	}
}
