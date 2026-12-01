package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"text/scanner"
)

// Render executable values and instructions, independent of graph layout.
// Returning a compilation error prevents a partial document from being used.
func formatRecipeLines(d recipeDefinition) (string, error) {
	var lines strings.Builder
	fmt.Fprintf(&lines, "recipe %s\nname %s\nsource %s\norigin %d\nhistory %s\n", recipeLineLabel(d.ID), recipeLineLabel(d.Name), d.Source, d.Origin, d.History)
	if d.Storage != "" {
		fmt.Fprintln(&lines, "storage", d.Storage)
	}
	if d.ExecutionProfile != "" {
		fmt.Fprintln(&lines, "profile", d.ExecutionProfile)
	}
	for _, t := range d.Tables {
		fmt.Fprintf(&lines, "table %s by %s", recipeLineName(t.Name), recipeLineName(t.Key))
		if t.OnConflict != "" {
			fmt.Fprint(&lines, " conflict ", recipeLineName(t.OnConflict))
		}
		fmt.Fprintln(&lines)
	}
	for _, dep := range d.Dependencies {
		writeRecipeLineDeclaration(&lines, "dependency", dep)
	}
	for _, look := range d.Lookups {
		writeRecipeLineDeclaration(&lines, "lookup", look)
	}
	for _, exp := range d.Exports {
		writeRecipeLineDeclaration(&lines, "export", exp)
	}
	fmt.Fprintln(&lines)
	if len(d.Ordered) == 0 {
		steps, err := formatRecipeLineProjection(d)
		if err != nil {
			return "", err
		}
		if len(steps) == 0 {
			return "", fmt.Errorf("empty projection program")
		}
		for _, step := range steps {
			fmt.Fprintln(&lines, step)
		}
		return lines.String(), nil
	}
	p, err := parseOrderedRecipeProgram(d.Ordered, true, d.ExecutionProfile)
	if err != nil {
		return "", err
	}
	for _, step := range p.Steps {
		if err := formatRecipeLineStep(&lines, step, 0); err != nil {
			return "", err
		}
	}
	return lines.String(), nil
}

func recipeLineLabel(value string) string {
	if strings.TrimSpace(value) != value || strings.ContainsAny(value, "\r\n") || strings.HasPrefix(value, "\"") {
		return strconv.Quote(value)
	}
	return value
}

func writeRecipeLineDeclaration(b *strings.Builder, kind string, value any) {
	raw, _ := json.Marshal(value) // Each declaration contains only public string fields.
	fields := map[string]string{}
	json.Unmarshal(raw, &fields)
	fmt.Fprint(b, kind)
	for _, k := range recipeLineSortedKeys(fields) {
		fmt.Fprintf(b, " %s=%s", k, strconv.Quote(fields[k]))
	}
	fmt.Fprintln(b)
}

func recipeLineSortedKeys[T any](m map[string]T) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func recipeLineName(name string) string {
	c := newRecipeLineCursor(name)
	if c.token == scanner.Ident && c.word == name {
		return name
	}
	return strconv.Quote(name)
}

func formatRecipeLineExpr(e recipeOrderedExpr) string {
	switch {
	case e.Literal != nil:
		v := e.Literal
		switch v.Kind {
		case "uint":
			return strconv.FormatUint(v.Uint, 10)
		case "bool":
			return strconv.FormatBool(v.Bool)
		case "text":
			return strconv.Quote(v.Text)
		case "bytes":
			return "hex" + strconv.Quote(hex.EncodeToString(v.Bytes))
		case "missing":
			return "missing"
		case "list":
			items := make([]string, len(v.List))
			for i, item := range v.List {
				items[i] = formatRecipeLineExpr(roLit(item))
			}
			return "[" + strings.Join(items, ", ") + "]"
		default:
			raw, _ := json.Marshal(v) // The typed parser validated each literal.
			return "literal" + strconv.Quote(string(raw))
		}
	case e.Field != "":
		return "." + recipeLineName(e.Field)
	case e.Var != "":
		return "$" + recipeLineName(e.Var)
	case e.Object != nil:
		parts := make([]string, 0, len(e.Object))
		for _, k := range recipeLineSortedKeys(e.Object) {
			parts = append(parts, recipeLineName(k)+": "+formatRecipeLineExpr(e.Object[k]))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	default:
		args := make([]string, len(e.Args))
		for i, a := range e.Args {
			args[i] = formatRecipeLineExpr(a)
		}
		return e.Call + "(" + strings.Join(args, ", ") + ")"
	}
}

func formatRecipeLineStep(b *strings.Builder, s recipeOrderedInstruction, level int) error {
	indent := strings.Repeat("  ", level)
	var line string
	expr := formatRecipeLineExpr
	name := recipeLineName(s.Name)
	switch s.Op {
	case "for_events":
		line = "for events"
	case "for_each", "for_range", "for_script_tokens":
		line = "for " + strings.TrimPrefix(s.Op, "for_") + " " + name + " in " + expr(s.Expr)
	case "if":
		line = "if " + expr(s.Expr)
	case "require", "let":
		line = s.Op + " " + name + " = " + expr(s.Expr)
	case "read", "delete", "put", "emit":
		line = s.Op + " " + recipeLineName(s.Table) + "[" + expr(s.Key) + "]"
		if s.Op == "read" {
			line += " as " + name
		} else if s.Op != "delete" {
			line += " = " + expr(s.Expr)
		}
	case "builder_begin":
		line = s.Op + " " + name + " as " + recipeLineName(s.Kind)
	case "builder_freeze":
		line = s.Op + " " + name + " as " + recipeLineName(s.As)
	case "builder_add":
		line = s.Op + " " + name
		if !recipeResumeExprEmpty(s.Key) {
			line += "[" + expr(s.Key) + "]"
		}
		line += " = " + expr(s.Expr)
		if s.As != "" {
			line += " as " + recipeLineName(s.As)
		}
	case "builder_drop":
		line = s.Op + " " + name
	default:
		return fmt.Errorf("unsupported line instruction %q", s.Op)
	}
	fmt.Fprintln(b, indent+line)
	if len(s.Body) == 0 && (s.Op == "if" || strings.HasPrefix(s.Op, "for_")) {
		fmt.Fprintln(b, indent+"  pass")
	}
	for _, child := range s.Body {
		if err := formatRecipeLineStep(b, child, level+1); err != nil {
			return err
		}
	}
	if len(s.Else) != 0 {
		fmt.Fprintln(b, indent+"else")
		for _, child := range s.Else {
			if err := formatRecipeLineStep(b, child, level+1); err != nil {
				return err
			}
		}
	}
	return nil
}
