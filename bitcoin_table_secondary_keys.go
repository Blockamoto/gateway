package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Scalar values keep their type all the way through the filter. In particular,
// "0001" is a text key, and a large sat total never passes through a float.
type secondaryValue struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

func secondaryScalar(input any) (secondaryValue, error) {
	var value secondaryValue
	switch v := input.(type) {
	case nil:
		// Unknown values have no searchable key. A present false, 0 or ""
		// still gets an entry and can be searched for.
	case bool:
		value = secondaryValue{"boolean", strconv.FormatBool(v)}
	case string:
		value = secondaryValue{"text", v}
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, json.Number:
		value = secondaryValue{"integer", fmt.Sprint(v)}
	case map[string]any:
		s, ok := v["$integer"].(string)
		if !ok || len(v) != 1 {
			return value, fmt.Errorf("choose a scalar field instead of an object")
		}
		value = secondaryValue{"integer", s}
	default:
		return value, fmt.Errorf("secondary keys require an integer, text or a boolean")
	}
	return value, nil
}

// Compare keys using the same byte order in a scan and in a saved shard.
// The length prefix sorts integers exactly, including negative values. UTF-16
// code units give text the same case-sensitive ordering as IndexedDB.
func (v secondaryValue) encode() (string, error) {
	s := v.Value
	switch v.Kind {
	case "integer":
		negative := strings.HasPrefix(s, "-")
		d := strings.TrimPrefix(s, "-")
		if len(d) == 0 || len(d) > 1234 || d[0] == '0' && (len(d) > 1 || negative) {
			return "", fmt.Errorf("enter a whole number without separators or leading zeros")
		}
		key := make([]byte, len(d)+3)
		key[0] = '1'
		size := uint16(len(d))
		if negative {
			key[0] = '0'
			size = ^size
		}
		binary.BigEndian.PutUint16(key[1:], size)
		for i := 0; i < len(d); i++ {
			c := d[i]
			if c < '0' || c > '9' {
				return "", fmt.Errorf("enter a whole number without separators")
			}
			if negative {
				c = '9' - (c - '0')
			}
			key[i+3] = c
		}
		return string(key), nil
	case "text":
		if len(s) > 1<<20 || !utf8.ValidString(s) {
			return "", fmt.Errorf("text key is too large or invalid")
		}
		var buf strings.Builder
		buf.Grow(min(1+len(s)*2, 1<<20))
		buf.WriteByte('2')
		for _, r := range s {
			if r > 0xffff {
				a, b := utf16.EncodeRune(r)
				buf.WriteByte(byte(a >> 8))
				buf.WriteByte(byte(a))
				r = b
			}
			buf.WriteByte(byte(r >> 8))
			buf.WriteByte(byte(r))
			if buf.Len() > 1<<20 {
				return "", fmt.Errorf("choose a shorter field. A secondary key must fit in 1 MiB")
			}
		}
		return buf.String(), nil
	case "boolean":
		if s == "false" {
			return "30", nil
		}
		if s == "true" {
			return "31", nil
		}
		return "", fmt.Errorf("a boolean value must be true or false")
	default:
		return "", fmt.Errorf("choose integer, text or boolean")
	}
}

func (rows secondaryRows) keyAt(row uint32) (string, secondaryValue, error) {
	if row >= rows.Count {
		return "", secondaryValue{}, fmt.Errorf("secondary pointer is outside its source")
	}
	raw, err := rows.At(row)
	if err != nil {
		return "", secondaryValue{}, err
	}
	value, err := secondaryScalar(raw)
	if err != nil || value.Kind == "" {
		return "", value, err
	}
	key, err := value.encode()
	return key, value, err
}
