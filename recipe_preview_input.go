package main

import (
	"./internal/updateapply"
	"bufio"
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// These public mainnet wire bytes are the same independently parsed fixtures
// used by the production parser tests. Selecting a sample is explicit; it is
// not local coverage, a selected-chain claim, or a replacement for a miss.
const recipePreviewGenesisTransaction = "01000000010000000000000000000000000000000000000000000000000000000000000000ffffffff4d04ffff001d0104455468652054696d65732030332f4a616e2f32303039204368616e63656c6c6f72206f6e206272696e6b206f66207365636f6e64206261696c6f757420666f722062616e6b73ffffffff0100f2052a01000000434104678afdb0fe5548271967f1a67130b7105cd6a828e03909a67962e0ea1f61deb649f6bc3f4cef38c4f35504e51ec112de5c384df7ba0b8d578a4c702b6bf11d5fac00000000"
const recipePreviewBlockOne = "010000006fe28c0ab6f1b372c1a6a246ae63f74f931e8365e15a089c68d6190000000000982051fd1e4ba744bbbe680e1fee14677ba1a3c3540bf7b1cdb606e857233e0e61bc6649ffff001d01e362990101000000010000000000000000000000000000000000000000000000000000000000000000ffffffff0704ffff001d0104ffffffff0100f2052a0100000043410496b538e853519c726a2c91e61ec11600ae1390813a627c66fb8be7947be63c52da7589379515d4e0a604f8141781e62294721166bf621e73a82cbf2342c858eeac00000000"

func recipePreviewSampleID(height int64) string {
	if height == 0 {
		return "bitcoin-mainnet-genesis"
	}
	if height == 1 {
		return "bitcoin-mainnet-block-1"
	}
	return ""
}
func recipePreviewSampleHeight(id string) (int64, bool) {
	switch id {
	case "bitcoin-mainnet-genesis":
		return 0, true
	case "bitcoin-mainnet-block-1":
		return 1, true
	}
	return 0, false
}
func recipePreviewSample(height int64) ([]byte, error) {
	switch height {
	case 0:
		return hex.DecodeString(genesisHeaderHex + "01" + recipePreviewGenesisTransaction)
	case 1:
		return hex.DecodeString(recipePreviewBlockOne)
	}
	return nil, fmt.Errorf("no bundled sample at height %d", height)
}

// Unlike readSelectedHeader, this path never repairs an interrupted append.
func (a *app) recipePreviewHeader(ctx context.Context, height int64) ([]byte, error) {
	target, err := a.recipePreviewTarget(ctx, height)
	if err != nil {
		return nil, err
	}
	if len(target.ExpectedHeader) != 80 {
		return nil, fmt.Errorf("selected header unavailable at height %d", height)
	}
	return target.ExpectedHeader, nil
}
func (a *app) recipePreviewTarget(ctx context.Context, height int64) (blockTarget, error) {
	for !a.headerChainMu.TryRLock() {
		select {
		case <-ctx.Done():
			return blockTarget{}, ctx.Err()
		case <-time.After(5 * time.Millisecond):
		}
	}
	defer a.headerChainMu.RUnlock()
	if err := ctx.Err(); err != nil {
		return blockTarget{}, err
	}
	return a.blockHashTargetLocked(height)
}
func (a *app) recipePreviewBlock(ctx context.Context, input recipePreviewInput, headerOnly bool) (blockView, recipePreviewInput, error) {
	if err := ctx.Err(); err != nil {
		return blockView{}, input, err
	}
	var raw, header []byte
	target := blockTarget{Height: input.Height}
	var err error
	if input.Kind == "sample" {
		raw, err = recipePreviewSample(input.Height)
		if err != nil {
			return blockView{}, input, err
		}
		header = raw[:80]
		hash := hash256(header)
		target.HashDisplay, target.ExpectedHeader = reverseHex(hash[:]), header
		input.Label = fmt.Sprintf("Bundled verified Bitcoin mainnet sample: block %d", input.Height)
		input.Source = "bundled_sample"
	} else {
		target, err = a.recipePreviewTarget(ctx, input.Height)
		if err != nil {
			return blockView{}, input, fmt.Errorf("local block hash at height %d unavailable: %w", input.Height, err)
		}
		header = target.ExpectedHeader
		input.Source = "local_selected_header"
		input.HashSource = target.ChainAuthority
		input.Label = fmt.Sprintf("Local selected header at height %d", input.Height)
		if target.ChainAuthority == shippedHashAuthority {
			input.Source = shippedHashAuthority
			input.Label = fmt.Sprintf("Shipped block hash at height %d", input.Height)
		}
	}
	input.Hash = target.HashDisplay
	if headerOnly && len(header) == 80 {
		return blockView{Height: input.Height, Hash: input.Hash, verifiedHeader: header}, input, nil
	}
	if input.Kind == "local" {
		receipt, err := rawSegmentReceiptAt(ctx, a.dataDir, target)
		if err != nil {
			return blockView{}, input, err
		}
		if receipt != nil {
			if receipt.Bytes > recipePreviewBlockBytes {
				return blockView{}, input, fmt.Errorf("retained body exceeds preview size limit")
			}
			_, block, err := readRawSegment(a.dataDir, target, receipt)
			input.Source = "local_retained_body"
			input.Label = fmt.Sprintf("Retained Raw Blocks body at selected height %d", input.Height)
			return block, input, err
		}
		paths := []string{filepath.Join(a.dataDir, "indexes", "sources", input.Hash+".block"), filepath.Join(a.dataDir, "blocks", "raw", fmt.Sprintf("%d-%s.block", input.Height, input.Hash)), filepath.Join(a.dataDir, "archive", "blocks", input.Hash+".block")}
		for _, path := range paths {
			if err = ctx.Err(); err != nil {
				return blockView{}, input, err
			}
			if err = updateapply.CheckPath(path); err != nil {
				continue
			}
			f, e := os.Open(path)
			if e != nil {
				continue
			}
			info, e := f.Stat()
			if e == nil && info.Mode().IsRegular() && info.Size() >= 81 && info.Size() <= recipePreviewBlockBytes {
				raw, e = io.ReadAll(io.LimitReader(f, recipePreviewBlockBytes+1))
			}
			f.Close()
			if e == nil && len(raw) >= 81 && len(raw) <= recipePreviewBlockBytes {
				break
			}
			raw = nil
		}
		if raw == nil {
			return blockView{}, input, fmt.Errorf("%w at height %d; header possession is not body possession, and preview does not download", errRecipePreviewMissingBody, input.Height)
		}
		input.Source = "local_retained_body"
		input.Label = fmt.Sprintf("Retained local body at selected height %d", input.Height)
	}
	if err = ctx.Err(); err != nil {
		return blockView{}, input, err
	}
	block, err := parseBlockAtTarget(target, raw, input.Label, false)
	if err != nil || !integrityVerified(block) {
		return blockView{}, input, fmt.Errorf("input failed complete block integrity verification: %v", err)
	}
	if err = ctx.Err(); err != nil {
		return blockView{}, input, err
	}
	return block, input, nil
}

// One in-flight bounded inventory scan, and four process-local cache entries.
// Entries nominate inputs only: every Test reopens/rechecks exact bytes. No
// cache files are created, and a client disconnect cancels its own scan.
var recipePreviewInventoryGate = make(chan struct{}, 1)
var recipePreviewInventoryCache = struct {
	sync.Mutex
	entries map[string][]recipePreviewInput
}{entries: map[string][]recipePreviewInput{}}

func (a *app) recipePreviewInventory(ctx context.Context) ([]recipePreviewInput, []string) {
	ctx, cancel := context.WithTimeout(ctx, recipePreviewInventoryDuration)
	defer cancel()
	inputs := []recipePreviewInput{}
	for height := int64(0); height <= 1; height++ {
		raw, _ := recipePreviewSample(height)
		hash := hash256(raw[:80])
		inputs = append(inputs, recipePreviewInput{Kind: "sample", ID: recipePreviewSampleID(height), Height: height, Label: fmt.Sprintf("Bundled Bitcoin mainnet block %d (verified sample)", height), Hash: reverseHex(hash[:]), Source: "bundled_sample"})
	}
	notes := []string{"Local inventory covers at most 512 retained-source filenames and 1,000,000 selected headers. Other local heights can be entered explicitly. Input bytes are verified again on Test."}
	headerInfo, err := os.Stat(a.headersPath)
	if err != nil {
		return inputs, notes
	}
	dir := filepath.Join(a.dataDir, "indexes", "sources")
	dirInfo, err := os.Stat(dir)
	if err != nil && !os.IsNotExist(err) {
		return inputs, notes
	}
	var directoryTime int64
	if dirInfo != nil {
		directoryTime = dirInfo.ModTime().UnixNano()
	}
	key := fmt.Sprintf("%s|%d|%d|%d", a.headersPath, headerInfo.Size(), headerInfo.ModTime().UnixNano(), directoryTime)
	lookup := func() ([]recipePreviewInput, bool) {
		recipePreviewInventoryCache.Lock()
		defer recipePreviewInventoryCache.Unlock()
		rows, ok := recipePreviewInventoryCache.entries[key]
		return rows, ok
	}
	if rows, ok := lookup(); ok {
		return append(inputs, rows...), notes
	}
	select {
	case recipePreviewInventoryGate <- struct{}{}:
		defer func() { <-recipePreviewInventoryGate }()
	case <-ctx.Done():
		return inputs, append(notes, "Local inventory cancelled; bundled samples remain selectable.")
	}
	if rows, ok := lookup(); ok {
		return append(inputs, rows...), notes
	}
	if err = updateapply.CheckPath(dir); err != nil {
		return inputs, append(notes, "Local source directory is not safely readable.")
	}
	f, err := os.Open(dir)
	if err != nil && !os.IsNotExist(err) {
		return inputs, notes
	}
	var entries []os.DirEntry
	if f != nil {
		entries, err = f.ReadDir(512)
		f.Close()
	} else {
		err = nil
	}
	if err != nil && err != io.EOF {
		return inputs, notes
	}
	wanted := map[[32]byte]string{}
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".block") && validHash(strings.TrimSuffix(name, ".block")) {
			id := strings.TrimSuffix(name, ".block")
			if hash, err := displayHashRaw(id); err == nil {
				wanted[hash] = id
			}
		}
	}
	rows := []recipePreviewInput{}
	// Header access is read-only and refuses recovery. This also validates the
	// path before the sequential scanner opens it.
	if _, err = a.recipePreviewHeader(ctx, 0); err != nil {
		return inputs, append(notes, err.Error())
	}
	headers, err := os.Open(a.headersPath)
	if err != nil {
		return inputs, notes
	}
	defer headers.Close()
	reader := bufio.NewReaderSize(headers, 64<<10)
	var header [80]byte
	for height := int64(0); height < 1000000; height++ {
		if height%256 == 0 {
			if err = ctx.Err(); err != nil {
				return inputs, append(notes, "Local inventory scan reached its time/cancellation bound; enter a known height or use a bundled sample.")
			}
		}
		if _, err = io.ReadFull(reader, header[:]); err != nil {
			break
		}
		hash := hash256(header[:])
		if id, found := wanted[hash]; found {
			rows = append(rows, recipePreviewInput{Kind: "local", Height: height, Label: fmt.Sprintf("Local retained block %d", height), Hash: id, Source: "local_retained_body"})
			delete(wanted, hash)
		}
		if len(wanted) == 0 {
			break
		}
	}
	// Header-only choices are useful even if the retained-body directory is empty.
	for _, height := range []int64{0, headerInfo.Size()/80 - 1} {
		if height < 0 {
			continue
		}
		h, e := a.recipePreviewHeader(ctx, height)
		if e != nil {
			continue
		}
		hash := hash256(h)
		exists := false
		for _, row := range rows {
			if row.Height == height {
				exists = true
			}
		}
		if !exists {
			rows = append(rows, recipePreviewInput{Kind: "local", Height: height, Label: fmt.Sprintf("Local header %d (body not listed)", height), Hash: reverseHex(hash[:]), Source: "local_selected_header"})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Height < rows[j].Height })
	recipePreviewInventoryCache.Lock()
	if len(recipePreviewInventoryCache.entries) >= 4 {
		recipePreviewInventoryCache.entries = map[string][]recipePreviewInput{}
	}
	recipePreviewInventoryCache.entries[key] = rows
	recipePreviewInventoryCache.Unlock()
	return append(inputs, rows...), notes
}
