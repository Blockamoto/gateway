package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"./internal/updateapply"
)

const (
	tableSegmentsRoute       = "/api/v1/table/segments"
	tableSegmentDirectory    = "segments"
	tableLiveDirectory       = "live"
	tableSegmentPageSize     = 256
	tableSegmentMaxPages     = 4096
	tableSegmentMaxHeads     = 64
	tableSegmentMaxHeadBytes = 1 << 20
)

// Immutable data pages are addressed by the hash of their bytes. Complete
// groups of references are immutable too, so continuing a long index only
// republishes the small head and tail. Publishing the head is the commit.
type tableSegmentPlan struct {
	Schema           int
	Genesis          string
	Verifier         uint32
	From, To         int64
	FromHash, ToHash string
	Fields           bitcoinFields
}
type tableSegmentRef struct {
	From, To int64
	Hash     string
	Bytes    int64
	Shape    string `json:",omitempty"`
}
type tableSegmentHead struct {
	Plan           tableSegmentPlan
	Through, Bytes int64
	Tip            string
	Pages          []string
	Tail           []tableSegmentRef
	Checksum       string
	Live           string           `json:",omitempty"`
	Window         *tableLiveWindow `json:",omitempty"`
}

func (plan tableSegmentPlan) id() string {
	raw, _ := json.Marshal(plan)
	return recipeStoreHash(raw)
}
func (h *tableSegmentHead) segments() int {
	n := len(h.Pages)*tableSegmentPageSize + len(h.Tail)
	if h.Window != nil {
		n -= h.Window.Skip
	}
	return n
}
func (h *tableSegmentHead) digest() string {
	clone := *h
	clone.Checksum = ""
	raw, _ := json.Marshal(clone)
	return recipeStoreHash(raw)
}
func tableSegmentRange(from, to int64) bool {
	return from >= 0 && to >= from && to <= math.MaxInt32 && to-from < tableSegmentPageSize*tableSegmentMaxPages
}
func (h *tableSegmentHead) valid(id string) bool {
	p := h.Plan
	fields, err := parseBitcoinFields(p.Fields.names())
	if err != nil || fields != p.Fields || p.Schema != bitcoinFieldSchema || p.Genesis != genesisHashDisplay ||
		p.Verifier != blockVerifierVersion || h.id() != id || !tableSegmentRange(p.From, p.To) ||
		h.Live != "" && (!recipeStoreHashValid(h.Live) || h.Through != p.To) ||
		!recipeStoreHashValid(p.FromHash) || !recipeStoreHashValid(p.ToHash) ||
		h.Checksum != h.digest() || len(h.Pages) > tableSegmentMaxPages || h.Window == nil && len(h.Tail) >= tableSegmentPageSize ||
		h.Through < p.From-1 || h.Through > p.To || h.Bytes < 0 || int64(h.segments()) > h.Through-p.From+1 {
		return false
	}
	if h.Window != nil {
		return h.validWindow()
	}
	for _, v := range h.Pages {
		if !recipeStoreHashValid(v) {
			return false
		}
	}
	if h.segments() == 0 {
		return h.Tip == "" && h.Through == p.From-1 && h.Bytes == 0
	}
	if !recipeStoreHashValid(h.Tip) || h.Bytes == 0 || h.Through == p.To && h.Tip != p.ToHash {
		return false
	}
	if n := len(h.Tail); n > 0 {
		return h.Tail[n-1].To == h.Through && h.validRefs(h.Tail) && (len(h.Pages) > 0 || h.Tail[0].From == p.From)
	}
	return true
}
func (h *tableSegmentHead) validRefs(refs []tableSegmentRef) bool {
	for i, r := range refs {
		if r.From < h.Plan.From || r.To > h.Through || !bitcoinFieldBounds(r.From, r.To) ||
			r.Bytes <= 0 || r.Bytes > bitcoinFieldMaxBytes || !recipeStoreHashValid(r.Hash) || !r.validShape(h) ||
			(i > 0 && refs[i-1].To+1 != r.From) {
			return false
		}
	}
	return true
}
func (p tableStorePin) segmentsDir() string {
	if !p.legacyTransactions {
		if p.live {
			return p.transactionsRoot()
		}
		return filepath.Join(p.transactionsRoot(), "fixed")
	}
	if p.live {
		return filepath.Join(p.path, p.namespace, tableFieldDirectory, tableLiveDirectory)
	}
	return filepath.Join(p.path, p.namespace, tableFieldDirectory, tableSegmentDirectory)
}
func (p tableStorePin) segmentHeadPath(id string) string {
	return filepath.Join(p.segmentsDir(), id+".head")
}
func (p tableStorePin) segmentBlobPath(digest string) string {
	if p.live {
		return filepath.Join(p.segmentsDir(), "data", digest[:1], digest+".bin")
	}
	return filepath.Join(p.segmentsDir(), "data", digest[:2], digest+".bin")
}

var errTableSegmentDamage = errors.New("saved Table segment is damaged or incomplete")

func (p tableStorePin) readHead(id string) (tableSegmentHead, error) {
	var h tableSegmentHead
	if !recipeStoreHashValid(id) {
		return h, fmt.Errorf("invalid run identifier")
	}
	if !p.legacyTransactions {
		b, e := p.transactionBook()
		if e != nil {
			return h, e
		}
		for i := range b.Columns {
			if (b.Columns[i].Live != "") == p.live && b.Columns[i].id() == id {
				return b.Columns[i], nil
			}
		}
	}
	data, err := recipeStoreReadBounded(p.segmentHeadPath(id), tableSegmentMaxHeadBytes)
	if err != nil {
		return h, err
	}
	if json.Unmarshal(data, &h) != nil || !p.legacyTransactions && h.rangeColumns() || p.live != (h.Live != "") || !h.valid(id) {
		return h, errTableSegmentDamage
	}
	canonical, _ := json.Marshal(h)
	if !bytes.Equal(canonical, data) {
		return h, errTableSegmentDamage
	}
	return h, nil
}
func (p tableStorePin) listHeads() ([]string, error) {
	dir := p.segmentsDir()
	if err := updateapply.CheckPath(dir); err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return p.transactionHeadIDs([]string{})
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), ".head")
		if !ok || !recipeStoreHashValid(id) {
			continue
		}
		if len(ids) >= tableSegmentMaxHeads {
			return nil, fmt.Errorf("too many saved segmented ranges")
		}
		ids = append(ids, id)
	}
	return p.transactionHeadIDs(ids)
}
func (p tableStorePin) writeHead(ctx context.Context, h *tableSegmentHead) error {
	h.Checksum = h.digest()
	id := h.id()
	if p.live != (h.Live != "") || !h.valid(id) {
		return errTableSegmentDamage
	}
	data, err := json.Marshal(h)
	if err != nil {
		return err
	}
	if len(data) > tableSegmentMaxHeadBytes {
		return fmt.Errorf("segment directory is too large")
	}
	if !p.legacyTransactions && h.rangeColumns() {
		if p.txWrite != nil {
			p.txWrite.book.put(*h)
			return p.txWrite.commit(ctx)
		}
		return p.updateTransactions(ctx, func(b *transactionsBook) error { b.put(*h); return nil })
	}
	return p.save(ctx, p.segmentHeadPath(id), data)
}

func (p tableStorePin) writeSegmentObject(ctx context.Context, data []byte) (string, error) {
	key := recipeStoreHash(data)
	path := p.segmentBlobPath(key)
	if err := updateapply.CheckPath(path); err != nil {
		return "", err
	}
	f, actual, n, err := openBitcoinFieldFile(path)
	if err != nil {
		return "", err
	}
	if f != nil {
		f.Close()
		if n != len(data) || actual != key {
			return "", errTableSegmentDamage
		}
		return key, nil
	}
	return key, p.save(ctx, path, data)
}
func (h *tableSegmentHead) append(ctx context.Context, p tableStorePin, fields *bitcoinFieldSet, data []byte) error {
	if h.Window != nil || fields.meta.From != h.Through+1 || fields.meta.Fields != h.Plan.Fields || fields.meta.To > h.Plan.To {
		return errTableSegmentDamage
	}
	if !p.legacyTransactions && h.rangeColumns() && p.txWrite == nil {
		w, e := p.beginRangeWrite()
		if e != nil {
			return e
		}
		defer w.close()
		p.txWrite = w
	}
	ref, err := p.writeColumnChunk(ctx, fields, data, true)
	if err != nil {
		return err
	}
	last := hash256(fields.headers[len(fields.headers)-1].Header[:])
	h.Through, h.Tip = fields.meta.To, reverseHex(last[:])
	h.Bytes += int64(len(data))
	h.Tail = append(h.Tail, ref)
	if p.live {
		h.Live = tableLiveNext(h.Live, h.Tail[len(h.Tail)-1])
		h.Plan.To, h.Plan.ToHash = h.Through, h.Tip
	}
	if len(h.Tail) == tableSegmentPageSize {
		raw, _ := json.Marshal(h.Tail)
		hash, err := p.putTxPage(ctx, ref.To, raw)
		if err != nil {
			return err
		}
		h.Pages = append(h.Pages, hash)
		h.Tail = nil
	}
	return p.writeHead(ctx, h)
}

// Cache one validated directory page during one request with a pinned
// head. A new request always reopens the page and verifies its hash.
type tableChunkReader struct {
	page int
	refs []tableSegmentRef
}

func (h *tableSegmentHead) ref(p tableStorePin, chunk int) (tableSegmentRef, error) {
	var reader tableChunkReader
	return reader.ref(h, p, chunk)
}

func (r *tableChunkReader) ref(h *tableSegmentHead, p tableStorePin, chunk int) (tableSegmentRef, error) {
	var zero tableSegmentRef
	if chunk < 0 || chunk >= h.segments() {
		return zero, fmt.Errorf("chunk is outside the saved range")
	}
	if h.Window != nil {
		if len(h.Pages) == 0 {
			return h.Tail[chunk], nil
		}
		chunk += h.Window.Skip
	}
	current := chunk / tableSegmentPageSize
	if r.refs == nil || r.page != current {
		refs, err := h.refs(p, current)
		if err != nil {
			return zero, err
		}
		r.page, r.refs = current, refs
	}
	slot := chunk % tableSegmentPageSize
	if current == 0 && h.Window != nil {
		slot -= h.Window.Skip
	}
	if slot < 0 || slot >= len(r.refs) {
		return zero, errTableSegmentDamage
	}
	return r.refs[slot], nil
}
func (h *tableSegmentHead) refs(p tableStorePin, page int) ([]tableSegmentRef, error) {
	if page == len(h.Pages) {
		return h.Tail, nil
	}
	digest := h.Pages[page]
	raw, err := p.savedPage(h, digest)
	var refs []tableSegmentRef
	if err != nil || recipeStoreHash(raw) != digest || json.Unmarshal(raw, &refs) != nil ||
		len(refs) != tableSegmentPageSize {
		return nil, errTableSegmentDamage
	}
	if h.Window != nil {
		canonical, _ := json.Marshal(refs)
		if !bytes.Equal(canonical, raw) {
			return nil, errTableSegmentDamage
		}
		first := h.Plan.From - int64(h.Window.Skip) + int64(page)*tableSegmentPageSize
		for j, r := range refs {
			if r.From != first+int64(j) || r.To != r.From || r.From < 0 || r.Bytes < 1 || r.Bytes > bitcoinFieldMaxBytes || !recipeStoreHashValid(r.Hash) {
				return nil, errTableSegmentDamage
			}
		}
		if page == 0 {
			refs = refs[h.Window.Skip:]
		}
	}
	if !h.validRefs(refs) {
		return nil, errTableSegmentDamage
	}
	return refs, nil
}
func (h *tableSegmentHead) openChunk(ctx context.Context, p tableStorePin, chunk int) (*bitcoinFieldSet, tableSegmentRef, error) {
	r, err := h.ref(p, chunk)
	if err != nil {
		return nil, r, err
	}
	return h.openChunkRef(ctx, p, r)
}

// The reference must come from this head's validated tail or one of its
// hash-checked pages. Batched rechecks read a page once, then check each
// referenced blob separately.
func (h *tableSegmentHead) openChunkRef(ctx context.Context, p tableStorePin, r tableSegmentRef) (*bitcoinFieldSet, tableSegmentRef, error) {
	if !p.legacyTransactions && h.rangeColumns() {
		if err := p.pinTransactions(); err != nil {
			return nil, r, err
		}
		if p.book.Format == transactionsFormat {
			if !r.validShape(h) || r.Bytes < 1 || r.Bytes > bitcoinFieldMaxBytes {
				return nil, r, errTableSegmentDamage
			}
			if !h.Plan.Fields.columnar() {
				s, e := p.rangeSnapshot(ctx, r, h.Plan.Fields)
				return s, r, e
			}
			s, e := p.rangeColumn(ctx, r, h.Plan.Fields)
			return s, r, e
		}
	}
	path := p.segmentBlobPath(r.Hash)
	if err := updateapply.CheckPath(path); err != nil {
		return nil, r, err
	}
	f, revision, n, err := openBitcoinFieldFile(path)
	if err != nil {
		return nil, r, err
	}
	if f == nil {
		return nil, r, errTableSegmentDamage
	}
	defer f.Close()
	if revision != r.Hash || !r.validShape(h) || r.Shape == "" && int64(n) != r.Bytes {
		return nil, r, errTableSegmentDamage
	}
	var s *bitcoinFieldSet
	if h.Plan.Fields.columnar() {
		s, err = p.openColumnsLocked(ctx, f, r, h.Plan.Fields, n)
	} else if n == headerViewSize {
		s, err = p.openHeaderViewLocked(ctx, f, r, h.Plan.Fields)
	} else {
		s, err = loadBitcoinFieldSnapshot(ctx, f, revision, n)
	}
	if err != nil {
		return nil, r, err
	}
	if s.meta != newBitcoinFieldMeta(r.From, r.To, h.Plan.Fields) || s.additional != 0 {
		return nil, r, errTableSegmentDamage
	}
	for i := range s.headers {
		if s.available(i) != h.Plan.Fields {
			return nil, r, errTableSegmentDamage
		}
	}
	return s, r, nil
}

// Preserve the exact vectors through the last complete height if a later
// body is missing or too big. No retry loop and no partial block is committed.
func (a *app) collectSegment(ctx context.Context, h tableSegmentHead, limit, maxBlocks int, peers *tablePeerBudget) (*bitcoinFieldSet, string, error) {
	from := h.Through + 1
	to := min(h.Plan.To, from+int64(maxBlocks)-1)
	// No new native chunk straddles two physical height ranges. A shared
	// projection uses exactly the same bounded prefix for all participants.
	if h.transactionColumns() {
		work, _ := ctx.Value(fieldWorkKey{}).(fieldWorkBoundary)
		pin := work.pin
		if pin.roles == nil {
			gatewayIndexFolderMu.RLock()
			p, e := a.pinTableStoreLocked()
			if e == nil {
				e = p.resolveTimeline()
			}
			gatewayIndexFolderMu.RUnlock()
			if e != nil {
				return nil, "", e
			}
			pin = p
		}
		columns := pin.program(timelineColumns)
		if columns == nil {
			return nil, "", errMissingRole
		}
		ctx = context.WithValue(ctx, columnProgramKey{}, columns)
	}
	if h.rangeColumns() || hasRangeProjection(ctx) {
		cut, e := a.transactionRangeEnd(from)
		if e != nil {
			return nil, "", e
		}
		to = min(to, cut)
	}
	headers, err := a.tableHeaderBatch(ctx, from, to)
	if err != nil {
		return nil, "", err
	}
	window, err := a.leadTableRound(ctx, peers, from, to, headers)
	if err != nil {
		return nil, "", err
	}
	if window != nil {
		defer window.Close()
	}
	s := &bitcoinFieldSet{meta: newBitcoinFieldMeta(from, to, h.Plan.Fields)}
	blocked := ""
	work, background := ctx.Value(fieldWorkKey{}).(fieldWorkBoundary)
	group := work.group
	if group != nil {
		if group.from != from || to > group.end || group.used {
			return nil, "", errStateChanged
		}
		group.used = true
		group.peers = peers
	}
	for height := from; height <= to; height++ {
		prior := *s
		err := a.appendBitcoinHeight(ctx, s, height, headers, nil, peers, group)
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		if errors.Is(err, errTableMissing) {
			blocked = fmt.Sprintf("Missing local block %d. Supply it and continue.", height)
			if peers != nil && peers.issue != "" {
				blocked = fmt.Sprintf("Missing local block %d. %s", height, peers.issue)
			}
		} else if errors.Is(err, errBitcoinFieldSize) || err == nil && s.size() > limit {
			// The last staged body did not fit this column. The original
			// column may publish its prefix. Sibling tracks retry from
			// their own durable cursors without exposing a partial record.
			if group != nil {
				group.spilled = true
			}
			if height == from {
				return nil, "", errBitcoinFieldSize
			}
		} else if err != nil {
			return nil, "", err
		} else if peers.full() || background && time.Now().After(work.deadline) || group.full() {
			s.meta.To = height
			break
		} else {
			continue
		}
		if height == from {
			return nil, blocked, nil
		}
		*s = prior
		s.meta.To = height - 1
		break
	}
	s.finishBitcoinFields()
	return s, blocked, nil
}
