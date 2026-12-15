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
}

type secondaryRows struct {
	Count  uint32
	At     func(row uint32) (any, error)
	Locate func(row uint32) (bitcoinRow, error)
}
