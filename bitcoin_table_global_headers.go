package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// The caller keeps the selected chain and index folder read locks until
// release. There is no Table receipt for the implicit synced header source.
// The verified tip hash commits to the dense, zero-based row positions.
func (a *app) globalHeadersLocked(ctx context.Context) (secondaryData, func(), error) {
	empty, noop := secondaryData{To: -1}, func() {}
	if err := ctx.Err(); err != nil || a.headersPath == "" {
		return empty, noop, err
	}
	v, err := a.openBlockHashesLocked()
	if err != nil {
		return empty, noop, err
	}
	// A shipped hash alone doesn't supply any of the six header fields.
	if v.headerCount == 0 {
		v.close()
		return empty, noop, nil
	}
	ready := false
	defer func() {
		if !ready {
			v.close()
		}
	}()
	info, err := v.headers.Stat()
	if err != nil {
		return empty, noop, err
	}
	if info.Size() != v.headerCount*80 || v.headerCount > math.MaxUint32 {
		return empty, noop, fmt.Errorf("invalid synced header file size")
	}
	proof, err := a.tableHeaderProofLocked(ctx, v.headers, info)
	if err != nil {
		return empty, noop, err
	}
	if proof.count == 0 {
		return empty, noop, fmt.Errorf("no verified Bitcoin headers. %s", proof.issue)
	}

	w := &globalHeaderWindow{a: a, file: v.headers, proof: proof, ctx: ctx}
	data := secondaryData{
		To: proof.count - 1,
		Fields: map[string][]string{"header": {
			"height", "block_hash", "version", "previous_hash", "merkle_root", "timestamp", "bits", "nonce",
			"offset", "header_offset", "header_length", "difficulty_period", "halving_era", "subsidy_sats",
		}},
	}
	if proof.issue != "" {
		data.Scope = secondaryCoverage{Partial: true, TargetTo: v.headerCount - 1,
			Coverage: []bitcoinSpan{{From: 0, To: data.To}}, SourceState: proof.issue}
	}
	columns := data.Fields["header"]
	project := func(ctx context.Context, table, field string) (secondaryRows, error) {
		if table != "header" || !slices.Contains(columns, field) {
			return secondaryRows{}, errSecondaryBitcoinField
		}
		if err := ctx.Err(); err != nil {
			return secondaryRows{}, err
		}
		return secondaryRows{
			Count: uint32(proof.count),
			At:    func(i uint32) (any, error) { return w.value(ctx, int64(i), field) },
			order: func(i uint32) (globalPosition, error) {
				w.mu.Lock()
				defer w.mu.Unlock()
				return globalPosition{int64(i), -1, -1, -1, -1, -1}, w.available(ctx, int64(i))
			},
			Locate: func(i uint32) (bitcoinRow, error) {
				hash, err := w.value(ctx, int64(i), "block_hash")
				if err != nil {
					return nil, err
				}
				return bitcoinRow{"height": int64(i), "block_hash": hash}, nil
			},
		}, nil
	}
	// A multi-column cursor has one snapshot. Check its guard once when
	// opening the batch, then again on every refill of the shared bytes.
	data.Parts = []secondaryPart{{
		Revision: proof.hash,
		Open: func(ctx context.Context, table, field string) (secondaryRows, error) {
			if err := w.open(ctx); err != nil {
				return secondaryRows{}, err
			}
			return project(ctx, table, field)
		},
		batch: func(ctx context.Context) (func(context.Context, string, string) (secondaryRows, error), error) {
			if err := w.open(ctx); err != nil {
				return nil, err
			}
			return project, nil
		},
	}}
	ready = true
	return data, w.close, nil
}

// Share one aligned 160 KiB window across columns. First and last pages,
// reverse scans and probes by block height need no in-memory chain copy.
const globalHeaderBatch = 2048

type globalHeaderWindow struct {
	a     *app
	ctx   context.Context
	mu    sync.Mutex
	file  *os.File
	proof tableHeaderProof
	first int64
	buf   []byte
}

func (w *globalHeaderWindow) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file != nil {
		w.file.Close()
		w.file, w.buf = nil, nil
	}
}

func (w *globalHeaderWindow) open(ctx context.Context) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	return w.check()
}

// Only bytes copied from the verified file may enter the window. The chain
// lock excludes Gateway writers. Detect external replacement or mutation
// on each open and refill. A directory watch also covers timestamps that
// have been restored to their previous value.
func (w *globalHeaderWindow) check() error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	if w.file == nil {
		return os.ErrClosed
	}
	c := &w.a.tableHeaders
	c.mu.Lock()
	defer c.mu.Unlock()
	info, err := os.Stat(w.a.headersPath)
	if err != nil {
		return err
	}
	if c.watch != nil && !c.watch.current(filepath.Dir(w.a.headersPath)) {
		// A directory event may have been consumed by this check.
		c.proof = tableHeaderProof{}
	}
	if !w.proof.matches(info) || !c.proof.matches(info) || w.proof.hash != c.proof.hash {
		return fmt.Errorf("synced headers changed during the query. Refresh the table")
	}
	return nil
}

func (w *globalHeaderWindow) available(ctx context.Context, h int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := w.ctx.Err(); err != nil {
		return err
	}
	if h < 0 || h >= w.proof.count {
		return fmt.Errorf("height outside the verified header range")
	}
	if w.file == nil {
		return os.ErrClosed
	}
	return nil
}

func (w *globalHeaderWindow) value(ctx context.Context, h int64, field string) (any, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.available(ctx, h); err != nil {
		return nil, err
	}
	var raw []byte
	var digest [32]byte
	if needs, _ := sheetColumnNeeds(field); needs || field == "block_hash" {
		if h < w.first || h >= w.first+int64(len(w.buf)/80) {
			first := h / globalHeaderBatch * globalHeaderBatch
			size := min(w.proof.count-first, globalHeaderBatch) * 80
			if w.buf == nil {
				w.buf = make([]byte, 0, min(w.proof.count, globalHeaderBatch)*80)
			}
			// Invalidate the old window before touching its backing store.
			w.buf = w.buf[:0]
			if _, err := w.file.ReadAt(w.buf[:size], first*80); err != nil {
				return nil, err
			}
			if err := w.check(); err != nil {
				return nil, err
			}
			w.first, w.buf = first, w.buf[:size]
		}
		at := (h - w.first) * 80
		raw = w.buf[at : at+80]
		if field == "block_hash" {
			digest = hash256(raw)
		}
	}

	// Reuse Table's field semantics and restore the native column types.
	k := sheetValue(field, h, digest, raw, nil)
	switch field {
	case "previous_hash", "merkle_root", "block_hash":
		return k.text, nil
	case "version":
		return int32(k.number), nil
	case "timestamp", "bits", "nonce":
		return uint32(k.number), nil
	case "offset", "header_offset", "header_length":
		return int(k.number), nil
	case "subsidy_sats":
		return uint64(k.number), nil
	default:
		return k.number, nil
	}
}
