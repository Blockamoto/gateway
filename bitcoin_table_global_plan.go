package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Merge by immutable position, never by row number within a saved file.
// The current page and one active part per intersecting projection suffice.
// Disjoint ranges stay closed until reached, including in reverse order.
type globalPlan struct {
	ctx                    context.Context
	q                      globalRequest
	out                    *globalPage
	pin                    tableStorePin
	bounds                 bitcoinSpan
	scan                   bitcoinSpan
	seeks                  []secondarySeek
	pending, active, joins []*globalCursor
	remaining              int
	reverse                bool
	crossCheck             bool
	denseHeaders           *bitcoinSpan
}

func newGlobalPlan(ctx context.Context, q globalRequest, out *globalPage, pin tableStorePin) *globalPlan {
	p := &globalPlan{ctx: ctx, q: q, out: out, pin: pin, bounds: q.bounds(), reverse: q.Order == "desc", remaining: 16 << 20}
	p.scan = p.bounds
	for _, f := range q.Where {
		s, _ := (secondaryRequest{Lower: f.Lower, Upper: f.Upper}).seek()
		p.seeks = append(p.seeks, s)
		// A height filter can narrow the reads without changing the saved
		// coverage reported to the user. Only trust original row positions.
		if f.Key == "position:height" || f.Key == "blocks.height" && q.Group == "blocks" && q.originalHeight() {
			for i, v := range []*secondaryValue{f.Lower, f.Upper} {
				if v == nil {
					continue
				}
				if v.Kind != "integer" {
					p.scan.To = -1
					break
				}
				// The request already passed seek validation. For arbitrary
				// precision integers ParseInt saturates outside int64, safely
				// beyond the valid 32-bit height domain on either side.
				n, _ := strconv.ParseInt(v.Value, 10, 64)
				if i == 0 {
					p.scan.From = max(p.scan.From, n)
				} else {
					p.scan.To = min(p.scan.To, n)
				}
			}
		}
	}
	return p
}

func (q globalRequest) originalHeight() bool {
	for _, s := range q.Sources {
		for _, c := range s.Columns {
			if c.Key == "blocks.height" && c.Field != "height" {
				return false
			}
		}
	}
	return true
}

// A saved witness or script can be larger than the maximum secondary key.
// Compare text directly so unrelated large values cannot break a scan. The
// first different UTF-16 unit determines order, just as in a saved lookup.
func compareGlobalText(a, b string) int {
	for len(a) > 0 && len(b) > 0 {
		x, n := utf8.DecodeRuneInString(a)
		y, m := utf8.DecodeRuneInString(b)
		if x != y {
			// Two supplementary code points sort in rune order. If only
			// one is supplementary, compare its high surrogate to the BMP.
			if x > 0xffff && y <= 0xffff {
				x, _ = utf16.EncodeRune(x)
			} else if y > 0xffff && x <= 0xffff {
				y, _ = utf16.EncodeRune(y)
			}
			return cmp.Compare(x, y)
		}
		a, b = a[n:], b[m:]
	}
	return cmp.Compare(len(a), len(b))
}

func (p *globalPlan) matches(i int, raw any) (bool, error) {
	v, err := secondaryScalar(raw)
	if err != nil || v.Kind == "" {
		return false, err
	}
	s := p.seeks[i]
	if v.Kind == "text" {
		f := p.q.Where[i]
		if f.Lower != nil && f.Upper != nil && *f.Lower == *f.Upper {
			return v == *f.Lower, nil
		}
		return (f.Lower == nil || f.Lower.Kind == "text" && compareGlobalText(v.Value, f.Lower.Value) >= 0) &&
			(f.Upper == nil || f.Upper.Kind == "text" && compareGlobalText(v.Value, f.Upper.Value) <= 0), nil
	}
	key, err := v.encode()
	return !s.below(key) && !s.above(key), err
}

// Older receipts can hold large plain JSON integers. Browser JSON parsing
// rounds them before the grid sees them. Use the workbook's exact integer
// encoding only at the response boundary, after comparison and lookup.
func globalBrowserValue(v any) any {
	const safe = 1<<53 - 1
	switch n := v.(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil && i >= -safe && i <= safe || strings.ContainsAny(string(n), ".eE") {
			return v
		}
	case int64:
		if n >= -safe && n <= safe {
			return v
		}
	case uint64:
		if n <= safe {
			return v
		}
	case int:
		if int64(n) >= -safe && int64(n) <= safe {
			return v
		}
	case uint:
		if uint64(n) <= safe {
			return v
		}
	default:
		return v
	}
	return map[string]any{"$integer": fmt.Sprint(v)}
}

func (p *globalPlan) before(a, b globalPosition) bool {
	if p.reverse {
		return slices.Compare(a[:], b[:]) > 0
	}
	return slices.Compare(a[:], b[:]) < 0
}
func (p *globalPlan) recordMode(mode string) {
	if p.out.SearchMode == "" {
		p.out.SearchMode = mode
	} else if p.out.SearchMode != mode {
		p.out.SearchMode = "mixed"
	}
}

func (p *globalPlan) include(b globalBinding, d secondaryData, open func() (secondaryData, error)) error {
	if d.Scope.Partial && d.Scope.SourceState != "" {
		note := fmt.Sprintf("Verified through block %d of %d · %s", d.To, d.Scope.TargetTo, d.Scope.SourceState)
		if !slices.Contains(p.out.Warnings, note) {
			p.out.Warnings = append(p.out.Warnings, note)
		}
	}
	var groups []*globalCursor
	for _, f := range b.Columns {
		if err := p.ctx.Err(); err != nil {
			return err
		}
		if !d.allows(b.Table, f.Field) {
			return fmt.Errorf("the saved %s column is no longer available", f.Field)
		}
		var spans []bitcoinSpan
		// Ordinals are relative to the full stored column, even when the
		// requested slice of two columns covers the very same heights.
		full := d.coverage(b.Table, f.Field).Coverage
		for _, r := range full {
			r.From = max(r.From, p.bounds.From)
			r.To = min(r.To, p.bounds.To)
			if r.To >= r.From {
				spans = append(spans, r)
			}
		}
		if len(spans) == 0 {
			continue
		}
		p.out.FieldCoverage[f.Key] = append(p.out.FieldCoverage[f.Key], spans...)
		var c *globalCursor
		for _, prior := range groups {
			if slices.Equal(prior.fullSpans, full) {
				c = prior
				break
			}
		}
		if c == nil {
			c = &globalCursor{plan: p, spans: spans, reverse: p.reverse, binding: globalBinding{Source: b.Source, Table: b.Table}, columns: map[string]string{}}
			c.fullSpans = full
			if open != nil && (b.Source.Kind == "calculation" || b.Source.Kind == "live-calculation") {
				// Don't retain the decoded payload of every calculation in the catalogue.
				c.reopen = open
			} else {
				c.data = d
			}
			groups = append(groups, c)
		}
		c.binding.Columns = append(c.binding.Columns, f)
		c.columns[f.Key] = f.Field
	}
	for _, c := range groups {
		p.out.Coverage = append(p.out.Coverage, c.spans...)
		c.driver = true
		if len(p.q.Where) > 0 {
			c.filter = c.columns[p.q.Where[0].Key]
			c.driver = c.filter != ""
		} else if p.q.Focus != "" {
			c.driver = c.columns[p.q.Focus] != ""
		}
		// A contiguous verified header prefix already supplies one row
		// per block. Join body columns only at displayed heights. Preserve
		// independent drivers for calculations and uncovered ranges.
		if c.driver && len(p.seeks) == 0 && (b.Table == "header" || b.Source.Kind == "hashes") {
			if b.Source.Kind == "" && len(c.spans) == 1 {
				p.denseHeaders = &c.spans[0]
			} else if h := p.denseHeaders; h != nil && c.spans[0].From >= h.From && c.spans[len(c.spans)-1].To <= h.To {
				c.driver = false
			}
		}
		if c.driver {
			p.pending = append(p.pending, c)
			continue
		}
		// Only secondary predicates and displayed columns need joining.
		needed := false
		for _, key := range p.q.Fields {
			if c.columns[key] != "" {
				needed = true
				break
			}
		}
		for _, f := range p.q.Where {
			if c.columns[f.Key] != "" {
				needed = true
				break
			}
		}
		if needed {
			p.joins = append(p.joins, c)
		}
	}
	return nil
}

// A pending cursor has no open chunk. Its earliest possible position is a
// lower bound, allowing counts from a disjoint part to be taken in one step.
func (c *globalCursor) edge() globalPosition {
	if c.reverse {
		const hi = 1 << 40
		return globalPosition{c.spans[len(c.spans)-1].To, hi, hi, hi, hi, hi}
	}
	return globalPosition{c.spans[0].From, -1, -1, -1, -1, -1}
}

// A search produces candidate positions, not a way to pick one of two
// inconsistent saved values. A non-matching receipt might still contain
// the same coordinate. Check it lazily and use the regular merge checks.
// Disjoint intervals and unique keys have no extra query cost.
func (p *globalPlan) crossCheckFilters() {
	if len(p.seeks) == 0 || len(p.pending) < 2 {
		return
	}
	for _, c := range p.pending {
		for _, other := range p.pending {
			if c == other || c.spans[0].From > other.spans[len(other.spans)-1].To ||
				other.spans[0].From > c.spans[len(c.spans)-1].To {
				continue
			}
			candidate := *c
			candidate.driver = false
			candidate.filtered = c
			candidate.filter = ""
			p.joins = append(p.joins, &candidate)
			p.crossCheck = true
			break
		}
	}
}

func (p *globalPlan) run() error {
	p.crossCheckFilters()
	p.out.Coverage = childCoverage(p.out.Coverage)
	for name, spans := range p.out.FieldCoverage {
		p.out.FieldCoverage[name] = childCoverage(spans)
	}
	slices.SortFunc(p.pending, func(a, b *globalCursor) int {
		x, y := a.edge(), b.edge()
		if p.reverse {
			x, y = y, x
		}
		return slices.Compare(x[:], y[:])
	})
	var tied []*globalCursor
	for len(p.active)+len(p.pending) > 0 {
		if err := p.ctx.Err(); err != nil {
			return err
		}
		var pos, next globalPosition
		hasNext := false
		tied = tied[:0]
		for _, c := range p.active {
			if len(tied) == 0 || p.before(c.pos, pos) {
				if len(tied) > 0 {
					next, hasNext = pos, true
				}
				pos = c.pos
				tied = append(tied[:0], c)
			} else if c.pos == pos {
				tied = append(tied, c)
			} else if !hasNext || p.before(c.pos, next) {
				next, hasNext = c.pos, true
			}
		}
		if len(p.pending) > 0 {
			c := p.pending[0]
			edge := c.edge()
			if len(tied) == 0 || !p.before(pos, edge) {
				p.pending = p.pending[1:]
				if err := c.begin(); err != nil {
					return err
				}
				if !c.done {
					p.active = append(p.active, c)
				}
				continue
			}
			if !hasNext || p.before(edge, next) {
				next, hasNext = edge, true
			}
		}
		n := 1
		// Once this part cannot intersect another range, use its count rather
		// than reading every value to reach an offset or count the remaining rows.
		if len(tied) == 1 && len(p.seeks) == 0 && (p.out.Total < p.q.Offset || len(p.out.Rows) >= p.q.Limit) &&
			(tied[0].binding.Source.Kind != "calculation" && tied[0].binding.Source.Kind != "live-calculation") {
			c := tied[0]
			n = c.end - c.at
			if hasNext {
				var err error
				n, err = c.before(next)
				if err != nil {
					return err
				}
			}
			if p.out.Total < p.q.Offset {
				n = min(n, int(p.q.Offset-p.out.Total))
			}
			p.out.Total += int64(n)
		} else if err := p.visit(pos, tied); err != nil {
			return err
		}
		for _, c := range tied {
			if err := c.advance(n); err != nil {
				return err
			}
		}
		p.active = slices.DeleteFunc(p.active, func(c *globalCursor) bool { return c.done })
	}
	return p.ctx.Err()
}

func (p *globalPlan) visit(pos globalPosition, drivers []*globalCursor) error {
	display := p.out.Total >= p.q.Offset && len(p.out.Rows) < p.q.Limit
	// The primary seek has already been checked. A secondary predicate can
	// use a field projected by another calculation at this same coordinate.
	countOnly := !display && (len(p.seeks) == 0 || len(p.seeks) == 1 && (p.q.Focus == "" || p.q.Focus == p.q.Where[0].Key))
	if countOnly && !p.crossCheck {
		p.out.Total++
		return nil
	}
	sources := drivers
	for _, c := range p.joins {
		if c.done || countOnly && c.filtered == nil {
			continue
		}
		if d := c.filtered; d != nil && d.initialized && !d.done && d.pos == pos {
			// The matching cursor already supplies this value.
			continue
		}
		first, last := c.spans[0].From, c.spans[len(c.spans)-1].To
		if p.reverse && pos[0] < first || !p.reverse && pos[0] > last {
			c.release()
			continue
		}
		if pos[0] < first || pos[0] > last {
			continue
		}
		matched, err := c.align(pos)
		if err != nil {
			return err
		}
		if matched {
			sources = append(sources, c)
		}
	}
	row := globalRow{Values: bitcoinRow{}}
	for _, c := range sources {
		loc, err := c.base.Locate(c.rowAt(c.at))
		if err != nil {
			return err
		}
		actual, err := globalOrder(p.q.Group, loc)
		if err != nil || actual != pos {
			return fmt.Errorf("invalid saved location at block %d", pos[0])
		}
		if row.Position != nil {
			// Join by anchored block and original position. An optional ID
			// may add information, never replace a conflicting identity.
			known, supplied := row.Position["txid"], loc["txid"]
			if loc["block_hash"] != row.Position["block_hash"] || known != nil && supplied != nil && known != supplied {
				return fmt.Errorf("different saved parent identities at block %d", pos[0])
			}
			if known != nil {
				continue
			}
		}
		row.Position = loc
	}
	read := func(key string) (any, bool, error) {
		if v, ok := row.Values[key]; ok {
			return v, true, nil
		}
		var current any
		found := false
		for _, c := range sources {
			name, ok := c.columns[key]
			if !ok {
				continue
			}
			col, err := c.column(name)
			if err != nil {
				return nil, false, err
			}
			v, err := col.At(c.rowAt(c.at))
			if err != nil {
				return nil, false, err
			}
			if found {
				a, e := secondaryScalar(current)
				b, f := secondaryScalar(v)
				if e != nil || f != nil || a != b {
					return nil, false, fmt.Errorf("conflicting saved values for %s at block %d", key, pos[0])
				}
			}
			found, current = true, v
		}
		if found {
			row.Values[key] = current
		}
		return current, found, nil
	}
	if p.q.Focus != "" {
		if _, ok, err := read(p.q.Focus); err != nil || !ok {
			return err
		}
	}
	for i, filter := range p.q.Where {
		raw, ok, err := read(filter.Key)
		if err != nil || !ok {
			return err
		}
		if match, err := p.matches(i, raw); err != nil || !match {
			return err
		}
	}
	p.out.Total++
	if !display {
		return nil
	}
	for _, key := range p.q.Fields {
		if _, _, err := read(key); err != nil {
			return err
		}
	}
	for _, filter := range p.q.Where {
		if !slices.Contains(p.q.Fields, filter.Key) {
			delete(row.Values, filter.Key)
		}
	}
	for key, value := range row.Values {
		row.Values[key] = globalBrowserValue(value)
	}
	raw, err := json.Marshal(row)
	if err != nil {
		return err
	}
	p.remaining -= len(raw)
	if p.remaining < 0 {
		return fmt.Errorf("this page exceeds 16 MiB. Open a single field or reduce the page size")
	}
	p.out.Rows = append(p.out.Rows, row)
	return nil
}
