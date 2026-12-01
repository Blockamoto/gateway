package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"text/scanner"
	"unicode/utf8"
)

type recipeLine struct {
	text          string
	number, level int
}

func recipeLinesDocument(source string) ([]byte, error) {
	p, err := compileRecipeLines(source)
	if err != nil {
		return nil, err
	}
	return recipeMarshalDocument(p.definition)
}

// Indentation is two spaces per block. Native and saved recipes share this
// parser and the normal typed compiler. Neither the name nor ID selects code.
func compileRecipeLines(source string) (*recipeProgram, error) {
	if len(source) > recipeMaxDefinitionBytes || !utf8.ValidString(source) {
		return nil, fmt.Errorf("line recipe must be UTF-8 within the recipe size limit")
	}
	var lines []recipeLine
	for index, raw := range strings.Split(source, "\n") {
		raw = strings.TrimRight(raw, " \r")
		t := strings.TrimLeft(raw, " ")
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if len(lines) >= recipeOrderedMaxInstructions*4 {
			return nil, fmt.Errorf("line %d: too many instructions or declarations", index+1)
		}
		spaces := len(raw) - len(t)
		if spaces%2 != 0 || spaces/2 > recipeOrderedMaxDepth || strings.HasPrefix(t, "\t") {
			return nil, fmt.Errorf("line %d: indent blocks with two spaces per level", index+1)
		}
		lines = append(lines, recipeLine{text: t, number: index + 1, level: spaces / 2})
	}
	d := recipeDefinition{Format: "gateway-recipe", Version: 1, Dependencies: []recipeDependency{}}
	seen := map[string]bool{}
	index := 0
	for index < len(lines) {
		line := lines[index]
		key, value, _ := strings.Cut(line.text, " ")
		value = strings.TrimSpace(value)
		if index == 0 && key != "recipe" {
			return nil, fmt.Errorf("line %d: first declaration must be recipe <id>", line.number)
		}
		var err error
		if line.level != 0 {
			return nil, fmt.Errorf("line %d: unexpected indentation", line.number)
		}
		switch key {
		case "recipe":
			d.ID, err = parseRecipeLineLabel(value)
		case "name":
			d.Name, err = parseRecipeLineLabel(value)
		case "source":
			d.Source = value
		case "origin":
			d.Origin, err = strconv.ParseInt(value, 10, 64)
		case "history":
			d.History = value
		case "storage":
			d.Storage = value
		case "profile":
			d.ExecutionProfile = value
		case "table":
			c := newRecipeLineCursor(value)
			t := recipeTable{Name: c.name()}
			c.expect("by")
			t.Key = c.name()
			if c.accept("conflict") {
				t.OnConflict = c.name()
			}
			if c.token != scanner.EOF {
				c.fail("unexpected table declaration text")
			}
			err = c.err
			d.Tables = append(d.Tables, t)
		case "dependency", "lookup", "export":
			err = parseRecipeLineDeclaration(&d, key, value)
		default:
			goto program
		}
		if key != "table" && key != "dependency" && key != "lookup" && key != "export" && seen[key] {
			err = fmt.Errorf("duplicate %s declaration", key)
		}
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line.number, err)
		}
		if value == "" {
			return nil, fmt.Errorf("line %d: %s requires a value", line.number, key)
		}
		seen[key] = true
		index++
	}
program:
	for _, required := range []string{"recipe", "name", "source", "origin", "history"} {
		if !seen[required] {
			return nil, fmt.Errorf("missing %s declaration", required)
		}
	}
	if index == len(lines) {
		return nil, fmt.Errorf("recipe has no instructions")
	}
	bodyStart := index
	if d.Storage == "" && (d.Source == "bitcoin.reveal" || d.Source == "bitcoin.transaction") {
		var err error
		d.Steps, err = parseRecipeLineProjection(lines[index:])
		if err != nil {
			return nil, err
		}
		return compileLocatedRecipeLines(d, lines, bodyStart)
	}
	var err error
	steps, err := parseRecipeLineBlock(lines, &index, 0)
	if err != nil {
		return nil, err
	}
	if index != len(lines) {
		return nil, fmt.Errorf("line %d: unexpected else or indentation", lines[index].number)
	}
	d.Ordered, err = recipeOrderedProgramJSON(recipeOrderedProgram{Steps: steps, ExecutionProfile: d.ExecutionProfile})
	if err != nil {
		return nil, err
	}
	return compileLocatedRecipeLines(d, lines, bodyStart)
}

func parseRecipeLineLabel(value string) (string, error) {
	if strings.HasPrefix(value, "\"") {
		return strconv.Unquote(value)
	}
	return value, nil
}

func parseRecipeLineDeclaration(d *recipeDefinition, kind, value string) error {
	fields := map[string]string{}
	c := newRecipeLineCursor(value)
	for c.token != scanner.EOF && c.err == nil {
		name := c.name()
		c.expect("=")
		if _, exists := fields[name]; exists {
			return fmt.Errorf("duplicate declaration field %s", name)
		}
		fields[name] = c.stringValue()
	}
	if c.err != nil {
		return c.err
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	switch kind {
	case "dependency":
		var v recipeDependency
		if _, err := recipeOrderedJSONObj(raw, "name", "scope", "instance", "revision", "semantic_hash", "export", "coverage", "type"); err != nil {
			return err
		}
		if err := dec.Decode(&v); err != nil {
			return err
		}
		d.Dependencies = append(d.Dependencies, v)
	case "export":
		var v recipeExport
		if _, err := recipeOrderedJSONObj(raw, "name", "kind", "table", "column", "type"); err != nil {
			return err
		}
		if err := dec.Decode(&v); err != nil {
			return err
		}
		d.Exports = append(d.Exports, v)
	case "lookup":
		var v recipeSourceLookup
		if err := dec.Decode(&v); err != nil {
			return err
		}
		d.Lookups = append(d.Lookups, v)
	}
	return nil
}

func parseRecipeLineBlock(lines []recipeLine, index *int, level int) ([]recipeOrderedInstruction, error) {
	var result []recipeOrderedInstruction
	for *index < len(lines) {
		line := lines[*index]
		if line.level < level || line.text == "else" && line.level == level {
			break
		}
		if line.level > level {
			return nil, fmt.Errorf("line %d: unexpected indentation", line.number)
		}
		if line.text == "pass" {
			if len(result) != 0 || level == 0 {
				return nil, fmt.Errorf("line %d: pass must be the only instruction in a nested block", line.number)
			}
			*index++
			if *index < len(lines) && lines[*index].level >= level {
				return nil, fmt.Errorf("line %d: pass must be the only instruction in a block", line.number)
			}
			return []recipeOrderedInstruction{}, nil
		}
		step, opens, err := parseRecipeLineStep(line.text)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line.number, err)
		}
		*index++
		if opens {
			step.Body, err = parseRecipeLineBlock(lines, index, level+1)
			if err != nil {
				return nil, err
			}
			if step.Body == nil {
				return nil, fmt.Errorf("line %d: expected indented instructions", line.number)
			}
			if *index < len(lines) && lines[*index].level == level && lines[*index].text == "else" && (step.Op == "if" || step.Op == "for_script_tokens") {
				elseLine := lines[*index].number
				*index++
				step.Else, err = parseRecipeLineBlock(lines, index, level+1)
				if err != nil {
					return nil, err
				}
				if step.Else == nil {
					return nil, fmt.Errorf("line %d: expected indented instructions", elseLine)
				}
			}
		}
		result = append(result, step)
	}
	return result, nil
}

func parseRecipeLineStep(text string) (recipeOrderedInstruction, bool, error) {
	c := newRecipeLineCursor(text)
	s := recipeOrderedInstruction{Op: c.name()}
	opens := false
	switch s.Op {
	case "for":
		opens = true
		switch mode := c.name(); mode {
		case "events":
			s.Op = "for_events"
		case "each", "range", "script_tokens":
			s.Op = "for_" + mode
			s.Name = c.name()
			c.expect("in")
			s.Expr = c.expr(0)
		default:
			c.fail("expected events, each, range or script_tokens")
		}
	case "if":
		opens = true
		s.Expr = c.expr(0)
	case "let", "require":
		s.Name = c.name()
		c.expect("=")
		s.Expr = c.expr(0)
	case "read", "delete", "put", "emit":
		s.Table = c.name()
		c.expect("[")
		s.Key = c.expr(0)
		c.expect("]")
		switch s.Op {
		case "read":
			c.expect("as")
			s.Name = c.name()
		case "put", "emit":
			c.expect("=")
			s.Expr = c.expr(0)
		}
	case "builder_begin":
		s.Name = c.name()
		c.expect("as")
		s.Kind = c.name()
	case "builder_freeze":
		s.Name = c.name()
		c.expect("as")
		s.As = c.name()
	case "builder_add":
		s.Name = c.name()
		if c.accept("[") {
			s.Key = c.expr(0)
			c.expect("]")
		}
		c.expect("=")
		s.Expr = c.expr(0)
		if c.accept("as") {
			s.As = c.name()
		}
	case "builder_drop":
		s.Name = c.name()
	default:
		c.fail("unknown instruction " + strconv.Quote(s.Op))
	}
	if c.token != scanner.EOF {
		c.fail("unexpected " + strconv.Quote(c.word))
	}
	return s, opens, c.err
}

// The expression reader preserves kinds exactly. Validate non-scalar literal
// data against the same public ordered grammar before decoding a typed value.
func recipeLineCheckLiteral(raw []byte, depth int) error {
	if depth > recipeOrderedMaxDepth {
		return errRecipeStateBudget
	}
	var h struct{ Kind string }
	if err := json.Unmarshal(raw, &h); err != nil {
		return err
	}
	allowed := []string{"kind"}
	switch h.Kind {
	case "missing":
	case "text", "bytes", "bool", "uint", "ranges", "object", "list":
		allowed = append(allowed, h.Kind)
	default:
		return fmt.Errorf("unknown literal kind %q", h.Kind)
	}
	m, err := recipeOrderedJSONObj(raw, allowed...)
	if err != nil {
		return err
	}
	switch h.Kind {
	case "text", "bytes", "bool":
		if field, exists := m[h.Kind]; exists {
			wire := strings.TrimSpace(string(field))
			if h.Kind == "bool" && wire != "true" && wire != "false" ||
				h.Kind != "bool" && !strings.HasPrefix(wire, "\"") {
				return fmt.Errorf("invalid %s literal", h.Kind)
			}
		}
	case "object":
		var children map[string]json.RawMessage
		if err := json.Unmarshal(m[h.Kind], &children); err != nil || children == nil {
			return fmt.Errorf("expected literal object")
		}
		for _, child := range children {
			if err := recipeLineCheckLiteral(child, depth+1); err != nil {
				return err
			}
		}
	case "list":
		var children []json.RawMessage
		if err := json.Unmarshal(m[h.Kind], &children); err != nil || children == nil {
			return fmt.Errorf("expected literal list")
		}
		for _, child := range children {
			if err := recipeLineCheckLiteral(child, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}
