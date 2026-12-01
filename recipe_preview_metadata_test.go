package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestRecipePreviewMetadataProvenance(t *testing.T) {
	field := recipeExpr{Field: []string{"metadata_hex"}}
	literal := recipeExpr{Literal: json.RawMessage(`"a0"`)}
	write := func(name string, expr recipeExpr) recipeStep {
		return recipeStep{Op: "write", Table: "items", Row: map[string]recipeExpr{
			"ref": {Field: []string{"ref"}}, name: expr,
		}}
	}
	for _, tc := range []struct {
		name, column string
		steps        []recipeStep
		want         bool
	}{
		{"direct", "metadata_hex", []recipeStep{write("metadata_hex", field)}, true},
		{"renamed", "encoded", []recipeStep{write("encoded", field)}, true},
		{"renamed punctuation", "meta/data~", []recipeStep{write("meta/data~", field)}, true},
		{"all writes direct", "encoded", []recipeStep{write("encoded", field), write("encoded", field)}, true},
		{"misleading literal name", "metadata_hex", []recipeStep{write("metadata_hex", literal)}, false},
		{"other source field", "metadata_hex", []recipeStep{write("metadata_hex", recipeExpr{Field: []string{"body_hex"}})}, false},
		{"mixed writes", "encoded", []recipeStep{write("encoded", field), write("encoded", literal)}, false},
		{"mixed writes reverse", "encoded", []recipeStep{write("encoded", literal), write("encoded", field)}, false},
		{"missing later", "encoded", []recipeStep{write("encoded", field), write("other", field)}, false},
		{"missing earlier", "encoded", []recipeStep{write("other", field), write("encoded", field)}, false},
		{"alias deliberately unsupported", "encoded", []recipeStep{{Op: "let", As: "meta", Value: &field}, write("encoded", recipeExpr{Variable: "meta"})}, false},
		{"function result", "encoded", []recipeStep{write("encoded", recipeExpr{Call: "cbor.decode", Args: []recipeExpr{field}})}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := recipeDefinition{Format: "gateway-recipe", Version: 1, ID: "metadata-proof", Name: "Metadata proof", Source: "bitcoin.reveal", History: "sparse", Tables: []recipeTable{{Name: "items", Key: "ref"}}, Steps: tc.steps}
			p, err := compileRecipe(d)
			if err != nil {
				t.Fatal(err)
			}
			before := p.semanticHash()
			schema := recipePreviewSchema(p)
			found := false
			for _, column := range schema[0].Columns {
				if column.Name == tc.column {
					found = true
					if got := column.InspectAs == "bitcoin.reveal.metadata_hex"; got != tc.want {
						t.Fatalf("column eligibility: %+v, want %v", column, tc.want)
					}
				}
			}
			if !found || before != p.semanticHash() {
				t.Fatal("missing column or schema inspection changed semantics")
			}
		})
	}
	// A coincidental column name in another source or typed contract is not
	// evidence of the scalar reveal field's encoding.
	d, err := parseRecipe([]byte(recipeHelpTransactions))
	if err != nil {
		t.Fatal(err)
	}
	d.Steps[len(d.Steps)-1].Row["metadata_hex"] = literal
	p, err := compileRecipe(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, program := range []*recipeProgram{p, recipeRevealTablesTestProgram(t, "metadata-typed", 0)} {
		for _, table := range recipePreviewSchema(program) {
			for _, column := range table.Columns {
				if column.InspectAs != "" {
					t.Fatal("unsupported contract marked inspectable", column)
				}
			}
		}
	}
}

func TestRecipePreviewMetadataActualRevealBytes(t *testing.T) {
	d, err := parseRecipe([]byte(`{"gateway":{"recipe":{"version":1,"id":"metadata-proof","name":"Metadata proof","source":"bitcoin.reveal","origin":0,"history":"sparse","tables":[{"name":"items","key":"ref"}],"steps":[{"op":"require","test":{"call":"present","args":[{"field":["metadata_hex"]}]}},{"op":"write","table":"items","row":{"ref":{"field":["ref"]},"encoded":{"field":["metadata_hex"]}}}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	p, err := compileRecipe(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"821bffffffffffffffff41ff", "a0", "ff", ""} {
		metadata, _ := hex.DecodeString(value)
		block := inscriptionTestBlock(inscriptionTestTx(inscriptionTestScript([]byte{5}, metadata, nil, []byte("body"))))
		inventory, err := extractInscriptionOccurrences(block)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := p.evaluateInscriptionBlock(context.Background(), block, &inventory)
		if err != nil || len(rows["items"]) != 1 {
			t.Fatal("metadata bytes must remain an ordinary scalar output", rows, err)
		}
		for _, row := range rows["items"] {
			if row["encoded"] != value {
				t.Fatalf("output changed bytes: %#v", row)
			}
			view, inspectErr := recipeMetadataInspect(recipeMetadataRequest{Action: "inspect_value", MetadataHex: row["encoded"].(string)})
			valid := value != "ff" && value != ""
			if (inspectErr == nil) != valid || valid && view.Node.RawHex != value {
				t.Fatal("decode status must not alter original output", view, inspectErr)
			}
		}
	}
	// Describe and Test share the same marker and retain the exact draft digest.
	raw := recipePreviewDocument(t, p)
	a := recipePreviewTestApp(t)
	for _, action := range []string{"describe", "test"} {
		req := recipePreviewTestRequest(raw)
		req.Action = action
		out := a.recipePreview(context.Background(), req)
		if out.Status != map[string]string{"describe": "described", "test": "empty"}[action] || out.Schema[0].Columns[0].InspectAs != "bitcoin.reveal.metadata_hex" || out.JSONSHA256 != recipeStoreHash([]byte(raw)) {
			t.Fatal(out)
		}
	}
}

func TestRecipeMetadataInspectValueExactRootTypes(t *testing.T) {
	for _, tc := range []struct{ raw, kind, display string }{
		{"1bffffffffffffffff", "unsigned", "18446744073709551615"},
		{"3bffffffffffffffff", "negative", "-18446744073709551616"},
		{"c249010000000000000000", "tag", "tag 2: 18446744073709551616"},
		{"f97e01", "float", "NaN"},
		{"f98000", "float", "-0"},
		{"fa7f800000", "float", "+Inf"},
		{"fbfff0000000000000", "float", "-Inf"},
		{"41ff", "bytes", "1 bytes: h'ff'"},
		{"6161", "text", `"a"`},
		{"f6", "null", "null"},
		{"f7", "undefined", "undefined"},
		{"f5", "bool", "true"},
		{"f820", "simple", "simple 32"},
		{"80", "array", "array (0 items)"},
		{"a0", "map", "map (0 entries)"},
		{"9f01ff", "array", "array (1 items)"},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			req := recipeMetadataRequest{Action: "inspect_value", MetadataHex: tc.raw}
			got := inspectTestRead(t, req)
			if got.Node.Type != tc.kind || got.Node.Display != tc.display || got.Node.RawHex != tc.raw || got.DocumentStatus != "not_applicable" || got.HasRecipe || got.Version != 0 {
				t.Fatalf("wrong CBOR root: %+v", got)
			}
			// The established map-only authoring action remains unchanged.
			req.Action = "inspect"
			_, err := recipeMetadataInspect(req)
			if (err == nil) != (tc.kind == "map") {
				t.Fatalf("authoring root contract changed: %v", err)
			}
		})
	}
	encoded := metadataTestTransform(t, recipeMetadataRequest{Action: "encode", RecipeJSON: metadataDocumentFixture})
	view := inspectTestRead(t, recipeMetadataRequest{Action: "inspect_value", MetadataHex: encoded.MetadataHex})
	if view.HasRecipe || view.Version != 0 || view.DocumentError != "" || view.DocumentStatus != "not_applicable" {
		t.Fatal("plain value inspection assigned recipe meaning", view)
	}
}

func TestRecipeMetadataInspectValuePagingIdentityAndKeys(t *testing.T) {
	var values [][]byte
	for i := 0; i < 55; i++ {
		values = append(values, []byte{0x18, byte(i)})
	}
	raw := inspectTestContainer(4, values...)
	req := inspectTestRequest(raw)
	req.Action = "inspect_value"
	first := inspectTestRead(t, req)
	if len(first.Children) != 25 || first.NextOffset == nil || *first.NextOffset != 25 {
		t.Fatal(first)
	}
	req.Offset, req.Limit, req.ExpectedMetadataSHA256 = 25, 50, first.MetadataSHA256
	last := inspectTestRead(t, req)
	if len(last.Children) != 30 || last.NextOffset != nil || string(last.Children[0].Segment) != "25" {
		t.Fatal(last)
	}
	req.Offset, req.Path = 0, []json.RawMessage{last.Children[29].Segment}
	if got := inspectTestRead(t, req); got.Node.Display != "54" {
		t.Fatal(got)
	}
	req.ExpectedMetadataSHA256 = strings.Repeat("0", 64)
	if _, err := recipeMetadataInspect(req); err == nil {
		t.Fatal("stale digest accepted")
	}
	req = recipeMetadataRequest{Action: "inspect_value", MetadataHex: "a3016161617801617802"}
	keys := inspectTestRead(t, req)
	for i, child := range keys.Children {
		req.Path = []json.RawMessage{child.KeySegment}
		key := inspectTestRead(t, req)
		if i == 0 && key.Node.Type != "unsigned" || i > 0 && key.Node.Type != "text" {
			t.Fatal("key type lost", key)
		}
		req.Path = []json.RawMessage{child.Segment}
		_ = inspectTestRead(t, req)
	}
	req.Path = []json.RawMessage{json.RawMessage(`"x"`)}
	if _, err := recipeMetadataInspect(req); err == nil {
		t.Fatal("duplicate key accepted as unique name")
	}
	tag := inspectTestRead(t, recipeMetadataRequest{Action: "inspect_value", MetadataHex: "c141ff", Path: []json.RawMessage{json.RawMessage(`{"tag":true}`)}})
	if tag.Node.Type != "bytes" || tag.Node.RawHex != "41ff" {
		t.Fatal("tag traversal lost exact bytes", tag)
	}
}

func TestRecipeMetadataInspectValueBoundsAndReadOnlyHTTP(t *testing.T) {
	a := recipePreviewTestApp(t)
	before := recipePreviewFiles(t, a.dataDir)
	for _, body := range []string{
		`{"action":"inspect_value","metadata_hex":"821bffffffffffffffff41ff"}`,
		`{"action":"inspect_value","metadata_hex":"a0"}`,
	} {
		out := indexInterfaceCall(indexInterfaceHandler(a), http.MethodPost, "/api/v1/index/recipes/metadata", body)
		if out.Code != 200 || out.Header().Get("Cache-Control") != "no-store" || !json.Valid(out.Body.Bytes()) || !strings.Contains(out.Body.String(), `"document_status":"not_applicable"`) {
			t.Fatal(out.Code, out.Body.String())
		}
	}
	for _, body := range []string{
		`{"action":"inspect_value","metadata_hex":""}`,
		`{"action":"inspect_value","metadata_hex":"zz"}`,
		`{"action":"inspect_value","metadata_hex":"a1"}`,
		`{"action":"inspect_value","metadata_hex":"0000"}`,
		`{"action":"inspect_value","metadata_hex":"a0","recipe_json":"{}"}`,
		`{"action":"inspect_value","metadata_hex":"a0","previous_recipe_sha256":"x"}`,
		`{"action":"inspect_value","metadata_hex":"a0","limit":51}`,
		`{"action":"inspect_value","metadata_hex":"a0","offset":-1}`,
		`{"action":"inspect_value","metadata_hex":"a0","offset":1}`,
		`{"action":"inspect_value","metadata_hex":"a0","metadata_sha256":"x"}`,
		`{"action":"inspect_value","action":"inspect","metadata_hex":"a0"}`,
		`{"action":"inspect_value","metadata_hex":"a0","extra":true}`,
	} {
		out := indexInterfaceCall(indexInterfaceHandler(a), http.MethodPost, "/api/v1/index/recipes/metadata", body)
		if out.Code != 400 {
			t.Fatal("invalid request accepted", body, out.Code, out.Body.String())
		}
	}
	for _, raw := range []string{
		strings.Repeat("00", recipeCBORMaxBytes+1),
		strings.Repeat("81", recipeCBORMaxDepth+1) + "00",
		"9a000186a0" + strings.Repeat("00", recipeCBORMaxNodes),
	} {
		if _, err := recipeMetadataInspect(recipeMetadataRequest{Action: "inspect_value", MetadataHex: raw}); err == nil {
			t.Fatal("CBOR byte/depth/node limit bypassed")
		}
	}
	long := inspectTestText(strings.Repeat("雪", 5000))
	view := inspectTestRead(t, recipeMetadataRequest{Action: "inspect_value", MetadataHex: hex.EncodeToString(long)})
	if !view.Node.RawTruncated || len(view.Node.RawHex) != 2*recipeMetadataInspectRawBytes || view.Node.RawBytes != len(long) {
		t.Fatal("root raw byte bound lost", view.Node)
	}
	if after := recipePreviewFiles(t, a.dataDir); !reflect.DeepEqual(before, after) {
		t.Fatal("metadata inspection changed profile", before, after)
	}
}
