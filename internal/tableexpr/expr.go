// Package tableexpr compiles the bounded, unsigned-integer subset of Table
// formulas used for byte addresses and event rules. Definitions have no ambient
// capabilities: only the supplied row, checked raw bytes and pure functions.
// All syntax and expansion limits are enforced before the first block is read.
package tableexpr

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"math/bits"
	"strconv"
	"strings"
)

const Slots = 64

type Row struct {
	V   [Slots]uint64
	Raw []byte
	Err error
}
type Formula func(*Row) uint64
type fn struct {
	args []string
	body ast.Expr
}
type Library struct {
	defs      map[string]fn
	eventOnly bool
}

// EventsOnly rejects byte reads, including calls hidden inside helpers.
// Replaying a saved projection gives us ordered events, not a wire block.
func (lib *Library) EventsOnly() *Library { return &Library{defs: lib.defs, eventOnly: true} }

var ErrBounds = errors.New("index formula read outside the block or overflowed")

func truth(v bool) uint64 {
	if v {
		return 1
	}
	return 0
}
func invalid(r *Row) uint64 { r.Err = ErrBounds; return 0 }
func validIdent(s string) bool {
	if len(s) < 1 || len(s) > 48 {
		return false
	}
	for i, ch := range s {
		if !(ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' || ch == '_' || i > 0 && ch >= '0' && ch <= '9') {
			return false
		}
	}
	return true
}
func parse(s string) (ast.Expr, error) {
	if len(s) > 1024 || strings.TrimSpace(s) == "" || strings.Contains(s, "//") || strings.Contains(s, "/*") {
		return nil, errors.New("expected one expression of up to 1024 characters")
	}
	return parser.ParseExpr(s)
}
func New(lines []string) (*Library, error) {
	if len(lines) > 40 {
		return nil, errors.New("at most 40 functions per recipe")
	}
	lib := &Library{defs: make(map[string]fn)}
	for i, line := range lines {
		id, body, found := strings.Cut(line, "=")
		if !found || len(line) > 1300 {
			return nil, fmt.Errorf("function %d needs NAME(arguments) = formula", i+1)
		}
		sig, e := parse(strings.TrimSpace(id))
		if e != nil {
			return nil, e
		}
		call, ok := sig.(*ast.CallExpr)
		if !ok || len(call.Args) > 12 || call.Ellipsis.IsValid() {
			return nil, fmt.Errorf("check the parameters of function %d", i+1)
		}
		name, ok := call.Fun.(*ast.Ident)
		if !ok || !validIdent(name.Name) || special(name.Name) != 0 {
			return nil, fmt.Errorf("invalid or reserved function name in line %d", i+1)
		}
		if _, ok := lib.defs[name.Name]; ok {
			return nil, fmt.Errorf("duplicate function %s", name.Name)
		}
		exp, e := parse(strings.TrimSpace(body))
		if e != nil {
			return nil, fmt.Errorf("%s: %w", name.Name, e)
		}
		f := fn{body: exp}
		used := map[string]bool{}
		for _, a := range call.Args {
			p, ok := a.(*ast.Ident)
			if !ok || !validIdent(p.Name) || used[p.Name] {
				return nil, fmt.Errorf("invalid or duplicate parameter of %s", name.Name)
			}
			used[p.Name] = true
			f.args = append(f.args, p.Name)
		}
		lib.defs[name.Name] = f
	}
	// Reject unused invalid or recursive functions as well.
	for name, f := range lib.defs {
		vars := make(map[string]int)
		for i, v := range f.args {
			vars[v] = i
		}
		if _, e := lib.compile(f.body, vars); e != nil {
			return nil, fmt.Errorf("function %s: %w", name, e)
		}
	}
	return lib, nil
}
func (lib *Library) Compile(src string, vars map[string]int) (Formula, error) {
	exp, e := parse(src)
	if e != nil {
		return nil, e
	}
	return lib.compile(exp, vars)
}

type bind struct {
	read Formula
	cost int
}

func (lib *Library) compile(exp ast.Expr, vars map[string]int) (Formula, error) {
	env := make(map[string]bind, len(vars))
	for name, n := range vars {
		slot := n
		if slot < 0 || slot >= Slots {
			return nil, fmt.Errorf("row slot for %s is out of range", name)
		}
		env[name] = bind{func(r *Row) uint64 { return r.V[slot] }, 1}
	}
	c := compiler{lib: lib, budget: 512, active: make(map[string]bool)}
	b, e := c.build(exp, env, 0)
	if e != nil {
		return nil, e
	}
	return b.read, nil
}

type compiler struct {
	lib    *Library
	budget int
	active map[string]bool
}

func (c *compiler) build(x ast.Expr, env map[string]bind, depth int) (bind, error) {
	c.budget--
	if depth > 40 || c.budget < 0 {
		return bind{}, errors.New("formula too complex")
	}
	child := func(n ast.Expr) (bind, error) { return c.build(n, env, depth+1) }
	pack := func(f Formula, cost int) (bind, error) {
		if cost > 256 {
			return bind{}, errors.New("expanded formula is too large")
		}
		return bind{f, cost}, nil
	}
	switch v := x.(type) {
	case *ast.ParenExpr:
		return child(v.X)
	case *ast.BasicLit:
		if len(v.Value) > 1 && v.Value[0] == '0' && !strings.HasPrefix(v.Value, "0x") {
			return bind{}, errors.New("write integers in decimal without leading zeros or use 0x for hexadecimal")
		}
		n, e := strconv.ParseUint(v.Value, 0, 64)
		if e != nil || v.Kind != token.INT {
			return bind{}, errors.New("use a non-negative whole number")
		}
		return pack(func(*Row) uint64 { return n }, 1)
	case *ast.Ident:
		b, ok := env[v.Name]
		if !ok {
			return bind{}, fmt.Errorf("unknown field %s", v.Name)
		}
		return b, nil
	case *ast.UnaryExpr:
		if v.Op != token.NOT {
			return bind{}, errors.New("unsupported unary operation")
		}
		a, e := child(v.X)
		if e != nil {
			return bind{}, e
		}
		return pack(func(r *Row) uint64 { return truth(a.read(r) == 0) }, a.cost+1)
	case *ast.BinaryExpr:
		a, e := child(v.X)
		if e != nil {
			return bind{}, e
		}
		b, e := child(v.Y)
		if e != nil {
			return bind{}, e
		}
		eval := binary(v.Op, a.read, b.read)
		if eval == nil {
			return bind{}, errors.New("unsupported arithmetic or comparison")
		}
		return pack(eval, a.cost+b.cost+1)
	case *ast.CallExpr:
		name, ok := v.Fun.(*ast.Ident)
		if ok && c.lib.eventOnly && (name.Name == "BYTE" || name.Name == "LE" || name.Name == "COMPACT_SIZE") {
			return bind{}, errors.New("this state must replay from saved fields without raw bytes")
		}
		if !ok || v.Ellipsis.IsValid() || len(v.Args) > 12 {
			return bind{}, errors.New("use a named function")
		}
		fn := name.Name
		count := special(fn)
		f, user := c.lib.defs[fn]
		if user {
			count = len(f.args)
		} else if count == 0 {
			return bind{}, fmt.Errorf("unknown function %s", fn)
		}
		if len(v.Args) != count {
			return bind{}, fmt.Errorf("%s takes %d arguments", fn, count)
		}
		args := make([]bind, count)
		cost := 1
		for i, a := range v.Args {
			b, e := child(a)
			if e != nil {
				return bind{}, e
			}
			args[i] = b
			cost += b.cost
		}
		if !user {
			return pack(native(fn, args), cost)
		}
		if c.active[fn] {
			return bind{}, fmt.Errorf("recursive call to %s", fn)
		}
		inside := make(map[string]bind, count)
		for i, n := range f.args {
			inside[n] = args[i]
		}
		c.active[fn] = true
		ans, err := c.build(f.body, inside, depth+1)
		delete(c.active, fn)
		return ans, err
	}
	return bind{}, errors.New("only fields, integer arithmetic, comparisons and pure functions are allowed")
}

func binary(op token.Token, a, b Formula) Formula {
	switch op {
	case token.ADD:
		return func(r *Row) uint64 {
			x, carry := bits.Add64(a(r), b(r), 0)
			if carry != 0 {
				return invalid(r)
			}
			return x
		}
	case token.SUB:
		return func(r *Row) uint64 {
			x, borrow := bits.Sub64(a(r), b(r), 0)
			if borrow != 0 {
				return invalid(r)
			}
			return x
		}
	case token.MUL:
		return func(r *Row) uint64 {
			hi, x := bits.Mul64(a(r), b(r))
			if hi != 0 {
				return invalid(r)
			}
			return x
		}
	case token.QUO:
		return func(r *Row) uint64 {
			x, y := a(r), b(r)
			if y == 0 {
				return invalid(r)
			}
			return x / y
		}
	case token.REM:
		return func(r *Row) uint64 {
			x, y := a(r), b(r)
			if y == 0 {
				return invalid(r)
			}
			return x % y
		}
	case token.EQL:
		return func(r *Row) uint64 { return truth(a(r) == b(r)) }
	case token.NEQ:
		return func(r *Row) uint64 { return truth(a(r) != b(r)) }
	case token.GEQ:
		return func(r *Row) uint64 { return truth(a(r) >= b(r)) }
	case token.GTR:
		return func(r *Row) uint64 { return truth(a(r) > b(r)) }
	case token.LEQ:
		return func(r *Row) uint64 { return truth(a(r) <= b(r)) }
	case token.LSS:
		return func(r *Row) uint64 { return truth(a(r) < b(r)) }
	case token.LAND:
		return func(r *Row) uint64 { return truth(a(r) != 0 && b(r) != 0) }
	case token.LOR:
		return func(r *Row) uint64 { return truth(a(r) != 0 || b(r) != 0) }
	}
	return nil
}
func special(name string) int {
	switch name {
	case "IF":
		return 3
	case "LE", "AND", "OR":
		return 2
	case "BYTE", "NOT", "COMPACT_SIZE_LEN", "COMPACT_SIZE":
		return 1
	}
	return 0
}
func native(name string, args []bind) Formula {
	a := args[0].read
	switch name {
	case "IF":
		yes, no := args[1].read, args[2].read
		return func(r *Row) uint64 {
			if a(r) != 0 {
				return yes(r)
			}
			return no(r)
		}
	case "AND":
		return binary(token.LAND, a, args[1].read)
	case "OR":
		return binary(token.LOR, a, args[1].read)
	case "NOT":
		return func(r *Row) uint64 { return truth(a(r) == 0) }
	case "COMPACT_SIZE_LEN":
		return func(r *Row) uint64 {
			n := a(r)
			switch {
			case n < 253:
				return 1
			case n <= math.MaxUint16:
				return 3
			case n <= math.MaxUint32:
				return 5
			default:
				return 9
			}
		}
	case "COMPACT_SIZE":
		return func(r *Row) uint64 {
			at := a(r)
			if at >= uint64(len(r.Raw)) {
				return invalid(r)
			}
			tag := r.Raw[at]
			if tag < 253 {
				return uint64(tag)
			}
			n := uint64(2) << (tag - 253)
			at++
			if n > uint64(len(r.Raw))-at {
				return invalid(r)
			}
			value := uint64(0)
			for i := at + n; i > at; i-- {
				value = value<<8 | uint64(r.Raw[i-1])
			}
			if value < 253 || n >= 4 && value <= math.MaxUint16 || n == 8 && value <= math.MaxUint32 {
				return invalid(r)
			}
			return value
		}
	case "BYTE":
		return func(r *Row) uint64 {
			at := a(r)
			if at >= uint64(len(r.Raw)) {
				return invalid(r)
			}
			return uint64(r.Raw[at])
		}
	case "LE":
		size := args[1].read
		return func(r *Row) uint64 {
			at, n := a(r), size(r)
			if n < 1 || n > 8 || at > uint64(len(r.Raw)) || n > uint64(len(r.Raw))-at {
				return invalid(r)
			}
			var value uint64
			for i := at + n; i > at; i-- {
				value = value<<8 | uint64(r.Raw[i-1])
			}
			return value
		}
	}
	panic("unregistered formula operation")
}
