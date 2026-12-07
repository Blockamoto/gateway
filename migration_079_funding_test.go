package main

import (
	"errors"
	"testing"
)

func TestMigration079FundingGroups(t *testing.T) {
	id := indexDigest("parent")
	current := bTrackResult{Height: 12, Transactions: []bTrackTransaction{{Index: 0, ID: indexDigest("coinbase"), Outputs: 1}, {Index: 1, ID: id, Outputs: 2}}}
	refs := []migration079Funding{{9, 0, 0, id}, {8, 0, 1, id}, {9, 0, 1, id}, {12, 1, 0, id}}
	calls := map[int64]int{}
	read := func(h int64) ([]bTrackTransaction, error) {
		calls[h]++
		switch h {
		case 8:
			return nil, nil
		case 9:
			return []bTrackTransaction{{Index: 0, ID: id, Outputs: 2}}, nil
		}
		return nil, errors.New("unexpected read")
	}
	var e migration079SpendCoverage
	if err := e.checkFunding(refs, current, read); err != nil || e.MatchedFunding != 3 || e.UnavailableFunding != 1 || calls[8] != 1 || calls[9] != 1 || len(calls) != 2 {
		t.Fatal(e, err, calls)
	}
	for _, bad := range []migration079Funding{{9, 1, 0, id}, {9, 0, 2, id}, {9, 0, 0, indexDigest("wrong")}, {12, 0, 0, id}, {10, 0, 0, id}} {
		var evidence migration079SpendCoverage
		if err := evidence.checkFunding([]migration079Funding{bad}, current, read); err == nil || evidence.MatchedFunding != 0 || evidence.UnavailableFunding != 0 {
			t.Fatal("accepted bad funding", bad, err, evidence)
		}
	}
}

func TestMigration079SameBlockFunding(t *testing.T) {
	headers := make([]byte, 80*3)
	first, second, prev := indexDigest("first"), indexDigest("second"), indexDigest("earlier")
	r := bTrackResult{Height: 2, Transactions: []bTrackTransaction{{Index: 0, ID: indexDigest("coinbase"), Outputs: 1}, {Index: 1, ID: first, Outputs: 1}, {Index: 2, ID: second, Outputs: 1}}}
	zero := uint32(0)
	txs := []bTXIOTx{{}, {Inputs: []bTXIOInput{{ID: prev, N: &zero}}}, {Inputs: []bTXIOInput{{ID: first, N: &zero}}}}
	for _, pos := range []string{"0.1.2", "0.2.2", "0.3.2", "0.1.3", "1.1.2", "0.0.2"} {
		b := indexBatch{Spenders: &indexSpenderBlock{Rows: []indexSpendRecord{
			{TxIndex: 1, TxID: first, PrevTxID: prev},
			{TxIndex: 2, TxID: second, PrevTxID: first, Output: pos},
		}}}
		var refs []migration079Funding
		err := migration079CompareSpends(nil, b, r, txs, headers, &refs)
		var evidence migration079SpendCoverage
		if err == nil {
			err = evidence.checkFunding(refs, r, func(h int64) ([]bTrackTransaction, error) { t.Fatal("unexpected same-block read"); return nil, nil })
		}
		if pos == "0.1.2" {
			if err != nil || evidence.MatchedFunding != 1 || len(refs) != 1 {
				t.Fatal(pos, evidence, err)
			}
		} else if err == nil {
			t.Fatal("accepted invalid position", pos)
		}
	}
}
