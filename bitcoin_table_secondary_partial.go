package main

import (
	"context"
	"time"
)

// A partial primary is a complete, checked sequence of saved chunks ending
// strictly before the requested end. A cold or partly resumed cursor, an
// empty plan, a failed verification and a rolling source never qualify.
func (r tableSegmentStatus) secondaryPrefix() bool {
	return !r.Live && (r.State == "active" || r.State == "blocked") &&
		r.Segments > 0 && r.Checked == r.Segments &&
		r.VerifiedThrough == r.Through && r.Through >= r.From && r.Through < r.To
}

func (r tableSegmentStatus) secondaryCoverage() secondaryCoverage {
	c := secondaryFullCoverage(r.From, r.Through)
	if r.secondaryPrefix() {
		c.Partial, c.TargetTo, c.SourceState = true, r.To, r.State
	}
	return c
}

// A normal segment listing only checks complete sources for calculation.
// Apply its same per-source polling budget to a proposed searchable prefix.
// Do not reset an actively growing cursor merely to populate the chooser.
func (s *tableSegments) checkedSecondaryPrefix(ctx context.Context, r tableSegmentStatus) tableSegmentStatus {
	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	pin, err := s.app.pinTableStoreLocked()
	if err != nil {
		r.State = "unavailable"
		return r
	}
	head, err := pin.readHead(r.ID)
	if err != nil || head.revision() != r.Revision {
		r.State = "stale"
		return r
	}
	r = s.status(pin, &head)
	if !r.secondaryPrefix() {
		return r
	}
	if (head.Bytes > s.verifyBudget || head.segments() > 4096) && s.checks[r.ID].seal.data == nil {
		r.State = "unavailable"
		return r
	}
	direct := head.segments() <= 8 && head.Bytes <= min(s.verifyBudget, 1<<20)
	if err = s.confirmSavedContent(ctx, pin, &head, s.segmentWatches, direct); err != nil {
		r.State = "unavailable"
		if _, ok := s.checks[r.ID]; !ok {
			r.State = "resume"
		}
	}
	return r
}

// A successful primary append or a completed recheck already holds the
// service slot and the original header and folder locks. Reuse exactly that
// checked inventory. Only newly needed chunks are opened and reverified.
// Reads always confirm the entire source independently before using keys.
func (s *tableSegments) refreshFiniteSecondaries(ctx context.Context, pin tableStorePin, h *tableSegmentHead, status tableSegmentStatus) {
	if pin.live || status.State != "ready" && !status.secondaryPrefix() {
		return
	}
	src := secondarySource{Kind: "segments", ID: h.id(), Revision: h.revision()}
	ids, err := secondaryIndexIDs(pin, src)
	if err != nil || len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	d, err := s.secondarySegmentData(ctx, pin, h, status)
	if err == nil {
		_ = maintainSecondaryIndexes(ctx, pin, src, d)
	}
}

// Fixed backfills replace individual heights. Compute intervals from the
// exact columns emitted by each effective snapshot. Unavailable bytes are
// excluded from row counts, even when a parent table exists at that height.
func (s *bitcoinFieldSet) secondaryFixedCoverage() (map[string][]string, secondaryCoverage, map[string][]bitcoinSpan) {
	selected := s.selected()
	scope := secondaryCoverage{TargetTo: s.meta.To, Coverage: []bitcoinSpan{}}
	var body bool
	for h := s.meta.From; h <= s.meta.To; h++ {
		part, i := s.at(h)
		body = body || part.headers[i].Length > 0
		if part.available(i) == selected {
			addBitcoinHeight(&scope.Coverage, h)
		}
	}
	columns := secondaryBitcoinColumns(selected, body)
	full := func(spans []bitcoinSpan) bool {
		return len(spans) == 1 && spans[0].From == s.meta.From && spans[0].To == s.meta.To
	}
	if full(scope.Coverage) {
		return columns, scope, nil
	}
	scope.Partial = true
	type mask struct {
		fields bitcoinFields
		body   bool
	}
	cache := map[mask][]string{}
	spans := map[string][]bitcoinSpan{}
	for h := s.meta.From; h <= s.meta.To; h++ {
		part, i := s.at(h)
		m := mask{part.available(i), part.headers[i].Length > 0}
		keys, ok := cache[m]
		if !ok {
			for table, fields := range secondaryBitcoinColumns(m.fields, m.body) {
				for _, field := range fields {
					keys = append(keys, table+"."+field)
				}
			}
			cache[m] = keys
		}
		for _, key := range keys {
			ranges := spans[key]
			addBitcoinHeight(&ranges, h)
			spans[key] = ranges
		}
	}
	for table, fields := range columns {
		active := fields[:0]
		for _, field := range fields {
			key := table + "." + field
			if len(spans[key]) == 0 {
				continue
			}
			active = append(active, field)
			if full(spans[key]) {
				delete(spans, key)
			}
		}
		if len(active) == 0 {
			delete(columns, table)
		} else {
			columns[table] = active
		}
	}
	return columns, scope, spans
}
