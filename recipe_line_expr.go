package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"text/scanner"
)

// Each scanner is confined to a single instruction. Recursive parsing is
// bounded before building an expression or handing it to the typed compiler.
type recipeLineCursor struct {
	scanner scanner.Scanner
	token   rune
	word    string
	err     error
}

func newRecipeLineCursor(line string) *recipeLineCursor {
	c := &recipeLineCursor{}
	c.scanner.Init(strings.NewReader(line))
	c.scanner.Mode = scanner.ScanIdents | scanner.ScanStrings | scanner.ScanInts
	c.scanner.Error = func(s *scanner.Scanner, msg string) { c.fail(msg) }
	c.advance()
	return c
}

func (c *recipeLineCursor) fail(message string) {
	if c.err == nil {
		c.err = fmt.Errorf("column %d: %s", c.scanner.Position.Column, message)
	}
}

func (c *recipeLineCursor) advance() {
	c.token = c.scanner.Scan()
	c.word = c.scanner.TokenText()
}

func (c *recipeLineCursor) accept(token string) bool {
	if c.word != token {
		return false
	}
	c.advance()
	return true
}

func (c *recipeLineCursor) expect(token string) {
	if !c.accept(token) {
		c.fail("expected " + strconv.Quote(token))
	}
}

func (c *recipeLineCursor) name() string {
	if c.token == scanner.String {
		return c.stringValue()
	}
	if c.token != scanner.Ident {
		c.fail("expected a name")
		return ""
	}
	word := c.word
	c.advance()
	return word
}

func (c *recipeLineCursor) stringValue() string {
	if c.token != scanner.String {
		c.fail("expected a quoted string")
		return ""
	}
	s, err := strconv.Unquote(c.word)
	if err != nil {
		c.fail("invalid quoted string")
		return ""
	}
	c.advance()
	return s
}

func (c *recipeLineCursor) expr(depth int) recipeOrderedExpr {
	if depth > recipeOrderedMaxDepth {
		c.fail("expression nesting exceeds the recipe limit")
	}
	if c.err != nil {
		return recipeOrderedExpr{}
	}
	switch {
	case c.accept("."):
		return roField(c.name())
	case c.accept("$"):
		return roVar(c.name())
	case c.accept("["):
		list := []recipeOrderedValue{}
		if !c.accept("]") {
			for c.err == nil {
				item := c.expr(depth + 1)
				if item.Literal == nil {
					c.fail("literal list elements must be values")
					break
				}
				list = append(list, *item.Literal)
				if c.accept("]") {
					break
				}
				c.expect(",")
			}
		}
		return roLit(recipeOrderedValue{Kind: "list", List: list})
	case c.token == scanner.String:
		return roLit(rovText(c.stringValue()))
	case c.token == scanner.Int:
		value, err := strconv.ParseUint(c.word, 10, 64)
		if err != nil || strconv.FormatUint(value, 10) != c.word {
			c.fail("expected an unsigned decimal integer")
			return recipeOrderedExpr{}
		}
		c.advance()
		return roLit(rovUint(value))
	case c.accept("{"):
		object := map[string]recipeOrderedExpr{}
		if c.accept("}") {
			return recipeOrderedExpr{Object: object}
		}
		for c.err == nil {
			var key string
			if c.token == scanner.String {
				key = c.stringValue()
			} else {
				key = c.name()
			}
			if _, exists := object[key]; exists {
				c.fail("duplicate object field " + key)
				break
			}
			c.expect(":")
			object[key] = c.expr(depth + 1)
			if c.accept("}") {
				break
			}
			c.expect(",")
		}
		return recipeOrderedExpr{Object: object}
	}
	name := c.name()
	if c.err != nil {
		return recipeOrderedExpr{}
	}
	switch name {
	case "true", "false":
		return roLit(rovBool(name == "true"))
	case "missing":
		return roLit(recipeOrderedValue{Kind: "missing"})
	case "hex":
		if c.token == scanner.String {
			raw, err := hex.DecodeString(c.stringValue())
			if err != nil {
				c.fail("invalid hexadecimal bytes")
			}
			return roLit(rovBytes(raw))
		}
	case "literal":
		// Large typed list/range/object literals have a public JSON value
		// representation. It is data, never an executable instruction escape.
		if c.token == scanner.String {
			raw := c.stringValue()
			v := recipeOrderedValue{}
			if err := recipeValidateJSON([]byte(raw)); err != nil {
				c.fail("invalid literal JSON: " + err.Error())
			} else if err := recipeLineCheckLiteral([]byte(raw), 0); err != nil {
				c.fail(err.Error())
			} else if err := json.Unmarshal([]byte(raw), &v); err != nil {
				c.fail(err.Error())
			}
			return roLit(v)
		}
	}
	c.expect("(")
	args := []recipeOrderedExpr{}
	if !c.accept(")") {
		for c.err == nil {
			args = append(args, c.expr(depth+1))
			if c.accept(")") {
				break
			}
			c.expect(",")
		}
	}
	return roCall(name, args...)
}
