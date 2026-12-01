package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"text/scanner"
)

func (c *recipeLineCursor) projectionExpr(depth int) recipeExpr {
	if depth > recipeOrderedMaxDepth {
		c.fail("expression nesting exceeds the recipe limit")
	}
	if c.err != nil {
		return recipeExpr{}
	}
	switch {
	case c.accept("."):
		path := []string{c.name()}
		for c.accept(".") {
			path = append(path, c.name())
		}
		return recipeExpr{Field: path}
	case c.accept("$"):
		return recipeExpr{Variable: c.name()}
	case c.token == scanner.String:
		raw, err := json.Marshal(c.stringValue())
		if err != nil {
			c.fail(err.Error())
		}
		return recipeExpr{Literal: raw}
	case c.token == scanner.Int || c.word == "true" || c.word == "false" || c.word == "null":
		v := c.word
		if !json.Valid([]byte(v)) {
			c.fail("invalid JSON literal")
		}
		c.advance()
		return recipeExpr{Literal: json.RawMessage(v)}
	}
	name := c.name()
	if name == "value" && c.token == scanner.String {
		raw := json.RawMessage(c.stringValue())
		if err := recipeValidateJSON(raw); err != nil {
			c.fail(err.Error())
		}
		return recipeExpr{Literal: raw}
	}
	c.expect("(")
	var args []recipeExpr
	if !c.accept(")") {
		for c.err == nil {
			args = append(args, c.projectionExpr(depth+1))
			if c.accept(")") {
				break
			}
			c.expect(",")
		}
	}
	return recipeExpr{Call: name, Args: args}
}

func parseRecipeLineProjection(lines []recipeLine) ([]recipeStep, error) {
	steps := make([]recipeStep, 0, len(lines))
	for _, line := range lines {
		c := newRecipeLineCursor(line.text)
		s := recipeStep{Op: c.name()}
		if line.level != 0 {
			c.fail("projection steps are at the outer level")
		}
		switch s.Op {
		case "let":
			s.As = c.name()
			c.expect("=")
			v := c.projectionExpr(0)
			s.Value = &v
		case "require":
			v := c.projectionExpr(0)
			s.Test = &v
		case "write":
			s.Table = c.name()
			c.expect("=")
			c.expect("{")
			s.Row = map[string]recipeExpr{}
			if !c.accept("}") {
				for c.err == nil {
					k := c.name()
					if _, exists := s.Row[k]; exists {
						c.fail("duplicate output column " + k)
						break
					}
					c.expect(":")
					s.Row[k] = c.projectionExpr(0)
					if c.accept("}") {
						break
					}
					c.expect(",")
				}
			}
		default:
			c.fail("unknown projection instruction " + s.Op)
		}
		if c.token != scanner.EOF {
			c.fail("unexpected " + strconv.Quote(c.word))
		}
		if c.err != nil {
			return nil, fmt.Errorf("line %d: %w", line.number, c.err)
		}
		steps = append(steps, s)
	}
	return steps, nil
}

func formatRecipeLineProjectionExpr(e recipeExpr) string {
	if e.Variable != "" {
		return "$" + recipeLineName(e.Variable)
	}
	if e.Field != nil {
		p := make([]string, len(e.Field))
		for i, k := range e.Field {
			p[i] = recipeLineName(k)
		}
		return "." + strings.Join(p, ".")
	}
	if len(e.Literal) != 0 {
		raw := string(e.Literal)
		if len(raw) > 0 && raw[0] == '"' {
			var s string
			if json.Unmarshal(e.Literal, &s) == nil {
				return strconv.Quote(s)
			}
		}
		c := newRecipeLineCursor(raw)
		if (c.token == scanner.Int || c.word == "true" || c.word == "false" || c.word == "null") && c.word == raw {
			return raw
		}
		return "value" + strconv.Quote(raw)
	}
	args := make([]string, len(e.Args))
	for i, a := range e.Args {
		args[i] = formatRecipeLineProjectionExpr(a)
	}
	return e.Call + "(" + strings.Join(args, ", ") + ")"
}

func formatRecipeLineProjection(d recipeDefinition) ([]string, error) {
	lines := make([]string, 0, len(d.Steps))
	for _, s := range d.Steps {
		switch s.Op {
		case "let":
			if s.Value == nil {
				return nil, fmt.Errorf("let is missing its value")
			}
			lines = append(lines, "let "+recipeLineName(s.As)+" = "+formatRecipeLineProjectionExpr(*s.Value))
		case "require":
			if s.Test == nil {
				return nil, fmt.Errorf("require is missing its test")
			}
			lines = append(lines, "require "+formatRecipeLineProjectionExpr(*s.Test))
		case "write":
			fields := make([]string, 0, len(s.Row))
			for _, k := range recipeLineSortedKeys(s.Row) {
				fields = append(fields, recipeLineName(k)+": "+formatRecipeLineProjectionExpr(s.Row[k]))
			}
			lines = append(lines, "write "+recipeLineName(s.Table)+" = {"+strings.Join(fields, ", ")+"}")
		default:
			return nil, fmt.Errorf("unsupported projection instruction %q", s.Op)
		}
	}
	return lines, nil
}
