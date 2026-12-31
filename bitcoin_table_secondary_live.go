package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"./internal/updateapply"
)

// The primary is already durable. A timeout, cancellation or unavailable
// lookup must leave its older revision ineligible for indexed reads. Only
// fetch the local vectors when the owner has actually chosen a lookup.
func (s *tableSegments) refreshLiveSecondaries(ctx context.Context, pin tableStorePin, h *tableSegmentHead) {
	if !pin.live || h.Live == "" || h.Window != nil && h.Window.Pending != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	src := secondarySource{Kind: "live", ID: h.id(), Revision: h.revision()}
	ids, err := secondaryIndexIDs(pin, src)
	if err != nil || len(ids) == 0 {
		return
	}
	data, err := s.secondaryBitcoinLocked(ctx, pin, src)
	if err == nil {
		_ = maintainSecondaryIndexes(ctx, pin, src, data)
	}
}

// Called under the Live writer and folder locks, immediately after the
// primary inventory. A dropped chunk may still belong to another source,
// so its absence from files does not exempt this window's own lookup.
// Each receipt, on the other hand, requires its exact release authority.
func (p tableStorePin) releaseWindowSecondaries(ctx context.Context, h *tableSegmentHead, files []tableWindowFile, committed bool) error {
	if !p.live || h.Window == nil || h.Window.Pending == nil {
		return errTableSegmentDamage
	}
	native := secondarySource{Kind: "live", ID: h.id(), Revision: h.revision()}
	sources := []secondarySource{native}
	for _, file := range files {
		if file.receipt {
			sources = append(sources, secondarySource{Kind: "live-calculation", ID: file.id, Revision: file.digest})
		}
	}
	for _, src := range sources {
		if err := ctx.Err(); err != nil {
			return err
		}
		ids, err := secondaryIndexIDs(p, src)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			continue
		}
		if committed {
			head, err := p.readHead(native.ID)
			if err != nil || head.Checksum != h.Checksum || h.digest() != h.Checksum || head.Window == nil || head.Window.Pending == nil {
				return errTableSegmentDamage
			}
		}
		if src != native {
			row, err := p.openRun(p.liveRunsDir(), src.ID, false)
			drop := h.Window.Pending
			if err != nil || row.Revision != src.Revision || row.SourceID != native.ID || !h.Window.owns(row) ||
				row.To != drop.Ref.To || row.BlockHash != drop.Anchor || !tableLiveDefinition(row) {
				return errTableSegmentDamage
			}
		}
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return err
			}
			index, err := loadSecondaryIndex(p, src, id)
			if err != nil {
				return err
			}
			m := index.manifest
			canonical, err := json.Marshal(m)
			if err != nil || index.broken || recipeStoreHash(canonical) != index.tag {
				return errSecondaryShard
			}
			if src == native {
				retire, err := m.windowExpired(ctx, p, h)
				if err != nil {
					return err
				}
				if !retire {
					continue
				}
			} else if m.Source != src || len(m.Pieces) != 1 || m.Pieces[0].Revision != src.Revision {
				return errSecondaryShard
			}
			if err := p.retireWindowIndex(ctx, index, int64(len(canonical)), src != native, committed); err != nil {
				return fmt.Errorf("cannot release a rolling lookup for %s.%s: %w", m.Table, m.Field, err)
			}
		}
	}
	return nil
}

// A paused build may cover only a prefix. A retry can also see that same
// prefix with its retired first piece already removed. Neither case permits
// a deletion at a different position or for another series.
func (m secondaryManifest) windowExpired(ctx context.Context, p tableStorePin, h *tableSegmentHead) (bool, error) {
	if len(m.Pieces) == 0 {
		return false, nil
	}
	prefixes := map[string]int64{m.Source.Revision: -1}
	if m.Source.Revision == h.Window.Seed {
		prefixes[m.Source.Revision] = h.Plan.From - 1
	}
	if err := h.livePrefixes(ctx, p, prefixes); err != nil {
		return false, err
	}
	n := int(prefixes[m.Source.Revision] - h.Plan.From + 1)
	if n < 0 {
		return false, errSecondaryShard
	}
	rest := m.Pieces
	expired := rest[0].Revision == h.Window.Pending.Ref.Hash
	if expired {
		if m.Source.Revision == h.Live {
			return false, errSecondaryShard
		}
		rest = rest[1:]
	}
	if len(rest) > n {
		return false, errSecondaryShard
	}
	var reader tableChunkReader
	for i, piece := range rest {
		ref, err := reader.ref(h, p, i)
		if err != nil || piece.Revision != ref.Hash || expired && piece.Shard.Digest == m.Pieces[0].Shard.Digest {
			return false, errSecondaryShard
		}
	}
	return expired, nil
}

// The committed pending record is the retry journal. Remove a bound shard
// first, while its stale catalogue can still name it after a crash. Then
// discard the exact receipt catalogue, or retain the native field selection
// at its old revision until a successful append refreshes the missing keys.
func (p tableStorePin) retireWindowIndex(ctx context.Context, index secondaryFile, size int64, receipt, committed bool) error {
	m := index.manifest
	part := m.Pieces[0]
	checkPages := func(reader *secondaryShardReader) error {
		for off := 0; off < reader.size; off += secondaryPageBytes {
			if _, err := reader.page(ctx, &reader.rows, off); err != nil {
				return err
			}
		}
		return nil
	}
	if p.packedKeys(m.Source) {
		if err := (keyStore{p, m}).read(ctx, m.binding(part.Revision), part.Shard, checkPages); err != nil {
			return err
		}
		if !committed {
			return nil
		}
		if p.resultEdit == nil {
			return errStateChanged
		}
		if receipt {
			return m.dropKeys(ctx, p, true)
		}
		m.Pieces = m.Pieces[1:]
		if err := p.removeResults(ctx, true, func(key string) bool { return key == m.shardKey(part.Shard.Digest) }); err != nil {
			return err
		}
		return m.save(ctx, p)
	}
	path := secondaryShardPath(m.shardDir(p), part.Shard.Digest)
	err := p.checkWindowSecondaryFile(ctx, path, part.Shard.Bytes, committed, func(f *os.File) error {
		reader, err := openSecondaryShard(f, m.binding(part.Revision), part.Shard)
		if err != nil {
			return err
		}
		return checkPages(reader)
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if !committed {
		return nil
	}
	err = p.checkWindowSecondaryFile(ctx, m.path(p), size, receipt, func(f *os.File) error {
		raw, err := io.ReadAll(io.LimitReader(f, size+1))
		if err != nil || recipeStoreHash(raw) != index.tag {
			return errSecondaryShard
		}
		return nil
	})
	if err != nil {
		return err
	}
	if receipt {
		// Unlink only now-empty private directories. Unknown occupants
		// belong to neither the catalogue nor the release record.
		p.removeEmptySecondaryDir(m.shardDir(p))
		p.removeEmptySecondaryDir(m.Source.dir(p))
		return nil
	}
	m.Pieces = m.Pieces[1:]
	return m.save(ctx, p)
}

func (p tableStorePin) removeEmptySecondaryDir(path string) {
	if p.writable() != nil || updateapply.CheckPath(path) != nil {
		return
	}
	dir, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return
	}
	defer dir.Close()
	name := filepath.Base(path)
	if info, err := dir.Lstat(name); err == nil && info.IsDir() && len(name) == secondaryFolderDigits && strings.Trim(name, tableLiveDigits) == "" {
		_ = dir.Remove(name)
	}
}

// As with primary release, require a regular file in the same pinned
// directory before and after reading. No subtree traversal or wildcard
// cleanup is authorized by a single rolling receipt.
func (p tableStorePin) checkWindowSecondaryFile(ctx context.Context, path string, size int64, remove bool, verify func(*os.File) error) error {
	if err := p.check(); err != nil {
		return err
	}
	if err := updateapply.CheckPath(path); err != nil {
		return err
	}
	relative, err := filepath.Rel(p.path, path)
	if err != nil || !filepath.IsLocal(relative) {
		return errSecondaryShard
	}
	root, err := os.OpenRoot(p.path)
	if err != nil {
		return err
	}
	defer root.Close()
	if info, err := root.Stat("."); err != nil || !os.SameFile(info, p.info) {
		return errSecondaryShard
	}
	parent, name := filepath.Dir(path), filepath.Base(path)
	dir, err := root.OpenRoot(filepath.Dir(relative))
	if err != nil {
		return err
	}
	defer dir.Close()
	before, err := dir.Lstat(name)
	if err != nil {
		return err
	}
	if !windowRegularFile(before) || before.Size() != size {
		return errSecondaryShard
	}
	f, err := dir.Open(name)
	if err != nil {
		return err
	}
	open, err := f.Stat()
	if err != nil || !os.SameFile(open, before) || !windowRegularFile(open) || open.Size() != size {
		f.Close()
		return errSecondaryShard
	}
	err = verify(f)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if remove && p.namespace != timelineNamespace {
		return p.writable()
	}
	if err = p.check(); err != nil {
		return err
	}
	if err = updateapply.CheckPath(path); err != nil {
		return err
	}
	current, err := os.Stat(parent)
	if err != nil {
		return err
	}
	if pinned, err := dir.Stat("."); err != nil || !os.SameFile(pinned, current) {
		return errSecondaryShard
	}
	if after, err := dir.Lstat(name); err != nil || !os.SameFile(after, open) || !windowRegularFile(after) || after.Size() != size {
		return errSecondaryShard
	}
	if err = ctx.Err(); err != nil || !remove {
		return err
	}
	if err = dir.Remove(name); err != nil {
		return err
	}
	p.app.accountReleased(size)
	return syncDirectory(parent)
}
