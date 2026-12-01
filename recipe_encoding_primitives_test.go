package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"testing"
)

func TestRecipeCoreCBORItems(t *testing.T) {
	m := recipeOrderedMachine{ctx: context.Background()}
	decode := func(raw string, trailing bool) recipeOrderedValue {
		t.Helper()
		data, err := hex.DecodeString(raw)
		if err != nil {
			t.Fatal(err)
		}
		v, known, err := m.protocolCall("cbor_item", []recipeOrderedValue{rovBytes(data), rovBool(trailing)})
		if !known || err != nil {
			t.Fatal(raw, err)
		}
		if err := recipeOrderedCheck(v, 0); err != nil {
			t.Fatal(err)
		}
		return v
	}
	// Ordered duplicate keys, a full-width negative integer, and an indefinite
	// string must remain distinguishable from their JSON approximations.
	v := decode("a2013bffffffffffffffff017f61616162ff", false)
	if v.Object["state"].Text != "value" || v.Object["kind"].Text != "map" || len(v.Object["pairs"].List) != 2 {
		t.Fatal(v)
	}
	pairs := v.Object["pairs"].List
	if !bytes.Equal(pairs[0].Object["key"].Bytes, pairs[1].Object["key"].Bytes) {
		t.Fatal("duplicate keys lost")
	}
	neg := decode(hex.EncodeToString(pairs[0].Object["value"].Bytes), false)
	if neg.Object["kind"].Text != "negative" || neg.Object["uint"].Uint != ^uint64(0) {
		t.Fatal(neg)
	}
	text := decode(hex.EncodeToString(pairs[1].Object["value"].Bytes), false)
	if !text.Object["indefinite"].Bool || text.Object["text"].Text != "ab" {
		t.Fatal(text)
	}
	for _, test := range []struct{ raw, kind string }{{"00", "unsigned"}, {"40", "bytes"}, {"60", "text"}, {"820001", "array"}, {"c101", "tag"}, {"f5", "bool"}, {"f6", "null"}, {"f7", "undefined"}, {"f97e01", "float"}, {"f820", "simple"}} {
		x := decode(test.raw, false)
		if x.Object["kind"].Text != test.kind || x.Object["state"].Text != "value" || hex.EncodeToString(x.Object["raw"].Bytes) != test.raw {
			t.Fatal(test, x)
		}
	}
	if decode("f97e01", false).Object["float_bits"].Uint != 0x7e01 || decode("f97e01", false).Object["float_width"].Uint != 16 {
		t.Fatal("float bits lost")
	}
	if hex.EncodeToString(decode("c101", false).Object["tag"].Bytes) != "01" || len(decode("820001", false).Object["items"].List) != 2 {
		t.Fatal("encoded children lost")
	}
	for _, raw := range []string{"", "ff", "a101", "61ff", "9f", "00ff"} {
		if decode(raw, false).Object["state"].Text != "invalid" {
			t.Fatal("invalid CBOR accepted", raw)
		}
	}
	trail := decode("00ff", true)
	if trail.Object["state"].Text != "value" || hex.EncodeToString(trail.Object["rest"].Bytes) != "ff" {
		t.Fatal("explicit trailing policy lost")
	}
	input := []byte{0x41, 0x01}
	owned, _, err := m.protocolCall("cbor_item", []recipeOrderedValue{{Kind: "bytes", Bytes: input}, rovBool(false)})
	if err != nil {
		t.Fatal(err)
	}
	input[1] = 2
	if owned.Object["bytes"].Bytes[0] != 1 || owned.Object["raw"].Bytes[1] != 1 {
		t.Fatal("CBOR result aliases input")
	}
}

func TestRecipeCoreEncodingOperationalLimits(t *testing.T) {
	for _, test := range []struct {
		name string
		args []recipeOrderedValue
		want error
	}{
		{"cbor_item", []recipeOrderedValue{rovBytes(make([]byte, recipeCBORMaxBytes+1)), rovBool(false)}, errRecipeCBORBudget},
		{"cbor_item", []recipeOrderedValue{rovBytes(append(bytes.Repeat([]byte{0x81}, recipeCBORMaxDepth+1), 0)), rovBool(false)}, errRecipeCBORBudget},
		{"bytes_brotli", []recipeOrderedValue{rovBytes(nil), rovUint(recipeMaxDecodedBytes + 1)}, errRecipeStateBudget},
	} {
		m := recipeOrderedMachine{ctx: context.Background()}
		if _, _, err := m.protocolCall(test.name, test.args); !errors.Is(err, test.want) {
			t.Fatal(test.name, err)
		}
	}
	m := recipeOrderedMachine{ctx: context.Background(), work: recipeOrderedMaxWork - 4}
	if _, _, err := m.protocolCall("cbor_item", []recipeOrderedValue{rovBytes([]byte{0x83, 0, 0, 0}), rovBool(false)}); !errors.Is(err, errRecipeStateBudget) {
		t.Fatal("work exhaustion became invalid CBOR", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	m = recipeOrderedMachine{ctx: ctx}
	for _, name := range []string{"cbor_item", "bytes_brotli"} {
		if _, _, err := m.protocolCall(name, []recipeOrderedValue{rovBytes(nil), rovBool(false)}); !errors.Is(err, context.Canceled) {
			t.Fatal(name, err)
		}
	}
	m = recipeOrderedMachine{ctx: context.Background()}
	if _, _, err := m.protocolCall("mul_uint", []recipeOrderedValue{rovUint(^uint64(0)), rovUint(2)}); err == nil {
		t.Fatal("uint overflow wrapped")
	}
	v, _, err := m.protocolCall("mul_uint", []recipeOrderedValue{rovUint(^uint64(0)), rovUint(1)})
	if err != nil || v.Uint != ^uint64(0) {
		t.Fatal(v, err)
	}
}

func TestRecipeCoreBrotliBytes(t *testing.T) {
	compressed, _ := hex.DecodeString("0b0780a101a20062486901a16472617265f503")
	plain, _ := hex.DecodeString("a101a20062486901a16472617265f5")
	for _, test := range []struct {
		name  string
		data  []byte
		limit uint64
		state string
	}{
		{"exact", compressed, uint64(len(plain)), "value"},
		{"trailing", append(append([]byte(nil), compressed...), 0), 100, "value"},
		{"truncated", compressed[:len(compressed)-1], 100, "invalid"},
		{"invalid", []byte{0xff}, 100, "invalid"},
		{"bounded", compressed, uint64(len(plain) - 1), "limit"},
		{"zero", compressed, 0, "limit"},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := recipeOrderedMachine{ctx: context.Background()}
			v, known, err := m.protocolCall("bytes_brotli", []recipeOrderedValue{rovBytes(test.data), rovUint(test.limit)})
			if err != nil || !known || v.Object["state"].Text != test.state {
				t.Fatal(v, err)
			}
			if test.state == "value" && !bytes.Equal(v.Object["bytes"].Bytes, plain) {
				t.Fatal("decoded bytes differ")
			}
			if test.state != "value" && len(v.Object["bytes"].Bytes) != 0 {
				t.Fatal("partial bytes escaped")
			}
		})
	}
	// All decoder users share the same cancellable concurrency bound.
	recipeBrotliSlots <- struct{}{}
	recipeBrotliSlots <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		m := recipeOrderedMachine{ctx: ctx}
		_, _, err := m.protocolCall("bytes_brotli", []recipeOrderedValue{rovBytes(compressed), rovUint(100)})
		done <- err
	}()
	cancel()
	err := <-done
	<-recipeBrotliSlots
	<-recipeBrotliSlots
	if !errors.Is(err, context.Canceled) {
		t.Fatal("decoder wait cancellation", err)
	}
}
