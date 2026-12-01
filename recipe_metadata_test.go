package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Independent fixture encoders deliberately use non-minimal string/map heads.
// The transport must read these without normalizing unrelated encoded values.
func metadataTestText(s string) []byte {
	raw := make([]byte, 5, 5+len(s))
	raw[0] = 0x7a
	binary.BigEndian.PutUint32(raw[1:], uint32(len(s)))
	return append(raw, []byte(s)...)
}

func metadataTestPair(key string, value []byte) []byte {
	return append(metadataTestText(key), value...)
}

func metadataTestMap(pairs ...[]byte) []byte {
	raw := []byte{0xb8, byte(len(pairs))}
	for _, pair := range pairs {
		raw = append(raw, pair...)
	}
	return raw
}

func metadataTestEnvelope(recipe []byte) []byte {
	return metadataTestMap(metadataTestPair("gateway", metadataTestMap(metadataTestPair("recipe", recipe))))
}

func metadataTestTransform(t *testing.T, req recipeMetadataRequest) recipeMetadataView {
	t.Helper()
	v, err := recipeMetadataTransform(req)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func metadataTestDecode(t *testing.T, raw []byte) recipeCBORValue {
	t.Helper()
	v, err := recipeCBORDecode(raw)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func metadataTestMember(t *testing.T, v recipeCBORValue, key string) recipeCBORValue {
	t.Helper()
	for _, pair := range v.Map {
		if pair.Key.Kind == recipeCBORText && pair.Key.Text == key {
			return pair.Value
		}
	}
	t.Fatalf("missing fixture member %q", key)
	return recipeCBORValue{}
}

const metadataDocumentFixture = `{"gateway":{"recipe":{"version":1,"id":"metadata-test","name":"Metadata test","source":"bitcoin.transaction","origin":0,"history":"sparse","dependencies":[],"tables":[{"name":"items","key":"ref"}],"steps":[{"op":"write","table":"items","row":{"ref":{"field":["ref"]},"value":{"literal":{"z":-0,"a":[1.00,1e0,9007199254740993,18446744073709551616]}}}}]}},"platform":{"id":"external","block":792435}}`

func TestRecipeMetadataDirectDocumentTree(t *testing.T) {
	encoded := metadataTestTransform(t, recipeMetadataRequest{Action: "encode", RecipeJSON: metadataDocumentFixture})
	raw, _ := hex.DecodeString(encoded.MetadataHex)
	root := metadataTestDecode(t, raw)
	recipe := metadataTestMember(t, metadataTestMember(t, root, "gateway"), "recipe")
	if metadataTestMember(t, recipe, "name").Text != "Metadata test" || metadataTestMember(t, recipe, "version").Uint != 1 {
		t.Fatal("recipe fields are not direct typed values")
	}
	for _, old := range []string{"definition", "json", "codec", "json_sha256", "definition_sha256", "format"} {
		if _, present, _ := recipeMetadataMember(recipe, old); present {
			t.Fatal("obsolete field", old)
		}
	}
	decoded := metadataTestTransform(t, recipeMetadataRequest{Action: "decode", MetadataHex: encoded.MetadataHex})
	if decoded.Version != 1 || !decoded.HasRecipe || decoded.RecipeJSON != encoded.RecipeJSON || decoded.JSONSHA256 != recipeStoreHash([]byte(decoded.RecipeJSON)) {
		t.Fatal("document decode differs")
	}
	if _, err := parseRecipe([]byte(decoded.RecipeJSON)); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"9007199254740993", "18446744073709551616", "1e0"} {
		if !strings.Contains(decoded.RecipeJSON, token) {
			t.Fatal("numeric value/category lost", token)
		}
	}
	again := metadataTestTransform(t, recipeMetadataRequest{Action: "encode", RecipeJSON: decoded.RecipeJSON, MetadataHex: decoded.MetadataHex})
	if again.MetadataHex != encoded.MetadataHex {
		t.Fatal("unchanged metadata was rewritten")
	}
}

func TestRecipeMetadataOpaqueNamespacesRemainByteExact(t *testing.T) {
	document := metadataTestTransform(t, recipeMetadataRequest{Action: "encode", RecipeJSON: metadataDocumentFixture})
	raw, _ := hex.DecodeString(document.MetadataHex)
	root := metadataTestDecode(t, raw)
	gateway := metadataTestMember(t, root, "gateway")
	opaque := metadataTestPair("opaque", []byte{0xd8, 42, 0x42, 0, 255})
	duplicate := append(metadataTestPair("dupe", []byte{0xf9, 0x7e, 1}), metadataTestPair("dupe", []byte{0xf7})...)
	extended := append([]byte{0xbf}, metadataTestPair("gateway", gateway.Raw)...)
	extended = append(extended, opaque...)
	extended = append(extended, duplicate...)
	extended = append(extended, 0xff)
	decoded := metadataTestTransform(t, recipeMetadataRequest{Action: "decode", MetadataHex: hex.EncodeToString(extended)})
	if len(decoded.OpaquePaths) != 2 || strings.Contains(decoded.RecipeJSON, "opaque") {
		t.Fatal("opaque fields not disclosed", decoded.OpaquePaths)
	}
	changed := strings.Replace(decoded.RecipeJSON, "Metadata test", "Changed", 1)
	out := metadataTestTransform(t, recipeMetadataRequest{Action: "encode", RecipeJSON: changed, MetadataHex: decoded.MetadataHex, PreviousRecipeSHA256: decoded.JSONSHA256})
	result, _ := hex.DecodeString(out.MetadataHex)
	if !bytes.Contains(result, opaque) || !bytes.Contains(result, duplicate) || result[0] != 0xbf {
		t.Fatal("opaque bytes changed")
	}
	for _, previous := range []string{"", strings.Repeat("f", 64)} {
		if _, err := recipeMetadataTransform(recipeMetadataRequest{Action: "encode", RecipeJSON: changed, MetadataHex: decoded.MetadataHex, PreviousRecipeSHA256: previous}); err == nil {
			t.Fatal("replacement allowed without correct identity")
		}
	}
	collision := strings.Replace(decoded.RecipeJSON, `{"gateway":`, `{"opaque":true,"gateway":`, 1)
	if _, err := recipeMetadataTransform(recipeMetadataRequest{Action: "encode", RecipeJSON: collision, MetadataHex: decoded.MetadataHex, PreviousRecipeSHA256: decoded.JSONSHA256}); err == nil {
		t.Fatal("JSON overwrote an opaque namespace")
	}
	template := metadataTestMap(opaque)
	view := metadataTestTransform(t, recipeMetadataRequest{Action: "decode", MetadataHex: hex.EncodeToString(template)})
	if view.HasRecipe || view.RecipeJSON != "" || len(view.OpaquePaths) != 1 || view.OpaquePaths[0] != "/opaque" {
		t.Fatal("recipe-free opaque template was not disclosed", view)
	}
}

func TestRecipeMetadataActualEncodingPrimitiveTraversal(t *testing.T) {
	encoded := metadataTestTransform(t, recipeMetadataRequest{Action: "encode", RecipeJSON: metadataDocumentFixture})
	raw, _ := hex.DecodeString(encoded.MetadataHex)
	machine := recipeOrderedMachine{ctx: context.Background()}
	decode := func(data []byte) recipeOrderedValue {
		t.Helper()
		value, known, err := machine.protocolCall("cbor_item", []recipeOrderedValue{rovBytes(data), rovBool(false)})
		if !known || err != nil || value.Object["state"].Text != "value" {
			t.Fatalf("actual primitive decode: %v %v", known, err)
		}
		return value
	}
	lookup := func(data []byte, key string) []byte {
		t.Helper()
		value := decode(data)
		for _, pair := range value.Object["pairs"].List {
			if decode(pair.Object["key"].Bytes).Object["text"].Text == key {
				return pair.Object["value"].Bytes
			}
		}
		t.Fatalf("actual primitive missing %q", key)
		return nil
	}
	recipe := lookup(lookup(raw, "gateway"), "recipe")
	if decode(lookup(recipe, "name")).Object["text"].Text != "Metadata test" || decode(lookup(recipe, "version")).Object["uint"].Uint != 1 {
		t.Fatal("engine primitive did not expose direct recipe fields")
	}
}

func TestRecipeMetadataHTTPBoundary(t *testing.T) {
	application := &app{}
	body, _ := json.Marshal(recipeMetadataRequest{Action: "encode", RecipeJSON: metadataDocumentFixture})
	for _, tc := range []struct {
		name, method, path, contentType, remote, origin, body string
		status                                                int
	}{
		{"valid", "POST", "/api/v1/index/recipes/metadata", "application/json", "127.0.0.1:5", "", string(body), 200},
		{"remote", "POST", "/api/v1/index/recipes/metadata", "application/json", "192.0.2.1:5", "", string(body), 403},
		{"cross origin", "POST", "/api/v1/index/recipes/metadata", "application/json", "127.0.0.1:5", "https://example.com", string(body), 403},
		{"wrong method", "GET", "/api/v1/index/recipes/metadata", "application/json", "127.0.0.1:5", "", string(body), 405},
		{"wrong type", "POST", "/api/v1/index/recipes/metadata", "text/plain", "127.0.0.1:5", "", string(body), 400},
		{"query", "POST", "/api/v1/index/recipes/metadata?x=1", "application/json", "127.0.0.1:5", "", string(body), 400},
		{"duplicate", "POST", "/api/v1/index/recipes/metadata", "application/json", "127.0.0.1:5", "", `{"action":"decode","action":"inspect","metadata_hex":"a0"}`, 400},
		{"case alias", "POST", "/api/v1/index/recipes/metadata", "application/json", "127.0.0.1:5", "", `{"Action":"decode","metadata_hex":"a0"}`, 400},
		{"old selector", "POST", "/api/v1/index/recipes/metadata", "application/json", "127.0.0.1:5", "", `{"action":"decode","metadata_hex":"a0","transport_version":1}`, 400},
		{"null", "POST", "/api/v1/index/recipes/metadata", "application/json", "127.0.0.1:5", "", `{"action":null}`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "http://127.0.0.1:9090"+tc.path, strings.NewReader(tc.body))
			req.RemoteAddr = tc.remote
			req.Header.Set("Content-Type", tc.contentType)
			req.Header.Set("Origin", tc.origin)
			out := httptest.NewRecorder()
			application.handleRecipeMetadata(out, req)
			if out.Code != tc.status {
				t.Fatalf("HTTP %d: %s", out.Code, out.Body.String())
			}
		})
	}
	// Exercise the registered management route as well as its pure handler.
	out := indexInterfaceCall(indexInterfaceHandler(application), http.MethodPost, "/api/v1/index/recipes/metadata", string(body))
	if out.Code != 200 {
		t.Fatalf("registered route HTTP %d: %s", out.Code, out.Body.String())
	}
}

func TestRecipeMetadataVisibleNamespacesCanBeEditedAndRemoved(t *testing.T) {
	before := metadataTestTransform(t, recipeMetadataRequest{Action: "encode", RecipeJSON: metadataDocumentFixture})
	var document map[string]json.RawMessage
	if err := json.Unmarshal([]byte(before.RecipeJSON), &document); err != nil {
		t.Fatal(err)
	}
	delete(document, "platform")
	changed, _ := json.Marshal(document)
	out := metadataTestTransform(t, recipeMetadataRequest{Action: "encode", RecipeJSON: string(changed), MetadataHex: before.MetadataHex, PreviousRecipeSHA256: before.JSONSHA256})
	if strings.Contains(out.RecipeJSON, "platform") {
		t.Fatal("deleted namespace reappeared")
	}
	template := metadataTestMap(metadataTestPair("platform", metadataTestMap(metadataTestPair("id", metadataTestText("keep")))))
	out = metadataTestTransform(t, recipeMetadataRequest{Action: "encode", RecipeJSON: string(changed), MetadataHex: hex.EncodeToString(template)})
	if !strings.Contains(out.RecipeJSON, "keep") {
		t.Fatal("recipe-free template lost namespace")
	}
}

func TestRecipeMetadataRejectsEarlierPreviewDocuments(t *testing.T) {
	for _, raw := range []string{`{"format":"gateway-recipe","version":1}`, `{"gateway":{"recipe":{"version":1,"json":"old"}}}`, `{"gateway":{"recipe":{"version":2,"definition":{}}}}`, `{"gateway":{"recipe":{"version":1,"format":"gateway-recipe"}}}`} {
		if _, err := recipeMetadataTransform(recipeMetadataRequest{Action: "encode", RecipeJSON: raw}); err == nil {
			t.Fatal("obsolete document accepted", raw)
		}
	}
	duplicate := metadataTestMap(metadataTestPair("gateway", []byte{0xa0}), metadataTestPair("gateway", []byte{0xa0}))
	for _, raw := range [][]byte{duplicate, {0x80}, {0xa1, 0x61, 'x'}, {0xa0, 0}} {
		if _, err := recipeMetadataTransform(recipeMetadataRequest{Action: "decode", MetadataHex: hex.EncodeToString(raw)}); err == nil {
			t.Fatal("invalid metadata accepted")
		}
	}
}

func TestRecipeMetadataNumberVectors(t *testing.T) {
	for _, tc := range []struct{ token, want string }{{"-0", "00"}, {"1.00", "c4820001"}, {"1e0", "c4820001"}, {"1E+2", "c4820201"}, {"9007199254740993", "1b0020000000000001"}, {"18446744073709551616", "c249010000000000000000"}, {"-18446744073709551617", "c349010000000000000000"}, {"1e18446744073709551615", "c4821bffffffffffffffff01"}, {"-0e9999999999999999999999999999", "c4820000"}} {
		raw, err := recipeMetadataNumber(tc.token)
		if err != nil || hex.EncodeToString(raw) != tc.want {
			t.Fatalf("%s: %x %v", tc.token, raw, err)
		}
		text, err := recipeMetadataJSONValue(metadataTestDecode(t, raw))
		if err != nil {
			t.Fatal(err)
		}
		next, err := recipeMetadataNumber(string(text))
		if err != nil || !bytes.Equal(raw, next) {
			t.Fatalf("numeric roundtrip %s -> %s", tc.token, text)
		}
	}
	for _, token := range []string{"1e18446744073709551616", strings.Repeat("9", 4097)} {
		if _, err := recipeMetadataNumber(token); err == nil {
			t.Fatal("number bound bypassed")
		}
	}
}

func TestRecipeMetadataProjectionByteBudget(t *testing.T) {
	const depth = 100
	for _, extra := range []int{0, 1} {
		value := recipeCBORValue{Kind: recipeCBORText, Text: strings.Repeat("x", recipeMaxDefinitionBytes-2-2*depth+extra)}
		for i := 0; i < depth; i++ {
			value = recipeCBORValue{Kind: recipeCBORArray, Array: []recipeCBORValue{value}}
		}
		raw, err := recipeMetadataJSONValue(value)
		if extra == 0 && (err != nil || len(raw) != recipeMaxDefinitionBytes) {
			t.Fatalf("exact projection boundary: %d %v", len(raw), err)
		}
		if extra == 1 && (err == nil || raw != nil) {
			t.Fatal("oversized deeply nested projection was returned")
		}
	}
}

func TestRecipeMetadataCurrentPublicDocuments(t *testing.T) {
	count := 0
	err := filepath.WalkDir("recipes", func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == "candidates" {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".json" || entry.Name() == "program-cases.json" {
			return nil
		}
		t.Run(filepath.ToSlash(path), func(t *testing.T) {
			raw, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			d, e := parseRecipe(raw)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = compileRecipe(d); e != nil {
				t.Fatal(e)
			}
			encoded := metadataTestTransform(t, recipeMetadataRequest{Action: "encode", RecipeJSON: string(raw)})
			decoded := metadataTestTransform(t, recipeMetadataRequest{Action: "decode", MetadataHex: encoded.MetadataHex})
			after, e := parseRecipe([]byte(decoded.RecipeJSON))
			if e != nil {
				t.Fatal(e)
			}
			if _, e = compileRecipe(after); e != nil {
				t.Fatal(e)
			}
			if after.ID != d.ID || after.Source != d.Source {
				t.Fatal("document identity fields changed")
			}
		})
		count++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != 57 {
		t.Fatalf("public document count %d", count)
	}
}
