package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"reflect"
	"strings"
	"testing"
)

func recipeDecoderTestCall(t *testing.T, name string, args ...recipeOrderedValue) recipeOrderedValue {
	t.Helper()
	m := recipeOrderedMachine{ctx: context.Background()}
	value, known, err := m.protocolCall(name, args)
	if err != nil || !known {
		t.Fatal(name, known, err)
	}
	if err := recipeOrderedCheck(value, 0); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestRecipeDecoderARC4RFC6229(t *testing.T) {
	// RFC 6229 section 2, 40-bit key. Test both the start and a later stream
	// offset; the primitive never applies an implicit initial-byte discard.
	key := []byte{1, 2, 3, 4, 5}
	value := recipeDecoderTestCall(t, "bytes_arc4", rovBytes(make([]byte, 4112)), rovBytes(key))
	if value.Object["state"].Text != "value" {
		t.Fatal(value)
	}
	for _, vector := range []struct {
		offset int
		hex    string
	}{
		{0, "b2396305f03dc027ccc3524a0a1118a8"},
		{16, "6982944f18fc82d589c403a47a0d0919"},
		{256, "1cfcf62b03eddb641d77dfcf7f8d8c93"},
		{4096, "ff25b58995996707e51fbdf08b34d875"},
	} {
		if got := hex.EncodeToString(value.Object["bytes"].Bytes[vector.offset : vector.offset+16]); got != vector.hex {
			t.Fatal(vector.offset, got)
		}
	}
	plain := bytes.Repeat([]byte("historical payload"), 9000)
	before := append([]byte(nil), plain...)
	encrypted := recipeDecoderTestCall(t, "bytes_arc4", recipeOrderedValue{Kind: "bytes", Bytes: plain}, recipeOrderedValue{Kind: "bytes", Bytes: key})
	decoded := recipeDecoderTestCall(t, "bytes_arc4", encrypted.Object["bytes"], rovBytes(key))
	if !bytes.Equal(decoded.Object["bytes"].Bytes, plain) || !bytes.Equal(before, plain) || !bytes.Equal(key, []byte{1, 2, 3, 4, 5}) {
		t.Fatal("ARC4 round trip or input ownership")
	}
	decoded.Object["bytes"].Bytes[0] ^= 1
	if !bytes.Equal(before, plain) {
		t.Fatal("ARC4 output aliases input")
	}
	for _, size := range []int{0, 257} {
		invalid := recipeDecoderTestCall(t, "bytes_arc4", rovBytes([]byte{1}), rovBytes(make([]byte, size)))
		if invalid.Object["state"].Text != "invalid" || len(invalid.Object["bytes"].Bytes) != 0 {
			t.Fatal("invalid key produced bytes", size, invalid)
		}
	}
	for _, size := range []int{1, 256} {
		empty := recipeDecoderTestCall(t, "bytes_arc4", rovBytes(nil), rovBytes(make([]byte, size)))
		if empty.Object["state"].Text != "value" || len(empty.Object["bytes"].Bytes) != 0 {
			t.Fatal("empty input with valid key", size, empty)
		}
	}
}

func TestRecipeDecoderJSONExactSyntaxAndChildren(t *testing.T) {
	// RFC 8259: root values, ordered arrays, exact number grammar, and names
	// whose duplication is a protocol policy rather than silently last-wins.
	decode := func(raw string, trailing bool) recipeOrderedValue {
		return recipeDecoderTestCall(t, "json_item", rovBytes([]byte(raw)), rovBool(trailing))
	}
	for _, tc := range []struct{ raw, kind string }{
		{`{}`, "object"}, {`[]`, "array"}, {`true`, "bool"}, {`false`, "bool"},
		{`null`, "null"}, {`"text"`, "string"}, {`-0`, "number"}, {`1.2300e+9999`, "number"},
		{`18446744073709551616`, "number"}, {`340282366920938463463374607431768211455`, "number"},
	} {
		value := decode(" \n"+tc.raw+" \t", false)
		if value.Object["state"].Text != "value" || value.Object["kind"].Text != tc.kind || string(value.Object["raw"].Bytes) != tc.raw || len(value.Object["rest"].Bytes) != 0 {
			t.Fatal(tc, value)
		}
		if tc.kind == "number" && value.Object["number"].Text != tc.raw {
			t.Fatal("number token changed", value)
		}
	}
	raw := `{"a":1,"\u0061":-0,"nested":[false,{"x":1e9999}],"__proto__":null}`
	value := decode(raw, false)
	pairs := value.Object["pairs"].List
	if len(pairs) != 4 || pairs[0].Object["key"].Text != "a" || pairs[1].Object["key"].Text != "a" || string(pairs[1].Object["key_raw"].Bytes) != `"\u0061"` || string(pairs[1].Object["value"].Bytes) != "-0" {
		t.Fatal("duplicate key, spelling or order lost", value)
	}
	nested := decode(string(pairs[2].Object["value"].Bytes), false)
	if nested.Object["kind"].Text != "array" || len(nested.Object["items"].List) != 2 || string(nested.Object["items"].List[1].Bytes) != `{"x":1e9999}` {
		t.Fatal(nested)
	}
	if got := decode(`"\uD83E\uDE90\n"`, false).Object["text"].Text; got != "🪐\n" {
		t.Fatal("Unicode scalar decoding", got)
	}
	trailing := decode(`  [1] trailing`, true)
	if trailing.Object["state"].Text != "value" || string(trailing.Object["rest"].Bytes) != " trailing" || string(trailing.Object["raw"].Bytes) != "[1]" {
		t.Fatal(trailing)
	}
	for _, raw := range []string{"", " ", "01", "-01", "+1", "1.", ".1", "1e", "1e+", "NaN", "Infinity", "{}x", "[1,]", `{"a":1,}`, `{"a" 1}`, `"\ud800"`, `"\udc00"`, `"\ud800\u0041"`, "\"\xff\"", "\"a\nb\"", `"\x41"`, `"\u0z00"`, `{"x":[{"a":}]}`} {
		got := decode(raw, false)
		if got.Object["state"].Text != "invalid" || len(got.Object["raw"].Bytes) != 0 || len(got.Object["items"].List) != 0 || len(got.Object["pairs"].List) != 0 {
			t.Fatal("invalid JSON leaked partial parse", raw, got)
		}
	}
	input := []byte(`{"a":"b"}`)
	owned := recipeDecoderTestCall(t, "json_item", recipeOrderedValue{Kind: "bytes", Bytes: input}, rovBool(false))
	input[2] = 'z'
	if string(owned.Object["raw"].Bytes) != `{"a":"b"}` || owned.Object["pairs"].List[0].Object["key"].Text != "a" {
		t.Fatal("JSON aliases caller bytes")
	}
}

func recipeDecoderTestVarint(value *big.Int) []byte {
	n := new(big.Int).Set(value)
	mask := big.NewInt(127)
	var encoded []byte
	for n.BitLen() > 7 {
		encoded = append(encoded, byte(new(big.Int).And(n, mask).Uint64())|0x80)
		n.Rsh(n, 7)
	}
	return append(encoded, byte(n.Uint64()))
}

func TestRecipeDecoderLEB128U128OrdVectors(t *testing.T) {
	// ord 0.23.3 crates/ordinals/src/varint.rs accepts 19-byte non-minimal
	// encodings, u128::MAX, and distinguishes overlong/overflow/unterminated.
	decode := func(raw []byte, offset uint64) recipeOrderedValue {
		return recipeDecoderTestCall(t, "leb128_u128", rovBytes(raw), rovUint(offset))
	}
	max := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 128), big.NewInt(1))
	values := []*big.Int{new(big.Int), big.NewInt(127), big.NewInt(128), big.NewInt(624485), max}
	for bit := 0; bit < 128; bit++ {
		values = append(values, new(big.Int).Lsh(big.NewInt(1), uint(bit)))
	}
	for _, integer := range values {
		encoded := recipeDecoderTestVarint(integer)
		data := append(append([]byte{0xff, 0xff}, encoded...), 0x01)
		got := decode(data, 2)
		o := got.Object
		if o["state"].Text != "value" || o["reason"].Text != "" || o["decimal"].Text != integer.String() || o["lo"].Uint != integer.Uint64() || o["hi"].Uint != new(big.Int).Rsh(new(big.Int).Set(integer), 64).Uint64() || o["consumed"].Uint != uint64(len(encoded)) || o["next"].Uint != uint64(len(encoded)+2) {
			t.Fatal(integer.String(), hex.EncodeToString(encoded), got)
		}
		if next := decode(data, o["next"].Uint); next.Object["decimal"].Text != "1" {
			t.Fatal("sequence offset failed", next)
		}
	}
	if encoded := hex.EncodeToString(recipeDecoderTestVarint(big.NewInt(624485))); encoded != "e58e26" {
		t.Fatal(encoded)
	}
	validLongZero := append(bytes.Repeat([]byte{0x80}, 18), 0)
	if got := decode(validLongZero, 0); got.Object["state"].Text != "value" || got.Object["decimal"].Text != "0" || got.Object["consumed"].Uint != 19 {
		t.Fatal("non-minimal encoding rejected", got)
	}
	for _, tc := range []struct {
		raw    []byte
		offset uint64
		reason string
	}{
		{nil, 0, "unterminated"}, {[]byte{0x80}, 0, "unterminated"},
		{bytes.Repeat([]byte{0x80}, 19), 0, "unterminated"},
		{append(bytes.Repeat([]byte{0x80}, 19), 0), 0, "overlong"},
		{append(bytes.Repeat([]byte{0x80}, 18), 4), 0, "overflow"},
		{append(bytes.Repeat([]byte{0x80}, 18), 0x84), 0, "overflow"},
		{[]byte{0}, 2, "out_of_range"}, {[]byte{0}, ^uint64(0), "out_of_range"},
	} {
		got := decode(tc.raw, tc.offset)
		if got.Object["state"].Text != "invalid" || got.Object["reason"].Text != tc.reason || got.Object["consumed"].Uint != 0 || got.Object["next"].Uint != tc.offset || got.Object["decimal"].Text != "" || got.Object["lo"].Uint != 0 || got.Object["hi"].Uint != 0 {
			t.Fatal(tc, got)
		}
	}
}

func TestRecipeDecoderResourceLimitsAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []recipeOrderedValue
	}{
		{"bytes_arc4", []recipeOrderedValue{rovBytes(make([]byte, recipeMaxDecodedBytes+1)), rovBytes([]byte{1})}},
		{"leb128_u128", []recipeOrderedValue{rovBytes(make([]byte, recipeMaxDecodedBytes+1)), rovUint(0)}},
		{"json_item", []recipeOrderedValue{rovBytes(make([]byte, recipeJSONItemMaxBytes+1)), rovBool(false)}},
		{"json_item", []recipeOrderedValue{rovBytes([]byte(strings.Repeat("[", recipeJSONItemMaxDepth+1) + "0" + strings.Repeat("]", recipeJSONItemMaxDepth+1))), rovBool(false)}},
		{"json_item", []recipeOrderedValue{rovBytes([]byte("[" + strings.Repeat("0,", recipeJSONItemMaxNodes) + "0]")), rovBool(false)}},
	} {
		m := recipeOrderedMachine{ctx: context.Background()}
		if _, _, err := m.protocolCall(tc.name, tc.args); !errors.Is(err, errRecipeStateBudget) {
			t.Fatal("limit became malformed-data state", tc.name, err)
		}
	}
	for _, tc := range []struct {
		name string
		args []recipeOrderedValue
	}{
		{"bytes_arc4", []recipeOrderedValue{rovBytes(make([]byte, 1<<20)), rovBytes([]byte{1})}},
		{"json_item", []recipeOrderedValue{rovBytes([]byte(`"` + strings.Repeat("a", 1<<20) + `"`)), rovBool(false)}},
		{"leb128_u128", []recipeOrderedValue{rovBytes(append(bytes.Repeat([]byte{0x80}, 18), 3)), rovUint(0)}},
	} {
		ctx, cancel := context.WithCancel(context.Background())
		observed := &recipeCancelOnCheckContext{Context: ctx, cancel: cancel, remaining: 5}
		m := recipeOrderedMachine{ctx: observed}
		_, _, err := m.protocolCall(tc.name, tc.args)
		cancel()
		if !errors.Is(err, context.Canceled) {
			t.Fatal("in-operation cancellation lost", tc.name, err)
		}
		m = recipeOrderedMachine{ctx: context.Background(), work: recipeOrderedMaxWork - 2}
		if _, _, err := m.protocolCall(tc.name, tc.args); !errors.Is(err, errRecipeStateBudget) {
			t.Fatal("event work exhausted silently", tc.name, err)
		}
	}
	for _, name := range []string{"bytes_arc4", "json_item", "leb128_u128"} {
		m := recipeOrderedMachine{ctx: context.Background()}
		if _, known, err := m.protocolCall(name, []recipeOrderedValue{rovText("wrong"), rovUint(0)}); !known || err == nil {
			t.Fatal("wrong argument types accepted", name, known, err)
		}
	}
	for _, tc := range []struct {
		name string
		args []recipeOrderedValue
	}{
		{"bytes_arc4", []recipeOrderedValue{rovBytes(make([]byte, 8192)), rovBytes([]byte{1})}},
		{"json_item", []recipeOrderedValue{rovBytes([]byte(`"` + strings.Repeat("a", 8192) + `"`)), rovBool(false)}},
	} {
		remaining := 4096
		m := recipeOrderedMachine{ctx: context.Background(), remainingValueBytes: &remaining}
		if _, _, err := m.protocolCall(tc.name, tc.args); !errors.Is(err, errRecipeStateBudget) {
			t.Fatal("host admission ignored before result allocation", tc.name, err)
		}
	}
}

func TestRecipeDecoderPublicCompilerPreviewAndCatalogue(t *testing.T) {
	a := recipePreviewTestApp(t)
	before := recipePreviewFiles(t, a.dataDir)
	for _, tc := range []struct {
		name string
		args []recipeOrderedExpr
		want string
	}{
		{"bytes_arc4", []recipeOrderedExpr{roLit(rovBytes(make([]byte, 16))), roLit(rovBytes([]byte{1, 2, 3, 4, 5}))}, "b2396305f03dc027ccc3524a0a1118a8"},
		{"json_item", []recipeOrderedExpr{roLit(rovBytes([]byte(`{"n":18446744073709551616}`))), roLit(rovBool(false))}, "object"},
		{"leb128_u128", []recipeOrderedExpr{roLit(rovBytes(append(bytes.Repeat([]byte{0xff}, 18), 3))), roLit(rovUint(0))}, "340282366920938463463374607431768211455"},
	} {
		program := recipeOrderedProgram{Steps: []recipeOrderedInstruction{{Op: "for_events", Body: []recipeOrderedInstruction{{Op: "if", Expr: roCall("eq", roField("kind"), roLit(rovText("tx_begin"))), Body: []recipeOrderedInstruction{{Op: "emit", Table: "decoded", Key: roLit(rovText("row")), Expr: recipeOrderedExpr{Object: map[string]recipeOrderedExpr{"result": roCall(tc.name, tc.args...)}}}}}}}}}
		rawProgram, err := recipeOrderedProgramJSON(program)
		if err != nil {
			t.Fatal(err)
		}
		d := recipeDefinition{Format: "gateway-recipe", Version: 1, ID: "decoder-" + tc.name, Name: "Decoder", Source: "bitcoin.events", Origin: 0, History: "sparse", Storage: recipeOrderedSparseStorage, Tables: []recipeTable{{Name: "decoded", Key: "key"}}, Ordered: rawProgram}
		raw, err := recipeMarshalDocument(d)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := parseRecipe(raw)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = compileRecipe(parsed); err != nil {
			t.Fatal("public compile rejected decoder", tc.name, err)
		}
		out := a.recipePreview(context.Background(), recipePreviewTestRequest(string(raw)))
		if out.Status != "ok" || len(out.Rows) != 1 || !strings.Contains(out.Rows[0].ValueJSON, tc.want) {
			t.Fatal("real bounded interpreter preview", tc.name, out)
		}
		found := false
		for _, function := range recipeOrderedFunctions() {
			if function.Name == tc.name && len(function.Arguments) == 2 && reflect.DeepEqual(function.Result.Types, []string{"object"}) {
				found = true
			}
		}
		if !found {
			t.Fatal("decoder omitted from public catalogue", tc.name)
		}
	}
	if !reflect.DeepEqual(before, recipePreviewFiles(t, a.dataDir)) {
		t.Fatal("decoder preview modified the profile")
	}
	// New operations are typed-only and do not change the scalar language.
	d, err := parseRecipe([]byte(recipeHelpTransactions))
	if err != nil {
		t.Fatal(err)
	}
	d.Steps[len(d.Steps)-1].Row["json"] = recipeExpr{Call: "json_item", Args: []recipeExpr{{Literal: json.RawMessage(`"{}"`)}, {Literal: json.RawMessage(`false`)}}}
	if _, err = compileRecipe(d); err == nil {
		t.Fatal("typed decoder silently extended scalar VM")
	}
}
