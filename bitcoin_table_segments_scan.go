package main

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// A calculation has a stricter contract than browsing an individual chunk.
// It must pin the completed, fully rechecked head on every request. The
// caller may request one height, a bounded batch, or page one dense scope.
type segmentScanQuery struct {
	pinned, statusOnly, bundle bool
	parts                      []string
	hash                       string
	limit                      int
}

func parseSegmentScanQuery(p url.Values) (segmentScanQuery, bitcoinFieldQuery, error) {
	scan := segmentScanQuery{pinned: true}
	var q bitcoinFieldQuery
	bad := fmt.Errorf("provide a run revision and one height or block hash with scope=scan")
	if len(p["revision"]) != 1 || !recipeStoreHashValid(p.Get("revision")) {
		return scan, q, bad
	}
	if len(p) == 1 {
		scan.statusOnly = true
		q.revision = p.Get("revision")
		return scan, q, nil
	}
	if p.Get("scope") != "scan" {
		// Dense, pinned reads cover a single height. Keep their string-byte
		// budget in page() and allow bounded batches of small records without
		// reopening and verifying a large chunk for every 500 instructions.
		row, err := parseBitcoinFieldPage(p.Encode(), 8192)
		if err != nil {
			return scan, q, err
		}
		if row.scope == "" || row.height < 0 {
			return scan, q, bad
		}
		return scan, row, nil
	}
	scan.bundle = true
	q.revision = p.Get("revision")
	if p.Has("height") == p.Has("hash") {
		return scan, q, bad
	}
	for key, values := range p {
		if len(values) != 1 {
			return scan, q, bad
		}
		value := values[0]
		switch key {
		case "scope", "revision":
		case "height":
			height, err := strconv.ParseUint(value, 10, 31)
			if err != nil {
				return scan, q, bad
			}
			q.height = int64(height)
		case "hash":
			if !recipeStoreHashValid(value) {
				return scan, q, bad
			}
			scan.hash = value
		case "limit":
			n, err := strconv.ParseUint(value, 10, 31)
			if err != nil || n < 1 || n > bitcoinFieldMaxBlocks {
				return scan, q, fmt.Errorf("scan limit must be from 1 to %d", bitcoinFieldMaxBlocks)
			}
			scan.limit = int(n)
		case "parts":
			if value == "" {
				continue
			}
			if len(value) > 128 {
				return scan, q, bad
			}
			seen := map[string]bool{}
			for _, key := range strings.Split(value, ",") {
				switch key {
				case "block", "transactions", "inputs", "outputs", "witnesses", "operations":
					if seen[key] {
						return scan, q, fmt.Errorf("duplicate scan scope %s", key)
					}
					seen[key] = true
					scan.parts = append(scan.parts, key)
				default:
					return scan, q, fmt.Errorf("expected block, transactions, inputs, outputs, witnesses or operations")
				}
			}
		default:
			return scan, q, bad
		}
	}
	return scan, q, nil
}

// Only for explicit fixed references. The normal height path binary-searches
// the saved chunk directory. Hash lookup streams local headers in bounded
// windows and the caller still checks the corresponding saved chunk.
func (s *tableSegments) findSegmentHashLocked(ctx context.Context, plan tableSegmentPlan, display string) (int64, error) {
	wanted, err := displayHashRaw(display)
	if err != nil {
		return -1, err
	}
	v, err := s.app.openBlockHashesLocked()
	if err != nil {
		return -1, err
	}
	defer v.close()
	if plan.To >= v.headerCount {
		return -1, fmt.Errorf("missing local header in the selected long run")
	}
	buf := make([]byte, 2048*80)
	for first := plan.From; first <= plan.To; {
		if err = ctx.Err(); err != nil {
			return -1, err
		}
		n := min(plan.To-first+1, int64(len(buf)/80))
		if _, err = v.headers.ReadAt(buf[:n*80], first*80); err != nil {
			return -1, err
		}
		for i := int64(0); i < n; i++ {
			if hash256(buf[i*80:(i+1)*80]) == wanted {
				return first + i, nil
			}
		}
		first += n
	}
	return -1, nil
}

// Bound map allocations separately from byte payloads. Never return a
// prefix of one block as though it were a complete worker input.
const (
	segmentScanMaxRows  = 48_000
	segmentScanMaxBytes = 24 << 20
)

func (scan segmentScanQuery) blocks(ctx context.Context, fields *bitcoinFieldSet, status tableSegmentStatus, chunk int, start int64) (any, int, error) {
	if start < fields.meta.From || start > fields.meta.To {
		return nil, 409, errTableSegmentDamage
	}
	for _, key := range scan.parts {
		if !fields.meta.Fields.scope(key) {
			return nil, 400, fmt.Errorf("%s was not saved in this long run", key)
		}
	}
	end := min(fields.meta.To, start+int64(max(scan.limit, 1))-1)
	rowsLeft, bytesLeft := segmentScanMaxRows, segmentScanMaxBytes
	blocks := make([]bitcoinRow, 0, end-start+1)
	for height := start; height <= end; height++ {
		if err := ctx.Err(); err != nil {
			return nil, 503, err
		}
		slot := int(height - fields.meta.From)
		// A conservative allowance per row covers keys, numeric values
		// and separators. Add variable-width strings as they are decoded.
		rowsLeft--
		bytesLeft -= 1024
		for _, key := range scan.parts {
			_, n := fields.window(slot, key)
			rowsLeft -= int(n)
			bytesLeft -= int(n) * 400
		}
		parts := make(map[string][]bitcoinRow, len(scan.parts))
		for _, key := range scan.parts {
			if rowsLeft < 0 || bytesLeft < 0 {
				break
			}
			if err := ctx.Err(); err != nil {
				return nil, 503, err
			}
			result := bitcoinFieldResult{Rows: []bitcoinRow{}}
			fields.page(bitcoinFieldQuery{scope: key, height: height, limit: segmentScanMaxRows}, &result)
			if result.Total != len(result.Rows) {
				bytesLeft = -1
				break
			}
			for _, row := range result.Rows {
				for _, v := range row {
					if text, ok := v.(string); ok {
						bytesLeft -= len(text)
					}
				}
			}
			parts[key] = result.Rows
		}
		if rowsLeft < 0 || bytesLeft < 0 {
			if len(blocks) == 0 {
				return nil, 413, fmt.Errorf("block %d exceeds the scan budget. Read its scopes in pages by height", height)
			}
			break
		}
		header := fields.headerRow(uint32(slot), false)
		if height == start && scan.hash != "" && header["block_hash"] != scan.hash {
			return nil, 409, errTableSegmentDamage
		}
		blocks = append(blocks, bitcoinRow{
			"id": status.ID, "revision": status.Revision, "state": "ready", "height": height,
			"selected": header["block_hash"], "header": header, "parts": parts,
			"chunk": chunk, "from": fields.meta.From, "to": fields.meta.To,
		})
	}
	if scan.limit == 0 {
		return blocks[0], 200, nil
	}
	return bitcoinRow{"id": status.ID, "revision": status.Revision, "state": "ready", "blocks": blocks}, 200, nil
}
