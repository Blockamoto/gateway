package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestWitnessStackWireBounds(t *testing.T) {
	// Two inputs, an arbitrary large stack with an ordinary final element,
	// an empty stack, and locktime. No special opcode or block identity.
	for _, n := range []int{1, 252, 253, 65535, 65536, 100001, 500009} {
		raw := append(encodeVarInt(uint64(n)), make([]byte, n-1)...)
		raw = append(raw, 2, 0xab, 0xcd, 0, 1, 2, 3, 4)
		for _, keep := range []bool{true, false} {
			p := byteParser{b: raw}
			got, err := p.witnessStack(1, keep)
			if err != nil || p.remaining() != 5 || keep && (len(got) != n || got[n-1] != "abcd" || n > 1 && got[0] != "") || !keep && got != nil {
				t.Fatalf("stack %d, keep %t, offset %d, count %d, error %v", n, keep, p.off, len(got), err)
			}
			empty, err := p.witnessStack(0, keep)
			if err != nil || len(empty) != 0 || p.remaining() != 4 {
				t.Fatal("second stack misaligned", err)
			}
		}
	}
}

func TestWitnessStackRejectsInvalidLengths(t *testing.T) {
	for _, tc := range []struct {
		name  string
		later int
		wire  []byte
	}{
		{"missing count", 0, nil},
		{"noncanonical count", 0, []byte{0xfd, 1, 0, 0}},
		{"noncanonical length", 0, []byte{1, 0xfd, 0, 0}},
		{"missing count bytes", 0, []byte{0xfe, 1, 0}},
		{"huge count", 0, encodeVarInt(^uint64(0))},
		{"huge length", 0, append([]byte{1}, encodeVarInt(^uint64(0))...)},
		{"truncated length", 0, []byte{1, 0xfe, 4}},
		{"eats next count", 1, []byte{1, 1, 0}},
		{"eats locktime", 0, []byte{1, 1}},
		{"short stack", 0, []byte{3, 0, 0}},
		{"large short stack", 0, append(encodeVarInt(500003), make([]byte, 500002)...)},
		{"last length invalid", 0, append(append(encodeVarInt(500003), make([]byte, 500002)...), 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, keep := range []bool{true, false} {
				p := byteParser{b: append(tc.wire, 0, 0, 0, 0)}
				if items, err := p.witnessStack(tc.later, keep); err == nil || items != nil || p.off != 0 {
					t.Fatal("malformed stack consumed")
				}
			}
		})
	}
}

func TestWitnessStackMainnet761249(t *testing.T) {
	path := os.Getenv("GATEWAY_QA_761249")
	if path == "" {
		t.Skip("set GATEWAY_QA_761249 to the raw public mainnet block")
	}
	raw, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != "b93643646f7d6a3afce9a9e318ac79d98ce4cbf01599b973f8a7e25853e7e521" {
		t.Fatal("missing or incorrect fixture", err)
	}
	const height = 761249
	const hash = "000000000000000000070742427fa10ec3c66d006160155a704d9f56d090a3ea"
	h, err := displayHashRaw(hash)
	if err != nil {
		t.Fatal(err)
	}
	target := blockTarget{Height: height, HashDisplay: hash, HashRaw: h, LocalHeader: true, ExpectedHeader: raw[:80]}
	v, err := parseBlockAtTarget(target, raw, "fixture", false)
	if err != nil {
		t.Fatal(err)
	}
	if !integrityVerified(v) || !v.Verification.WitnessCommitment || v.TransactionCount != 1547 || v.Weight != 3039408 {
		t.Fatal("wrong block or missing integrity check")
	}
	tx := v.Transactions[121]
	if tx.TxID != "73be398c4bdc43709db7398106609eea2a7841aaf3a4fa2000dc18184faa2a7e" || tx.WTxID != "48b0f5ea87a2a7acbd7e7d9a44821f0cbeaeda73443c3c867ccc081fdebbcc67" {
		t.Fatal("wrong transaction identities")
	}
	w := tx.Inputs[0].Witness
	if len(w) != 500003 || w[500001] != "50" || len(w[500002]) != 66 {
		t.Fatal("lost witness positions")
	}
	for _, item := range w[:500001] {
		if item != "" {
			t.Fatal("changed empty witness")
		}
	}
	copyTx, err := serializeIndexedTransaction(tx)
	if err != nil || !bytes.Equal(copyTx, raw[tx.wireOffset:tx.wireOffset+tx.Size]) {
		t.Fatal("transaction round trip", err)
	}
	stripped, err := stripBlockWitness(raw)
	if err != nil || len(stripped) != 537569 || !bytes.Equal(stripped[:80], raw[:80]) {
		t.Fatal("unexpected stripped block", err)
	}
	p := byteParser{b: stripped, off: 80}
	count, _, err := p.varIntRaw()
	if err != nil || count != v.TransactionCount {
		t.Fatal("stripped transaction count")
	}
	for i, original := range v.Transactions {
		got, err := parseTransaction(&p, i)
		if err != nil || got.Segwit || got.TxID != original.TxID {
			t.Fatalf("stripped transaction %d differs: %v", i, err)
		}
	}
	if p.remaining() != 0 {
		t.Fatal("trailing bytes")
	}
	altered := bytes.Clone(raw)
	altered[tx.Inputs[0].witnessOffset+5+500001+1] ^= 1
	if _, err := parseBlockAtTarget(target, altered, "tampered", false); err == nil || !strings.Contains(err.Error(), "witness commitment") {
		t.Fatal("altered witness must fail its commitment", err)
	}
	ctx := context.Background()
	for _, saveItems := range []bool{false, true} {
		names := []string{"header", "transactions", "inputs", "outputs", "script_sig", "script_pubkey", "value_sats"}
		if saveItems {
			names = append(names, "witnesses")
		}
		fields, err := parseBitcoinFields(names)
		if err != nil {
			t.Fatal(err)
		}
		s := bitcoinFieldSet{meta: newBitcoinFieldMeta(height, height, fields), headers: []bitcoinHeaderRecord{{Header: [80]byte(raw[:80])}}}
		if err := s.addBody(ctx, &v); err != nil {
			t.Fatal(err)
		}
		s.finishBitcoinFields()
		payload, err := s.encodeSegment()
		if err != nil {
			t.Fatal(err)
		}
		loaded, err := decodeBitcoinSegment(ctx, payload)
		if err != nil {
			t.Fatal("reopen Table fields", err)
		}
		in := loaded.transactions[121].InputStart
		if loaded.inputs[in].Items != 500003 {
			t.Fatal("reopened count differs")
		}
		body, err := loaded.nativeBlock(ctx, target, "fixture")
		if saveItems && (err != nil || !bytes.Equal(raw, body.view.verifiedRaw)) {
			t.Fatal("field-only round trip failed", err)
		}
		if !saveItems && err == nil {
			t.Fatal("invented missing witness bytes")
		}
		loaded.inputs[in].Items = ^uint32(0)
		if err := loaded.checkRecords(ctx); err == nil {
			t.Fatal("accepted count that cannot fit inside transaction")
		}
	}
}
