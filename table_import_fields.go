package main

import (
	"context"
	"fmt"
	"slices"
)

// These readers are private to a single import pass. The long-lived server
// has its own watches. On Windows even an open notification on a descendant
// directory can prevent the completed profile from being renamed.
func import079CloseWatches(s *tableSegments) {
	for _, seal := range []*segmentSeal{&s.watches, &s.liveWatches} {
		if seal.data != nil {
			seal.data.close()
		}
		if seal.headers != nil {
			seal.headers.close()
		}
		for _, w := range seal.live {
			if w != nil {
				w.close()
			}
		}
		*seal = segmentSeal{}
	}
	// A range seal borrows its watch from the shared directory cache.
	// The offline importer owns this app. Close that watch before
	// publishing the checked folder, including after a verify-only pass.
	c := &s.app.txFiles
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.guard != nil {
		c.guard.close()
	}
	c.guard, c.epoch, c.byName = nil, nil, nil
}

type import079Segment struct {
	ID       string   `json:"id"`
	Revision string   `json:"revision"`
	From     int64    `json:"from"`
	To       int64    `json:"to"`
	Fields   []string `json:"fields"`
	Keys     []string `json:"keys,omitempty"`
}

func import079Fields(mask uint16) []string {
	if mask&import079Raw == 0 || mask&(import079TX|import079Spend|import079Witness|import079Value|import079Script) == 0 {
		return nil
	}
	fields := []string{"header", "transactions"}
	if mask&(import079Spend|import079Witness) != 0 {
		fields = append(fields, "inputs")
	}
	if mask&(import079Spend|import079Value|import079Script) != 0 {
		fields = append(fields, "outputs")
	}
	if mask&import079Value != 0 {
		fields = append(fields, "value_sats")
	}
	if mask&import079Script != 0 {
		fields = append(fields, "script_pubkey")
	}
	if mask&import079Witness != 0 {
		fields = append(fields, "witnesses")
	}
	return fields
}

// Materialize only ordinary Table segment projections with verified retained
// data. Never give a saved claim executable authority or request a missing
// body. Disjoint partial rows remain queryable in their original scopes.
func (j *import079Job) convertFields() error {
	s := newTableSegments(j.app)
	defer import079CloseWatches(s)
	for i := 0; i < len(j.flags); {
		fields := import079Fields(j.flags[i])
		if fields == nil {
			i++
			continue
		}
		end := i
		for end+1 < len(j.flags) && end-i+1 < tableSegmentPageSize*tableSegmentMaxPages && slices.Equal(import079Fields(j.flags[end+1]), fields) {
			end++
		}
		if len(j.manifest.Segments) >= tableSegmentMaxHeads {
			j.note(fmt.Sprintf("The native Table limit of %d ranges was reached. From block %d additional transaction and output facts use searchable imported tables. Other original observations and verified bytes remain available. No coverage is claimed for unbuilt projections.", tableSegmentMaxHeads, i))
			return j.remainingFields(i)
		}
		if e := j.convertRange(s, int64(i), int64(end), fields); e != nil {
			return e
		}
		i = end + 1
	}
	return nil
}

// Disjoint source selections may outnumber the native field store's slots.
// Preserve their original transaction and output lookup answers without
// joining across a single missing block or inventing new native coverage.
func (j *import079Job) remainingFields(first int) error {
	for n := first; n < len(j.flags); n++ {
		h := int64(n)
		mask := j.flags[n]
		if import079Fields(mask) == nil {
			continue
		}
		if err := j.event("Save remaining field lookups", fmt.Sprintf("Block %d", h), h, int64(len(j.flags))); err != nil {
			return err
		}
		v, err := j.sourceBlock(h)
		if err != nil {
			return err
		}
		if v == nil {
			return fmt.Errorf("missing selected block %d", n)
		}
		coverage := j.writer("additional_fields", "Additional field selections", "Heights beyond the native range limit. The exact body remains available for projection.", "height block_hash fields", "height")
		coverage.span(h, h)
		if err = coverage.row(h, v.Hash, import079Fields(mask)); err != nil {
			return err
		}
		for k, tx := range v.Transactions {
			if mask&import079TX != 0 {
				loc := j.writer("additional_locations", "Additional transaction locations", "Lookup positions beyond the native range limit.", "height block_hash tx_index txid coordinate", "txid coordinate")
				loc.span(h, h)
				if err = loc.row(h, v.Hash, k, tx.TxID, txCoordinate(k, h)); err != nil {
					return err
				}
			}
			if mask&(import079Spend|import079Value|import079Script) != 0 {
				outs := j.writer("additional_outputs", "Additional output facts", "Only the selected output columns beyond the native range limit.", "height block_hash tx_index output_index coordinate txid value_sats script_pubkey", "coordinate txid")
				outs.span(h, h)
				for i, out := range tx.Outputs {
					var value, script any
					if mask&import079Value != 0 {
						value = out.ValueSats
					}
					if mask&import079Script != 0 {
						script = out.ScriptPubKey
					}
					if err = outs.row(h, v.Hash, k, i, outputCoordinate(i, k, h), tx.TxID, value, script); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}
func (j *import079Job) convertRange(s *tableSegments, from, to int64, fields []string) error {
	a, _ := j.target(from)
	b, _ := j.target(to)
	req := tableSegmentRequest{Action: "create", Fields: fields, From: &from, To: &to, FromHash: a.HashDisplay, ToHash: b.HashDisplay}
	bits, e := parseBitcoinFields(fields)
	if e != nil {
		return e
	}
	plan := tableSegmentPlan{bitcoinFieldSchema, genesisHashDisplay, blockVerifierVersion, from, to, a.HashDisplay, b.HashDisplay, bits}
	var st tableSegmentStatus
	if j.compare {
		result, _, err := s.readSegment(j.ctx, "id="+plan.id(), nil, false)
		if err != nil {
			return err
		}
		st = result.(tableSegmentStatus)
	} else {
		if e = j.space(); e != nil {
			return e
		}
		st, _, e = s.create(j.ctx, req)
		if e != nil {
			return e
		}
	}
	if st.ID != plan.id() || st.From != from || st.To != to || !slices.Equal(st.Fields, fields) {
		return fmt.Errorf("unexpected saved Table selection for %d–%d", from, to)
	}
	for st.VerifiedThrough < to {
		if e = j.event("Project native Table fields", fmt.Sprintf("Blocks %d–%d", from, to), st.VerifiedThrough-from+1, to-from+1); e != nil {
			return e
		}
		req = tableSegmentRequest{ID: st.ID, Previous: st.Revision}
		var v any
		if st.Checked < st.Segments {
			size := tableResumeMaxChunks
			req.Action = "verify"
			req.MaxChunks = &size
			v, _, e = s.readSegment(j.ctx, "", &req, false)
		} else {
			if j.compare {
				return fmt.Errorf("missing saved projection at %d", st.Next)
			}
			if e = j.space(); e != nil {
				return e
			}
			req.Action = "advance"
			v, _, e = s.advance(j.ctx, req)
		}
		if e != nil {
			return e
		}
		next, ok := v.(tableSegmentStatus)
		// Large finite ranges may need a new bounded verification after
		// the final publication dirties a previously checked directory.
		recheck := req.Action == "advance" && next.State == "resume" && next.Checked < next.Segments && next.Through > st.Through && next.Through <= to
		if !ok || next.ID != st.ID || next.VerifiedThrough <= st.VerifiedThrough && !recheck {
			return fmt.Errorf("cannot verify Table height %d. %s", st.VerifiedThrough+1, next.Message)
		}
		st = next
	}
	if st.State != "ready" || st.Checked != st.Segments || st.Through != to {
		return fmt.Errorf("projection is not verified through %d (%s)", to, st.Message)
	}
	segment := import079Segment{ID: st.ID, Revision: st.Revision, From: from, To: to, Fields: fields}
	// Check with a fresh reader before publication. An independent comparison
	// already starts with a cold read-only service.
	if !j.compare {
		if e := import079VerifySources(j.ctx, j.app, segment); e != nil {
			return e
		}
	}
	src := secondarySource{Kind: "segments", ID: st.ID, Revision: st.Revision}
	for _, key := range [][2]string{{"transactions", "txid"}, {"inputs", "prev_txid"}} {
		if !slices.Contains(fields, key[0]) {
			continue
		}
		if e = j.secondary(s, src, key[0], key[1]); e != nil {
			return e
		}
		segment.Keys = append(segment.Keys, key[0]+"."+key[1])
	}
	j.manifest.Segments = append(j.manifest.Segments, segment)
	return nil
}

// Build via the normal checked secondary writer, with its existing part and
// memory budgets. A separate verification never creates or repairs an index.
func (j *import079Job) secondary(s *tableSegments, src secondarySource, table, field string) error {
	// The offline process has the exclusive destination lock. Use one
	// authenticated source for this key across bounded 32-part commits,
	// then reopen it at the end. Rehashing the entire header chain and
	// describing unrelated indexes for every commit does not scale.
	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	pin, e := s.app.pinTableStoreLocked()
	if e != nil {
		return e
	}
	d, e := s.secondaryOpenLocked(j.ctx, pin, src)
	if e != nil {
		return e
	}
	if !d.allows(table, field) || d.partCount() <= 0 {
		return fmt.Errorf("unavailable selection %s.%s", table, field)
	}
	m := secondaryManifest{Source: src, Table: table, Field: field}
	last := -1
	for {
		if e = j.ctx.Err(); e != nil {
			return e
		}
		if e = pin.check(); e != nil {
			return e
		}
		prev, e := loadSecondaryIndex(pin, src, m.id())
		if e != nil {
			return e
		}
		current := secondaryInfo{TotalParts: d.partCount()}
		if prev.tag != "" || prev.broken {
			current = prev.info(src, d)
		}
		if current.State == "ready" {
			if last >= 0 {
				fresh, e := s.secondaryOpenLocked(j.ctx, pin, src)
				if e != nil {
					return e
				}
				if prev.info(src, fresh).State != "ready" {
					return fmt.Errorf("source changed during lookup build")
				}
			}
			return j.verifyLookup(src, table, field, current)
		}
		if j.compare || current.State == "damaged" || current.State == "stale" {
			return fmt.Errorf("lookup %s.%s is missing or damaged", table, field)
		}
		if current.Parts <= last {
			return fmt.Errorf("lookup build stalled")
		}
		last = current.Parts
		if e = j.space(); e != nil {
			return e
		}
		if e = j.event("Build reverse lookup", table+" · "+field, int64(current.Parts), int64(current.TotalParts)); e != nil {
			return e
		}
		if e = m.build(j.ctx, pin, d, prev, false); e != nil {
			return e
		}
	}
}

// A ready manifest alone can outlive damaged or missing shard files.
// Reopen every directory and page under its original source binding. The
// on-disk page reader bounds memory even for a large reverse index.
func (j *import079Job) verifyLookup(src secondarySource, table, field string, info secondaryInfo) error {
	pin, err := j.app.pinTableStoreLocked()
	if err != nil {
		return err
	}
	id := (secondaryManifest{Source: src, Table: table, Field: field}).id()
	saved, err := loadSecondaryIndex(pin, src, id)
	if err != nil {
		return err
	}
	m := saved.manifest
	if saved.tag == "" || saved.tag != info.ETag || saved.broken || m.Source != src || m.Paused || m.pieceCount() != info.TotalParts {
		return fmt.Errorf("the saved %s.%s lookup changed", table, field)
	}
	var rows, keys, size int64
	for i := 0; i < m.pieceCount(); i++ {
		if err := j.event("Verify reverse lookup", table+" · "+field, int64(i), int64(m.pieceCount())); err != nil {
			return err
		}
		part, err := m.piece(j.ctx, pin, i)
		if err != nil {
			return err
		}
		if err := withSecondaryShard(j.ctx, m.shardDir(pin), m.binding(part.Revision), part.Shard, func(r *secondaryShardReader) error {
			for offset := 0; offset < r.size; offset += secondaryPageBytes {
				if _, err := r.page(j.ctx, &r.rows, offset); err != nil {
					return err
				}
			}
			return nil
		}, keyStore{pin, m}); err != nil {
			return fmt.Errorf("read %s.%s lookup part %d: %w", table, field, i+1, err)
		}
		rows += int64(part.Rows)
		keys += int64(part.Shard.Count)
		size += part.Shard.Bytes
	}
	if rows != info.Rows || keys != info.Keys || size != info.Bytes {
		return fmt.Errorf("lookup totals differ for %s.%s", table, field)
	}
	return pin.check()
}
func import079VerifySources(ctx context.Context, a *app, st import079Segment) error {
	// This independent cold read must not borrow the writer's verified
	// prefixes or close its range watch when the verification completes.
	reader := &app{dataDir: a.dataDir, headersPath: a.headersPath, sourcesOnly: a.sourcesOnly, settings: appSettings{NetworkDisabled: true, HeadersPaused: true, CoreDisabled: true, CoreMountDisabled: true}}
	service := newTableSegments(reader)
	defer import079CloseWatches(service)
	var checked int
	n := tableResumeMaxChunks
	for {
		v, _, e := service.readSegment(ctx, "", &tableSegmentRequest{ID: st.ID, Previous: st.Revision, Action: "verify", MaxChunks: &n}, false)
		if e != nil {
			return e
		}
		status := v.(tableSegmentStatus)
		if status.State == "ready" && status.ID == st.ID && status.Revision == st.Revision && status.VerifiedThrough == st.To && status.To == st.To && status.From == st.From && slices.Equal(status.Fields, st.Fields) {
			return nil
		}
		if status.State != "resume" || status.Checked <= checked {
			return fmt.Errorf("saved Table segment at height %d failed verification", st.From)
		}
		checked = status.Checked
	}
}
