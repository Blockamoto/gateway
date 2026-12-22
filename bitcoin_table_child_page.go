package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"mime"
	"net/http"
	"slices"
	"sort"
	"strings"
)

type childPagePin struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
	Live     bool   `json:"live"`
}

func (p childPagePin) source() secondarySource {
	kind := "calculation"
	if p.Live {
		kind = "live-calculation"
	}
	return secondarySource{Kind: kind, ID: p.ID, Revision: p.Revision}
}

type childPageRequest struct {
	Sources []childPagePin    `json:"sources"`
	Fields  []string          `json:"fields"`
	Offset  int               `json:"offset"`
	Limit   int               `json:"limit"`
	Order   string            `json:"order"`
	From    *int64            `json:"from,omitempty"`
	To      *int64            `json:"to,omitempty"`
	Focus   string            `json:"focus,omitempty"`
	Within  *childParentScope `json:"within,omitempty"`
	seek    secondarySeek
	Search  *struct {
		Field   string  `json:"field"`
		Value   string  `json:"value"`
		Kind    string  `json:"kind,omitempty"`
		Upper   *string `json:"upper,omitempty"`
		NoLower bool    `json:"no_lower,omitempty"`
		Above   bool    `json:"above,omitempty"`
	} `json:"search"`
}

type childPageResponse struct {
	SearchMode    string                   `json:"search_mode,omitempty"`
	Name          string                   `json:"name"`
	Parent        string                   `json:"parent"`
	Total         int                      `json:"total"`
	Offset        int                      `json:"offset"`
	Limit         int                      `json:"limit"`
	Rows          []bitcoinRow             `json:"rows"`
	Coverage      []bitcoinSpan            `json:"coverage"`
	FieldCoverage map[string][]bitcoinSpan `json:"field_coverage"`
	Indexed       bool                     `json:"indexed"`
}

func (s *tableSegments) childPage(ctx context.Context, r *http.Request) (any, int, error) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return nil, 415, fmt.Errorf("application/json required")
	}
	var q childPageRequest
	d := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil || d.Decode(new(any)) != io.EOF || len(q.Sources) == 0 || len(q.Sources) > tableRunMaxFiles+tableLiveMaxRuns ||
		q.Limit < 1 || q.Limit > 200 || q.Offset < 0 || q.Offset > 1<<30 || len(q.Fields) > 128 ||
		q.Order != "" && q.Order != "asc" && q.Order != "desc" || q.Search != nil && (q.Search.Field == "" || len(q.Search.Value) > 65536) {
		return nil, 400, fmt.Errorf("choose saved sources and up to 200 rows per page")
	}
	seenFields := map[string]bool{}
	for _, f := range q.Fields {
		if f == "" || len(f) > 1024 || seenFields[f] {
			return nil, 400, fmt.Errorf("choose distinct child fields")
		}
		seenFields[f] = true
	}
	if err := q.prepare(seenFields); err != nil {
		return nil, 400, err
	}
	for _, pin := range q.Sources {
		if !pin.source().valid() {
			return nil, 400, fmt.Errorf("invalid saved source pin")
		}
	}
	page, err := s.readChildPage(ctx, q)
	if err != nil {
		return nil, 409, err
	}
	return page, 200, nil
}

// Use the same source checks as pinned receipt reads. Neither the recipe
// nor the contents of a stored field are executable here.
func (s *tableSegments) childRead(ctx context.Context, pin childPagePin, values bool) (tableRunSummary, error) {
	read := s.readTableRunsMode
	if pin.Live {
		read = s.readLiveRunMode
	}
	result, _, err := read(ctx, "id="+pin.ID+"&revision="+pin.Revision, values)
	if err != nil {
		return tableRunSummary{}, err
	}
	var run tableRunSummary
	switch x := result.(type) {
	case tableRunSummary:
		run = x
	case tableLiveRun:
		run = x.tableRunSummary
	}
	if run.State != "ready" || values && len(run.Values) == 0 {
		return run, fmt.Errorf("verify all saved source ranges before opening this table. %s", run.Message)
	}
	return run, nil
}

type childPageRecipe struct {
	Name        string   `json:"name"`
	Parent      string   `json:"parent"`
	Fields      []string `json:"fields"`
	Functions   []string `json:"functions"`
	Count       string   `json:"count"`
	Project     []string `json:"project,omitempty"`
	projection  [32]byte
	fingerprint string
}

func childRecipe(run tableRunSummary) (childPageRecipe, [32]byte, error) {
	var def struct {
		Mode   string
		Recipe struct {
			Format, Runtime, Expressions, Fingerprint string
			Dependencies                              json.RawMessage
			Recipe                                    struct{ Child childPageRecipe }
		}
	}
	err := json.Unmarshal(run.Definition, &def)
	book := def.Recipe
	c := book.Recipe.Child
	bad := fmt.Errorf("incompatible saved child table")
	if err != nil || def.Mode != "fields" || book.Format != "gateway.table/1" || book.Runtime != "quickjs-wasm-0.32.0/table-js-1" || book.Expressions != "table-expression-v1" ||
		!recipeStoreHashValid(book.Fingerprint) || c.Name == "" || c.Count == "" || len(c.Fields) == 0 || len(c.Fields) > 128 ||
		!slices.Contains([]string{"blocks", "transactions", "inputs", "outputs", "witnesses", "script"}, c.Parent) {
		return c, [32]byte{}, bad
	}
	projection := c.Project
	// The worker fingerprints a projection separately from an unprojected
	// workbook, even when both happen to contain all the same fields.
	projected, _ := json.Marshal(projection)
	c.projection, c.fingerprint = sha256.Sum256(projected), book.Fingerprint
	c.Project = nil
	raw, _ := json.Marshal([]any{c, book.Dependencies})
	known := map[string]bool{}
	for _, assignment := range c.Fields {
		label, _, ok := strings.Cut(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(assignment), "=")), "=")
		label = strings.TrimSpace(strings.Trim(strings.TrimSpace(label), "[]"))
		if !ok || label == "" || known[label] {
			return c, [32]byte{}, bad
		}
		known[label] = true
		if projection == nil {
			c.Project = append(c.Project, label)
		}
	}
	if projection != nil {
		if len(projection) == 0 {
			return c, [32]byte{}, bad
		}
		for _, label := range projection {
			if !known[label] {
				return c, [32]byte{}, bad
			}
			delete(known, label)
		}
		c.Project = projection
	}
	return c, sha256.Sum256(raw), nil
}

func childVector(run tableRunSummary, parent string) (secondaryVector, error) {
	var data struct{ Tables map[string]json.RawMessage }
	var v secondaryVector
	if json.Unmarshal(run.Values, &data) != nil || decodeSecondaryJSON(data.Tables[parent], &v) != nil {
		return v, fmt.Errorf("invalid saved child table")
	}
	_, err := v.fields(run.From, run.To)
	return v, err
}

func childCoverage(spans []bitcoinSpan) []bitcoinSpan {
	sort.Slice(spans, func(i, j int) bool { return spans[i].From < spans[j].From })
	out := spans[:0]
	for _, span := range spans {
		n := len(out)
		if n == 0 || span.From > out[n-1].To+1 {
			out = append(out, span)
		} else {
			out[n-1].To = max(span.To, out[n-1].To)
		}
	}
	return out
}

type childPageColumn struct {
	pin    childPagePin
	start  int
	digest [32]byte
}

type childPageBlock struct {
	size    int
	columns map[string]childPageColumn
	matches []int
	within  []bool
}

type childPageWindow struct {
	height     int64
	first, end int
	block      *childPageBlock
}

const childPositionKey = ""

// Build a compact directory of nonempty heights. Overlapping projections
// must have exactly the same ordered coordinates, even on empty heights.
func childWindows(v *secondaryVector, blocks map[int64]*childPageBlock, seen []bitcoinSpan, span bitcoinSpan) ([]childPageWindow, error) {
	var windows []childPageWindow
	conflict := fmt.Errorf("saved projections disagree on child rows")
	for i, parent := range v.Parents {
		h, _ := parent["height"].(json.Number).Int64()
		first, end := int(v.starts[i]), v.Length
		if i+1 < len(v.starts) {
			end = int(v.starts[i+1])
		}
		n := len(windows)
		if n > 0 && windows[n-1].height > h {
			return nil, conflict
		}
		if n > 0 && windows[n-1].height == h {
			windows[n-1].end = end
			continue
		}
		windows = append(windows, childPageWindow{height: h, first: first, end: end})
	}
	for h := range blocks {
		if h < span.From || h > span.To {
			continue
		}
		idx := sort.Search(len(windows), func(i int) bool { return windows[i].height >= h })
		if idx == len(windows) || windows[idx].height != h {
			return nil, conflict
		}
	}
	for i, w := range windows {
		b := blocks[w.height]
		if b == nil {
			for _, prior := range seen {
				if prior.From <= w.height && prior.To >= w.height {
					return nil, conflict
				}
			}
			b = &childPageBlock{size: w.end - w.first, columns: map[string]childPageColumn{}}
			blocks[w.height] = b
		} else if b.size != w.end-w.first {
			return nil, conflict
		}
		windows[i].block = b
	}
	return windows, nil
}

func (w childPageWindow) claim(key string, pin childPagePin, hash [32]byte) error {
	if existing, ok := w.block.columns[key]; ok {
		if existing.digest != hash {
			return fmt.Errorf("conflicting saved projections at block %d", w.height)
		}
	} else {
		w.block.columns[key] = childPageColumn{pin: pin, start: w.first, digest: hash}
	}
	return nil
}

func childPositions(ctx context.Context, v *secondaryVector, windows []childPageWindow, pin childPagePin, parent string, anchors map[int64]string, within *childParentScope) error {
	bad := fmt.Errorf("invalid saved child positions")
	keys := [...]string{"input_index", "output_index", "item_index", "token_index", "occurrence", "transaction_ordinal"}
	var columns [len(keys)][]childCoordinate
	for i, key := range keys {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw, ok := v.Fields[key]
		if ok {
			columns[i] = make([]childCoordinate, 0, v.Length)
			if len(raw) == 0 || raw[0] != '[' || json.Unmarshal(raw, &columns[i]) != nil || len(columns[i]) > v.Length {
				return bad
			}
		}
		if i >= 4 && len(columns[i]) != v.Length {
			return bad
		}
	}
	group := 0
	for _, window := range windows {
		if err := ctx.Err(); err != nil {
			return err
		}
		digest := sha256.New()
		var last, lastOrder [5]int64
		// Each in-memory comparison key contains both 64-byte hashes
		// (zero TX bytes for block parents) and five fixed-width coordinates.
		// Occurrence and ordinal are checked against this same ordered stream.
		var record [128 + 5*8]byte
		if within != nil && within.Height == window.height && window.block.within == nil {
			window.block.within = make([]bool, window.end-window.first)
		}
		var occurrence, ordinal int64
		var txid string
		tx := int64(-1)
		for row := window.first; row < window.end; row++ {
			if row%256 == 0 && ctx.Err() != nil {
				return ctx.Err()
			}
			for group+1 < len(v.starts) && int(v.starts[group+1]) <= row {
				group++
			}
			if row == int(v.starts[group]) {
				p := v.Parents[group]
				h, _ := p["block_hash"].(string)
				if prev, ok := anchors[window.height]; ok && prev != h {
					return bad
				}
				anchors[window.height] = h
				copy(record[:64], h)
				if parent == "blocks" {
					if p["tx_index"] != nil || p["txid"] != nil {
						return bad
					}
				} else {
					num, ok := p["tx_index"].(json.Number)
					index, e := num.Int64()
					id, _ := p["txid"].(string)
					if !ok || e != nil || index < 0 || index > 1<<32-1 || p["txid"] != nil && !recipeStoreHashValid(id) || index == tx && id != txid {
						return bad
					}
					tx, txid = index, id
					clear(record[64:128])
					copy(record[64:128], txid)
				}
			}
			position := [5]int64{tx, -1, -1, -1, -1}
			for i, col := range columns[:4] {
				if row < len(col) {
					position[i+1] = int64(col[row])
				}
			}
			if row == window.first || position[0] != last[0] {
				ordinal = 0
			}
			if row == window.first || position != last {
				order, valid := childParentOrder(parent, position)
				if !valid || row != window.first && slices.Compare(order[:], lastOrder[:]) <= 0 {
					return bad
				}
				for i, value := range position {
					binary.LittleEndian.PutUint64(record[128+8*i:], uint64(value))
				}
				lastOrder = order
				occurrence = 0
			}
			if int64(columns[4][row]) != occurrence || int64(columns[5][row]) != ordinal {
				return bad
			}
			if within != nil && within.Height == window.height {
				window.block.within[row-window.first] = within.matches(position)
			}
			digest.Write(record[:])
			occurrence++
			ordinal++
			last = position
		}
		if err := window.claim(childPositionKey, pin, [32]byte(digest.Sum(nil))); err != nil {
			return err
		}
	}
	return nil
}

// Borrow each encoded cell from its immutable column only while the one
// receipt is open. Never retain an entire table to serve a page.
type childCell []byte

func (cell *childCell) UnmarshalJSON(data []byte) error { *cell = data; return nil }

func (s *tableSegments) childColumns(ctx context.Context, v *secondaryVector, windows []childPageWindow, pin childPagePin, c childPageRecipe, q childPageRequest, out *childPageResponse) error {
	// Reuse the cell offsets. JSON decoding replaces every element and
	// no entry survives beyond this receipt.
	cells := make([]childCell, 0, v.Length)
	for _, field := range c.Project {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw := v.Fields[field]
		if v.Length == 0 && raw == nil {
			continue
		}
		if len(raw) == 0 || raw[0] != '[' {
			return fmt.Errorf("missing projected field %q", field)
		}
		search := q.Search != nil && q.Search.Field == field
		var lookedUp, indexed bool
		var hits map[uint32]string
		if json.Unmarshal(raw, &cells) != nil || len(cells) != v.Length {
			return fmt.Errorf("incomplete projected field %q", field)
		}
		for _, w := range windows {
			_, duplicate := w.block.columns[field]
			// Authenticate overlaps even when this receipt contributes no
			// rows to the query. Only consult lookups for selected rows.
			selected := search && !duplicate && q.contains(w.height)
			if selected && !lookedUp {
				var err error
				hits, indexed, err = s.childIndexedSeek(ctx, pin.source(), c.Parent, field, q.seek, v.Length)
				if err != nil {
					return err
				}
				lookedUp = true
				out.Indexed = out.Indexed || indexed
				mode := "scan"
				if indexed {
					mode = "index"
				}
				if out.SearchMode == "" {
					out.SearchMode = mode
				} else if out.SearchMode != mode {
					out.SearchMode = "mixed"
				}
			}
			digest := sha256.New()
			for row := w.first; row < w.end; row++ {
				if row%256 == 0 && ctx.Err() != nil {
					return ctx.Err()
				}
				cell := cells[row]
				digest.Write(cell)
				digest.Write([]byte{0})
				if !selected || q.Within != nil && !w.block.within[row-w.first] {
					continue
				}
				expected := hits[uint32(row)]
				if indexed && expected == "" {
					continue
				}
				match, err := q.matchCell(cell, expected)
				if err != nil {
					return err
				}
				if match {
					w.block.matches = append(w.block.matches, row-w.first)
				}
			}
			if err := w.claim(field, pin, [32]byte(digest.Sum(nil))); err != nil {
				return err
			}
		}
	}
	return nil
}

type childPagePick struct {
	row int
	dst bitcoinRow
}

// One bounded, immutable directory per service. It contains row offsets
// and digests only. A hit still streams and hashes every pinned receipt,
// confirms the sources and rechecks the headers. Searches re-open indexes.
type childPageDirectory struct {
	pins         []childPagePin
	name, parent string
	coverage     []bitcoinSpan
	fields       map[string][]bitcoinSpan
	blocks       map[int64]*childPageBlock
	anchors      map[int64]string
}

func (s *tableSegments) readChildPage(ctx context.Context, q childPageRequest) (childPageResponse, error) {
	out := childPageResponse{Offset: q.Offset, Limit: q.Limit, Rows: []bitcoinRow{}, FieldCoverage: map[string][]bitcoinSpan{}}
	var identity [32]byte
	blocks := map[int64]*childPageBlock{}
	anchors := map[int64]string{}
	pins := map[childPagePin]bool{}
	var directorySize int
	cache := s.childDirectory
	hit := q.Search == nil && q.Within == nil && cache != nil && slices.Equal(cache.pins, q.Sources)
	vectors := map[childPagePin]secondaryVector{}
	retain := 4 << 20
	if hit {
		blocks, anchors = cache.blocks, cache.anchors
		out.Name, out.Parent, out.Coverage = cache.name, cache.parent, cache.coverage
		out.FieldCoverage = maps.Clone(cache.fields)
		for _, pin := range q.Sources {
			pins[pin] = true
		}
	} else {
		fingerprints := make(map[[32]byte]string)
		for _, pin := range q.Sources {
			if pins[pin] {
				continue
			}
			pins[pin] = true
			run, err := s.childRead(ctx, pin, true)
			if err != nil {
				return out, err
			}
			c, id, err := childRecipe(run)
			if err != nil {
				return out, err
			}
			if out.Name == "" {
				identity = id
				out.Name = c.Name
				out.Parent = c.Parent
			} else if identity != id {
				return out, fmt.Errorf("saved projections use different child recipes")
			}
			if old, ok := fingerprints[c.projection]; ok && old != c.fingerprint {
				return out, fmt.Errorf("the saved child calculation changed. Recheck its definition")
			}
			fingerprints[c.projection] = c.fingerprint
			if old, ok := anchors[run.To]; ok && old != run.BlockHash {
				return out, fmt.Errorf("saved calculation anchors disagree")
			}
			anchors[run.To] = run.BlockHash
			v, err := childVector(run, c.Parent)
			if err != nil {
				return out, err
			}
			if cost := len(run.Values) + len(v.Parents)*1024; cost <= retain {
				vectors[pin] = v
				retain -= cost
			}
			span := bitcoinSpan{From: run.From, To: run.To}
			windows, err := childWindows(&v, blocks, out.Coverage, span)
			if err != nil {
				return out, err
			}
			directorySize += len(windows) * (len(c.Project) + 1)
			if directorySize > 1000000 {
				return out, fmt.Errorf("too many saved projections for one page. Select fewer ranges")
			}
			if err = childPositions(ctx, &v, windows, pin, c.Parent, anchors, q.Within); err != nil {
				return out, err
			}
			if err = s.childColumns(ctx, &v, windows, pin, c, q, &out); err != nil {
				return out, err
			}
			out.Coverage = append(out.Coverage, span)
			for _, f := range c.Project {
				out.FieldCoverage[f] = append(out.FieldCoverage[f], span)
			}
		}
		out.Coverage = childCoverage(out.Coverage)
		for f, spans := range out.FieldCoverage {
			out.FieldCoverage[f] = childCoverage(spans)
		}
		if q.Search == nil && q.Within == nil && directorySize <= 32768 && len(blocks) <= 8192 {
			// Keep the unfiltered directory immutable. Range clipping replaces
			// entries in the page map, even on the first request for these pins.
			s.childDirectory = &childPageDirectory{q.Sources, out.Name, out.Parent, out.Coverage, maps.Clone(out.FieldCoverage), blocks, anchors}
		}
	}
	if q.Search != nil && out.SearchMode == "" {
		out.SearchMode = "scan"
	}
	out.Coverage = q.clip(out.Coverage)
	// A covered block with zero children never enters childPositions.
	// Verify the requested parent against the active chain in that case too.
	if w := q.Within; w != nil && len(out.Coverage) > 0 {
		if h, ok := anchors[w.Height]; ok && h != w.Hash {
			return out, fmt.Errorf("the selected parent block changed")
		}
		anchors[w.Height] = w.Hash
	}
	for _, f := range q.Fields {
		if _, ok := out.FieldCoverage[f]; !ok {
			out.FieldCoverage[f] = []bitcoinSpan{}
		}
	}
	for field, spans := range out.FieldCoverage {
		out.FieldCoverage[field] = q.clip(spans)
	}
	heights := make([]int64, 0, len(blocks))
	for h := range blocks {
		heights = append(heights, h)
	}
	slices.Sort(heights)
	if q.Order == "desc" {
		slices.Reverse(heights)
	}
	// Only open projected columns from receipts that intersect this page.
	picks := map[childPagePin]map[string][]childPagePick{}
	for _, height := range heights {
		if !q.contains(height) {
			continue
		}
		block := blocks[height]
		if q.Focus != "" {
			if _, ok := block.columns[q.Focus]; !ok {
				continue
			}
		}
		if q.Within != nil && q.Search == nil {
			for i, valid := range block.within {
				if valid {
					block.matches = append(block.matches, i)
				}
			}
		}
		n := block.size
		if q.Search != nil || q.Within != nil {
			n = len(block.matches)
		}
		for i := max(0, q.Offset-out.Total); i < n && len(out.Rows) < q.Limit; i++ {
			index := i
			if q.Order == "desc" {
				index = n - i - 1
			}
			if q.Search != nil || q.Within != nil {
				index = block.matches[index]
			}
			row := bitcoinRow{}
			out.Rows = append(out.Rows, row)
			for _, f := range append([]string{childPositionKey}, q.Fields...) {
				col, ok := block.columns[f]
				if !ok {
					continue
				}
				if picks[col.pin] == nil {
					picks[col.pin] = map[string][]childPagePick{}
				}
				picks[col.pin][f] = append(picks[col.pin][f], childPagePick{row: col.start + index, dst: row})
			}
		}
		out.Total += n
	}
	if hit {
		for pin := range pins {
			if picks[pin] == nil {
				if _, err := s.childRead(ctx, pin, false); err != nil {
					return out, err
				}
			}
		}
	}
	bytesLeft := 16 << 20
	for pin, fields := range picks {
		v, ok := vectors[pin]
		if !ok {
			run, err := s.childRead(ctx, pin, true)
			if err != nil {
				return out, err
			}
			v, err = childVector(run, out.Parent)
			if err != nil {
				return out, err
			}
		}
		for _, pick := range fields[childPositionKey] {
			parent := v.Parents[sort.Search(len(v.starts), func(i int) bool { return int(v.starts[i]) > pick.row })-1]
			for _, key := range []string{"height", "block_hash", "tx_index", "txid"} {
				if value, ok := parent[key]; ok {
					pick.dst[key] = value
				}
			}
		}
		cells := make([]childCell, 0, v.Length)
		for key, raw := range v.Fields {
			selected := fields[key]
			if slices.Contains(secondaryPositions, key) || key == "transaction_ordinal" {
				selected = fields[childPositionKey]
			}
			if len(selected) == 0 {
				continue
			}
			if err := ctx.Err(); err != nil {
				return out, err
			}
			if json.Unmarshal(raw, &cells) != nil {
				return out, fmt.Errorf("invalid projected values")
			}
			for _, pick := range selected {
				if pick.row >= len(cells) {
					continue
				}
				cell := cells[pick.row]
				bytesLeft -= len(cell)
				if bytesLeft < 0 {
					return out, fmt.Errorf("choose fewer fields or a smaller page")
				}
				if len(cell) > 0 && (cell[0] == '-' || cell[0] >= '0' && cell[0] <= '9') {
					// Older receipts can contain an untagged integer literal.
					// Keep the stored bytes and index keys intact, and protect
					// only the value that crosses the browser boundary.
					pick.dst[key] = globalBrowserValue(json.Number(cell))
				} else {
					pick.dst[key] = append(json.RawMessage(nil), cell...)
				}
			}
		}
	}
	return out, s.verifyChildAnchors(ctx, anchors)
}

// Check all selected heights together after the last receipt read, including
// ranges with no child rows. No page can straddle a header replacement.
func (s *tableSegments) verifyChildAnchors(ctx context.Context, anchors map[int64]string) error {
	a := s.app
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	view, err := a.openBlockHashesLocked()
	if err != nil {
		return err
	}
	defer view.close()
	var header [80]byte
	for h, want := range anchors {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := view.headers.ReadAt(header[:], 80*h); err != nil {
			return err
		}
		hash := hash256(header[:])
		if reverseHex(hash[:]) != want {
			return fmt.Errorf("selected header at height %d changed. Recheck the saved source", h)
		}
	}
	return nil
}
