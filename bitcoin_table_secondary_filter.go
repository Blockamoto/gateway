package main

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"./internal/updateapply"
)

type secondaryRequest struct {
	Action    string               `json:"action"`
	Source    secondarySource      `json:"source"`
	Table     string               `json:"table"`
	Field     string               `json:"field"`
	Previous  string               `json:"previous,omitempty"`
	Manual    bool                 `json:"manual,omitempty"`
	Repair    bool                 `json:"repair,omitempty"`
	Lower     *secondaryValue      `json:"lower,omitempty"`
	Upper     *secondaryValue      `json:"upper,omitempty"`
	LowerOpen bool                 `json:"lower_open,omitempty"`
	UpperOpen bool                 `json:"upper_open,omitempty"`
	Reverse   bool                 `json:"reverse,omitempty"`
	Cursor    string               `json:"cursor,omitempty"`
	Limit     int                  `json:"limit,omitempty"`
	Sort      string               `json:"sort,omitempty"`
	Where     []secondaryCondition `json:"where,omitempty"`
	Export    bool                 `json:"export,omitempty"`
}

type secondaryMatch struct {
	Key          secondaryValue `json:"key"`
	Part         int            `json:"part"`
	PartRevision string         `json:"part_revision"`
	Row          uint32         `json:"row"`
	Location     bitcoinRow     `json:"location"`
}

type secondaryPage struct {
	secondaryCoverage
	Source  secondarySource  `json:"source"`
	From    int64            `json:"from"`
	To      int64            `json:"to"`
	Table   string           `json:"table"`
	Field   string           `json:"field"`
	Query   string           `json:"query"`
	Mode    string           `json:"mode"`
	Total   int64            `json:"total"`
	Missing int64            `json:"missing"`
	Rows    []secondaryMatch `json:"rows"`
	Next    string           `json:"next,omitempty"`
}

func (q secondaryRequest) seek() (secondarySeek, error) {
	seek := secondarySeek{LowerOpen: q.LowerOpen, UpperOpen: q.UpperOpen, Reverse: q.Reverse}
	if q.Limit < 0 || q.Limit > 50 || len(q.Cursor) > 96 || q.LowerOpen && q.Lower == nil || q.UpperOpen && q.Upper == nil {
		return seek, fmt.Errorf("use a page of up to 50 rows and valid filter boundaries")
	}
	if err := q.checkColumns(); err != nil {
		return seek, err
	}
	var err error
	if q.Lower != nil {
		if seek.Lower, err = q.Lower.encode(); err != nil {
			return seek, err
		}
	}
	if q.Upper != nil {
		if seek.Upper, err = q.Upper.encode(); err != nil {
			return seek, err
		}
	}
	if q.Lower != nil && q.Upper != nil && (q.Lower.Kind != q.Upper.Kind || seek.Lower > seek.Upper ||
		seek.Lower == seek.Upper && (q.LowerOpen || q.UpperOpen)) {
		return seek, fmt.Errorf("choose bounds of the same type in ascending order with a nonempty range")
	}
	// A one-sided comparison is still typed. Numeric bounds must never
	// pull in text merely because text sorts after numbers.
	if q.Lower != nil && q.Upper == nil {
		switch q.Lower.Kind {
		case "integer":
			seek.Upper = "2"
			seek.UpperOpen = true
		case "text":
			seek.Upper = "3"
			seek.UpperOpen = true
		}
	}
	if q.Upper != nil && q.Lower == nil {
		switch q.Upper.Kind {
		case "text":
			seek.Lower = "2"
		case "boolean":
			seek.Lower = "3"
		}
	}
	return seek, nil
}

func (q secondaryRequest) queryID() string {
	q.Cursor, q.Limit, q.Export = "", 0, false
	raw, _ := json.Marshal(q)
	return secondaryHash("filter/1", string(raw))
}

type secondaryPointer struct {
	part int
	secondaryEntry
}

func (p secondaryPointer) compare(b secondaryPointer) int {
	if c := strings.Compare(p.Key, b.Key); c != 0 {
		return c
	}
	if c := cmp.Compare(p.part, b.part); c != 0 {
		return c
	}
	return cmp.Compare(p.Row, b.Row)
}

func (p secondaryPointer) cursor(query string) string {
	token, _ := hex.DecodeString(query)
	token = binary.BigEndian.AppendUint32(token, uint32(p.part))
	token = binary.BigEndian.AppendUint32(token, p.Row)
	return base64.RawURLEncoding.EncodeToString(token)
}

// Never accept an arbitrary last key from the client. Reopen the primary row
// under the same source and filter, and recover the cursor key from that row.
func (q secondaryRequest) after(ctx context.Context, d secondaryData, seek secondarySeek, query string) (*secondaryPointer, error) {
	if q.Cursor == "" {
		return nil, nil
	}
	token, err := base64.RawURLEncoding.Strict().DecodeString(q.Cursor)
	bad := fmt.Errorf("the saved range or filter changed. Start from the first match")
	if err != nil || len(token) != 40 || hex.EncodeToString(token[:32]) != query {
		return nil, bad
	}
	n := int(binary.BigEndian.Uint32(token[32:]))
	if n < 0 || n >= d.partCount() {
		return nil, bad
	}
	part, err := d.part(ctx, n)
	if err != nil {
		return nil, err
	}
	rows, err := part.Open(ctx, q.Table, q.Field)
	if err != nil {
		return nil, err
	}
	row := binary.BigEndian.Uint32(token[36:])
	key, value, err := rows.keyAt(row)
	if err != nil || key == "" || seek.below(key) || seek.above(key) {
		return nil, bad
	}
	if q.extraColumns() {
		at, e := rows.Locate(row)
		if e != nil {
			return nil, e
		}
		match := secondaryMatch{value, n, part.Revision, row, at}
		if !q.include(match) {
			return nil, bad
		}
		key, err = q.orderKey(match, key)
		if err != nil {
			return nil, err
		}
	}
	return &secondaryPointer{n, secondaryEntry{Key: key, Row: row}}, nil
}

func secondaryPartSeek(base secondarySeek, after *secondaryPointer, part int) secondarySeek {
	if after == nil {
		return base
	}
	switch {
	case after.part == part:
		base.After = &after.secondaryEntry
	case base.Reverse:
		base.Upper, base.UpperOpen = after.Key, part > after.part
	default:
		base.Lower, base.LowerOpen = after.Key, part < after.part
	}
	return base
}

// Merge the best page from each independent sorted part. A scan uses the
// identical order and cursor. No global slice of the primary rows is built.
func (q secondaryRequest) filter(ctx context.Context, pin tableStorePin, d secondaryData, index *secondaryManifest) (secondaryPage, error) {
	out := secondaryPage{secondaryCoverage: d.coverage(q.Table, q.Field), Source: q.Source, Table: q.Table, Field: q.Field,
		From: d.From, To: d.To, Query: q.queryID(), Mode: "scan", Rows: []secondaryMatch{}}
	base, err := q.seek()
	if err != nil {
		return out, err
	}
	after, err := q.after(ctx, d, base, out.Query)
	if err != nil {
		return out, err
	}
	limit := q.Limit
	if limit == 0 {
		limit = 10
	}
	best := make([]secondaryPointer, 0, limit+2)
	add := func(p secondaryPointer) {
		pos := sort.Search(len(best), func(i int) bool {
			c := best[i].compare(p)
			if q.Reverse {
				return c < 0
			}
			return c > 0
		})
		if pos > limit {
			return
		}
		best = slices.Insert(best, pos, p)
		if len(best) > limit+1 {
			best = best[:limit+1]
		}
	}
	if index != nil {
		out.Mode = "index"
		if index.Source != q.Source || index.Table != q.Table || index.Field != q.Field || index.pieceCount() != d.partCount() {
			return out, errSecondaryShard
		}
		if err := updateapply.CheckPath(index.shardDir(pin)); err != nil {
			return out, err
		}
	}
	if q.extraColumns() || q.Export {
		return q.selectRows(ctx, pin, d, index, base, after, limit, out)
	}
	for n := 0; n < d.partCount(); n++ {
		if index != nil {
			skip, missing, e := index.skip(ctx, pin, d, n, base)
			if e != nil {
				return out, e
			}
			if skip > 0 {
				out.Missing += missing
				n += skip - 1
				continue
			}
		}
		part, err := d.part(ctx, n)
		if err != nil {
			return out, err
		}
		if err := ctx.Err(); err != nil {
			return out, err
		}
		seek := secondaryPartSeek(base, after, n)
		if index != nil {
			p, err := index.piece(ctx, pin, n)
			if err != nil || p.Revision != part.Revision {
				return out, errSecondaryShard
			}
			out.Missing += int64(p.Rows - p.Shard.Count)
			if p.outside(base) {
				continue
			}
			entries, err := readSecondaryPage(ctx, index.shardDir(pin), index.binding(part.Revision), p.Shard, seek, limit+1, base, &out.Total)
			if err != nil {
				return out, fmt.Errorf("unable to check the saved keys. Rebuild this secondary index")
			}
			for _, e := range entries {
				if e.Row >= p.Rows {
					return out, errSecondaryShard
				}
				add(secondaryPointer{n, e})
			}
		} else {
			rows, err := part.Open(ctx, q.Table, q.Field)
			if err != nil {
				return out, err
			}
			for i := uint32(0); i < rows.Count; i++ {
				if i%256 == 0 && ctx.Err() != nil {
					return out, ctx.Err()
				}
				key, _, err := rows.keyAt(i)
				if err != nil {
					return out, err
				}
				if key == "" {
					out.Missing++
					continue
				}
				if base.below(key) || base.above(key) {
					continue
				}
				out.Total++
				e := secondaryEntry{key, i}
				if !seek.below(key) && !seek.above(key) && !seek.skip(e) {
					add(secondaryPointer{n, e})
				}
			}
		}
	}
	// Resolve pointers in primary-part order to open each matching chunk just
	// once per page. Each returned key must equal the original selected value.
	order := make([]int, min(len(best), limit))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int { return cmp.Compare(best[a].part, best[b].part) })
	out.Rows = make([]secondaryMatch, len(order))
	last := -1
	var rows secondaryRows
	for _, i := range order {
		p := best[i]
		part, err := d.part(ctx, p.part)
		if err != nil {
			return out, err
		}
		if p.part != last {
			rows, err = part.Open(ctx, q.Table, q.Field)
			if err != nil {
				return out, err
			}
			if index != nil {
				piece, e := index.piece(ctx, pin, p.part)
				if e != nil || rows.Count != piece.Rows {
					return out, errSecondaryShard
				}
			}
			last = p.part
		}
		key, value, err := rows.keyAt(p.Row)
		if err != nil || key != p.Key {
			return out, fmt.Errorf("a lookup key no longer matches its source. Recheck the range and rebuild the secondary index")
		}
		at, err := rows.Locate(p.Row)
		if err != nil {
			return out, err
		}
		out.Rows[i] = secondaryMatch{value, p.part, part.Revision, p.Row, at}
	}
	budget := 4 << 20
	for i, row := range out.Rows {
		raw, err := json.Marshal(row)
		if err != nil {
			return out, err
		}
		budget -= len(raw)
		if i > 0 && budget < 0 {
			out.Rows = out.Rows[:i]
			break
		}
	}
	if len(best) > len(out.Rows) {
		out.Next = best[len(out.Rows)-1].cursor(out.Query)
	}
	return out, ctx.Err()
}
