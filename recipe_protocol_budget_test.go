package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

// Cancel on a specific observed check, without a timing race or a sleeping
// goroutine. Done and Err still expose the same underlying cancellation.
type recipeCancelOnCheckContext struct {
	context.Context
	cancel    context.CancelFunc
	remaining int
}

func (c *recipeCancelOnCheckContext) Err() error {
	c.remaining--
	if c.remaining == 0 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestRecipeProtocolNestedValidationBudget(t *testing.T) {
	items := make([]recipeOrderedValue, 128)
	for i := range items {
		items[i] = rovUint(uint64(i))
	}
	nested := recipeOrderedValue{Kind: "list", List: items}
	container := recipeOrderedValue{Kind: "list", List: []recipeOrderedValue{nested}}
	object := recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"nested": nested}}
	for _, test := range []struct {
		name string
		args []recipeOrderedValue
	}{
		{"object_set", []recipeOrderedValue{object, rovText("extra"), rovUint(1)}},
		{"list_append", []recipeOrderedValue{container, rovUint(1)}},
		{"list_concat", []recipeOrderedValue{container, container}},
		// A small CBOR input still produces a structured descriptor whose
		// validation must consume the same event's remaining work.
		{"cbor_item", []recipeOrderedValue{rovBytes([]byte{0xa0}), rovBool(false)}},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := recipeOrderedMachine{ctx: context.Background(), work: recipeOrderedMaxWork - 16}
			if _, _, err := m.protocolCall(test.name, test.args); !errors.Is(err, errRecipeStateBudget) {
				t.Fatal("nested validation escaped event work budget", err)
			}
		})
	}
	// New collection operations also pay for range entries they validate;
	// native range operators retain their separate historical-fragment contract.
	ranges := make(recipeOrderedRanges, 128)
	for i := range ranges {
		ranges[i] = satRange{Start: uint64(i * 2), End: uint64(i*2 + 1)}
	}
	m := recipeOrderedMachine{ctx: context.Background(), work: recipeOrderedMaxWork - 16}
	if _, _, err := m.protocolCall("list_append", []recipeOrderedValue{{Kind: "list", List: []recipeOrderedValue{}}, {Kind: "ranges", Ranges: ranges}}); !errors.Is(err, errRecipeStateBudget) {
		t.Fatal("range validation escaped new collection budget", err)
	}
}

func TestRecipeProtocolNestedValidationCancellation(t *testing.T) {
	items := make([]recipeOrderedValue, 4096)
	for i := range items {
		items[i] = rovUint(uint64(i))
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	observed := &recipeCancelOnCheckContext{Context: ctx, cancel: cancel, remaining: 20}
	m := recipeOrderedMachine{ctx: observed}
	object := recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"nested": {Kind: "list", List: items}}}
	if _, _, err := m.protocolCall("object_set", []recipeOrderedValue{object, rovText("extra"), rovUint(1)}); !errors.Is(err, context.Canceled) {
		t.Fatal("recursive validation ignored cancellation", err)
	}
	if m.work >= len(items) || observed.remaining != 0 {
		t.Fatal("cancellation waited for the whole nested value", m.work, observed.remaining)
	}
}

func TestRecipeProtocolByteWorkAndCancellation(t *testing.T) {
	large := bytes.Repeat([]byte{'a'}, 8192)
	for _, name := range []string{"bytes_sha256", "bytes_reverse", "bytes_utf8", "bytes_hex", "bytes_trim_end"} {
		t.Run(name, func(t *testing.T) {
			args := []recipeOrderedValue{rovBytes(large)}
			if name == "bytes_trim_end" {
				args = append(args, rovUint('a'))
			}
			m := recipeOrderedMachine{ctx: context.Background(), work: recipeOrderedMaxWork - 4}
			if _, _, err := m.protocolCall(name, args); !errors.Is(err, errRecipeStateBudget) {
				t.Fatal("linear byte work was uncharged", err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			m = recipeOrderedMachine{ctx: &recipeCancelOnCheckContext{Context: ctx, cancel: cancel, remaining: 3}}
			if _, _, err := m.protocolCall(name, args); !errors.Is(err, context.Canceled) {
				t.Fatal("byte processing ignored cancellation", err)
			}
		})
	}
	push := append([]byte{77, 0, 32}, large...)
	for _, name := range []string{"script_token_at", "script_tokens"} {
		args := []recipeOrderedValue{rovBytes(push)}
		remaining := 12
		if name == "script_token_at" {
			args = append(args, rovUint(0))
			remaining = 4
		}
		m := recipeOrderedMachine{ctx: context.Background(), work: recipeOrderedMaxWork - remaining}
		if _, _, err := m.protocolCall(name, args); !errors.Is(err, errRecipeStateBudget) {
			t.Fatal("script push copying was uncharged", name, err)
		}
	}
	compressed, _ := hex.DecodeString("1b0f27f82700e2b14020d90300")
	m := recipeOrderedMachine{ctx: context.Background(), work: recipeOrderedMaxWork - 10}
	if _, _, err := m.protocolCall("bytes_brotli", []recipeOrderedValue{rovBytes(compressed), rovUint(10000)}); !errors.Is(err, errRecipeStateBudget) {
		t.Fatal("decoder work exhaustion became malformed content", err)
	}
}

func TestRecipeProtocolByteChunkBoundaries(t *testing.T) {
	m := recipeOrderedMachine{ctx: context.Background()}
	for offset := 0; offset < 6; offset++ {
		value := strings.Repeat("a", (64<<10)-offset) + "€🙂" + strings.Repeat("z", 200)
		v, _, err := m.protocolCall("bytes_utf8", []recipeOrderedValue{rovBytes([]byte(value))})
		if err != nil || v.Kind != "text" || v.Text != value {
			t.Fatal("UTF-8 split at a work chunk boundary", offset, err)
		}
	}
	invalid := bytes.Repeat([]byte{0x80}, (64<<10)+1)
	if v, _, err := m.protocolCall("bytes_utf8", []recipeOrderedValue{rovBytes(invalid)}); err != nil || v.Kind != "missing" {
		t.Fatal("invalid continuation sequence accepted", err)
	}
	value := bytes.Repeat([]byte("a€🙂"), 11000)
	wantHash := sha256.Sum256(value)
	v, _, err := m.protocolCall("bytes_sha256", []recipeOrderedValue{rovBytes(value)})
	if err != nil || !bytes.Equal(v.Bytes, wantHash[:]) {
		t.Fatal("chunked digest changed", err)
	}
	v, _, err = m.protocolCall("bytes_hex", []recipeOrderedValue{rovBytes(value)})
	if err != nil || v.Text != hex.EncodeToString(value) {
		t.Fatal("chunked hex encoding changed", err)
	}
}
