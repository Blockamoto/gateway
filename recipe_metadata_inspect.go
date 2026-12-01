package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"unicode/utf8"
)

const (
	recipeMetadataInspectMaxPath   = recipeCBORMaxDepth
	recipeMetadataInspectDefault   = 25
	recipeMetadataInspectMaxPage   = 50
	recipeMetadataInspectRawBytes  = 4096
	recipeMetadataInspectTextRunes = 512
	recipeMetadataInspectKeyBytes  = 2048
)

type recipeMetadataInspectSummary struct {
	Type       string `json:"type"`
	Display    string `json:"display"`
	ChildCount int    `json:"child_count"`
	FloatWidth uint8  `json:"float_width,omitempty"`
	FloatBits  string `json:"float_bits,omitempty"`
	Tag        string `json:"tag,omitempty"`
	Indefinite bool   `json:"indefinite,omitempty"`
}

type recipeMetadataInspectNode struct {
	recipeMetadataInspectSummary
	RawHex       string `json:"raw_hex"`
	RawBytes     int    `json:"raw_bytes"`
	RawTruncated bool   `json:"raw_truncated"`
}

type recipeMetadataInspectChild struct {
	recipeMetadataInspectSummary
	Label      string          `json:"label"`
	Segment    json.RawMessage `json:"segment"`
	KeySegment json.RawMessage `json:"key_segment,omitempty"`
}

type recipeMetadataInspectView struct {
	Version        int                          `json:"version"`
	HasRecipe      bool                         `json:"has_recipe"`
	MetadataSHA256 string                       `json:"metadata_sha256"`
	DocumentStatus string                       `json:"document_status"`
	DocumentError  string                       `json:"document_error,omitempty"`
	Path           []json.RawMessage            `json:"path"`
	Node           recipeMetadataInspectNode    `json:"node"`
	Children       []recipeMetadataInspectChild `json:"children"`
	Offset         int                          `json:"offset"`
	TotalChildren  int                          `json:"total_children"`
	NextOffset     *int                         `json:"next_offset,omitempty"`
}

// Inspection reads the actual CBOR tree even when the recipe document is not
// usable. Entry ordinals and pages are tied to the whole container's hash.
func recipeMetadataInspect(req recipeMetadataRequest) (recipeMetadataInspectView, error) {
	var result recipeMetadataInspectView
	if req.Action != "inspect" && req.Action != "inspect_value" {
		return result, fmt.Errorf("metadata inspection requires action inspect or inspect_value")
	}
	if req.RecipeJSON != "" || req.PreviousRecipeSHA256 != "" {
		return result, fmt.Errorf("metadata inspection does not accept recipe replacement fields")
	}
	if len(req.MetadataHex) == 0 || len(req.MetadataHex) > 2*recipeCBORMaxBytes {
		return result, fmt.Errorf("metadata inspection requires CBOR hex within the %d-byte limit", recipeCBORMaxBytes)
	}
	if len(req.Path) > recipeMetadataInspectMaxPath {
		return result, fmt.Errorf("metadata inspection path exceeds %d segments", recipeMetadataInspectMaxPath)
	}
	limit := req.Limit
	if limit == 0 {
		limit = recipeMetadataInspectDefault
	}
	if limit < 1 || limit > recipeMetadataInspectMaxPage || req.Offset < 0 {
		return result, fmt.Errorf("metadata inspection requires a nonnegative offset and a limit between 1 and %d", recipeMetadataInspectMaxPage)
	}
	data, err := hex.DecodeString(req.MetadataHex)
	if err != nil {
		return result, fmt.Errorf("metadata inspection requires valid CBOR hex: %w", err)
	}
	digest := recipeStoreHash(data)
	if req.ExpectedMetadataSHA256 != "" && req.ExpectedMetadataSHA256 != digest {
		return result, fmt.Errorf("metadata changed: metadata_sha256 does not match the inspected container")
	}
	root, err := recipeCBORDecode(data)
	if err != nil {
		return result, fmt.Errorf("metadata inspection CBOR: %w", err)
	}
	if req.Action == "inspect" && root.Kind != recipeCBORMap {
		return result, fmt.Errorf("metadata inspection requires a top-level CBOR map")
	}
	result.MetadataSHA256 = digest
	result.Path = make([]json.RawMessage, 0, len(req.Path))
	node := root
	for i, segment := range req.Path {
		var canonical json.RawMessage
		node, canonical, err = recipeMetadataInspectStep(node, segment)
		if err != nil {
			return recipeMetadataInspectView{}, fmt.Errorf("metadata inspection path segment %d: %w", i, err)
		}
		result.Path = append(result.Path, canonical)
	}
	result.Node.recipeMetadataInspectSummary = recipeMetadataInspectDescribe(node)
	result.Node.RawBytes = len(node.Raw)
	raw := node.Raw
	if len(raw) > recipeMetadataInspectRawBytes {
		raw = raw[:recipeMetadataInspectRawBytes]
		result.Node.RawTruncated = true
	}
	result.Node.RawHex = hex.EncodeToString(raw)
	result.TotalChildren = result.Node.ChildCount
	if req.Offset > result.TotalChildren {
		return recipeMetadataInspectView{}, fmt.Errorf("metadata inspection offset exceeds the selected node's child count")
	}
	result.Offset = req.Offset
	end := req.Offset + limit
	if end > result.TotalChildren {
		end = result.TotalChildren
	}
	result.Children = make([]recipeMetadataInspectChild, 0, end-req.Offset)
	var keyCounts map[string]int
	if node.Kind == recipeCBORMap {
		keyCounts = make(map[string]int)
		for _, pair := range node.Map {
			if recipeMetadataInspectNamedKey(pair.Key) {
				keyCounts[pair.Key.Text]++
			}
		}
	}
	for i := req.Offset; i < end; i++ {
		var child recipeCBORValue
		var item recipeMetadataInspectChild
		switch node.Kind {
		case recipeCBORMap:
			pair := node.Map[i]
			child = pair.Value
			item.Label = recipeMetadataInspectDescribe(pair.Key).Display
			item.KeySegment = recipeMetadataInspectEntry(i, "key")
			item.Segment = recipeMetadataInspectEntry(i, "value")
			if recipeMetadataInspectNamedKey(pair.Key) && keyCounts[pair.Key.Text] == 1 {
				item.Segment = recipeMetadataInspectJSON(pair.Key.Text)
			}
		case recipeCBORArray:
			child = node.Array[i]
			item.Label = "[" + strconv.Itoa(i) + "]"
			item.Segment = recipeMetadataInspectJSON(i)
		case recipeCBORTag:
			child = *node.Tag
			item.Label = "tag value"
			item.Segment = json.RawMessage(`{"tag":true}`)
		}
		item.recipeMetadataInspectSummary = recipeMetadataInspectDescribe(child)
		result.Children = append(result.Children, item)
	}
	if end < result.TotalChildren {
		result.NextOffset = &end
	}
	// Output inspection treats all CBOR items as data. It does not project or
	// assign meaning to a gateway.recipe namespace, even when one is present.
	if req.Action == "inspect_value" {
		result.DocumentStatus = "not_applicable"
		return result, nil
	}
	_, result.Version, result.HasRecipe, err = recipeMetadataRead(root)
	switch {
	case err != nil:
		result.DocumentStatus = "invalid"
		result.DocumentError = recipeMetadataInspectClip(err.Error(), recipeMetadataInspectTextRunes)
	case !result.HasRecipe:
		result.DocumentStatus = "absent"
	default:
		result.DocumentStatus = "valid"
	}
	return result, nil
}

func recipeMetadataInspectJSON(value any) json.RawMessage {
	raw, _ := json.Marshal(value) // Callers supply only JSON-safe scalar/path values.
	return raw
}

func recipeMetadataInspectEntry(entry int, part string) json.RawMessage {
	return recipeMetadataInspectJSON(struct {
		Entry int    `json:"entry"`
		Part  string `json:"part"`
	}{entry, part})
}

func recipeMetadataInspectNamedKey(key recipeCBORValue) bool {
	return key.Kind == recipeCBORText && len(key.Text) <= recipeMetadataInspectKeyBytes && utf8.RuneCountInString(key.Text) <= recipeMetadataInspectTextRunes
}

// Named traversal never compares unrelated CBOR key types. Duplicate names
// are ambiguous even when their values or exact encodings happen to match.
func recipeMetadataInspectStep(node recipeCBORValue, raw json.RawMessage) (recipeCBORValue, json.RawMessage, error) {
	var empty recipeCBORValue
	if len(raw) > recipeCBORMaxBytes {
		return empty, nil, fmt.Errorf("path segment exceeds the metadata size limit")
	}
	if err := recipeValidateJSON(raw); err != nil {
		return empty, nil, fmt.Errorf("invalid JSON path segment")
	}
	raw = bytes.TrimSpace(raw)
	switch raw[0] {
	case '"':
		var name string
		if json.Unmarshal(raw, &name) != nil || node.Kind != recipeCBORMap {
			return empty, nil, fmt.Errorf("text path segment requires a CBOR map")
		}
		entry := -1
		for i, pair := range node.Map {
			if pair.Key.Kind == recipeCBORText && pair.Key.Text == name {
				if entry >= 0 {
					return empty, nil, fmt.Errorf("ambiguous duplicate text key; use an entry selector")
				}
				entry = i
			}
		}
		if entry < 0 {
			return empty, nil, fmt.Errorf("text map key was not found")
		}
		canonical := recipeMetadataInspectJSON(name)
		if !recipeMetadataInspectNamedKey(node.Map[entry].Key) {
			canonical = recipeMetadataInspectEntry(entry, "value")
		}
		return node.Map[entry].Value, canonical, nil
	case '{':
		var selector map[string]json.RawMessage
		if json.Unmarshal(raw, &selector) != nil {
			return empty, nil, fmt.Errorf("invalid path selector")
		}
		if tag, ok := selector["tag"]; ok {
			if len(selector) != 1 || !bytes.Equal(bytes.TrimSpace(tag), []byte("true")) || node.Kind != recipeCBORTag || node.Tag == nil {
				return empty, nil, fmt.Errorf("tag selector must be {\"tag\":true} and select a CBOR tag")
			}
			return *node.Tag, json.RawMessage(`{"tag":true}`), nil
		}
		indexRaw, hasEntry := selector["entry"]
		partRaw, hasPart := selector["part"]
		var part string
		if len(selector) != 2 || !hasEntry || !hasPart || json.Unmarshal(partRaw, &part) != nil || (part != "key" && part != "value") || node.Kind != recipeCBORMap {
			return empty, nil, fmt.Errorf("map selector requires entry and part (key or value)")
		}
		entry, err := recipeMetadataInspectIndex(indexRaw, len(node.Map))
		if err != nil {
			return empty, nil, err
		}
		if part == "key" {
			return node.Map[entry].Key, recipeMetadataInspectEntry(entry, part), nil
		}
		return node.Map[entry].Value, recipeMetadataInspectEntry(entry, part), nil
	default:
		if node.Kind != recipeCBORArray {
			return empty, nil, fmt.Errorf("array index requires a CBOR array")
		}
		index, err := recipeMetadataInspectIndex(raw, len(node.Array))
		if err != nil {
			return empty, nil, err
		}
		return node.Array[index], recipeMetadataInspectJSON(index), nil
	}
}

func recipeMetadataInspectIndex(raw []byte, length int) (int, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return 0, fmt.Errorf("index must be a nonnegative JSON integer")
	}
	for _, c := range raw {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("index must be a nonnegative JSON integer")
		}
	}
	index, err := strconv.ParseUint(string(raw), 10, 64)
	if err != nil || index >= uint64(length) {
		return 0, fmt.Errorf("index is outside the selected container")
	}
	return int(index), nil
}

func recipeMetadataInspectClip(text string, limit int) string {
	count := 0
	for at := range text {
		if count == limit-1 {
			_, width := utf8.DecodeRuneInString(text[at:])
			if at+width == len(text) {
				return text
			}
			return text[:at] + "\u2026"
		}
		count++
	}
	return text
}

func recipeMetadataInspectDescribe(value recipeCBORValue) recipeMetadataInspectSummary {
	summary := recipeMetadataInspectSummary{Indefinite: value.Indefinite}
	switch value.Kind {
	case recipeCBORUnsigned, recipeCBORNegative:
		summary.Type = "unsigned"
		if value.Kind == recipeCBORNegative {
			summary.Type = "negative"
		}
		summary.Display, _ = recipeCBORIntegerString(value)
	case recipeCBORBytes:
		summary.Type = "bytes"
		preview := value.Bytes
		if len(preview) > 128 {
			preview = preview[:128]
		}
		summary.Display = fmt.Sprintf("%d bytes: h'%s", len(value.Bytes), hex.EncodeToString(preview))
		if len(preview) < len(value.Bytes) {
			summary.Display += "\u2026"
		}
		summary.Display += "'"
	case recipeCBORText:
		summary.Type = "text"
		summary.Display = strconv.Quote(recipeMetadataInspectClip(value.Text, recipeMetadataInspectTextRunes))
	case recipeCBORArray:
		summary.Type, summary.ChildCount = "array", len(value.Array)
		summary.Display = fmt.Sprintf("array (%d items)", summary.ChildCount)
	case recipeCBORMap:
		summary.Type, summary.ChildCount = "map", len(value.Map)
		summary.Display = fmt.Sprintf("map (%d entries)", summary.ChildCount)
	case recipeCBORTag:
		summary.Type, summary.Tag = "tag", strconv.FormatUint(value.Uint, 10)
		summary.Display = "tag " + summary.Tag
		if value.Tag != nil {
			summary.ChildCount = 1
			// Small bignums can be displayed exactly without converting an
			// arbitrary multi-megabyte magnitude into decimal text.
			if (value.Uint == 2 || value.Uint == 3) && value.Tag.Kind == recipeCBORBytes && len(value.Tag.Bytes) <= 200 {
				number := new(big.Int).SetBytes(value.Tag.Bytes)
				if value.Uint == 3 {
					number.Add(number, big.NewInt(1))
					number.Neg(number)
				}
				summary.Display += ": " + number.String()
			}
		}
	case recipeCBORBool:
		summary.Type, summary.Display = "bool", strconv.FormatBool(value.Bool)
	case recipeCBORNull:
		summary.Type, summary.Display = "null", "null"
	case recipeCBORUndefined:
		summary.Type, summary.Display = "undefined", "undefined"
	case recipeCBORFloat:
		summary.Type, summary.FloatWidth = "float", value.FloatWidth
		summary.FloatBits = fmt.Sprintf("0x%0*x", int(value.FloatWidth)/4, value.FloatBits)
		if number, ok := recipeCBORFloat64(value); ok {
			summary.Display = strconv.FormatFloat(number, 'g', -1, 64)
		} else {
			summary.Display = "NaN"
		}
	case recipeCBORSimple:
		summary.Type, summary.Display = "simple", "simple "+strconv.Itoa(int(value.Simple))
	}
	summary.Display = recipeMetadataInspectClip(summary.Display, recipeMetadataInspectTextRunes)
	return summary
}
