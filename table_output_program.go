package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// Output rows have one immutable address (block, transaction, output).
// Columns contain only their payload, in this same order. The role bits
// describe storage availability, not a coin's value or its spend status.
const (
	outputValue byte = 1 << iota
	outputScript
	outputSpend
	outputRoles = outputValue | outputScript | outputSpend
)

//go:embed table_output_v1.json
var outputColumnBook []byte

var outputColumnProgram = func() *indexProgram {
	var def streamDefinition
	if err := json.Unmarshal(outputColumnBook, &def); err != nil {
		panic(err)
	}
	p, err := compileStream(def, true)
	if err != nil || p.id != "outputs" {
		panic(fmt.Sprintf("invalid output columns: %v", err))
	}
	// The track revision identifies its exact exported definition. The
	// catalogue separately pins the common event source and byte contract.
	return p
}()

func outputColumnRoles(f bitcoinFields) (mask byte) {
	if f.has("outputs.value_sats") {
		mask |= outputValue
	}
	if f.has("outputs.script_pubkey") {
		mask |= outputScript
	}
	return
}

// The recipe uses the same checked byte offsets and expression evaluator as
// position and reference indexes. A native column must remain a lossless
// projection of its reviewed Bitcoin field. It must never silently store a
// changed expression in a previously saved native column.
func (r *indexRows) outputFields(i int, out *outputView, mask byte) (uint64, int, int, error) {
	r.output(i, out)
	p := r.program
	// A user-authored pair can be the very first track. Its output_start
	// comes directly from the checked parser even without an Output Locator.
	if p.timeline {
		r.V[rvOutputStart] = uint64(out.wireOffset)
	} else {
		r.V[rvOutputStart] = reviewedPrograms[locatorOutputs].start(&r.Row)
	}
	if r.Err != nil || r.V[rvOutputStart] != uint64(out.wireOffset) {
		return 0, 0, 0, errTableSegmentDamage
	}
	at, size := out.scriptOffset, len(out.ScriptPubKey)/2
	value := out.ValueSats
	if mask&outputValue != 0 {
		value = p.value(&r.Row)
	}
	if mask&outputScript != 0 {
		a, n := p.scriptAt(&r.Row), p.scriptLen(&r.Row)
		if a > uint64(len(r.Raw)) || n > uint64(len(r.Raw))-a {
			return 0, 0, 0, errTableSegmentDamage
		}
		at, size = int(a), int(n)
	}
	if p.number(&r.Row) != uint64(i) || r.Err != nil || value != out.ValueSats || at != out.scriptOffset || size != len(out.ScriptPubKey)/2 {
		return 0, 0, 0, errTableSegmentDamage
	}
	return value, at, size, nil
}

type columnProgramKey struct{}
