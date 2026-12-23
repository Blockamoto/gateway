package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"./internal/updateapply"
)

// Permanent expansion references the archive itself. A rolling range is
// self-contained in its committed Table objects. These two representations
// purposely use different field masks. Neither repeats its Bitcoin bytes.
func (s *bitcoinFieldSet) encodeFullColumns() ([]byte, error) {
	data := s.columnReceipt()
	if s.meta.Fields.has("expanded") {
		if len(s.columnDigests) != len(s.headers)*sha256.Size {
			return nil, errTableSegmentDamage
		}
		digest := sha256.Sum256(s.columnDigests)
		return append(data, digest[:]...), nil
	}
	for _, h := range s.headers {
		if h.Length < 81 || uint64(h.BodyStart)+uint64(h.Length) > uint64(len(s.blobs)) {
			return nil, errTableSegmentDamage
		}
		src := s.blobs[h.BodyStart : h.BodyStart+h.Length]
		ordered, err := expandedWire(src, s.meta.Fields, false)
		if err != nil {
			return nil, err
		}
		back, err := expandedWire(ordered, s.meta.Fields, true)
		if err != nil || !bytes.Equal(src, back) {
			return nil, errExpansion
		}
		data = binary.LittleEndian.AppendUint32(data, h.Length)
		data = append(data, ordered...)
	}
	if len(data) > bitcoinFieldMaxBytes {
		return nil, errBitcoinFieldSize
	}
	return data, nil
}

func (p tableStorePin) openFullColumns(ctx context.Context, s *bitcoinFieldSet, b []byte) (*bitcoinFieldSet, error) {
	headers := s.headers
	s.headers = nil
	for j, h := range headers {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		target := columnTarget(s.meta.From+int64(j), h.Header[:])
		var view blockView
		var err error
		if s.meta.Fields.has("expanded") {
			receipt, e := rawBodyCatalogReceipt(ctx, p.app.dataDir, target)
			if e != nil || receipt == nil {
				return nil, fmt.Errorf("expanded block %d is unavailable. Restore the full block before rechecking", target.Height)
			}
			_, view, err = readRawSegment(p.app.dataDir, target, receipt)
		} else {
			if len(b) < 4 {
				return nil, errTableSegmentDamage
			}
			n := int(binary.LittleEndian.Uint32(b))
			b = b[4:]
			if n < 81 || n > len(b) || n > rawSegmentBlockBytes {
				return nil, errTableSegmentDamage
			}
			raw, e := expandedWire(b[:n], s.meta.Fields, true)
			if e != nil {
				return nil, e
			}
			b = b[n:]
			view, err = parseBlockAtTarget(target, raw, "Table expanded block", false)
		}
		if err != nil {
			return nil, err
		}
		h.Start = s.cursor()
		s.headers = append(s.headers, h)
		if err = s.addBody(ctx, &view); err != nil {
			return nil, err
		}
		if s.size() > bitcoinFieldMaxBytes {
			return nil, errBitcoinFieldSize
		}
	}
	if s.meta.Fields.has("expanded") {
		digest := sha256.Sum256(s.columnDigests)
		if !bytes.Equal(b, digest[:]) {
			return nil, errTableSegmentDamage
		}
	} else if len(b) != 0 {
		return nil, errTableSegmentDamage
	}
	return s, nil
}

func columnTarget(h int64, header []byte) blockTarget {
	hash := hash256(header)
	return blockTarget{Height: h, HashDisplay: reverseHex(hash[:]), HashRaw: hash, ExpectedHeader: header, LocalHeader: true, LocatorPeer: "local headers", ChainAuthority: "bod_headers"}
}

func sameLogicalRaw(stored, logical []byte) bool {
	if len(stored) < rawSegmentFrameBytes {
		return false
	}
	b, err := logicalRaw(stored[:rawSegmentFrameBytes], stored[rawSegmentFrameBytes:])
	return err == nil && bytes.Equal(b, logical)
}

// A full block never needs a separate ordinal directory. The frame mask
// occupies four bytes of the existing version tag. The catalogue, physical
// extents, receipts, inventory and logical block digests remain unchanged.
func payloadMask(f bitcoinFields) bitcoinFields {
	m := f &^ (2 | 1<<30)
	// No byte lane for a digest or an offset. Those require their own
	// calculated result. TX count is already at the head of every body.
	m &^= (1<<10 | 1<<17 | 1<<18 | 3<<28)
	if m == 1 {
		return 0
	}
	return m
}

// Treat the approved range as an optional layout hint during capture.
// Physical placement grants no checked coverage. Only a verified field
// receipt on the selected chain can mark a height complete.
func (v *fieldRunView) captureColumns(height int64) bitcoinFields {
	if v == nil || !v.active() || height < 0 {
		return 0
	}
	var layout bitcoinFields
	for _, t := range v.Tracks {
		if t.State == "complete" || t.State == "error" || t.State == "stopped" || t.Keep != 0 || t.Formula != "" ||
			height < t.From || !t.Follow && height > t.To || !slices.Contains(t.Fields, "expanded") {
			continue
		}
		layout |= columnMask(t.ID)
	}
	return payloadMask(layout)
}

func (p tableStorePin) reflowBlocks(ctx context.Context, from, to int64, mask bitcoinFields, remove bool) error {
	return p.reflowRange(ctx, from, to, mask, remove, false)
}

type reflowTarget struct {
	height int64
	digest [sha256.Size]byte
}

func (p tableStorePin) reflowRange(ctx context.Context, from, to int64, mask bitcoinFields, remove, locked bool) error {
	change := payloadMask(mask)
	if change == 0 {
		return nil
	}
	if from < 0 || to < from {
		return errExpansion
	}
	root := p.app.dataDir
	// A bounded Table chunk can touch more than one archive file. Only
	// rewrite a file when the requested physical selection actually differs.
	// Select published offsets, not every physical occurrence of a height.
	// A cancelled append can leave another, unpublished copy in this file.
	files := map[uint32]map[int64]reflowTarget{}
	for h := from; h <= to; h++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		at := p.app.blockHashTarget
		if locked {
			at = p.app.blockHashTargetLocked
		}
		t, e := at(h)
		if e != nil || !t.LocalHeader {
			return fmt.Errorf("missing checked header at block %d", h)
		}
		row, ok, e := rawBodyCatalogRow(ctx, root, t)
		if e != nil {
			return e
		}
		if !ok {
			return fmt.Errorf("missing local block %d for expansion", h)
		}
		selected := files[row.Location.File]
		if selected == nil {
			path := rawSegmentPath(root, row.Location.File)
			if e = updateapply.CheckPath(path); e != nil {
				return e
			}
			f, e := os.Open(path)
			if e != nil {
				return e
			}
			var head [rawSegmentFrameBytes]byte
			_, e = f.ReadAt(head[:], row.Location.Offset)
			f.Close()
			old, ok := rawFrameMask(head[:])
			if e != nil || !ok || !rawSegmentFrameMatches(head[:], t, &indexedRawBody{Bytes: int(row.Bytes)}) {
				return errExpansion
			}
			if nextPayloadMask(old, change, remove) == old {
				continue
			}
			selected = make(map[int64]reflowTarget)
			files[row.Location.File] = selected
		}
		target := reflowTarget{height: h}
		if _, duplicate := selected[row.Location.Offset]; duplicate {
			return errExpansion
		}
		if n, err := hex.Decode(target.digest[:], []byte(row.SHA256)); err != nil || n != sha256.Size {
			return errExpansion
		}
		selected[row.Location.Offset] = target
	}
	for id, selected := range files {
		if err := p.reflowFile(ctx, id, selected, to, change, remove, locked); err != nil {
			return err
		}
	}
	return nil
}
func nextPayloadMask(old, change bitcoinFields, remove bool) bitcoinFields {
	if !remove {
		return old | change
	}
	return payloadMask(old &^ (change &^ 1))
}

// Reordering the whole file for each scheduler slice can cost far more
// than reading the blocks. When a file already needs rewriting, lay out
// later published blocks of the same plan too. As with captureColumns,
// this never publishes field coverage. Missing evidence skips the hint.
type reflowHints struct {
	app            *app
	file           uint32
	after, through int64
	pruned         map[rawSegmentLocation]bool
	base           int64
	pages          int
	catalog, heads []byte
	catalogWidth   int64
}

func newReflowHints(ctx context.Context, a *app, id uint32, after, through int64) reflowHints {
	p, err := readRawSegmentPrunes(ctx, a.dataDir)
	if err != nil {
		return reflowHints{}
	}
	w := reflowHints{app: a, file: id, after: after, through: through, base: -1}
	if len(p.Locations) != 0 {
		w.pruned = make(map[rawSegmentLocation]bool)
		for _, loc := range p.Locations {
			if loc.File == id {
				w.pruned[loc] = true
			}
		}
	}
	return w
}

func (w *reflowHints) digest(h, offset int64, frame []byte, n int) string {
	if w.app == nil || h <= w.after || h > w.through || w.pruned[rawSegmentLocation{File: w.file, Offset: offset}] {
		return ""
	}
	base := h / rawSegmentMapRows * rawSegmentMapRows
	if w.base != base {
		// Sparse, out-of-order files must not cause unbounded read-ahead.
		// Stop this optional pass after one segment's worth of catalog reads.
		if w.pages >= int(rawSegmentBytes)/(rawSegmentMapRows*rawLegacyMapBytes) {
			return ""
		}
		w.pages++
		// One bounded directory and selected-header read per page. Do not
		// hold the header lock while transforming or writing the segment.
		w.base, w.heads = base, nil
		path := rawBodyCatalogHeightPath(w.app.dataDir, h)
		w.catalogWidth = int64(rawMapWidth(path))
		w.catalog, _ = recipeStoreReadBounded(path, rawSegmentMapRows*w.catalogWidth)
		w.app.headerChainMu.RLock()
		lookup, err := w.app.openBlockHashesLocked()
		if err == nil {
			if lookup.headerCount > base {
				b := make([]byte, 80*min(rawSegmentMapRows, lookup.headerCount-base))
				if _, err = lookup.headers.ReadAt(b, base*80); err == nil {
					w.heads = b
				}
			}
			lookup.close()
		}
		w.app.headerChainMu.RUnlock()
	}
	index := h - base
	if (index+1)*80 > int64(len(w.heads)) || (index+1)*w.catalogWidth > int64(len(w.catalog)) {
		return ""
	}
	row, ok := decodeRawBodyCatalog(w.catalog[index*w.catalogWidth : (index+1)*w.catalogWidth])
	if !ok || row.Height != h || row.Location.File != w.file || row.Location.Offset != offset || row.Bytes != int64(n) {
		return ""
	}
	hash := hash256(w.heads[index*80 : (index+1)*80])
	if !bytes.Equal(hash[:], frame[20:]) || row.Hash != reverseHex(hash[:]) {
		return ""
	}
	return row.SHA256
}

// Construct and verify a replacement without the writer mutex. Capture
// can continue. At commit recheck the pinned folder and original object
// under the same guards used for raw publication and deletion.
func (p tableStorePin) reflowFile(ctx context.Context, id uint32, selected map[int64]reflowTarget, to int64, change bitcoinFields, remove bool, underLock bool) error {
	path := rawSegmentPath(p.app.dataDir, id)
	if err := updateapply.CheckPath(path); err != nil {
		return err
	}
	release, err := reserveRawReflow(path)
	if err != nil {
		return err
	}
	defer release()
	if err = ctx.Err(); err != nil {
		return err
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Size() > rawSegmentBytes || st.Size() < rawSegmentFrameBytes+81 {
		return errExpansion
	}
	if err = p.checkSpace(filepath.Dir(path), st.Size()); err != nil {
		return err
	}
	ticket, err := p.app.reserveIndex(ctx, p.path, st.Size(), 0)
	if err != nil {
		return err
	}
	defer ticket.finish(0)
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	content, err := io.ReadAll(io.LimitReader(file, st.Size()+1))
	file.Close()
	if err != nil {
		return err
	}
	if int64(len(content)) != st.Size() {
		return fmt.Errorf("Raw archive size changed unexpectedly during expansion. Check the source before continuing")
	}
	oldSum := sha256.Sum256(content)
	plan, _ := ctx.Value(fieldWorkKey{}).(fieldWorkBoundary)
	var hints reflowHints
	if !remove && !underLock && plan.layoutThrough > to {
		hints = newReflowHints(ctx, p.app, id, to, plan.layoutThrough)
	}
	changed := false
	for at := 0; at < len(content); {
		if err = ctx.Err(); err != nil {
			return err
		}
		if len(content)-at < rawSegmentFrameBytes {
			return errExpansion
		}
		offset := int64(at)
		frame := content[at : at+rawSegmentFrameBytes]
		prev, ok := rawFrameMask(frame)
		n := int(binary.LittleEndian.Uint32(frame[8:]))
		h := int64(binary.LittleEndian.Uint64(frame[12:]))
		at += rawSegmentFrameBytes
		if !ok || n < 81 || n > rawSegmentBlockBytes || n > len(content)-at {
			return errExpansion
		}
		body := content[at : at+n : at+n]
		at += n
		wanted, required := selected[offset]
		if required {
			delete(selected, offset)
			if h != wanted.height && h != -1 {
				return errExpansion
			}
		}
		next := nextPayloadMask(prev, change, remove)
		if next == prev {
			continue
		}
		if !required {
			expected := hints.digest(h, offset, frame, n)
			if expected == "" {
				continue
			}
			if n, err := hex.Decode(wanted.digest[:], []byte(expected)); err != nil || n != sha256.Size {
				return errExpansion
			}
		}
		raw, e := logicalRaw(frame, body)
		if e != nil {
			return e
		}
		hash := hash256(raw[:80])
		if !bytes.Equal(hash[:], frame[20:]) || sha256.Sum256(raw) != wanted.digest {
			return errExpansion
		}
		// Check both directions before releasing the prior representation.
		if next == 0 {
			copy(frame, rawSegmentMagic[:])
			copy(body, raw)
		} else {
			moved, e := expandedWire(raw, next, false)
			if e != nil {
				return e
			}
			back, e := expandedWire(moved, next, true)
			if e != nil || !bytes.Equal(raw, back) {
				return errExpansion
			}
			copy(frame[:4], columnFrameMagic)
			binary.LittleEndian.PutUint32(frame[4:], uint32(next))
			copy(body, moved)
		}
		changed = true
	}
	if len(selected) != 0 {
		return errExpansion
	}
	if !changed {
		return nil
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".expand-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer func() { tmp.Close(); os.Remove(name) }()
	if _, err = tmp.Write(content); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if _, err = tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	digest := sha256.New()
	if _, err = io.Copy(digest, tmp); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if sha256.Sum256(content) != [32]byte(digest.Sum(nil)) {
		return errExpansion
	}
	if !underLock {
		gatewayIndexFolderMu.RLock()
		defer gatewayIndexFolderMu.RUnlock()
	}
	if err = p.writable(); err != nil {
		return err
	}
	rawSegmentMu.Lock()
	defer rawSegmentMu.Unlock()
	rawSegmentSnapshotMu.Lock()
	defer rawSegmentSnapshotMu.Unlock()
	now, err := os.Stat(path)
	if err != nil || !os.SameFile(st, now) || st.Size() != now.Size() || !st.ModTime().Equal(now.ModTime()) {
		return fmt.Errorf("Raw archive changed unexpectedly during expansion. Check the source before continuing")
	}
	current, err := os.Open(path)
	if err != nil {
		return err
	}
	digest.Reset()
	_, err = io.Copy(digest, current)
	current.Close()
	if err != nil {
		return err
	}
	if [32]byte(digest.Sum(nil)) != oldSum {
		return errExpansion
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = replaceLocatorFile(name, path); err != nil {
		return err
	}
	return syncDirectory(dir)
}
