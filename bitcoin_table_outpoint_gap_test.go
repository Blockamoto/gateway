package main

import (
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

// The repeat headers are from the selected mainnet chain. The sparse
// transaction directory and later spending input are synthetic. No claim
// about the eventual destination of either historical outpoint is implied.
func TestBitcoinFieldsCoinbaseReplacementGap(t *testing.T) {
	for _, tc := range []struct {
		original, repeat int64
		header           string
	}{
		{91812, 91842, "0100000020114beba985ecbf1351bf5f4d5495105dc2ca94f5bdbcac921e0a00000000009985d82954e10f2233a08905dc7b490eb444660c8759e324c7dfa3d28779d2d5f34ee04c56720e1b021838e1"},
		{91722, 91880, "01000000f3f32d77f94d5e971e202afa4a633056b2b14dda3f4abf569609040000000000e90f74856c0ed42ab7eea359487079e3f76e4076f91250fab8431f6241f56b2f8380e04c56720e1b1c467e89"},
	} {
		t.Run(fmt.Sprint(tc.repeat), func(t *testing.T) {
			fields, err := parseBitcoinFields([]string{"header", "transactions", "inputs", "outputs"})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := hex.DecodeString(tc.header)
			if err != nil || len(raw) != 80 {
				t.Fatal("invalid sample header", err)
			}
			end := tc.repeat + 110
			id := [32]byte{1}
			last := uint32(end - tc.original)
			s := &bitcoinFieldSet{
				meta:    newBitcoinFieldMeta(tc.original, end, fields),
				headers: make([]bitcoinHeaderRecord, last+1),
				transactions: []bitcoinTxRecord{
					{TxID: id, OutputCount: 1},
					{Block: last, TxID: [32]byte{2}},
					{Block: last, TxID: [32]byte{3}, Index: 1, InputCount: 1},
				},
				outputs: []bitcoinOutputRecord{{Eligible: 1}},
				inputs:  []bitcoinInputRecord{{Tx: 2, Prev: id}},
				txOrder: []uint32{0, 1, 2}, inputOrder: []uint32{0},
			}
			s.headers[0] = bitcoinHeaderRecord{Length: 180, TxCount: 1}
			s.headers[last] = bitcoinHeaderRecord{Length: 280, TxCount: 2, Start: [5]uint32{1}}
			s.headers[tc.repeat-tc.original].Header = [80]byte(raw)
			check := func(want string) {
				t.Helper()
				for _, q := range []bitcoinFieldQuery{
					{height: -1, lookup: true, txid: id, vout: 0},
					{height: end, tx: 1, input: 0},
				} {
					got := emptyBitcoinResult()
					if err := s.query(q, &got); err != nil {
						t.Fatal(err)
					}
					if got.SpendStatus != want || len(got.Rows) != 1 || len(got.Spends) != 1 ||
						(want == "ambiguous" && !strings.Contains(got.Message, "replacement")) {
						t.Fatalf("expected %s and both observations, got %+v", want, got)
					}
				}
			}
			check("ambiguous")
			if s.displacedCoinbase(tc.original, tc.repeat-1, 0) || s.displacedCoinbase(tc.original, end, 1) {
				t.Fatal("only later spends of the old coinbase require the replacement")
			}
			s.headers[tc.repeat-tc.original].Header[79] ^= 1
			check("spent") // height alone must never trigger the exception
		})
	}
}
