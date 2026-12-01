package main

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"unsafe"
)

func TestRecipeStreamingTokenDescriptorCompatibility(t *testing.T) {
	// Each opcode is checked at every short truncation point, both at zero
	// and a nonzero script offset. The old public descriptor is the oracle.
	for opcode := 0; opcode <= 255; opcode++ {
		for length := 0; length <= 12; length++ {
			for _, offset := range []int{0, 3} {
				script := bytes.Repeat([]byte{0xff}, offset)
				script = append(script, byte(opcode))
				script = append(script, bytes.Repeat([]byte{byte(length)}, length)...)
				m := recipeOrderedMachine{ctx: context.Background(), executionProfile: recipeOrderedStreamingProfile}
				got, err := m.streamTokenValue(script, recipeStreamScriptHeader(script, offset))
				if err != nil {
					t.Fatal(err)
				}
				want := recipeScriptToken(script, uint64(offset))
				for _, key := range []string{"state", "offset", "end", "opcode", "push"} {
					a, b := got.Object[key], want.Object[key]
					if a.Kind != b.Kind || a.Text != b.Text || a.Uint != b.Uint || a.Bool != b.Bool {
						t.Fatalf("opcode=%d length=%d offset=%d key=%s: got %+v want %+v", opcode, length, offset, key, a, b)
					}
				}
				if a, b := got.Object["data"].Bytes, want.Object["data"].Bytes; !bytes.Equal(a, b) || (a == nil) != (b == nil) {
					t.Fatalf("opcode=%d length=%d offset=%d data/nil mismatch", opcode, length, offset)
				}
			}
		}
	}
}

func TestRecipeStreamingLegacyWorkAccounting(t *testing.T) {
	data := bytes.Repeat([]byte{'a'}, 64<<10)
	for _, name := range []string{"bytes_ascii", "bytes_equal", "bytes_find", "bytes_concat", "bytes_slice", "list_contains", "eq", "get"} {
		t.Run(name, func(t *testing.T) {
			vars := map[string]recipeOrderedValue{"a": rovBytes(data), "b": rovBytes(data)}
			args := []recipeOrderedExpr{roVar("a"), roVar("b")}
			switch name {
			case "bytes_ascii":
				args = args[:1]
			case "bytes_slice":
				vars["b"], vars["c"] = rovUint(0), rovUint(uint64(len(data)))
				args = append(args, roVar("c"))
			case "list_contains":
				vars["a"] = recipeOrderedValue{Kind: "list", List: []recipeOrderedValue{vars["b"]}}
			case "eq":
				vars["a"], vars["b"] = rovText(string(data)), rovText(string(data))
			case "get":
				vars["a"] = recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{string(data): rovUint(1)}}
				vars["b"] = rovText(string(data))
			}
			old := recipeOrderedMachine{ctx: context.Background(), vars: vars}
			if _, err := old.eval(roCall(name, args...), 0); err != nil || old.work > 10 {
				t.Fatal("old profile accounting changed", old.work, err)
			}
			v2 := recipeOrderedMachine{ctx: context.Background(), vars: vars, executionProfile: recipeOrderedStreamingProfile, work: recipeStreamingMaxWork - 16}
			if _, err := v2.eval(roCall(name, args...), 0); !errors.Is(err, errRecipeStateBudget) {
				t.Fatal("large legacy scalar operation bypassed v2 work", err)
			}
		})
	}
	// Passing the old event limit is legitimate inside a cumulative v2 unit.
	m := recipeOrderedMachine{ctx: context.Background(), executionProfile: recipeOrderedStreamingProfile, work: recipeOrderedMaxWork + 1}
	if _, _, err := m.rangeCall("range_value", []recipeOrderedValue{rovRanges(nil)}); err != nil {
		t.Fatal("legacy range operation retained the old event ceiling in v2", err)
	}
}

func TestRecipeStreamingCoreValidationChargesLargeValues(t *testing.T) {
	value := recipeOrderedValue{Kind: "list", List: make([]recipeOrderedValue, 1024)}
	for i := range value.List {
		value.List[i] = rovUint(uint64(i))
	}
	m := recipeOrderedMachine{ctx: context.Background(), executionProfile: recipeOrderedStreamingProfile, work: recipeStreamingMaxWork - 32}
	if err := m.valueCheck(value, 0); !errors.Is(err, errRecipeStateBudget) {
		t.Fatal("large literal/state/emit validation bypassed v2 work", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	m = recipeOrderedMachine{ctx: ctx, executionProfile: recipeOrderedStreamingProfile}
	if err := m.valueCheck(value, 0); !errors.Is(err, context.Canceled) {
		t.Fatal("core v2 validation ignored cancellation", err)
	}
}

func TestRecipeStreamingValueSealPreservesInlineSize(t *testing.T) {
	// Go stores map values above128 bytes indirectly. Sealing must use the
	// old alignment padding rather than regress every token/source map.
	if got := unsafe.Sizeof(recipeOrderedValue{}); got != 128 {
		t.Fatalf("ordered value grew beyond its existing inline size: %d", got)
	}
}
