package main

// Typed ordered interpreter shared by declared native/custom state contracts.
// The host supplies source, storage and publication authority. Standalone
// experimental array/resume helpers do not establish chain/consensus authority.
import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const recipeOrderedProfile = "gateway-ordered-experimental-v2"
const recipeOrderedStreamProfile = "gateway-ordered-typed-stream-v1"
const recipeOrderedMaxEvents = 50000
const recipeOrderedMaxWork = 1000000
const recipeOrderedMaxDepth = 32
const recipeOrderedMaxRange = 4096

// A bounded control tree can compose protocol stages without expanding a
// single sequential scope. Per-scope, depth, definition and event-work limits
// remain separate; the legacy scalar instruction limit is unchanged.
const recipeOrderedMaxInstructions = 1024

type recipeOrderedValue struct {
	Kind string `json:"kind"`
	Text string `json:"text,omitempty"`
	Uint uint64 `json:"-"`
	Bool bool   `json:"bool,omitempty"`
	// A machine-local provenance stamp occupies existing alignment padding.
	// It is never serialized and cannot identify values from another machine.
	streamSeal uint32
	Bytes      []byte                        `json:"bytes,omitempty"`
	Object     map[string]recipeOrderedValue `json:"object,omitempty"`
	Ranges     recipeOrderedRanges           `json:"ranges,omitempty"`
	List       []recipeOrderedValue          `json:"list,omitempty"`
}

// Decimal strings preserve integers through JavaScript and other JSON clients.
func (v recipeOrderedValue) MarshalJSON() ([]byte, error) {
	if err := recipeOrderedCheck(v, 0); err != nil {
		return nil, err
	}
	type wire struct {
		Kind   string                         `json:"kind"`
		Text   string                         `json:"text,omitempty"`
		Uint   *string                        `json:"uint,omitempty"`
		Bool   bool                           `json:"bool,omitempty"`
		Bytes  []byte                         `json:"bytes,omitempty"`
		Object *map[string]recipeOrderedValue `json:"object,omitempty"`
		Ranges *recipeOrderedRanges           `json:"ranges,omitempty"`
		List   *[]recipeOrderedValue          `json:"list,omitempty"`
	}
	w := wire{Kind: v.Kind, Text: v.Text, Bool: v.Bool, Bytes: v.Bytes}
	if v.Kind == "object" {
		w.Object = &v.Object
	}
	if v.Kind == "ranges" {
		w.Ranges = &v.Ranges
	}
	if v.Kind == "list" {
		w.List = &v.List
	}
	if v.Kind == "uint" {
		n := strconv.FormatUint(v.Uint, 10)
		w.Uint = &n
	}
	return json.Marshal(w)
}

func (v *recipeOrderedValue) UnmarshalJSON(data []byte) error {
	type wire struct {
		Kind   string                        `json:"kind"`
		Text   string                        `json:"text,omitempty"`
		Uint   *string                       `json:"uint,omitempty"`
		Bool   bool                          `json:"bool,omitempty"`
		Bytes  []byte                        `json:"bytes,omitempty"`
		Object map[string]recipeOrderedValue `json:"object,omitempty"`
		Ranges recipeOrderedRanges           `json:"ranges,omitempty"`
		List   []recipeOrderedValue          `json:"list,omitempty"`
	}
	var w wire
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	if (w.Kind == "uint") != (w.Uint != nil) {
		return fmt.Errorf("invalid ordered integer representation")
	}
	var n uint64
	if w.Uint != nil {
		var err error
		n, err = strconv.ParseUint(*w.Uint, 10, 64)
		if err != nil || strconv.FormatUint(n, 10) != *w.Uint {
			return fmt.Errorf("invalid ordered integer representation")
		}
	}
	*v = recipeOrderedValue{Kind: w.Kind, Text: w.Text, Uint: n, Bool: w.Bool, Bytes: w.Bytes, Object: w.Object, Ranges: w.Ranges, List: w.List}
	return recipeOrderedCheck(*v, 0)
}

type recipeOrderedExpr struct {
	Literal          *recipeOrderedValue
	Var, Field, Call string
	Args             []recipeOrderedExpr
	Object           map[string]recipeOrderedExpr
}
type recipeOrderedInstruction struct {
	Op, Name, Table string
	Kind            string `json:",omitempty"`
	As              string `json:",omitempty"`
	Expr, Key       recipeOrderedExpr
	Body, Else      []recipeOrderedInstruction
}
type recipeOrderedProgram struct {
	Steps            []recipeOrderedInstruction
	ExecutionProfile string `json:",omitempty"`
}
type recipeOrderedMachine struct {
	ctx                 context.Context
	state               *recipeStateTxn
	orderedState        recipeOrderedState
	events              []map[string]recipeOrderedValue
	event               map[string]recipeOrderedValue
	vars                map[string]recipeOrderedValue
	work                int
	maxWork             int  // Optional host cap; zero preserves the installed profile limit.
	remainingWork       *int // Optional shared host ledger, including across blocks/events.
	remainingValueBytes *int // Optional cumulative intermediate-value admission ledger.
	source              func(func(map[string]recipeOrderedValue) error) error
	emit                func(string, string, recipeOrderedValue) error
	streaming           bool
	unboundedEmits      bool
	executionProfile    string
	streamState         *recipeStreamingState
}

func rovText(v string) recipeOrderedValue { return recipeOrderedValue{Kind: "text", Text: v} }
func rovUint(v uint64) recipeOrderedValue { return recipeOrderedValue{Kind: "uint", Uint: v} }
func rovBool(v bool) recipeOrderedValue   { return recipeOrderedValue{Kind: "bool", Bool: v} }
func rovBytes(v []byte) recipeOrderedValue {
	return recipeOrderedValue{Kind: "bytes", Bytes: append([]byte(nil), v...)}
}
func roLit(v recipeOrderedValue) recipeOrderedExpr { return recipeOrderedExpr{Literal: &v} }
func roVar(v string) recipeOrderedExpr             { return recipeOrderedExpr{Var: v} }
func roField(v string) recipeOrderedExpr           { return recipeOrderedExpr{Field: v} }
func roCall(name string, args ...recipeOrderedExpr) recipeOrderedExpr {
	return recipeOrderedExpr{Call: name, Args: args}
}
func (m *recipeOrderedMachine) tick(depth int) error {
	if err := m.ctx.Err(); err != nil {
		return err
	}
	if err := m.chargeHostWork(1); err != nil {
		return err
	}
	m.work++
	if depth > recipeOrderedMaxDepth || m.work > m.workLimit() {
		return errRecipeStateBudget
	}
	return nil
}

func (m *recipeOrderedMachine) chargeHostWork(n int) error {
	if m.remainingWork != nil {
		if n < 0 || n > *m.remainingWork {
			return errRecipeStateBudget
		}
		*m.remainingWork -= n
	}
	return nil
}
func recipeOrderedCheck(v recipeOrderedValue, depth int) error {
	remaining := recipeOrderedMaxWork
	return recipeOrderedCheckWork(v, depth, &remaining)
}
func recipeOrderedCheckWork(v recipeOrderedValue, depth int, remaining *int) error {
	return recipeOrderedCheckVisit(v, depth, remaining, nil)
}

// A nil visitor preserves the existing native value-validation contract. New
// collection primitives supply a visitor to charge recursive validation work
// against their event budget and to observe cancellation during traversal.
func recipeOrderedCheckVisit(v recipeOrderedValue, depth int, remaining *int, visit func(recipeOrderedValue) error) error {
	if visit != nil {
		if err := visit(v); err != nil {
			return err
		}
	}
	*remaining--
	if *remaining < 0 {
		return errRecipeStateBudget
	}
	if depth > recipeOrderedMaxDepth {
		return errRecipeStateBudget
	}
	if v.Kind != "text" && v.Text != "" || v.Kind != "uint" && v.Uint != 0 || v.Kind != "bool" && v.Bool || v.Kind != "bytes" && len(v.Bytes) != 0 {
		return fmt.Errorf("mixed ordered value types")
	}
	if v.Kind != "ranges" && v.Ranges != nil || v.Kind != "object" && v.Object != nil || v.Kind != "list" && v.List != nil {
		return fmt.Errorf("mixed ordered value types")
	}
	switch v.Kind {
	case "list":
		if v.List == nil {
			return fmt.Errorf("invalid ordered list")
		}
		for _, item := range v.List {
			if err := recipeOrderedCheckVisit(item, depth+1, remaining, visit); err != nil {
				return err
			}
		}
	case "missing", "text", "uint", "bool", "bytes":
		if v.Object != nil {
			return fmt.Errorf("invalid ordered value")
		}
		if v.Kind == "text" && !utf8.ValidString(v.Text) {
			return fmt.Errorf("invalid ordered text")
		}
	case "object":
		if v.Object == nil || len(v.Object) > 64 {
			return fmt.Errorf("invalid ordered object")
		}
		for name, x := range v.Object {
			if visit != nil {
				if err := visit(rovText(name)); err != nil {
					return err
				}
			}
			if !utf8.ValidString(name) {
				return fmt.Errorf("invalid ordered field name")
			}
			if err := recipeOrderedCheckVisit(x, depth+1, remaining, visit); err != nil {
				return err
			}
		}
	case "ranges":
		if v.Ranges == nil {
			return fmt.Errorf("invalid ordered ranges")
		}
		// Fragmentation can predate this block by years. It is not an AST
		// expansion and cannot be limited by the expression-node budget.
		supply := theoreticalSatSupply()
		for _, r := range v.Ranges {
			if visit != nil {
				if err := visit(rovUint(0)); err != nil {
					return err
				}
			}
			if r.Start >= r.End || r.End > supply {
				return fmt.Errorf("invalid ordered sat interval")
			}
		}
	default:
		return fmt.Errorf("invalid ordered value type")
	}
	return nil
}
func (m *recipeOrderedMachine) eval(e recipeOrderedExpr, depth int) (outValue recipeOrderedValue, outErr error) {
	if m.remainingValueBytes != nil {
		defer func() {
			if outErr == nil {
				if err := m.ctx.Err(); err != nil {
					outErr = err
					return
				}
				outErr = recipeResumeValueBudget(outValue, 0, m.remainingValueBytes)
			}
		}()
	}
	if err := m.tick(depth); err != nil {
		return recipeOrderedValue{}, err
	}
	forms := 0
	if e.Literal != nil {
		forms++
	}
	if e.Var != "" {
		forms++
	}
	if e.Field != "" {
		forms++
	}
	if e.Call != "" {
		forms++
	}
	if e.Object != nil {
		forms++
	}
	if forms != 1 {
		return recipeOrderedValue{}, fmt.Errorf("invalid ordered expression")
	}
	if e.Literal != nil {
		v := *e.Literal
		if err := m.valueCheck(v, depth); err != nil {
			return recipeOrderedValue{}, err
		}
		return v, nil
	}
	if e.Var != "" {
		v, ok := m.vars[e.Var]
		if !ok {
			return recipeOrderedValue{}, fmt.Errorf("ordered variable unavailable: %s", e.Var)
		}
		return v, nil
	}
	if e.Field != "" {
		v, ok := m.event[e.Field]
		if !ok {
			return recipeOrderedValue{}, fmt.Errorf("ordered source field unavailable: %s", e.Field)
		}
		return v, nil
	}
	if e.Object != nil {
		obj := map[string]recipeOrderedValue{}
		for k, x := range e.Object {
			v, err := m.eval(x, depth+1)
			if err != nil {
				return recipeOrderedValue{}, err
			}
			if v.Kind == "missing" {
				return recipeOrderedValue{}, fmt.Errorf("missing ordered object field")
			}
			obj[k] = v
		}
		return recipeOrderedValue{Kind: "object", Object: obj}, nil
	}
	// Current narrow operators take at most three arguments. Keep their
	// temporary values on this evaluation frame rather than allocating for
	// every arithmetic or field-access expression in a large block.
	var localArgs [3]recipeOrderedValue
	args := localArgs[:0]
	if len(e.Args) > len(localArgs) {
		args = make([]recipeOrderedValue, 0, len(e.Args))
	}
	for _, x := range e.Args {
		v, err := m.eval(x, depth+1)
		if err != nil {
			return recipeOrderedValue{}, err
		}
		args = append(args, v)
	}
	fail := func() (recipeOrderedValue, error) {
		return recipeOrderedValue{}, fmt.Errorf("invalid arguments to ordered function %s", e.Call)
	}
	if m.streamingV2() {
		if err := m.streamLegacyCallWork(e.Call, args); err != nil {
			return recipeOrderedValue{}, err
		}
	}
	if value, handled, err := m.rangeCall(e.Call, args); handled {
		return value, err
	}
	if value, handled, err := m.listCall(e.Call, args); handled {
		return value, err
	}
	if value, handled, err := m.protocolCall(e.Call, args); handled {
		return value, err
	}
	switch e.Call {
	case "text_concat", "bytes_length", "bytes_ascii", "bytes_slice", "bytes_concat", "bytes_equal", "bytes_find", "bytes_find_fold_ascii", "decimal_parse", "decimal_format", "media_type", "inscription_ref":
		return recipeOrderedTextCall(m.ctx, e.Call, args)
	case "eq":
		if len(args) != 2 || args[0].Kind != args[1].Kind {
			return fail()
		}
		switch args[0].Kind {
		case "text":
			return rovBool(args[0].Text == args[1].Text), nil
		case "uint":
			return rovBool(args[0].Uint == args[1].Uint), nil
		case "bool":
			return rovBool(args[0].Bool == args[1].Bool), nil
		default:
			return fail()
		}
	case "not":
		if len(args) != 1 || args[0].Kind != "bool" {
			return fail()
		}
		return rovBool(!args[0].Bool), nil
	case "present":
		if len(args) != 1 {
			return fail()
		}
		return rovBool(args[0].Kind != "missing"), nil
	case "add_uint", "sub_uint":
		if len(args) != 2 || args[0].Kind != "uint" || args[1].Kind != "uint" {
			return fail()
		}
		if e.Call == "add_uint" {
			n, err := addUint64(args[0].Uint, args[1].Uint)
			return rovUint(n), err
		}
		if args[1].Uint > args[0].Uint {
			return recipeOrderedValue{}, fmt.Errorf("unsigned subtraction underflow")
		}
		return rovUint(args[0].Uint - args[1].Uint), nil
	case "add_money", "sub_money":
		if len(args) != 2 || args[0].Kind != "uint" || args[1].Kind != "uint" {
			return fail()
		}
		var n uint64
		var err error
		if e.Call == "add_money" {
			n, err = recipeBitcoinMoneyAdd(args[0].Uint, args[1].Uint)
		} else {
			n, err = recipeBitcoinMoneySubtract(args[0].Uint, args[1].Uint)
		}
		return rovUint(n), err
	case "less_equal":
		if len(args) != 2 || args[0].Kind != "uint" || args[1].Kind != "uint" {
			return fail()
		}
		return rovBool(args[0].Uint <= args[1].Uint), nil
	case "outpoint":
		if len(args) != 2 || args[0].Kind != "text" || args[1].Kind != "uint" || args[1].Uint > uint64(^uint32(0)) {
			return fail()
		}
		s, err := recipeBitcoinOutpoint(args[0].Text, uint32(args[1].Uint))
		return rovText(s), err
	case "output_ref", "input_ref":
		if len(args) != 3 || args[0].Kind != "uint" || args[1].Kind != "uint" || args[2].Kind != "uint" || args[0].Uint > uint64(^uint64(0)>>1) || args[1].Uint > uint64(^uint32(0)) || args[2].Uint > uint64(^uint32(0)) {
			return fail()
		}
		if e.Call == "input_ref" {
			return rovText(inputCoordinate(int(args[2].Uint), int(args[1].Uint), int64(args[0].Uint))), nil
		}
		return rovText(outputCoordinate(int(args[2].Uint), int(args[1].Uint), int64(args[0].Uint))), nil
	case "destination", "payment_destination":
		if len(args) != 1 || args[0].Kind != "bytes" {
			return fail()
		}
		// This classifies the exact locking script; a public key is not
		// interchangeable with its P2PKH address or another SEC encoding.
		var kind, destination string
		if e.Call == "payment_destination" {
			kind, destination = describeScript(args[0].Bytes)
		} else {
			kind, destination = describeDestinationScript(args[0].Bytes)
		}
		return recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{
			"kind": rovText(kind), "destination": rovText(destination),
			"supported": rovBool(destination != ""),
		}}, nil
	case "retains":
		if len(args) != 2 || args[0].Kind != "uint" || args[0].Uint > uint64(^uint64(0)>>1) || args[1].Kind != "bytes" {
			return fail()
		}
		b, err := recipeBitcoinRetainsOutput(int64(args[0].Uint), args[1].Bytes)
		return rovBool(b), err
	case "bip30_exception":
		if len(args) != 3 || args[0].Kind != "uint" || args[0].Uint > uint64(^uint64(0)>>1) || args[1].Kind != "text" || args[2].Kind != "bool" {
			return fail()
		}
		allowed, err := recipeBitcoinBIP30Exception(recipeBitcoinMainnet, int64(args[0].Uint), args[1].Text, args[2].Bool)
		return rovBool(allowed), err
	case "get":
		if len(args) != 2 || args[0].Kind != "object" || args[1].Kind != "text" {
			return fail()
		}
		v, ok := args[0].Object[args[1].Text]
		if !ok {
			return recipeOrderedValue{}, fmt.Errorf("ordered object field missing")
		}
		return v, nil
	}
	return fail()
}
func (m *recipeOrderedMachine) exec(steps []recipeOrderedInstruction, depth int) (err error) {
	if depth == 0 && m.streamingV2() {
		defer func() {
			if err == nil {
				err = m.streamBoundary()
			}
			if m.streamState != nil {
				m.streamState.builders = map[string]*recipeStreamBuilder{}
			}
		}()
	}
	for i := range steps {
		// Instructions are immutable during execution. Keep the streaming
		// callback's reference on the admitted program rather than making the
		// large range-variable copy escape for every executed instruction.
		s := &steps[i]
		if err := m.tick(depth); err != nil {
			return err
		}
		switch s.Op {
		case "builder_begin", "builder_add", "builder_freeze", "builder_drop":
			if err := m.execBuilder(s, depth); err != nil {
				return err
			}
		case "for_script_tokens":
			if err := m.execScriptTokens(s, depth); err != nil {
				return err
			}
		case "for_events":
			prior := m.event
			if m.source != nil {
				if m.streaming {
					return fmt.Errorf("nested iteration over a streaming source is not supported")
				}
				m.streaming = true
				err := m.source(func(event map[string]recipeOrderedValue) error {
					// The old profile bounds work per event. The explicit v2
					// profile retains its cumulative complete-unit work ledger.
					if !m.streamingV2() {
						m.work = 0
					}
					m.event = event
					if err := m.tick(depth + 1); err != nil {
						return err
					}
					if err := m.exec(s.Body, depth+1); err != nil {
						return err
					}
					if m.streamingV2() {
						return m.streamBoundary()
					}
					return nil
				})
				m.streaming = false
				m.event = prior
				if err != nil {
					return err
				}
				continue
			}
			for _, event := range m.events {
				if err := m.tick(depth + 1); err != nil {
					return err
				}
				m.event = event
				if err := m.exec(s.Body, depth+1); err != nil {
					return err
				}
				if m.streamingV2() {
					if err := m.streamBoundary(); err != nil {
						return err
					}
				}
			}
			m.event = prior
		case "for_range":
			if s.Name == "" {
				return fmt.Errorf("ordered range variable required")
			}
			count, err := m.eval(s.Expr, depth+1)
			if err != nil {
				return err
			}
			if count.Kind != "uint" {
				return fmt.Errorf("ordered range requires unsigned count")
			}
			if count.Uint > recipeOrderedMaxRange {
				return errRecipeStateBudget
			}
			prior, existed := m.vars[s.Name]
			for i := uint64(0); i < count.Uint; i++ {
				if err = m.tick(depth + 1); err != nil {
					return err
				}
				m.vars[s.Name] = rovUint(i)
				if err = m.exec(s.Body, depth+1); err != nil {
					return err
				}
			}
			if existed {
				m.vars[s.Name] = prior
			} else {
				delete(m.vars, s.Name)
			}
		case "for_each":
			if s.Name == "" {
				return fmt.Errorf("list iteration variable required")
			}
			values, err := m.eval(s.Expr, depth+1)
			if err != nil {
				return err
			}
			if values.Kind != "list" || values.List == nil {
				return fmt.Errorf("list iteration requires a typed list")
			}
			prior, existed := m.vars[s.Name]
			for i, value := range values.List {
				if err = m.tick(depth + 1); err != nil {
					return err
				}
				m.vars[s.Name] = recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{"index": rovUint(uint64(i)), "value": value}}
				if err = m.exec(s.Body, depth+1); err != nil {
					return err
				}
			}
			if existed {
				m.vars[s.Name] = prior
			} else {
				delete(m.vars, s.Name)
			}
		case "let":
			if s.Name == "" {
				return fmt.Errorf("missing ordered variable")
			}
			v, err := m.eval(s.Expr, depth+1)
			if err != nil {
				return err
			}
			m.vars[s.Name] = v
		case "if", "require":
			v, err := m.eval(s.Expr, depth+1)
			if err != nil {
				return err
			}
			if v.Kind != "bool" {
				return fmt.Errorf("ordered condition is not boolean")
			}
			if s.Op == "require" {
				if !v.Bool {
					return fmt.Errorf("ordered assertion failed: %s", s.Name)
				}
			} else if v.Bool {
				if err = m.exec(s.Body, depth+1); err != nil {
					return err
				}
			} else if err = m.exec(s.Else, depth+1); err != nil {
				return err
			}
		case "emit":
			if m.emit == nil || s.Table == "" || strings.HasPrefix(s.Table, "__gateway_") {
				return fmt.Errorf("ordered output sink is unavailable")
			}
			key, err := m.eval(s.Key, depth+1)
			if err != nil {
				return err
			}
			value, err := m.eval(s.Expr, depth+1)
			if err != nil {
				return err
			}
			if key.Kind != "text" || key.Text == "" || value.Kind == "missing" {
				return fmt.Errorf("invalid ordered output row")
			}
			if !m.unboundedEmits {
				if err = recipeStateCheckKey(recipeStateKey{Table: s.Table, Key: key.Text}); err != nil {
					return err
				}
			}
			if err = m.valueCheck(value, 0); err != nil {
				return err
			}
			remaining := recipeStateHardValueBytes
			if !m.unboundedEmits {
				err = recipeResumeValueBudget(value, 0, &remaining)
			}
			if err != nil {
				return err
			}
			if err = m.emit(s.Table, key.Text, value); err != nil {
				return err
			}
		case "read", "put", "delete":
			key, err := m.eval(s.Key, depth+1)
			if err != nil {
				return err
			}
			if key.Kind != "text" || s.Table == "" || strings.HasPrefix(s.Table, "__gateway_") {
				return fmt.Errorf("invalid ordered state key")
			}
			k := recipeStateKey{Table: s.Table, Key: key.Text}
			if err := recipeStateCheckKey(k); err != nil {
				return err
			}
			state := m.orderedState
			if state == nil {
				state = recipeOrderedJSONState{m.state}
			}
			switch s.Op {
			case "read":
				if s.Name == "" {
					return fmt.Errorf("missing read variable")
				}
				v, e := state.ReadOrdered(m.ctx, k)
				if e != nil {
					return e
				}
				if e = m.valueCheck(v, 0); e != nil {
					return e
				}
				m.vars[s.Name] = v
			case "put":
				v, e := m.eval(s.Expr, depth+1)
				if e != nil {
					return e
				}
				if v.Kind == "missing" {
					return fmt.Errorf("cannot store missing ordered value")
				}
				if e = m.valueCheck(v, 0); e != nil {
					return e
				}
				if e = state.PutOrdered(m.ctx, k, v); e != nil {
					return e
				}
			case "delete":
				if e := state.DeleteOrdered(m.ctx, k); e != nil {
					return e
				}
			}
		default:
			return fmt.Errorf("unsupported ordered instruction: %s", s.Op)
		}
	}
	return nil
}
func recipeOrderedExecute(ctx context.Context, p recipeOrderedProgram, tx *recipeStateTxn, events []map[string]recipeOrderedValue) (err error) {
	if tx != nil {
		defer func() {
			if err != nil {
				tx.Abort()
			}
		}()
	}
	if ctx == nil || tx == nil || len(events) > recipeOrderedMaxEvents {
		return errRecipeStateBudget
	}
	m := recipeOrderedMachine{ctx: ctx, state: tx, events: events, vars: map[string]recipeOrderedValue{}, executionProfile: p.ExecutionProfile}
	return m.exec(p.Steps, 0)
}

// A streaming host authenticates and bounds its complete source before any
// publication. Outputs are private proposals; an error aborts the state stage.
// The sink borrows immutable values and must copy anything it retains.
func recipeOrderedExecuteStream(ctx context.Context, p recipeOrderedProgram, tx *recipeStateTxn, source func(func(map[string]recipeOrderedValue) error) error, emit func(string, string, recipeOrderedValue) error) (err error) {
	if tx == nil {
		return fmt.Errorf("ordered state transaction required")
	}
	return recipeOrderedExecuteStateStream(ctx, p, recipeOrderedJSONState{tx}, source, emit)
}

func recipeOrderedExecuteStateStream(ctx context.Context, p recipeOrderedProgram, state recipeOrderedState, source func(func(map[string]recipeOrderedValue) error) error, emit func(string, string, recipeOrderedValue) error) (err error) {
	if state != nil {
		defer func() {
			if err != nil {
				state.AbortOrdered()
			}
		}()
	}
	if ctx == nil || state == nil || source == nil {
		return fmt.Errorf("ordered stream context, transaction and source required")
	}
	if err := recipeOrderedProgramValidate(p, true); err != nil {
		return err
	}
	m := recipeOrderedMachine{ctx: ctx, orderedState: state, vars: map[string]recipeOrderedValue{}, source: source, emit: emit, executionProfile: p.ExecutionProfile}
	if policy, ok := state.(interface{ unboundedOrderedEmits() bool }); ok {
		m.unboundedEmits = policy.unboundedOrderedEmits()
	}
	return m.exec(p.Steps, 0)
}

// Typed source construction preserves block and transaction order but does not
// assert selected-chain authority. Host must validate the full block and fence
// publication; malformed structures fail before the first program instruction.
func recipeOrderedBitcoinEvents(ctx context.Context, b blockView) ([]map[string]recipeOrderedValue, error) {
	if ctx == nil {
		return nil, fmt.Errorf("ordered source context required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if b.Height < 0 || !validHash(b.Hash) || b.Hash != strings.ToLower(b.Hash) || !integrityVerified(b) || !b.Verification.HeaderChainMatch && !b.Verification.ConsensusValidated || len(b.Transactions) == 0 || b.TransactionCount != uint64(len(b.Transactions)) || !b.Transactions[0].Coinbase {
		return nil, fmt.Errorf("incomplete ordered Bitcoin block")
	}
	if b.Height == 0 && (b.Hash != genesisHashDisplay || len(b.Transactions) != 1) {
		return nil, fmt.Errorf("invalid genesis block")
	}
	events := make([]map[string]recipeOrderedValue, 0)
	var scriptBytes int
	emit := func(v map[string]recipeOrderedValue) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(events) >= recipeOrderedMaxEvents {
			return errRecipeStateBudget
		}
		events = append(events, v)
		return nil
	}
	for ti, tx := range b.Transactions {
		if tx.Index != ti || !validHash(tx.TxID) || tx.TxID != strings.ToLower(tx.TxID) || tx.Coinbase != (ti == 0) || len(tx.Inputs) == 0 || len(tx.Outputs) == 0 {
			return nil, fmt.Errorf("invalid ordered transaction")
		}
		if ti == 0 && (len(tx.Inputs) != 1 || !tx.Inputs[0].Coinbase || tx.Inputs[0].N != 0) {
			return nil, fmt.Errorf("invalid ordered coinbase")
		}
		common := func(kind string) map[string]recipeOrderedValue {
			return map[string]recipeOrderedValue{"kind": rovText(kind), "height": rovUint(uint64(b.Height)), "block": rovText(b.Hash), "txid": rovText(tx.TxID), "tx_index": rovUint(uint64(ti)), "coinbase": rovBool(ti == 0), "output_count": rovUint(uint64(len(tx.Outputs)))}
		}
		if err := emit(common("tx_begin")); err != nil {
			return nil, err
		}
		if ti > 0 {
			for i, in := range tx.Inputs {
				if in.N != i || in.Coinbase || !validHash(in.PrevTxID) || in.PrevTxID != strings.ToLower(in.PrevTxID) {
					return nil, fmt.Errorf("invalid ordered input")
				}
				e := common("input")
				e["prev_txid"] = rovText(in.PrevTxID)
				e["prev_vout"] = rovUint(uint64(in.PrevVout))
				if err := emit(e); err != nil {
					return nil, err
				}
			}
		}
		if err := emit(common("outputs_begin")); err != nil {
			return nil, err
		}
		for i, out := range tx.Outputs {
			if out.N != i {
				return nil, fmt.Errorf("invalid ordered output")
			}
			if len(out.ScriptPubKey)%2 != 0 || len(out.ScriptPubKey)/2 > 4_000_000-scriptBytes {
				return nil, errRecipeStateBudget
			}
			scriptBytes += len(out.ScriptPubKey) / 2
			script, err := hex.DecodeString(out.ScriptPubKey)
			if err != nil || out.ScriptPubKey != strings.ToLower(out.ScriptPubKey) {
				return nil, fmt.Errorf("invalid ordered script")
			}
			e := common("output")
			e["vout"] = rovUint(uint64(i))
			e["value"] = rovUint(out.ValueSats)
			e["script"] = rovBytes(script)
			if err = emit(e); err != nil {
				return nil, err
			}
		}
		if err := emit(common("tx_end")); err != nil {
			return nil, err
		}
	}
	return events, nil
}

// This composes generic state and bounded iteration operations. A mainnet
// BIP30 exception stages old live outputs, consumes only retained replacements
// at matching vouts, and refuses a block leaving any displaced member unresolved.
func recipeOrderedUTXOExample() recipeOrderedProgram {
	event := func(k string) recipeOrderedExpr { return roCall("eq", roField("kind"), roLit(rovText(k))) }
	let := func(name string, x recipeOrderedExpr) recipeOrderedInstruction {
		return recipeOrderedInstruction{Op: "let", Name: name, Expr: x}
	}
	read := func(name, table string, key recipeOrderedExpr) recipeOrderedInstruction {
		return recipeOrderedInstruction{Op: "read", Name: name, Table: table, Key: key}
	}
	put := func(table string, key, value recipeOrderedExpr) recipeOrderedInstruction {
		return recipeOrderedInstruction{Op: "put", Table: table, Key: key, Expr: value}
	}
	del := func(table string, key recipeOrderedExpr) recipeOrderedInstruction {
		return recipeOrderedInstruction{Op: "delete", Table: table, Key: key}
	}
	require := func(name string, x recipeOrderedExpr) recipeOrderedInstruction {
		return recipeOrderedInstruction{Op: "require", Name: name, Expr: x}
	}
	cond := func(x recipeOrderedExpr, body, otherwise []recipeOrderedInstruction) recipeOrderedInstruction {
		return recipeOrderedInstruction{Op: "if", Expr: x, Body: body, Else: otherwise}
	}
	get := func(variable, name string) recipeOrderedExpr {
		return roCall("get", roVar(variable), roLit(rovText(name)))
	}
	info := func(count, outputs recipeOrderedExpr) recipeOrderedExpr {
		return recipeOrderedExpr{Object: map[string]recipeOrderedExpr{"live": count, "outputs": outputs}}
	}
	zero, one := roLit(rovUint(0)), roLit(rovUint(1))
	input := []recipeOrderedInstruction{
		let("key", roCall("outpoint", roField("prev_txid"), roField("prev_vout"))),
		read("coin", "coins", roVar("key")), require("spend requires an existing coin", roCall("present", roVar("coin"))),
		require("coin txid matches outpoint", roCall("eq", get("coin", "txid"), roField("prev_txid"))), require("coin vout matches outpoint", roCall("eq", get("coin", "vout"), roField("prev_vout"))),
		let("inputs", roCall("add_money", roVar("inputs"), get("coin", "value"))), del("coins", roVar("key")),
		read("info", "counts", roField("prev_txid")), require("transaction count is present", roCall("present", roVar("info"))),
		let("count", roCall("sub_money", get("info", "live"), one)),
		cond(roCall("eq", roVar("count"), zero), []recipeOrderedInstruction{del("counts", roField("prev_txid"))}, []recipeOrderedInstruction{put("counts", roField("prev_txid"), info(roVar("count"), get("info", "outputs")))}),
	}
	displacement := []recipeOrderedInstruction{
		let("key", roCall("outpoint", roField("txid"), roVar("old_vout"))), read("old_coin", "coins", roVar("key")),
		cond(roCall("present", roVar("old_coin")), []recipeOrderedInstruction{
			require("old coin matches transaction", roCall("eq", get("old_coin", "txid"), roField("txid"))), require("old coin matches output index", roCall("eq", get("old_coin", "vout"), roVar("old_vout"))),
			read("slot", "displaced", roVar("key")), require("displacement slot empty", roCall("not", roCall("present", roVar("slot")))), put("displaced", roVar("key"), roVar("old_coin")), del("coins", roVar("key")),
		}, nil),
	}
	duplicate := []recipeOrderedInstruction{
		require("duplicate requires exact BIP30 exception coinbase", roCall("bip30_exception", roField("height"), roField("block"), roField("coinbase"))),
		let("remaining", get("info", "live")),
		{Op: "for_range", Name: "old_vout", Expr: get("info", "outputs"), Body: displacement},
		del("counts", roField("txid")),
	}
	coin := recipeOrderedExpr{Object: map[string]recipeOrderedExpr{"txid": roField("txid"), "vout": roField("vout"), "height": roField("height"), "block": roField("block"), "tx_index": roField("tx_index"), "coinbase": roField("coinbase"), "value": roField("value"), "script": roField("script")}}
	retained := []recipeOrderedInstruction{
		let("key", roCall("outpoint", roField("txid"), roField("vout"))),
		read("old_coin", "displaced", roVar("key")), cond(roCall("present", roVar("old_coin")), []recipeOrderedInstruction{del("displaced", roVar("key")), let("remaining", roCall("sub_money", roVar("remaining"), one))}, nil),
		read("existing", "coins", roVar("key")), require("new outpoint absent", roCall("not", roCall("present", roVar("existing")))), put("coins", roVar("key"), coin),
		read("info", "counts", roField("txid")), cond(roCall("present", roVar("info")), []recipeOrderedInstruction{let("count", get("info", "live"))}, []recipeOrderedInstruction{let("count", zero)}), let("count", roCall("add_money", roVar("count"), one)), put("counts", roField("txid"), info(roVar("count"), roField("output_count"))),
	}
	steps := []recipeOrderedInstruction{
		cond(event("tx_begin"), []recipeOrderedInstruction{let("inputs", zero), let("outputs", zero), let("remaining", zero)}, nil),
		cond(event("input"), input, nil),
		cond(event("outputs_begin"), []recipeOrderedInstruction{read("info", "counts", roField("txid")), cond(roCall("present", roVar("info")), duplicate, nil)}, nil),
		cond(event("output"), []recipeOrderedInstruction{let("outputs", roCall("add_money", roVar("outputs"), roField("value"))), cond(roCall("retains", roField("height"), roField("script")), retained, nil)}, nil),
		cond(event("tx_end"), []recipeOrderedInstruction{require("all displaced outputs must be replaced", roCall("eq", roVar("remaining"), zero)), cond(roField("coinbase"), nil, []recipeOrderedInstruction{require("outputs cannot exceed inputs", roCall("less_equal", roVar("outputs"), roVar("inputs")))})}, nil),
	}
	return recipeOrderedProgram{Steps: []recipeOrderedInstruction{{Op: "for_events", Body: steps}}}
}
