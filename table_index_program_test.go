package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"testing"
)

func editIndex(id string) streamDefinition {
	d := reviewedPrograms[id].definition
	d.Fields = maps.Clone(d.Fields)
	d.Functions = slices.Clone(d.Functions)
	return d
}

// A reader, field or recipe change needs an explicit format decision before
// an existing store can be extended. Reordering keys in the JSON is harmless.
func TestRC11IndexContract(t *testing.T) {
	raw, e := os.ReadFile("testdata/rc12-index-contract.json")
	if e != nil {
		t.Fatal(e)
	}
	var want recipeCompatibility
	if e = json.Unmarshal(raw, &want); e != nil {
		t.Fatal(e)
	}
	have := reviewedIndexCompatibility()
	// In RC12 the definition, like a user assignment, has its own identity.
	// Check it also reproduces the older composite lock with the same locator.
	prior, e := os.ReadFile("testdata/rc11-index-contract.json")
	var old recipeCompatibility
	if e != nil || json.Unmarshal(prior, &old) != nil || old.OutputColumns != indexDigest(struct{ Output, Position string }{have.OutputColumns, have.Definitions[locatorOutputs]}) {
		t.Fatal("reviewed RC11 source no longer matches")
	}
	if have.Contract != want.Contract || have.OutputColumns != want.OutputColumns || !maps.Equal(have.Definitions, want.Definitions) {
		t.Fatal("the reviewed recipe or reader changed. Check old data before updating the version lock")
	}
}

func TestRC11WireIndexPrograms(t *testing.T) {
	_, _, raw := readyFixture(t, 170)
	b, err := parseBlockAtTarget(columnTarget(170, raw[170][:80]), raw[170], "fixture", false)
	if err != nil {
		t.Fatal(err)
	}
	want := []int{215, 220, 410}
	original := []*locatorBatch{}
	copyOf := []*locatorBatch{}
	edited := []*locatorBatch{}
	for i, id := range locatorIDs {
		d := editIndex(id)
		d.Name = "My " + d.Name
		p, e := compileIndex(d)
		if e != nil {
			t.Fatal(e)
		}
		original = append(original, &locatorBatch{ID: id, From: 170})
		copyOf = append(copyOf, &locatorBatch{program: p, ID: id, From: 170})
		d = editIndex(id)
		if i < 3 {
			d.Functions = append(d.Functions, "NEXT(at) = at + 1")
			d.Fields["start"] = "NEXT(" + d.Fields["start"] + ")"
		} else {
			d.Fields["include"] = "0"
		}
		p, e = compileIndex(d)
		if e != nil {
			t.Fatal(e)
		}
		if p.hash == reviewedPrograms[id].hash {
			t.Fatal("same fingerprint after an edit")
		}
		edited = append(edited, &locatorBatch{program: p, ID: id, From: 170})
	}
	if err = appendLocatorBlock(&b, slices.Concat(original, copyOf, edited)...); err != nil {
		t.Fatal(err)
	}
	for i, x := range original {
		if !bytes.Equal(x.Blocks[0], copyOf[i].Blocks[0]) || !slices.Equal(x.Keys, copyOf[i].Keys) {
			t.Fatal("different bytes for copy", x.ID)
		}
		if bytes.Equal(x.Blocks[0], edited[i].Blocks[0]) {
			t.Fatal("unapplied edit", x.ID)
		}
		if x.ID == locatorSpenders {
			if len(x.Keys) != 1 || len(edited[i].Keys) != 0 {
				t.Fatal("unapplied filter")
			}
			continue
		}
		for delta, q := range []*locatorBatch{x, edited[i]} {
			set, e := decodeLocatorBlock(x.ID, q.Blocks[0])
			if e != nil {
				t.Fatal(e)
			}
			j := 0
			if x.ID == locatorOutputs {
				j = 1
			}
			pos, _, _, e := set.at(1, j)
			if e != nil || pos != want[i]+delta {
				t.Fatal(x.ID, pos, e)
			}
		}
	}
	t.Log("Block 170 matched for all four copies. Changing the function moved the positions by one byte and the new filter emitted no spends.")
}
func TestRC11CustomRowBounds(t *testing.T) {
	_, _, raw := readyFixture(t, 170)
	b, e := parseBlockAtTarget(columnTarget(170, raw[170][:80]), raw[170], "fixture", false)
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		expr  string
		valid bool
	}{
		{"IF(output_index == 0, script_offset + script_length - 1, script_offset - 9)", true},
		{"script_offset + script_length", false},
		{"script_offset - 10", false},
	} {
		d := editIndex(locatorOutputs)
		d.Fields["start"] = tc.expr
		prog, e := compileIndex(d)
		if e != nil {
			t.Fatal(e)
		}
		q := &locatorBatch{ID: prog.id, From: 170, program: prog}
		if e := appendLocatorBlock(&b, q); (e == nil) != tc.valid {
			t.Fatalf("%s: %v", tc.expr, e)
		}
		if tc.valid {
			set, e := decodeLocatorBlock(q.ID, q.Blocks[0])
			if e != nil {
				t.Fatal(e)
			}
			first, end, _, e := set.at(1, 0)
			if e != nil || first != 409 || end != 410 {
				t.Fatal(first, end, e)
			}
			if set.checkOrder(locatorOutputs) == nil {
				t.Fatal("record starts must obey their minimum distances")
			}
		}
	}
}

func TestRC11RuleCopies(t *testing.T) {
	for _, edit := range []bool{false, true} {
		d := editIndex(coinTrack)
		d.Name = "My UTXO"
		if edit {
			d.Functions = append(d.Functions, "TWICE(n) = n * 2")
			d.Fields["value"] = "TWICE(value_sats)"
		}
		program, e := compileIndex(d)
		if e != nil {
			t.Fatal(e)
		}
		b, e := newStateBatch(stateMemory(t), stateHead{}, fieldRunTrack{Amounts: true}.coinPolicy())
		if e != nil {
			t.Fatal(e)
		}
		b.program = program
		for n := int64(0); n < 4; n++ {
			if e = stateRuleApply(b, stateRuleBlock(n)); e != nil {
				t.Fatal(e)
			}
		}
		total := uint64(15)
		if edit {
			total = 30
		}
		if b.head.tip().Total != total || b.head.tip().Rows != 3 {
			t.Fatal(b.head.tip())
		}
		if e = b.rewind(t.Context()); e != nil || b.head.tip().Total != total*2/3 {
			t.Fatal(b.head.tip(), e)
		}
	}
}
func TestRC11RejectInvalidDefinitions(t *testing.T) {
	for _, id := range append([]string{coinTrack}, locatorIDs[:]...) {
		for k := range reviewedPrograms[id].definition.Fields {
			for _, bad := range []string{"", "missing_field", "recursive(1)", "1<<10"} {
				d := editIndex(id)
				d.Fields[k] = bad
				if _, e := compileIndex(d); e == nil {
					t.Fatal("accepted", id, k, bad)
				}
			}
		}
	}
	for _, rows := range [][]string{{"a:4", "a:1"}, {"a:0"}, {"a:bytes", "b:flag(0,0)"}, {"a:81"}} {
		if _, e := compileReader(rows); e == nil {
			t.Fatal(rows)
		}
	}
	_, _, raw := readyFixture(t, 1)
	b, e := parseBlockAtTarget(columnTarget(1, raw[1][:80]), raw[1], "fixture", false)
	if e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{"0", "1/0", fmt.Sprint(len(raw[1])), "BYTE(4000000)", "1 - 2"} {
		d := editIndex(locatorOutputs)
		d.Fields["start"] = bad
		p, e := compileIndex(d)
		if e != nil {
			t.Fatal(e)
		}
		batch := &locatorBatch{ID: p.id, From: 1, program: p}
		if e = appendLocatorBlock(&b, batch); e == nil || len(batch.Blocks) > 0 {
			t.Fatal("unchecked saved position", bad)
		}
	}
}
