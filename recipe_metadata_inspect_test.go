package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// Non-minimal heads make raw-byte assertions independent of the export codec.
func inspectTestText(text string) []byte {
	value := make([]byte, 5, 5+len(text))
	value[0] = 0x7a
	binary.BigEndian.PutUint32(value[1:], uint32(len(text)))
	return append(value, []byte(text)...)
}

func inspectTestContainer(major byte, values ...[]byte) []byte {
	count := len(values)
	if major == 5 {
		count /= 2
	}
	value := []byte{major<<5 | 25, byte(count >> 8), byte(count)}
	for _, child := range values {
		value = append(value, child...)
	}
	return value
}

func inspectTestRequest(raw []byte, path ...string) recipeMetadataRequest {
	req := recipeMetadataRequest{Action: "inspect", MetadataHex: hex.EncodeToString(raw)}
	for _, segment := range path {
		req.Path = append(req.Path, json.RawMessage(segment))
	}
	return req
}

func inspectTestRead(t *testing.T, req recipeMetadataRequest) recipeMetadataInspectView {
	t.Helper()
	view, err := recipeMetadataInspect(req)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(view)
	if err != nil || !json.Valid(encoded) {
		t.Fatalf("inspection is not JSON-safe: %s, %v", encoded, err)
	}
	return view
}

func TestRecipeMetadataInspectActualTreePaths(t *testing.T) {
	tag := []byte{0xd8, 42, 0x43, 0x00, 0xfe, 0xff}
	inner := inspectTestContainer(5, inspectTestText("a/b~"), tag)
	compoundKey := inspectTestContainer(4, []byte{1}, inspectTestText("structured"))
	raw := inspectTestContainer(5,
		inspectTestText("named"), inspectTestContainer(4, []byte{7}, inner),
		compoundKey, inspectTestText("compound value"),
		[]byte{1}, []byte{0xf6},
	)
	root := inspectTestRead(t, inspectTestRequest(raw))
	if root.Node.Type != "map" || root.Node.ChildCount != 3 || root.DocumentStatus != "absent" || root.HasRecipe || root.MetadataSHA256 != recipeStoreHash(raw) || len(root.Path) != 0 {
		t.Fatalf("wrong root: %+v", root)
	}
	if root.Node.RawHex != hex.EncodeToString(raw) || root.Node.RawBytes != len(raw) || root.Node.RawTruncated {
		t.Fatal("inspection changed exact non-minimal CBOR bytes")
	}
	if string(root.Children[0].Segment) != `"named"` || string(root.Children[1].Segment) != `{"entry":1,"part":"value"}` || string(root.Children[1].KeySegment) != `{"entry":1,"part":"key"}` {
		t.Fatalf("wrong map selectors: %+v", root.Children)
	}
	tagView := inspectTestRead(t, inspectTestRequest(raw, `"named"`, `1`, `"a/b~"`))
	if tagView.Node.Type != "tag" || tagView.Node.Tag != "42" || tagView.Node.RawHex != hex.EncodeToString(tag) || string(tagView.Children[0].Segment) != `{"tag":true}` {
		t.Fatalf("tag was flattened: %+v", tagView)
	}
	bytesView := inspectTestRead(t, inspectTestRequest(raw, `"named"`, `1`, `"a/b~"`, `{"tag":true}`))
	if bytesView.Node.Type != "bytes" || bytesView.Node.RawHex != "4300feff" || bytesView.Node.ChildCount != 0 || bytesView.Children == nil {
		t.Fatalf("wrong tagged byte value: %+v", bytesView)
	}
	key := inspectTestRead(t, inspectTestRequest(raw, `{"entry":1,"part":"key"}`, `1`))
	if key.Node.Type != "text" || key.Node.Display != `"structured"` {
		t.Fatalf("compound map key cannot be inspected: %+v", key)
	}
	value := inspectTestRead(t, inspectTestRequest(raw, `{"entry":2,"part":"value"}`))
	if value.Node.Type != "null" {
		t.Fatalf("integer map key value: %+v", value)
	}
}

func TestRecipeMetadataInspectDuplicateKeysRequireOrdinals(t *testing.T) {
	raw := inspectTestContainer(5,
		inspectTestText("same"), []byte{1},
		[]byte{0x64, 's', 'a', 'm', 'e'}, []byte{2},
		inspectTestContainer(4, []byte{1}), []byte{3},
		inspectTestText("unique"), []byte{4},
	)
	root := inspectTestRead(t, inspectTestRequest(raw))
	for _, i := range []int{0, 1, 2} {
		if string(root.Children[i].Segment) != fmt.Sprintf(`{"entry":%d,"part":"value"}`, i) {
			t.Fatalf("ambiguous key received named path: %+v", root.Children[i])
		}
		child := inspectTestRead(t, inspectTestRequest(raw, string(root.Children[i].Segment)))
		if child.Node.Display != fmt.Sprint(i+1) {
			t.Fatalf("ordinal selected wrong value: %+v", child.Node)
		}
	}
	if _, err := recipeMetadataInspect(inspectTestRequest(raw, `"same"`)); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("duplicate text key accepted: %v", err)
	}
	unique := inspectTestRead(t, inspectTestRequest(raw, `"unique"`))
	if unique.Node.Display != "4" {
		t.Fatal("unrelated compound key prevented unique name lookup")
	}
}

func TestRecipeMetadataInspectDocumentStatusIsIndependent(t *testing.T) {
	encoded := metadataTestTransform(t, recipeMetadataRequest{Action: "encode", RecipeJSON: metadataDocumentFixture})
	raw, err := hex.DecodeString(encoded.MetadataHex)
	if err != nil {
		t.Fatal(err)
	}
	view := inspectTestRead(t, inspectTestRequest(raw, `"gateway"`, `"recipe"`, `"name"`))
	if view.DocumentStatus != "valid" || view.Version != 1 || !view.HasRecipe || view.Node.Type != "text" || view.Node.Display != `"Metadata test"` {
		t.Fatalf("direct recipe not inspectable: %+v", view)
	}
	unknown := metadataTestEnvelope(inspectTestContainer(5, inspectTestText("version"), []byte{2}, inspectTestText("future"), []byte{9}))
	invalid := inspectTestRead(t, inspectTestRequest(unknown, `"gateway"`, `"recipe"`, `"future"`))
	if invalid.DocumentStatus != "invalid" || invalid.DocumentError == "" || invalid.HasRecipe || invalid.Node.Display != "9" {
		t.Fatalf("invalid document blocked raw inspection: %+v", invalid)
	}
}

func TestRecipeMetadataInspectExactIntegersAndFloatBits(t *testing.T) {
	for _, tc := range []struct {
		name, raw, kind, display, bits string
		width                          uint8
	}{
		{"uint64", "1bffffffffffffffff", "unsigned", "18446744073709551615", "", 0},
		{"negative uint64", "3bffffffffffffffff", "negative", "-18446744073709551616", "", 0},
		{"bignum", "c249010000000000000000", "tag", "tag 2: 18446744073709551616", "", 0},
		{"negative bignum", "c349010000000000000000", "tag", "tag 3: -18446744073709551617", "", 0},
		{"half nan", "f97e01", "float", "NaN", "0x7e01", 16},
		{"half negative zero", "f98000", "float", "-0", "0x8000", 16},
		{"float positive infinity", "fa7f800000", "float", "+Inf", "0x7f800000", 32},
		{"double negative infinity", "fbfff0000000000000", "float", "-Inf", "0xfff0000000000000", 64},
		{"double nan payload", "fb7ff8000000000001", "float", "NaN", "0x7ff8000000000001", 64},
		{"undefined", "f7", "undefined", "undefined", "", 0},
		{"simple", "f820", "simple", "simple 32", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value, err := hex.DecodeString(tc.raw)
			if err != nil {
				t.Fatal(err)
			}
			view := inspectTestRead(t, inspectTestRequest(inspectTestContainer(5, inspectTestText("v"), value), `"v"`))
			if view.Node.Type != tc.kind || view.Node.Display != tc.display || view.Node.RawHex != tc.raw || view.Node.FloatWidth != tc.width || view.Node.FloatBits != tc.bits {
				t.Fatalf("numeric type, precision or payload changed: %+v", view.Node)
			}
		})
	}
}

func TestRecipeMetadataInspectPagingAndContainerIdentity(t *testing.T) {
	var values [][]byte
	for i := 0; i < 55; i++ {
		values = append(values, []byte{0x18, byte(i)})
	}
	raw := inspectTestContainer(5, inspectTestText("items"), inspectTestContainer(4, values...))
	req := inspectTestRequest(raw, `"items"`)
	first := inspectTestRead(t, req)
	if first.TotalChildren != 55 || len(first.Children) != 25 || first.NextOffset == nil || *first.NextOffset != 25 || first.Offset != 0 {
		t.Fatalf("default page: %+v", first)
	}
	req.Offset, req.Limit, req.ExpectedMetadataSHA256 = *first.NextOffset, 50, first.MetadataSHA256
	last := inspectTestRead(t, req)
	if len(last.Children) != 30 || last.NextOffset != nil || last.Offset != 25 || string(last.Children[0].Segment) != "25" || string(last.Children[29].Segment) != "54" {
		t.Fatalf("last page: %+v", last)
	}
	req.Offset = 55
	end := inspectTestRead(t, req)
	if len(end.Children) != 0 || end.Children == nil || end.NextOffset != nil {
		t.Fatalf("end page must be an empty array: %+v", end)
	}
	req.ExpectedMetadataSHA256 = strings.Repeat("0", 64)
	if _, err := recipeMetadataInspect(req); err == nil || !strings.Contains(err.Error(), "metadata changed") {
		t.Fatalf("stale ordinal/page identity was accepted: %v", err)
	}
	for _, pair := range [][2]int{{-1, 1}, {56, 1}, {0, -1}, {0, 51}} {
		req = inspectTestRequest(raw, `"items"`)
		req.Offset, req.Limit = pair[0], pair[1]
		if _, err := recipeMetadataInspect(req); err == nil {
			t.Fatalf("bad page accepted: offset=%d limit=%d", pair[0], pair[1])
		}
	}
}

func TestRecipeMetadataInspectBoundedRawDisplayAndPaths(t *testing.T) {
	longKey := strings.Repeat("🪐", 4000)
	longValue := strings.Repeat("雪\n", 5000)
	raw := inspectTestContainer(5, inspectTestText(longKey), inspectTestText(longValue))
	view := inspectTestRead(t, inspectTestRequest(raw))
	if !view.Node.RawTruncated || len(view.Node.RawHex) != 2*4096 || view.Node.RawHex != hex.EncodeToString(raw[:4096]) || view.Node.RawBytes != len(raw) {
		t.Fatalf("raw preview bound: %+v", view.Node)
	}
	if len(view.Children) != 1 || string(view.Children[0].Segment) != `{"entry":0,"part":"value"}` || utf8.RuneCountInString(view.Children[0].Label) > 512 || utf8.RuneCountInString(view.Children[0].Display) > 512 {
		t.Fatal("large key or display bypassed bounds")
	}
	keyJSON, _ := json.Marshal(longKey)
	selected := inspectTestRead(t, inspectTestRequest(raw, string(keyJSON)))
	if string(selected.Path[0]) != `{"entry":0,"part":"value"}` || selected.Node.Type != "text" || utf8.RuneCountInString(selected.Node.Display) > 512 || !selected.Node.RawTruncated {
		t.Fatal("named path did not canonicalize to a bounded ordinal")
	}
	response, err := json.Marshal(selected)
	if err != nil || len(response) > 16000 {
		t.Fatalf("selected-node response leaked huge text: %d bytes, %v", len(response), err)
	}
	// An indefinite byte string keeps its complete source encoding, while its
	// semantic node remains a byte string rather than fabricated chunk children.
	chunks := []byte{0x5f, 0x42, 0x01, 0x02, 0x41, 0x03, 0xff}
	chunkView := inspectTestRead(t, inspectTestRequest(inspectTestContainer(5, inspectTestText("chunks"), chunks), `"chunks"`))
	if !chunkView.Node.Indefinite || chunkView.Node.Type != "bytes" || chunkView.Node.RawHex != hex.EncodeToString(chunks) || chunkView.Node.ChildCount != 0 {
		t.Fatalf("indefinite source encoding lost: %+v", chunkView.Node)
	}
}

func TestRecipeMetadataInspectRejectsAmbiguousOrWrongPathSyntax(t *testing.T) {
	raw := inspectTestContainer(5, inspectTestText("items"), inspectTestContainer(4, []byte{1}))
	for _, segment := range []string{
		`null`, `true`, `[]`, `-1`, `-0`, `0.0`, `0e0`, `18446744073709551616`, `1`,
		`{"tag":false}`, `{"tag":true,"extra":1}`, `{"tag":true,"tag":true}`,
		`{"entry":0}`, `{"part":"value"}`, `{"entry":0,"part":"both"}`, `{"entry":0,"part":"value","x":1}`,
		`{"entry":0,"entry":0,"part":"value"}`, `{"entry":0.0,"part":"value"}`, `{"entry":-0,"part":"value"}`,
	} {
		t.Run(segment, func(t *testing.T) {
			if _, err := recipeMetadataInspect(inspectTestRequest(raw, `"items"`, segment)); err == nil {
				t.Fatalf("invalid array selector accepted: %s", segment)
			}
		})
	}
	for _, path := range [][]string{
		{`"missing"`}, {`0`}, {`{"entry":1,"part":"key"}`}, {`{"entry":0,"part":"KEY"}`},
		{`{"entry":0,"part":"value","entry":0}`}, {`{"entry":0.0,"part":"value"}`},
		{`"items"`, `0`, `"anything"`}, {`"items"`, `"0"`}, {`{"tag":true}`},
	} {
		if _, err := recipeMetadataInspect(inspectTestRequest(raw, path...)); err == nil {
			t.Fatalf("invalid traversal accepted: %v", path)
		}
	}
}

func TestRecipeMetadataInspectFullParserDepthAndRequestBounds(t *testing.T) {
	value := []byte{9}
	path := []string{`"nested"`}
	for i := 1; i < recipeCBORMaxDepth; i++ {
		value = append([]byte{0x81}, value...)
		path = append(path, `0`)
	}
	raw := inspectTestContainer(5, inspectTestText("nested"), value)
	view := inspectTestRead(t, inspectTestRequest(raw, path...))
	if view.Node.Display != "9" || len(view.Path) != recipeCBORMaxDepth {
		t.Fatal("deep valid CBOR node cannot be inspected")
	}
	path = append(path, `0`)
	if _, err := recipeMetadataInspect(inspectTestRequest(raw, path...)); err == nil || !strings.Contains(err.Error(), "segments") {
		t.Fatalf("overlong path accepted: %v", err)
	}
	for _, raw := range [][]byte{nil, {0x01}, {0x80}, {0xa0, 0x00}, {0xa1}} {
		if _, err := recipeMetadataInspect(inspectTestRequest(raw)); err == nil {
			t.Fatalf("invalid metadata container accepted: %x", raw)
		}
	}
	req := inspectTestRequest([]byte{0xa0})
	for _, badHex := range []string{"a", "zz", strings.Repeat("00", recipeCBORMaxBytes+1)} {
		req.MetadataHex = badHex
		if _, err := recipeMetadataInspect(req); err == nil {
			t.Fatal("invalid or oversized hex accepted")
		}
	}
	for _, set := range []func(*recipeMetadataRequest){
		func(r *recipeMetadataRequest) { r.Action = "encode" },
		func(r *recipeMetadataRequest) { r.RecipeJSON = `{}` },
		func(r *recipeMetadataRequest) { r.PreviousRecipeSHA256 = strings.Repeat("0", 64) },
	} {
		req := inspectTestRequest([]byte{0xa0})
		set(&req)
		if _, err := recipeMetadataInspect(req); err == nil {
			t.Fatal("inspection silently ignored replacement intent")
		}
	}
	before := append([]byte(nil), raw...)
	_ = inspectTestRead(t, inspectTestRequest(raw))
	if !bytes.Equal(raw, before) {
		t.Fatal("inspection mutated source bytes")
	}
}
