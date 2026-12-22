package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"sync"
)

// Table's saved Bitcoin columns are a read-only source for this viewer
// only. They are not a Gateway block store, a peer cache or fetch authority.
func (fields bitcoinFields) nativeCandidate() bool {
	return fields.has("block") || fields.has("value_sats") && fields.has("script_sig") && fields.has("script_pubkey")
}

// A small descriptor allows unrelated heights, header-only snapshots and
// insufficient projections to skip all vector reads. It is only a hint.
// No data is ever returned from this descriptor.
type nativeTableHint struct {
	path        string
	first, last int64
	fields      bitcoinFields
	stat        os.FileInfo
	seal        [sha256.Size]byte
}

func (a *app) nativeTableHintLocked() (nativeTableHint, error) {
	var result nativeTableHint
	path, err := a.bitcoinFieldPath()
	if err != nil {
		return result, err
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < sha256.Size || info.Size() > bitcoinFieldMaxBytes {
		return result, errBitcoinSnapshot
	}
	var m bitcoinFieldMeta
	buf := make([]byte, binary.Size(m)+20)
	if _, err = f.ReadAt(buf, 0); err != nil {
		return result, errBitcoinSnapshot
	}
	var fields bitcoinFields
	if bytes.HasPrefix(buf, []byte(bitcoinBackfillMagic)) {
		fields = bitcoinFields(binary.LittleEndian.Uint32(buf[8:12]))
		buf = buf[20:]
	}
	if _, err = binary.Decode(buf, binary.LittleEndian, &m); err != nil || !bitcoinFieldBounds(m.From, m.To) ||
		m != newBitcoinFieldMeta(m.From, m.To, m.Fields) {
		return result, errBitcoinSnapshot
	}
	if _, err = f.ReadAt(result.seal[:], info.Size()-sha256.Size); err != nil {
		return result, errBitcoinSnapshot
	}
	result.path, result.first, result.last, result.fields, result.stat = path, m.From, m.To, m.Fields|fields, info
	return result, nil
}

func (d nativeTableHint) readLocked(ctx context.Context, a *app) (*bitcoinFieldSet, error) {
	f, rev, n, err := openBitcoinFieldFile(d.path)
	if err != nil {
		return nil, err
	}
	if f == nil {
		return nil, errBitcoinSnapshot
	}
	defer f.Close()
	s, err := loadBitcoinFieldSnapshot(ctx, f, rev, n)
	if err != nil {
		return nil, err
	}
	if s.meta.From != d.first || s.meta.To != d.last || s.selected() != d.fields {
		return nil, errBitcoinSnapshot
	}
	if _, err = s.verifyLocked(ctx, a); err != nil {
		return nil, err
	}
	return s, nil
}

// The single saved range has at most 512 positions. Cache just their
// verified block sizes/counts for the polling grid. Do not enumerate long
// runs or hash every saved column for every visible block on each poll.
// Nested views always re-read the complete candidate file's digest.
type nativeTableCatalog struct {
	hint    nativeTableHint
	entries []bitcoinHeaderRecord
	hashes  []byte
}
type nativeTableCatalogCache struct {
	sync.Mutex
	catalog *nativeTableCatalog
}

func (d nativeTableHint) sameFile(current nativeTableHint) bool {
	return d.stat != nil && current.stat != nil && d.path == current.path && d.seal == current.seal &&
		d.first == current.first && d.last == current.last && d.fields == current.fields &&
		d.stat.Size() == current.stat.Size() && d.stat.ModTime().Equal(current.stat.ModTime()) &&
		os.SameFile(d.stat, current.stat)
}

// A second window can replace the primary range while a large page is
// sorting. Check its generation before exposing the page, including metadata.
func (d nativeTableHint) confirm(a *app) error {
	if d.stat == nil {
		return nil
	}
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	current, err := a.nativeTableHintLocked()
	if err != nil {
		return err
	}
	if !d.sameFile(current) {
		return fmt.Errorf("saved Bitcoin fields changed. Refresh Table to see the current range")
	}
	return nil
}

type nativeTablePage struct {
	ctx       context.Context
	app       *app
	hint      nativeTableHint
	catalog   *nativeTableCatalog
	tried     bool
	segments  []sheetSegment
	readBytes int64
	issue     error
}

func (a *app) sheetSavedBodies(ctx context.Context) *nativeTablePage {
	if a.dataDir == "" {
		return nil
	}
	gatewayIndexFolderMu.RLock()
	hint, err := a.nativeTableHintLocked()
	gatewayIndexFolderMu.RUnlock()
	p := &nativeTablePage{ctx: ctx, app: a}
	if err == nil && (hint.fields.has("block") || hint.fields.has("transactions")) {
		p.hint = hint
	}
	p.listSegments()
	if p.hint.stat == nil && len(p.segments) == 0 {
		return nil
	}
	return p
}
func (p *nativeTablePage) at(height int64, hash [32]byte) *SheetBody {
	if p.hint.stat == nil || height < p.hint.first || height > p.hint.last {
		return p.segmentBody(height, hash)
	}
	if !p.tried {
		p.tried = true
		p.catalog = p.app.sheetSavedCatalog(p.ctx, p.hint)
	}
	if p.catalog == nil {
		return p.segmentBody(height, hash)
	}
	h := &p.catalog.entries[height-p.hint.first]
	if h.Length == 0 || hash256(h.Header[:]) != hash {
		return p.segmentBody(height, hash)
	}
	return sheetBodySize(uint64(h.TxCount), int(h.Length))
}
func (p *nativeTablePage) confirm() error {
	if p == nil {
		return nil
	}
	if err := p.confirmSegments(); err != nil {
		return err
	}
	if !p.tried {
		return nil
	}
	return p.hint.confirm(p.app)
}

func (a *app) sheetSavedCatalog(ctx context.Context, hint nativeTableHint) *nativeTableCatalog {
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	cache := &a.tableBlockCache.saved
	cache.Lock()
	defer cache.Unlock()
	current, err := a.nativeTableHintLocked()
	if err != nil || !hint.sameFile(current) {
		return nil
	}
	if c := cache.catalog; c != nil && c.hint.sameFile(current) {
		if _, err = a.verifyTableHashesLocked(ctx, tableFieldRange{tableFieldSpec: tableBlockHashSpec(), From: current.first, To: current.last}, c.hashes); err != nil {
			return nil
		}
		return c
	}
	s, err := current.readLocked(ctx, a)
	if err != nil {
		return nil
	}
	catalog := &nativeTableCatalog{hint: current, entries: make([]bitcoinHeaderRecord, len(s.headers)), hashes: make([]byte, 0, len(s.headers)*32)}
	for height := current.first; height <= current.last; height++ {
		part, i := s.at(height)
		h := part.headers[i]
		catalog.entries[height-current.first] = h
		digest := hash256(h.Header[:])
		for j := len(digest) - 1; j >= 0; j-- {
			catalog.hashes = append(catalog.hashes, digest[j])
		}
	}
	cache.catalog = catalog
	return catalog
}

// A row projection reconstructs a native block only if no original byte
// needs to be guessed. In particular, a SegWit transaction needs the saved
// witness items even if its TXID and every base transaction byte are known.
func (s *bitcoinFieldSet) nativeBlock(ctx context.Context, target blockTarget, source string) (workbenchSourceBlock, error) {
	var body workbenchSourceBlock
	if target.Height < s.meta.From || target.Height > s.meta.To {
		return body, errTableMissing
	}
	p, i := s.at(target.Height)
	h := p.headers[i]
	available := p.available(i)
	if !available.nativeCandidate() {
		return body, errTableMissing
	}
	var raw []byte
	if available.has("block") {
		raw = p.blobs[h.BodyStart : h.BodyStart+h.Length]
		source += "-block"
	} else {
		raw = make([]byte, 0, h.Length)
		raw = append(raw, h.Header[:]...)
		raw = append(raw, encodeVarInt(uint64(h.TxCount))...)
		witness := h.Start[3]
		for j := h.Start[0]; j < h.Start[0]+h.TxCount; j++ {
			if err := ctx.Err(); err != nil {
				return body, err
			}
			tx := p.transactions[j]
			if tx.Length != tx.Stripped && !available.has("witnesses") {
				return body, errTableMissing
			}
			if len(raw) != int(tx.Offset) {
				return body, errBitcoinSnapshot
			}
			raw = p.appendBitcoinTransaction(raw, tx, &witness)
			if len(raw) != int(tx.Offset+tx.Length) {
				return body, errBitcoinSnapshot
			}
		}
		if len(raw) != int(h.Length) {
			return body, errBitcoinSnapshot
		}
		source += "-fields"
	}
	view, err := parseBlockAtTarget(target, raw, "Saved Table Bitcoin data", true)
	if err != nil {
		return body, err
	}
	if view.Hash != target.HashDisplay || !integrityVerified(view) || view.verifiedRawProof == nil {
		return body, errBitcoinSnapshot
	}
	view.Verification.P2PChecksum = false
	view.Verification.ConsensusValidated = target.ConsensusAuthority
	body.storage, body.view = source, view
	return body, nil
}

func (h *tableSegmentHead) findHeight(pin tableStorePin, height int64) (int, error) {
	left, right := 0, h.segments()
	for left < right {
		mid := left + (right-left)/2
		ref, err := h.ref(pin, mid)
		if err != nil {
			return 0, err
		}
		switch {
		case height < ref.From:
			right = mid
		case height > ref.To:
			left = mid + 1
		default:
			return mid, nil
		}
	}
	return 0, errTableSegmentDamage
}

// Only handleTableBlock calls this after an ordinary local miss. Neither
// tableOpenBlock, its shared MRU nor an explicit /fetch is modified.
func (a *app) openSavedBitcoinTableBlock(ctx context.Context, target blockTarget, selected *nativeTableHint) (workbenchSourceBlock, error) {
	return a.openTableBlockScoped(ctx, target, selected, false)
}

// A rolling window can expire. It cannot satisfy a permanent Raw request.
func (a *app) openTableBlockScoped(ctx context.Context, target blockTarget, selected *nativeTableHint, permanent bool) (workbenchSourceBlock, error) {
	var empty workbenchSourceBlock
	if a.dataDir == "" || len(target.ExpectedHeader) != 80 {
		return empty, errTableMissing
	}
	select {
	case bitcoinFieldReaders <- struct{}{}:
		defer func() { <-bitcoinFieldReaders }()
	case <-ctx.Done():
		return empty, ctx.Err()
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	hint, problem := a.nativeTableHintLocked()
	if problem == nil && hint.fields.nativeCandidate() && target.Height >= hint.first && target.Height <= hint.last {
		primary, err := hint.readLocked(ctx, a)
		if err == nil {
			body, e := primary.nativeBlock(ctx, target, "table")
			if e == nil {
				*selected = hint
				return body, nil
			}
			err = e
		}
		if !errors.Is(err, errTableMissing) {
			problem = err
		}
	}
	pin, err := a.pinTableStoreLocked()
	if err != nil {
		return empty, err
	}
	var columns []columnJoinSource
	for _, live := range []bool{false, true} {
		pin.live = live
		ids, err := pin.listHeads()
		if err != nil {
			return empty, err
		}
		for _, id := range ids {
			if err = ctx.Err(); err != nil {
				return empty, err
			}
			head, err := pin.readHead(id)
			if err != nil || permanent && head.Window != nil || target.Height < head.Plan.From || target.Height > head.Through {
				continue
			}
			fields := head.Plan.Fields
			if fields.columnar() && !fields.has("block") && !fields.has("expanded") && fields.wireFields().scope("transactions") {
				columns = append(columns, columnJoinSource{pin, head})
			}
			if !fields.nativeCandidate() {
				continue
			}
			body, err := a.savedSegmentNativeLocked(ctx, pin, &head, target)
			if err == nil {
				return body, nil
			}
			if !errors.Is(err, errTableMissing) {
				problem = err
			}
		}
	}
	if len(columns) > 0 {
		body, err := a.joinTableBlockLocked(ctx, columns, target)
		if err == nil {
			return body, nil
		}
		if !errors.Is(err, errTableMissing) {
			problem = err
		}
	}
	if problem != nil {
		return empty, fmt.Errorf("cannot verify saved Table Bitcoin data: %w", problem)
	}
	return empty, errTableMissing
}

func (a *app) savedSegmentNativeLocked(ctx context.Context, pin tableStorePin, h *tableSegmentHead, target blockTarget) (workbenchSourceBlock, error) {
	fields, err := a.segmentAtLocked(ctx, pin, h, target)
	if err != nil {
		return workbenchSourceBlock{}, err
	}
	return fields.nativeBlock(ctx, target, "table-segment")
}
func (a *app) segmentAtLocked(ctx context.Context, pin tableStorePin, h *tableSegmentHead, target blockTarget) (*bitcoinFieldSet, error) {
	var empty *bitcoinFieldSet
	for _, bound := range []struct {
		height int64
		hash   string
	}{{h.Plan.From, h.Plan.FromHash}, {h.Plan.To, h.Plan.ToHash}, {h.Through, h.Tip}} {
		at, err := a.blockHashTargetLocked(bound.height)
		if err != nil || !at.LocalHeader || at.HashDisplay != bound.hash {
			return empty, fmt.Errorf("the saved range no longer matches the selected chain at %d", bound.height)
		}
	}
	n, err := h.findHeight(pin, target.Height)
	if err != nil {
		return empty, err
	}
	fields, _, err := h.openChunk(ctx, pin, n)
	if err != nil {
		return empty, err
	}
	if _, err = fields.verifyLocked(ctx, a); err != nil {
		return empty, err
	}
	return fields, nil
}
