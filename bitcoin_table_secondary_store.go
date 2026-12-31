package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"./internal/updateapply"
)

const (
	secondaryDirectory    = "secondary-v1"
	secondaryFolderDigits = 32
	secondaryMaxManifest  = 32 << 20
	secondaryMaxIndexes   = 1024
	secondaryBuildBatch   = 32
)

// Row and null counts travel with the same immutable chunk as the keys.
// A fresh source revision may reuse any retained chunk, even if Live dropped
// the previous first block and shifted all part numbers down by one.
type secondaryPiece struct {
	Revision string         `json:"revision"`
	Rows     uint32         `json:"rows"`
	Types    []string       `json:"types"`
	Shard    secondaryShard `json:"shard"`
	secondaryBounds
}

type secondaryManifest struct {
	Version   int                 `json:"version"`
	Source    secondarySource     `json:"source"`
	Table     string              `json:"table"`
	Field     string              `json:"field"`
	Pieces    []secondaryPiece    `json:"pieces"`
	Manual    bool                `json:"manual,omitempty"`
	Paused    bool                `json:"paused,omitempty"`
	Directory *secondaryCatalogue `json:"directory,omitempty"`
	Seal      string              `json:"seal"`
}

type secondaryInfo struct {
	Table      string   `json:"table"`
	Field      string   `json:"field"`
	State      string   `json:"state"`
	Rows       int64    `json:"rows"`
	Keys       int64    `json:"keys"`
	Types      []string `json:"types"`
	Bytes      int64    `json:"bytes"`
	ETag       string   `json:"etag"`
	Parts      int      `json:"parts"`
	Manual     bool     `json:"manual,omitempty"`
	TotalParts int      `json:"total_parts"`
}

type secondaryFile struct {
	manifest secondaryManifest
	tag      string
	broken   bool
}

func secondaryHash(parts ...string) string {
	b, _ := json.Marshal(parts)
	return recipeStoreHash(b)
}

// Short directory names keep nested portable paths below the Windows shell limit.
// Bind and check the complete source identity and field digest inside every index.
func (pin tableStorePin) secondaryDir() string {
	return filepath.Join(pin.path, pin.namespace, tableFieldDirectory, secondaryDirectory)
}

func (src secondarySource) dir(pin tableStorePin) string {
	return filepath.Join(pin.secondaryDir(),
		secondaryHash("source/1", genesisHashDisplay, src.Kind, src.ID)[:secondaryFolderDigits])
}

func (m secondaryManifest) id() string {
	return secondaryHash("column/1", genesisHashDisplay, m.Source.Kind, m.Source.ID, m.Table, m.Field)
}

func (m secondaryManifest) path(pin tableStorePin) string {
	return filepath.Join(m.Source.dir(pin), m.id()+".json")
}

func (m secondaryManifest) checkShardDir(pin tableStorePin) error {
	if pin.packedKeys(m.Source) {
		return nil // Checked with the range handle when the section is opened.
	}
	return updateapply.CheckPath(m.shardDir(pin))
}

func (m secondaryManifest) shardDir(pin tableStorePin) string {
	return filepath.Join(m.Source.dir(pin), m.id()[:secondaryFolderDigits])
}

func (m secondaryManifest) binding(revision string) string {
	return secondaryHash("keys/1", m.id(), revision)
}

func (m secondaryManifest) seal() string {
	m.Seal = ""
	raw, _ := json.Marshal(m)
	return recipeStoreHash(raw)
}

func (m secondaryManifest) valid(src secondarySource, id string) bool {
	if m.Source.Kind != src.Kind || m.Source.ID != src.ID ||
		!recipeStoreHashValid(m.Source.Revision) || m.id() != id || m.Seal != m.seal() || m.Table == "" || m.Field == "" {
		return false
	}
	if m.Directory == nil {
		if m.Version != 1 {
			return false
		}
	} else if m.Version != 2 || (src.Kind != "segments" && src.Kind != "live" && src.Kind != import079Kind) || len(m.Pieces) >= tableSegmentPageSize ||
		m.pieceCount() > tableSegmentPageSize*tableSegmentMaxPages || !m.Directory.valid() ||
		!m.Paused && m.Directory.RepairBase != "" {
		return false
	}
	return secondaryValidPieces(m.Pieces)
}

func secondaryValidTypes(types []string) bool {
	if len(types) > 3 {
		return false
	}
	for _, t := range types {
		if t != "integer" && t != "text" && t != "boolean" {
			return false
		}
	}
	return true
}

func secondaryValidPieces(pieces []secondaryPiece) bool {
	seen := make(map[string]bool, len(pieces))
	for _, p := range pieces {
		if !recipeStoreHashValid(p.Revision) || seen[p.Revision] || !recipeStoreHashValid(p.Shard.Digest) ||
			p.Shard.Bytes < int64(secondaryShardHeader) || p.Shard.Bytes > 512<<20 || p.Shard.Count > p.Rows ||
			!secondaryValidTypes(p.Types) || !p.secondaryBounds.valid() {
			return false
		}
		seen[p.Revision] = true
	}
	return true
}

func (f secondaryFile) info(src secondarySource, d secondaryData) secondaryInfo {
	m := f.manifest
	state := "ready"
	if f.broken {
		state = "damaged"
	} else if src != m.Source || !d.allows(m.Table, m.Field) {
		state = "stale"
	} else if !m.prefixOf(d) {
		state = "damaged"
	} else if m.Paused || m.pieceCount() < d.partCount() {
		state = "updating"
	}
	i := secondaryInfo{Manual: m.Manual, Table: m.Table, Field: m.Field, State: state, ETag: f.tag, Parts: m.pieceCount(), TotalParts: d.partCount()}
	types := map[string]bool{}
	if c := m.Directory; c != nil {
		i.Keys, i.Rows, i.Bytes = c.Keys, c.Rows, c.Bytes
		for _, t := range c.Types {
			types[t] = true
		}
	}
	for _, p := range m.Pieces {
		i.Keys += int64(p.Shard.Count)
		i.Rows += int64(p.Rows)
		i.Bytes += p.Shard.Bytes
		for _, t := range p.Types {
			types[t] = true
		}
	}
	i.Types = secondaryNames(types)
	return i
}

func secondaryIndexIDs(pin tableStorePin, src secondarySource) ([]string, error) {
	if pin.packedKeys(src) {
		return pin.keyIDs(src)
	}
	dir := src.dir(pin)
	if err := updateapply.CheckPath(dir); err != nil {
		return nil, err
	}
	f, err := os.Open(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var ids []string
	for {
		files, err := f.ReadDir(128)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range files {
			id, ok := strings.CutSuffix(entry.Name(), ".json")
			if !ok || !recipeStoreHashValid(id) {
				continue
			}
			if len(ids) >= secondaryMaxIndexes {
				return nil, fmt.Errorf("too many indexes in this source")
			}
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids, nil
}

func loadSecondaryIndex(pin tableStorePin, src secondarySource, id string) (secondaryFile, error) {
	if !recipeStoreHashValid(id) {
		return secondaryFile{}, errSecondaryShard
	}
	var raw []byte
	var err error
	damaged := false
	if pin.packedKeys(src) {
		raw, damaged, err = pin.indexRoot(src.indexPrefix() + id)
	} else {
		raw, err = recipeStoreReadBounded(filepath.Join(src.dir(pin), id+".json"), secondaryMaxManifest)
	}
	if errors.Is(err, os.ErrNotExist) {
		return secondaryFile{}, nil
	}
	if err != nil {
		return secondaryFile{}, err
	}
	record := secondaryFile{tag: recipeStoreHash(raw)}
	if damaged || json.Unmarshal(raw, &record.manifest) != nil || !record.manifest.valid(src, id) {
		// Never use paths or ordinals from damaged metadata.
		record.broken = true
		record.manifest = secondaryManifest{Source: src}
	}
	return record, nil
}

func (m secondaryManifest) save(ctx context.Context, pin tableStorePin) error {
	m.Seal = m.seal()
	raw, err := json.Marshal(m)
	if err != nil || len(raw) > secondaryMaxManifest || m.Directory != nil && len(raw) > secondaryCatalogueLimit {
		return fmt.Errorf("the index catalogue is too large")
	}
	if pin.packedKeys(m.Source) {
		if pin.resultEdit == nil {
			pin.expiring = pin.expiringSource(m.Source)
		}
		return pin.storeResult(ctx, m.indexKey(), pin.keyHeight(m), raw)
	}
	return pin.save(ctx, m.path(pin), raw)
}

func (m secondaryManifest) collect(ctx context.Context, pin tableStorePin, part secondaryPart) (secondaryPiece, error) {
	var p secondaryPiece
	data, err := part.Open(ctx, m.Table, m.Field)
	if err != nil {
		return p, err
	}
	p.Revision, p.Rows = part.Revision, data.Count
	entries := make([]secondaryEntry, 0, min(data.Count, 65536))
	kinds := map[string]bool{}
	var low, high string
	size := 0
	for i := uint32(0); i < data.Count; i++ {
		if i%256 == 0 && ctx.Err() != nil {
			return p, ctx.Err()
		}
		key, value, err := data.keyAt(i)
		if err != nil {
			return p, err
		}
		if key == "" {
			continue
		}
		size += len(key)
		if size > secondaryMaxKeysBytes {
			return p, fmt.Errorf("one saved part exceeds the secondary key budget. Choose a smaller column")
		}
		kinds[value.Kind] = true
		if m.Version == 2 {
			if low == "" || key < low {
				low = key
			}
			if high == "" || key > high {
				high = key
			}
		}
		entries = append(entries, secondaryEntry{Key: key, Row: i})
	}
	if low != "" && len(low) <= secondaryBoundLimit && len(high) <= secondaryBoundLimit {
		p.Low, p.High = []byte(low), []byte(high)
	}
	p.Types = secondaryNames(kinds)
	dir := m.shardDir(pin)
	if err = pin.writable(); err != nil {
		return p, err
	}
	if err = updateapply.CheckPath(dir); err != nil {
		return p, err
	}
	free, err := tableAvailableSpace(pin.path)
	if err != nil {
		return p, err
	}
	if uint64(size+len(entries)*8+secondaryDirectorySize(size+len(entries)*8)+(1<<20)) > free {
		return p, fmt.Errorf("insufficient free space to save secondary keys")
	}
	if pin.packedKeys(m.Source) {
		p.Shard, err = m.saveKeyShard(ctx, pin, part, entries)
	} else {
		p.Shard, err = writeSecondaryShard(ctx, dir, m.binding(p.Revision), entries, pin)
	}
	return p, err
}

// Individual data files are always private to one index. Only release
// objects named in the previous checksummed catalogue, never scan a shared
// folder for files to delete. Other fields and the primary remain untouched.
func (m secondaryManifest) release(pin tableStorePin, keep []secondaryPiece) error {
	if len(m.Pieces) == 0 {
		return nil
	}
	if pin.packedKeys(m.Source) {
		expired := make(map[string]bool, len(m.Pieces))
		for _, part := range m.Pieces {
			expired[m.shardKey(part.Shard.Digest)] = true
		}
		for _, part := range keep {
			delete(expired, m.shardKey(part.Shard.Digest))
		}
		if len(expired) == 0 {
			return nil
		}
		return pin.removeResults(context.Background(), false, func(k string) bool { return expired[k] })
	}
	dir := m.shardDir(pin)
	if err := pin.writable(); err != nil {
		return err
	}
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
	retained := make(map[string]bool, len(keep))
	for _, p := range keep {
		retained[p.Shard.Digest] = true
	}
	changed := false
	for _, p := range m.Pieces {
		if retained[p.Shard.Digest] {
			continue
		}
		path := secondaryShardPath(dir, p.Shard.Digest)
		if path == "" {
			return errSecondaryShard
		}
		name := filepath.Base(path)
		info, err := root.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsafe secondary key file")
		}
		if err = root.Remove(name); err != nil {
			return err
		}
		pin.app.accountReleased(info.Size())
		changed = true
	}
	if changed {
		return syncDirectory(dir)
	}
	return nil
}

func (m secondaryManifest) drop(ctx context.Context, pin tableStorePin) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := pin.writable(); err != nil {
		return err
	}
	if pin.packedKeys(m.Source) {
		return m.dropKeys(ctx, pin, true)
	}
	if err := updateapply.CheckPath(m.path(pin)); err != nil {
		return err
	}
	if err := m.releaseAll(ctx, pin); err != nil {
		return err
	}
	root, err := os.OpenRoot(m.Source.dir(pin))
	if err != nil {
		return err
	}
	defer root.Close()
	size := existingSize(m.path(pin))
	if err = root.Remove(m.id() + ".json"); err != nil {
		return err
	}
	pin.app.accountReleased(size)
	// Removing a directory this way only succeeds when it is already empty.
	_ = root.Remove(filepath.Base(m.shardDir(pin)))
	return syncDirectory(m.Source.dir(pin))
}

func (m secondaryManifest) build(ctx context.Context, pin tableStorePin, d secondaryData, prior secondaryFile, repair bool) (err error) {
	if pin.resultEdit == nil && pin.packedKeys(m.Source) {
		pin.expiring = pin.expiringSource(m.Source)
		return pin.editResults(ctx, d.To, false, func(batch tableStorePin) error {
			return m.build(ctx, batch, d, prior, repair)
		})
	}
	if prior.tag == "" {
		ids, err := secondaryIndexIDs(pin, m.Source)
		if err != nil {
			return err
		}
		if len(ids) >= secondaryMaxIndexes {
			return fmt.Errorf("remove an unused index before creating another")
		}
	}
	if m.Source.Kind == "live" && !prior.broken && !prior.manifest.prefixOf(d) {
		return fmt.Errorf("recheck the Live window before updating secondary keys")
	}
	if prior.broken && !repair {
		return fmt.Errorf("the secondary catalogue is damaged. Rebuild this index")
	}
	if d.sequence != nil || prior.manifest.Directory != nil {
		return m.buildSequence(ctx, pin, d, prior, repair)
	}
	byDigest := make(map[string]secondaryPiece, len(prior.manifest.Pieces))
	if !repair {
		for _, p := range prior.manifest.Pieces {
			byDigest[p.Revision] = p
		}
	}
	m.Version = 1
	m.Pieces = nil
	// A cancelled request may already have written several immutable pieces.
	// Only release pieces this request produced and only if the old catalogue
	// is still current. A sync error can occur after an atomic replacement.
	pending := m
	defer func() {
		if pin.resultEdit != nil || err == nil || len(pending.Pieces) == 0 || prior.broken {
			return
		}
		current, checkErr := loadSecondaryIndex(pin, m.Source, m.id())
		if checkErr == nil && current.tag == prior.tag && !current.broken {
			err = errors.Join(err, pending.release(pin, current.manifest.Pieces))
		}
	}()
	added := 0
	for _, part := range d.Parts {
		if err := ctx.Err(); err != nil {
			return err
		}
		if p, ok := byDigest[part.Revision]; ok {
			m.Pieces = append(m.Pieces, p)
			continue
		}
		if added >= secondaryBuildBatch {
			break
		}
		p, err := m.collect(ctx, pin, part)
		if p.Shard.Digest != "" {
			pending.Pieces = append(pending.Pieces, p)
		}
		if err != nil {
			return err
		}
		m.Pieces = append(m.Pieces, p)
		added++
	}
	m.Paused = len(m.Pieces) < len(d.Parts)
	if err := m.save(ctx, pin); err != nil {
		return err
	}
	pending.Pieces = nil
	return prior.manifest.release(pin, m.Pieces)
}

func (d secondaryData) allows(table, field string) bool {
	return field != "" && slices.Contains(d.Fields[table], field)
}
