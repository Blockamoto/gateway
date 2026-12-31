package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"
)

// Stable logical names. No user label becomes a path or a storage key.
// Only an independent raw-body window uses the loose retirement path.
func (p tableStorePin) packedKeys(src secondarySource) bool {
	if p.legacyTransactions || p.app == nil || p.namespace != timelineNamespace {
		return false
	}
	if p.resultEdit != nil {
		return true
	}
	if src.Kind == "live" {
		p.live = true
		h, e := p.readHead(src.ID)
		return e == nil && (h.Window == nil || h.rangeColumns())
	}
	if src.Kind == "live-calculation" {
		if e := p.pinTransactions(); e != nil {
			return false
		}
		_, ok := p.book.resultAt("l/" + src.ID)
		return ok
	}
	return true
}
func (src secondarySource) indexPrefix() string {
	return "i/" + secondaryHash("source/1", genesisHashDisplay, src.Kind, src.ID) + "/"
}
func (m secondaryManifest) indexKey() string              { return m.Source.indexPrefix() + m.id() }
func (m secondaryManifest) shardKey(digest string) string { return "s/" + m.id() + "/" + digest }
func (m secondaryManifest) pageKey(hash string) string    { return "d/" + m.id() + "/" + hash }
func (p tableStorePin) keyHeight(m secondaryManifest) int64 {
	if p.resultEdit != nil {
		return p.resultEdit.height
	}
	if b, e := p.transactionBook(); e == nil {
		if i, ok := b.resultAt(m.indexKey()); ok {
			return b.Results[i].Height
		}
	}
	return 0
}
func (p tableStorePin) keyIDs(src secondarySource) ([]string, error) {
	b, e := p.transactionBook()
	if e != nil {
		return nil, e
	}
	prefix := src.indexPrefix()
	start, _ := b.resultAt(prefix)
	var ids []string
	for _, r := range b.Results[start:] {
		id, ok := strings.CutPrefix(r.Key, prefix)
		if !ok {
			break
		}
		if len(ids) >= secondaryMaxIndexes {
			return nil, errSecondaryShard
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// A damaged manifest still has an inspectable hash for explicit repair.
// Never resolve shard addresses from a damaged document.
func (p tableStorePin) indexRoot(key string) ([]byte, bool, error) {
	part, r, e := p.findResult(context.Background(), key)
	if e != nil {
		return nil, false, e
	}
	defer part.Close()
	if part.Size() > secondaryMaxManifest {
		return nil, false, errSecondaryShard
	}
	raw := make([]byte, part.Size())
	if _, e = io.ReadFull(part, raw); e != nil {
		return nil, false, e
	}
	return raw, recipeStoreHash(raw) != r.Hash, nil
}
func (m secondaryManifest) dropKeys(ctx context.Context, p tableStorePin, head bool) error {
	id := m.id()
	return p.removeResults(ctx, true, func(k string) bool {
		return head && k == m.indexKey() || strings.HasPrefix(k, "s/"+id+"/") || strings.HasPrefix(k, "d/"+id+"/")
	})
}

func (m secondaryManifest) saveKeyShard(ctx context.Context, p tableStorePin, part secondaryPart, entries []secondaryEntry) (secondaryShard, error) {
	if p.resultEdit == nil {
		return secondaryShard{}, errStateChanged
	}
	order, keyBytes, err := secondaryShardOrder(ctx, entries)
	if err != nil {
		return secondaryShard{}, err
	}
	binding := m.binding(part.Revision)
	// First pass measures the pages and authenticates each page. A second
	// pass streams the same data behind its directory without a scratch file
	// or a second full copy of the keys in memory.
	meta, err := encodeSecondaryPages(ctx, io.Discard, binding, entries, order, keyBytes)
	if err != nil {
		return secondaryShard{}, err
	}
	hash := sha256.Sum256(meta)
	shard := secondaryShard{Digest: hex.EncodeToString(hash[:]), Count: uint32(len(order)), Bytes: int64(len(meta) + 8*len(order) + keyBytes)}
	at := part.blocks.To
	if at == 0 && m.Source.Kind != "live" && m.Source.Kind != "segments" {
		at = p.resultEdit.height
	}
	err = p.stageResult(ctx, m.shardKey(shard.Digest), at, shard.Bytes, func(w io.Writer) error {
		if _, e := w.Write(meta); e != nil {
			return e
		}
		actual, e := encodeSecondaryPages(ctx, w, binding, entries, order, keyBytes)
		if e != nil {
			return e
		}
		if sha256.Sum256(actual) != hash {
			return errSecondaryShard
		}
		return nil
	})
	return shard, err
}

type keyStore struct {
	p tableStorePin
	m secondaryManifest
}

func (s keyStore) read(ctx context.Context, binding string, shard secondaryShard, visit func(*secondaryShardReader) error) error {
	file, _, e := s.p.findResult(ctx, s.m.shardKey(shard.Digest))
	if errors.Is(e, os.ErrNotExist) {
		return errSecondaryShard
	}
	if e != nil {
		return e
	}
	defer file.Close()
	if file.Size() != shard.Bytes {
		return errSecondaryShard
	}
	reader, e := openSecondaryShard(file, binding, shard)
	if e != nil {
		return e
	}
	return visit(reader)
}

func (m secondaryManifest) readPageBytes(pin tableStorePin, hash string) ([]byte, error) {
	if pin.packedKeys(m.Source) {
		return pin.resultBytes(m.pageKey(hash), secondaryCatalogueLimit)
	}
	return recipeStoreReadBounded(m.cataloguePath(pin, hash), secondaryCatalogueLimit)
}
