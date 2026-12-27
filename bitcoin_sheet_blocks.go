package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
)

type sheetBlocksQuery struct {
	visible                 []int64
	headersOnly             bool
	verifiedHeaders         *int64
	from, to, offset, limit int64
	tableSelection
}

type sheetBlockRow struct {
	Height       int64  `json:"height"`
	Period       int64  `json:"difficulty_period"`
	Era          int64  `json:"halving_era"`
	Subsidy      uint64 `json:"subsidy_sats"`
	Source       string `json:"body_source,omitempty"`
	Hash         string `json:"block_hash"`
	Offset       int    `json:"offset"`
	HeaderOffset int    `json:"header_offset"`
	HeaderLength int    `json:"header_length"`
	HeaderHex    string `json:"header_hex,omitempty"`
	BodyEnd      int    `json:"body_end,omitempty"`
	*SheetHeader
	*SheetBody
}

type sheetBlocksPage struct {
	Rows  []sheetBlockRow `json:"rows"`
	Total int64           `json:"total"`
	Tip   int64           `json:"tip_height"`
	Next  int64           `json:"next_offset,omitempty"`
}

// Retain one ascending permutation, independent of paging and direction.
// Shipped hashes are immutable. The last selected header commits to its prefix.
type sheetBlocksCache struct {
	mu           sync.Mutex
	from, to     int64
	sort, needle string
	headerEnd    int64
	headerHash   [32]byte
	heights      []int64
}

func parseSheetBlocks(r *http.Request) (sheetBlocksQuery, error) {
	q := sheetBlocksQuery{to: -1, limit: 50, tableSelection: tableSelection{sort: "height"}}
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return q, err
	}
	for name, v := range values {
		if len(v) != 1 {
			return q, fmt.Errorf("one %s required", name)
		}
		switch name {
		case "heights":
			for k := range values {
				if k != "heights" && k != "formula_data" {
					return q, fmt.Errorf("explicit heights cannot include sorting or filters")
				}
			}
			if len(v[0]) > 330 {
				return q, fmt.Errorf("choose at most 30 visible heights")
			}
			seen := map[int64]bool{}
			for _, token := range strings.Split(v[0], ",") {
				h, e := strconv.ParseUint(token, 10, 31)
				if e != nil || seen[int64(h)] || len(q.visible) >= 30 {
					return q, fmt.Errorf("choose up to 30 distinct nonnegative heights")
				}
				seen[int64(h)] = true
				q.visible = append(q.visible, int64(h))
			}
		case "headers_only":
			if v[0] != "1" {
				return q, fmt.Errorf("headers_only must be 1")
			}
			q.headersOnly = true
		case "formula_data":
			if err := q.setFormulaData(v[0]); err != nil {
				return q, err
			}
		case "from", "to", "limit", "offset":
			n, err := bBrowserNumber(values, name, 0)
			if err != nil {
				return q, err
			}
			switch name {
			case "from":
				q.from = n
			case "to":
				q.to = n
			case "offset":
				q.offset = n
			case "limit":
				q.limit = n
			}
		case "sort":
			if _, ok := sheetBlockColumns[v[0]]; !ok {
				return q, fmt.Errorf("invalid sort column")
			}
			q.sort = v[0]
		case "order":
			if v[0] != "asc" && v[0] != "desc" {
				return q, fmt.Errorf("order must be asc or desc")
			}
			q.desc = v[0] == "desc"
		default:
			if !isTableFilter(name) {
				return q, fmt.Errorf("unknown table parameter %s", name)
			}
		}
	}
	if (values.Has("q") || values.Has("eq")) && !values.Has("field") {
		values.Set("field", "block_hash")
	}
	if err := q.parseFilter(values, sheetBlockColumns); err != nil {
		return q, err
	}
	for i := range q.filters {
		f := &q.filters[i]
		if f.exact {
			f.text = strings.ToLower(f.text)
		} else {
			f.text = strings.TrimSpace(f.text)
		}
	}
	if q.headersOnly {
		if q.sort != "height" && q.sort != "block_hash" {
			return q, fmt.Errorf("header selection supports sorting by height or block hash")
		}
		for _, f := range q.filters {
			if f.field != "height" && f.field != "block_hash" {
				return q, fmt.Errorf("header selection supports filtering by height or block hash")
			}
		}
	}
	if q.limit < 1 || q.limit > 200 {
		return q, fmt.Errorf("page limit must be between 1 and 200")
	}
	if q.to >= 0 && q.to < q.from {
		return q, fmt.Errorf("to must be at least from")
	}
	return q, nil
}

func (a *app) handleTableBlocks(w http.ResponseWriter, r *http.Request) {
	if !safeLocalRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if !indexMethod(w, r, http.MethodGet) {
		return
	}
	q, err := parseSheetBlocks(r)
	if err != nil {
		jsonError(w, 400, err)
		return
	}
	page, err := a.sheetBlocksPage(r.Context(), q)
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, page)
}

func (a *app) sheetBlocksPage(ctx context.Context, q sheetBlocksQuery) (sheetBlocksPage, error) {
	page := sheetBlocksPage{Rows: []sheetBlockRow{}}
	metadata := q.sort != "height" && q.sort != "block_hash"
	var needle string
	if q.to < 0 {
		q.to = math.MaxInt64
	}
	impossible := false
	for _, f := range q.filters {
		switch f.field {
		case "height":
			q.from = max(q.from, f.min)
			q.to = min(q.to, f.max)
		case "block_hash":
			// A full-length substring is necessarily an exact match.
			if len(f.text) > 64 || f.exact && len(f.text) != 64 {
				impossible = true
			}
			if needle != "" {
				metadata = true
			}
			needle = f.text
		default:
			metadata = true
		}
	}
	scan := metadata || q.sort == "block_hash" || needle != ""
	if scan && !metadata {
		a.sheetBlocks.mu.Lock()
		defer a.sheetBlocks.mu.Unlock()
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	v, err := a.openBlockHashesLocked()
	if err != nil {
		return page, err
	}
	defer v.close()
	var proof tableHeaderProof
	if v.headers != nil {
		info, e := v.headers.Stat()
		if e != nil {
			return page, e
		}
		proof, e = a.tableHeaderProofLocked(ctx, v.headers, info)
		if e != nil {
			return page, e
		}
		q.verifiedHeaders = &proof.count
	}
	page.Tip = v.count - 1
	q.to = min(q.to, page.Tip)
	if q.from > q.to || impossible {
		return page, nil
	}
	page.Total = q.to - q.from + 1
	var heights []int64
	// A chain anchor depends only on the selected hashes and checked headers.
	// Even obtaining body metadata can open a concurrently advancing column,
	// pin a stale revision or consume the per-page scan budget.
	local := &sheetLocal{app: a}
	if !q.headersOnly {
		local = a.sheetLocalMetadata(ctx)
	}
	// An idle refresh of an ordered or filtered grid only needs its visible
	// identities. Never repeat the global permutation to refresh the cells.
	if len(q.visible) > 0 {
		for _, h := range q.visible {
			if h <= page.Tip {
				heights = append(heights, h)
			}
		}
		page.Total = int64(len(heights))
	} else if scan {
		if metadata {
			heights, err = local.selectHeights(ctx, v, q)
			q.desc = false // Missing values stay last in both directions.
		} else {
			heights, err = a.sheetBlocks.matchingHeights(ctx, v, q, needle)
		}
		if err != nil {
			return page, err
		}
		page.Total = int64(len(heights))
	}
	end := min(q.offset+q.limit, page.Total)
	// Ordinary pages are contiguous even in descending order. Sparse
	// overrides and permutations still read exactly one record per height.
	var window []byte
	var first int64
	if !scan && len(q.visible) == 0 && end > q.offset {
		first = q.from + q.offset
		if q.desc {
			first = q.from + page.Total - end
		}
		if n := min(end-q.offset, v.headerCount-first); n > 0 {
			window = make([]byte, n*80)
			if _, err = v.headers.ReadAt(window, first*80); err != nil {
				return sheetBlocksPage{}, err
			}
		}
	}
	for i := q.offset; i < end; i++ {
		if err := ctx.Err(); err != nil {
			return page, err
		}
		pos := i
		if q.desc {
			pos = page.Total - 1 - i
		}
		h := q.from + pos
		if scan || len(q.visible) > 0 {
			h = heights[pos]
		}
		var target blockTarget
		if off := (h - first) * 80; off >= 0 && off+80 <= int64(len(window)) {
			header := window[off : off+80]
			target.ExpectedHeader = header
			target.HashRaw = hash256(header)
			target.HashDisplay = reverseHex(target.HashRaw[:])
		} else {
			target, err = v.at(h)
			if err != nil {
				return page, err
			}
		}
		row := sheetBlockRow{Height: h, Hash: target.HashDisplay, HeaderLength: 80,
			Period: h / 2016, Era: h / 210000, Subsidy: subsidyAtHeight(h)}
		hdr, body := local.at(h, target.HashRaw, target.ExpectedHeader, true)
		row.SheetBody = body
		if body != nil {
			if q.formulaData {
				row.BodyEnd = body.Length
			}
			row.Source = "Local"
			if local.borrowedHit {
				row.Source = "Earlier Gateway (read-only)"
			} else if body.Length == 0 {
				row.Source = "Saved column"
			}
			if p := local.temporary[h]; p != nil && hash256(p.Header[:]) == target.HashRaw {
				row.Source = local.sources[h]
			}
		}
		if h < v.headerCount {
			hdr = target.ExpectedHeader
			if h >= proof.count {
				hdr = nil
			}
		}
		if len(hdr) == 80 {
			row.SheetHeader = decodeSheetHeader(hdr)
			if q.formulaData {
				row.HeaderHex = hex.EncodeToString(hdr)
			}
		}
		page.Rows = append(page.Rows, row)
	}
	if v.headers != nil {
		current, e := os.Stat(a.headersPath)
		if e != nil || !proof.matches(current) {
			return sheetBlocksPage{}, fmt.Errorf("headers changed while reading the page")
		}
	}
	if err := local.saved.confirm(); err != nil {
		return sheetBlocksPage{}, err
	}
	if end < page.Total {
		page.Next = end
	}
	return page, nil
}

func (c *sheetBlocksCache) matchingHeights(ctx context.Context, v blockHashLookup, q sheetBlocksQuery, contains string) ([]int64, error) {
	headerEnd := min(q.to+1, v.headerCount)
	var headerHash [32]byte
	if headerEnd > q.from {
		last, err := v.at(headerEnd - 1)
		if err != nil {
			return nil, err
		}
		headerHash = last.HashRaw
	}
	if c.heights != nil && c.from == q.from && c.to == q.to && c.sort == q.sort && c.needle == contains && c.headerEnd == headerEnd && c.headerHash == headerHash {
		return c.heights, nil
	}

	// Read headers in batches. The shipped suffix is already packed in wire
	// order, so it needs neither a copy nor a hex string per row.
	selected := make([][32]byte, max(0, headerEnd-q.from))
	if len(selected) != 0 {
		buf := make([]byte, min(2048, len(selected))*80)
		for i := 0; i < len(selected); {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			n := min(len(buf)/80, len(selected)-i)
			if _, err := v.headers.ReadAt(buf[:n*80], (q.from+int64(i))*80); err != nil {
				return nil, err
			}
			for j := 0; j < n; j++ {
				selected[i+j] = hash256(buf[j*80 : (j+1)*80])
			}
			i += n
		}
	}
	raw := func(h int64) []byte {
		if h < headerEnd {
			return selected[h-q.from][:]
		}
		return v.a.shippedHashes[h*32 : (h+1)*32]
	}
	needle := []byte(contains)
	heights := make([]int64, 0, q.to-q.from+1)
	for h := q.from; h <= q.to; h++ {
		if h%2048 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if len(needle) > 0 {
			var display [32]byte
			var encoded [64]byte
			for i, b := range raw(h) {
				display[31-i] = b
			}
			hex.Encode(encoded[:], display[:])
			if !bytes.Contains(encoded[:], needle) {
				continue
			}
		}
		heights = append(heights, h)
	}
	if q.sort == "block_hash" {
		// Display order compares the most significant end of a wire hash first.
		slices.SortFunc(heights, func(i, j int64) int {
			a, b := raw(i), raw(j)
			for k := 24; k >= 0; k -= 8 {
				if d := cmp.Compare(binary.LittleEndian.Uint64(a[k:]), binary.LittleEndian.Uint64(b[k:])); d != 0 {
					return d
				}
			}
			return cmp.Compare(i, j)
		})
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.from, c.to, c.sort, c.needle = q.from, q.to, q.sort, contains
	c.headerEnd, c.headerHash, c.heights = headerEnd, headerHash, heights
	return heights, nil
}
