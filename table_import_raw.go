package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	import079Raw uint16 = 1 << iota
	import079TX
	import079Spend
	import079Value
	import079Script
	import079Witness
	import079Seen
)

type import079Body struct {
	Digest [32]byte
	Offset int64
	File   uint32
	Size   uint32
	Count  uint32
	Kind   byte
}

const (
	import079V3 byte = 1 + iota
	import079V2
	import079Decoded
	import079Standalone
)

func (j *import079Job) registerBody(n int64, p import079Body) error {
	if n < 0 || n >= int64(len(j.bodies)) || p.Size < 81 || p.Size > rawSegmentBlockBytes {
		return errors.New("body outside the header or byte bounds")
	}
	old := j.bodies[n]
	if old.Kind != 0 {
		if p.Digest != old.Digest || p.Size != old.Size || p.Count != 0 && old.Count != 0 && p.Count != old.Count {
			return fmt.Errorf("conflicting raw evidence at height %d", n)
		}
		if old.Count == 0 {
			j.bodies[n].Count = p.Count
		}
		return nil
	}
	j.bodies[n] = p
	j.flags[n] |= import079Raw
	j.report.Raw++
	j.report.RawBytes += int64(p.Size)
	return nil
}
func (j *import079Job) scanCatalog(root string, visit func(rawSegmentInventoryRow) error) error {
	dir := rawSegmentDir(root)
	files, e := os.ReadDir(dir)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	state, e := readRawSegmentPrunes(j.ctx, root)
	if e != nil {
		return e
	}
	pruned := map[rawSegmentLocation]bool{}
	for _, p := range state.Locations {
		pruned[p] = true
	}
	var zero [rawSegmentMapBytes]byte
	for _, entry := range files {
		name := entry.Name()
		if !strings.HasPrefix(name, "catalog") || !strings.HasSuffix(name, ".dat") {
			continue
		}
		var part int64
		if _, e = fmt.Sscanf(name, "catalog%d.dat", &part); e != nil || part < 0 || part > int64(len(j.head)/80)/rawSegmentMapRows || name != fmt.Sprintf("catalog%08d.dat", part) {
			return fmt.Errorf("invalid Raw catalog %s", name)
		}
		d, err := import079Read(filepath.Join(dir, name), rawSegmentMapRows*rawSegmentMapBytes)
		if err != nil {
			return err
		}
		if len(d)%rawSegmentMapBytes != 0 {
			return fmt.Errorf("torn Raw catalog %s", name)
		}
		for i := 0; i < len(d); i += rawSegmentMapBytes {
			n := part*rawSegmentMapRows + int64(i/rawSegmentMapBytes)
			if i%(256*rawSegmentMapBytes) == 0 {
				if e = j.event("Check raw catalog", "Height and header identity", n, int64(len(j.flags))); e != nil {
					return e
				}
			}
			b := d[i : i+rawSegmentMapBytes]
			if bytes.Equal(b, zero[:]) {
				continue
			}
			row, ok := decodeRawBodyCatalog(b)
			if !ok || row.Height != n {
				return fmt.Errorf("corrupt Raw catalog at block %d", n)
			}
			if pruned[row.Location] {
				continue
			}
			if e = j.anchor(n, row.Hash); e != nil {
				return e
			}
			if e = visit(row); e != nil {
				return e
			}
		}
	}
	return nil
}
func (j *import079Job) inventoryRaw() error {
	j.bodies = make([]import079Body, len(j.flags))
	j.legacy = map[int64]string{}
	register := func(row rawSegmentInventoryRow) error {
		p := import079Body{Kind: import079V3, Offset: row.Location.Offset, File: row.Location.File, Count: uint32(row.Count), Size: uint32(row.Bytes)}
		if _, e := hex.Decode(p.Digest[:], []byte(row.SHA256)); e != nil {
			return e
		}
		return j.registerBody(row.Height, p)
	}
	if e := j.scanCatalog(j.source, register); e != nil {
		return e
	}
	// Old profiles may also have sparse hash-only retained bodies. Resolve
	// those by the checked header, never by inferring a missing height.
	var byHash map[[32]byte]int64
	locate := func(id string) (int64, error) {
		if byHash == nil {
			byHash = make(map[[32]byte]int64, len(j.flags))
			for i := range j.flags {
				if i%2048 == 0 && j.ctx.Err() != nil {
					return -1, j.ctx.Err()
				}
				byHash[hash256(j.head[i*80:(i+1)*80])] = int64(i)
			}
		}
		key, e := displayHashRaw(id)
		if e != nil {
			return -1, e
		}
		n, ok := byHash[key]
		if !ok {
			return -1, fmt.Errorf("retained source is outside the selected header chain")
		}
		return n, nil
	}
	dir := rawSegmentDir(j.source)
	files, e := os.ReadDir(dir)
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	for _, f := range files {
		name := f.Name()
		if !strings.HasPrefix(name, "hash") || !strings.HasSuffix(name, ".dat") {
			continue
		}
		b, err := import079Read(filepath.Join(dir, name), 32<<20)
		if err != nil {
			return err
		}
		if len(b)%rawSegmentMapBytes != 0 {
			return fmt.Errorf("incomplete Raw hash record in %s", name)
		}
		for i := 0; i < len(b); i += rawSegmentMapBytes {
			row, ok := decodeRawBodyCatalog(b[i : i+rawSegmentMapBytes])
			if !ok || "hash"+row.Hash[62:]+".dat" != name {
				return fmt.Errorf("invalid Raw hash record in %s", name)
			}
			if row.Height >= 0 && row.Height < int64(len(j.flags)) && j.flags[row.Height]&import079Raw != 0 {
				continue
			}
			if row.Height < 0 {
				row.Height, e = locate(row.Hash)
				if e != nil {
					return e
				}
			}
			if e = j.anchor(row.Height, row.Hash); e != nil {
				return e
			}
			removed, err := rawSegmentPruned(j.ctx, j.source, row.Location)
			if err != nil {
				return err
			}
			if removed {
				continue
			}
			if e = register(row); e != nil {
				return e
			}
		}
	}
	// Receipt-bearing v2 objects and older explicitly saved sources can be
	// present without a sequential Blocks head.
	for _, rel := range []string{"blocks/bodies-v2", "sources"} {
		base := filepath.Join(j.source, "indexes", filepath.FromSlash(rel))
		if _, e = os.Stat(base); os.IsNotExist(e) {
			continue
		} else if e != nil {
			return e
		}
		e = import079CheckTree(j.ctx, base, func(path string, st os.FileInfo) error {
			if !strings.HasSuffix(path, ".block") {
				return nil
			}
			id := strings.TrimSuffix(filepath.Base(path), ".block")
			if !validHash(id) {
				return fmt.Errorf("invalid retained filename %q", path)
			}
			n, err := locate(id)
			if err != nil {
				return err
			}
			full := filepath.Join(base, path)
			if rel == "blocks/bodies-v2" {
				expected, err := indexedRawBodyPath(j.source, id)
				if err != nil || expected != full {
					return errors.New("invalid retained body path")
				}
				var inv indexedRawInventory
				err = import079JSON(full+".receipt.json", 8192, &inv)
				if err == nil {
					if inv.Schema != 2 || inv.Hash != id || inv.Height >= 0 && inv.Height != n || inv.Body == nil || inv.Body.Segment != nil || inv.Body.Bytes != int(st.Size()) || !validHash(inv.Body.SHA256) {
						return errors.New("invalid v2 inventory")
					}
					h, _ := j.header(n)
					if inv.Body.Header != hex.EncodeToString(h) {
						return fmt.Errorf("v2 header mismatch at %d", n)
					}
					return j.addReceipt(n, inv.Body, 0)
				}
				if !os.IsNotExist(err) {
					return err
				}
			} else if path != id+".block" {
				return fmt.Errorf("unexpected source path")
			}
			raw, err := import079Read(full, rawSegmentBlockBytes)
			if err != nil {
				return err
			}
			if j.bodies[n].Kind == 0 {
				j.legacy[n] = full
			}
			return j.registerBody(n, import079Body{Kind: import079Standalone, Size: uint32(len(raw)), Digest: sha256.Sum256(raw)})
		})
		if e != nil {
			return e
		}
	}
	// Check the sequential receipts independently of the rebuildable catalog.
	if e = j.walkBatches("blocks", func(b indexBatch) error {
		cp, v := b.Checkpoint, b.Bitcoin
		if v == nil {
			return fmt.Errorf("empty Blocks record")
		}
		if v.BodySchema == 0 {
			h, _ := j.header(cp.Height)
			data, err := serializeIndexedBlock(h, v.Transactions)
			if err != nil {
				return err
			}
			if j.bodies[cp.Height].Kind == 0 {
				j.legacy[cp.Height] = cp.Commitment
			}
			return j.registerBody(cp.Height, import079Body{Kind: import079Decoded, Size: uint32(len(data)), Digest: sha256.Sum256(data), Count: uint32(len(v.Transactions))})
		}
		if v.RawBody == nil {
			return fmt.Errorf("missing raw block receipt at %d", cp.Height)
		}
		if v.RawBody.Segment != nil {
			removed, err := rawSegmentPruned(j.ctx, j.source, *v.RawBody.Segment)
			if err != nil {
				return err
			}
			if removed {
				return nil
			}
		}
		return j.addReceipt(cp.Height, v.RawBody, v.TransactionCount)
	}); e != nil {
		return e
	}
	for i, v := range j.bodies {
		if v.Kind == 0 {
			continue
		}
		n := int64(i)
		rs := j.report.Ranges
		if len(rs) > 0 && rs[len(rs)-1].To == n-1 {
			rs[len(rs)-1].To = n
		} else {
			j.report.Ranges = append(rs, import079Range{n, n})
		}
	}
	return nil
}
func (j *import079Job) addReceipt(n int64, r *indexedRawBody, tx uint64) error {
	if r == nil || !validHash(r.SHA256) || r.Bytes < 81 || r.Bytes > rawSegmentBlockBytes || tx > 100000 {
		return fmt.Errorf("invalid Raw receipt for %d", n)
	}
	p := import079Body{Kind: import079V2, Size: uint32(r.Bytes), Count: uint32(tx)}
	if r.Segment != nil {
		p.Kind = import079V3
		p.File = r.Segment.File
		p.Offset = r.Segment.Offset
	}
	if _, e := hex.Decode(p.Digest[:], []byte(r.SHA256)); e != nil {
		return e
	}
	return j.registerBody(n, p)
}
func (j *import079Job) readSourceRaw(t blockTarget, p import079Body) ([]byte, blockView, error) {
	if p.Kind == import079Standalone || p.Kind == import079Decoded {
		var raw []byte
		var err error
		if p.Kind == import079Decoded {
			s, e := j.store("blocks")
			if e != nil || s == nil {
				return nil, blockView{}, errors.New("missing legacy store")
			}
			b, e := j.batch(s, j.legacy[t.Height])
			if e != nil {
				return nil, blockView{}, e
			}
			raw, err = serializeIndexedBlock(t.ExpectedHeader, b.Bitcoin.Transactions)
		} else {
			raw, err = import079Read(j.legacy[t.Height], rawSegmentBlockBytes)
		}
		if err != nil {
			return nil, blockView{}, err
		}
		if uint32(len(raw)) != p.Size || sha256.Sum256(raw) != p.Digest {
			return nil, blockView{}, errors.New("body changed after review")
		}
		v, e := parseBlockAtTarget(t, raw, "Offline import", false)
		return raw, v, e
	}
	r := &indexedRawBody{Bytes: int(p.Size), SHA256: hex.EncodeToString(p.Digest[:]), Header: hex.EncodeToString(t.ExpectedHeader), transactionCount: uint64(p.Count)}
	if p.Kind == import079V3 {
		r.Format = "gateway-segment-v3"
		r.Segment = &rawSegmentLocation{File: p.File, Offset: p.Offset}
	}
	return readIndexedRawBody(j.source, t, r)
}
func (j *import079Job) convertRaw() error {
	// An interrupted stage may already have valid records. Compare them
	// against source and fail closed on damage instead of auto-repairing.
	check := func() error {
		return j.scanCatalog(j.root, func(row rawSegmentInventoryRow) error {
			old := j.bodies[row.Height]
			if old.Kind == 0 || row.SHA256 != hex.EncodeToString(old.Digest[:]) || row.Bytes != int64(old.Size) || (old.Count != 0 && uint64(old.Count) != row.Count) {
				return fmt.Errorf("unexpected destination bytes at block %d", row.Height)
			}
			j.flags[row.Height] |= import079Seen
			return nil
		})
	}
	if err := check(); err != nil {
		return err
	}
	done := int64(0)
	for i, p := range j.bodies {
		if p.Kind == 0 {
			continue
		}
		if e := j.event("Verify and save Raw Blocks", fmt.Sprintf("Block %d", i), done, j.report.Raw); e != nil {
			return e
		}
		if !j.compare && done%8 == 0 {
			if e := j.space(); e != nil {
				return e
			}
		}
		t, _ := j.target(int64(i))
		raw, v, e := j.readSourceRaw(t, p)
		if e != nil {
			return fmt.Errorf("source block %d: %w", i, e)
		}
		if j.flags[i]&import079Seen == 0 {
			if j.compare {
				return fmt.Errorf("missing destination block %d", i)
			}
			if _, e = retainVerifiedRawBlock(j.ctx, j.root, v, j.guard); e != nil {
				return fmt.Errorf("write block %d: %w", i, e)
			}
		}
		r, e := rawSegmentReceiptAt(j.ctx, j.root, t)
		if e != nil || r == nil {
			return fmt.Errorf("missing durable receipt for block %d", i)
		}
		copy, verified, e := readRawSegment(j.root, t, r)
		if e != nil || !bytes.Equal(raw, copy) || verified.TransactionCount != v.TransactionCount {
			return fmt.Errorf("independent readback failed at height %d", i)
		}
		done++
	}
	if done != j.report.Raw {
		return errors.New("incomplete Raw membership")
	}
	if err := check(); err != nil {
		return err
	}
	for i, f := range j.flags {
		if f&import079Raw != 0 && f&import079Seen == 0 {
			return fmt.Errorf("absent Raw catalog row %d", i)
		}
	}
	return j.event("Verify and save Raw Blocks", "Compared byte for byte", done, j.report.Raw)
}
