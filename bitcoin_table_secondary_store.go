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
}

type secondaryManifest struct {
	Version int              `json:"version"`
	Source  secondarySource  `json:"source"`
	Table   string           `json:"table"`
	Field   string           `json:"field"`
	Pieces  []secondaryPiece `json:"pieces"`
	Paused  bool             `json:"paused,omitempty"`
	Seal    string           `json:"seal"`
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
func (src secondarySource) dir(pin tableStorePin) string {
	return filepath.Join(pin.path, "recipe-workbench", tableFieldDirectory, secondaryDirectory,
		secondaryHash("source/1", genesisHashDisplay, src.Kind, src.ID)[:secondaryFolderDigits])
}

func (m secondaryManifest) id() string {
	return secondaryHash("column/1", genesisHashDisplay, m.Source.Kind, m.Source.ID, m.Table, m.Field)
}

func (m secondaryManifest) path(pin tableStorePin) string {
	return filepath.Join(m.Source.dir(pin), m.id()+".json")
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
	if m.Version != 1 || m.Source.Kind != src.Kind || m.Source.ID != src.ID ||
		!recipeStoreHashValid(m.Source.Revision) || m.id() != id || m.Seal != m.seal() || m.Table == "" || m.Field == "" {
		return false
	}
	seen := make(map[string]bool, len(m.Pieces))
	for _, p := range m.Pieces {
		if !recipeStoreHashValid(p.Revision) || seen[p.Revision] || !recipeStoreHashValid(p.Shard.Digest) ||
			p.Shard.Bytes < int64(secondaryShardHeader) || p.Shard.Bytes > 512<<20 || p.Shard.Count > p.Rows || len(p.Types) > 3 {
			return false
		}
		seen[p.Revision] = true
		for _, t := range p.Types {
			if t != "integer" && t != "text" && t != "boolean" {
				return false
			}
		}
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
	} else if m.Paused || len(m.Pieces) < len(d.Parts) {
		state = "updating"
	} else if len(m.Pieces) > len(d.Parts) {
		state = "damaged"
	}
	i := secondaryInfo{Table: m.Table, Field: m.Field, State: state, ETag: f.tag, Parts: len(m.Pieces), TotalParts: len(d.Parts)}
	types := map[string]bool{}
	for n, p := range m.Pieces {
		if src == m.Source && (n >= len(d.Parts) || p.Revision != d.Parts[n].Revision) {
			i.State = "damaged"
		}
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
				return nil, fmt.Errorf("too many secondary indexes in this source")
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
	path := filepath.Join(src.dir(pin), id+".json")
	raw, err := recipeStoreReadBounded(path, secondaryMaxManifest)
	if errors.Is(err, os.ErrNotExist) {
		return secondaryFile{}, nil
	}
	if err != nil {
		return secondaryFile{}, err
	}
	record := secondaryFile{tag: recipeStoreHash(raw)}
	if json.Unmarshal(raw, &record.manifest) != nil || !record.manifest.valid(src, id) {
		// Never use paths or ordinals from damaged metadata.
		record.broken = true
		record.manifest = secondaryManifest{Source: src}
	}
	return record, nil
}

func (m secondaryManifest) save(ctx context.Context, pin tableStorePin) error {
	m.Seal = m.seal()
	raw, err := json.Marshal(m)
	if err != nil || len(raw) > secondaryMaxManifest {
		return fmt.Errorf("the secondary index catalogue is too large")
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
		entries = append(entries, secondaryEntry{Key: key, Row: i})
	}
	p.Types = secondaryNames(kinds)
	dir := m.shardDir(pin)
	if err = pin.check(); err != nil {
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
	p.Shard, err = writeSecondaryShard(ctx, dir, m.binding(p.Revision), entries)
	return p, err
}

// Individual data files are always private to one index. Only release
// objects named in the previous checksummed catalogue, never scan a shared
// folder for files to delete. Other fields and the primary remain untouched.
func (m secondaryManifest) release(pin tableStorePin, keep []secondaryPiece) error {
	if len(m.Pieces) == 0 {
		return nil
	}
	dir := m.shardDir(pin)
	if err := pin.check(); err != nil {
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
	if err := pin.check(); err != nil {
		return err
	}
	if err := updateapply.CheckPath(m.path(pin)); err != nil {
		return err
	}
	if err := m.release(pin, nil); err != nil {
		return err
	}
	root, err := os.OpenRoot(m.Source.dir(pin))
	if err != nil {
		return err
	}
	defer root.Close()
	if err = root.Remove(m.id() + ".json"); err != nil {
		return err
	}
	// Removing a directory this way only succeeds when it is already empty.
	_ = root.Remove(filepath.Base(m.shardDir(pin)))
	return syncDirectory(m.Source.dir(pin))
}

func (m secondaryManifest) build(ctx context.Context, pin tableStorePin, d secondaryData, prior secondaryFile, repair bool) (err error) {
	if prior.tag == "" {
		ids, err := secondaryIndexIDs(pin, m.Source)
		if err != nil {
			return err
		}
		if len(ids) >= secondaryMaxIndexes {
			return fmt.Errorf("remove an unused secondary index before creating another")
		}
	}
	if m.Source.Kind == "live" && !prior.broken && !prior.manifest.prefixOf(d) {
		return fmt.Errorf("recheck the Live window before updating secondary keys")
	}
	if prior.broken && !repair {
		return fmt.Errorf("the secondary catalogue is damaged. Rebuild this index")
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
		if err == nil || len(pending.Pieces) == 0 || prior.broken {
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
