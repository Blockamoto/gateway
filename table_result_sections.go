package main

// A saved calculation describes an interval but has a single terminal
// block. Bind it to that height. A revision change publishes a new
// immutable section, never an in-place change to a shared file.
import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	txAttachment      byte = 7
	txCalculation     byte = 1
	txLiveCalculation byte = 2
	txKeyManifest     byte = 3
	txKeyPage         byte = 4
	txKeyShard        byte = 5
)

type txResult struct {
	Key     string
	Height  int64
	Section string
	Hash    string
	Size    int64
}

func (r txResult) kind() byte {
	if len(r.Key) == 66 && r.Key[1] == '/' && recipeStoreHashValid(r.Key[2:]) {
		switch r.Key[0] {
		case 'f':
			return txCalculation
		case 'l':
			return txLiveCalculation
		}
	}
	if len(r.Key) == 131 && r.Key[1] == '/' && r.Key[66] == '/' && recipeStoreHashValid(r.Key[2:66]) && recipeStoreHashValid(r.Key[67:]) {
		switch r.Key[0] {
		case 'i':
			return txKeyManifest
		case 'd':
			return txKeyPage
		case 's':
			return txKeyShard
		}
	}
	return 0
}

func (b *transactionsBook) validResults() bool {
	prior := ""
	seen := make(map[string]bool, len(b.Results))
	for _, r := range b.Results {
		if r.Key <= prior || r.kind() == 0 || !recipeStoreHashValid(r.Section) || seen[r.Section] || !recipeStoreHashValid(r.Hash) || r.Height < 0 || r.Height > 1<<31-1 || r.Size < 1 || r.Size > txResultLimit(r.kind()) {
			return false
		}
		seen[r.Section] = true
		prior = r.Key
	}
	return true
}

func txResultLimit(kind byte) int64 {
	switch kind {
	case txCalculation, txLiveCalculation:
		return tableRunRequestBytes + 1024
	case txKeyManifest:
		return secondaryMaxManifest
	case txKeyPage:
		return secondaryCatalogueLimit
	case txKeyShard:
		// Maximum eight directory bytes per one-byte key plus page digests.
		return 9*secondaryMaxKeysBytes + int64(secondaryDirectorySize(9*secondaryMaxKeysBytes))
	}
	return 0
}

func (b *transactionsBook) resultAt(key string) (int, bool) {
	return slices.BinarySearchFunc(b.Results, key, func(r txResult, key string) int { return strings.Compare(r.Key, key) })
}
func (p tableStorePin) openResult(r txResult) (*txSection, error) {
	sc, err := p.section(r.Section, r.Height, txAttachment)
	if err != nil {
		return nil, err
	}
	if sc.slot.fields != r.kind() || sc.slot.from != r.Height || sc.slot.to != r.Height || sc.Size() != r.Size {
		sc.Close()
		return nil, errTableSegmentDamage
	}
	return sc, nil
}

// The caller owns the folder publication lock. Clear the pinned snapshot
// before appending so an unrelated change can never be overwritten.
type resultEdit struct {
	writer  *txRangeWrite
	dirty   map[int64]bool
	added   map[string]bool
	dropped map[string]bool
	height  int64
	force   bool
}

// All shards, page references and the lookup root become visible with a
// single catalogue replacement. An interrupted batch never needs to delete
// random paths. A subsequent writer recovers any uncommitted suffix.
func (p tableStorePin) editResults(ctx context.Context, at int64, force bool, apply func(tableStorePin) error) error {
	if p.resultEdit != nil {
		return apply(p)
	}
	p.book = nil
	w, e := p.beginRangeWrite()
	if e != nil {
		return e
	}
	defer w.close()
	batch := &resultEdit{writer: w, dirty: make(map[int64]bool), added: make(map[string]bool), height: at, force: force}
	p.resultEdit = batch
	p.book = &w.book
	if e = apply(p); e != nil {
		return e
	}
	if e = w.flush(ctx); e != nil {
		return e
	}
	for _, r := range w.book.Results {
		if !batch.added[r.Section] {
			continue
		}
		part, e := p.openResult(r)
		if e != nil {
			return e
		}
		if e = verifyResult(ctx, part, r); e != nil {
			return e
		}
	}
	if len(batch.dirty) == 0 {
		return w.commit(ctx)
	}
	return w.reclaimResults(ctx, batch)
}

func (p tableStorePin) storeResult(ctx context.Context, key string, at int64, body []byte) error {
	return p.editResults(ctx, at, false, func(pin tableStorePin) error {
		return pin.stageResult(ctx, key, at, int64(len(body)), func(dst io.Writer) error { _, e := dst.Write(body); return e })
	})
}

func (p tableStorePin) stageResult(ctx context.Context, key string, at, size int64, write func(io.Writer) error) error {
	b := p.resultEdit
	if b == nil || p.book != &b.writer.book {
		return errStateChanged
	}
	r := txResult{Key: key, Height: at, Size: size, Section: indexDigest([]string{key, rand.Text()})}
	if r.Size < 1 || r.Size > txResultLimit(r.kind()) {
		return errTableSegmentDamage
	}
	s := txSlot{kind: txAttachment, fields: r.kind(), name: r.Section, from: at, to: at}
	hash := sha256.New()
	if e := b.writer.append(ctx, s, size, func() int64 { return size }, func(w io.Writer) error { return write(io.MultiWriter(w, hash)) }); e != nil {
		return e
	}
	r.Hash = hex.EncodeToString(hash.Sum(nil))
	b.added[r.Section] = true
	i, found := p.book.resultAt(key)
	if found {
		first, _ := p.book.rangeAt(p.book.Results[i].Height)
		b.dirty[first] = true
		p.book.Results[i] = r
	} else {
		p.book.Results = slices.Insert(p.book.Results, i, r)
	}
	return nil
}

func (p tableStorePin) removeResults(ctx context.Context, force bool, remove func(string) bool) error {
	return p.editResults(ctx, 0, force, func(pin tableStorePin) error {
		pin.book.Results = slices.DeleteFunc(pin.book.Results, func(r txResult) bool {
			if !remove(r.Key) {
				return false
			}
			first, _ := pin.book.rangeAt(r.Height)
			pin.resultEdit.dirty[first] = true
			return true
		})
		return nil
	})
}

func (p tableStorePin) findResult(ctx context.Context, key string) (*txSection, txResult, error) {
	var r txResult
	if e := p.pinTransactions(); e != nil {
		return nil, r, e
	}
	i, ok := p.book.resultAt(key)
	if !ok {
		return nil, r, os.ErrNotExist
	}
	r = p.book.Results[i]
	if p.resultEdit != nil && p.resultEdit.added[r.Section] {
		if e := p.resultEdit.writer.flush(ctx); e != nil {
			return nil, r, e
		}
	}
	sc, e := p.openResult(r)
	return sc, r, e
}

func (p tableStorePin) resultBytes(key string, limit int64) ([]byte, error) {
	s, r, e := p.findResult(context.Background(), key)
	if e != nil {
		return nil, e
	}
	defer s.Close()
	if s.Size() > limit {
		return nil, errTableSegmentDamage
	}
	data := make([]byte, s.Size())
	if _, e = io.ReadFull(s, data); e != nil {
		return nil, e
	}
	if r.Hash != recipeStoreHash(data) {
		return nil, errTableSegmentDamage
	}
	return data, nil
}

func verifyResult(ctx context.Context, part *txSection, r txResult) error {
	defer part.Close()
	sum := sha256.New()
	if e := copyTxSection(ctx, sum, part, r.Size); e != nil {
		return e
	}
	if hex.EncodeToString(sum.Sum(nil)) != r.Hash {
		return errTableSegmentDamage
	}
	return nil
}
func (b *transactionsBook) resultSections() map[string]bool {
	keep := make(map[string]bool, len(b.Results))
	for _, r := range b.Results {
		keep[r.Section] = true
	}
	return keep
}
func (w *txRangeWrite) reclaimResults(ctx context.Context, batch *resultEdit) error {
	live := w.book.resultSections()
	return w.rewrite(ctx, batch.dirty, func(s txSlot) bool {
		if s.kind == txAttachment {
			return live[s.name]
		}
		return (s.kind != txColumns && s.kind != txTablePage) || !batch.dropped[s.name]
	}, batch.force)
}

func (p tableStorePin) runPrefix() string {
	if p.live {
		return "l/"
	}
	return "f/"
}
func (p tableStorePin) openRun(dir, id string, values bool) (tableRunSummary, error) {
	if !recipeStoreHashValid(id) {
		return tableRunSummary{}, errTableSegmentDamage
	}
	if p.legacyTransactions {
		return readTableRun(dir, id, values)
	}
	if e := p.pinTransactions(); e != nil {
		return tableRunSummary{}, e
	}
	i, ok := p.book.resultAt(p.runPrefix() + id)
	if !ok {
		// Sliding-window receipts participate in the window's retire/retry protocol.
		if p.live {
			return readTableRun(dir, id, values)
		}
		return tableRunSummary{}, os.ErrNotExist
	}
	r := p.book.Results[i]
	part, e := p.openResult(r)
	if e != nil {
		return tableRunSummary{}, e
	}
	defer part.Close()
	row, e := decodeTableRun(part, r.Size, id, values)
	if e != nil {
		return tableRunSummary{}, e
	}
	if row.State != "damaged" && (row.Revision != r.Hash || row.To != r.Height) {
		return tableRunSummary{}, errTableSegmentDamage
	}
	return row, nil
}

func (p tableStorePin) runIDs(dir string) ([]string, error) {
	if p.legacyTransactions {
		return listTableRunIDs(dir)
	}
	ids, _, e := p.resultIDs(nil, 0, tableRunMaxFiles)
	return ids, e
}
func (p tableStorePin) resultIDs(ids []string, total int64, limit int) ([]string, int64, error) {
	if p.legacyTransactions {
		return ids, total, nil
	}
	b, e := p.transactionBook()
	if e != nil {
		return nil, 0, e
	}
	prefix := p.runPrefix()
	for _, r := range b.Results {
		id, ok := strings.CutPrefix(r.Key, prefix)
		if !ok {
			continue
		}
		if len(ids) >= limit || p.live && r.Size > tableLiveMaxReceipts-total {
			return nil, 0, fmt.Errorf("calculation catalogue exceeds limits")
		}
		ids = append(ids, id)
		total += r.Size
	}
	slices.Sort(ids)
	for i := 1; i < len(ids); i++ {
		if ids[i] == ids[i-1] {
			return nil, 0, errTableSegmentDamage
		}
	}
	return ids, total, nil
}

func (p tableStorePin) saveRun(ctx context.Context, dir string, row tableRunSummary, data []byte, rolling bool) error {
	if p.legacyTransactions || rolling {
		return p.save(ctx, filepath.Join(dir, row.ID+".bin"), data)
	}
	if row.Revision != recipeStoreHash(data) {
		return errTableSegmentDamage
	}
	return p.storeResult(ctx, p.runPrefix()+row.ID, row.To, data)
}
