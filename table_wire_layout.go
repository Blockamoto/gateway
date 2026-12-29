package main

// The layout is a pinned input to the index engine. The same bounded row
// functions drive source verification and Table. A private projection may
// interpret an immutable byte range differently; it cannot redefine which
// bytes have passed source verification.
import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

//go:embed table_wire_v1.json
var wireSource []byte

type indexLayout struct {
	Contract  string              `json:"contract"`
	Origin    string              `json:"origin"`
	Order     string              `json:"order"`
	Functions map[string][]string `json:"functions"`
}
type readField struct {
	width        int
	marker, flag byte
}
type readRecord []readField
type recordValues struct {
	raw    [8][]byte
	number [8]uint64
}
type wireLibrary struct {
	headerBytes                                                        int
	source                                                             indexLayout
	block, transaction, input, afterInputs, output, witness, item, end readRecord
}

var wireFunctions = compileLayout()

func compileLayout() (lib wireLibrary) {
	if err := json.Unmarshal(wireSource, &lib.source); err != nil || lib.source.Contract != "gateway.wire/1" {
		panic("cannot load checked wire contract")
	}
	records := map[string]*readRecord{"block": &lib.block, "transaction": &lib.transaction, "input": &lib.input, "after_inputs": &lib.afterInputs, "output": &lib.output, "witness": &lib.witness, "item": &lib.item, "end": &lib.end}
	if len(lib.source.Functions) != len(records) {
		panic("incomplete wire layout")
	}
	for name, dst := range records {
		result, err := compileReader(lib.source.Functions[name])
		if err != nil {
			panic(fmt.Errorf("read %s: %w", name, err))
		}
		*dst = result
	}
	// The checked verifier consumes the native integer and hash slots by
	// index. Reject layout drift before an incompatible read is attempted.
	for _, pair := range []struct {
		plan   readRecord
		widths []int
	}{
		{lib.block, []int{4, 32, 32, 4, 4, 4, 0}}, {lib.transaction, []int{4, -2, 0}},
		{lib.input, []int{32, 4, -1, 4}}, {lib.afterInputs, []int{0}},
		{lib.output, []int{8, -1}}, {lib.witness, []int{0}}, {lib.item, []int{-1}}, {lib.end, []int{4}},
	} {
		if len(pair.plan) != len(pair.widths) {
			panic("changed wire slots")
		}
		for i, w := range pair.widths {
			if pair.plan[i].width != w {
				panic("changed wire type")
			}
		}
	}
	for _, op := range lib.block {
		lib.headerBytes += op.width
	}
	return
}

func compileReader(lines []string) (readRecord, error) {
	if len(lines) == 0 || len(lines) > 8 {
		return nil, fmt.Errorf("choose 1 to 8 fields per reader")
	}
	plan := make(readRecord, 0, len(lines))
	seen := map[string]bool{}
	for _, line := range lines {
		name, kind, ok := strings.Cut(line, ":")
		if !ok || name == "" || seen[name] {
			return nil, fmt.Errorf("invalid or repeated layout field %q", name)
		}
		seen[name] = true
		var op readField
		switch {
		case kind == "compact":
			op.width = 0
		case kind == "bytes":
			op.width = -1
		case strings.HasPrefix(kind, "flag(") && strings.HasSuffix(kind, ")"):
			var m, f uint8
			if _, err := fmt.Sscanf(kind, "flag(%d,%d)", &m, &f); err != nil || f == 0 || fmt.Sprintf("flag(%d,%d)", m, f) != kind {
				return nil, fmt.Errorf("invalid optional marker")
			}
			op = readField{width: -2, marker: m, flag: f}
		default:
			width, err := strconv.Atoi(kind)
			if err != nil || width < 1 || width > 80 {
				return nil, fmt.Errorf("invalid byte width for %s", name)
			}
			op.width = width
		}
		plan = append(plan, op)
	}
	return plan, nil
}

// Every slot written by the plan points into the original block. No strings,
// variadic calls or per-field objects are allocated on the read path.
func (plan readRecord) read(p *byteParser, v *recordValues) error {
	for i, op := range plan {
		switch op.width {
		case 0, -1:
			n, raw, e := p.varIntRaw()
			if e != nil {
				return e
			}
			if op.width == -1 {
				if n > uint64(p.remaining()) {
					return io.ErrUnexpectedEOF
				}
				raw = p.b[p.off : p.off+int(n)]
				p.off += int(n)
			}
			v.number[i] = n
			v.raw[i] = raw
		case -2:
			v.raw[i] = nil
			v.number[i] = 0
			if p.remaining() >= 2 && p.b[p.off] == op.marker && p.b[p.off+1] != 0 {
				if p.b[p.off+1] != op.flag {
					return fmt.Errorf("unknown witness flags")
				}
				v.raw[i] = p.b[p.off : p.off+2]
				v.number[i] = 1
				p.off += 2
			}
		default:
			if p.remaining() < op.width {
				return io.ErrUnexpectedEOF
			}
			v.raw[i] = p.b[p.off : p.off+op.width]
			p.off += op.width
		}
	}
	return nil
}
