package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
)

// A page consists of complete original chunks only. An outpoint can have
// more than one creation or spend in history. No individual page authorises
// a conclusion about the full range, including a page with no matches.
const (
	findMaxChunks = 8
	findMaxRows   = 8192
	findMaxOutput = 16 << 20
)

type segmentFindQuery struct {
	bitcoinFieldQuery
	cursor, chunks int
}

type segmentFindPage struct {
	ID         string       `json:"id"`
	Revision   string       `json:"revision"`
	State      string       `json:"state"`
	From       int64        `json:"from"`
	To         int64        `json:"to"`
	PageFrom   int64        `json:"page_from"`
	Through    int64        `json:"through"`
	NextCursor int          `json:"next_cursor,omitempty"`
	Matches    int          `json:"txid_matches"`
	Fields     []string     `json:"fields"`
	Rows       []bitcoinRow `json:"rows"`
	Spends     []bitcoinRow `json:"spends"`
	Input      bitcoinRow   `json:"input,omitempty"`
	Message    string       `json:"message,omitempty"`
}

func parseSegmentFind(p url.Values) (*segmentFindQuery, error) {
	bad := fmt.Errorf("provide a revision and one TXID, outpoint or input position")
	result := segmentFindQuery{chunks: findMaxChunks}
	lookup := url.Values{}
	for name, values := range p {
		if len(values) != 1 || values[0] == "" {
			return nil, bad
		}
		switch name {
		case "scope":
			if values[0] != "find" {
				return nil, bad
			}
		case "revision", "txid", "vout", "tx_index", "input_index":
			lookup.Set(name, values[0])
		case "input_height":
			lookup.Set("height", values[0])
		case "cursor", "limit":
			value, err := strconv.ParseUint(values[0], 10, 31)
			if err != nil {
				return nil, bad
			}
			if name == "cursor" {
				result.cursor = int(value)
			} else if value < 1 || value > findMaxChunks {
				return nil, fmt.Errorf("request from 1 to %d chunks per search page", findMaxChunks)
			} else {
				result.chunks = int(value)
			}
		default:
			return nil, bad
		}
	}
	q, err := parseBitcoinFieldQuery(lookup.Encode())
	if err != nil || (!q.lookup && q.input < 0) {
		return nil, bad
	}
	result.bitcoinFieldQuery = q
	return &result, nil
}

var errSegmentFindSize = errors.New("too many matches in a single saved chunk")

func findRowBytes(row bitcoinRow) int {
	// Cover field names, numbers and delimiters separately from the variable
	// length hexadecimal data. Never truncate a script or return half a chunk.
	size := 512
	for _, v := range row {
		if value, ok := v.(string); ok {
			size += len(value)
		}
	}
	return size
}

func (p *segmentFindPage) addRow(row bitcoinRow, dest *[]bitcoinRow, budget *int) error {
	*budget -= findRowBytes(row)
	if *budget < 0 || len(p.Rows)+len(p.Spends) >= findMaxRows {
		return errSegmentFindSize
	}
	*dest = append(*dest, row)
	return nil
}

func (p *segmentFindPage) collect(ctx context.Context, s *bitcoinFieldSet, q segmentFindQuery, budget *int) error {
	// openChunk guarantees a single contiguous projection with no backfill
	// overlays. The secondary indexes break ties by original wire position.
	for _, tx := range s.matchingTransactions(q.txid) {
		if err := ctx.Err(); err != nil {
			return err
		}
		// Count transaction occurrences even if output bytes were not selected.
		p.Matches++
		var row bitcoinRow
		if q.vout < 0 {
			row = s.txRow(tx)
		} else {
			entry := s.transactions[tx]
			if !s.meta.Fields.has("outputs") || uint32(q.vout) >= entry.OutputCount {
				continue
			}
			row = s.outputRow(entry.OutputStart + uint32(q.vout))
		}
		if err := p.addRow(row, &p.Rows, budget); err != nil {
			return err
		}
	}
	if q.vout >= 0 && s.meta.Fields.has("inputs") {
		for _, i := range s.matchingInputs(q.txid, uint32(q.vout)) {
			if err := ctx.Err(); err != nil {
				return err
			}
			if s.transactions[s.inputs[i].Tx].Index == 0 {
				continue
			}
			if err := p.addRow(s.inputRow(i), &p.Spends, budget); err != nil {
				return err
			}
		}
	}
	return nil
}

// Called under the segment slot, selected chain and folder locks, immediately
// after confirmSegmentLocked has pinned this complete source revision.
func (s *tableSegments) findLocked(ctx context.Context, pin tableStorePin, h *tableSegmentHead, status tableSegmentStatus, q segmentFindQuery) (any, int, error) {
	fields := h.Plan.Fields
	if q.cursor >= h.segments() {
		return nil, 400, fmt.Errorf("search cursor is outside this saved range")
	}
	if !fields.has("transactions") {
		return nil, 400, fmt.Errorf("save transactions to search by TXID")
	}
	if q.vout >= 0 && !fields.has("inputs") && !fields.has("outputs") {
		return nil, 400, fmt.Errorf("save outputs or inputs to find an outpoint")
	}
	p := segmentFindPage{ID: status.ID, Revision: status.Revision, State: "ready", From: status.From, To: status.To,
		Fields: fields.names(), Rows: []bitcoinRow{}, Spends: []bitcoinRow{}, PageFrom: status.From}
	failed := func() (any, int, error) {
		if err := ctx.Err(); err != nil {
			return nil, 503, err
		}
		delete(s.checks, status.ID)
		return nil, 409, fmt.Errorf("saved search data changed. Recheck the chunks before continuing")
	}
	open := func(i int) (*bitcoinFieldSet, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		set, _, err := h.openChunk(ctx, pin, i)
		if err == nil {
			_, err = set.verifyLocked(ctx, s.app)
		}
		return set, err
	}
	if q.cursor > 0 {
		last, err := h.ref(pin, q.cursor-1)
		if err != nil {
			return failed()
		}
		// A directory event may arrive late, or be absent for a mapped
		// write. For a large archive independently check the chunk at the
		// previous page boundary, without rereading the growing prefix.
		if s.requiresSegmentWatch(h) {
			if _, err := open(q.cursor - 1); err != nil {
				return failed()
			}
		}
		p.PageFrom = last.To + 1
	}
	p.Through = p.PageFrom - 1
	left, budget := int64(bitcoinFieldMaxBytes), findMaxOutput
	// Resolve the reference from its actual input even if its funding chunk
	// is outside this page. No previous-input reference exists for coinbase.
	if !q.lookup {
		if !fields.has("inputs") || q.height < p.From || q.height > p.To {
			return nil, 400, fmt.Errorf("select an input inside the saved range")
		}
		chunk, err := h.findHeight(pin, q.height)
		if err != nil {
			return failed()
		}
		set, err := open(chunk)
		if err != nil {
			return failed()
		}
		header := set.headers[q.height-set.meta.From]
		if q.tx >= int64(header.TxCount) {
			return nil, 400, fmt.Errorf("transaction outside the saved block")
		}
		tx := set.transactions[header.Start[0]+uint32(q.tx)]
		if q.input >= int64(tx.InputCount) {
			return nil, 400, fmt.Errorf("input outside the saved transaction")
		}
		offset := tx.InputStart + uint32(q.input)
		in := set.inputs[offset]
		if q.cursor == 0 {
			p.Input = set.inputRow(offset)
			budget -= findRowBytes(p.Input)
			if budget < 0 {
				return nil, 413, errSegmentFindSize
			}
		}
		if tx.Index == 0 {
			p.Through = p.To
			p.Message = "A coinbase input does not reference an earlier output."
			return p, 200, nil
		}
		q.txid, q.vout = in.Prev, int64(in.Vout)
	}
	i := q.cursor
	for ; i < h.segments() && i-q.cursor < q.chunks; i++ {
		if err := ctx.Err(); err != nil {
			return nil, 503, err
		}
		ref, err := h.ref(pin, i)
		if err != nil || ref.From != p.Through+1 {
			return failed()
		}
		if ref.Bytes > left {
			break
		}
		set, err := open(i)
		if err != nil {
			return failed()
		}
		n, m, matches := len(p.Rows), len(p.Spends), p.Matches
		if err = p.collect(ctx, set, q, &budget); err != nil {
			if !errors.Is(err, errSegmentFindSize) {
				return nil, 503, err
			}
			if i == q.cursor {
				return nil, 413, err
			}
			p.Rows, p.Spends, p.Matches = p.Rows[:n], p.Spends[:m], matches
			break
		}
		left -= ref.Bytes
		p.Through = ref.To
	}
	if err := ctx.Err(); err != nil {
		return nil, 503, err
	}
	if i == q.cursor || i == h.segments() && p.Through != p.To {
		return failed()
	}
	if i < h.segments() {
		p.NextCursor = i
	}
	return p, 200, nil
}
