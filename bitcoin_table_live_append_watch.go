package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// A late Live append can touch a bucket containing gigabytes of unrelated,
// already verified chunks. Take a short-lived, named change stream BEFORE
// retiring the existing guards. A fresh, unpredictable head temporary file,
// created AFTER their replacements are armed, fences that overlapping stream.
// Trust is carried only across our own exact writes. Lost, ambiguous or
// unsupported notices fall back to the normal guarded recheck.
type liveAppendWatch interface {
	matches(marker string, expected map[string]bool) bool
	close()
}
type liveAppendProof struct {
	watch         liveAppendWatch
	service       *tableSegments
	pin           tableStorePin
	id            string
	before, after segmentSeal
	marker        string
	names         map[string]bool
	hashes        []string
	invalid       bool
}

// Windows can report the containing directory's last write *after* our
// named writes were fenced. A parent refresh checks every bucket's path,
// identity and signal again in liveSegmentWatches. It can preserve the
// append proof only if the parent directory itself is the same object
// and every child guard and the header guard stayed in place. Keep the
// original parent generation in the mark so progress still rechecks the
// header trace in this case. No file-content guard is interchangeable.
func sameLiveGuards(before, after segmentSeal) bool {
	return before.data != nil && after.data != nil && before.headers != nil &&
		before.headers == after.headers && before.live == after.live &&
		(before.data == after.data || os.SameFile(before.data.dir, after.data.dir))
}

func (s *tableSegments) beginLiveAppend(p tableStorePin, h *tableSegmentHead, mark tableSegmentCheck) *liveAppendProof {
	if !p.live || !p.legacyTransactions && h.transactionColumns() || h.Window != nil || h.segments() < 8 || mark.seal.data == nil || mark.seal.headers == nil || mark.checked != h.segments() || mark.revision != h.Checksum || mark.through != h.Through || mark.live != h.Live || mark.bytes != h.Bytes || mark.damaged != "" {
		return nil
	}
	watch := openLiveAppendWatch(p.segmentsDir())
	if watch == nil {
		return nil
	}
	if !sameLiveGuards(mark.seal, s.segmentWatches(p)) {
		watch.close()
		return nil
	}
	return &liveAppendProof{watch: watch, service: s, pin: p, id: h.id(), before: mark.seal, names: map[string]bool{}}
}
func (b *liveAppendProof) record(path, name string) {
	if b.invalid || b.marker != "" {
		b.invalid = true
		return
	}
	if path == b.pin.segmentHeadPath(b.id) || !b.pin.legacyTransactions && path == b.pin.transactionsPath() {
		b.marker = name
		// Every bucket written here requires a fresh guard, even if a
		// notification is delayed. A late event cannot extend trust.
		for _, hash := range b.hashes {
			i := tableLiveBucket(hash)
			if w := b.service.liveWatches.live[i]; w != nil {
				w.close()
			} else {
				b.invalid = true
				return
			}
		}
		b.after = b.service.segmentWatches(b.pin)
		return
	}
	hash := strings.TrimSuffix(filepath.Base(path), ".bin")
	if len(b.hashes) >= 3 || !recipeStoreHashValid(hash) || path != b.pin.segmentBlobPath(hash) {
		b.invalid = true
		return
	}
	prefix := filepath.Join("data", hash[:1])
	b.names[filepath.Join(prefix, name)] = true
	b.names[filepath.Join(prefix, hash+".bin")] = true
	b.hashes = append(b.hashes, hash)
}
func (b *liveAppendProof) confirm(ctx context.Context, h *tableSegmentHead, ref tableSegmentRef, data []byte) bool {
	if ctx.Err() != nil || b.invalid || b.marker == "" || b.after.data == nil || b.after.headers != b.before.headers || len(b.hashes) == 0 ||
		b.id != h.id() || ref.Bytes != int64(len(data)) {
		return false
	}
	// No unexpected directory replacement or stale bucket may be accepted.
	if !os.SameFile(b.before.data.dir, b.after.data.dir) {
		return false
	}
	for i, old := range b.before.live {
		other := b.after.live[i]
		if old == other {
			continue
		}
		if old == nil || other == nil || !os.SameFile(old.dir, other.dir) {
			return false
		}
		expected := false
		for _, hash := range b.hashes {
			if tableLiveBucket(hash) == i {
				expected = true
			}
		}
		if !expected {
			return false
		}
	}
	for _, hash := range b.hashes {
		if hash != ref.Hash && hash != ref.Shape && !(len(h.Tail) == 0 && len(h.Pages) > 0 && h.Pages[len(h.Pages)-1] == hash) {
			return false
		}
	}
	if !b.watch.matches(b.marker, b.names) {
		return false
	}
	// The caller reopens the sealed directory page by digest to obtain ref.
	// Independently rehash the newly written chunk under its new watch. Even
	// replacing an existing identical object must satisfy the exact digest.
	f, digest, n, e := openBitcoinFieldFile(b.pin.segmentBlobPath(ref.Hash))
	if f != nil {
		f.Close()
	}
	if e != nil || f == nil || digest != ref.Hash || n > len(data) || b.pin.checkShape(ref, n) != nil || recipeStoreHash(data[len(data)-n:]) != ref.Hash {
		return false
	}
	saved, e := b.pin.readHead(b.id)
	return e == nil && saved.Checksum == h.Checksum && ctx.Err() == nil && sameLiveGuards(b.after, b.service.segmentWatches(b.pin))
}
