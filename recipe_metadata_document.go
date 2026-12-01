package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// The JSON document model has text-keyed maps, JSON scalars and exact numbers.
// Other CBOR values stay opaque in the imported metadata template, outside the
// executable recipe. They are always available in the actual-tree inspector.
func recipeMetadataJSONValue(value recipeCBORValue) ([]byte, error) {
	// One bounded buffer for the complete value avoids copying each ancestor's
	// growing JSON when inspecting deeply nested metadata.
	raw := make([]byte, 0, 256)
	write := func(part []byte) error {
		if len(part) > recipeMaxDefinitionBytes-len(raw) {
			return fmt.Errorf("CBOR value exceeds JSON document byte limit")
		}
		raw = append(raw, part...)
		return nil
	}
	var visit func(recipeCBORValue) error
	visit = func(v recipeCBORValue) error {
		switch v.Kind {
		case recipeCBORUnsigned, recipeCBORNegative:
			text, _ := recipeCBORIntegerString(v)
			return write([]byte(text))
		case recipeCBORText:
			text, err := json.Marshal(v.Text)
			if err != nil {
				return err
			}
			return write(text)
		case recipeCBORBool:
			return write([]byte(strconv.FormatBool(v.Bool)))
		case recipeCBORNull:
			return write([]byte("null"))
		case recipeCBORArray:
			if err := write([]byte{'['}); err != nil {
				return err
			}
			for i, child := range v.Array {
				if i > 0 {
					if err := write([]byte{','}); err != nil {
						return err
					}
				}
				if err := visit(child); err != nil {
					return err
				}
			}
			return write([]byte{']'})
		case recipeCBORMap:
			seen := map[string]bool{}
			if err := write([]byte{'{'}); err != nil {
				return err
			}
			for i, pair := range v.Map {
				if pair.Key.Kind != recipeCBORText || seen[pair.Key.Text] {
					return fmt.Errorf("JSON cannot represent non-text or duplicate CBOR map keys")
				}
				seen[pair.Key.Text] = true
				if i > 0 {
					if err := write([]byte{','}); err != nil {
						return err
					}
				}
				key, _ := json.Marshal(pair.Key.Text)
				if err := write(key); err != nil {
					return err
				}
				if err := write([]byte{':'}); err != nil {
					return err
				}
				if err := visit(pair.Value); err != nil {
					return err
				}
			}
			return write([]byte{'}'})
		case recipeCBORTag:
			if v.Tag == nil {
				return fmt.Errorf("missing tagged content")
			}
			if v.Uint == 2 || v.Uint == 3 {
				if v.Tag.Kind != recipeCBORBytes || len(v.Tag.Bytes) > 1701 {
					return fmt.Errorf("CBOR bignum exceeds JSON digit budget or has invalid content")
				}
				number := new(big.Int).SetBytes(v.Tag.Bytes)
				if v.Uint == 3 {
					number.Add(number, big.NewInt(1))
					number.Neg(number)
				}
				text := number.String()
				if len(strings.TrimPrefix(text, "-")) > recipeMetadataMaxNumberDigits {
					return fmt.Errorf("CBOR bignum exceeds JSON digit budget")
				}
				return write([]byte(text))
			}
			if v.Uint == 4 && v.Tag.Kind == recipeCBORArray && len(v.Tag.Array) == 2 {
				exponent := v.Tag.Array[0]
				if exponent.Kind != recipeCBORUnsigned && exponent.Kind != recipeCBORNegative {
					return fmt.Errorf("decimal exponent must be a native CBOR integer")
				}
				mantissa := v.Tag.Array[1]
				if mantissa.Kind != recipeCBORUnsigned && mantissa.Kind != recipeCBORNegative && !(mantissa.Kind == recipeCBORTag && (mantissa.Uint == 2 || mantissa.Uint == 3)) {
					return fmt.Errorf("decimal mantissa must be an integer")
				}
				if err := visit(mantissa); err != nil {
					return err
				}
				power, _ := recipeCBORIntegerString(exponent)
				return write([]byte("e" + power))
			}
		}
		return fmt.Errorf("CBOR value is outside the JSON document model")
	}
	if err := visit(value); err != nil {
		return nil, err
	}
	return raw, nil
}

func recipeMetadataProject(root recipeCBORValue) (string, bool, []string, error) {
	var opaque []string
	if root.Kind != recipeCBORMap {
		return "", false, nil, fmt.Errorf("metadata must be a top-level CBOR map")
	}
	gateway, hasGateway, err := recipeMetadataMember(root, "gateway")
	if err != nil {
		return "", false, nil, err
	}
	var recipe recipeCBORValue
	hasRecipe := false
	if hasGateway {
		recipe, hasRecipe, err = recipeMetadataMember(gateway, "recipe")
		if err != nil {
			return "", false, nil, err
		}
	}
	var recipeJSON []byte
	if hasRecipe {
		recipeJSON, err = recipeMetadataJSONValue(recipe)
		if err != nil {
			return "", false, nil, fmt.Errorf("gateway.recipe: %w", err)
		}
	}
	project := func(container recipeCBORValue, prefix, special string, specialJSON []byte) []byte {
		counts := map[string]int{}
		for _, p := range container.Map {
			if p.Key.Kind == recipeCBORText {
				counts[p.Key.Text]++
			}
		}
		raw := []byte{'{'}
		count := 0
		reported := map[string]bool{}
		for i, pair := range container.Map {
			if pair.Key.Kind != recipeCBORText {
				opaque = append(opaque, prefix+"/@entry:"+strconv.Itoa(i))
				continue
			}
			name := pair.Key.Text
			path := prefix + "/" + recipePointerPart(name)
			if counts[name] > 1 {
				if !reported[name] {
					opaque = append(opaque, path)
					reported[name] = true
				}
				continue
			}
			part := specialJSON
			if name != special {
				var e error
				part, e = recipeMetadataJSONValue(pair.Value)
				if e != nil {
					opaque = append(opaque, path)
					continue
				}
			}
			if count > 0 {
				raw = append(raw, ',')
			}
			count++
			key, _ := json.Marshal(name)
			raw = append(raw, key...)
			raw = append(raw, ':')
			raw = append(raw, part...)
		}
		return append(raw, '}')
	}
	gatewayJSON := project(gateway, "/gateway", "recipe", recipeJSON)
	document := project(root, "", "gateway", gatewayJSON)
	// Disclose opaque fields even for a namespace-only template, without
	// inventing a recipe or presenting the template as an executable document.
	if !hasRecipe {
		return "", false, opaque, nil
	}
	if _, err = recipeReadDocument(document); err != nil {
		return "", false, opaque, err
	}
	return string(document), true, opaque, nil
}

func recipeMetadataRead(root recipeCBORValue) (string, int, bool, error) {
	text, present, _, err := recipeMetadataProject(root)
	version := 0
	if present {
		version = 1
	}
	return text, version, present, err
}

func recipeMetadataEquivalent(old, proposed recipeCBORValue) bool {
	if bytes.Equal(old.Raw, proposed.Raw) {
		return true
	}
	text, err := recipeMetadataJSONValue(old)
	if err != nil {
		return false
	}
	normalized, err := recipeMetadataJSONCBOR(text)
	return err == nil && bytes.Equal(normalized, proposed.Raw)
}

// Merge only at document/Gateway namespace boundaries. Unknown opaque entries
// keep their exact bytes. JSON-visible entries can be deliberately edited or
// removed after import. A recipe-free template retains its existing entries.
func recipeMetadataMerge(old, proposed recipeCBORValue, level int, preserveMissing bool) ([]byte, error) {
	if old.Kind != recipeCBORMap || proposed.Kind != recipeCBORMap {
		return nil, fmt.Errorf("metadata namespace must be a map")
	}
	changes := map[string][]byte{}
	proposalNames := map[string]bool{}
	counts := map[string]int{}
	for _, pair := range old.Map {
		if pair.Key.Kind == recipeCBORText {
			counts[pair.Key.Text]++
		}
	}
	for _, pair := range proposed.Map {
		name := pair.Key.Text
		proposalNames[name] = true
		previous, found, err := recipeMetadataMember(old, name)
		if err != nil {
			return nil, err
		}
		value := pair.Value.Raw
		if found {
			if !(level == 0 && name == "gateway") {
				if _, e := recipeMetadataJSONValue(previous); e != nil {
					return nil, fmt.Errorf("metadata namespace %q is opaque and cannot be replaced by JSON", name)
				}
			}
			if level == 0 && name == "gateway" {
				value, err = recipeMetadataMerge(previous, pair.Value, 1, preserveMissing)
				if err != nil {
					return nil, err
				}
			}
			if recipeMetadataEquivalent(previous, pair.Value) {
				value = previous.Raw
			}
		}
		changes[name] = value
	}
	entries := make([][]byte, 0, len(old.Map)+len(proposed.Map))
	seen := map[string]bool{}
	for _, pair := range old.Map {
		if pair.Key.Kind == recipeCBORText {
			name := pair.Key.Text
			if value, ok := changes[name]; ok {
				entries = append(entries, append(bytes.Clone(pair.Key.Raw), value...))
				seen[name] = true
				continue
			}
			if !preserveMissing && !proposalNames[name] && counts[name] == 1 {
				if _, err := recipeMetadataJSONValue(pair.Value); err == nil {
					continue
				}
			}
		}
		entries = append(entries, append(bytes.Clone(pair.Key.Raw), pair.Value.Raw...))
	}
	for _, pair := range proposed.Map {
		if !seen[pair.Key.Text] {
			entries = append(entries, append(bytes.Clone(pair.Key.Raw), changes[pair.Key.Text]...))
		}
	}
	head := recipeMetadataHead(5, uint64(len(entries)))
	if old.Indefinite {
		head = []byte{0xbf}
	} else if len(entries) == len(old.Map) {
		n := len(old.Raw)
		for _, pair := range old.Map {
			n -= len(pair.Key.Raw) + len(pair.Value.Raw)
		}
		head = old.Raw[:n]
	}
	raw := bytes.Clone(head)
	for _, entry := range entries {
		raw = append(raw, entry...)
	}
	if old.Indefinite {
		raw = append(raw, 0xff)
	}
	return raw, nil
}
