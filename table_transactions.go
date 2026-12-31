package main

// One shared catalogue publishes the saved history of all Timeline
// owners. Bounded parts hold column, lookup and calculation sections.
// The unspent view is one consumer of the committed catalogue.
//
// Like Table, a writer publishes immutable objects first and then atomically
// replaces the directory under gatewayIndexFolderMu. Each selection retains
// its own coverage. A coordinate is always (height, transaction, output).
// The live secondary can only advance over their common checked prefix.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

const transactionsDirectory = "transactions-v1"
const transactionsFile = "transactions.idx"
const transactionsFormat = 3
const transactionBookLimit = locatorHeadLimit + (2 * tableSegmentMaxHeads * tableSegmentMaxHeadBytes) + 4096

type transactionsBook struct {
	SourcesOnly bool             `json:",omitempty"`
	Roles       []streamManifest `json:",omitempty"`
	Format      int
	Genesis     string
	Layout      string
	Spends      locatorHead
	States      []stateOwner   `json:",omitempty"`
	Lookups     []historyOwner `json:",omitempty"`
	Results     []txResult     `json:",omitempty"`
	Columns     []tableSegmentHead
	Ranges      []txRange      `json:",omitempty"`
	History     *outputHistory `json:",omitempty"`
	Revision    string
}

func transactionsLayout() string {
	return indexDigest([]string{indexV1Contract, reviewedPrograms[locatorTransactions].hash, reviewedPrograms[locatorInputs].hash,
		reviewedPrograms[locatorOutputs].hash, outputColumnProgram.hash, reviewedPrograms[locatorSpenders].hash,
		reviewedPrograms[coinTrack].hash, outputMagic})
}

func (b transactionsBook) digest() string {
	b.Revision = ""
	return indexDigest(b)
}

func emptyTransactions() transactionsBook {
	b := transactionsBook{Format: transactionsFormat, Genesis: genesisHashDisplay, Layout: transactionsLayout(),
		Spends: locatorHead{Version: outputDirectoryFormat, ID: locatorSpenders}}
	b.Spends.Revision = b.Spends.digest()
	b.Revision = b.digest()
	return b
}

func (p tableStorePin) transactionsRoot() string {
	return filepath.Join(p.programRoot(), transactionsDirectory)
}
func (p tableStorePin) transactionsPath() string {
	return filepath.Join(p.transactionsRoot(), transactionsFile)
}

func (p tableStorePin) sharedSpends(id string) bool {
	return id == locatorSpenders && p.programs[id] == nil && !p.legacyTransactions
}

func (p tableStorePin) oldTransactionPages() bool {
	if p.namespace != timelineNamespace {
		return true
	}
	root := p.programRoot()
	for _, d := range []string{tableLiveDirectory, tableSegmentDirectory, filepath.Join(locatorDirectory, "spenders"), "utxo-v1"} {
		if _, err := os.Lstat(filepath.Join(root, d)); !errors.Is(err, os.ErrNotExist) {
			return true
		}
	}
	return false
}

// Every durable projection or header receipt is addressable through
// the same block range as output history. A rolling window keeps
// its own retirement policy. Serialized bodies are independent sources.
func (h *tableSegmentHead) rangeColumns() bool {
	f := h.Plan.Fields
	return f.has("header") && !f.has("block") && !f.has("expanded")
}

func (b *transactionsBook) hasOutputColumns() bool {
	for i := range b.Columns {
		if b.Columns[i].transactionColumns() {
			return true
		}
	}
	return false
}

func (h *tableSegmentHead) transactionColumns() bool {
	f := h.Plan.Fields
	return h.Window == nil && outputColumnRoles(f) != 0 && !f.has("block") && !f.has("expanded")
}

func (b *transactionsBook) valid() bool {
	if b.History != nil && (b.Format != transactionsFormat || !b.History.valid()) {
		return false
	}
	if (b.Format != transactionsFormat && b.Format != 1) || !b.validRanges() || b.Format == 1 && len(b.Ranges) != 0 || b.Genesis != genesisHashDisplay || b.Layout != b.timelineLayout() ||
		len(b.Columns) > 2*tableSegmentMaxHeads || b.Spends.ID != locatorSpenders ||
		b.Revision != b.digest() || !b.Spends.valid() || !b.validLookups() || !b.validStates() || !b.validResults() || !b.validTimeline() {
		return false
	}
	var last string
	for i := range b.Columns {
		h := &b.Columns[i]
		id := h.id()
		if id <= last || !h.rangeColumns() || !h.valid(id) {
			return false
		}
		last = id
	}
	return true
}

func (p tableStorePin) transactionBook() (transactionsBook, error) {
	if p.legacyTransactions {
		return transactionsBook{}, errTableSegmentDamage
	}
	if p.book != nil {
		return *p.book, nil
	}
	raw, err := recipeStoreReadBounded(p.transactionsPath(), transactionBookLimit)
	if errors.Is(err, os.ErrNotExist) {
		if _, e := os.Lstat(filepath.Join(p.transactionsRoot(), "catalogued")); !errors.Is(e, os.ErrNotExist) {
			return transactionsBook{}, fmt.Errorf("missing Transactions directory: %w", errTableSegmentDamage)
		}
		b := emptyTransactions()
		if p.fromSources() {
			b.SourcesOnly = true
			b.Layout = b.timelineLayout()
			b.Revision = b.digest()
		}
		return b, nil
	}
	if err != nil {
		return transactionsBook{}, err
	}
	// A warm reader must still detect a removed or modified file, even
	// if its size and timestamp have not changed. Never cache a read
	// permission or a filesystem decision.
	if p.app != nil {
		if c := p.app.catalogue.Load(); c != nil && c.book.SourcesOnly == p.fromSources() && bytes.Equal(c.canonical, raw) {
			return c.book.clone(), nil
		}
	}
	var b transactionsBook
	if json.Unmarshal(raw, &b) != nil || b.SourcesOnly != p.fromSources() || !b.valid() {
		return transactionsBook{}, fmt.Errorf("invalid or incompatible Transactions index: %w", errTableSegmentDamage)
	}
	canonical, _ := json.Marshal(b)
	if !bytes.Equal(canonical, raw) {
		return transactionsBook{}, errTableSegmentDamage
	}
	if p.app != nil {
		// The decoded book belongs to the cache. Callers can stage
		// edits without changing a later read of the same revision.
		p.app.catalogue.Store(&checkedCatalogue{canonical: raw, book: b})
		return b.clone(), nil
	}
	return b, nil
}

// Pin the dictionary for multi-column reads. Writers always reload the
// latest directory under the publication lock, including unrelated plans.
func (p *tableStorePin) pinTransactions() error {
	if p.legacyTransactions || p.book != nil {
		return nil
	}
	b, e := p.transactionBook()
	if e == nil {
		p.book = &b
	}
	return e
}

func (p tableStorePin) updateTransactions(ctx context.Context, edit func(*transactionsBook) error) error {
	if p.book != nil {
		return fmt.Errorf("pinned Transactions view is read-only")
	}
	b, err := p.transactionBook()
	if err != nil {
		return err
	}
	if err = edit(&b); err != nil {
		return err
	}
	return p.publishTransactions(ctx, &b)
}

func (p tableStorePin) publishTransactions(ctx context.Context, b *transactionsBook) error {
	if p.legacyTransactions || p.book != nil || b.Format != transactionsFormat {
		return errTableSegmentDamage
	}
	sort.Slice(b.Columns, func(i, j int) bool { return b.Columns[i].id() < b.Columns[j].id() })
	b.Revision = b.digest()
	if b.SourcesOnly != p.fromSources() || !b.valid() {
		return errTableSegmentDamage
	}
	raw, e := json.Marshal(b)
	if e != nil {
		return e
	}
	if len(raw) > transactionBookLimit {
		return fmt.Errorf("Transactions directory is too large")
	}
	if e = p.save(ctx, p.transactionsPath(), raw); e != nil {
		return e
	}
	marker := filepath.Join(p.transactionsRoot(), "catalogued")
	if _, e = os.Lstat(marker); errors.Is(e, os.ErrNotExist) {
		return p.save(ctx, marker, []byte("Gateway shared index 3\n"))
	}
	return e
}

func (b *transactionsBook) put(h tableSegmentHead) {
	for i := range b.Columns {
		if b.Columns[i].id() == h.id() {
			b.Columns[i] = h
			return
		}
	}
	b.Columns = append(b.Columns, h)
}

func (p tableStorePin) transactionHeadIDs(ids []string) ([]string, error) {
	if !p.legacyTransactions {
		b, e := p.transactionBook()
		if e != nil {
			return nil, e
		}
		for i := range b.Columns {
			if (b.Columns[i].Live != "") == p.live {
				ids = append(ids, b.Columns[i].id())
			}
		}
	}
	if len(ids) > tableSegmentMaxHeads {
		return nil, fmt.Errorf("too many saved segmented ranges")
	}
	sort.Strings(ids)
	for i := 1; i < len(ids); i++ {
		if ids[i-1] == ids[i] {
			return nil, errTableSegmentDamage
		}
	}
	return ids, nil
}

func (p tableStorePin) releaseColumnHeader(ctx context.Context, h *tableSegmentHead) error {
	id := h.id()
	if p.legacyTransactions || !h.rangeColumns() {
		raw, _ := json.Marshal(h)
		return p.releaseChecked(ctx, p.segmentHeadPath(id), recipeStoreHash(raw), tableSegmentMaxHeadBytes)
	}
	return p.updateTransactions(ctx, func(b *transactionsBook) error {
		for i := range b.Columns {
			if b.Columns[i].id() == id && h.Checksum == b.Columns[i].Checksum {
				b.Columns = append(b.Columns[:i], b.Columns[i+1:]...)
				return nil
			}
		}
		return errTableSegmentDamage
	})
}

func (p tableStorePin) windowHeadCatalogue(ctx context.Context) (tableWindowCatalogue, error) {
	c, e := windowCatalogue(ctx, p.segmentsDir(), ".head", tableSegmentMaxHeads)
	if !p.legacyTransactions && errors.Is(e, os.ErrNotExist) {
		// A profile with only range-backed sources has no loose heads.
		if _, stat := os.Lstat(p.segmentsDir()); errors.Is(stat, os.ErrNotExist) {
			e = nil
		}
	}
	if e == nil {
		c.ids, e = p.transactionHeadIDs(c.ids)
	}
	return c, e
}

func (p tableStorePin) publishLocatorHead(ctx context.Context, h locatorHead, raw []byte, before string) error {
	if !p.packedLocator(h.ID) {
		return p.save(ctx, locatorPath(p, h.ID, "head.json"), raw)
	}
	return p.updateTransactions(ctx, func(b *transactionsBook) error {
		if b.lookup(h.ID, p.revisionFor(h.ID)).Revision != before {
			return errLocatorDamage
		}
		b.putLookup(h, p.revisionFor(h.ID))
		return nil
	})
}
