package main

// A keyed recipe declares its mutations, never a path, database operation or
// reversal program. The writer and the Undo window operate on opaque values.
// These extra bindings do not change the five installed v1 fingerprints.
import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"

	"./internal/tableexpr"
)

const keyedTrack = "state.keyed"
const keyedContract = "gateway.keyed/1"

const (
	kvExists = rvOutputStart + 1 + iota
	kvOld
	kvOldHeight
	kvOldTx
	kvOldReward
	kvSet
	kvRemove
	kvSkip
	kvReject
	kvTotal
	kvRows
	kvInputs
	kvOutputs
	kvReward
	kvSubsidy
	kvWord0
	kvWord1
	kvWord2
	kvWord3
	kvRemoved
	kvOldBytes
	kvNumber
)

var keyVariables = map[int]string{
	kvRemoved: "removed", kvOldBytes: "old_size", kvNumber: "key_number",
	kvExists: "exists", kvOld: "old_value", kvOldHeight: "old_height", kvOldTx: "old_tx_index", kvOldReward: "old_coinbase",
	kvSet: "write", kvRemove: "erase", kvSkip: "skip", kvReject: "reject",
	kvTotal: "state_total", kvRows: "state_count", kvInputs: "block_inputs", kvOutputs: "block_outputs",
	kvReward: "reward_total", kvSubsidy: "subsidy",
	kvWord0: "block_word0", kvWord1: "block_word1", kvWord2: "block_word2", kvWord3: "block_word3",
}

const (
	actionSkip = iota
	actionWrite
	actionErase
	actionReject
)

type keyRule struct {
	when, key, action, value, start, length tableexpr.Formula
}

type keyedProgram struct {
	retain              tableexpr.Formula
	input, output       *keyRule
	width               int
	txCheck, blockCheck tableexpr.Formula
}

func statefulID(id string) bool { return id == coinTrack || id == keyedTrack }

// Only the declared writer supplies this capability. Reading a prior result,
// sorting references or evaluating rows in order does not qualify a recipe.
func (prog *indexProgram) stateful() bool {
	return prog != nil && (prog.keyed != nil || prog.id == coinTrack && prog.definition.Storage == "current")
}

func compileKeyed(d streamDefinition, lib *tableexpr.Library, tx, in, out []int) (*indexProgram, error) {
	spec := new(keyedProgram)
	used := map[string]bool{}
	var problem error
	words := []int{kvWord0, kvWord1, kvWord2, kvWord3}
	block := slices.Concat([]int{rvHeight, rvHeader, rvTransactions, kvSubsidy}, words)
	common := slices.Concat([]int{kvSubsidy}, words)
	after := []int{kvTotal, kvRows}
	before := slices.Concat(after, []int{kvExists, kvOld, kvOldHeight, kvOldTx, kvOldReward, rvAge, kvSet, kvRemove, kvSkip, kvReject})
	compile := func(name, expr string, slots []int) tableexpr.Formula {
		if problem != nil {
			return nil
		}
		vars := map[string]int{}
		for _, n := range slots {
			if n < len(eventVariables) {
				vars[eventVariables[n]] = n
			} else {
				vars[keyVariables[n]] = n
			}
		}
		f, err := lib.Compile(expr, vars)
		if err != nil {
			problem = fmt.Errorf("%s: %w", name, err)
		}
		return f
	}
	field := func(k string) string { used[k] = true; return strings.TrimSpace(d.Fields[k]) }
	calc := func(k, def string, slots []int) tableexpr.Formula {
		expr := field(k)
		if expr == "" {
			expr = def
		}
		if expr == "" && problem == nil {
			problem = fmt.Errorf("supply %s", k)
		}
		return compile(k, expr, slots)
	}
	rule := func(prefix, id string, slots []int) *keyRule {
		key := field(prefix + "_key")
		if key == "" {
			return nil
		}
		width := 8
		if strings.HasPrefix(key, "OUTPOINT(") {
			lead, tail, ok := strings.Cut(strings.TrimPrefix(key, "OUTPOINT("), ",")
			if !ok || strings.TrimSpace(lead) != id || !strings.HasSuffix(tail, ")") {
				problem = fmt.Errorf("use OUTPOINT(%s, number) or a numeric key", id)
				return nil
			}
			key = strings.TrimSpace(strings.TrimSuffix(tail, ")"))
			width = 36
		}
		if spec.width != 0 && spec.width != width {
			problem = errors.New("choose the same kind of key for both events")
			return nil
		}
		spec.width = width
		base := slices.Concat(slots, common)
		ctx := slices.Concat(base, before)
		return &keyRule{
			when: calc(prefix+"_when", "1", base), key: compile(prefix+"_key", key, base),
			action: calc(prefix+"_action", "", ctx), value: calc(prefix+"_value", "0", ctx),
			start: calc(prefix+"_start", "0", ctx), length: calc(prefix+"_length", "0", ctx),
		}
	}
	spec.input = rule("input", "previous_txid", in)
	spec.output = rule("output", "txid", out)
	if expr := field("retain"); expr != "" {
		spec.retain = compile("retain", expr, []int{rvHeight, rvAge, kvRemoved, kvOldBytes, kvOld, kvOldHeight, kvOldTx, kvNumber, kvTotal, kvRows})
	}
	spec.txCheck = calc("tx_check", "1", slices.Concat(tx, common, after, []int{rvSpent, rvCreated}))
	spec.blockCheck = calc("block_check", "1", slices.Concat(block, after, []int{kvInputs, kvOutputs, kvReward}))
	if problem != nil {
		return nil, problem
	}
	if spec.width == 0 {
		return nil, errors.New("choose a key and an action for at least one event")
	}
	for name, expr := range d.Fields {
		if !used[name] && (!keyedField(name) || strings.TrimSpace(expr) != "") {
			return nil, fmt.Errorf("unused formula %s. Set a key for the event or clear its formulas", name)
		}
	}
	return &indexProgram{definition: d, id: keyedTrack, keyed: spec, hash: indexDigest([]any{indexV1Contract, keyedContract, d})}, nil
}

func keyedField(k string) bool {
	if k == "tx_check" || k == "block_check" || k == "retain" {
		return true
	}
	prefix, kind, _ := strings.Cut(k, "_")
	if prefix != "input" && prefix != "output" {
		return false
	}
	switch kind {
	case "key", "when", "action", "value", "start", "length":
		return true
	}
	return false
}

func (r *indexRows) bindStateBlock(b *blockView) error {
	var raw [32]byte
	if n, err := hex.Decode(raw[:], []byte(b.Hash)); n != 32 || err != nil {
		return errStateData
	}
	for i := 0; i < 4; i++ {
		r.V[kvWord0+i] = binary.BigEndian.Uint64(raw[8*i:])
	}
	r.V[kvSubsidy] = subsidyAtHeight(b.Height)
	r.V[kvSet], r.V[kvRemove], r.V[kvSkip], r.V[kvReject] = actionWrite, actionErase, actionSkip, actionReject
	return nil
}

func numericStateKey(n uint64) string { return string(binary.BigEndian.AppendUint64(nil, n)) }
func (s *keyedProgram) keyAt(r *indexRows, rule *keyRule, id string) (string, error) {
	if rule == nil || rule.when(&r.Row) == 0 || r.Err != nil {
		return "", r.Err
	}
	if s.width == 36 {
		n, e := r.uint32(rule.key)
		if e != nil {
			return "", e
		}
		return outpointKey(id, n)
	}
	n := rule.key(&r.Row)
	if r.Err != nil {
		return "", r.Err
	}
	return numericStateKey(n), nil
}
