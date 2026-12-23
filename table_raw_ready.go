package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"reflect"
	"time"

	"./internal/updateapply"
)

// Bound the distance between the first missing block and the last block
// offered to the network. Only receipts, never decoded transactions or
// original bytes, survive a successful publication beyond a gap. The same
// 16 serialized slots and 64 MiB downloader limit apply throughout.
const rawVerifiedLead = 4 * coreBlocksPerPeer

type rawAheadReceipt struct {
	hash, digest string
	size         int
	count        uint64
	loc          rawSegmentLocation
}

// Check the original selected block and its durable receipt again before a
// gap can be crossed. Do not re-decode a transaction tree from byte-identical
// data. The normal reader still verifies the full body when it is opened.
func (a *app) checkRawAhead(ctx context.Context, height int64, proof rawAheadReceipt, scratch []byte) error {
	t, err := a.blockHashTarget(height)
	if err != nil || !t.LocalHeader || t.HashDisplay != proof.hash {
		return fmt.Errorf("checked header changed at block %d", height)
	}
	rawSegmentSnapshotMu.RLock()
	defer rawSegmentSnapshotMu.RUnlock()
	// Require the height entry itself. A hash-only fallback is useful for a
	// fresh request but cannot prove an earlier height publication still exists.
	path := rawBodyCatalogHeightPath(a.dataDir, height)
	if err := updateapply.CheckPath(path); err != nil {
		return err
	}
	h, err := os.Open(path)
	if err != nil {
		return err
	}
	entry := make([]byte, rawMapWidth(path))
	_, err = h.ReadAt(entry[:], (height%rawSegmentMapRows)*int64(len(entry)))
	h.Close()
	if err != nil {
		return err
	}
	row, ok := decodeRawBodyCatalog(entry[:])
	if !ok || row.Height != height || row.Hash != proof.hash || row.Location != proof.loc || row.SHA256 != proof.digest || row.Bytes != int64(proof.size) || row.Count != proof.count {
		return fmt.Errorf("saved Raw Blocks receipt changed at block %d", height)
	}
	if pruned, err := rawSegmentPruned(ctx, a.dataDir, proof.loc); err != nil {
		return err
	} else if pruned {
		return fmt.Errorf("saved Raw Blocks pruned at block %d", height)
	}
	path = rawSegmentPath(a.dataDir, proof.loc.File)
	if err := updateapply.CheckPath(path); err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var frame [rawSegmentFrameBytes]byte
	r := &indexedRawBody{Segment: &proof.loc, Bytes: proof.size}
	if _, err = f.ReadAt(frame[:], proof.loc.Offset); err != nil || !rawSegmentFrameMatches(frame[:], t, r) {
		return fmt.Errorf("saved Raw Blocks frame changed at block %d", height)
	}
	if mask, _ := rawFrameMask(frame[:]); mask != 0 {
		stored := make([]byte, int(row.Bytes))
		if _, err = f.ReadAt(stored, proof.loc.Offset+rawSegmentFrameBytes); err != nil {
			return err
		}
		logical, e := logicalRaw(frame[:], stored)
		digest := sha256.Sum256(logical)
		if e != nil || hex.EncodeToString(digest[:]) != proof.digest {
			return fmt.Errorf("expanded block %d changed", height)
		}
		return ctx.Err()
	}
	sum := sha256.New()
	n, err := io.CopyBuffer(sum, io.NewSectionReader(f, proof.loc.Offset+rawSegmentFrameBytes, row.Bytes), scratch)
	if err != nil {
		return err
	}
	if n != row.Bytes || hex.EncodeToString(sum.Sum(nil)) != proof.digest {
		return fmt.Errorf("saved Raw Blocks digest changed at block %d", height)
	}
	return ctx.Err()
}

func (j *bitcoinBlockDownload) directWindowOnly() bool {
	for _, direct := range j.owners {
		if !direct {
			return false
		}
	}
	return len(j.owners) > 0
}

// A slow response blocks the logical window only after its successors have
// been saved and admission has reached its bound. Treat it like the existing
// foreground stall even though those bytes no longer occupy the downloader.
func (w *bitcoinBlockWindow) markRawGap(t blockTarget) func() {
	d := w.d
	d.mu.Lock()
	defer d.mu.Unlock()
	j := d.jobs[t.HashRaw]
	if j == nil || j.finished {
		return nil
	}
	j.rawGapWaiters++
	return func() { d.mu.Lock(); j.rawGapWaiters--; d.mu.Unlock() }
}

// Prefer the earliest successful response, independent of delivery order.
// Acquire it through the normal shared downloader, including its source and
// header checks. Errors or displaced jobs go back through the foreground
// retry path. Waiting uses the jobs' own completion and cancellation signals.
func (w *bitcoinBlockWindow) nextRawReady(ctx context.Context, pending []blockTarget, blocked bool) (int, error) {
	if len(pending) < 2 {
		return 0, nil
	}
	// Even when admission has stopped, let other pending replies drain.
	// A gap with durable successors still participates in normal stall detection.
	if blocked {
		if release := w.markRawGap(pending[0]); release != nil {
			defer release()
		}
	}
	d := w.d
	wait, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	var cases []reflect.SelectCase
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if wait.Err() != nil {
			return 0, errRawWaitingPeers
		}
		cases = cases[:0]
		add := func(ch <-chan struct{}) {
			cases = append(cases, reflect.SelectCase{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(ch)})
		}
		add(wait.Done())
		add(d.n.ctx.Done())
		d.mu.Lock()
		for i, t := range pending {
			j := d.jobs[t.HashRaw]
			if j == nil || j.ctx.Err() != nil || j.finished && j.err != nil {
				if i == 0 {
					d.mu.Unlock()
					return 0, nil
				}
				continue
			}
			if j.finished {
				d.mu.Unlock()
				return i, nil
			}
			add(j.done)
			add(j.ctx.Done())
		}
		d.mu.Unlock()
		if len(cases) == 2 {
			return 0, nil
		}
		if i, _, _ := reflect.Select(cases); i == 1 {
			return 0, errRawWaitingPeers
		}
	}
}
