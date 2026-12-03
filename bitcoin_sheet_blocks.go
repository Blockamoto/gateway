package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
)

type sheetBlocksQuery struct {
	from, to, offset, limit int64
	byHash, desc            bool
	contains                string
}

type sheetBlockRow struct {
	Height int64  `json:"height"`
	Hash   string `json:"block_hash"`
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
	mu         sync.Mutex
	query      sheetBlocksQuery
	headerEnd  int64
	headerHash [32]byte
	heights    []int64
}

func parseSheetBlocks(r *http.Request) (sheetBlocksQuery, error) {
	q := sheetBlocksQuery{to: -1, limit: 50}
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return q, err
	}
	for name, v := range values {
		if len(v) != 1 {
			return q, fmt.Errorf("one %s required", name)
		}
		switch name {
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
			if v[0] != "height" && v[0] != "block_hash" {
				return q, fmt.Errorf("sort must be height or block_hash")
			}
			q.byHash = v[0] == "block_hash"
		case "order":
			if v[0] != "asc" && v[0] != "desc" {
				return q, fmt.Errorf("order must be asc or desc")
			}
			q.desc = v[0] == "desc"
		case "q":
			q.contains = strings.ToLower(strings.TrimSpace(v[0]))
		default:
			return q, fmt.Errorf("unknown table parameter %s", name)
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
	scan := q.byHash || q.contains != ""
	if scan {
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
	page.Tip = v.count - 1
	if q.to < 0 || q.to > page.Tip {
		q.to = page.Tip
	}
	if q.from > q.to || len(q.contains) > 64 {
		return page, nil
	}
	page.Total = q.to - q.from + 1
	var heights []int64
	if scan {
		heights, err = a.sheetBlocks.matchingHeights(ctx, v, q)
		if err != nil {
			return page, err
		}
		page.Total = int64(len(heights))
	}
	end := min(q.offset+q.limit, page.Total)
	for i := q.offset; i < end; i++ {
		if err := ctx.Err(); err != nil {
			return page, err
		}
		pos := i
		if q.desc {
			pos = page.Total - 1 - i
		}
		h := q.from + pos
		if scan {
			h = heights[pos]
		}
		target, err := v.at(h)
		if err != nil {
			return page, err
		}
		page.Rows = append(page.Rows, sheetBlockRow{h, target.HashDisplay})
	}
	if end < page.Total {
		page.Next = end
	}
	return page, nil
}

func (c *sheetBlocksCache) matchingHeights(ctx context.Context, v blockHashLookup, q sheetBlocksQuery) ([]int64, error) {
	q.limit, q.offset, q.desc = 0, 0, false
	headerEnd := min(q.to+1, v.headerCount)
	var headerHash [32]byte
	if headerEnd > q.from {
		last, err := v.at(headerEnd - 1)
		if err != nil {
			return nil, err
		}
		headerHash = last.HashRaw
	}
	if c.heights != nil && c.query == q && c.headerEnd == headerEnd && c.headerHash == headerHash {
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
	needle := []byte(q.contains)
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
	if q.byHash {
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
	c.query, c.headerEnd, c.headerHash, c.heights = q, headerEnd, headerHash, heights
	return heights, nil
}
