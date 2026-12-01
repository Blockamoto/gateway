package main

// Flow v2 is a graph of ordinary language primitives. Control and value ports
// reconstruct the program; no node contains a hidden executable subprogram.
import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

func recipeFlowNodeConfig(n recipeFlowNode, version int) error {
	allowed := map[string]bool{"id": true, "kind": true, "x": true, "y": true}
	configs := map[string]string{"source": "source storage execution_profile", "step": "op name builder_kind as", "field": "path", "literal": "literal", "variable": "name", "call": "function", "object": "fields", "table": "table key conflict enabled", "sink": "table", "dependency": "dependency", "lookup": "lookup", "export": "export"}
	if version == 1 {
		configs = map[string]string{"source": "source", "outputs": "", "project": "fields", "retain": "table key enabled"}
	}
	config, ok := configs[n.Kind]
	if !ok {
		return fmt.Errorf("unsupported node kind %q", n.Kind)
	}
	for _, key := range strings.Fields(config) {
		allowed[key] = true
	}
	raw, _ := json.Marshal(n)
	var values map[string]json.RawMessage
	_ = json.Unmarshal(raw, &values)
	for key := range values {
		if !allowed[key] {
			return fmt.Errorf("configuration %s does not belong to %s", key, n.Kind)
		}
	}
	return nil
}

func recipeFlowProgramDerive(id, name string, origin int64, g *recipeFlowGraph) (recipeDefinition, error) {
	fail := func(s string) (recipeDefinition, error) { return recipeDefinition{}, fmt.Errorf("flow: %s", s) }
	if len(g.Nodes) == 0 || len(g.Nodes) > 4096 || len(g.Edges) > 8192 {
		return fail("version 2 requires 1–4096 nodes and at most 8192 connections")
	}
	nodes := map[string]recipeFlowNode{}
	source := recipeFlowNode{}
	for _, n := range g.Nodes {
		if !recipeRegistryID.MatchString(n.ID) || nodes[n.ID].ID != "" || n.X < -recipeFlowCoordinateLimit || n.Y < -recipeFlowCoordinateLimit || n.X > recipeFlowCoordinateLimit || n.Y > recipeFlowCoordinateLimit {
			return fail("invalid node identity or position")
		}
		if err := recipeFlowNodeConfig(n, 2); err != nil {
			return fail(err.Error())
		}
		if n.Kind == "source" {
			if source.ID != "" {
				return fail("exactly one source is required")
			}
			source = n
		}
		nodes[n.ID] = n
	}
	if source.ID == "" {
		return fail("a source is required")
	}
	history := "sparse"
	switch source.Storage {
	case "", recipeOrderedSparseStorage:
	case recipeTablesStorage, recipeOrderedUTXOStorage, recipeSatStorage:
		history = "ordered"
	case "bitcoin.address.cow.v1":
		history = "projection"
	default:
		return fail("unsupported storage contract")
	}
	typed := source.Storage != ""
	functions := map[string]recipeFunctionCapability{}
	list := recipeFunctions()
	if typed {
		list = recipeOrderedFunctions()
	}
	for _, f := range list {
		functions[f.Name] = f
	}
	inputs := map[string]recipeFlowEdge{}
	controls := map[string]recipeFlowEdge{}
	outgoing := map[string][]string{}
	degree := map[string]int{}
	slot := func(id, port string) string { return id + "\x00" + port }
	isValue := func(n recipeFlowNode) bool {
		return n.Kind == "field" || n.Kind == "literal" || n.Kind == "variable" || n.Kind == "call" || n.Kind == "object"
	}
	declName := func(n recipeFlowNode) string {
		switch n.Kind {
		case "table", "sink":
			return n.Table
		case "dependency":
			if n.Dependency != nil {
				return n.Dependency.Name
			}
		case "lookup":
			if n.Lookup != nil {
				return n.Lookup.Name
			}
		case "export":
			if n.Export != nil {
				return n.Export.Name
			}
		}
		return ""
	}
	for _, e := range g.Edges {
		a, b := nodes[e.From], nodes[e.To]
		if a.ID == "" || b.ID == "" || a.ID == b.ID || inputs[slot(e.To, e.ToPort)].From != "" {
			return fail("invalid or duplicate connection")
		}
		valid := false
		switch e.FromPort {
		case "entry", "next", "body", "else":
			valid = b.Kind == "step" && e.ToPort == "in" && (a.Kind == "source" && e.FromPort == "entry" || a.Kind == "step" && (e.FromPort == "next" || e.FromPort == "body" && (a.Op == "if" || a.Op == "for_events" || a.Op == "for_range" || a.Op == "for_each" || a.Op == "for_script_tokens") || e.FromPort == "else" && (a.Op == "if" || a.Op == "for_script_tokens")))
			if controls[slot(e.From, e.FromPort)].To != "" {
				valid = false
			}
			controls[slot(e.From, e.FromPort)] = e
		case "value":
			valid = isValue(a) && (b.Kind == "step" && (e.ToPort == "expr" || e.ToPort == "key") || b.Kind == "call" && strings.HasPrefix(e.ToPort, "arg:") || b.Kind == "object" && strings.HasPrefix(e.ToPort, "member:"))
			if b.Kind == "call" {
				i, err := strconv.Atoi(strings.TrimPrefix(e.ToPort, "arg:"))
				f, ok := functions[b.Function]
				valid = valid && err == nil && ok && i >= 0 && i < len(f.Arguments) && e.ToPort == "arg:"+strconv.Itoa(i)
			}
			if b.Kind == "object" {
				found := false
				for _, key := range b.Fields {
					found = found || e.ToPort == "member:"+key
				}
				valid = valid && found
			}
		case "table":
			valid = (a.Kind == "table" || a.Kind == "sink" || a.Kind == "dependency" || a.Kind == "lookup") && b.Kind == "step" && e.ToPort == "table"
		case "declare":
			valid = declName(a) != "" && b.ID == source.ID && e.ToPort == a.Kind+":"+declName(a)
		}
		if !valid {
			return fail("incompatible ports on " + e.From + " → " + e.To)
		}
		inputs[slot(e.To, e.ToPort)] = e
		outgoing[e.From] = append(outgoing[e.From], e.To)
		degree[e.To]++
	}
	// All draft components are acyclic too. State feedback is an explicit read
	// and put across events, never an accidental recursion through graph wires.
	queue := []string{}
	for id := range nodes {
		if degree[id] == 0 {
			queue = append(queue, id)
		}
	}
	visited := 0
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		visited++
		for _, next := range outgoing[at] {
			degree[next]--
			if degree[next] == 0 {
				queue = append(queue, next)
			}
		}
	}
	if visited != len(nodes) {
		return fail("connection cycle")
	}
	d := recipeDefinition{Format: "gateway-recipe", Version: 1, ID: id, Name: name, Origin: origin, Source: source.Source, Storage: source.Storage, ExecutionProfile: source.ExecutionProfile, History: history, Dependencies: []recipeDependency{}, Tables: []recipeTable{}}
	declared := map[string]bool{}
	for _, n := range g.Nodes {
		name := declName(n)
		if name == "" || inputs[slot(source.ID, n.Kind+":"+name)].From != n.ID {
			continue
		}
		declared[n.ID] = true
		switch n.Kind {
		case "table":
			if n.Enabled {
				d.Tables = append(d.Tables, recipeTable{Name: n.Table, Key: n.Key, OnConflict: n.Conflict})
			}
		case "dependency":
			d.Dependencies = append(d.Dependencies, *n.Dependency)
		case "lookup":
			d.Lookups = append(d.Lookups, *n.Lookup)
		case "export":
			d.Exports = append(d.Exports, *n.Export)
		}
	}
	fields := recipeSourceFields(source.Source)
	if source.Storage == recipeTablesStorage {
		fields = recipeTablesFieldsFor(source.Source)
	}
	fieldTypes := map[string][]string{}
	for _, f := range fields {
		fieldTypes[strings.Join(f.Path, "\x00")] = f.Type.Types
	}
	var expression func(string, int) (any, []string, error)
	inputExpr := func(id, port string, depth int) (any, []string, error) {
		e := inputs[slot(id, port)]
		if e.From == "" {
			return nil, nil, fmt.Errorf("connect %s.%s", id, port)
		}
		return expression(e.From, depth)
	}
	work := 0
	expression = func(id string, depth int) (any, []string, error) {
		work++
		if depth > 32 || work > 10000 {
			return nil, nil, fmt.Errorf("expression expansion exceeds budget")
		}
		n := nodes[id]
		result := map[string]any{}
		types := []string{"any"}
		switch n.Kind {
		case "field":
			if len(n.Path) == 0 || typed && len(n.Path) != 1 {
				return nil, nil, fmt.Errorf("invalid source field path")
			}
			types = fieldTypes[strings.Join(n.Path, "\x00")]
			if len(types) == 0 && !typed {
				if f, ok := recipeFindField(source.Source, n.Path); ok {
					types = f.Type.Types
				}
			}
			if len(types) == 0 {
				return nil, nil, fmt.Errorf("unknown source field %v", n.Path)
			}
			if typed {
				result["field"] = n.Path[0]
			} else {
				result["field"] = n.Path
			}
		case "literal":
			if len(n.Literal) == 0 {
				return nil, nil, fmt.Errorf("literal value required")
			}
			result["literal"] = n.Literal
			if typed {
				var v recipeOrderedValue
				if err := json.Unmarshal(n.Literal, &v); err != nil {
					return nil, nil, err
				}
				types = []string{v.Kind}
			}
		case "variable":
			if n.Name == "" {
				return nil, nil, fmt.Errorf("variable name required")
			}
			key := "variable"
			if typed {
				key = "var"
			}
			result[key] = n.Name
		case "object":
			members := map[string]any{}
			if len(n.Fields) > 128 {
				return nil, nil, fmt.Errorf("too many object members")
			}
			for _, key := range n.Fields {
				if key == "" || members[key] != nil {
					return nil, nil, fmt.Errorf("invalid object member")
				}
				v, _, err := inputExpr(n.ID, "member:"+key, depth+1)
				if err != nil {
					return nil, nil, err
				}
				members[key] = v
			}
			result["object"] = members
			types = []string{"object"}
		case "call":
			f, ok := functions[n.Function]
			if !ok {
				return nil, nil, fmt.Errorf("unknown function %q", n.Function)
			}
			args := []any{}
			for i, arg := range f.Arguments {
				v, got, err := inputExpr(n.ID, "arg:"+strconv.Itoa(i), depth+1)
				if err != nil {
					return nil, nil, err
				}
				compatible := false
				for _, a := range arg.Types {
					for _, b := range got {
						compatible = compatible || a == "any" || b == "any" || b == "missing" || a == b
					}
				}
				if !compatible {
					return nil, nil, fmt.Errorf("%s argument %s expects %v, got %v", n.Function, arg.Name, arg.Types, got)
				}
				args = append(args, v)
			}
			result["call"] = n.Function
			result["args"] = args
			types = f.Result.Types
		default:
			return nil, nil, fmt.Errorf("value node required")
		}
		return result, types, nil
	}
	var chain func(string, string, int) ([]any, error)
	chain = func(owner, port string, depth int) ([]any, error) {
		if depth > 32 {
			return nil, fmt.Errorf("control nesting exceeds budget")
		}
		steps := []any{}
		for at := controls[slot(owner, port)].To; at != ""; at = controls[slot(at, "next")].To {
			if len(steps) >= 256 {
				return nil, fmt.Errorf("too many sequential steps")
			}
			n := nodes[at]
			s := map[string]any{"op": n.Op}
			op := n.Op
			if typed {
				switch op {
				case "for_events", "for_range", "for_each", "let", "read", "put", "delete", "if", "require", "emit":
				case "builder_begin", "builder_add", "builder_freeze", "builder_drop", "for_script_tokens":
					if source.ExecutionProfile != recipeOrderedStreamingProfile {
						return nil, fmt.Errorf("%s requires the streaming execution profile", op)
					}
				default:
					return nil, fmt.Errorf("unsupported typed operation %s", op)
				}
			} else if op != "let" && op != "require" && op != "write" {
				return nil, fmt.Errorf("unsupported scalar operation %s", op)
			}
			if !typed && inputs[slot(at, "key")].From != "" {
				return nil, fmt.Errorf("scalar writes derive keys from their row")
			}
			if n.Name != "" {
				key := "name"
				if !typed {
					key = "as"
				}
				s[key] = n.Name
			}
			if n.BuilderKind != "" {
				if op != "builder_begin" {
					return nil, fmt.Errorf("unexpected builder kind")
				}
				s["kind"] = n.BuilderKind
			}
			if n.As != "" {
				if op != "builder_add" && op != "builder_freeze" {
					return nil, fmt.Errorf("unexpected builder result variable")
				}
				s["as"] = n.As
			}
			tableOp := op == "read" || op == "put" || op == "delete" || op == "emit" || op == "write"
			if tableOp {
				ref := inputs[slot(at, "table")].From
				t := nodes[ref]
				if !declared[ref] {
					return nil, fmt.Errorf("connect a declared table to %s", at)
				}
				if t.Kind == "table" && !t.Enabled {
					if typed && history == "sparse" && op == "emit" || !typed && op == "write" {
						continue
					}
					return nil, fmt.Errorf("state table %s is used but disabled", t.Table)
				}
				if t.Kind != "table" && t.Kind != "sink" && op != "read" {
					return nil, fmt.Errorf("dependency and lookup tables are read-only")
				}
				s["table"] = declName(t)
				if typed {
					v, kinds, err := inputExpr(at, "key", 0)
					if err != nil {
						return nil, err
					}
					compatible := false
					for _, kind := range kinds {
						compatible = compatible || kind == "text" || kind == "any"
					}
					if !compatible {
						return nil, fmt.Errorf("%s requires a text key", op)
					}
					s["key"] = v
				}
			} else if op == "builder_add" && inputs[slot(at, "table")].From == "" {
				if inputs[slot(at, "key")].From != "" {
					v, _, err := inputExpr(at, "key", 0)
					if err != nil {
						return nil, err
					}
					s["key"] = v
				}
			} else if inputs[slot(at, "table")].From != "" || inputs[slot(at, "key")].From != "" {
				return nil, fmt.Errorf("unexpected table or key connection")
			}
			usesExpr := op == "let" || op == "require" || op == "if" || op == "for_range" || op == "for_each" || op == "for_script_tokens" || op == "builder_add" || op == "put" || op == "emit" || op == "write"
			if usesExpr {
				v, types, err := inputExpr(at, "expr", 0)
				if err != nil {
					return nil, err
				}
				expected := ""
				if op == "if" || op == "require" {
					expected = "bool"
				}
				if op == "for_each" {
					expected = "list"
				}
				if op == "for_script_tokens" {
					expected = "bytes"
				}
				if op == "for_range" {
					expected = "uint"
				}
				if typed && op == "emit" {
					expected = "object"
				}
				if expected != "" {
					ok := false
					for _, t := range types {
						ok = ok || t == expected || t == "any"
					}
					if !ok {
						return nil, fmt.Errorf("%s expects %s", op, expected)
					}
				}
				key := "expr"
				if !typed {
					switch op {
					case "let":
						key = "value"
					case "require":
						key = "test"
					case "write":
						key = "row"
						obj, ok := v.(map[string]any)
						if !ok || obj["object"] == nil {
							return nil, fmt.Errorf("write requires an object row")
						}
						v = obj["object"]
					}
				}
				s[key] = v
			} else if inputs[slot(at, "expr")].From != "" {
				return nil, fmt.Errorf("unexpected expression connection")
			}
			for _, branch := range []string{"body", "else"} {
				if controls[slot(at, branch)].To != "" || branch == "body" && (op == "for_events" || op == "if" || op == "for_range" || op == "for_each" || op == "for_script_tokens") {
					body, err := chain(at, branch, depth+1)
					if err != nil {
						return nil, err
					}
					s[branch] = body
				}
			}
			steps = append(steps, s)
		}
		return steps, nil
	}
	steps, err := chain(source.ID, "entry", 0)
	if err != nil {
		return fail(err.Error())
	}
	if typed {
		d.Ordered, err = json.Marshal(map[string]any{"steps": steps})
	} else {
		raw, _ := json.Marshal(steps)
		err = json.Unmarshal(raw, &d.Steps)
	}
	if err != nil {
		return fail(err.Error())
	}
	return d, nil
}
