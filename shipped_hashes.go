package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
)

const hashSnapshotFormat = "bitcoin-sha256d-wire-order-v1"

// Release builds pin the exact file in both client binaries. Keep previously
// released pins here so an app-only update can reuse the installed snapshot.
var releaseHashSnapshotSHA256 string

const previewHashSnapshotSHA256 = "4ac2e9b1962c558b88230cb8abb56b2a96ddf4740b30923e0ebae633d0fde69f"

type hashSnapshotMetadata struct {
	Schema  int    `json:"schema"`
	Network string `json:"network"`
	Format  string `json:"format"`
	Count   int64  `json:"count"`
	SHA256  string `json:"sha256"`
	TipHash string `json:"tip_hash"`
}

func readShippedHashes(installDir string) ([]byte, hashSnapshotMetadata, error) {
	var m hashSnapshotMetadata
	dir := filepath.Join(installDir, "bootstrap")
	dataPath := filepath.Join(dir, "hashes-mainnet.bin")
	metadataPath := filepath.Join(dir, "hashes-mainnet.json")
	info, err := os.Lstat(metadataPath)
	if os.IsNotExist(err) {
		if _, dataErr := os.Lstat(dataPath); os.IsNotExist(dataErr) {
			return nil, m, nil // Older installation or application-only update.
		}
	}
	if err != nil {
		return nil, m, err
	}
	if !info.Mode().IsRegular() || info.Size() > 4096 {
		return nil, m, fmt.Errorf("invalid hash snapshot metadata file")
	}
	meta, err := os.ReadFile(metadataPath)
	if err != nil {
		return nil, m, err
	}
	decoder := json.NewDecoder(bytes.NewReader(meta))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&m); err != nil {
		return nil, m, err
	}
	if decoder.Decode(new(any)) != io.EOF || m.Schema != 1 || m.Network != "mainnet" || m.Format != hashSnapshotFormat || m.Count < 0 || m.Count > maxBootstrapHeaders {
		return nil, m, fmt.Errorf("invalid mainnet hash snapshot metadata")
	}
	info, err = os.Lstat(dataPath)
	if err != nil {
		return nil, m, err
	}
	if !info.Mode().IsRegular() || info.Size() != m.Count*32 {
		return nil, m, fmt.Errorf("invalid hash snapshot length")
	}
	f, err := os.Open(dataPath)
	if err != nil {
		return nil, m, err
	}
	defer f.Close()
	raw := make([]byte, m.Count*32)
	if _, err := io.ReadFull(f, raw); err != nil {
		return nil, m, err
	}
	var extra [1]byte
	if n, err := f.Read(extra[:]); n != 0 || err != io.EOF {
		return nil, m, fmt.Errorf("hash snapshot length changed")
	}
	if m.Count == 0 {
		if m.SHA256 != "" || m.TipHash != "" || releaseHashSnapshotSHA256 != "" {
			return nil, m, fmt.Errorf("empty release hash snapshot")
		}
		return nil, m, nil
	}
	digest := sha256.Sum256(raw)
	if hex.EncodeToString(digest[:]) != m.SHA256 || (m.SHA256 != releaseHashSnapshotSHA256 && m.SHA256 != previewHashSnapshotSHA256) {
		return nil, m, fmt.Errorf("hash snapshot does not match a pinned release digest")
	}
	if reverseHex(raw[:32]) != genesisHashDisplay || reverseHex(raw[len(raw)-32:]) != m.TipHash {
		return nil, m, fmt.Errorf("hash snapshot genesis or tip mismatch")
	}
	return raw, m, nil
}

// A damaged delivery also keeps header sync opt-in while its error is visible.
func (a *app) hasHashPackage() bool {
	return len(a.shippedHashes) > 0 || a.getStatus().HashSnapshotError != ""
}

// Hash n occupies [32*n, 32*n+32). The file stores the raw SHA256d bytes,
// matching the previous-block field and Bitcoin's getdata wire encoding.
func (a *app) shippedHashHeight() int64 { return int64(len(a.shippedHashes)/32) - 1 }

func (a *app) shippedHashAt(height int64) (string, bool) {
	if height < 0 || height > a.shippedHashHeight() {
		return "", false
	}
	return reverseHex(a.shippedHashes[height*32 : (height+1)*32]), true
}

func (a *app) shippedHashPosition(hash string) (int64, bool) {
	raw, err := displayHashRaw(hash)
	if err == nil {
		for offset := 0; offset < len(a.shippedHashes); {
			at := bytes.Index(a.shippedHashes[offset:], raw[:])
			if at < 0 {
				break
			}
			offset += at
			if offset%32 == 0 {
				return int64(offset / 32), true
			}
			offset += 32 - offset%32
		}
	}
	return -1, false
}

func (a *app) handleShippedHashes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET required", 405)
		return
	}
	q := r.URL.Query()
	var hash string
	var height int64
	var ok bool
	switch {
	case q.Has("height") && !q.Has("hash"):
		var err error
		height, err = strconv.ParseInt(q.Get("height"), 10, 64)
		if err != nil || height < 0 {
			http.Error(w, "invalid height", 400)
			return
		}
		hash, ok = a.shippedHashAt(height)
	case q.Has("hash") && !q.Has("height"):
		hash = q.Get("hash")
		if !validHash(hash) {
			http.Error(w, "invalid block hash", 400)
			return
		}
		height, ok = a.shippedHashPosition(hash)
		if ok {
			hash, _ = a.shippedHashAt(height)
		}
	default:
		http.Error(w, "supply one height or hash", 400)
		return
	}
	if !ok {
		http.Error(w, "outside the shipped hash snapshot", 404)
		return
	}
	writeJSON(w, map[string]any{"height": height, "hash": hash, "source": shippedHashAuthority})
}

// Verify the exact captured hash list against the same rules used for Bitcoin
// peer headers. All source bytes stay in the build workspace.
func verifyHashSnapshotSource(path string, hashes []byte) error {
	if len(hashes) == 0 {
		return fmt.Errorf("hash snapshot required")
	}
	if _, err := os.Stat(headerAppendMarkerPath051(path)); !os.IsNotExist(err) {
		return fmt.Errorf("header source has an unfinished append")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	src := make([]byte, len(hashes)/32*80)
	if _, err = io.ReadFull(f, src); err != nil {
		return err
	}
	read := func(height int64) ([]byte, error) {
		if height < 0 || height >= int64(len(src)/80) {
			return nil, io.ErrUnexpectedEOF
		}
		return src[height*80 : (height+1)*80], nil
	}
	for h := 0; h < len(hashes)/32; h++ {
		header, _ := read(int64(h))
		if err = verifyConnectedHeaderWithReader(read, int64(h), header); err != nil {
			return fmt.Errorf("source header %d: %w", h, err)
		}
		hash := hash256(header)
		if !bytes.Equal(hash[:], hashes[h*32:(h+1)*32]) {
			return fmt.Errorf("source header %d differs from hash snapshot", h)
		}
	}
	return nil
}
