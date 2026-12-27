package main

// A second Gateway profile is a private block provider only. Never open the
// source as an app, run profile migrations or give its root to a writer.
// Receipts are consumed in memory, never published as owned Raw coverage.
import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"./internal/updateapply"
)

const gatewaySourceKey = "gateway-readonly"

var errGatewaySource = errors.New("read-only Gateway source")

func (a *app) gatewaySourceRoot() string {
	a.settingsMu.RLock()
	defer a.settingsMu.RUnlock()
	return a.settings.GatewaySourceDir
}

func gatewaySourceOverlap(root, other string) bool {
	if root == "" || other == "" {
		return false
	}
	for _, pair := range [][2]string{{root, other}, {other, root}} {
		rel, e := filepath.Rel(pair[0], pair[1])
		if e == nil && (rel == "." || filepath.IsLocal(rel)) {
			return true
		}
	}
	return false
}

func gatewaySourceLocal(root string) bool {
	return filepath.IsAbs(root) && !strings.HasPrefix(root, `\\`) && !strings.HasPrefix(root, "//") && filepath.Dir(root) != root
}

func (a *app) checkGatewaySourceSetting(r *http.Request, s *appSettings, old appSettings) error {
	root := strings.TrimSpace(s.GatewaySourceDir)
	if root == old.GatewaySourceDir && s.ArchiveDir == old.ArchiveDir {
		s.GatewaySourceDir = root
		return nil
	}
	if root != old.GatewaySourceDir {
		if tableMobileBuild != "" || !safeLocalRequest(r) {
			return fmt.Errorf("change the Gateway source on this desktop")
		}
		if f := a.fieldRun.snapshot(); f != nil && f.active() || a.rawRange.snapshot().active() {
			return fmt.Errorf("pause indexing before changing the Gateway source")
		}
	}
	if root == "" {
		s.GatewaySourceDir = ""
		return nil // Detaching must work with the source drive disconnected.
	}
	if !gatewaySourceLocal(root) {
		return fmt.Errorf("choose an absolute local path to an earlier Gateway Data folder")
	}
	root = filepath.Clean(root)
	if err := updateapply.CheckPath(root); err != nil {
		return err
	}
	// Accept a portable release folder, its profile, or its segments-v3 folder.
	parent := filepath.Dir(filepath.Dir(filepath.Dir(root)))
	if strings.EqualFold(rawSegmentDir(parent), root) {
		root = parent
	} else if _, err := os.Lstat(rawSegmentDir(root)); os.IsNotExist(err) {
		if _, e := os.Lstat(filepath.Join(root, "Gateway Data")); e == nil {
			root = filepath.Join(root, "Gateway Data")
		}
	}
	index, err := gatewayIndexRoot(a.dataDir)
	if err != nil {
		return err
	}
	if !gatewaySourceLocal(root) || gatewaySourceOverlap(root, a.dataDir) || gatewaySourceOverlap(root, index) || gatewaySourceOverlap(root, s.ArchiveDir) {
		return fmt.Errorf("choose a separate Gateway profile outside this client's data, index and writable archive folders")
	}
	if root != old.GatewaySourceDir {
		if _, err := inspectGatewaySource(r.Context(), root, true); err != nil {
			return fmt.Errorf("%w: %w", errGatewaySource, err)
		}
	}
	s.GatewaySourceDir = root
	return nil
}

// A true gap (including a pruned row or a different branch) leaves the user's
// existing peer policy in force. A disconnected drive, broken row or rejected
// body must not silently turn a local build into a large network download.
func gatewaySourceReceipt(ctx context.Context, root string, t blockTarget) (*indexedRawBody, error) {
	if root == "" {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !gatewaySourceLocal(root) || !validHash(t.HashDisplay) || t.Height < -1 {
		return nil, fmt.Errorf("invalid source or block target")
	}
	if t.Height < 0 || len(t.ExpectedHeader) != 80 {
		if err := checkGatewaySourceDir(root); err != nil {
			return nil, err
		}
		return rawBodyCatalogReceipt(ctx, root, t)
	}
	path := rawBodyCatalogHeightPath(root, t.Height)
	if err := updateapply.CheckPath(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, checkGatewaySourceDir(root)
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	width := rawMapWidth(path)
	var slot [rawLegacyMapBytes]byte
	n, err := f.ReadAt(slot[:width], t.Height%rawSegmentMapRows*int64(width))
	if err == io.EOF && n == 0 {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("incomplete catalog at height %d: %w", t.Height, err)
	}
	if slot == [rawLegacyMapBytes]byte{} {
		return nil, nil
	}
	row, ok := decodeRawBodyCatalog(slot[:width])
	if !ok || row.Height != t.Height {
		return nil, fmt.Errorf("invalid catalog entry at height %d", t.Height)
	}
	if row.Hash != t.HashDisplay {
		return nil, nil
	}
	if deleted, err := rawSegmentPruned(ctx, root, row.Location); err != nil || deleted {
		return nil, err
	}
	return row.receipt(t.ExpectedHeader), nil
}

func checkGatewaySourceDir(root string) error {
	dir := rawSegmentDir(root)
	if err := updateapply.CheckPath(dir); err != nil {
		return err
	}
	if st, e := os.Stat(dir); e != nil || !st.IsDir() {
		return fmt.Errorf("block folder unavailable. Reconnect the drive or disconnect the source in Settings")
	}
	return nil
}

func (a *app) gatewaySourceBlock(ctx context.Context, t blockTarget) ([]byte, blockView, error) {
	root := a.gatewaySourceRoot()
	if root == "" {
		return nil, blockView{}, nil
	}
	receipt, e := gatewaySourceReceipt(ctx, root, t)
	if e == nil && receipt == nil {
		return nil, blockView{}, nil
	}
	if e == nil {
		var raw []byte
		var v blockView
		raw, v, e = readRawSegment(root, t, receipt)
		if e == nil {
			if root != a.gatewaySourceRoot() {
				return nil, blockView{}, fmt.Errorf("%w changed during read", errGatewaySource)
			}
			v.SourcePeer = "Gateway archive (read-only)"
			v.SourceNetwork = gatewaySourceKey
			v.CacheVisibility = "private"
			return raw, v, ctx.Err()
		}
	}
	return nil, blockView{}, fmt.Errorf("%w at height %d: %w", errGatewaySource, t.Height, e)
}

type gatewaySourceStatus struct {
	Connected bool          `json:"connected"`
	Count     int64         `json:"count"`
	Bytes     int64         `json:"bytes"`
	Ranges    []bitcoinSpan `json:"ranges"`
	Truncated bool          `json:"truncated,omitempty"`
}

// This is an estimate for Start review, never verification or deletion
// authority. Scan only bounded height shards, not block bodies or hash shards.
func inspectGatewaySource(ctx context.Context, root string, probe bool) (gatewaySourceStatus, error) {
	return scanGatewaySource(ctx, root, probe, nil)
}

// For display, admit only catalog rows whose hash matches the selected header
// at that height. Settings can inspect a source before header sync starts.
func scanGatewaySource(ctx context.Context, root string, probe bool, selected *gatewaySelectedChain) (gatewaySourceStatus, error) {
	var out gatewaySourceStatus
	if root == "" {
		return out, nil
	}
	if !gatewaySourceLocal(root) {
		return out, fmt.Errorf("invalid source path")
	}
	if e := checkGatewaySourceDir(root); e != nil {
		return out, e
	}
	hp := filepath.Join(root, "headers", "headers.bin")
	if err := updateapply.CheckPath(hp); err != nil {
		return out, err
	}
	hf, e := os.Open(hp)
	if e != nil {
		return out, fmt.Errorf("choose a Gateway Data folder with mainnet headers and a block catalog")
	}
	defer hf.Close()
	var header [80]byte
	info, e := hf.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size()%80 != 0 {
		return out, fmt.Errorf("invalid Gateway header file")
	}
	if _, e = io.ReadFull(hf, header[:]); e != nil {
		return out, fmt.Errorf("incomplete Gateway header file")
	}
	genesis := hash256(header[:])
	if reverseHex(genesis[:]) != genesisHashDisplay {
		return out, fmt.Errorf("expected Bitcoin mainnet headers")
	}
	prune, e := readRawSegmentPrunes(ctx, root)
	if e != nil {
		return out, e
	}
	removed := make(map[rawSegmentLocation]bool, len(prune.Locations))
	for _, p := range prune.Locations {
		removed[p] = true
	}
	dir := rawSegmentDir(root)
	entries, complete, e := timelineDirectory(dir, 65536)
	if e != nil {
		return out, e
	}
	if !complete {
		return out, fmt.Errorf("source directory exceeds the inspection limit")
	}
	var shards []uint32
	for _, entry := range entries {
		if shard, ok := rawHeightShard(entry.Name()); ok {
			shards = append(shards, shard)
		}
	}
	if len(shards) > 1024 {
		return out, fmt.Errorf("source catalog exceeds the inspection limit")
	}
	sort.Slice(shards, func(i, j int) bool { return shards[i] < shards[j] })
	sizes := map[uint32]int64{}
	zero := make([]byte, rawLegacyMapBytes)
	for i, shard := range shards {
		if e := ctx.Err(); e != nil {
			return out, e
		}
		if i > 0 && shard == shards[i-1] {
			return out, fmt.Errorf("conflicting Gateway catalog shards")
		}
		base := int64(shard) * rawSegmentMapRows
		path := rawBodyCatalogHeightPath(root, base)
		width := rawMapWidth(path)
		data, err := recipeStoreReadBounded(path, int64(rawSegmentMapRows*width))
		if err != nil {
			return out, err
		}
		if len(data)%width != 0 {
			return out, fmt.Errorf("incomplete Gateway catalog shard %d", shard)
		}
		if selected != nil {
			if err := selected.load(base, len(data)/width); err != nil {
				return out, err
			}
		}
		for at := 0; at < len(data); at += width {
			slot := data[at : at+width]
			if bytes.Equal(slot, zero[:width]) {
				continue
			}
			row, ok := decodeRawBodyCatalog(slot)
			height := base + int64(at/width)
			if !ok || row.Height != height {
				return out, fmt.Errorf("invalid catalog entry at height %d", height)
			}
			if removed[row.Location] {
				continue
			}
			if selected != nil && !selected.matches(at/width, row.Hash) {
				continue
			}
			id := row.Location.File
			size, found := sizes[id]
			if !found {
				path := rawSegmentPath(root, id)
				if e := updateapply.CheckPath(path); e != nil {
					return out, e
				}
				st, err := os.Stat(path)
				if err != nil || !st.Mode().IsRegular() || st.Size() > rawSegmentBytes {
					return out, fmt.Errorf("unavailable or invalid block file %d", id)
				}
				size = st.Size()
				sizes[id] = size
			}
			if row.Location.Offset+rawSegmentFrameBytes+row.Bytes > size {
				return out, fmt.Errorf("truncated block at height %d", height)
			}
			if probe && out.Count == 0 {
				if _, e = hf.ReadAt(header[:], height*80); e != nil {
					return out, fmt.Errorf("source header unavailable at height %d", height)
				}
				h := hash256(header[:])
				if reverseHex(h[:]) != row.Hash {
					return out, fmt.Errorf("source header mismatch at height %d", height)
				}
				t := blockTarget{Height: height, HashRaw: h, HashDisplay: row.Hash, ExpectedHeader: header[:], LocalHeader: true}
				if _, _, e = readRawSegment(root, t, row.receipt(header[:])); e != nil {
					return out, fmt.Errorf("first source block failed verification: %w", e)
				}
			}
			out.Count++
			out.Bytes += row.Bytes
			if n := len(out.Ranges); n > 0 && out.Ranges[n-1].To+1 == height {
				out.Ranges[n-1].To = height
			} else if n < 4096 {
				out.Ranges = append(out.Ranges, bitcoinSpan{From: height, To: height})
			} else {
				out.Truncated = true
			}
		}
	}
	if out.Count == 0 && selected == nil {
		return out, fmt.Errorf("no retained Gateway blocks found in this profile")
	}
	out.Connected = true
	return out, nil
}

func (a *app) handleGatewaySource(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet || !safeLocalRequest(r) {
		http.Error(w, "local GET required", http.StatusForbidden)
		return
	}
	out, e := inspectGatewaySource(r.Context(), a.gatewaySourceRoot(), false)
	if e != nil {
		jsonError(w, http.StatusConflict, e)
		return
	}
	writeJSON(w, out)
}
