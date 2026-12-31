package main

import (
	"./internal/updateapply"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// The head is the only visibility switch. Ranges can be sparse and a rolling
// owner is distinct from permanent coverage of the same track. A small intent
// list lets the next writer finish cleanup on either side of a power loss.
const locatorDirectory = "locators-v1"
const locatorFormat = 4

// The ordinary position and sorted key files retain their v4 framing.
// A v5 Spends manifest can also contain a GWOUT01 directory after a
// group's header. Refuse older writers rather than appending to an index
// they can only partially interpret.
const outputDirectoryFormat = 5
const locatorHeadLimit = 32 << 20

type locatorHead struct {
	Version  int
	ID       string
	Pieces   []locatorPiece
	Runs     []locatorPiece `json:",omitempty"`
	Revision string
}
type locatorIntent struct {
	ID     string
	Names  []string
	Digest string
}

func locatorPath(p tableStorePin, id, file string) string {
	if p.sharedSpends(id) {
		return filepath.Join(p.transactionsRoot(), "links", file)
	}
	return filepath.Join(p.indexDataRoot(id), locatorDirectory, strings.TrimPrefix(id, "locators."), file)
}
func (h locatorHead) digest() string { h.Revision = ""; return indexDigest(h) }
func (h locatorHead) valid() bool {
	supported := h.Version == locatorFormat || h.Version == 3 || h.ID == locatorSpenders && h.Version == outputDirectoryFormat
	if !isLocator(h.ID) || !supported || len(h.Pieces)+len(h.Runs) > 100000 || h.Revision != h.digest() {
		return false
	}
	var expected, indexed int64
	names := make(map[string]bool, len(h.Pieces)+len(h.Runs))
	for _, run := range h.Runs {
		if (h.Version == 3 && run.Compact) || !run.Search || !run.valid(h.ID) || names[run.Name] {
			return false
		}
		names[run.Name] = true
		indexed += run.Rows
	}
	for i, r := range h.Pieces {
		if (h.Version == 3 && r.Compact) || r.Search || !r.valid(h.ID) || names[r.Name] {
			return false
		}
		names[r.Name] = true
		if r.Owner == "" && locatorKeyWidth(h.ID) != 0 {
			expected += r.Rows
		}
		if i > 0 {
			prev := h.Pieces[i-1]
			if prev.Owner > r.Owner || prev.Owner == r.Owner && (r.From <= prev.To || prev.Keep != r.Keep) {
				return false
			}
		}
	}
	return expected == indexed
}

func readLocatorHead(p tableStorePin, id string) (locatorHead, error) {
	var h locatorHead
	if !isLocator(id) {
		return h, errLocatorDamage
	}
	if p.packedLocator(id) {
		b, e := p.transactionBook()
		return b.lookup(id, p.revisionFor(id)), e
	}
	data, err := recipeStoreReadBounded(locatorPath(p, id, "head.json"), locatorHeadLimit)
	if errors.Is(err, os.ErrNotExist) {
		h.ID = id
		h.Version = locatorFormat
		h.Revision = h.digest()
		return h, nil
	}
	if err != nil {
		return h, err
	}
	if json.Unmarshal(data, &h) != nil || h.ID != id || !h.valid() {
		return h, errLocatorDamage
	}
	return h, nil
}

func (h locatorHead) cleanup(p tableStorePin) error {
	if err := p.writable(); err != nil {
		return err
	}
	intentPath := locatorPath(p, h.ID, "pending.json")
	raw, err := recipeStoreReadBounded(intentPath, locatorHeadLimit)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var intent locatorIntent
	if json.Unmarshal(raw, &intent) != nil || intent.ID != h.ID || intent.Digest != indexDigest([]any{intent.ID, intent.Names}) {
		return errLocatorDamage
	}
	retained := make(map[string]bool, len(h.Pieces)+len(h.Runs))
	for _, r := range h.Runs {
		retained[r.Name] = true
	}
	for _, r := range h.Pieces {
		retained[r.Name] = true
	}
	dir := filepath.Dir(intentPath)
	if err := updateapply.CheckPath(dir); err != nil {
		return err
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return e
	}
	defer root.Close()
	for _, name := range intent.Names {
		if !recipeStoreHashValid(name) {
			return errLocatorDamage
		}
		if retained[name] {
			continue
		}
		file := name + ".loc"
		info, e := root.Lstat(file)
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() {
			return errLocatorDamage
		}
		if err := root.Remove(file); err != nil {
			return err
		}
		p.app.accountReleased(info.Size())
	}
	if err := syncDirectory(dir); err != nil {
		return err
	}
	if err := root.Remove("pending.json"); err != nil {
		return err
	}
	p.app.accountReleased(int64(len(raw)))
	return syncDirectory(dir)
}

type locatorWrite struct {
	replace locatorPiece
	inputs  []locatorPiece
	batch   *locatorPart
	bands   []locatorPiece
}

func (change *locatorWrite) save(ctx context.Context, p tableStorePin, id string) error {
	var inputs []*locatorPart
	rec := &change.replace
	for _, prior := range change.inputs {
		part, e := prior.open(p, id)
		if e != nil {
			return e
		}
		defer part.close()
		inputs = append(inputs, part)
		for height := prior.From; !rec.Search && height < rec.From; height++ {
			if e := ctx.Err(); e != nil {
				return e
			}
			b, e := part.block(height)
			if e != nil {
				return e
			}
			rec.Data -= int64(len(b))
			rec.Rows -= int64(binary.LittleEndian.Uint32(b[72:]))
		}
	}
	if change.batch != nil {
		inputs = append(inputs, change.batch)
	}
	if len(change.bands) != 0 {
		return change.publishBands(ctx, p, id, inputs)
	}
	return rec.publish(ctx, p, id, inputs)
}

// Publish a bounded number of replacement pieces together, or replace the
// reviewed track with an empty head. Re-read the head under the folder lock.
// A sync error after rename is ambiguous, so never erase either side on error.
func (h locatorHead) replace(ctx context.Context, p tableStorePin, keep []locatorPiece, adds []locatorWrite) error {
	return h.replaceAt(ctx, p, keep, adds, locatorSplitBytes)
}

func (h locatorHead) replaceAt(ctx context.Context, p tableStorePin, keep []locatorPiece, adds []locatorWrite, splitAt int64) error {
	current, err := readLocatorHead(p, h.ID)
	if err != nil {
		return err
	}
	if current.Revision != h.Revision {
		return fmt.Errorf("locator coverage changed. Review this track again")
	}
	if p.packedLocator(h.ID) {
		w, e := p.beginRangeWrite()
		if e != nil {
			return e
		}
		p.txWrite = w
		defer w.close()
	} else if err = h.cleanup(p); err != nil {
		return err
	}
	next := locatorHead{Version: locatorFormat, ID: h.ID, Pieces: slices.Clone(keep)}
	if len(keep)+len(adds) > 0 {
		next.Runs = slices.Clone(h.Runs)
		if h.ID == locatorSpenders {
			if h.Version == outputDirectoryFormat {
				next.Version = outputDirectoryFormat
			}
			for _, step := range adds {
				if step.batch != nil && step.batch.batch != nil && step.batch.batch.outputs != 0 {
					next.Version = outputDirectoryFormat
					break
				}
			}
		}
		if locatorKeyWidth(h.ID) != 0 {
			for _, a := range adds {
				if a.batch == nil || a.batch.Owner != "" || a.batch.Rows == 0 {
					continue
				}
				var runs []locatorWrite
				if p.txWrite != nil {
					next.Runs, runs = p.txWrite.planSpends(next.Runs, a.batch, splitAt)
				} else {
					next.Runs, runs = planLocatorSearch(next.Runs, a.batch, splitAt)
				}
				adds = append(adds, runs...)
			}
		}
	}
	kept := make(map[string]bool, len(keep)+len(next.Runs))
	for _, r := range next.Runs {
		kept[r.Name] = true
	}
	for _, r := range keep {
		kept[r.Name] = true
	}
	intent := locatorIntent{ID: h.ID}
	for _, r := range slices.Concat(h.Pieces, h.Runs) {
		if !kept[r.Name] {
			intent.Names = append(intent.Names, r.Name)
		}
	}
	assign := func(r *locatorPiece) {
		r.Name = indexDigest(rand.Text())
		intent.Names = append(intent.Names, r.Name)
	}
	for i := range adds {
		if len(adds[i].bands) == 0 {
			assign(&adds[i].replace)
		} else {
			for j := range adds[i].bands {
				assign(&adds[i].bands[j])
			}
		}
	}
	intent.Digest = indexDigest([]any{intent.ID, intent.Names})
	raw, err := json.Marshal(intent)
	if err != nil {
		return err
	}
	if len(raw) > locatorHeadLimit {
		return errLocatorDamage
	}
	if p.txWrite == nil {
		if err = p.save(ctx, locatorPath(p, h.ID, "pending.json"), raw); err != nil {
			return err
		}
	}
	for i := range adds {
		if err = adds[i].save(ctx, p, h.ID); err != nil {
			return err
		}
		if len(adds[i].bands) > 0 {
			for _, shard := range adds[i].bands {
				if shard.Rows > 0 {
					next.Runs = append(next.Runs, shard)
				}
			}
		} else if adds[i].replace.Search {
			next.Runs = append(next.Runs, adds[i].replace)
		} else {
			next.Pieces = append(next.Pieces, adds[i].replace)
		}
	}
	slices.SortFunc(next.Pieces, func(a, b locatorPiece) int {
		if a.Owner != b.Owner {
			return strings.Compare(a.Owner, b.Owner)
		}
		return int(a.From - b.From)
	})
	next.Revision = next.digest()
	if !next.valid() {
		return errLocatorDamage
	}
	raw, err = json.Marshal(next)
	if err != nil {
		return err
	}
	if len(raw) > locatorHeadLimit {
		return fmt.Errorf("too many separate locator ranges. Review the selected coverage")
	}
	if p.txWrite != nil {
		p.txWrite.book.putLookup(next, p.revisionFor(h.ID))
		return p.txWrite.publishLookups(ctx, h, next)
	}
	if err = p.publishLocatorHead(ctx, next, raw, h.Revision); err != nil {
		return err
	}
	if err = next.cleanup(p); err != nil {
		return fmt.Errorf("locator data saved. Disk cleanup needs a retry: %w", err)
	}
	return nil
}

// Combine groups of adjacent pieces, never across a gap or a different
// rolling owner. A lookup can binary search each run instead of opening a file
// per block. A large archive never has to be rewritten as one giant file.
func locatorCombine(prior []locatorPiece, fresh *locatorPart) ([]locatorPiece, locatorWrite) {
	out := locatorWrite{replace: fresh.locatorPiece, batch: fresh}
	r := &out.replace
	byteLimit := int64(locatorMaxPiece)
	blockLimit := locatorMaxHeights
	if r.Keep > 0 {
		byteLimit = 32 << 20
		blockLimit = 256
	}
	for len(prior) >= 7 {
		begin := len(prior) - 7
		total := *r
		fits := true
		for j := len(prior) - 1; j >= begin; j-- {
			x := prior[j]
			if x.Owner != r.Owner || x.Keep != r.Keep || x.To+1 != total.From || x.count() > max(r.count()*4, 8) ||
				bits.Len(uint(x.count())) > bits.Len(uint(r.count()))+2 {
				fits = false
				break
			}
			total.From = x.From
			total.VoutZeros = min(total.VoutZeros, x.VoutZeros)
			total.Rows += x.Rows
			total.Data += x.logicalData(fresh.id)
		}
		if !fits || total.count() > blockLimit || total.bytes(fresh.id) > byteLimit {
			break
		}
		*r = total
		out.inputs = append(slices.Clone(prior[begin:]), out.inputs...)
		prior = prior[:begin]
	}
	return prior, out
}

func (h locatorHead) append(ctx context.Context, p tableStorePin, t fieldRunTrack, b *locatorBatch) error {
	if b == nil || len(b.Blocks) == 0 || b.ID != h.ID || t.ID != h.ID {
		return errLocatorDamage
	}
	fresh := b.part(t)
	cutoff := t.From
	if t.Keep > 0 {
		cutoff = max(cutoff, fresh.To-int64(t.Keep)+1)
	}
	if fresh.From < cutoff {
		return errLocatorOrdinal
	}
	var keep, prior []locatorPiece
	var add []locatorWrite
	for _, r := range h.Pieces {
		if r.Owner != t.Owner {
			keep = append(keep, r)
			continue
		}
		if r.Keep != t.Keep {
			return fmt.Errorf("review the locator window before changing its size")
		}
		if t.Keep > 0 {
			if r.To >= fresh.From {
				return fmt.Errorf("rolling locator windows can only advance. Review the selected end")
			}
			if r.To < cutoff {
				continue
			}
			if r.From < cutoff {
				trimmed := r
				trimmed.Data, trimmed.Compact, trimmed.Packed = r.logicalData(h.ID), false, 0
				trimmed.From = cutoff
				add = append(add, locatorWrite{replace: trimmed, inputs: []locatorPiece{r}})
				continue
			}
		}
		if r.To < fresh.From {
			prior = append(prior, r)
		} else if r.From > fresh.To {
			keep = append(keep, r)
		} else {
			return fmt.Errorf("locator range already saved")
		}
	}
	if p.packedLocator(h.ID) {
		b, e := p.transactionBook()
		if e != nil {
			return e
		}
		first, last := b.rangeAt(fresh.From)
		if fresh.To > last {
			return errLocatorOrdinal
		}
		idx := sort.Search(len(prior), func(i int) bool { return prior[i].From >= first })
		keep = append(keep, prior[:idx]...)
		prior = prior[idx:]
	}
	rest, change := locatorCombine(prior, fresh)
	if fresh.Owner == "" {
		// Permanent positions have no outpoint keys. The separate search
		// run inherits the packed width from fresh during planning.
		change.replace.VoutZeros = 0
	}
	keep = append(keep, rest...)
	add = append(add, change)
	return h.replace(ctx, p, keep, add)
}

func (h locatorHead) spans(owner string) []bitcoinSpan {
	var spans []bitcoinSpan
	for _, r := range h.Pieces {
		if owner != r.Owner {
			continue
		}
		if n := len(spans); n != 0 && r.From == spans[n-1].To+1 {
			spans[n-1].To = r.To
		} else {
			spans = append(spans, bitcoinSpan{From: r.From, To: r.To})
		}
	}
	return spans
}

func (h locatorHead) position(ctx context.Context, p tableStorePin, t blockTarget) (locatorBlock, error) {
	// Permanent and rolling copies may overlap. Prefer the permanent track.
	var out locatorBlock
	for i := 0; i < len(h.Pieces); {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		owner := h.Pieces[i].Owner
		j := i + sort.Search(len(h.Pieces)-i, func(k int) bool { return h.Pieces[i+k].Owner != owner })
		left, right := i, j
		for left < right {
			mid := (left + right) / 2
			if h.Pieces[mid].To < t.Height {
				left = mid + 1
			} else {
				right = mid
			}
		}
		if left < j && h.Pieces[left].From <= t.Height {
			part, e := h.Pieces[left].open(p, h.ID)
			if e != nil {
				return out, e
			}
			data, e := part.block(t.Height, t)
			part.close()
			if e != nil {
				return out, e
			}
			out, e = decodeLocatorBlock(h.ID, data)
			if e != nil {
				return out, e
			}
			if out.hash != t.HashRaw {
				return out, errLocatorStale
			}
			return out, nil
		}
		i = j
	}
	return out, errLocatorMissing
}
