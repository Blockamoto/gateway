package main

import (
	"context"
	"fmt"
	"os"
)

// Keep the complete set of single-height references in one bounded head.
// Sliding never edits immutable reference pages or leaves old pages behind.
const tableWindowMax = 4096

type tableLiveWindow struct {
	Owner   string
	Keep    int
	Seed    string
	Pending *tableWindowDrop `json:",omitempty"`
}

// A durable release record for exactly the prior first height. It is
// published with the new head, then cleared only after successful cleanup.
// No path or deletion target is accepted from a request.
type tableWindowDrop struct {
	Ref    tableSegmentRef
	Anchor string
	Before string
}

func (r tableSegmentRequest) validWindow() bool {
	return r.Keep == 0 && r.Owner == "" || r.Keep > 0 && r.Keep <= tableWindowMax && recipeStoreHashValid(r.Owner)
}

func (p tableSegmentPlan) windowID(owner string, keep int) string {
	// The caller's owner binds the field, formula, policy and original
	// selection. Bind the server-side mask and policy separately as well.
	p.From, p.To, p.FromHash, p.ToHash = 0, 0, "", ""
	return recipeStoreHash([]byte(fmt.Sprintf("gateway.table-live-window/1\x00%s\x00%d\x00%s", p.id(), keep, owner)))
}

func (h *tableSegmentHead) liveSeed() string {
	if h.Window != nil {
		return h.Window.Seed
	}
	return h.id()
}

func (h *tableSegmentHead) validWindow() bool {
	w := h.Window
	if h.Live == "" || h.Tip != h.Plan.ToHash || h.Pages != nil || w.Keep < 1 || w.Keep > tableWindowMax ||
		!recipeStoreHashValid(w.Owner) || !recipeStoreHashValid(w.Seed) ||
		(h.Plan.From == 0 || len(h.Tail) < w.Keep) && w.Seed != h.id() ||
		len(h.Tail) < 1 || len(h.Tail) > w.Keep || !h.validRefs(h.Tail) ||
		h.Tail[0].From != h.Plan.From || h.Tail[len(h.Tail)-1].To != h.Through ||
		h.Through-h.Plan.From+1 != int64(len(h.Tail)) {
		return false
	}
	if d := w.Pending; d != nil {
		if len(h.Tail) != w.Keep || d.Ref.From < 0 || d.Ref.Bytes <= 0 || d.Ref.Bytes > bitcoinFieldMaxBytes ||
			!recipeStoreHashValid(d.Ref.Hash) ||
			d.Ref.From != d.Ref.To || d.Ref.To != h.Plan.From-1 ||
			d.Ref.From == 0 && d.Before != h.id() ||
			!recipeStoreHashValid(d.Anchor) || !recipeStoreHashValid(d.Before) ||
			tableLiveNext(d.Before, d.Ref) != w.Seed {
			return false
		}
	}
	var total int64
	proof := w.Seed
	for _, ref := range h.Tail {
		total += ref.Bytes
		proof = tableLiveNext(proof, ref)
	}
	return total == h.Bytes && proof == h.Live
}

// Recompute the trace over the retained suffix using exactly the headers
// that reproduce the checked old trace. Never drop a prefix on a stale fork.
func (s *tableSegments) shiftWindowTrace(ctx context.Context, h *tableSegmentHead, mark *tableSegmentCheck) (string, error) {
	v, err := s.app.openBlockHashesLocked()
	if err != nil {
		return "", err
	}
	defer v.close()
	headers := make([]byte, 80*(len(h.Tail)+1))
	if _, err = v.headers.ReadAt(headers, h.Plan.From*80); err != nil {
		return "", err
	}
	var previous, suffix [32]byte
	for i, ref := range h.Tail {
		if err = ctx.Err(); err != nil {
			return "", err
		}
		raw := headers[i*80 : (i+1)*80]
		previous = segmentTrace(previous, ref, raw)
		if i > 0 {
			suffix = segmentTrace(suffix, ref, raw)
		}
	}
	if previous != mark.trace || mark.live != h.Live {
		return "", fmt.Errorf("the checked rolling source changed. Recheck before continuing")
	}
	mark.trace = suffix
	next := hash256(headers[80:160])
	return reverseHex(next[:]), nil
}

// Called under the writer, header and folder guards after verifying all of
// the new height. An interrupted first save can leave an unreferenced blob,
// never an advanced head or permission to sweep unknown data.
func (s *tableSegments) appendWindow(ctx context.Context, pin tableStorePin, h *tableSegmentHead, mark *tableSegmentCheck, part *bitcoinFieldSet, data []byte) error {
	if !pin.live || part.meta.From != h.Through+1 || part.meta.To != part.meta.From ||
		part.meta.To != h.Plan.To || part.meta.Fields != h.Plan.Fields || len(part.headers) != 1 ||
		h.Window.Pending != nil {
		return errTableSegmentDamage
	}
	last := hash256(part.headers[0].Header[:])
	if reverseHex(last[:]) != h.Plan.ToHash {
		return errTableSegmentDamage
	}
	w := h.Window
	if len(h.Tail) == w.Keep {
		firstHash, err := s.shiftWindowTrace(ctx, h, mark)
		if err != nil {
			return err
		}
		first := h.Tail[0]
		w.Pending = &tableWindowDrop{Ref: first, Anchor: h.Plan.FromHash, Before: w.Seed}
		w.Seed = tableLiveNext(w.Seed, first)
		h.Plan.From++
		h.Plan.FromHash = firstHash
		h.Bytes -= first.Bytes
		h.Tail = h.Tail[1:]
	}
	ref := tableSegmentRef{part.meta.From, part.meta.To, recipeStoreHash(data), int64(len(data))}
	h.Tail = append(h.Tail, ref)
	h.Through, h.Tip = ref.To, h.Plan.ToHash
	h.Bytes += ref.Bytes
	h.Live = tableLiveNext(h.Live, ref)
	if w.Pending != nil {
		// Fail before publication on damaged, ambiguous or unsafe ownership.
		// Repeat the inventory after publication for recovery and new claims.
		remove, err := pin.windowReleases(ctx, h, false)
		if err != nil {
			return err
		}
		if err := pin.releaseWindowSecondaries(ctx, h, remove, false); err != nil {
			return err
		}
	}
	if _, err := pin.writeSegmentObject(ctx, data); err != nil {
		return err
	}
	return pin.writeHead(ctx, h)
}

// A restart first rechecks every remaining height as usual. Only an explicit
// resume can finish the interrupted release. Listing data never deletes it.
func (s *tableSegments) resumeWindow(ctx context.Context, status tableSegmentStatus) (any, int, error) {
	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	gatewayIndexFolderMu.Lock()
	defer gatewayIndexFolderMu.Unlock()
	pin, err := s.app.pinTableStoreLocked()
	if err != nil {
		delete(s.checks, status.ID)
		return nil, 503, err
	}
	pin.live = true
	h, err := pin.readHead(status.ID)
	if err != nil || h.Window == nil || h.Live != status.Revision || h.Checksum != s.checks[status.ID].revision ||
		!os.SameFile(pin.info, s.checks[status.ID].folder) {
		delete(s.checks, status.ID)
		return nil, 409, fmt.Errorf("the rolling window changed. Reopen the source")
	}
	if h.Window.Pending != nil {
		status, err = s.finishWindow(ctx, pin, &h)
		if err != nil {
			return nil, 503, err
		}
	}
	if status.State == "ready" {
		s.refreshLiveSecondaries(ctx, pin, &h)
	}
	return status, 200, nil
}

func (s *tableSegments) finishWindow(ctx context.Context, pin tableStorePin, h *tableSegmentHead) (out tableSegmentStatus, err error) {
	id := h.id()
	defer func() {
		if err != nil {
			// Require explicit recovery after an interrupted committed append.
			delete(s.checks, id)
		}
	}()
	saved, err := pin.readHead(id)
	if err != nil || saved.Checksum != h.Checksum || h.Window == nil || h.Window.Pending == nil {
		return out, errTableSegmentDamage
	}
	if out = s.progress(ctx, pin, &saved); out.State != "ready" {
		return out, fmt.Errorf("cannot release an unchecked rolling window. %s", out.Message)
	}
	remove, err := pin.windowReleases(ctx, &saved, true)
	if err != nil {
		return out, err
	}
	if err = pin.releaseWindowSecondaries(ctx, &saved, remove, true); err != nil {
		return out, err
	}
	// A full catalogue can take time. Require current coverage at the
	// point of release, including after a late watch notification.
	if out = s.progress(ctx, pin, &saved); out.State != "ready" {
		return out, fmt.Errorf("the rolling window changed during verification. %s", out.Message)
	}
	mark := s.checks[id]
	for _, file := range remove {
		if err = pin.releaseWindowFile(ctx, file); err != nil {
			return out, err
		}
		if !file.receipt {
			s.invalidateLiveBucket(&mark, file.digest, false)
		}
	}
	h.Window.Pending = nil
	if err = pin.writeHead(ctx, h); err != nil {
		return out, err
	}
	// The checksummed manifest changed, but no retained reference or Live
	// revision did. Existing receipts remain tied to their original proof.
	mark.revision = h.Checksum
	s.checks[id] = mark
	return s.progress(ctx, pin, h), nil
}
