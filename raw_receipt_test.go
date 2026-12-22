package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"testing"
)

func TestRawReceiptBodyOwnershipAndProvenance(t *testing.T) {
	ctx := context.Background()
	raw := testGenesisBlockPayload(t)
	v, err := parseBlockDetailed(0, genesisHashDisplay, raw[:80], raw, "raw receipt", false)
	if err != nil {
		t.Fatal(err)
	}
	check := func(view blockView) {
		t.Helper()
		event, err := recipeBlockBodySourceEvent(ctx, view)
		if err != nil {
			t.Fatal(err)
		}
		if event["transaction_count"].Uint != v.TransactionCount || event["body_sha256"].Text != recipeStoreHash(raw) ||
			event["weight"].Uint != uint64(v.Weight) || event["stripped_bytes"].Uint != uint64(v.StrippedBytes) ||
			event["serialized_bytes"].Uint != uint64(len(raw)) || event["block"].Text != v.Hash ||
			!bytes.Equal(raw, event["raw_block"].Bytes) || !bytes.Equal(raw[:80], event["raw_header"].Bytes) {
			t.Fatal("source changed")
		}
		event["raw_block"].Bytes[0] ^= 1
		if !bytes.Equal(v.verifiedRaw, raw) || !bytes.Equal(event["raw_header"].Bytes, raw[:80]) {
			t.Fatal("body event aliases provider or header bytes")
		}
	}
	check(v)
	legacy := v
	legacy.verifiedRaw, legacy.verifiedRawProof = nil, nil
	check(legacy)
	edited := v
	edited.SerializedBytes, edited.Weight, edited.StrippedBytes = 0, -2, 12345
	edited.Transactions = make([]transactionView, len(v.Transactions))
	check(edited)
	edited.verifiedRawProof, edited.verifiedRaw = nil, nil
	if _, err := recipeBlockBodySourceEvent(ctx, edited); err == nil {
		t.Fatal("accepted invalid legacy reconstruction")
	}
	for _, mutation := range []string{"digest", "height", "hash", "header", "trusted-height", "weight", "count", "raw", "length", "verification", "invented"} {
		t.Run(mutation, func(t *testing.T) {
			b := v
			p := *v.verifiedRawProof
			b.verifiedRaw, b.verifiedRawProof = bytes.Clone(v.verifiedRaw), &p
			switch mutation {
			case "digest":
				b.verifiedRaw[len(raw)-1] ^= 1
				p.SHA = sha256.Sum256(b.verifiedRaw)
			case "height":
				b.Height++
				p.Height++
			case "hash":
				b.Hash = testID(92)
				p.Hash = b.Hash
			case "header":
				p.Header[0] ^= 1
			case "trusted-height":
				p.headerMatched = false
			case "weight":
				p.strippedBytes--
			case "count":
				b.TransactionCount++
			case "raw":
				b.verifiedRaw[len(raw)-1] ^= 1
			case "length":
				b.verifiedRaw = b.verifiedRaw[:81]
			case "verification":
				b.Verification.MerkleRoot = false
			case "invented":
				b.verifiedRawProof = newVerifiedBlockBytes(v.Height, v.Hash, v.TransactionCount, raw)
			}
			if _, err := recipeNativeRawBytes(ctx, b); err == nil {
				t.Fatal("accepted damaged evidence")
			}
			root := t.TempDir()
			if _, err := retainVerifiedRawBlock(ctx, root, b, nil); err == nil {
				t.Fatal("native writer accepted damaged evidence")
			}
			if _, err := os.Stat(rawSegmentPath(root, 0)); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("rejected block produced a segment")
			}
		})
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := recipeNativeRawBytes(canceled, v); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestRawReceiptModernBodyMatchesIndependentParse(t *testing.T) {
	ctx := context.Background()
	raw, err := os.ReadFile("docs/bitmap-evidence/genesis-block.raw")
	if err != nil {
		t.Fatal(err)
	}
	const hash = "000000000000000000035d4eee4c3b3864b503ed5c6b35a92de219529b34ca2c"
	view, err := parseBlockDetailed(792435, hash, raw[:80], raw, "public fixture", false)
	if err != nil {
		t.Fatal(err)
	}
	if !view.Verification.WitnessCommitment || view.StrippedBytes >= len(raw) {
		t.Fatal("expected a committed witness")
	}
	legacy := view
	legacy.verifiedRaw, legacy.verifiedRawProof = nil, nil
	expected, err := recipeBlockBodySourceEvent(ctx, legacy)
	if err != nil {
		t.Fatal(err)
	}
	view.StrippedBytes, view.Weight = 0, 0
	actual, err := recipeBlockBodySourceEvent(ctx, view)
	if err != nil || len(actual) != len(expected) {
		t.Fatal("body projection", err)
	}
	for field, want := range expected {
		if !recipeSourceScalarEqual(actual[field], want) {
			t.Fatal("body projection changed", field)
		}
	}
}
