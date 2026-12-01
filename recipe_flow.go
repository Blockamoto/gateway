package main

// Versioned authoring graph for the first real Bitcoin-only flow slice.
// It derives an ordinary executable recipe, never dispatches a native index.
// The graph is retained in the immutable definition and checked against its AST.
import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
)

// Whole-pixel graph coordinates stay within practical browser layout precision.
// The origin does not constrain authoring or execution.
const recipeFlowCoordinateLimit = 10000000

type recipeFlowGraph struct {
	Version int              `json:"version"`
	Nodes   []recipeFlowNode `json:"nodes"`
	Edges   []recipeFlowEdge `json:"edges"`
}
type recipeFlowNode struct {
	ID               string              `json:"id"`
	Kind             string              `json:"kind"`
	X                int                 `json:"x"`
	Y                int                 `json:"y"`
	Source           string              `json:"source,omitempty"`
	Fields           []string            `json:"fields,omitempty"`
	Table            string              `json:"table,omitempty"`
	Key              string              `json:"key,omitempty"`
	Enabled          bool                `json:"enabled,omitempty"`
	Storage          string              `json:"storage,omitempty"`
	ExecutionProfile string              `json:"execution_profile,omitempty"`
	BuilderKind      string              `json:"builder_kind,omitempty"`
	As               string              `json:"as,omitempty"`
	Op               string              `json:"op,omitempty"`
	Name             string              `json:"name,omitempty"`
	Path             []string            `json:"path,omitempty"`
	Function         string              `json:"function,omitempty"`
	Literal          json.RawMessage     `json:"literal,omitempty"`
	Conflict         string              `json:"conflict,omitempty"`
	Dependency       *recipeDependency   `json:"dependency,omitempty"`
	Lookup           *recipeSourceLookup `json:"lookup,omitempty"`
	Export           *recipeExport       `json:"export,omitempty"`
}
type recipeFlowEdge struct {
	From     string `json:"from"`
	To       string `json:"to"`
	FromPort string `json:"from_port,omitempty"`
	ToPort   string `json:"to_port,omitempty"`
}

var recipeFlowTransactionFields = []string{"txid", "ref", "block_hash", "height", "tx_index"}
var recipeFlowOutputFields = []string{"ref", "txid", "block_hash", "height", "tx_index", "vout", "value_sats", "script"}

func recipeFlowVerify(d recipeDefinition) error {
	expected, err := recipeFlowDerive(d.ID, d.Name, d.Origin, d.Flow)
	if err != nil {
		return err
	}
	version := d.Flow.Version
	d.Flow = nil
	if version == 2 {
		// Both programs pass the normal compiler. Its canonical form removes
		// harmless omitted defaults without weakening graph/AST equivalence.
		actualProgram, e := compileRecipe(d)
		if e != nil {
			return e
		}
		expectedProgram, e := compileRecipe(expected)
		if e != nil {
			return e
		}
		d, expected = actualProgram.definition, expectedProgram.definition
	}
	// Canonical structural comparison preserves integer tokens, ignores JSON
	// object order, and still rejects extra operations or changed declarations.
	decode := func(v recipeDefinition) (any, error) {
		b, e := json.Marshal(v)
		if e != nil {
			return nil, e
		}
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		var value any
		e = dec.Decode(&value)
		return value, e
	}
	a, err := decode(d)
	if err != nil {
		return err
	}
	b, err := decode(expected)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(a, b) {
		return fmt.Errorf("flow and executable recipe differ; regenerate the recipe or explicitly remove flow metadata before editing JSON")
	}
	return nil
}

func recipeFlowDerive(id, name string, origin int64, g *recipeFlowGraph) (recipeDefinition, error) {
	if g != nil && g.Version == 2 {
		return recipeFlowProgramDerive(id, name, origin, g)
	}
	fail := func(message string) (recipeDefinition, error) {
		return recipeDefinition{}, fmt.Errorf("flow: %s", message)
	}
	if g == nil || g.Version != 1 || len(g.Nodes) == 0 || len(g.Nodes) > 64 || len(g.Edges) > 128 {
		return fail("version 1 requires 1–64 nodes and at most 128 connections")
	}
	nodes := map[string]recipeFlowNode{}
	source := ""
	for _, n := range g.Nodes {
		if err := recipeFlowNodeConfig(n, 1); err != nil {
			return fail(err.Error())
		}
		if !recipeRegistryID.MatchString(n.ID) || nodes[n.ID].ID != "" || n.X < -recipeFlowCoordinateLimit || n.Y < -recipeFlowCoordinateLimit || n.X > recipeFlowCoordinateLimit || n.Y > recipeFlowCoordinateLimit {
			return fail("invalid node identity or position")
		}
		switch n.Kind {
		case "source":
			if source != "" || (n.Source != "bitcoin.transaction" && n.Source != "bitcoin.ordered") {
				return fail("choose exactly one supported Bitcoin source")
			}
			source = n.Source
		case "outputs", "project", "retain":
		default:
			return fail("unsupported operation " + n.Kind)
		}
		if n.Kind != "source" && n.Source != "" || n.Kind != "project" && len(n.Fields) != 0 || n.Kind != "retain" && (n.Table != "" || n.Key != "" || n.Enabled) {
			return fail("configuration does not belong to this node type")
		}
		nodes[n.ID] = n
	}
	if source == "" {
		return fail("a Bitcoin source is required")
	}
	parents := map[string]string{}
	for _, e := range g.Edges {
		if e.FromPort != "" || e.ToPort != "" {
			return fail("version 1 has no named ports")
		}
		if nodes[e.From].ID == "" || nodes[e.To].ID == "" || e.From == e.To || parents[e.To] != "" || nodes[e.To].Kind == "source" || nodes[e.From].Kind == "retain" {
			return fail("invalid, duplicate or incompatible connection")
		}
		parents[e.To] = e.From
	}
	type stream struct {
		kind   string
		fields []string
	}
	cache := map[string]stream{}
	visiting := map[string]bool{}
	var resolve func(string) (stream, error)
	resolve = func(id string) (stream, error) {
		if value, ok := cache[id]; ok {
			return value, nil
		}
		if visiting[id] {
			return stream{}, fmt.Errorf("flow: cycles require an explicit supported state contract")
		}
		visiting[id] = true
		n := nodes[id]
		var value stream
		if n.Kind == "source" {
			value = stream{kind: "events"}
			if source == "bitcoin.transaction" {
				value = stream{kind: "transactions", fields: recipeFlowTransactionFields}
			}
		} else {
			if parents[id] == "" {
				delete(visiting, id)
				return stream{}, fmt.Errorf("flow: connect input of %s", id)
			}
			parent, err := resolve(parents[id])
			if err != nil {
				return stream{}, err
			}
			value = parent
			switch n.Kind {
			case "outputs":
				if parent.kind != "events" {
					return stream{}, fmt.Errorf("flow: Outputs requires Bitcoin transaction events")
				}
				value = stream{kind: "outputs", fields: recipeFlowOutputFields}
			case "project":
				if len(parent.fields) == 0 || len(n.Fields) == 0 || len(n.Fields) > 32 {
					return stream{}, fmt.Errorf("flow: select fields from a typed row stream")
				}
				seen := map[string]bool{}
				for _, f := range n.Fields {
					found := false
					for _, p := range parent.fields {
						found = found || p == f
					}
					if !found || seen[f] {
						return stream{}, fmt.Errorf("flow: unavailable or duplicate field %q", f)
					}
					seen[f] = true
				}
				value.fields = append([]string(nil), n.Fields...)
			case "retain":
				if len(parent.fields) == 0 {
					return stream{}, fmt.Errorf("flow: retain typed rows, not unselected events")
				}
			}
		}
		delete(visiting, id)
		cache[id] = value
		return value, nil
	}
	// Reject cycles even in unselected branches. Disconnected unselected draft
	// nodes may be retained, but never enter execution or assert coverage.
	for id := range nodes {
		seen := map[string]bool{}
		for at := id; at != ""; at = parents[at] {
			if seen[at] {
				return fail("connection cycle")
			}
			seen[at] = true
		}
	}
	d := recipeDefinition{Format: "gateway-recipe", Version: 1, ID: id, Name: name, Source: source, Origin: origin, History: "sparse", Dependencies: []recipeDependency{}, Tables: []recipeTable{}}
	emits := []any{}
	for _, n := range g.Nodes {
		if n.Kind != "retain" || !n.Enabled {
			continue
		}
		if !recipeRegistryID.MatchString(n.Table) || (n.Key != "ref" && !(source == "bitcoin.transaction" && n.Key == "txid")) {
			return fail("selected output needs a table name and positional ref or transaction txid key")
		}
		for _, t := range d.Tables {
			if t.Name == n.Table {
				return fail("selected outputs need distinct table names")
			}
		}
		s, err := resolve(n.ID)
		if err != nil {
			return recipeDefinition{}, err
		}
		hasKey := false
		for _, f := range s.fields {
			hasKey = hasKey || f == n.Key
		}
		if !hasKey {
			return fail("output key must be selected in its field projection")
		}
		d.Tables = append(d.Tables, recipeTable{Name: n.Table, Key: n.Key})
		if source == "bitcoin.transaction" {
			row := map[string]recipeExpr{}
			for _, f := range s.fields {
				row[f] = recipeExpr{Field: []string{f}}
			}
			d.Steps = append(d.Steps, recipeStep{Op: "write", Table: n.Table, Row: row})
		} else {
			row := map[string]any{}
			for _, f := range s.fields {
				switch f {
				case "ref":
					row[f] = map[string]any{"call": "output_ref", "args": []any{map[string]any{"field": "height"}, map[string]any{"field": "tx_index"}, map[string]any{"field": "vout"}}}
				case "block_hash":
					row[f] = map[string]any{"field": "block"}
				case "value_sats":
					row[f] = map[string]any{"field": "value"}
				default:
					row[f] = map[string]any{"field": f}
				}
			}
			emits = append(emits, map[string]any{"op": "emit", "table": n.Table, "key": row[n.Key], "expr": map[string]any{"object": row}})
		}
	}
	if len(d.Tables) == 0 {
		return fail("select and connect at least one retained output")
	}
	if source == "bitcoin.ordered" {
		d.Storage = recipeOrderedSparseStorage
		d.Ordered, _ = json.Marshal(map[string]any{"steps": []any{map[string]any{"op": "for_events", "body": []any{map[string]any{"op": "if", "expr": map[string]any{"call": "eq", "args": []any{map[string]any{"field": "kind"}, map[string]any{"literal": map[string]any{"kind": "text", "text": "output"}}}}, "body": emits}}}}})
	}
	return d, nil
}
