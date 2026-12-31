package main

// Positions follow block order. Permanent search runs follow key order and
// can consolidate arbitrarily sparse ranges. Small rolling windows keep their
// search data beside their positions so expiry never rewrites history.
// Both files use the same checked directories and atomic publication.
import (
	"./internal/updateapply"
	"bufio"
	"bytes"
	"container/heap"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"math/bits"
	"os"
	"slices"
	"sort"
)

const (
	locatorMagic      = "GWLOC10\x03"
	locatorV4Magic    = "GWLOC10\x04"
	locatorGroupEntry = 36 // end in the first section, SHA-256
	locatorPageEntry  = 40 // first prefix or spender page end, last prefix, SHA-256
	locatorPageRows   = 128
	locatorMaxHeights = 32768
	locatorMaxPiece   = 2 << 30
)

type locatorPiece struct {
	Search     bool `json:",omitempty"`
	Name       string
	Owner      string `json:",omitempty"`
	Keep       int    `json:",omitempty"`
	From, To   int64
	Tip        string
	Rows, Data int64
	Directory  string
	Low, High  uint32 `json:",omitempty"`
	VoutZeros  uint8  `json:",omitempty"` // common leading zero bytes in every big-endian output number
	Compact    bool   `json:",omitempty"` // v4. Old pieces retain their own encoding until replaced.
	Packed     int64  `json:",omitempty"` // physical bytes in v4 spender key pages
}

func (r locatorPiece) count() int {
	if r.Search {
		return 0
	}
	return int(r.To - r.From + 1)
}
func (r locatorPiece) pages(id string) int {
	if r.width(id) == 0 {
		return 0
	}
	return int((r.Rows + locatorPageRows - 1) / locatorPageRows)
}
func (r locatorPiece) bytes(id string) int64 {
	return int64(len(locatorMagic)) + r.Data + r.keyBytes(id) + int64(r.directorySize(id))
}
func (r locatorPiece) valid(id string) bool {
	if r.VoutZeros > 4 || r.VoutZeros > 0 && (id != locatorSpenders || !r.Search && r.Owner == "") {
		return false
	}
	if !recipeStoreHashValid(r.Name) || !recipeStoreHashValid(r.Directory) || r.From < 0 || r.To < r.From || r.To > 1<<31-1 {
		return false
	}
	if r.Rows < 0 || r.Rows > 1<<31 || r.Packed < 0 || r.Packed > r.Rows*int64(r.width(id)) ||
		(r.Packed != 0) != (r.Compact && id == locatorSpenders && r.width(id) > 0 && r.Rows > 0) {
		return false
	}
	if r.Search {
		return locatorKeyWidth(id) > 0 && r.Rows > 0 && r.Data == 0 && r.Keep == 0 && r.Owner == "" && r.Tip == "" && r.Low <= r.High && r.bytes(id) <= locatorMaxPiece
	}
	if !recipeStoreHashValid(r.Tip) || r.Low != 0 || r.High != 0 ||
		r.To-r.From >= locatorMaxHeights ||
		r.Data < int64((locatorBlockHeader-r.omit(id))*r.count()) || r.Data > locatorMaxPiece ||
		r.Keep < 0 || r.Keep > tableWindowMax || r.Keep == 0 && r.Owner != "" || r.Keep > 0 && (!recipeStoreHashValid(r.Owner) || r.count() > r.Keep) {
		return false
	}
	return r.bytes(id) <= locatorMaxPiece
}

type locatorPart struct {
	locatorPiece
	id   string
	file interface {
		io.ReaderAt
		io.Closer
	}
	batch                *locatorBatch
	dir                  []byte
	single               []byte // payload of a single-page search file, scoped to this read
	groups, keys, middle locatorLeaf
	headers              locatorHeaderWindow
}

func (r *locatorPart) close() {
	if r.headers.file != nil {
		r.headers.file.Close()
	}
	if r.file != nil {
		r.file.Close()
	}
}

func (r locatorPiece) open(p tableStorePin, id string) (*locatorPart, error) {
	if !isLocator(id) || !r.valid(id) {
		return nil, errLocatorDamage
	}
	var f interface {
		io.ReaderAt
		io.Closer
	}
	var err error
	if p.packedLocator(id) {
		if err = p.pinTransactions(); err != nil {
			return nil, err
		}
		if p.book.Format == transactionsFormat {
			f, err = p.openLocatorSection(id, r)
			if err != nil {
				return nil, err
			}
		}
	}
	if f == nil {
		path := locatorPath(p, id, r.Name+".loc")
		if err := updateapply.CheckPath(path); err != nil {
			return nil, err
		}
		loose, e := os.Open(path)
		if e != nil {
			return nil, errLocatorDamage
		}
		st, e := loose.Stat()
		if e != nil || !windowRegularFile(st) || st.Size() != r.bytes(id) {
			loose.Close()
			return nil, errLocatorDamage
		}
		f = loose
	}
	part := &locatorPart{locatorPiece: r, id: id, file: f, headers: locatorHeaderWindow{path: p.app.headersPath}}
	ok := false
	defer func() {
		if !ok {
			f.Close()
		}
	}()
	size := r.bytes(id)
	// A one-page search run fits in under 6 KiB. Read its magic, keys and
	// directory together instead of seeking to opposite ends and back.
	// The directory and the page keep their independent integrity checks.
	n := r.initialBytes(id)
	if r.Search && r.pages(id) == 1 {
		buf := make([]byte, size)
		if _, e := f.ReadAt(buf, 0); e != nil || string(buf[:len(locatorMagic)]) != r.magic() {
			return nil, errLocatorDamage
		}
		start := len(buf) - n
		part.dir = buf[start:]
		part.single = buf[len(locatorMagic):start:start]
	} else {
		var magic [len(locatorMagic)]byte
		if _, e := f.ReadAt(magic[:], 0); e != nil || string(magic[:]) != r.magic() {
			return nil, errLocatorDamage
		}
		part.dir = make([]byte, n)
		if _, e := f.ReadAt(part.dir, size-int64(len(part.dir))); e != nil {
			return nil, errLocatorDamage
		}
	}
	if recipeStoreHash(part.dir) != r.Directory {
		return nil, errLocatorDamage
	}
	ok = true
	return part, nil
}

func (r *locatorPart) block(height int64, selected ...blockTarget) ([]byte, error) {
	if height < r.From || height > r.To {
		return nil, errLocatorOrdinal
	}
	idx := int(height - r.From)
	if r.batch != nil {
		return r.batch.Blocks[idx], nil
	}
	var start uint32
	if idx > 0 {
		prev, e := r.groupEntry(idx - 1)
		if e != nil {
			return nil, e
		}
		start = binary.LittleEndian.Uint32(prev)
	}
	ent, e := r.groupEntry(idx)
	if e != nil {
		return nil, e
	}
	end := binary.LittleEndian.Uint32(ent)
	missing := r.omit(r.id)
	if idx == r.count()-1 && int64(end) != r.Data || end <= start || int64(end) > r.Data || int64(end-start)+int64(missing) > coreBlockMessageBytes || int(end-start)+missing < locatorBlockHeader {
		return nil, errLocatorDamage
	}
	data := make([]byte, int(end-start)+missing)
	if _, err := r.file.ReadAt(data[missing:], int64(len(locatorMagic))+int64(start)); err != nil {
		return nil, errLocatorDamage
	}
	if missing != 0 {
		if err := r.restore(data, height, selected); err != nil {
			return nil, err
		}
	}
	if sha256.Sum256(data) != [32]byte(ent[4:]) {
		return nil, errLocatorDamage
	}
	return data, nil
}

func (r *locatorPart) page(i int) ([]byte, error) {
	start, end, digest, err := r.keySpan(i)
	if err != nil {
		return nil, err
	}
	data := r.single
	if data == nil {
		data = make([]byte, end-start)
		if _, err = r.file.ReadAt(data, int64(len(locatorMagic))+r.Data+start); err != nil {
			return nil, errLocatorDamage
		}
	}
	if int64(len(data)) != end-start || sha256.Sum256(data) != digest {
		return nil, errLocatorDamage
	}
	return r.expandPage(i, data, nil)
}

func (r *locatorPart) eachMatch(ctx context.Context, key []byte, visit func([]byte) error) error {
	if len(key) != locatorKeyWidth(r.id) || len(key) < 4 {
		return errLocatorDamage
	}
	return r.visitKey(ctx, key, visit)
}

// A four-byte search is internal to the checked reverse TX directory. All
// outpoint searches and public transaction searches still require full keys.
func (r *locatorPart) visitKey(ctx context.Context, key []byte, visit func([]byte) error) error {
	width := r.width(r.id)
	if (len(key) != locatorKeyWidth(r.id) && !(len(key) == 4 && r.id == locatorTransactions && r.Search)) || width == 0 {
		return errLocatorDamage
	}
	var packed [36]byte
	if r.VoutZeros != 0 {
		key = r.packKey(packed[:0], key)
		if key == nil {
			// The requested output number cannot occur in this piece.
			return nil
		}
	}
	pages := r.pages(r.id)
	first, err := r.firstPage(key[:4])
	if err != nil {
		return err
	}
	for i := first; i < pages; i++ {
		bound, err := r.pageEntry(i)
		if err != nil {
			return err
		}
		if r.Packed == 0 && bytes.Compare(bound[:4], key[:4]) > 0 {
			break
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		page, err := r.page(i)
		if err != nil {
			return err
		}
		start := sort.Search(len(page)/width, func(j int) bool { return bytes.Compare(page[j*width:][:len(key)], key) >= 0 })
		for pos := start * width; pos < len(page) && bytes.Equal(page[pos:][:len(key)], key); pos += width {
			row, err := r.decodeKey(r.id, page[pos:pos+width])
			if err != nil {
				return err
			}
			if err := visit(row[:locatorRecordWidth(r.id)]); err != nil {
				return err
			}
		}
		if bytes.Compare(bound[4:8], key[:4]) > 0 {
			break
		}
	}
	return nil
}

// A merge cursor can read adjacent pages in one I/O, verifying each one
// against its own directory entry before use. Point lookups still read
// a single matching page. A sliding window may skip its expired prefix.
const locatorMergePages = 32

type locatorCursor struct {
	part                     *locatorPart
	minHeight                int64
	row, page                int
	buf, next                []byte
	buffer, pending, scratch []byte
	decoded                  locatorKey
}

func (c *locatorCursor) readPage() error {
	r := c.part
	start, end, digest, err := r.keySpan(c.page)
	if err != nil {
		return err
	}
	if c.page == 0 && r.single != nil {
		c.pending = r.single
	}
	if len(c.pending) == 0 {
		last := min(c.page+locatorMergePages, r.pages(r.id)) - 1
		until := end
		if last > c.page {
			_, until, _, err = r.keySpan(last)
			if err != nil {
				return err
			}
		}
		n := until - start
		if n <= 0 || n > int64(locatorMergePages*locatorPageRows*r.width(r.id)) {
			return errLocatorDamage
		}
		if int64(cap(c.buffer)) < n {
			c.buffer = make([]byte, n)
		}
		c.pending = c.buffer[:n]
		if _, e := r.file.ReadAt(c.pending, int64(len(locatorMagic))+r.Data+start); e != nil {
			return errLocatorDamage
		}
	}
	n := end - start
	if n > int64(len(c.pending)) || sha256.Sum256(c.pending[:n]) != digest {
		return errLocatorDamage
	}
	c.buf, err = r.expandPage(c.page, c.pending[:n], c.scratch)
	if err != nil {
		return err
	}
	if len(c.buf) > int(n) {
		c.scratch = c.buf[:0]
	}
	c.pending = c.pending[n:]
	c.page++
	return nil
}

// At most one key from each source participates in the heap. Advancing
// the smallest cursor costs logarithmic comparisons even on a deep merge.
type locatorMerge []*locatorCursor

func (m locatorMerge) Len() int           { return len(m) }
func (m locatorMerge) Less(i, j int) bool { return bytes.Compare(m[i].next, m[j].next) < 0 }
func (m locatorMerge) Swap(i, j int)      { m[i], m[j] = m[j], m[i] }
func (m *locatorMerge) Push(v any)        { *m = append(*m, v.(*locatorCursor)) }
func (m *locatorMerge) Pop() any {
	n := len(*m) - 1
	c := (*m)[n]
	(*m)[n] = nil
	*m = (*m)[:n]
	return c
}

func (c *locatorCursor) advance() error {
	r := c.part
	width, k := r.width(r.id), locatorKeyWidth(r.id)
	c.next = nil
	for c.row < int(r.Rows) {
		if r.batch != nil {
			c.next = r.batch.Keys[c.row][:locatorRecordWidth(r.id)]
		} else {
			if len(c.buf) == 0 {
				if err := c.readPage(); err != nil {
					return err
				}
			}
			row, e := r.decodeKey(r.id, c.buf[:width])
			if e != nil {
				return e
			}
			c.decoded = row
			c.next, c.buf = c.decoded[:locatorRecordWidth(r.id)], c.buf[width:]
		}
		c.row++
		h := int64(binary.BigEndian.Uint32(c.next[k:]))
		if h < r.From || h > r.To {
			return errLocatorDamage
		}
		if h >= c.minHeight {
			return nil
		}
		c.next = nil
	}
	return nil
}

func (q *locatorBatch) part(t fieldRunTrack) *locatorPart {
	slices.SortFunc(q.Keys, func(a, b locatorKey) int { return bytes.Compare(a[:], b[:]) })
	r := locatorPiece{Owner: t.Owner, Keep: t.Keep, From: q.From, To: q.From + int64(len(q.Blocks)) - 1, Tip: reverseHex(q.Blocks[len(q.Blocks)-1][:32])}
	if q.ID == locatorSpenders {
		var used uint32
		for i := range q.Keys {
			used |= binary.BigEndian.Uint32(q.Keys[i][32:])
		}
		r.VoutZeros = uint8(bits.LeadingZeros32(used) / 8)
	}
	for _, d := range q.Blocks {
		r.Data += int64(len(d))
		r.Rows += int64(binary.LittleEndian.Uint32(d[72:]))
	}
	return &locatorPart{locatorPiece: r, id: q.ID, batch: q}
}

func newLocatorMerge(parts []*locatorPart, from int64) (locatorMerge, error) {
	cursors := make(locatorMerge, 0, len(parts))
	for _, part := range parts {
		cursor := &locatorCursor{part: part, minHeight: from}
		if e := cursor.advance(); e != nil {
			return nil, e
		}
		if cursor.next != nil {
			cursors = append(cursors, cursor)
		}
	}
	heap.Init(&cursors)
	return cursors, nil
}

func (r *locatorPiece) publish(ctx context.Context, p tableStorePin, id string, parts []*locatorPart) error {
	return r.publishStream(ctx, p, id, parts, nil)
}

func (r *locatorPiece) publishStream(ctx context.Context, p tableStorePin, id string, parts []*locatorPart, stream *locatorMerge) error {
	if (len(parts) == 0 && stream == nil) || r.To < r.From || !r.Search && r.To-r.From >= locatorMaxHeights || r.bytes(id) > locatorMaxPiece {
		return errLocatorDamage
	}
	if !r.Compact {
		r.Compact = true
		r.Data -= int64(r.omit(id) * r.count())
	}
	r.Packed = 0
	if r.Data < 0 || r.bytes(id) > locatorMaxPiece {
		return errLocatorDamage
	}
	return p.saveLocatorPiece(ctx, id, r, func(dst io.Writer) error {
		w := bufio.NewWriterSize(dst, int(min(256<<10, r.bytes(id))))
		if _, err := io.WriteString(w, r.magic()); err != nil {
			return err
		}
		footer := make([]byte, 0, r.directorySize(id))
		var pos uint32
		var rows int64
		next := r.From
		for _, part := range parts {
			if r.Search {
				break
			}
			for h := max(r.From, part.From); h <= part.To; h++ {
				if err := ctx.Err(); err != nil {
					return err
				}
				if h != next || h > r.To {
					return errLocatorDamage
				}
				data, e := part.block(h)
				if e != nil {
					return e
				}
				if len(data) < locatorBlockHeader {
					return errLocatorDamage
				}
				rows += int64(binary.LittleEndian.Uint32(data[72:]))
				sum := sha256.Sum256(data) // include the original hash and both logical counts
				if id == locatorTransactions {
					if !bytes.Equal(data[68:72], data[72:76]) {
						return errLocatorDamage
					}
					if _, e = w.Write(data[32:72]); e != nil {
						return e
					}
					_, e = w.Write(data[76:])
				} else {
					_, e = w.Write(data[32:])
				}
				if e != nil {
					return e
				}
				pos += uint32(len(data) - r.omit(id))
				footer = binary.LittleEndian.AppendUint32(footer, pos)
				footer = append(footer, sum[:]...)
				next++
			}
		}
		if !r.Search && (next != r.To+1 || rows != r.Rows || int64(pos) != r.Data) {
			return errLocatorDamage
		}
		if width := r.width(id); width != 0 {
			var cursors locatorMerge
			if stream != nil {
				cursors = *stream
			} else {
				var err error
				cursors, err = newLocatorMerge(parts, r.From)
				if err != nil {
					return err
				}
			}
			buf := make([]byte, 0, locatorPageRows*width)
			var packing []byte
			for i := int64(0); i < r.Rows; i++ {
				if len(cursors) == 0 {
					return errLocatorDamage
				}
				cur := cursors[0]
				if r.Search {
					if i == 0 {
						r.Low = binary.BigEndian.Uint32(cur.next)
					}
					if i == r.Rows-1 {
						r.High = binary.BigEndian.Uint32(cur.next)
					}
				}
				buf = r.appendKey(buf, id, cur.next)
				if buf == nil {
					return errLocatorDamage
				}
				if err := cur.advance(); err != nil {
					return err
				}
				if cur.next == nil {
					heap.Pop(&cursors)
				} else if len(cursors) > 1 {
					heap.Fix(&cursors, 0)
				}
				if len(buf) == cap(buf) || i+1 == r.Rows {
					if err := ctx.Err(); err != nil {
						return err
					}
					payload := buf
					if id == locatorSpenders {
						payload = packSpenderPage(buf, width, packing)
						if len(payload) < len(buf) {
							packing = payload[:0]
						}
						r.Packed += int64(len(payload))
						footer = binary.LittleEndian.AppendUint32(footer, uint32(r.Packed))
					} else {
						footer = append(footer, buf[:4]...)
					}
					if _, err := w.Write(payload); err != nil {
						return err
					}
					sum := sha256.Sum256(payload)
					footer = append(footer, buf[len(buf)-width:][:4]...)
					footer = append(footer, sum[:]...)
					buf = buf[:0]
				}
			}
			if stream != nil {
				*stream = cursors
			} else if len(cursors) != 0 {
				return errLocatorDamage
			}
		}
		if len(footer) != r.leafBytes(id) {
			return errLocatorDamage
		}
		footer, root := r.finishDirectory(id, footer)
		if len(footer) != r.directorySize(id) {
			return errLocatorDamage
		}
		sum := sha256.Sum256(root)
		r.Directory = hex.EncodeToString(sum[:])
		if _, err := w.Write(footer); err != nil {
			return err
		}
		return w.Flush()
	})
}
