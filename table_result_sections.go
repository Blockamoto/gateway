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
func (p tableStorePin) storeResult(ctx context.Context, key string, at int64, body []byte) error {
	p.book = nil
	w, e := p.beginRangeWrite()
	if e != nil {
		return e
	}
	defer w.close()
	r := txResult{Key: key, Height: at, Hash: recipeStoreHash(body), Size: int64(len(body))}
	r.Section = indexDigest([]string{r.Key, r.Hash, rand.Text()})
	if r.Size == 0 || r.Size > txResultLimit(r.kind()) {
		return errTableSegmentDamage
	}
	s := txSlot{kind: txAttachment, fields: r.kind(), name: r.Section, from: at, to: at}
	if e = w.append(ctx, s, r.Size, func() int64 { return r.Size }, func(dst io.Writer) error { _, e := dst.Write(body); return e }); e != nil {
		return e
	}
	if e = w.flush(ctx); e != nil {
		return e
	}
	p.book = &w.book
	part, e := p.openResult(r)
	if e != nil {
		return e
	}
	if e = verifyResult(ctx, part, r); e != nil {
		return e
	}
	i, found := w.book.resultAt(key)
	if found {
		prev := w.book.Results[i]
		w.book.Results[i] = r
		dirty, _ := w.book.rangeAt(prev.Height)
		return w.reclaimResults(ctx, map[int64]bool{dirty: true}, false)
	}
	w.book.Results = slices.Insert(w.book.Results, i, r)
	return w.commit(ctx)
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
func (w *txRangeWrite) reclaimResults(ctx context.Context, dirty map[int64]bool, force bool) error {
	live := w.book.resultSections()
	return w.rewrite(ctx, dirty, func(s txSlot) bool { return s.kind != txAttachment || live[s.name] }, force)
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
