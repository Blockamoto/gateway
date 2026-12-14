package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"./internal/updateapply"
)

// Bind the exact bytes of the selected chain to the content digests of
// ordered chunks. Never treat a size, timestamp or filename as a digest.
func segmentTrace(prev [32]byte, ref tableSegmentRef, headers []byte) [32]byte {
	m := sha256.New()
	m.Write(prev[:])
	m.Write([]byte(ref.Hash))
	m.Write(headers)
	return [32]byte(m.Sum(nil))
}

func (mark *tableSegmentCheck) note(ref tableSegmentRef, fields *bitcoinFieldSet) {
	headers := make([]byte, 0, len(fields.headers)*80)
	for i := range fields.headers {
		headers = append(headers, fields.headers[i].Header[:]...)
	}
	mark.trace = segmentTrace(mark.trace, ref, headers)
}

// Without a reliable change signal every scan page has to repeat the
// whole verification. Keep that fallback to one normal search page or a
// modest number of very small chunks. Both the byte and file counts matter.
var errTableSegmentNotifications = errors.New("This range needs file change notifications for both the saved data and the selected headers. Restore notifications on local storage and refresh, or use a smaller range (up to 8 chunks and 64 MiB, or 64 chunks and 8 MiB). Your saved data is unchanged.")

func (s *tableSegments) requiresSegmentWatch(h *tableSegmentHead) bool {
	n := h.segments()
	return h.Bytes > s.verifyBudget || !(n <= 8 && h.Bytes <= 64<<20 || n <= 64 && h.Bytes <= 8<<20)
}

type segmentProbe func(tableStorePin) segmentSeal

// Require the same slot and read locks as status(). All pinned scans,
// calculated values and restart images share this trust boundary. Reading
// an individual chunk still checks its SHA-256, even with a warm seal.
func (s *tableSegments) confirmSegmentLocked(ctx context.Context, pin tableStorePin, h *tableSegmentHead) error {
	return s.confirmWithProbe(ctx, pin, h, s.segmentWatches)
}

func (s *tableSegments) confirmWithProbe(ctx context.Context, pin tableStorePin, h *tableSegmentHead, probe segmentProbe) error {
	id := h.Plan.id()
	mark, ok := s.checks[id]
	if !ok || mark.revision != h.Checksum || mark.checked != h.segments() || mark.through != h.Plan.To || mark.bytes != h.Bytes || mark.damaged != "" {
		return fmt.Errorf("resume the saved long run before calculating")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	watch := probe(pin)
	if (watch.data == nil || watch.headers == nil) && s.requiresSegmentWatch(h) {
		return errTableSegmentNotifications
	}
	needBytes := watch.data == nil || mark.seal.data != watch.data
	if !needBytes && watch.headers != nil && mark.seal.headers == watch.headers {
		return nil
	}
	var err error
	// Large archives are checked incrementally on resume, while this
	// generation is armed. Do not read terabytes inside one HTTP call.
	if needBytes && (h.Bytes > s.verifyBudget || h.segments() > 4096) {
		err = fmt.Errorf("source needs a bounded chunk-by-chunk verification")
	} else {
		err = s.validateSegmentTraceLocked(ctx, pin, h, mark.trace, needBytes)
	}
	if err == nil {
		after := probe(pin)
		if after != watch {
			if (after.data == nil || after.headers == nil) && s.requiresSegmentWatch(h) {
				return errTableSegmentNotifications
			}
			err = fmt.Errorf("the saved data or selected headers changed during verification")
		}
	}
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		delete(s.checks, id)
		return fmt.Errorf("cannot confirm saved long run. Recheck its chunks before calculating: %w", err)
	}
	mark.seal = watch
	s.checks[id] = mark
	return nil
}

func (s *tableSegments) validateSegmentTraceLocked(ctx context.Context, pin tableStorePin, h *tableSegmentHead, expected [32]byte, needBytes bool) error {
	v, err := s.app.openBlockHashesLocked()
	if err != nil {
		return err
	}
	defer v.close()
	if h.Plan.To >= v.headerCount {
		return fmt.Errorf("missing selected headers")
	}
	var trace [32]byte
	buf := make([]byte, bitcoinFieldMaxBlocks*80)
	next := h.Plan.From
	for i := 0; i <= len(h.Pages); i++ {
		refs, err := h.refs(pin, i)
		if err != nil {
			return err
		}
		for _, ref := range refs {
			if err = ctx.Err(); err != nil {
				return err
			}
			if ref.From != next {
				return errTableSegmentDamage
			}
			if needBytes {
				path := pin.segmentBlobPath(ref.Hash)
				if err = updateapply.CheckPath(path); err != nil {
					return err
				}
				file, digest, n, err := openBitcoinFieldFile(path)
				if err != nil {
					return err
				}
				if file == nil {
					return errTableSegmentDamage
				}
				file.Close()
				if digest != ref.Hash || int64(n) != ref.Bytes {
					return errTableSegmentDamage
				}
			}
			raw := buf[:(ref.To-ref.From+1)*80]
			if _, err = v.headers.ReadAt(raw, ref.From*80); err != nil {
				return err
			}
			trace = segmentTrace(trace, ref, raw)
			next = ref.To + 1
		}
	}
	if next != h.Through+1 || trace != expected {
		return errTableSegmentDamage
	}
	return nil
}

// Mark a run complete only when a calculation can use it immediately.
// A large final append transitions to resume, which the existing Run
// control continues one verified chunk at a time. No bytes are discarded.
func (s *tableSegments) progress(ctx context.Context, pin tableStorePin, h *tableSegmentHead) tableSegmentStatus {
	return s.progressWithProbe(ctx, pin, h, s.segmentWatches)
}

func (s *tableSegments) progressWithProbe(ctx context.Context, pin tableStorePin, h *tableSegmentHead, probe segmentProbe) tableSegmentStatus {
	status := s.status(pin, h)
	unavailable := func(err error) tableSegmentStatus {
		status.State, status.Message = "unavailable", err.Error()
		status.Checked, status.VerifiedThrough = 0, status.From-1
		return status
	}
	if status.State == "resume" {
		mark := s.checks[status.ID]
		watch := probe(pin)
		if (watch.data == nil || watch.headers == nil) && s.requiresSegmentWatch(h) {
			return unavailable(errTableSegmentNotifications)
		}
		if mark.seal.data != nil && mark.seal.data != watch.data {
			delete(s.checks, status.ID)
			return s.status(pin, h)
		}
	}
	if status.State == "ready" {
		if err := s.confirmWithProbe(ctx, pin, h, probe); err != nil {
			if errors.Is(err, errTableSegmentNotifications) {
				return unavailable(err)
			}
			if ctx.Err() != nil {
				return unavailable(ctx.Err())
			}
			status = s.status(pin, h)
			status.Message = err.Error()
		}
	}
	return status
}

// Both handlers share the verified cursor of this profile session. Lists
// never expose values. Serving a specific record or publishing a new one
// also rechecks the source generations across the whole long run.
func (s *tableSegments) segmentRunStatusLocked(ctx context.Context, id string, confirm bool) tableSegmentStatus {
	pin, err := s.app.pinTableStoreLocked()
	if err != nil {
		return tableSegmentStatus{State: "unavailable", Message: err.Error()}
	}
	h, err := pin.readHead(id)
	if err != nil {
		return tableSegmentStatus{State: "unavailable", Message: "The saved long run is missing or damaged."}
	}
	if !confirm {
		return s.progress(ctx, pin, &h)
	}
	status := s.status(pin, &h)
	if status.State == "ready" {
		if err = s.confirmSegmentLocked(ctx, pin, &h); err != nil {
			status.State, status.Message = "stale", err.Error()
			if errors.Is(err, errTableSegmentNotifications) {
				status.State = "unavailable"
			}
		}
	}
	return status
}
func (s *tableSegments) bindSegmentRunLocked(row *tableRunSummary, status tableSegmentStatus) {
	if row.State == "damaged" {
		return
	}
	switch {
	case status.State != "ready":
		row.State, row.Message = "unavailable", status.Message
		if status.State == "stale" || status.State == "damaged" {
			row.State = "stale"
		}
	case row.SourceID != status.ID || row.SourceRevision != status.Revision:
		row.State, row.Message = "stale", "The saved long run revision changed."
	case row.From < status.From || row.To > status.To:
		row.State, row.Message = "stale", "The calculation lies outside the saved long run."
	default:
		target, err := s.app.blockHashTargetLocked(row.To)
		if err != nil || !target.LocalHeader || target.HashDisplay != row.BlockHash {
			row.State, row.Message = "stale", "The final selected block differs from the saved calculation."
		} else {
			row.State, row.Message = "ready", "The calculation matches the selected long run. Recalculate before using the results."
		}
	}
	if row.State != "ready" {
		row.Values = nil
	}
}
