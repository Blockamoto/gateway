package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func recipePropertiesFlowFixture(t *testing.T) *recipeProgram {
	t.Helper()
	raw, err := os.ReadFile("recipes/protocols/ord-properties-from-bitcoin.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	p, err := compileRecipe(d)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func recipePropertyFlowAttributes(a recipeOrdAttributes) recipeOrderedValue {
	title := ""
	if a.Title != nil {
		title = *a.Title
	}
	traits := []recipeOrderedValue{}
	for _, trait := range a.Traits {
		value := trait.Value
		kinds := map[recipeCBORKind]string{recipeCBORUnsigned: "unsigned", recipeCBORNegative: "negative", recipeCBORBool: "bool", recipeCBORNull: "null", recipeCBORText: "text"}
		traits = append(traits, recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"name": rovText(trait.Name), "value": {Kind: "object", Object: map[string]recipeOrderedValue{"kind": rovText(kinds[value.Kind]), "uint": rovUint(value.Uint), "text": rovText(value.Text), "bool": rovBool(value.Bool)}}}})
	}
	return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"has_title": rovBool(a.Title != nil), "title": rovText(title), "traits": {Kind: "list", List: traits}}}
}

func recipeComparePropertyFlow(t *testing.T, row recipeOrderedValue, occurrence inscriptionOccurrence) {
	t.Helper()
	want, err := recipeOrdDecodeProperties(occurrence.Envelope.Fields)
	if err != nil {
		t.Fatal(err)
	}
	gallery := []recipeOrderedValue{}
	for _, item := range want.Properties.Gallery {
		gallery = append(gallery, recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"id": rovText(item.ID), "attributes": recipePropertyFlowAttributes(item.Attributes)}})
	}
	expected := recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"status": rovText(string(want.Status)), "attributes": recipePropertyFlowAttributes(want.Properties.Attributes), "gallery": {Kind: "list", List: gallery}}}
	if !reflect.DeepEqual(row.Object["properties"], expected) {
		t.Fatalf("%s properties differ\ngot %#v\nwant %#v", occurrence.ID, row.Object["properties"], expected)
	}
	if row.Object["id"].Text != occurrence.ID {
		t.Fatal("property row identity differs")
	}
	plain, err := recipeOrderedRowValue(row)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = json.Marshal(plain); err != nil {
		t.Fatal(err)
	}
}

func TestRecipeOrdPropertiesFlowRealBlock(t *testing.T) {
	p := recipePropertiesFlowFixture(t)
	block, want := recipeDependencyReferenceBlock(t)
	count := 0
	err := p.evaluateOrderedSparseTypedEventsInto(context.Background(), func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeBitcoinEventsFromBlock(context.Background(), block, sink)
	}, func(table, key string, row recipeOrderedValue) error {
		if count >= len(want.Occurrences) || table != "properties" || key != row.Object["ref"].Text {
			t.Fatal("unexpected property output")
		}
		recipeComparePropertyFlow(t, row, want.Occurrences[count])
		count++
		return nil
	})
	if err != nil || count != len(want.Occurrences) {
		t.Fatal(count, err)
	}
	t.Logf("property interpretation matched for %d real block-792435 reveals; positive properties are checked with controlled events", count)
}

func TestRecipeOrdPropertiesFlowSchema(t *testing.T) {
	p := recipePropertiesFlowFixture(t)
	hexBytes := func(s string) []byte {
		b, err := hex.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	inline := append([]byte{0xa2, 0, 0x81, 0xa2, 0, 0x58, 0x20}, bytes.Repeat([]byte{1}, 32)...)
	inline = append(inline, hexBytes("01a100646974656d01a200657469746c6501a5656c6576656c0366616374697665f5646e6f6e65f6636e65673b7fffffffffffffff64746578746178")...)
	packed := []byte{0xa2, 0, 0x81, 0xa1, 2, 3, 2, 0x58, 0x20}
	for i := byte(0); i < 32; i++ {
		packed = append(packed, i)
	}
	tests := []struct {
		name  string
		parts [][]byte
	}{
		{"absent", nil},
		{"inline-and-signed-traits", [][]byte{{17}, inline[:15], {17}, inline[15:]}},
		{"packed-gallery", [][]byte{{17}, packed}},
		{"brotli", [][]byte{{17}, hexBytes("0b0780a101a200"), {17}, hexBytes("62486901a16472617265f503"), {19}, []byte("br")}},
		{"brotli-trailing", [][]byte{{17}, hexBytes("0b0780a101a20062486901a16472617265f50300"), {19}, []byte("br")}},
		{"brotli-truncated", [][]byte{{17}, hexBytes("0b0780a101a20062486901a16472617265f5"), {19}, []byte("br")}},
		{"brotli-expansion", [][]byte{{17}, hexBytes("1b0f27f82700e2b14020d90300"), {19}, []byte("br")}},
		{"first-encoding", [][]byte{{17}, {0xa0}, {19}, []byte("gzip"), {19}, []byte("br")}},
	}
	for _, test := range []struct{ name, hex string }{
		{"empty", ""}, {"invalid", "ff"}, {"wrong-root", "8100"}, {"empty-map", "a0"}, {"trailing-cbor", "a0ff"}, {"unknown-negative-key", "a1206378797a"},
		{"missing-gallery-id-keeps-title", "a20081a001a1006178"}, {"bad-inline-id", "a10081a1004101"},
		{"duplicate-trait", "a101a101a26178f66178f4"}, {"indefinite-traits", "a101a101bfff"}, {"trait-bytes", "a101a101a161614101"},
		{"indefinite-title", "a101a1007f6161ff"}, {"signed-key-overflow", "a11b800000000000000000"}, {"unsigned-trait-overflow", "a101a101a161611b8000000000000000"},
		{"negative-trait-overflow", "a101a101a161613b8000000000000000"}, {"null-title-clears", "a101a200617800f6"},
		{"duplicate-title-last", "a101a2006161006162"}, {"indefinite-schema-maps", "bf01bf006178ffff"},
		{"unknown-field", "a103820001"}, {"noninteger-key", "a1617800"}, {"null-gallery-index", "a10081a102f6"},
		{"gallery-index-overflow", "a10081a1021b0000000100000000"}, {"packed-indefinite", "a1025fff"}, {"empty-trait-key", "a101a101a160f6"},
	} {
		tests = append(tests, struct {
			name  string
			parts [][]byte
		}{test.name, [][]byte{{17}, hexBytes(test.hex)}})
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			script := inscriptionTestScript(append(test.parts, []byte{})...)
			block := inscriptionTestBlock(inscriptionTestTx(script))
			want, err := extractInscriptionOccurrences(block)
			if err != nil || len(want.Occurrences) != 1 {
				t.Fatal("fixture", err)
			}
			oracle, err := recipeOrdDecodeProperties(want.Occurrences[0].Envelope.Fields)
			known := map[string]bool{"inline-and-signed-traits": true, "packed-gallery": true, "brotli": true, "brotli-trailing": true, "empty-map": true, "trailing-cbor": true, "unknown-negative-key": true, "missing-gallery-id-keeps-title": true, "null-title-clears": true, "duplicate-title-last": true, "indefinite-schema-maps": true, "unknown-field": true, "null-gallery-index": true, "empty-trait-key": true}
			status := recipeOrdPropertiesInvalid
			if test.name == "absent" {
				status = recipeOrdPropertiesAbsent
			} else if known[test.name] {
				status = recipeOrdPropertiesKnown
			}
			if err != nil || oracle.Status != status {
				t.Fatal("fixture status", oracle.Status, status, err)
			}
			count := 0
			// Controlled events test schema policy. Authenticated raw ownership and
			// real source traversal are exercised separately above.
			err = p.evaluateOrderedSparseTypedEventsInto(context.Background(), func(sink func(map[string]recipeOrderedValue) error) error {
				return recipeFlowControlledEvents(block, sink)
			}, func(_, _ string, row recipeOrderedValue) error {
				if count >= len(want.Occurrences) {
					t.Fatal("extra output")
				}
				recipeComparePropertyFlow(t, row, want.Occurrences[count])
				count++
				return nil
			})
			if err != nil || count != 1 {
				t.Fatal("property execution", count, err)
			}
		})
	}
}

// Controlled event policy fixtures do not establish authenticated raw ownership.
func recipeFlowControlledEvents(block blockView, sink func(map[string]recipeOrderedValue) error) error {
	for ti, tx := range block.Transactions {
		event := map[string]recipeOrderedValue{"kind": rovText("tx_begin"), "block": rovText(block.Hash), "height": rovUint(uint64(block.Height)), "txid": rovText(tx.TxID), "wtxid": rovText(tx.WTxID), "tx_index": rovUint(uint64(ti)), "coinbase": rovBool(tx.Coinbase)}
		if err := sink(event); err != nil {
			return err
		}
		for vin, input := range tx.Inputs {
			items := []recipeOrderedValue{}
			for _, item := range input.Witness {
				raw, err := hex.DecodeString(item)
				if err != nil {
					return err
				}
				items = append(items, rovBytes(raw))
			}
			event["kind"], event["input_index"], event["witness"] = rovText("input"), rovUint(uint64(vin)), recipeOrderedValue{Kind: "list", List: items}
			if err := sink(event); err != nil {
				return err
			}
		}
	}
	return nil
}

func TestRecipeOrdMetadataFlow(t *testing.T) {
	raw, err := os.ReadFile("recipes/protocols/ord-metadata-from-bitcoin.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	p, err := compileRecipe(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, status, kind string
		parts              [][]byte
	}{
		{"absent", "absent", "", nil},
		{"chunked-map", "known", "map", [][]byte{{5}, {0xa1}, {5}, {0, 1}}},
		{"negative", "known", "negative", [][]byte{{5}, {0x3b, 255, 255, 255, 255, 255, 255, 255, 255}}},
		{"duplicate-keys", "known", "map", [][]byte{{5}, {0xa2, 0, 0, 0, 1}}},
		{"trailing-rejected", "invalid", "", [][]byte{{5}, {0xa0, 0}}},
		{"empty-tag", "invalid", "", [][]byte{{5}, {}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			block := inscriptionTestBlock(inscriptionTestTx(inscriptionTestScript(append(test.parts, []byte{})...)))
			count := 0
			err := p.evaluateOrderedSparseTypedEventsInto(context.Background(), func(sink func(map[string]recipeOrderedValue) error) error {
				return recipeFlowControlledEvents(block, sink)
			}, func(_, _ string, row recipeOrderedValue) error {
				metadata := row.Object["metadata"].Object
				item := metadata["item"].Object
				if metadata["status"].Text != test.status || item["kind"].Text != test.kind {
					t.Fatal(metadata)
				}
				if test.name == "negative" && item["uint"].Uint != ^uint64(0) {
					t.Fatal("negative integer lost precision")
				}
				if test.name == "duplicate-keys" && len(item["pairs"].List) != 2 {
					t.Fatal("duplicate keys lost")
				}
				if _, err := recipeOrderedRowValue(row); err != nil {
					return err
				}
				count++
				return nil
			})
			if err != nil || count != 1 {
				t.Fatal(count, err)
			}
		})
	}
}
