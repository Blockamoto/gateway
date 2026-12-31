package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
)

// A positive depth is limited by the height domain. Every page holds
// only 256 references, regardless of how far back the user wants to keep.
const tableWindowMax = 1<<31 - 1

type tableLiveWindow struct {
	Owner      string
	Skip       int    `json:",omitempty"`
	PageBytes  int64  `json:",omitempty"`
	PageProof  string `json:",omitempty"`
	HeaderSeed string `json:",omitempty"`
	Keep       int
	Seed       string
	Pending    *tableWindowDrop `json:",omitempty"`
}

// A durable release record for exactly the prior first height. It is
// published with the new head, then cleared only after successful cleanup.
// No path or deletion target is accepted from a request.
type tableWindowDrop struct {
	Ref    tableSegmentRef
	Anchor string
	Before string
	Page   string `json:",omitempty"`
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
	n := h.segments()
	if h.Live == "" || h.Tip != h.Plan.ToHash || w.Keep < 1 || w.Keep > tableWindowMax ||
		!recipeStoreHashValid(w.Owner) || !recipeStoreHashValid(w.Seed) ||
		(h.Plan.From == 0 || n < w.Keep) && w.Seed != h.id() ||
		n < 1 || n > w.Keep || !h.validRefs(h.Tail) || w.Skip < 0 || w.Skip >= tableSegmentPageSize ||
		h.Through-h.Plan.From+1 != int64(n) || w.HeaderSeed != "" && !recipeStoreHashValid(w.HeaderSeed) {
		return false
	}
	if len(h.Tail) > 0 && (h.Tail[0].From != h.Plan.From+int64(n-len(h.Tail)) || h.Tail[len(h.Tail)-1].To != h.Through) {
		return false
	}
	if len(h.Pages) == 0 {
		if w.Skip != 0 || w.PageBytes != 0 || w.PageProof != "" {
			return false
		}
	} else {
		if w.PageBytes <= 0 || w.PageBytes > int64(n-len(h.Tail))*bitcoinFieldMaxBytes || !recipeStoreHashValid(w.PageProof) || int64(w.Skip) > h.Plan.From {
			return false
		}
		for _, digest := range h.Pages {
			if !recipeStoreHashValid(digest) {
				return false
			}
		}
	}
	if d := w.Pending; d != nil {
		if n != w.Keep || d.Page != "" && !recipeStoreHashValid(d.Page) || d.Ref.From < 0 || d.Ref.Bytes <= 0 || d.Ref.Bytes > bitcoinFieldMaxBytes ||
			!recipeStoreHashValid(d.Ref.Hash) ||
			d.Ref.From != d.Ref.To || d.Ref.To != h.Plan.From-1 ||
			d.Ref.From == 0 && d.Before != h.id() ||
			!recipeStoreHashValid(d.Anchor) || !recipeStoreHashValid(d.Before) ||
			tableLiveNext(d.Before, d.Ref) != w.Seed {
			return false
		}
	}
	total := w.PageBytes
	proof := w.Seed
	if len(h.Pages) > 0 {
		proof = w.PageProof
	}
	for _, ref := range h.Tail {
		total += ref.Bytes
		proof = tableLiveNext(proof, ref)
	}
	return total == h.Bytes && proof == h.Live
}

func (h *tableSegmentHead) headerSeed() (seed [32]byte) {
	if h.Window != nil && h.Window.HeaderSeed != "" {
		_, _ = hex.Decode(seed[:], []byte(h.Window.HeaderSeed))
	}
	return seed
}

// A checked append already covers the ordered prefix. Advance the seed by
// exactly the checked, retiring height. A cold verification still recomputes
// every remaining header, object digest, byte total and sequence proof.
func (s *tableSegments) shiftWindowTrace(ctx context.Context, h *tableSegmentHead, mark *tableSegmentCheck, first tableSegmentRef) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if mark.live != h.Live || mark.checked != h.segments() || mark.through != h.Through || mark.bytes != h.Bytes || first.From != h.Plan.From {
		return "", errTableSegmentDamage
	}
	headers, err := s.app.tableHeaderBatchLocked(first.From, first.From+1)
	if err != nil {
		return "", err
	}
	hash := hash256(headers[:80])
	if reverseHex(hash[:]) != h.Plan.FromHash || !bytes.Equal(headers[84:116], hash[:]) {
		return "", errTableSegmentDamage
	}
	seed := segmentTrace(h.headerSeed(), first, headers[:80])
	h.Window.HeaderSeed = hex.EncodeToString(seed[:])
	next := hash256(headers[80:160])
	return reverseHex(next[:]), nil
}

// The first sealed page may be partially expired. The pages between the
// leading cursor and the active tail are immutable and shared on disk.
func (h *tableSegmentHead) sealWindow(ctx context.Context, p tableStorePin) error {
	w := h.Window
	for len(h.Tail) >= tableSegmentPageSize {
		refs := h.Tail[:tableSegmentPageSize]
		raw, _ := json.Marshal(refs)
		digest, err := p.putTxPage(ctx, refs[len(refs)-1].To, raw)
		if err != nil {
			return err
		}
		if w.PageProof == "" {
			w.PageProof = w.Seed
		}
		for _, ref := range refs {
			w.PageProof = tableLiveNext(w.PageProof, ref)
			w.PageBytes += ref.Bytes
		}
		h.Pages = append(h.Pages, digest)
		h.Tail = h.Tail[tableSegmentPageSize:]
		if len(h.Tail) == 0 {
			h.Tail = nil
		}
	}
	return nil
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
	if !pin.legacyTransactions && h.rangeColumns() {
		pin.book = nil
		pin.expiring = true
		tx, err := pin.beginRangeWrite()
		if err != nil {
			return err
		}
		defer tx.close()
		pin.book, pin.txWrite = &tx.book, tx
	}
	w := h.Window
	if h.segments() == w.Keep {
		first, err := h.ref(pin, 0)
		if err != nil {
			return err
		}
		firstHash, err := s.shiftWindowTrace(ctx, h, mark, first)
		if err != nil {
			return err
		}
		w.Pending = &tableWindowDrop{Ref: first, Anchor: h.Plan.FromHash, Before: w.Seed}
		w.Seed = tableLiveNext(w.Seed, first)
		h.Plan.From++
		h.Plan.FromHash = firstHash
		h.Bytes -= first.Bytes
		if len(h.Pages) > 0 {
			w.Skip++
			w.PageBytes -= first.Bytes
			if w.Skip == tableSegmentPageSize {
				w.Pending.Page = h.Pages[0]
				h.Pages = h.Pages[1:]
				w.Skip = 0
				if len(h.Pages) == 0 {
					h.Pages = nil
					w.PageProof = ""
				}
			}
		} else {
			h.Tail = h.Tail[1:]
		}
	}
	ref := tableSegmentRef{part.meta.From, part.meta.To, recipeStoreHash(data), int64(len(data)), ""}
	h.Tail = append(h.Tail, ref)
	h.Through, h.Tip = ref.To, h.Plan.ToHash
	h.Bytes += ref.Bytes
	h.Live = tableLiveNext(h.Live, ref)
	if err := h.sealWindow(ctx, pin); err != nil {
		return err
	}
	if w.Pending != nil {
		// A just-sealed reference page can already be needed to validate
		// the final prefix. It remains outside the published catalogue.
		if pin.txWrite != nil {
			if err := pin.txWrite.flush(ctx); err != nil {
				return err
			}
		}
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
	if _, err := pin.putTxBlob(ctx, txColumns, part, data); err != nil {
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
	if !pin.legacyTransactions && saved.rangeColumns() {
		if out = s.progress(ctx, pin, &saved); out.State != "ready" {
			return out, fmt.Errorf("the rolling range changed during verification. %s", out.Message)
		}
		if err = pin.finishRangeWindow(ctx, &saved, remove); err != nil {
			return out, err
		}
		*h = saved
		mark := s.checks[id]
		mark.revision = h.Checksum
		s.checks[id] = mark
		return s.progress(ctx, pin, h), nil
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
