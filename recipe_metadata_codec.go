package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

const recipeMetadataMaxNumberDigits = 4096

// JSON and CBOR encode the same namespaced tree. Numeric conversion is exact;
// no float64 conversion or secondary recipe representation is introduced.
func recipeMetadataJSONCBOR(raw []byte) ([]byte, error) {
	if err := recipeValidateJSON(raw); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, err
	}
	work := 0
	var encode func(any, int) ([]byte, error)
	encode = func(value any, depth int) ([]byte, error) {
		work++
		if work > recipeCBORMaxNodes || depth > recipeCBORMaxDepth {
			return nil, fmt.Errorf("typed recipe projection exceeds node or nesting budget")
		}
		switch v := value.(type) {
		case nil:
			return []byte{0xf6}, nil
		case bool:
			if v {
				return []byte{0xf5}, nil
			}
			return []byte{0xf4}, nil
		case string:
			return recipeMetadataText(v), nil
		case json.Number:
			return recipeMetadataNumber(string(v))
		case []any:
			result := recipeMetadataHead(4, uint64(len(v)))
			for _, item := range v {
				part, err := encode(item, depth+1)
				if err != nil {
					return nil, err
				}
				result = append(result, part...)
			}
			return result, nil
		case map[string]any:
			pairs := make([]recipeMetadataEncodedPair, 0, len(v))
			for key, item := range v {
				work++ // Each map key is a separate CBOR node.
				part, err := encode(item, depth+1)
				if err != nil {
					return nil, err
				}
				pairs = append(pairs, recipeMetadataEncodedPair{recipeMetadataText(key), part})
			}
			return recipeMetadataSortedMap(pairs), nil
		default:
			return nil, fmt.Errorf("unsupported JSON value in typed recipe")
		}
	}
	result, err := encode(value, 0)
	if err != nil {
		return nil, err
	}
	if _, err = recipeCBORDecode(result); err != nil {
		return nil, err
	}
	return result, nil
}

type recipeMetadataEncodedPair struct{ key, value []byte }

func recipeMetadataSortedMap(pairs []recipeMetadataEncodedPair) []byte {
	sort.Slice(pairs, func(i, j int) bool { return bytes.Compare(pairs[i].key, pairs[j].key) < 0 })
	result := recipeMetadataHead(5, uint64(len(pairs)))
	for _, pair := range pairs {
		result = append(result, pair.key...)
		result = append(result, pair.value...)
	}
	return result
}

// Native CBOR's negative domain extends to -2^64, not merely int64's minimum.
func recipeMetadataInteger(n *big.Int, allowBig bool) ([]byte, error) {
	magnitude := new(big.Int).Set(n)
	major := byte(0)
	if magnitude.Sign() < 0 {
		major = 1
		magnitude.Neg(magnitude)
		magnitude.Sub(magnitude, big.NewInt(1))
	}
	if magnitude.IsUint64() {
		return recipeMetadataHead(major, magnitude.Uint64()), nil
	}
	if !allowBig {
		return nil, fmt.Errorf("typed decimal exponent exceeds CBOR native integer range")
	}
	// RFC 8949 tags 2 and 3; minimal unsigned big-endian magnitude.
	raw := magnitude.Bytes()
	result := []byte{0xc2 + major}
	result = append(result, recipeMetadataHead(2, uint64(len(raw)))...)
	return append(result, raw...), nil
}

func recipeMetadataNumber(token string) ([]byte, error) {
	negative := strings.HasPrefix(token, "-")
	unsigned := strings.TrimPrefix(token, "-")
	if !strings.ContainsAny(unsigned, ".eE") {
		if len(unsigned) > recipeMetadataMaxNumberDigits {
			return nil, fmt.Errorf("typed integer exceeds %d digits", recipeMetadataMaxNumberDigits)
		}
		n, ok := new(big.Int).SetString(token, 10)
		if !ok {
			return nil, fmt.Errorf("invalid JSON integer")
		}
		return recipeMetadataInteger(n, true)
	}
	coefficient, exponentText := unsigned, "0"
	if at := strings.IndexAny(unsigned, "eE"); at >= 0 {
		coefficient, exponentText = unsigned[:at], unsigned[at+1:]
	}
	fractionDigits := 0
	if at := strings.IndexByte(coefficient, '.'); at >= 0 {
		fractionDigits = len(coefficient) - at - 1
		coefficient = coefficient[:at] + coefficient[at+1:]
	}
	coefficient = strings.TrimLeft(coefficient, "0")
	if coefficient == "" {
		// Numeric negative zero and its spelling remain in the authoritative
		// JSON. The decimal projection has exact mathematical value zero.
		return []byte{0xc4, 0x82, 0x00, 0x00}, nil
	}
	trimmed := strings.TrimRight(coefficient, "0")
	zeroes := len(coefficient) - len(trimmed)
	coefficient = trimmed
	if len(coefficient) > recipeMetadataMaxNumberDigits {
		return nil, fmt.Errorf("typed decimal coefficient exceeds %d digits", recipeMetadataMaxNumberDigits)
	}
	// Even a million-digit exponent cannot be adjusted into a native integer
	// by the at-most-one-MiB coefficient. Bound its significant digits first.
	exponentDigits := strings.TrimLeft(strings.TrimLeft(exponentText, "+-"), "0")
	if len(exponentDigits) > 32 {
		return nil, fmt.Errorf("typed decimal exponent exceeds supported bounds")
	}
	if exponentDigits == "" {
		exponentDigits = "0"
	}
	if strings.HasPrefix(exponentText, "-") {
		exponentDigits = "-" + exponentDigits
	}
	exponent, ok := new(big.Int).SetString(exponentDigits, 10)
	if !ok {
		return nil, fmt.Errorf("invalid JSON decimal exponent")
	}
	exponent.Add(exponent, big.NewInt(int64(zeroes-fractionDigits)))
	exponentBytes, err := recipeMetadataInteger(exponent, false)
	if err != nil {
		return nil, err
	}
	mantissa, ok := new(big.Int).SetString(coefficient, 10)
	if !ok {
		return nil, fmt.Errorf("invalid JSON decimal coefficient")
	}
	if negative {
		mantissa.Neg(mantissa)
	}
	mantissaBytes, err := recipeMetadataInteger(mantissa, true)
	if err != nil {
		return nil, err
	}
	result := append([]byte{0xc4, 0x82}, exponentBytes...)
	return append(result, mantissaBytes...), nil
}
