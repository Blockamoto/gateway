package main

import (
	"bytes"
	"context"
	"encoding/json"
	"sort"
	"strings"
)

type recipePreviewColumn struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Provenance string `json:"provenance"`
	InspectAs  string `json:"inspect_as,omitempty"`
}
type recipePreviewTable struct {
	Name         string                `json:"name"`
	Key          string                `json:"key"`
	Columns      []recipePreviewColumn `json:"columns"`
	Example      map[string]any        `json:"example,omitempty"`
	ExampleJSON  string                `json:"example_json,omitempty"`
	ExampleLabel string                `json:"example_label,omitempty"`
}
type recipePreviewShape struct {
	kind, provenance string
	literal          any
	known            bool
	object           map[string]recipePreviewShape
}

func recipePreviewSchema(p *recipeProgram) []recipePreviewTable {
	tables := make([]recipePreviewTable, 0, len(p.definition.Tables))
	indices := map[string]int{}
	for _, table := range p.definition.Tables {
		indices[table.Name] = len(tables)
		tables = append(tables, recipePreviewTable{Name: table.Name, Key: table.Key, Columns: []recipePreviewColumn{}})
	}
	fields := map[string]string{}
	sourceFields := recipeSourceFields(p.definition.Source)
	if p.definition.History == "ordered" && p.definition.Storage == recipeTablesStorage {
		sourceFields = recipeTablesFieldsFor(p.definition.Source)
	}
	for _, field := range sourceFields {
		fields[strings.Join(field.Path, ".")] = strings.Join(field.Type.Types, "|")
	}
	functions := map[string]string{}
	for _, f := range recipeFunctions() {
		functions[f.Name] = strings.Join(f.Result.Types, "|")
	}
	for _, f := range recipeOrderedFunctions() {
		functions[f.Name] = strings.Join(f.Result.Types, "|")
	}
	vars := map[string]recipePreviewShape{}
	unknown := func(provenance string) recipePreviewShape {
		return recipePreviewShape{kind: "unknown", provenance: provenance}
	}
	fieldShape := func(path string) recipePreviewShape {
		kind := fields[path]
		if kind == "" {
			kind = "unknown"
		}
		return recipePreviewShape{kind: kind, provenance: "source field " + path}
	}
	var typed func(recipeOrderedExpr) recipePreviewShape
	typed = func(e recipeOrderedExpr) recipePreviewShape {
		if e.Literal != nil {
			v, err := recipeOrderedPlainRowValue(*e.Literal, map[string]recipeBytes{})
			if err == nil {
				return recipePreviewShape{kind: e.Literal.Kind, provenance: "literal in draft", literal: v, known: true}
			}
		}
		if e.Field != "" {
			return fieldShape(e.Field)
		}
		if e.Var != "" {
			if v, ok := vars[e.Var]; ok {
				return v
			}
			return unknown("variable " + e.Var)
		}
		if e.Call != "" {
			kind := functions[e.Call]
			if kind == "" {
				kind = "unknown"
			}
			return recipePreviewShape{kind: kind, provenance: "function " + e.Call}
		}
		if e.Object != nil {
			result := recipePreviewShape{kind: "object", provenance: "object expression", object: map[string]recipePreviewShape{}}
			for name, child := range e.Object {
				result.object[name] = typed(child)
			}
			return result
		}
		return unknown("dynamic expression")
	}
	scalar := func(e recipeExpr) recipePreviewShape {
		if len(e.Literal) > 0 {
			dec := json.NewDecoder(bytes.NewReader(e.Literal))
			dec.UseNumber()
			var value any
			if dec.Decode(&value) == nil {
				kind := "unknown"
				switch value.(type) {
				case nil:
					kind = "null"
				case bool:
					kind = "bool"
				case string:
					kind = "text"
				case json.Number:
					kind = "integer"
				case []any:
					kind = "array"
				case map[string]any:
					kind = "object"
				}
				return recipePreviewShape{kind: kind, provenance: "literal in draft", literal: value, known: true}
			}
		}
		if len(e.Field) > 0 {
			return fieldShape(strings.Join(e.Field, "."))
		}
		if e.Variable != "" {
			if v, ok := vars[e.Variable]; ok {
				return v
			}
			return unknown("variable " + e.Variable)
		}
		if e.Call != "" {
			kind := functions[e.Call]
			if kind == "" {
				kind = "unknown"
			}
			return recipePreviewShape{kind: kind, provenance: "function " + e.Call}
		}
		return unknown("dynamic expression")
	}
	schemaRemaining := recipePreviewDraftBytes
	add := func(table string, shape recipePreviewShape) {
		index, ok := indices[table]
		if !ok {
			return
		}
		target := &tables[index]
		columns := shape.object
		if columns == nil {
			columns = map[string]recipePreviewShape{"value": shape}
		}
		names := make([]string, 0, len(columns))
		for name := range columns {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			value := columns[name]
			found := -1
			for i, column := range target.Columns {
				if column.Name == name {
					found = i
					break
				}
			}
			if found >= 0 {
				if target.Columns[found].Type != value.kind {
					target.Columns[found].Type = "unknown"
				}
				if target.Columns[found].Provenance != value.provenance {
					target.Columns[found].Provenance = "multiple conditional writes"
				}
				if target.Example != nil {
					delete(target.Example, name)
				}
				continue
			}
			cost := 128 + 6*(len(name)+len(value.kind)+len(value.provenance))
			if cost > schemaRemaining {
				continue
			}
			schemaRemaining -= cost
			target.Columns = append(target.Columns, recipePreviewColumn{Name: name, Type: value.kind, Provenance: value.provenance})
			if value.known {
				if target.Example == nil {
					target.Example = map[string]any{}
				}
				target.Example[name] = value.literal
			}
		}
	}
	for _, step := range p.definition.Steps {
		if step.Op == "let" && step.Value != nil {
			vars[step.As] = scalar(*step.Value)
		}
		if step.Op == "write" {
			shape := recipePreviewShape{kind: "object", object: map[string]recipePreviewShape{}}
			for name, e := range step.Row {
				shape.object[name] = scalar(e)
			}
			add(step.Table, shape)
		}
	}
	var scan func([]recipeOrderedInstruction)
	var invalidateAssigned func([]recipeOrderedInstruction, map[string]recipePreviewShape)
	invalidateAssigned = func(steps []recipeOrderedInstruction, prior map[string]recipePreviewShape) {
		for _, step := range steps {
			if step.Op == "let" || step.Op == "read" {
				if _, exists := prior[step.Name]; exists {
					prior[step.Name] = unknown("variable reassigned in a conditional or loop")
				}
			}
			invalidateAssigned(step.Body, prior)
			invalidateAssigned(step.Else, prior)
		}
	}
	scan = func(steps []recipeOrderedInstruction) {
		for _, step := range steps {
			switch step.Op {
			case "let":
				vars[step.Name] = typed(step.Expr)
			case "read":
				vars[step.Name] = unknown("state read from " + step.Table)
			case "emit", "put":
				add(step.Table, typed(step.Expr))
			}
			// Branch-local bindings are not facts about a sibling or the parent.
			prior := vars
			vars = map[string]recipePreviewShape{}
			for name, value := range prior {
				vars[name] = value
			}
			scan(step.Body)
			vars = map[string]recipePreviewShape{}
			for name, value := range prior {
				vars[name] = value
			}
			scan(step.Else)
			invalidateAssigned(step.Body, prior)
			invalidateAssigned(step.Else, prior)
			vars = prior
		}
	}
	if p.ordered != nil {
		scan(p.ordered.Steps)
	}
	metadataColumns := recipePreviewMetadataColumns(p)
	exampleRemaining := recipePreviewRowBytes
	for i := range tables {
		sort.Slice(tables[i].Columns, func(a, b int) bool { return tables[i].Columns[a].Name < tables[i].Columns[b].Name })
		for j := range tables[i].Columns {
			if metadataColumns[tables[i].Name][tables[i].Columns[j].Name] {
				tables[i].Columns[j].InspectAs = "bitcoin.reveal.metadata_hex"
			}
		}
		if len(tables[i].Example) > 0 {
			raw, err := recipePreviewEncode(context.Background(), tables[i].Example)
			if err != nil || len(raw) > exampleRemaining {
				tables[i].Example = nil
				continue
			}
			exampleRemaining -= len(raw)
			tables[i].ExampleJSON = string(raw)
			tables[i].ExampleLabel = "Illustrative literal values from this draft, not evaluated rows"
		}
	}
	return tables
}

// A marker is evidence of unchanged source bytes, not evidence of valid CBOR.
// Restrict it to direct scalar fields present in every write to the table;
// names, literals, variable aliases and function results are not evidence.
func recipePreviewMetadataColumns(p *recipeProgram) map[string]map[string]bool {
	result := map[string]map[string]bool{}
	if p.ordered != nil || p.definition.Source != "bitcoin.reveal" || p.definition.History != "sparse" {
		return result
	}
	for _, step := range p.definition.Steps {
		if step.Op != "write" {
			continue
		}
		direct := map[string]bool{}
		for name, expr := range step.Row {
			if len(expr.Field) == 1 && expr.Field[0] == "metadata_hex" {
				direct[name] = true
			}
		}
		prior, seen := result[step.Table]
		if !seen {
			result[step.Table] = direct
			continue
		}
		for name := range prior {
			if !direct[name] {
				delete(prior, name)
			}
		}
	}
	return result
}
