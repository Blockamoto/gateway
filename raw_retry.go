package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"

	"./internal/updateapply"
)

// rawSegmentMu protects the writer and these untrusted hints. They carry
// neither coverage nor permission to publish. A retry must arrive with a
// fresh verified body and pass the regular publication guard. Keeping this
// small window avoids a journal write on every successful block.
type rawRetryHint struct {
	hash string
	loc  rawSegmentLocation
}

type rawRetryWindow struct {
	root   string
	recent [32]rawRetryHint
	next   int
}

var rawRetries rawRetryWindow

func (w *rawRetryWindow) remember(hash string, loc rawSegmentLocation) {
	w.recent[w.next%len(w.recent)] = rawRetryHint{hash, loc}
	w.next++
}

// A hard stop can leave a complete body with neither directory entry.
// On the first miss after opening a store, inspect only the final possible
// frame in the current segment. Never publish a height just because a frame
// exists. Partial tails and interior gaps are preserved for recovery.
func (w *rawRetryWindow) open(ctx context.Context, root string) error {
	if w.root == root {
		return nil
	}
	next := rawRetryWindow{root: root}
	cursorPath := filepath.Join(rawSegmentDir(root), "writer.json")
	if e := updateapply.CheckPath(cursorPath); e != nil {
		return e
	}
	var cursor rawSegmentCursor
	if e := utxoReadJSON(ctx, cursorPath, 4096, &cursor); e != nil {
		if !os.IsNotExist(e) {
			return e
		}
		*w = next
		return nil
	}
	if cursor.Schema != 3 {
		return fmt.Errorf("invalid raw segment writer")
	}
	path := rawSegmentPath(root, cursor.File)
	if err := updateapply.CheckPath(path); err != nil {
		return err
	}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		*w = next
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > rawSegmentBytes {
		return fmt.Errorf("invalid raw segment tail")
	}
	n := min(st.Size(), int64(rawSegmentFrameBytes+rawSegmentBlockBytes))
	tail := make([]byte, n)
	if n > 0 {
		if _, err = f.ReadAt(tail, st.Size()-n); err != nil {
			return err
		}
	}
	// Search for the writer's exact frame marker, never just a height.
	// Frame boundaries are confirmed before reuse, including when a script
	// happens to contain the marker.
	for at := 0; at+rawSegmentFrameBytes+81 <= len(tail); {
		rel := bytes.Index(tail[at:], rawSegmentMagic[:])
		if rel < 0 {
			break
		}
		at += rel
		frame := tail[at:]
		if len(frame) >= rawSegmentFrameBytes+81 && int(binary.LittleEndian.Uint32(frame[8:])) == len(frame)-rawSegmentFrameBytes {
			next.remember(reverseHex(frame[20:52]), rawSegmentLocation{File: cursor.File, Offset: st.Size() - n + int64(at)})
		}
		at += len(rawSegmentMagic)
	}
	*w = next
	return nil
}

func (w *rawRetryWindow) recover(ctx context.Context, root string, target blockTarget, raw []byte, proof *verifiedBlockBytes) (*bitcoinIndexBlock, error) {
	if err := w.open(ctx, root); err != nil {
		return nil, err
	}
	for i := 0; i < min(w.next, len(w.recent)); i++ {
		hint := w.recent[(w.next-1-i)%len(w.recent)]
		if hint.hash != target.HashDisplay {
			continue
		}
		loc := hint.loc
		if pruned, e := rawSegmentPruned(ctx, root, loc); e != nil || pruned {
			return nil, e
		}
		path := rawSegmentPath(root, loc.File)
		if e := updateapply.CheckPath(path); e != nil {
			return nil, e
		}
		f, e := os.OpenFile(path, os.O_RDWR, 0600)
		if os.IsNotExist(e) {
			return nil, nil
		}
		if e != nil {
			return nil, e
		}
		defer f.Close()
		st, e := f.Stat()
		if e != nil || !st.Mode().IsRegular() || st.Size() > rawSegmentBytes {
			return nil, fmt.Errorf("invalid Raw retry file")
		}
		if loc.Offset < 0 || loc.Offset+rawSegmentFrameBytes+int64(len(raw)) > st.Size() {
			return nil, nil
		}
		stored := make([]byte, rawSegmentFrameBytes+len(raw))
		if _, e = f.ReadAt(stored, loc.Offset); e != nil {
			return nil, e
		}
		receipt := &indexedRawBody{transactionCount: proof.Transactions, Format: "gateway-segment-v3", Segment: &loc, Bytes: len(raw), SHA256: hex.EncodeToString(proof.SHA[:]), Header: hex.EncodeToString(proof.Header[:])}
		if !rawSegmentFrameMatches(stored[:rawSegmentFrameBytes], target, receipt) || !sameLogicalRaw(stored, raw) {
			return nil, nil
		}
		if ok, err := rawVerifiedBoundary(ctx, f, loc.Offset); err != nil || !ok {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if e = f.Sync(); e != nil {
			return nil, e
		}
		return &bitcoinIndexBlock{BodySchema: 3, VerifierVersion: blockVerifierVersion, TransactionCount: proof.Transactions, RawBody: receipt}, nil
	}
	return nil, nil
}

// A block's scripts may contain arbitrary bytes, including an entire frame.
// Walk proven boundaries only on a possible hit. Skip the bodies. This is
// bounded by one segment and is never on the successful append path.
func rawVerifiedBoundary(ctx context.Context, f *os.File, end int64) (bool, error) {
	var buf [64 << 10]byte
	var off int64
	for off < end {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		n := min(int64(len(buf)), end-off)
		if n < rawSegmentFrameBytes {
			return false, nil
		}
		if _, err := f.ReadAt(buf[:n], off); err != nil {
			return false, err
		}
		base := off
		for off-base+rawSegmentFrameBytes <= n {
			frame := buf[off-base:][:rawSegmentFrameBytes]
			size := int64(binary.LittleEndian.Uint32(frame[8:]))
			if !validRawFrame(frame) || size < 81 || size > rawSegmentBlockBytes {
				return false, nil
			}
			off += rawSegmentFrameBytes + size
		}
	}
	return off == end, nil
}
