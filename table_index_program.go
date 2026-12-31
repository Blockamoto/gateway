package main

// Position arrays, exact searches and state transitions share the same
// versioned expression language. A track name is presentation only. Its
// declared row type and storage determine which writer can consume it.
import (
	"./internal/tableexpr"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

//go:embed table_indexes_v1.json
var indexBooks []byte

const indexLanguage = "gateway.index/1"

type streamDefinition struct {
	Answers   optionAnswers     `json:"answers,omitempty"`
	Name      string            `json:"name"`
	Format    string            `json:"format"`
	Table     string            `json:"table"`
	Storage   string            `json:"storage"`
	Functions []string          `json:"functions"`
	Fields    map[string]string `json:"fields"`
}

const (
	rvHeight = iota
	rvHeader
	rvTransactions
	rvTxBefore
	rvTxIndex
	rvTxStart
	rvHasWitness
	rvInCount
	rvOutCount
	rvInputBytes
	rvCoinbase
	rvInput
	rvOutput
	rvPriorInput
	rvPriorOutput
	rvPrevNumber
	rvAmount
	rvScriptAt
	rvScriptLength
	rvFirst
	rvReward
	rvAge
	rvSpent
	rvCreated
	// Bound only by the output column program. Keep v1's saved variable
	// list, definition hashes and copy contract unchanged.
	rvOutputStart
)

var eventVariables = []string{"height", "header_bytes", "transaction_count", "prior_transactions_bytes", "tx_index", "transaction_start", "has_witness", "input_count", "output_count", "inputs_bytes", "coinbase", "input_index", "output_index", "prior_inputs_bytes", "prior_outputs_bytes", "previous_output", "value_sats", "script_offset", "script_length", "first_byte", "is_reward", "age", "input_total", "output_total"}
var indexV1Contract = indexDigest(struct {
	Format    string
	Wire      indexLayout
	Variables []string
	Semantics string
}{indexLanguage, wireFunctions.source, eventVariables, "u64-checked/v1;zero-based/full-block;absent=error;bitcoin-display-hash;txid=nonwitness;coin-key=wire+be32;row-order=wire;loc=3LE-v4;state=1"})

type indexProgram struct {
	timeline                                                                                                    bool // user definition supplies an exact Timeline result
	options                                                                                                     []indexOption
	keyed                                                                                                       *keyedProgram
	definition                                                                                                  streamDefinition
	id, hash                                                                                                    string
	start, include, childTx, childInput, previous, number, value, scriptAt, scriptLen, spend, allowed, balanced tableexpr.Formula
	witnessID                                                                                                   bool
}
type indexBindings map[string]*indexProgram

var reviewedPrograms = func() indexBindings {
	var defs []streamDefinition
	if e := json.Unmarshal(indexBooks, &defs); e != nil {
		panic(e)
	}
	out := indexBindings{}
	for _, d := range defs {
		p, e := compileIndex(d)
		if e != nil {
			panic(e)
		}
		if out[p.id] != nil {
			panic("duplicate recipe storage")
		}
		out[p.id] = p
	}
	if len(out) != 5 {
		panic("incomplete index recipes")
	}
	return out
}()

func (p tableStorePin) program(id string) *indexProgram {
	if plan := p.programs[id]; plan != nil {
		return plan
	}
	if p.roles != nil {
		return p.roles[id]
	}
	if p.fromSources() {
		return nil
	}
	if id == timelineColumns {
		return outputColumnProgram
	}
	return reviewedPrograms[id]
}

func compileIndex(d streamDefinition) (*indexProgram, error) {
	return compileStream(d, false)
}

func compileBoundStream(d streamDefinition, columns bool) (*indexProgram, error) {
	return bindIndexEvents(d, columns, false)
}
func bindIndexEvents(d streamDefinition, columns, replay bool) (*indexProgram, error) {
	if d.Format != indexLanguage || strings.TrimSpace(d.Name) == "" || utf8.RuneCountInString(d.Name) > 70 || strings.ContainsAny(d.Name, "\x00\n\r\t") {
		return nil, errors.New("give this revision a short name and a supported recipe format")
	}
	lib, e := tableexpr.New(d.Functions)
	if e != nil {
		return nil, e
	}
	if replay {
		lib = lib.EventsOnly()
	}
	p := &indexProgram{definition: d}
	p.hash = indexDigest(struct {
		Contract   string
		Definition streamDefinition
	}{indexV1Contract, d})
	// Bind only fields known at the event in question. A previous input
	// cannot leak into the next output or the asynchronously checked totals.
	used := map[string]bool{}
	var problem error
	get := func(field string) string {
		used[field] = true
		value := strings.TrimSpace(d.Fields[field])
		if value == "" && problem == nil {
			problem = fmt.Errorf("missing %s formula", field)
		}
		return value
	}
	compile := func(field, expr string, slots []int) tableexpr.Formula {
		if problem != nil {
			return nil
		}
		variables := map[string]int{}
		for _, n := range slots {
			if replay {
				switch n {
				case rvTxBefore, rvTxStart, rvHasWitness, rvInputBytes, rvPriorInput, rvPriorOutput:
					continue
				case rvScriptAt:
					if field != "script_start" {
						continue
					}
				}
			}
			if n == rvOutputStart {
				variables["output_start"] = n
				continue
			}
			variables[eventVariables[n]] = n
		}
		f, err := lib.Compile(expr, variables)
		if err != nil {
			problem = fmt.Errorf("%s: %w", field, err)
		}
		return f
	}
	calc := func(field string, slots []int) tableexpr.Formula { return compile(field, get(field), slots) }
	key := func(field, hash string, slots []int) tableexpr.Formula {
		value := get(field)
		pre, tail, ok := strings.Cut(value, ",")
		if !ok || strings.TrimSpace(strings.TrimPrefix(pre, "OUTPOINT(")) != hash || !strings.HasPrefix(value, "OUTPOINT(") || !strings.HasSuffix(tail, ")") {
			problem = fmt.Errorf("%s must use OUTPOINT(%s, number)", field, hash)
			return nil
		}
		return compile(field, strings.TrimSpace(strings.TrimSuffix(tail, ")")), slots)
	}
	tx := []int{rvHeight, rvHeader, rvTransactions, rvTxBefore, rvTxIndex, rvHasWitness, rvInCount, rvOutCount, rvInputBytes, rvCoinbase}
	in := slices.Concat(tx, []int{rvTxStart, rvInput, rvPriorInput, rvPrevNumber})
	out := slices.Concat(tx, []int{rvTxStart, rvOutput, rvPriorOutput, rvAmount, rvScriptAt, rvScriptLength, rvFirst})
	switch d.Storage + "/" + d.Table {
	case "columns/outputs":
		if !columns {
			return nil, errors.New("output columns belong to the shared Transactions table")
		}
		p.id = "outputs"
		out = append(out, rvOutputStart)
		p.childTx = calc("transaction", tx)
		p.number = key("key", "txid", out)
		p.value = calc("value", out)
		p.scriptAt = calc("script_start", out)
		p.scriptLen = calc("script_length", out)
	case "positions+keys/transactions":
		p.id = locatorTransactions
		p.start = calc("start", tx)
		switch get("key") {
		case "txid":
		case "wtxid":
			p.witnessID = true
		default:
			return nil, errors.New("choose txid or wtxid as the search key")
		}
	case "positions/inputs":
		p.id = locatorInputs
		p.start = calc("start", in)
	case "positions/outputs":
		p.id = locatorOutputs
		p.start = calc("start", out)
	case "references/inputs":
		p.id = locatorSpenders
		p.include = calc("include", in)
		p.previous = key("key", "previous_txid", in)
		p.childTx = calc("transaction", in)
		p.childInput = calc("input", in)
	case "keyed/inputs+outputs":
		return compileKeyed(d, lib, tx, in, out)
	case "current/inputs+outputs":
		p.id = coinTrack
		p.spend = calc("remove_if", in)
		p.previous = key("remove_key", "previous_txid", in)
		p.include = calc("create_if", out)
		p.number = key("create_key", "txid", out)
		p.value = calc("value", out)
		p.scriptAt = calc("script_start", out)
		p.scriptLen = calc("script_length", out)
		p.allowed = calc("can_spend", []int{rvAge, rvReward})
		p.balanced = calc("balanced", []int{rvSpent, rvCreated})
	default:
		return nil, errors.New("choose a supported combination of rows and storage")
	}
	if problem != nil {
		return nil, problem
	}
	for k := range d.Fields {
		if !used[k] {
			return nil, fmt.Errorf("unused output %s", k)
		}
	}
	return p, nil
}

type indexRows struct {
	tableexpr.Row
	program *indexProgram
}

func beginIndex(b *blockView, program *indexProgram) *indexRows {
	r := &indexRows{program: program}
	r.Raw = b.verifiedRaw
	r.V[rvHeight] = uint64(b.Height)
	r.V[rvHeader] = uint64(wireFunctions.headerBytes)
	r.V[rvTransactions] = b.TransactionCount
	return r
}
func (r *indexRows) tx(t *transactionView) {
	v := &r.V
	v[rvTxIndex], v[rvTxStart] = uint64(t.Index), uint64(t.wireOffset)
	v[rvInCount], v[rvOutCount], v[rvInputBytes] = uint64(len(t.Inputs)), uint64(len(t.Outputs)), uint64(t.inputsBytes)
	v[rvCoinbase], v[rvHasWitness] = 0, 0
	if t.Coinbase {
		v[rvCoinbase] = 1
	}
	if t.Segwit {
		v[rvHasWitness] = 1
	}
	v[rvPriorInput], v[rvPriorOutput] = 0, 0
}
func (r *indexRows) input(i int, in *inputView) {
	r.V[rvInput] = uint64(i)
	r.V[rvPrevNumber] = uint64(in.PrevVout)
}
func (r *indexRows) output(i int, out *outputView) {
	v := &r.V
	v[rvOutput], v[rvAmount], v[rvScriptAt], v[rvScriptLength] = uint64(i), out.ValueSats, uint64(out.scriptOffset), uint64(len(out.ScriptPubKey)/2)
	v[rvFirst] = 0
	if v[rvScriptLength] > 0 {
		if v[rvScriptAt] >= uint64(len(r.Raw)) {
			r.Err = tableexpr.ErrBounds
			return
		}
		v[rvFirst] = uint64(r.Raw[out.scriptOffset])
	}
}
func (r *indexRows) uint32(fn tableexpr.Formula) (uint32, error) {
	n := fn(&r.Row)
	if r.Err != nil || n > math.MaxUint32 {
		return 0, tableexpr.ErrBounds
	}
	return uint32(n), nil
}
func (r *indexRows) position(data []byte, verified, size int, pinned bool) ([]byte, error) {
	n := r.program.start(&r.Row)
	if r.Err != nil {
		return nil, r.Err
	}
	if !pinned && (verified < 81 || size <= 0 || n < uint64(verified) || n-uint64(verified) >= uint64(size)) {
		return nil, errors.New("the position formula must return a byte inside its own row")
	}
	if n < 81 || n >= uint64(len(r.Raw)) || pinned && int(n) != verified {
		return nil, errLocatorDamage
	}
	return addLocator(data, int(n)), nil
}
