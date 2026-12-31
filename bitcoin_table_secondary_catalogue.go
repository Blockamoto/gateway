package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"./internal/updateapply"
)

// An append-only primary can have up to 1,048,576 chunks. Keep at most
// 255 mutable lookup pieces, 63 page descriptors and 64 group hashes in
// the atomic manifest. A full reference page becomes immutable once and
// shares its boundary with the primary directory. Extending the source
// neither reopens old pages nor rewrites their row counts or sorted keys.
const (
	secondaryGroupSize      = 64
	secondaryCatalogueLimit = 512 << 10
	// Include a UTF-16 TX ID or inscription ID without embedding long
	// scripts, witness data or other unbounded keys in the directory.
	secondaryBoundLimit = 192
)

// Encoded keys are binary. A long key simply disables range skipping.
// Existing v1 manifests have no bounds and continue to use shard reads.
type secondaryBounds struct {
	Low  []byte `json:"lo,omitempty"`
	High []byte `json:"hi,omitempty"`
}

func (b secondaryBounds) valid() bool {
	return (len(b.Low) == 0) == (len(b.High) == 0) && len(b.Low) <= secondaryBoundLimit &&
		len(b.High) <= secondaryBoundLimit && bytes.Compare(b.Low, b.High) <= 0
}

func (b secondaryBounds) outside(s secondarySeek) bool {
	return len(b.Low) > 0 && (s.above(string(b.Low)) || s.below(string(b.High)))
}

type secondaryCataloguePage struct {
	Digest  string `json:"digest"`
	Primary string `json:"primary"`
	Missing int64  `json:"missing"`
	Empty   bool   `json:"empty,omitempty"`
	secondaryBounds
}

func (p secondaryCataloguePage) valid() bool {
	return recipeStoreHashValid(p.Digest) && recipeStoreHashValid(p.Primary) &&
		p.Missing >= 0 && p.Missing <= tableSegmentPageSize*(1<<32-1) && (!p.Empty || len(p.Low) == 0) && p.secondaryBounds.valid()
}

type secondaryCatalogue struct {
	Groups     []string                 `json:"groups"`
	Pages      []secondaryCataloguePage `json:"pages"`
	Primary    string                   `json:"primary"`
	RepairBase string                   `json:"repair_base,omitempty"`
	Rows       int64                    `json:"rows"`
	Keys       int64                    `json:"keys"`
	Bytes      int64                    `json:"bytes"`
	Types      []string                 `json:"types"`
	// This cache is request-local and is never serialized. Long searches
	// authenticate a directory group and a page once before reading them.
	group       int
	cachedGroup []secondaryCataloguePage
	page        int
	cachedPage  []secondaryPiece
}

func (c *secondaryCatalogue) pages() int {
	return len(c.Groups)*secondaryGroupSize + len(c.Pages)
}

func (m secondaryManifest) pieceCount() int {
	if m.Directory == nil {
		return len(m.Pieces)
	}
	return m.Directory.pages()*tableSegmentPageSize + len(m.Pieces)
}

func (c *secondaryCatalogue) valid() bool {
	n := int64(c.pages()) * tableSegmentPageSize
	if c.pages() > tableSegmentMaxPages || len(c.Pages) >= secondaryGroupSize ||
		!recipeStoreHashValid(c.Primary) || c.Rows < 0 || c.Keys < 0 || c.Keys > c.Rows ||
		c.Rows > n*(1<<32-1) || c.Bytes < n*secondaryShardHeader || c.Bytes > n*(512<<20) ||
		!secondaryValidTypes(c.Types) || c.RepairBase != "" && !recipeStoreHashValid(c.RepairBase) {
		return false
	}
	for _, hash := range c.Groups {
		if !recipeStoreHashValid(hash) {
			return false
		}
	}
	for _, page := range c.Pages {
		if !page.valid() {
			return false
		}
	}
	return true
}

// Each page anchors the previous prefix and the next fixed-width primary
// digest. The verified service cursor extends these anchors once per page,
// so ordinary appends and matching an older prefix are constant time.
func extendSecondaryProofs(proofs [][32]byte, pages []string) [][32]byte {
	var input [32 + 64]byte
	if len(proofs) > 0 {
		copy(input[:32], proofs[len(proofs)-1][:])
	}
	for _, page := range pages[len(proofs):] {
		copy(input[32:], page)
		next := sha256.Sum256(input[:])
		proofs = append(proofs, next)
		copy(input[:32], next[:])
	}
	return proofs
}

func (s *secondarySequence) proof(n int) string {
	if n == 0 {
		return recipeStoreHash(nil)
	}
	proofs := s.proofs
	if n > len(proofs) {
		proofs = extendSecondaryProofs(proofs, s.pages[:n])
	}
	return hex.EncodeToString(proofs[n-1][:])
}

func (c *secondaryCatalogue) matches(d secondaryData) bool {
	return d.sequence != nil && c.pages() <= len(d.sequence.pages) &&
		c.Primary == d.sequence.proof(c.pages())
}

func (m secondaryManifest) cataloguePath(pin tableStorePin, hash string) string {
	return filepath.Join(m.shardDir(pin), hash+".pg")
}

func (m secondaryManifest) readCatalogue(pin tableStorePin, hash string, to any) error {
	if !recipeStoreHashValid(hash) {
		return errSecondaryShard
	}
	raw, err := m.readPageBytes(pin, hash)
	if err != nil || recipeStoreHash(raw) != hash || json.Unmarshal(raw, to) != nil {
		return errSecondaryShard
	}
	return nil
}

func (m secondaryManifest) descriptor(pin tableStorePin, page int) (secondaryCataloguePage, error) {
	c := m.Directory
	if c == nil || page < 0 || page >= c.pages() {
		return secondaryCataloguePage{}, errSecondaryShard
	}
	g := page / secondaryGroupSize
	if g == len(c.Groups) {
		return c.Pages[page%secondaryGroupSize], nil
	}
	if c.cachedGroup == nil || c.group != g {
		var pages []secondaryCataloguePage
		if err := m.readCatalogue(pin, c.Groups[g], &pages); err != nil || len(pages) != secondaryGroupSize {
			return secondaryCataloguePage{}, errSecondaryShard
		}
		for _, p := range pages {
			if !p.valid() {
				return secondaryCataloguePage{}, errSecondaryShard
			}
		}
		c.group, c.cachedGroup = g, pages
	}
	return c.cachedGroup[page%secondaryGroupSize], nil
}

func (m secondaryManifest) pagePieces(pin tableStorePin, page int) ([]secondaryPiece, error) {
	c := m.Directory
	if c == nil || page < 0 || page >= c.pages() {
		return nil, errSecondaryShard
	}
	if c.cachedPage == nil || c.page != page {
		ref, err := m.descriptor(pin, page)
		if err != nil {
			return nil, err
		}
		var pieces []secondaryPiece
		if err = m.readCatalogue(pin, ref.Digest, &pieces); err != nil ||
			len(pieces) != tableSegmentPageSize || !secondaryValidPieces(pieces) {
			return nil, errSecondaryShard
		}
		c.page, c.cachedPage = page, pieces
	}
	return c.cachedPage, nil
}

func (m secondaryManifest) piece(ctx context.Context, pin tableStorePin, n int) (secondaryPiece, error) {
	if err := ctx.Err(); err != nil {
		return secondaryPiece{}, err
	}
	if n < 0 || n >= m.pieceCount() {
		return secondaryPiece{}, errSecondaryShard
	}
	start := m.pieceCount() - len(m.Pieces)
	if n >= start {
		return m.Pieces[n-start], nil
	}
	pieces, err := m.pagePieces(pin, n/tableSegmentPageSize)
	if err != nil {
		return secondaryPiece{}, err
	}
	return pieces[n%tableSegmentPageSize], nil
}

// A skipped page must belong to exactly the same 256 primary chunks.
// Count its unknowns even when no non-null value can match the filter.
func (m secondaryManifest) skip(ctx context.Context, pin tableStorePin, d secondaryData, n int, s secondarySeek) (int, int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, 0, err
	}
	if m.Directory == nil || n%tableSegmentPageSize != 0 || n/tableSegmentPageSize >= m.Directory.pages() {
		return 0, 0, nil
	}
	page := n / tableSegmentPageSize
	ref, err := m.descriptor(pin, page)
	if err != nil || d.sequence == nil || page >= len(d.sequence.pages) || d.sequence.pages[page] != ref.Primary {
		return 0, 0, errSecondaryShard
	}
	if ref.Empty || ref.outside(s) {
		return tableSegmentPageSize, ref.Missing, nil
	}
	return 0, 0, nil
}

// Only objects created by this attempted commit may be removed on failure.
// In particular a repair can rewrite the exact shard the last good head uses.
type secondaryPending struct {
	pages  []string
	pieces []secondaryPiece
	keep   []secondaryPiece
}

func (m secondaryManifest) writeCatalogue(ctx context.Context, pin tableStorePin, pending *secondaryPending, value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil || len(raw) > secondaryCatalogueLimit {
		return "", errSecondaryShard
	}
	hash := recipeStoreHash(raw)
	path := m.cataloguePath(pin, hash)
	existing, err := m.readPageBytes(pin, hash)
	if errors.Is(err, os.ErrNotExist) {
		pending.pages = append(pending.pages, hash)
	} else if err != nil {
		return "", err
	} else if bytes.Equal(existing, raw) {
		return hash, nil
	}
	if pin.packedKeys(m.Source) {
		return hash, pin.storeResult(ctx, m.pageKey(hash), pin.keyHeight(m), raw)
	}
	return hash, pin.save(ctx, path, raw)
}

func (m *secondaryManifest) sealPages(ctx context.Context, pin tableStorePin, d secondaryData, pending *secondaryPending) error {
	c := m.Directory
	for len(m.Pieces) >= tableSegmentPageSize {
		if err := ctx.Err(); err != nil {
			return err
		}
		page := c.pages()
		if page >= len(d.sequence.pages) || page >= tableSegmentMaxPages {
			return errSecondaryShard
		}
		pieces := m.Pieces[:tableSegmentPageSize]
		digest, err := m.writeCatalogue(ctx, pin, pending, pieces)
		if err != nil {
			return err
		}
		ref := secondaryCataloguePage{Digest: digest, Primary: d.sequence.pages[page], Empty: true}
		bounded := true
		for _, p := range pieces {
			c.Rows += int64(p.Rows)
			c.Keys += int64(p.Shard.Count)
			c.Bytes += p.Shard.Bytes
			ref.Missing += int64(p.Rows - p.Shard.Count)
			for _, kind := range p.Types {
				if !slices.Contains(c.Types, kind) {
					c.Types = append(c.Types, kind)
				}
			}
			if p.Shard.Count == 0 {
				continue
			}
			ref.Empty = false
			if len(p.Low) == 0 {
				bounded = false
				continue
			}
			if len(ref.Low) == 0 || bytes.Compare(p.Low, ref.Low) < 0 {
				ref.Low = p.Low
			}
			if len(ref.High) == 0 || bytes.Compare(p.High, ref.High) > 0 {
				ref.High = p.High
			}
		}
		if !bounded {
			ref.secondaryBounds = secondaryBounds{}
		}
		c.Pages = append(c.Pages, ref)
		if len(c.Pages) == secondaryGroupSize {
			group, err := m.writeCatalogue(ctx, pin, pending, c.Pages)
			if err != nil {
				return err
			}
			c.Groups = append(c.Groups, group)
			c.Pages = nil
		}
		m.Pieces = m.Pieces[tableSegmentPageSize:]
	}
	if c.pages() > len(d.sequence.pages) {
		return errSecondaryShard
	}
	c.Primary = d.sequence.proof(c.pages())
	return nil
}

func (m secondaryManifest) buildSequence(ctx context.Context, pin tableStorePin, d secondaryData, prior secondaryFile, repair bool) (err error) {
	if d.sequence == nil || d.partCount() <= 0 || d.partCount() > tableSegmentMaxPages*tableSegmentPageSize ||
		len(d.sequence.pages) != d.partCount()/tableSegmentPageSize {
		return errSecondaryShard
	}
	old := prior.manifest
	m.Version = 2
	m.Directory = &secondaryCatalogue{}
	m.Pieces = nil
	if !repair {
		if !old.prefixOf(d) {
			return fmt.Errorf("the saved chunks changed. Rebuild this index")
		}
		m.Pieces = slices.Clone(old.Pieces)
		if c := old.Directory; c != nil {
			*m.Directory = *c
			m.Directory.Groups = slices.Clone(c.Groups)
			m.Directory.Pages = slices.Clone(c.Pages)
			m.Directory.Types = slices.Clone(c.Types)
			m.Directory.cachedPage, m.Directory.cachedGroup = nil, nil
		}
	}
	var pending secondaryPending
	defer func() {
		if pin.resultEdit != nil || err == nil || prior.broken || len(pending.pieces)+len(pending.pages) == 0 {
			return
		}
		current, checkErr := loadSecondaryIndex(pin, m.Source, m.id())
		if checkErr == nil && current.tag == prior.tag && !current.broken {
			release := secondaryManifest{Source: m.Source, Table: m.Table, Field: m.Field, Pieces: pending.pieces}
			err = errors.Join(err, release.release(pin, pending.keep), m.removeCatalogueFiles(pin, pending.pages))
		}
	}()
	// Keep the original directory reachable while a multi-batch rebuild
	// is in progress. A restart or a cancelled batch must not discard the
	// original shards. The primary is immutable, so rebuilding a given part
	// writes the same authenticated key file.
	base := old
	if old.Directory != nil && old.Directory.RepairBase != "" {
		base, err = old.repairBase(pin)
		if err != nil {
			if !repair {
				return fmt.Errorf("the interrupted repair is damaged. Rebuild this index")
			}
			// A fresh explicit rebuild can retain the last checked partial
			// catalogue. Never trust paths from the lost repair journal.
			base = old
			safe := *old.Directory
			safe.RepairBase = ""
			base.Directory = &safe
			base.Seal = base.seal()
		}
	}
	if repair && base.pieceCount() > secondaryBuildBatch {
		if base.Directory == nil {
			if !base.prefixOf(d) {
				return errSecondaryShard
			}
			base.Version = 2
			base.Directory = &secondaryCatalogue{}
			if err = base.sealPages(ctx, pin, d, &pending); err != nil {
				return err
			}
			base.Seal = base.seal()
		}
		m.Directory.RepairBase, err = m.writeCatalogue(ctx, pin, &pending, base)
		if err != nil {
			return err
		}
	}
	// A pre-upgrade v1 manifest may already contain finished pages.
	// Promote them once without decoding any historical primary rows.
	if len(m.Pieces) >= tableSegmentPageSize {
		if err = m.sealPages(ctx, pin, d, &pending); err != nil {
			return err
		}
	}
	first := m.pieceCount()
	stop := min(first+secondaryBuildBatch, d.partCount())
	for n := first; n < stop; n++ {
		part, err := d.part(ctx, n)
		if err != nil {
			return err
		}
		p, err := m.collect(ctx, pin, part)
		if p.Shard.Digest != "" {
			pending.pieces = append(pending.pieces, p)
			if n < base.pieceCount() {
				keep, previousErr := base.piece(context.Background(), pin, n)
				if previousErr != nil {
					keep = p
				}
				pending.keep = append(pending.keep, keep)
			}
		}
		if err != nil {
			return err
		}
		m.Pieces = append(m.Pieces, p)
	}
	if err = m.sealPages(ctx, pin, d, &pending); err != nil {
		return err
	}
	m.Paused = m.pieceCount() < d.partCount()
	if m.Paused || m.Directory.RepairBase == "" {
		return m.save(ctx, pin)
	}
	// Migrated v1 pages gain min/max metadata on repair. Drop only old
	// directory objects which the replacement no longer names.
	remove := []string{m.Directory.RepairBase}
	m.Directory.RepairBase = ""
	for i, hash := range base.Directory.Groups {
		if i >= len(m.Directory.Groups) || m.Directory.Groups[i] != hash {
			remove = append(remove, hash)
		}
	}
	for i := 0; i < base.Directory.pages(); i++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		prev, e := base.descriptor(pin, i)
		next, nextErr := m.descriptor(pin, i)
		if e == nil && nextErr == nil && prev.Digest != next.Digest {
			remove = append(remove, prev.Digest)
		}
	}
	if err = m.save(ctx, pin); err != nil {
		return err
	}
	return m.removeCatalogueFiles(pin, remove)
}

func (m secondaryManifest) repairBase(pin tableStorePin) (secondaryManifest, error) {
	var base secondaryManifest
	if m.Directory == nil || m.readCatalogue(pin, m.Directory.RepairBase, &base) != nil ||
		!base.valid(m.Source, m.id()) || base.Directory == nil || base.Directory.RepairBase != "" {
		return secondaryManifest{}, errSecondaryShard
	}
	return base, nil
}

// Release page metadata only after its shard deletions have succeeded.
// No wildcard enumeration: files not named by the sealed head stay put.
func (m secondaryManifest) releaseAll(ctx context.Context, pin tableStorePin) error {
	if pin.packedKeys(m.Source) {
		return m.dropKeys(ctx, pin, false)
	}
	var objects []string
	if m.Directory != nil && m.Directory.RepairBase != "" {
		base, err := m.repairBase(pin)
		if err != nil {
			return err
		}
		if err = base.releasePieces(ctx, pin, &objects); err != nil {
			return err
		}
		objects = append(objects, m.Directory.RepairBase)
	}
	if err := m.releasePieces(ctx, pin, &objects); err != nil {
		return err
	}
	return m.removeCatalogueFiles(pin, objects)
}

func (m secondaryManifest) releasePieces(ctx context.Context, pin tableStorePin, objects *[]string) error {
	if err := m.release(pin, nil); err != nil {
		return err
	}
	if m.Directory == nil {
		return nil
	}
	for page := 0; page < m.Directory.pages(); page++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		ref, err := m.descriptor(pin, page)
		if err != nil {
			return err
		}
		pieces, err := m.pagePieces(pin, page)
		if err != nil {
			return err
		}
		release := m
		release.Pieces = pieces
		if err = release.release(pin, nil); err != nil {
			return err
		}
		*objects = append(*objects, ref.Digest)
	}
	*objects = append(*objects, m.Directory.Groups...)
	return nil
}

func (m secondaryManifest) removeCatalogueFiles(pin tableStorePin, hashes []string) error {
	if len(hashes) == 0 {
		return nil
	}
	if pin.packedKeys(m.Source) {
		expired := make(map[string]bool, len(hashes))
		for _, hash := range hashes {
			expired[m.pageKey(hash)] = true
		}
		return pin.removeResults(context.Background(), false, func(k string) bool { return expired[k] })
	}
	if err := pin.writable(); err != nil {
		return err
	}
	dir := m.shardDir(pin)
	if err := updateapply.CheckPath(dir); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	for _, hash := range hashes {
		if !recipeStoreHashValid(hash) {
			return errSecondaryShard
		}
		name := hash + ".pg"
		info, err := root.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errSecondaryShard
		}
		if err = root.Remove(name); err != nil {
			return err
		}
		pin.app.accountReleased(info.Size())
	}
	return syncDirectory(dir)
}
