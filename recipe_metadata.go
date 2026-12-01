package main

// Recipe JSON and CBOR metadata share one namespaced document tree.
import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"reflect"
)

const recipeMetadataMaxRequest = 2*recipeCBORMaxBytes + 6*recipeMaxDefinitionBytes + 1024

type recipeMetadataRequest struct {
	Action                 string            `json:"action"`
	RecipeJSON             string            `json:"recipe_json,omitempty"`
	MetadataHex            string            `json:"metadata_hex,omitempty"`
	PreviousRecipeSHA256   string            `json:"previous_recipe_sha256,omitempty"`
	Path                   []json.RawMessage `json:"path,omitempty"`
	Offset                 int               `json:"offset,omitempty"`
	Limit                  int               `json:"limit,omitempty"`
	ExpectedMetadataSHA256 string            `json:"metadata_sha256,omitempty"`
}

type recipeMetadataView struct {
	Version        int      `json:"version"`
	HasRecipe      bool     `json:"has_recipe"`
	RecipeJSON     string   `json:"recipe_json,omitempty"`
	JSONSHA256     string   `json:"json_sha256,omitempty"`
	MetadataHex    string   `json:"metadata_hex"`
	MetadataSHA256 string   `json:"metadata_sha256"`
	OpaquePaths    []string `json:"opaque_paths,omitempty"`
}

func recipeMetadataCheckDocument(raw []byte) error {
	_, err := recipeReadDocument(raw)
	return err
}

// Recognized names are exact CBOR text keys. Ignore all other keys and values,
// including non-text keys, without assigning them Gateway semantics.
func recipeMetadataMember(v recipeCBORValue, name string) (recipeCBORValue, bool, error) {
	if v.Kind != recipeCBORMap {
		return recipeCBORValue{}, false, fmt.Errorf("metadata %s container must be a CBOR map", name)
	}
	var result recipeCBORValue
	found := false
	for _, pair := range v.Map {
		if pair.Key.Kind == recipeCBORText && pair.Key.Text == name {
			if found {
				return recipeCBORValue{}, false, fmt.Errorf("duplicate metadata key %q", name)
			}
			result, found = pair.Value, true
		}
	}
	return result, found, nil
}

func recipeMetadataHead(major byte, n uint64) []byte {
	if n < 24 {
		return []byte{major<<5 | byte(n)}
	}
	width, ai := 1, byte(24)
	switch {
	case n > 0xffffffff:
		width, ai = 8, 27
	case n > 0xffff:
		width, ai = 4, 26
	case n > 0xff:
		width, ai = 2, 25
	}
	result := make([]byte, width+1)
	result[0] = major<<5 | ai
	for i := width; i > 0; i-- {
		result[i] = byte(n)
		n >>= 8
	}
	return result
}

func recipeMetadataText(value string) []byte {
	return append(recipeMetadataHead(3, uint64(len(value))), []byte(value)...)
}

func recipeMetadataTransform(req recipeMetadataRequest) (recipeMetadataView, error) {
	var out recipeMetadataView
	if req.Action != "encode" && req.Action != "decode" {
		return out, fmt.Errorf("metadata action must be encode, decode, inspect or inspect_value")
	}
	if len(req.Path) != 0 || req.Offset != 0 || req.Limit != 0 {
		return out, fmt.Errorf("navigation fields require inspect")
	}
	if req.Action == "decode" && (req.MetadataHex == "" || req.RecipeJSON != "" || req.PreviousRecipeSHA256 != "") {
		return out, fmt.Errorf("decode requires metadata_hex and optional metadata_sha256")
	}
	if len(req.MetadataHex) > 2*recipeCBORMaxBytes {
		return out, fmt.Errorf("metadata exceeds CBOR byte limit")
	}
	raw := []byte{0xa0}
	var err error
	if req.MetadataHex != "" {
		raw, err = hex.DecodeString(req.MetadataHex)
		if err != nil {
			return out, fmt.Errorf("metadata_hex must be exact hexadecimal CBOR bytes")
		}
	}
	if req.ExpectedMetadataSHA256 != "" && req.ExpectedMetadataSHA256 != recipeStoreHash(raw) {
		return out, fmt.Errorf("metadata container identity does not match")
	}
	root, err := recipeCBORDecode(raw)
	if err != nil {
		return out, err
	}
	text, present, opaque, err := recipeMetadataProject(root)
	if err != nil {
		return out, err
	}
	if req.Action == "encode" {
		if err = recipeMetadataCheckDocument([]byte(req.RecipeJSON)); err != nil {
			return out, err
		}
		if req.PreviousRecipeSHA256 != "" && (!present || req.PreviousRecipeSHA256 != recipeStoreHash([]byte(text))) {
			return out, fmt.Errorf("metadata document replacement identity does not match")
		}
		encoded, e := recipeMetadataJSONCBOR([]byte(req.RecipeJSON))
		if e != nil {
			return out, e
		}
		proposed, e := recipeCBORDecode(encoded)
		if e != nil {
			return out, e
		}
		updated, e := recipeMetadataMerge(root, proposed, 0, !present)
		if e != nil {
			return out, e
		}
		if present && !bytes.Equal(updated, raw) && req.PreviousRecipeSHA256 == "" {
			return out, fmt.Errorf("metadata replacement requires previous_recipe_sha256")
		}
		root, err = recipeCBORDecode(updated)
		if err != nil {
			return out, err
		}
		text, present, opaque, err = recipeMetadataProject(root)
		if err != nil {
			return out, err
		}
		raw = updated
	}
	out = recipeMetadataView{HasRecipe: present, RecipeJSON: text, MetadataHex: hex.EncodeToString(raw), MetadataSHA256: recipeStoreHash(raw), OpaquePaths: opaque}
	if present {
		out.Version = 1
		out.JSONSHA256 = recipeStoreHash([]byte(text))
	}
	return out, nil
}

func (a *app) handleRecipeMetadata(w http.ResponseWriter, r *http.Request) {
	if !safeLocalRequest(r) {
		jsonError(w, http.StatusForbidden, fmt.Errorf("recipe metadata is restricted to the local management interface"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" || r.URL.RawQuery != "" {
		jsonError(w, 400, fmt.Errorf("one application/json metadata request without query parameters required"))
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, recipeMetadataMaxRequest))
	if err != nil {
		jsonError(w, 400, fmt.Errorf("metadata request exceeds byte limit"))
		return
	}
	var req recipeMetadataRequest
	if err = recipeValidateJSON(raw); err == nil {
		err = recipeCheckJSONShape(raw, reflect.TypeOf(req), "")
	}
	if err == nil {
		err = json.Unmarshal(raw, &req)
	}
	if err != nil {
		jsonError(w, 400, fmt.Errorf("invalid metadata request: %w", err))
		return
	}
	var result any
	if req.Action == "inspect" || req.Action == "inspect_value" {
		result, err = recipeMetadataInspect(req)
	} else {
		result, err = recipeMetadataTransform(req)
	}
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	// This endpoint has no profile or network effects. Importing a transport
	// does not validate, save, arm, run, publish or inscribe its recipe.
	writeJSON(w, result)
}
