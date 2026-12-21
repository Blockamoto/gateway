package main

import "context"

// Secondary indexes are derived lookup tables. A row number always belongs
// to a particular immutable part of a verified primary source.
type secondarySource struct {
	Kind     string `json:"kind"`
	ID       string `json:"id,omitempty"`
	Revision string `json:"revision"`
}

type secondaryData struct {
	From, To      int64
	Fields        map[string][]string
	Parts         []secondaryPart
	Scope         secondaryCoverage
	FieldCoverage map[string][]bitcoinSpan
	sequence      *secondarySequence
}

// Long, append-only sources already have a verified, paged directory.
// Borrow its digests and fetch one page of revisions at a time. A browser
// request must not allocate a closure or reopen a reference for every
// historical chunk to index the next 32.
type secondarySequence struct {
	count  int
	pages  []string
	proofs [][32]byte
	at     func(int) (secondaryPart, error)
}

func (d secondaryData) partCount() int {
	if d.sequence != nil {
		return d.sequence.count
	}
	return len(d.Parts)
}

func (d secondaryData) part(ctx context.Context, n int) (secondaryPart, error) {
	if err := ctx.Err(); err != nil {
		return secondaryPart{}, err
	}
	if n < 0 || n >= d.partCount() {
		return secondaryPart{}, errSecondaryShard
	}
	if d.sequence != nil {
		return d.sequence.at(n)
	}
	return d.Parts[n], nil
}

// From and To delimit the actual source being searched. Never extend a
// partial result to the uncollected end of a long run. A fixed snapshot
// can have different islands of coverage for different fields.
type secondaryCoverage struct {
	Partial     bool          `json:"partial"`
	TargetTo    int64         `json:"target_to"`
	Coverage    []bitcoinSpan `json:"coverage"`
	SourceState string        `json:"source_state,omitempty"`
}

func secondaryFullCoverage(from, to int64) secondaryCoverage {
	return secondaryCoverage{TargetTo: to, Coverage: []bitcoinSpan{{From: from, To: to}}}
}

func (d secondaryData) coverage(table, field string) secondaryCoverage {
	if table != "" && d.FieldCoverage != nil {
		if spans, ok := d.FieldCoverage[table+"."+field]; ok {
			return secondaryCoverage{Partial: true, TargetTo: d.To, Coverage: spans}
		}
		return secondaryFullCoverage(d.From, d.To)
	}
	if d.Scope.Coverage != nil {
		return d.Scope
	}
	return secondaryFullCoverage(d.From, d.To)
}

type secondaryPart struct {
	Revision string
	Open     func(ctx context.Context, table, field string) (secondaryRows, error)
	// For verified Bitcoin segments, the directory also supplies the exact
	// contiguous block interval. This is independent of row counts and keys.
	blocks bitcoinSpan
	// Share just this checked chunk for a multi-column page. An ordinary
	// single-field lookup never retains it after closing the column.
	batch func(context.Context) (func(context.Context, string, string) (secondaryRows, error), error)
}

type secondaryRows struct {
	Count  uint32
	At     func(row uint32) (any, error)
	Locate func(row uint32) (bitcoinRow, error)
	order  func(uint32) (globalPosition, error)
}
