package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"./internal/updateapply"
)

// Selection, confirmation and execution use the same inventory. The browser
// sends field IDs or receipt IDs only. Every path is derived under the pinned
// local profile and every deletion is bound to the exact review.
type retentionRequest struct {
	Recipe   string              `json:"recipe,omitempty"`
	Action   string              `json:"action"`
	Tracks   []string            `json:"tracks"`
	Results  []string            `json:"results"`
	Previous string              `json:"previous"`
	Members  map[string][]string `json:"members,omitempty"`
}
type retainedRange struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	From     int64    `json:"from"`
	To       int64    `json:"to"`
	Bytes    int64    `json:"bytes"`
	Fields   []string `json:"fields,omitempty"`
	Retain   []string `json:"retain,omitempty"`
	Revision string   `json:"revision"`
	Label    string   `json:"label,omitempty"`
	Members  []string `json:"members,omitempty"`
}
type retentionReview struct {
	Revision string          `json:"revision"`
	Ranges   []retainedRange `json:"ranges"`
	Blockers []string        `json:"blockers"`
	Bytes    int64           `json:"bytes"`
	Removed  bool            `json:"removed,omitempty"`
}
type retentionEdit struct {
	pin    tableStorePin
	before tableSegmentHead
	keep   bitcoinFields
	after  *tableSegmentHead
}
type retentionRemoval struct {
	pin                   tableStorePin
	path, digest, section string
}
type retentionPlan struct {
	retentionReview
	edits      []retentionEdit
	runs       []retentionRemoval
	raw        *retainedArchive
	locatorPin tableStorePin
	locators   []locatorHead
	coins      *stateInventory
}

func (p *retentionPlan) block(reason string) {
	if !slices.Contains(p.Blockers, reason) {
		p.Blockers = append(p.Blockers, reason)
	}
}
func (p *retentionPlan) add(row retainedRange) {
	p.Ranges = append(p.Ranges, row)
	p.Bytes += row.Bytes
}
func (s *tableSegments) handleRetention(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" || r.URL.RawQuery != "" {
		jsonError(w, 400, fmt.Errorf("use a local JSON selection"))
		return
	}
	var raw json.RawMessage
	if !boundedIndexRequestBody(w, r, &raw, 1<<20) {
		return
	}
	var q retentionRequest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if recipeValidateJSON(raw) != nil || dec.Decode(&q) != nil {
		jsonError(w, 400, fmt.Errorf("check the selected tracks"))
		return
	}
	v, err := s.retention(r.Context(), q)
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, v)
}

func (s *tableSegments) retention(ctx context.Context, q retentionRequest) (retentionReview, error) {
	var r retentionReview
	if q.Action != "list" && q.Action != "review" && q.Action != "remove" || q.Action == "remove" && !recipeStoreHashValid(q.Previous) ||
		q.Action != "remove" && q.Previous != "" || len(q.Tracks) > 256 || len(q.Results) > tableLiveMaxRuns+tableRunMaxFiles ||
		(q.Action == "list") != (len(q.Tracks)+len(q.Results) == 0) {
		return r, fmt.Errorf("review the exact selection before removal")
	}
	if q.Recipe != "" && (!recipeStoreHashValid(q.Recipe) || len(q.Tracks) != 1 || len(q.Results) > 0 || len(q.Members) > 0 || !isLocator(q.Tracks[0]) && !statefulID(q.Tracks[0])) {
		return r, fmt.Errorf("review exactly one saved recipe result")
	}
	var mask bitcoinFields
	for _, id := range q.Tracks {
		if isLocator(id) || id == coinTrack || id == keyedTrack && q.Recipe != "" {
			continue
		}
		if id == "source.block" {
			mask |= 2
			continue
		}
		m := columnMask(id)
		if m == 0 {
			return r, fmt.Errorf("choose a saved column")
		}
		mask |= m &^ 1
	}
	for id, names := range q.Members {
		if len(names) == 0 || len(names) > 128 || !slices.Contains(q.Results, id) {
			return r, fmt.Errorf("review the fields in this saved result")
		}
	}
	for _, id := range q.Results {
		if !recipeStoreHashValid(id) {
			return r, fmt.Errorf("choose a saved result")
		}
	}
	a := s.app
	if !a.fieldRun.op.TryLock() {
		return r, fmt.Errorf("wait for the field job change to finish")
	}
	defer a.fieldRun.op.Unlock()
	if !a.recipeRun.op.TryLock() {
		return r, fmt.Errorf("wait for the recipe job change to finish")
	}
	defer a.recipeRun.op.Unlock()
	if !a.rawRange.op.TryLock() {
		return r, fmt.Errorf("wait for the Blocks job change to finish")
	}
	defer a.rawRange.op.Unlock()
	select {
	case tableRunSlot <- struct{}{}:
		defer func() { <-tableRunSlot }()
	default:
		return r, fmt.Errorf("retry after this calculation")
	}
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return r, ctx.Err()
	}
	select {
	case bitcoinFieldWriter <- struct{}{}:
		defer func() { <-bitcoinFieldWriter }()
	default:
		return r, fmt.Errorf("wait for the current field save")
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		return r, err
	}
	if q.Recipe != "" {
		if err = pin.bindProgram(q.Tracks[0], q.Recipe); err != nil {
			return r, err
		}
	}
	plan, err := pin.planRetention(ctx, q, mask)
	if err != nil {
		return r, err
	}
	if v := a.fieldRun.snapshot(); q.Recipe == "" && v != nil && (v.active() || v.State == "paused") {
		plan.block("Stop the field run before removing saved data.")
	}
	if v := a.recipeRun.snapshot(); v != nil && (v.active() || v.State == "paused") {
		if q.Recipe != "" && slices.ContainsFunc(v.Tracks, func(t fieldRunProgress) bool { return t.Recipe == q.Recipe }) {
			plan.block("Stop this recipe before removing its results.")
		} else if q.Recipe == "" && mask.has("block") {
			plan.block("Stop the saved recipe before removing its source blocks.")
		}
	}
	if q.Recipe == "" && a.rawRange.snapshot().locked() {
		plan.block("Stop the Blocks run before removing saved data.")
	}
	if pin.writable() != nil {
		plan.block("The source is read-only.")
	}
	r = plan.retentionReview
	r.Revision = indexDigest([]any{"gateway.table.retention/1", fieldStoreKey(pin), q.Recipe, mask, q.Results, q.Members, r})
	if q.Action != "remove" {
		return r, nil
	}
	if q.Previous != r.Revision || len(r.Ranges) == 0 {
		return r, fmt.Errorf("saved data changed. Review this selection again")
	}
	if len(r.Blockers) > 0 {
		return r, fmt.Errorf("%s", strings.Join(r.Blockers, " "))
	}
	if err = plan.commit(ctx, s); err != nil {
		return r, err
	}
	r.Removed = true
	return r, nil
}

func (p tableStorePin) planRetention(ctx context.Context, q retentionRequest, mask bitcoinFields) (retentionPlan, error) {
	var out retentionPlan
	out.Ranges = []retainedRange{}
	out.Blockers = []string{}
	list := q.Action == "list"
	out.locatorPin = p
	if list || slices.ContainsFunc(q.Tracks, statefulID) {
		d, e := p.reviewStateFiles(ctx)
		if e != nil {
			if !list {
				return out, e
			}
			out.block("Chain State inventory unavailable. Check the selected folder.")
		} else if len(d.Names) > 0 {
			last := int64(-1)
			if !d.Removing {
				_ = p.readCoins(ctx, func(_ *tableStateDB, h stateHead) error { last = h.tip().Height; return nil })
			}
			id, label := coinTrack, "UTXO Set and recovery"
			if x := p.customState(); x != nil {
				id, label = x.id, "Recipe state and recovery"
			} else if !p.legacyTransactions {
				label = "Chain State positions and recovery"
			}
			out.add(retainedRange{Kind: "state", ID: id, Revision: d.revision(), From: 0, To: last, Bytes: d.Size, Fields: []string{id}, Label: label})
			if !list {
				out.coins = &d
			}
		}
	}
	for _, id := range locatorIDs {
		if !list && !slices.Contains(q.Tracks, id) {
			continue
		}
		h, err := readLocatorHead(p, id)
		if err != nil {
			return out, err
		}
		if len(h.Pieces) == 0 {
			continue
		}
		if !list {
			out.locators = append(out.locators, h)
		}
		var ranges []retainedRange
		for _, part := range h.Pieces {
			n := len(ranges)
			if n != 0 && ranges[n-1].To+1 == part.From {
				ranges[n-1].To = part.To
				ranges[n-1].Bytes += part.bytes(id)
			} else {
				ranges = append(ranges, retainedRange{Kind: "locator", ID: id, Revision: h.Revision, From: part.From, To: part.To, Bytes: part.bytes(id), Fields: []string{id}})
			}
		}
		// Key runs span permanent ranges. Count their space once for the
		// complete track, including when coverage is sparse.
		if len(ranges) > 0 {
			ranges[0].Bytes += h.searchSize()
		}
		for _, row := range ranges {
			out.add(row)
		}
	}
	if q.Recipe != "" {
		return out, nil
	}
	if list || mask.has("block") {
		archive, err := reviewRetainedArchive(ctx, p)
		if err != nil {
			return out, err
		}
		if archive != nil {
			out.raw = archive
			out.add(retainedRange{Kind: "archive", ID: "source.block", Revision: archive.revision, From: -1, To: -1, Bytes: archive.bytes, Fields: []string{"block"}})
			if archive.unsafe {
				out.block("The Blocks archive contains unrecognised files. Check the index folder first.")
			}
		}
	}
	for _, live := range []bool{false, true} {
		p.live = live
		ids, err := p.listHeads()
		if err != nil {
			return out, err
		}
		touched := map[string]bool{}
		for _, id := range ids {
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			h, err := p.readHead(id)
			if err != nil {
				return out, err
			}
			f := h.Plan.Fields
			if !f.columnar() && f != 3 {
				continue
			}
			if !list && f&mask == 0 && !(mask.has("block") && f.has("expanded")) {
				continue
			}
			keep := f &^ mask
			if !keep.columnar() || mask.has("block") || keep == 1|1<<30 {
				keep &^= 1 << 30
			}
			if keep <= 1 {
				keep = 0
			}
			kind := "segments"
			if live {
				kind = "live"
			}
			row := retainedRange{Kind: kind, ID: id, From: h.Plan.From, To: h.Through, Bytes: h.Bytes, Fields: f.names(), Revision: h.Checksum}
			if keep != 0 {
				row.Retain = keep.names()
			}
			out.add(row)
			if list {
				continue
			}
			if h.Window != nil && h.Window.Pending != nil {
				out.block("Finish recovery of the rolling window before changing it.")
			}
			touched[id] = true
			src := secondarySource{Kind: kind, ID: id, Revision: h.revision()}
			if keys, err := secondaryIndexIDs(p, src); err != nil {
				return out, err
			} else if len(keys) > 0 {
				out.block("Remove the lookup on this source in Indexes first.")
			}
			out.edits = append(out.edits, retentionEdit{pin: p, before: h, keep: keep})
		}
		var dir string
		if live {
			dir = p.liveRunsDir()
			ids, _, err = p.liveRunIDs(ctx)
		} else {
			dir, err = p.app.tableRunDir()
			if err == nil {
				ids, err = p.runIDs(dir)
			}
		}
		if err != nil {
			return out, err
		}
		slices.Sort(ids)
		if !list && len(touched) == 0 && len(q.Results) == 0 {
			continue
		}
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return out, err
			}
			row, err := p.openRun(dir, id, false)
			if err != nil {
				return out, err
			}
			if row.State == "damaged" {
				out.block("Check damaged calculation data before removing a source.")
				continue
			}
			if !list && !slices.Contains(q.Results, id) {
				if touched[row.SourceID] {
					out.block("A saved calculation still needs this source for verification. Remove its saved result first.")
				}
				continue
			}
			kind := "calculation"
			if live {
				kind = "live-calculation"
			}
			var def struct {
				Name   string
				Recipe struct{ Name string }
			}
			_ = json.Unmarshal(row.Definition, &def)
			if def.Name == "" {
				def.Name = def.Recipe.Name
			}
			result := retainedRange{ID: id, Kind: kind, From: row.From, To: row.To, Bytes: row.Bytes, Revision: row.Revision, Label: def.Name}
			if child, _, e := childRecipe(row); e == nil {
				// A multi-field child receipt has one checksum. A track may
				// remove it only when every field was explicitly selected.
				result.Label = child.Name
				result.Members = child.Project
				if !list && len(child.Project) > 1 {
					for _, field := range child.Project {
						if !slices.Contains(q.Members[id], field) {
							out.block("This child result includes other fields. Keep it, or review the complete result in Saved fields.")
							break
						}
					}
				}
			}
			out.add(result)
			if list {
				continue
			}
			if keys, err := secondaryIndexIDs(p, secondarySource{Kind: kind, ID: id, Revision: row.Revision}); err != nil {
				return out, err
			} else if len(keys) > 0 {
				out.block("Remove the lookup on this result in Indexes first.")
			}
			r := retentionRemoval{pin: p, path: filepath.Join(dir, id+".bin"), digest: row.Revision}
			if !p.legacyTransactions {
				b, er := p.transactionBook()
				if er != nil {
					return out, er
				}
				key := p.runPrefix() + id
				if _, found := b.resultAt(key); found {
					r.section = key
				}
			}
			out.runs = append(out.runs, r)
		}
	}
	return out, nil
}

func (e *retentionEdit) stage(ctx context.Context, ranges *txRangeWrite) error {
	h := &e.before
	p := e.pin
	if h.Through < h.Plan.From {
		return nil
	}
	n := &tableSegmentHead{Plan: h.Plan, Through: h.Plan.From - 1}
	n.Plan.Fields = e.keep
	if p.live {
		n.Live = n.Plan.liveID()
	}
	if h.Window != nil {
		n.Window = &tableLiveWindow{Owner: h.Window.Owner, Keep: h.Window.Keep}
		n.Live = n.id()
		n.Window.Seed = n.Live
	}
	if !p.legacyTransactions && h.rangeColumns() {
		if err := p.pinTransactions(); err != nil {
			return err
		}
	}
	if !p.legacyTransactions && n.rangeColumns() {
		if ranges == nil {
			return errTableSegmentDamage
		}
		p.txWrite = ranges
	}
	var reader tableChunkReader
	for i := 0; i < h.segments(); i++ {
		ref, err := reader.ref(h, p, i)
		if err != nil {
			return err
		}
		part, _, err := h.openChunkRef(ctx, p, ref)
		if err != nil {
			return err
		}
		if _, err = part.verifyLocked(ctx, p.app); err != nil {
			return err
		}
		if e.keep == 0 {
			continue
		}
		if n.Through+1 != ref.From {
			return errTableSegmentDamage
		}
		part.meta.Fields = e.keep
		if e.keep == 3 {
			// Inline expanded blocks are projected back into a plain body
			// source. The old temporary transaction vectors are discarded.
			clean := &bitcoinFieldSet{meta: part.meta}
			for k, r := range part.headers {
				target := columnTarget(part.meta.From+int64(k), r.Header[:])
				view, err := parseBlockAtTarget(target, part.blobs[r.BodyStart:r.BodyStart+r.Length], "Verified collapsed block", false)
				if err != nil {
					return err
				}
				clean.headers = append(clean.headers, bitcoinHeaderRecord{Header: r.Header})
				if err = clean.addBody(ctx, &view); err != nil {
					return err
				}
			}
			part = clean
		}
		data, err := part.encodeLiveSegment()
		if err != nil {
			return err
		}
		newRef, err := p.writeColumnChunk(ctx, part, data, n.Window == nil)
		if err != nil {
			return err
		}
		if p.txWrite == nil {
			if _, _, err = n.openChunkRef(ctx, p, newRef); err != nil {
				return err
			}
		}
		n.Through = ref.To
		n.Bytes += newRef.Bytes
		n.Tail = append(n.Tail, newRef)
		if p.live {
			n.Live = tableLiveNext(n.Live, newRef)
		}
		if n.Window != nil {
			if err = n.sealWindow(ctx, p); err != nil {
				return err
			}
		} else if len(n.Tail) == tableSegmentPageSize {
			raw, _ := json.Marshal(n.Tail)
			key, err := p.putTxPage(ctx, ref.To, raw)
			if err != nil {
				return err
			}
			n.Pages = append(n.Pages, key)
			n.Tail = nil
		}
	}
	if e.keep == 0 {
		return nil
	}
	n.Tip = h.Tip
	n.Checksum = n.digest()
	if n.Through != h.Through || !n.valid(n.id()) {
		return errTableSegmentDamage
	}
	if existing, err := p.readHead(n.id()); err == nil {
		if existing.Checksum != n.Checksum {
			return fmt.Errorf("a different saved range already uses these remaining columns. Keep the existing data and review the two sources")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	e.after = n
	return nil
}
func (p *retentionPlan) commit(ctx context.Context, s *tableSegments) error {
	// Write, reopen and verify every replacement before changing reachability.
	ranges, err := p.prepareRangeEdits()
	if err != nil {
		return err
	}
	if ranges != nil {
		defer ranges.close()
	}
	replacements := make(map[string]string)
	for i := range p.edits {
		e := &p.edits[i]
		if err := e.stage(ctx, ranges); err != nil {
			return err
		}
		if e.after != nil {
			key := e.pin.segmentHeadPath(e.after.id())
			if prior, ok := replacements[key]; ok && prior != e.after.Checksum {
				return fmt.Errorf("two saved ranges would replace the same column. Keep both sources and review the selected fields")
			}
			replacements[key] = e.after.Checksum
		}
	}
	for _, e := range p.edits {
		if e.after != nil && (e.pin.legacyTransactions || !e.after.rangeColumns()) {
			if err := e.pin.writeHead(ctx, e.after); err != nil {
				return err
			}
			if _, err := e.pin.readHead(e.after.id()); err != nil {
				return err
			}
			delete(s.checks, e.after.id())
		}
	}
	for _, e := range p.edits {
		h := e.before
		if h.Plan.Fields.has("expanded") && p.raw == nil && h.Through >= h.Plan.From {
			removed := (h.Plan.Fields &^ e.keep) | 1
			if err := e.pin.reflowRange(ctx, h.Plan.From, h.Through, removed, true, true); err != nil {
				return err
			}
		}
	}
	for _, r := range p.runs {
		if r.section != "" {
			continue
		}
		if err := r.pin.releaseChecked(ctx, r.path, r.digest, tableRunRequestBytes+1024); err != nil {
			return err
		}
	}
	if ranges != nil {
		if err := p.commitRangeEdits(ctx, s, ranges); err != nil {
			return err
		}
	}
	for _, live := range []bool{false, true} {
		var pin tableStorePin
		retired := map[string]bool{}
		blobs := map[string]bool{}
		for _, e := range p.edits {
			if e.pin.live != live {
				continue
			}
			if !e.pin.legacyTransactions && e.before.rangeColumns() {
				continue
			}
			pin = e.pin
			h := e.before
			if stored, err := pin.readHead(h.id()); err != nil || stored.Checksum != h.Checksum {
				return errTableSegmentDamage
			}
			retired[h.id()] = true
			if err := h.eachObject(ctx, pin, func(key string) { blobs[key] = true }); err != nil {
				return err
			}
		}
		if len(retired) == 0 {
			continue
		}
		ids, err := pin.listHeads()
		if err != nil {
			return err
		}
		// Keep every page and every payload still referenced anywhere else.
		for _, id := range ids {
			if retired[id] {
				continue
			}
			h, err := pin.readHead(id)
			if err != nil {
				return err
			}
			if err = h.eachObject(ctx, pin, func(key string) { delete(blobs, key) }); err != nil {
				return err
			}
		}
		for _, e := range p.edits {
			if e.pin.live != live {
				continue
			}
			if !e.pin.legacyTransactions && e.before.rangeColumns() {
				continue
			}
			id := e.before.id()
			if err = pin.releaseColumnHeader(ctx, &e.before); err != nil {
				return err
			}
			delete(s.checks, id)
		}
		for hash := range blobs {
			if err = pin.releaseChecked(ctx, pin.segmentBlobPath(hash), hash, bitcoinFieldMaxBytes); err != nil {
				return err
			}
		}
	}
	for _, track := range p.locators {
		if err := track.replace(ctx, p.locatorPin, nil, nil); err != nil {
			return err
		}
	}
	if p.coins != nil {
		if err := p.coins.remove(ctx, p.locatorPin); err != nil {
			return err
		}
	}
	if p.raw != nil {
		defer s.app.refreshIndexUsage()
		return p.raw.remove(ctx)
	}
	return nil
}
func (h *tableSegmentHead) eachObject(ctx context.Context, p tableStorePin, visit func(string)) error {
	for i := 0; i <= len(h.Pages); i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		refs, err := h.refs(p, i)
		if err != nil {
			return err
		}
		if i < len(h.Pages) {
			visit(h.Pages[i])
		}
		for _, ref := range refs {
			visit(ref.Hash)
			if ref.Shape != "" {
				visit(ref.Shape)
			}
		}
	}
	if h.Window != nil && h.Window.Pending != nil {
		visit(h.Window.Pending.Ref.Hash)
		if h.Window.Pending.Page != "" {
			visit(h.Window.Pending.Page)
		}
	}
	return nil
}

// The Blocks action owns only the v3 directory. Legacy bodies, downloaded
// sources, snapshots, headers and the user's external files are untouched.
type retainedArchive struct {
	pin           tableStorePin
	dir, revision string
	info          os.FileInfo
	paths         map[string]os.FileInfo
	bytes         int64
	unsafe        bool
}

func reviewRetainedArchive(ctx context.Context, p tableStorePin) (*retainedArchive, error) {
	dir := rawSegmentDir(p.app.dataDir)
	if err := updateapply.CheckPath(dir); err != nil {
		return nil, err
	}
	st, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return nil, errTableSegmentDamage
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, nil
	}
	a := &retainedArchive{pin: p, dir: dir, info: st, paths: map[string]os.FileInfo{}}
	var stats []any
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := entry.Name()
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		if !(rawArchiveMetadataName(name) || rawArchiveSegmentName(name)) || !windowRegularFile(info) {
			a.unsafe = true
			continue
		}
		a.paths[name] = info
		a.bytes += info.Size()
		stats = append(stats, []any{name, info.Size(), info.ModTime().UnixNano()})
	}
	a.revision = indexDigest(stats)
	return a, nil
}
func (a *retainedArchive) remove(ctx context.Context) error {
	p := a.pin
	if err := p.writable(); err != nil {
		return err
	}
	rawSegmentMu.Lock()
	defer rawSegmentMu.Unlock()
	rawSegmentSnapshotMu.Lock()
	defer rawSegmentSnapshotMu.Unlock()
	paths, _, unknown, err := rawSegmentWholeDeletePaths(p.app.dataDir)
	if err != nil {
		return err
	}
	if unknown > 0 || len(paths) != len(a.paths) || a.unsafe {
		return fmt.Errorf("cannot establish ownership of every file in the Blocks archive")
	}
	now, err := reviewRetainedArchive(ctx, p)
	if err != nil || now == nil || now.unsafe || now.revision != a.revision || !os.SameFile(now.info, a.info) {
		return fmt.Errorf("the Blocks archive changed. Review again")
	}
	parent := filepath.Dir(a.dir)
	root, err := os.OpenRoot(parent)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	name := ".retired-" + randomRequestID()
	if err = root.Rename(filepath.Base(a.dir), name); err != nil {
		return err
	}
	rawCoverageInvalidated(p.app.dataDir, true)
	old, err := root.OpenRoot(name)
	if err != nil {
		return err
	}
	defer old.Close()
	if info, err := old.Stat("."); err != nil || !os.SameFile(info, a.info) {
		return errTableSegmentDamage
	}
	for file, expected := range a.paths {
		info, err := old.Lstat(file)
		if err != nil || !windowRegularFile(info) || !os.SameFile(info, expected) || info.Size() != expected.Size() || !info.ModTime().Equal(expected.ModTime()) {
			return errTableSegmentDamage
		}
		if err = old.Remove(file); err != nil {
			return err
		}
	}
	old.Close()
	if err = root.Remove(name); err != nil {
		return err
	}
	return syncDirectory(parent)
}
