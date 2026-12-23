package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

var errRawWaitingPeers = errors.New("waiting for Bitcoin peers")

func (a *app) rawWindowPeers() bool {
	if a.network == nil {
		return false
	}
	enabled, direct := a.network.blockAccess()
	return enabled && direct && a.network.enabled()
}

// A locally retained block is complete only when its current frame and
// contents verify. A cached Table view alone cannot prove durable retention.
func (a *app) rawWindowLocal(ctx context.Context, t blockTarget) (blockView, bool, error) {
	row, hit, err := lookupRawCatalog(ctx, a.dataDir, t)
	if err != nil && !errors.Is(err, errRawCatalogPruned) {
		return blockView{}, false, err
	}
	if hit != rawCatalogMiss {
		// The window already pinned this header. The ordinary segment read
		// checks the stored header, frame, body digest and transaction count.
		// A hash-only hit still needs the guarded height publication below.
		_, view, err := readRawSegment(a.dataDir, t, row.receipt(t.ExpectedHeader))
		return view, hit == rawCatalogByHeight, err
	}
	body, err := a.tableOpenWithRetained(ctx, t, false, func(ctx context.Context, target blockTarget) (blockView, string, error) {
		return a.otherRetainedBlock(ctx, target, nil)
	})
	if errors.Is(err, errTableMissing) || err == nil && strings.HasPrefix(body.storage, "table") {
		// A completed, non-expiring Table Raw range already owns these exact
		// bytes. Recheck the original segment, never rely on an explorer MRU.
		saved, e := a.openTableBlockScoped(ctx, t, new(nativeTableHint), true)
		if e == nil {
			return saved.view, saved.storage == "table-block" || saved.storage == "table-segment-block", nil
		}
		if !errors.Is(e, errTableMissing) {
			return blockView{}, false, e
		}
		if errors.Is(err, errTableMissing) {
			body, err = a.openSavedBitcoinTableBlock(ctx, t, new(nativeTableHint))
		}
	}
	return body.view, false, err
}

func (a *app) rawWindowFetch(ctx context.Context, t blockTarget) (blockView, error) {
	if !a.rawWindowPeers() {
		return blockView{}, errRawWaitingPeers
	}
	wait, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	view, _, err := a.acquireCheckedPeerBlock(wait, t, false)
	if ctx.Err() != nil {
		return blockView{}, ctx.Err()
	}
	if err != nil && (strings.HasPrefix(err.Error(), "WAITING_FOR_PEERS:") ||
		err.Error() == "Bitcoin peer networking is unavailable" || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, context.Canceled) && !a.rawWindowPeers()) {
		return blockView{}, fmt.Errorf("%w: %v", errRawWaitingPeers, err)
	}
	return view, err
}

// Only the run owner authorizes an inclusive range. The downloader owns
// bounded, shared bytes. Retain checked bodies as they arrive, but report
// completion strictly in height order. No derived index can skip a gap.
// A local hit ends lookahead until consumed: never queue decoded block views.
func (a *app) retainRawWindow(ctx context.Context, from, to int64, guard func() error, saved func(int64, string) error) error {
	return a.retainRawProgress(ctx, from, to, guard, saved, nil)
}

// The optional gap event is informational. Only saved can advance the
// ordered checkpoint or release an index that needs the entire range.
func (a *app) retainRawProgress(ctx context.Context, from, to int64, guard func() error, saved func(int64, string) error, gap func(int64, int) error) error {
	return a.retainRawSource(ctx, from, to, true, guard, saved, gap)
}

func (a *app) retainRawSource(ctx context.Context, from, to int64, allowPeers bool, guard func() error, saved func(int64, string) error, gap func(int64, int) error) error {
	if from < 0 || to < from || to > 2147483647 || guard == nil || saved == nil {
		return fmt.Errorf("invalid Raw Blocks window")
	}
	check := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return guard()
	}
	// Bind the coverage publisher to this app's checked header source.
	a.rawCoverageState()
	var window *bitcoinBlockWindow
	pending := make([]blockTarget, 0, coreBlocksPerPeer)
	ahead := make(map[int64]rawAheadReceipt)
	var scratch []byte
	var local blockView
	var retained bool
	var boundary blockTarget
	var problem error
	next := from
	var checkedFrom int64
	var checked []byte
	// Resolve one local source while the preceding response is being
	// published. Only this owner can send hashes or publish a receipt.
	// Drain every read on exit, including a cancelled publication.
	type localResult struct {
		target   blockTarget
		view     blockView
		retained bool
		err      error
	}
	var reading chan localResult
	readCtx, stop := context.WithCancel(ctx)
	defer func() {
		stop()
		if window != nil {
			window.Close()
		}
		if reading != nil {
			<-reading
		}
	}()
	selectTarget := func(h int64) (blockTarget, error) {
		t, err := a.blockHashTarget(h)
		if err != nil {
			return t, err
		}
		if !t.LocalHeader || len(t.ExpectedHeader) != 80 {
			return t, fmt.Errorf("checked local header unavailable at block %d", h)
		}
		if len(checked) == 0 || h >= checkedFrom+int64(len(checked))/80 {
			checkedFrom = h
			checked, err = a.checkedRawWindow(ctx, h, min(to, h+coreBlocksPerPeer-1))
			if err != nil {
				return t, err
			}
		}
		i := (h - checkedFrom) * 80
		if hash256(checked[i:i+80]) != t.HashRaw {
			return t, fmt.Errorf("selected header changed at block %d", h)
		}
		return t, nil
	}
	canOpen := func(h int64) bool {
		return next <= to && next-h < rawVerifiedLead && len(pending) < coreBlocksPerPeer && boundary.HashDisplay == "" && problem == nil
	}
	for height := from; height <= to; {
		if err := check(); err != nil {
			return err
		}
		if len(ahead) > 0 && gap != nil {
			if err := gap(height, len(ahead)); err != nil {
				return err
			}
		}
		for canOpen(height) {
			if err := check(); err != nil {
				return err
			}
			var item localResult
			if reading != nil {
				item = <-reading
				reading = nil
				if err := check(); err != nil {
					return err
				}
			}
			target, err := selectTarget(next)
			if err != nil {
				problem = err
				break
			}
			if item.target.LocalHeader {
				if item.target.Height != target.Height || item.target.HashRaw != target.HashRaw {
					return fmt.Errorf("selected header changed during local check at block %d", next)
				}
				local, retained, err = item.view, item.retained, item.err
			} else {
				local, retained, err = a.rawWindowLocal(ctx, target)
			}
			next++
			if !errors.Is(err, errTableMissing) {
				boundary = target
				problem = err
				break
			}
			if err = check(); err != nil {
				return err
			}
			if !allowPeers || !a.rawWindowPeers() {
				return errRawWaitingPeers
			}
			if window == nil {
				window = a.network.newBlockWindow(ctx)
			}
			pending = append(pending, target)
			window.update(pending, true)
		}
		if err := check(); err != nil {
			return err
		}
		target := boundary
		remote := len(pending) > 0
		pos := 0
		gapBlocked := false
		if remote {
			if !a.rawWindowPeers() {
				return errRawWaitingPeers
			}
			// A full logical range can make no more forward requests until
			// its first gap clears. Already-saved bodies use no download slots.
			gapBlocked = len(ahead) > 0 && (next > to || next-height >= rawVerifiedLead || problem != nil || boundary.HashDisplay != "")
			var err error
			pos, err = window.nextRawReady(ctx, pending, gapBlocked)
			if err != nil {
				return err
			}
			target = pending[pos]
		} else if problem != nil {
			return fmt.Errorf("block %d: %w", height, problem)
		}
		commit := func() error {
			if err := check(); err != nil {
				return err
			}
			current, err := a.blockHashTarget(target.Height)
			if err != nil {
				return err
			}
			if !current.LocalHeader || current.HashRaw != target.HashRaw || target.Height < height || target.Height > to {
				return fmt.Errorf("checked header changed at block %d", target.Height)
			}
			if remote && !a.rawWindowPeers() {
				return errRawWaitingPeers
			}
			return nil
		}
		if err := commit(); err != nil {
			return err
		}
		view := local
		if remote {
			var err error
			var endGap func()
			if gapBlocked && pos == 0 {
				endGap = window.markRawGap(target)
			}
			view, err = a.rawWindowFetch(ctx, target)
			if endGap != nil {
				endGap()
			}
			if err != nil {
				return fmt.Errorf("block %d: %w", target.Height, err)
			}
			// Only this window relinquishes its reference. The decoded view
			// remains private to this one writer until the publication fence.
			copy(pending[pos:], pending[pos+1:])
			pending[len(pending)-1] = blockTarget{}
			pending = pending[:len(pending)-1]
			window.update(pending, true)
			if canOpen(height) {
				t, e := selectTarget(next)
				if e != nil {
					problem = e
				} else {
					reading = make(chan localResult, 1)
					go func(ch chan<- localResult, target blockTarget) {
						v, stored, err := a.rawWindowLocal(readCtx, target)
						ch <- localResult{target, v, stored, err}
					}(reading, t)
				}
			}
		}
		var record *bitcoinIndexBlock
		if remote || !retained {
			var err error
			record, err = retainVerifiedRawBlock(ctx, a.dataDir, view, commit, a)
			if err != nil {
				return fmt.Errorf("block %d: %w", target.Height, err)
			}
		}
		if err := commit(); err != nil {
			return err
		}
		if target.Height != height {
			if !remote || record == nil || record.RawBody == nil || record.RawBody.Segment == nil {
				return fmt.Errorf("missing Raw Blocks proof at %d", target.Height)
			}
			ahead[target.Height] = rawAheadReceipt{hash: target.HashDisplay, digest: record.RawBody.SHA256, size: record.RawBody.Bytes, count: record.TransactionCount, loc: *record.RawBody.Segment}
			continue
		}
		if err := saved(height, target.HashDisplay); err != nil {
			return err
		}
		height++
		for {
			r, ok := ahead[height]
			if !ok {
				break
			}
			if err := check(); err != nil {
				return err
			}
			if scratch == nil {
				scratch = make([]byte, 256<<10)
			}
			if err := a.checkRawAhead(ctx, height, r, scratch); err != nil {
				return err
			}
			if err := check(); err != nil {
				return err
			}
			if err := saved(height, r.hash); err != nil {
				return err
			}
			delete(ahead, height)
			height++
		}
		if !remote {
			boundary = blockTarget{}
			local = blockView{}
			retained = false
		}
	}
	return nil
}
func (a *app) checkedRawWindow(ctx context.Context, from, to int64) ([]byte, error) {
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	headers, err := a.tableHeaderBatchLocked(from, to)
	if err != nil {
		return nil, err
	}
	values := make([]byte, 0, (to-from+1)*32)
	for off := 0; off < len(headers); off += 80 {
		key := hash256(headers[off : off+80])
		for i := len(key) - 1; i >= 0; i-- {
			values = append(values, key[i])
		}
	}
	selection := tableFieldRange{tableFieldSpec: tableBlockHashSpec(), From: from, To: to}
	_, err = a.verifyTableHashesLocked(ctx, selection, values)
	return headers, err
}
