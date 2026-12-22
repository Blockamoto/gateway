package main

import (
	"./internal/updateapply"
	"cmp"
	"context"
	"fmt"
	"slices"
	"sort"
)

// The wire order within a transaction is input scripts, output scripts,
// then witness stacks. Token zero in two different scripts is never a join.
type globalPosition [6]int64 // height, tx, script source, input/output, item, token

func (r *secondaryBitcoinRow) globalPosition() globalPosition {
	p := globalPosition{r.set.meta.From + int64(r.block), -1, -1, -1, -1, -1}
	if r.header {
		return p
	}
	p[1] = int64(r.set.transactions[r.tx].Index)
	if r.input != nil {
		p[2], p[3] = 0, int64(r.input.Index)
	}
	if r.output != nil {
		p[2], p[3] = 1, int64(r.output.Index)
	}
	if r.witness != nil {
		p[2], p[4] = 2, int64(r.witness.Index)
	}
	if r.op != nil {
		p[5] = int64(r.op[1])
	}
	return p
}

func globalOrder(group string, row bitcoinRow) (globalPosition, error) {
	bad := func() error { return fmt.Errorf("invalid original position in saved %s", group) }
	get := func(k string) int64 {
		switch v := row[k].(type) {
		case uint32:
			return int64(v)
		case int64:
			return v
		case int:
			return int64(v)
		}
		return -1
	}
	p := globalPosition{get("height"), get("tx_index"), -1, -1, get("item_index"), get("token_index")}
	if p[0] < 0 || !recipeStoreHashValid(asGlobalString(row["block_hash"])) || row["occurrence"] != nil {
		return p, bad()
	}
	if group == "blocks" || group == "headers" {
		if p[1] >= 0 {
			return p, bad()
		}
		return p, nil
	}
	// Original transaction order is the address. Only some projections
	// retain the ID. Validate it whenever supplied, including empty text.
	if _, hasID := row["txid"]; p[1] < 0 || hasID && !recipeStoreHashValid(asGlobalString(row["txid"])) {
		return p, bad()
	}
	in, out := get("input_index"), get("output_index")
	if in >= 0 && out >= 0 || p[4] >= 0 && in < 0 {
		return p, bad()
	}
	if in >= 0 {
		p[2], p[3] = 0, in
	}
	if out >= 0 {
		p[2], p[3] = 1, out
	}
	if p[4] >= 0 {
		p[2] = 2
	}
	if group == "transactions" && p[2] != -1 || group == "inputs" && p[2] != 0 || group == "outputs" && p[2] != 1 ||
		group == "witnesses" && p[2] != 2 || (group == "script") != (p[5] >= 0) || group == "script" && p[2] < 0 {
		return p, bad()
	}
	return p, nil
}

func asGlobalString(v any) string { s, _ := v.(string); return s }

// One cursor represents columns with identical height coverage from one
// source. A sparse backfill may therefore contribute several cursors.
type globalCursor struct {
	plan      *globalPlan
	binding   globalBinding
	columns   map[string]string
	spans     []bitcoinSpan
	fullSpans []bitcoinSpan
	data      secondaryData
	reopen    func() (secondaryData, error)
	driver    bool
	filter    string
	// A duplicate projection checks a matching coordinate against its
	// unfiltered value when its filtered cursor omitted that coordinate.
	filtered    *globalCursor
	lookup      *secondaryManifest
	reverse     bool
	part, stop  int
	blocks      bitcoinSpan
	open        func(context.Context, string, string) (secondaryRows, error)
	fields      map[string]secondaryRows
	base        secondaryRows
	hits        []secondaryEntry
	at, end     int
	pos         globalPosition
	done        bool
	initialized bool
}

func (c *globalCursor) column(name string) (secondaryRows, error) {
	if rows, ok := c.fields[name]; ok {
		return rows, nil
	}
	rows, err := c.open(c.plan.ctx, c.binding.Table, name)
	if err != nil {
		return rows, err
	}
	if len(c.fields) > 0 && rows.Count != c.base.Count {
		return rows, fmt.Errorf("saved column positions disagree")
	}
	c.fields[name] = rows
	return rows, nil
}

func (c *globalCursor) index() error {
	p := c.plan
	src := c.binding.Source
	if !src.valid() {
		p.recordMode("scan")
		return nil
	}
	id := (secondaryManifest{Source: src, Table: c.binding.Table, Field: c.filter}).id()
	idx, err := loadSecondaryIndex(p.pin, src, id)
	if err != nil {
		return err
	}
	if idx.tag != "" {
		switch idx.info(src, c.data).State {
		case "damaged":
			return errSecondaryShard
		case "ready":
			m := &idx.manifest
			if m.Table != c.binding.Table || m.Field != c.filter || m.Source != src || m.pieceCount() != c.data.partCount() {
				return errSecondaryShard
			}
			if err := updateapply.CheckPath(m.shardDir(p.pin)); err != nil {
				return err
			}
			c.lookup = m
			p.recordMode("index")
			return nil
		}
	}
	p.recordMode("scan")
	return nil
}

func (c *globalCursor) begin() error {
	c.initialized = true
	if c.plan.scan.To < c.plan.scan.From || c.plan.scan.To < c.spans[0].From || c.plan.scan.From > c.spans[len(c.spans)-1].To {
		c.release()
		return nil
	}
	if c.reopen != nil {
		data, err := c.reopen()
		if err != nil {
			return err
		}
		c.data = data
	}
	if c.filter != "" {
		if err := c.index(); err != nil {
			return err
		}
	}
	return c.seekRange()
}

func (c *globalCursor) segmented() bool {
	return c.binding.Source.Kind == "segments" || c.binding.Source.Kind == "live"
}

// Locate the chunk by its checked directory entry. The service has already
// verified the complete source and pinned its revision. Opening a selected
// chunk still rechecks its bytes and the headers on the selected chain.
func (c *globalCursor) partAt(height int64) (int, error) {
	lo, hi := 0, c.data.partCount()
	for lo < hi {
		mid := lo + (hi-lo)/2
		part, err := c.data.part(c.plan.ctx, mid)
		if err != nil {
			return 0, err
		}
		if height < part.blocks.From {
			hi = mid
		} else if height > part.blocks.To {
			lo = mid + 1
		} else {
			return mid, nil
		}
	}
	return 0, errTableSegmentDamage
}

func (c *globalCursor) seekRange() error {
	lo, hi := max(c.plan.scan.From, c.data.From), min(c.plan.scan.To, c.data.To)
	if lo > hi || c.data.partCount() == 0 {
		c.release()
		return nil
	}
	first, last := 0, c.data.partCount()-1
	if c.segmented() && last > 0 {
		var err error
		if lo > c.data.From {
			first, err = c.partAt(lo)
			if err != nil {
				return err
			}
		}
		if hi == lo {
			last = first
		} else if hi < c.data.To {
			last, err = c.partAt(hi)
			if err != nil {
				return err
			}
		}
	}
	c.part, c.stop = first-1, last+1
	if c.reverse {
		c.part, c.stop = last+1, first-1
	}
	c.at, c.end = 0, 0
	return c.advance(0)
}

func (c *globalCursor) release() {
	c.done = true
	c.data = secondaryData{}
	c.fields = nil
	c.base = secondaryRows{}
	c.hits = nil
	c.open = nil
	c.lookup = nil
}

func (c *globalCursor) openPart(part secondaryPart) error {
	var err error
	c.blocks, c.open = part.blocks, part.Open
	if part.batch != nil {
		c.open, err = part.batch(c.plan.ctx)
		if err != nil {
			return err
		}
	}
	c.fields = map[string]secondaryRows{}
	name := c.filter
	if name == "" {
		name = c.binding.Columns[0].Field
		if _, ok := c.columns["position:height"]; ok {
			name = "height"
		}
	}
	c.base, err = c.column(name)
	if err != nil {
		return err
	}
	c.at, c.end = 0, int(c.base.Count)
	if c.hits != nil {
		c.end = len(c.hits)
	}
	return nil
}

// Browse indexes in primary order, even if their keys are in another order.
// Only one part's candidates are held. Every hit is checked against its
// actual saved key before it can contribute to the count or result page.
func (c *globalCursor) load() error {
	p := c.plan
	c.fields = nil
	c.base = secondaryRows{}
	c.hits = nil
	c.open = nil
	for {
		if err := p.ctx.Err(); err != nil {
			return err
		}
		if c.reverse {
			c.part--
		} else {
			c.part++
		}
		if c.part == c.stop {
			c.release()
			return nil
		}
		part, err := c.data.part(p.ctx, c.part)
		if err != nil {
			return err
		}
		var count uint32
		if c.lookup != nil {
			m := c.lookup
			piece, err := m.piece(p.ctx, p.pin, c.part)
			if err != nil || piece.Revision != part.Revision {
				return errSecondaryShard
			}
			seek := p.seeks[0]
			if piece.outside(seek) {
				continue
			}
			hits, err := readSecondaryShard(p.ctx, m.shardDir(p.pin), m.binding(part.Revision), piece.Shard, seek, int(piece.Rows))
			if err != nil {
				return err
			}
			if len(hits) == 0 {
				continue
			}
			slices.SortFunc(hits, func(a, b secondaryEntry) int { return cmp.Compare(a.Row, b.Row) })
			for i, v := range hits {
				if v.Row >= piece.Rows || i > 0 && hits[i-1].Row == v.Row {
					return errSecondaryShard
				}
			}
			c.hits, count = hits, piece.Rows
		}
		if err = c.openPart(part); err != nil {
			return err
		}
		if c.lookup != nil && count != c.base.Count {
			return errSecondaryShard
		}
		if c.end == 0 {
			continue
		}
		// Seek directly into the part for a requested block interval.
		n := c.end
		height := func(i int) (int64, error) {
			a, e := c.orderAt(i)
			return a[0], e
		}
		first, err := height(0)
		if err != nil {
			return err
		}
		last, err := height(n - 1)
		if err != nil {
			return err
		}
		if c.reverse {
			first, last = last, first
		}
		if first > last {
			return fmt.Errorf("invalid saved source order")
		}
		if last < p.scan.From || first > p.scan.To {
			continue
		}
		if first < p.scan.From || last > p.scan.To {
			edge := func(x int64, beyond bool) int {
				return sort.Search(n, func(i int) bool {
					if err != nil {
						return true
					}
					var h int64
					h, err = height(i)
					if c.reverse {
						return h < x || beyond && h == x
					}
					return h > x || beyond && h == x
				})
			}
			if c.reverse {
				c.at, c.end = edge(p.scan.To, true), edge(p.scan.From, false)
			} else {
				c.at, c.end = edge(p.scan.From, true), edge(p.scan.To, false)
			}
			if err != nil {
				return err
			}
			if c.at >= c.end {
				continue
			}
		}
		return nil
	}
}

func (c *globalCursor) indexAt(i int) int {
	if !c.reverse {
		return i
	}
	if c.hits != nil {
		return len(c.hits) - 1 - i
	}
	return int(c.base.Count) - 1 - i
}
func (c *globalCursor) rowAt(i int) uint32 {
	n := c.indexAt(i)
	if c.hits != nil {
		return c.hits[n].Row
	}
	return uint32(n)
}
func (c *globalCursor) orderAt(i int) (globalPosition, error) {
	row := c.rowAt(i)
	if c.base.order != nil {
		return c.base.order(row)
	}
	v, err := c.base.Locate(row)
	if err != nil {
		return globalPosition{}, err
	}
	return globalOrder(c.plan.q.Group, v)
}

func (c *globalCursor) advance(n int) error {
	old, check := c.pos, n > 0
	c.at += n
	for {
		if c.at >= c.end {
			if err := c.load(); err != nil || c.done {
				return err
			}
		}
		if c.at%256 == 0 && c.plan.ctx.Err() != nil {
			return c.plan.ctx.Err()
		}
		if c.filter != "" {
			if c.hits != nil {
				key, _, err := c.base.keyAt(c.rowAt(c.at))
				if err != nil {
					return err
				}
				seek := c.plan.seeks[0]
				if key == "" || c.hits[c.indexAt(c.at)].Key != key || seek.below(key) || seek.above(key) {
					return errSecondaryShard
				}
			} else {
				raw, err := c.base.At(c.rowAt(c.at))
				if err != nil {
					return err
				}
				match, err := c.plan.matches(0, raw)
				if err != nil {
					return err
				}
				if !match {
					c.at++
					continue
				}
			}
		}
		pos, err := c.orderAt(c.at)
		if err != nil {
			return err
		}
		if check && !c.plan.before(old, pos) {
			return fmt.Errorf("duplicate or reordered position in saved %s", c.plan.q.Group)
		}
		c.pos = pos
		return nil
	}
}

// A projection which does not contain the search key is a left join. Skip
// directly to each matching coordinate without scanning its unrelated cells.
func (c *globalCursor) align(target globalPosition) (bool, error) {
	if c.segmented() {
		// A segment is bounded by height. If it lacks the target (or
		// has no rows at all), no other segment can supply this cell.
		if !c.initialized || target[0] < c.blocks.From || target[0] > c.blocks.To {
			idx, err := c.partAt(target[0])
			if err != nil {
				return false, err
			}
			part, err := c.data.part(c.plan.ctx, idx)
			if err != nil {
				return false, err
			}
			if err = c.openPart(part); err != nil {
				return false, err
			}
			c.initialized = true
		}
		n, err := c.lowerBound(target)
		c.at += n
		if err != nil || c.at == c.end {
			return false, err
		}
		c.pos, err = c.orderAt(c.at)
		return c.pos == target, err
	}
	if !c.initialized {
		if err := c.begin(); err != nil {
			return false, err
		}
	}
	for !c.done && c.plan.before(c.pos, target) {
		n, err := c.before(target)
		if err != nil {
			return false, err
		}
		if err = c.advance(n); err != nil {
			return false, err
		}
	}
	return !c.done && c.pos == target, nil
}
func (c *globalCursor) before(target globalPosition) (int, error) {
	n, err := c.lowerBound(target)
	if err == nil && n == 0 {
		return 0, fmt.Errorf("inconsistent saved order")
	}
	return n, err
}
func (c *globalCursor) lowerBound(target globalPosition) (int, error) {
	var err error
	n := sort.Search(c.end-c.at, func(i int) bool {
		if err != nil {
			return true
		}
		var pos globalPosition
		pos, err = c.orderAt(c.at + i)
		return !c.plan.before(pos, target)
	})
	return n, err
}
