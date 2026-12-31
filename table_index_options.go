package main

// A Boolean setup question is a declaration, never a callback from a row.
// Resolve it to an integer literal before the expression compiler runs.
// The original source and every chosen answer stay bound to the revision.
import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const optionContract = "gateway.index.options/1"
const maxIndexOptions = 16

type indexOption struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Default bool   `json:"default"`
}
type optionAnswers map[string]bool

func (o *optionAnswers) UnmarshalJSON(data []byte) error {
	var raw map[string]*bool
	if err := json.Unmarshal(data, &raw); err != nil || raw == nil || len(raw) > maxIndexOptions {
		return errors.New("supply a set of checkbox answers")
	}
	answers := make(optionAnswers, len(raw))
	for k, v := range raw {
		if v == nil || !optionName.MatchString(k) {
			return errors.New("each option needs a name and a true or false answer")
		}
		answers[k] = *v
	}
	*o = answers
	return nil
}

var optionName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
var declareOption = regexp.MustCompile(`^OPTION_BOOL\s*\((.*)\)$`)
var optionUse = regexp.MustCompile(`\bOPTION\s*\(\s*"([a-z][a-z0-9_]{0,39})"\s*\)`)
var optionToken = regexp.MustCompile(`\bOPTION(_BOOL)?\s*\(`)

func indexOptionSource(d streamDefinition) (streamDefinition, []indexOption, error) {
	var options []indexOption
	plain := d
	plain.Functions = nil
	answers := optionAnswers{}
	seenLabel := map[string]bool{}
	for _, fn := range d.Functions {
		match := declareOption.FindStringSubmatch(strings.TrimSpace(fn))
		if match == nil {
			plain.Functions = append(plain.Functions, fn)
			continue
		}
		var args []json.RawMessage
		var o indexOption
		if err := json.Unmarshal([]byte("["+match[1]+"]"), &args); err != nil || len(args) != 3 ||
			json.Unmarshal(args[0], &o.Key) != nil || json.Unmarshal(args[1], &o.Label) != nil ||
			(string(args[2]) != "true" && string(args[2]) != "false") || !optionName.MatchString(o.Key) ||
			strings.TrimSpace(o.Label) == "" || strings.TrimSpace(o.Label) != o.Label || utf8.RuneCountInString(o.Label) > 120 ||
			strings.IndexFunc(o.Label, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf) }) >= 0 {
			return d, nil, errors.New(`use OPTION_BOOL("key", "Short question", false) on its own line. Use lower-case letters, digits and underscores in the key`)
		}
		if _, ok := answers[o.Key]; ok || seenLabel[strings.ToLower(o.Label)] || len(options) >= maxIndexOptions {
			return d, nil, errors.New("choose up to 16 different checkbox names and labels")
		}
		seenLabel[strings.ToLower(o.Label)] = true
		o.Default = string(args[2]) == "true"
		answers[o.Key] = o.Default
		options = append(options, o)
	}
	if len(d.Answers) > 0 && len(d.Answers) != len(options) {
		return d, nil, errors.New("check the answer to every declared option")
	}
	for k, v := range d.Answers {
		if _, ok := answers[k]; !ok {
			return d, nil, fmt.Errorf("undeclared option %q", k)
		}
		answers[k] = v
	}
	used := map[string]bool{}
	bind := func(s string) (string, error) {
		var missing string
		s = optionUse.ReplaceAllStringFunc(s, func(t string) string {
			k := optionUse.FindStringSubmatch(t)[1]
			v, ok := answers[k]
			if !ok {
				missing = k
			}
			used[k] = true
			if v {
				return "(1)"
			}
			return "(0)"
		})
		if missing != "" {
			return "", fmt.Errorf("declare %q with OPTION_BOOL first", missing)
		}
		if len(options) > 0 && optionToken.MatchString(s) {
			return "", errors.New(`read a checkbox with OPTION("key")`)
		}
		return s, nil
	}
	for i, v := range plain.Functions {
		expr, e := bind(v)
		if e != nil {
			return d, nil, e
		}
		plain.Functions[i] = expr
	}
	plain.Fields = maps.Clone(d.Fields)
	for name, v := range d.Fields {
		expr, e := bind(v)
		if e != nil {
			return d, nil, e
		}
		plain.Fields[name] = expr
	}
	for _, o := range options {
		if !used[o.Key] {
			return d, nil, fmt.Errorf("use OPTION(%q) in a function or field", o.Key)
		}
	}
	plain.Answers = answers
	return plain, options, nil
}

// Keep all option-free v1 revisions byte-for-byte compatible. Different
// selections (including exports) cannot append to one another's results.
func compileStream(d streamDefinition, columns bool) (*indexProgram, error) {
	bound, opts, e := indexOptionSource(d)
	if e != nil {
		return nil, e
	}
	if len(opts) == 0 {
		return compileBoundStream(d, columns)
	}
	p, e := compileBoundStream(bound, columns)
	if e != nil {
		return nil, e
	}
	d.Answers = bound.Answers
	p.definition = d
	p.options = opts
	p.hash = indexDigest([]any{optionContract, p.hash, d})
	return p, nil
}
