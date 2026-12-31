package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Conditions on displayed columns are combined with the typed bounds on
// the indexed value. No key or pointer is obtained from rendered cell text.
type secondaryCondition struct {
	Column   string `json:"column"`
	Min      string `json:"min,omitempty"`
	Max      string `json:"max,omitempty"`
	Contains string `json:"contains,omitempty"`
	Equals   string `json:"equals,omitempty"`
}

func secondaryColumn(name string) bool {
	return name == "value" || name == "type" || name == "part" || name == "row" || slices.Contains(secondaryPositions, name)
}
func (q secondaryRequest) checkColumns() error {
	if q.Export && (q.Limit != 0 || q.Cursor != "") {
		return fmt.Errorf("export starts with the first match")
	}
	if q.Sort != "" && !secondaryColumn(q.Sort) {
		return fmt.Errorf("unknown sort column")
	}
	if len(q.Where) > len(secondaryPositions)+4 {
		return fmt.Errorf("too many column filters")
	}
	seen := map[string]bool{}
	for _, f := range q.Where {
		text := f.Column == "type" || f.Column == "block_hash" || f.Column == "txid" || f.Column == "value"
		if !secondaryColumn(f.Column) || seen[f.Column] || text && (f.Min != "" || f.Max != "" || (f.Equals == "") == (f.Contains == "") || len(f.Equals)+len(f.Contains) > 4096) ||
			!text && (f.Contains != "" || f.Equals != "" || f.Min == "" && f.Max == "") {
			return fmt.Errorf("choose one valid filter for each column")
		}
		seen[f.Column] = true
		if !text {
			for _, s := range []string{f.Min, f.Max} {
				if s == "" {
					continue
				}
				n, err := strconv.ParseUint(s, 10, 32)
				if err != nil || strconv.FormatUint(n, 10) != s {
					return fmt.Errorf("enter a non-negative whole position")
				}
			}
			if f.Min != "" && f.Max != "" && comparePosition(f.Min, f.Max) > 0 {
				return fmt.Errorf("From must be less than or equal to To")
			}
		}
	}
	return nil
}
func (q secondaryRequest) extraColumns() bool {
	return len(q.Where) != 0 || q.Sort != "" && q.Sort != "value"
}
func (m secondaryMatch) column(k string) (secondaryValue, error) {
	switch k {
	case "value", "":
		return m.Key, nil
	case "type":
		return secondaryValue{"text", m.Key.Kind}, nil
	case "part":
		return secondaryScalar(m.Part)
	case "row":
		return secondaryScalar(m.Row)
	default:
		return secondaryScalar(m.Location[k])
	}
}
func comparePosition(a, b string) int {
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}
func (q secondaryRequest) include(m secondaryMatch) bool {
	for _, f := range q.Where {
		v, err := m.column(f.Column)
		if err != nil || v.Kind == "" {
			return false
		}
		if f.Min != "" || f.Max != "" {
			if v.Kind != "integer" || f.Min != "" && comparePosition(v.Value, f.Min) < 0 || f.Max != "" && comparePosition(v.Value, f.Max) > 0 {
				return false
			}
		} else if v.Kind != "text" || f.Equals != "" && !strings.EqualFold(f.Equals, v.Value) ||
			f.Contains != "" && !strings.Contains(strings.ToLower(v.Value), strings.ToLower(f.Contains)) {
			return false
		}
	}
	return true
}

func (q secondaryRequest) orderKey(m secondaryMatch, key string) (string, error) {
	if q.Sort == "" || q.Sort == "value" {
		return key, nil
	}
	value, err := m.column(q.Sort)
	if err != nil {
		return "", err
	}
	// Missing optional positions sort together at the end in either direction.
	if value.Kind == "" {
		if q.Reverse {
			return "\x00", nil
		}
		return "\xff", nil
	}
	return value.encode()
}

type secondaryResult struct {
	pointer secondaryPointer
	match   secondaryMatch
}

const (
	secondaryMaxExportRows = 150000
	secondaryExportBudget  = 64 << 20
)

// A column other than the indexed value can belong to the primary row.
// Resolve every candidate once, before pagination. Keep just the best page
// for browsing. An explicit bounded export instead keeps every match and
// sorts once, without repeating a full scan for each page.
func (q secondaryRequest) selectRows(ctx context.Context, pin tableStorePin, d secondaryData, index *secondaryManifest,
	base secondarySeek, after *secondaryPointer, limit int, out secondaryPage) (secondaryPage, error) {
	results := make([]secondaryResult, 0, limit+1)
	budget := secondaryExportBudget
	less := func(a, b secondaryResult) int {
		if q.Reverse {
			return b.pointer.compare(a.pointer)
		}
		return a.pointer.compare(b.pointer)
	}
	tooLarge := fmt.Errorf("the export exceeds 150,000 matches or 64 MiB. Narrow the filters and try again")
	add := func(m secondaryMatch, key string) error {
		if !q.include(m) {
			return nil
		}
		order, err := q.orderKey(m, key)
		if err != nil {
			return err
		}
		out.Total++
		p := secondaryPointer{m.Part, secondaryEntry{order, m.Row}}
		if after != nil {
			c := p.compare(*after)
			if !q.Reverse && c <= 0 || q.Reverse && c >= 0 {
				return nil
			}
		}
		r := secondaryResult{p, m}
		if q.Export {
			if len(results) >= secondaryMaxExportRows {
				return tooLarge
			}
			raw, err := json.Marshal(m)
			if err != nil {
				return err
			}
			budget -= len(raw) + 1
			if budget < 0 {
				return tooLarge
			}
			results = append(results, r)
			return nil
		}
		at := sort.Search(len(results), func(i int) bool { return less(results[i], r) > 0 })
		if at <= limit {
			results = slices.Insert(results, at, r)
			if len(results) > limit+1 {
				results = results[:limit+1]
			}
		}
		return nil
	}
	for n := 0; n < d.partCount(); n++ {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if index != nil {
			skip, missing, err := index.skip(ctx, pin, d, n, base)
			if err != nil {
				return out, err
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
		var rows secondaryRows
		visit := func(i uint32, expected string) error {
			key, value, err := rows.keyAt(i)
			if err != nil {
				return err
			}
			if expected != "" && expected != key {
				return fmt.Errorf("a lookup key no longer matches its source. Rebuild the index")
			}
			if key == "" {
				out.Missing++
				return nil
			}
			if base.below(key) || base.above(key) {
				return nil
			}
			at, err := rows.Locate(i)
			if err != nil {
				return err
			}
			return add(secondaryMatch{value, n, part.Revision, i, at}, key)
		}
		if index == nil {
			rows, err = part.Open(ctx, q.Table, q.Field)
			if err != nil {
				return out, err
			}
			for i := uint32(0); i < rows.Count; i++ {
				if i%256 == 0 && ctx.Err() != nil {
					return out, ctx.Err()
				}
				if err = visit(i, ""); err != nil {
					return out, err
				}
			}
			continue
		}
		p, err := index.piece(ctx, pin, n)
		if err != nil || p.Revision != part.Revision {
			return out, errSecondaryShard
		}
		out.Missing += int64(p.Rows - p.Shard.Count)
		if p.outside(base) {
			continue
		}
		err = withSecondaryShard(ctx, index.shardDir(pin), index.binding(part.Revision), p.Shard, func(reader *secondaryShardReader) error {
			seek := base
			opened := false
			// Cap the batch even when all keys are exceptionally large.
			batch := min(256, max(1, (4<<20)/max(1, int(p.Shard.Bytes)/max(1, int(p.Shard.Count)))))
			for {
				entries, err := reader.seek(ctx, seek, batch)
				if err != nil {
					return fmt.Errorf("unable to check saved keys. Rebuild this index")
				}
				if !opened && len(entries) > 0 {
					rows, err = part.Open(ctx, q.Table, q.Field)
					if err != nil {
						return err
					}
					if rows.Count != p.Rows {
						return errSecondaryShard
					}
					opened = true
				}
				for _, e := range entries {
					if err = visit(e.Row, e.Key); err != nil {
						return err
					}
				}
				if len(entries) < batch {
					return nil
				}
				seek.After = &entries[len(entries)-1]
			}
		}, keyStore{pin, *index})
		if err != nil {
			return out, err
		}
	}
	if q.Export {
		slices.SortFunc(results, less)
		limit = len(results)
		budget = secondaryExportBudget
	} else {
		budget = 4 << 20
	}
	for i, r := range results {
		if i >= limit {
			break
		}
		if !q.Export {
			raw, err := json.Marshal(r.match)
			if err != nil {
				return out, err
			}
			budget -= len(raw)
			if i > 0 && budget < 0 {
				break
			}
		}
		out.Rows = append(out.Rows, r.match)
	}
	if len(out.Rows) < len(results) {
		out.Next = results[len(out.Rows)-1].pointer.cursor(out.Query)
	}
	return out, ctx.Err()
}
