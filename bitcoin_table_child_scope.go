package main

import (
	"fmt"
	"strconv"
)

// A sparse coordinate is a uint32 or JSON null. Store it inline so a
// large witness column does not allocate a pointer for every row.
type childCoordinate int64

func (n *childCoordinate) UnmarshalJSON(raw []byte) error {
	if string(raw) == "null" {
		*n = -1
		return nil
	}
	value, err := strconv.ParseUint(string(raw), 10, 32)
	if err != nil {
		return err
	}
	*n = childCoordinate(value)
	return nil
}

// The original parent order follows the wire: input scripts, output
// scripts, then witness stacks within each transaction. A skipped parent
// can have zero children, so positions need only increase, not be adjacent.
func childParentOrder(parent string, pos [5]int64) ([5]int64, bool) {
	tx, in, out, item, token := pos[0], pos[1], pos[2], pos[3], pos[4]
	order := [5]int64{tx, -1, -1, item, token}
	if in >= 0 && out >= 0 || item >= 0 && in < 0 {
		return order, false
	}
	switch {
	case item >= 0:
		order[1], order[2] = 2, in
	case out >= 0:
		order[1], order[2] = 1, out
	case in >= 0:
		order[1], order[2] = 0, in
	}
	if token >= 0 {
		return order, parent == "script" && order[1] >= 0
	}
	switch parent {
	case "blocks", "transactions":
		return order, order[1] < 0
	case "inputs":
		return order, order[1] == 0
	case "outputs":
		return order, order[1] == 1
	case "witnesses":
		return order, order[1] == 2
	}
	return order, false
}

// Restrict an existing saved child table to an ancestor's original
// position. A witness script and an input script may share token numbers.
type childParentScope struct {
	Height  int64   `json:"height"`
	Hash    string  `json:"block_hash"`
	Tx      *uint32 `json:"tx_index,omitempty"`
	Input   *uint32 `json:"input_index,omitempty"`
	Output  *uint32 `json:"output_index,omitempty"`
	Witness *uint32 `json:"item_index,omitempty"`
	Token   *uint32 `json:"token_index,omitempty"`
}

func (w childParentScope) matches(p [5]int64) bool {
	for i, want := range []*uint32{w.Tx, w.Input, w.Output, w.Witness, w.Token} {
		if want != nil && int64(*want) != p[i] {
			return false
		}
	}
	return w.Token == nil || w.Witness != nil || p[3] < 0
}
func (q *childPageRequest) prepare(fields map[string]bool) error {
	if q.Focus != "" && !fields[q.Focus] {
		return fmt.Errorf("select a saved child field")
	}
	r := (globalRequest{From: q.From, To: q.To}).bounds()
	if r.From < 0 || r.To < r.From || r.To > 1<<32-1 {
		return fmt.Errorf("choose a valid block range")
	}
	if w := q.Within; w != nil {
		if w.Height < 0 || w.Height > 1<<32-1 || !recipeStoreHashValid(w.Hash) ||
			w.Input != nil && w.Output != nil || w.Witness != nil && w.Input == nil ||
			(w.Input != nil || w.Output != nil) && w.Tx == nil || w.Token != nil && w.Input == nil && w.Output == nil {
			return fmt.Errorf("select a valid parent position")
		}
	}
	if s := q.Search; s != nil {
		if s.Kind == "" {
			s.Kind = "text"
		}
		lower := &secondaryValue{Kind: s.Kind, Value: s.Value}
		upper := lower
		if s.Upper != nil {
			if len(*s.Upper) > 65536 {
				return fmt.Errorf("shorten the upper bound")
			}
			upper = &secondaryValue{Kind: s.Kind, Value: *s.Upper}
		}
		if s.NoLower {
			lower = nil
		}
		if s.Upper == nil && s.NoLower {
			return fmt.Errorf("choose a valid upper bound")
		}
		if s.Above {
			upper = nil
		}
		if lower == nil && upper == nil {
			return fmt.Errorf("choose at least one filter boundary")
		}
		var err error
		q.seek, err = (secondaryRequest{Lower: lower, Upper: upper}).seek()
		return err
	}
	return nil
}
func (q childPageRequest) contains(h int64) bool {
	return (q.From == nil || h >= *q.From) && (q.To == nil || h <= *q.To) && (q.Within == nil || q.Within.Height == h)
}
func (q childPageRequest) clip(spans []bitcoinSpan) []bitcoinSpan {
	if q.From == nil && q.To == nil && q.Within == nil {
		return spans
	}
	r := (globalRequest{From: q.From, To: q.To}).bounds()
	if w := q.Within; w != nil {
		r.From = max(r.From, w.Height)
		r.To = min(r.To, w.Height)
	}
	out := []bitcoinSpan{}
	for _, s := range spans {
		s.From = max(s.From, r.From)
		s.To = min(s.To, r.To)
		if s.From <= s.To {
			out = append(out, s)
		}
	}
	return out
}
