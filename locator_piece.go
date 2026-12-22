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
	locatorGroupEntry = 36 // end in the first section, SHA-256
	locatorPageEntry  = 40 // first/last 32 prefix bits, SHA-256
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
	return int64(len(locatorMagic)) + r.Data + r.Rows*int64(r.width(id)) + int64(r.directorySize(id))
}
func (r locatorPiece) valid(id string) bool {
	if r.VoutZeros > 4 || r.VoutZeros > 0 && (id != locatorSpenders || !r.Search && r.Owner == "") {
		return false
	}
	if !recipeStoreHashValid(r.Name) || !recipeStoreHashValid(r.Directory) || r.From < 0 || r.To < r.From || r.To > 1<<31-1 {
		return false
	}
	if r.Search {
		return locatorKeyWidth(id) > 0 && r.Rows > 0 && r.Rows <= 1<<31 && r.Data == 0 && r.Keep == 0 && r.Owner == "" && r.Tip == "" && r.Low <= r.High && r.bytes(id) <= locatorMaxPiece
	}
	if !recipeStoreHashValid(r.Tip) || r.Low != 0 || r.High != 0 ||
		r.To-r.From >= locatorMaxHeights ||
		r.Rows < 0 || r.Rows > 1<<31 || r.Data < int64(locatorBlockHeader*r.count()) || r.Data > locatorMaxPiece ||
		r.Keep < 0 || r.Keep > tableWindowMax || r.Keep == 0 && r.Owner != "" || r.Keep > 0 && (!recipeStoreHashValid(r.Owner) || r.count() > r.Keep) {
		return false
	}
	return r.bytes(id) <= locatorMaxPiece
}

type locatorPart struct {
	locatorPiece
	id                   string
	file                 *os.File
	batch                *locatorBatch
	dir                  []byte
	groups, keys, middle locatorLeaf
}

func (r *locatorPart) close() {
	if r.file != nil {
		r.file.Close()
	}
}

func (r locatorPiece) open(p tableStorePin, id string) (*locatorPart, error) {
	if !isLocator(id) || !r.valid(id) {
		return nil, errLocatorDamage
	}
	path := locatorPath(p, id, r.Name+".loc")
	if err := updateapply.CheckPath(path); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errLocatorDamage
	}
	part := &locatorPart{locatorPiece: r, id: id, file: f}
	ok := false
	defer func() {
		if !ok {
			f.Close()
		}
	}()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() != r.bytes(id) {
		return nil, errLocatorDamage
	}
	var magic [len(locatorMagic)]byte
	if _, e := f.ReadAt(magic[:], 0); e != nil || string(magic[:]) != locatorMagic {
		return nil, errLocatorDamage
	}
	n := r.initialBytes(id)
	part.dir = make([]byte, n)
	if _, e := f.ReadAt(part.dir, st.Size()-int64(len(part.dir))); e != nil || recipeStoreHash(part.dir) != r.Directory {
		return nil, errLocatorDamage
	}
	ok = true
	return part, nil
}

func (r *locatorPart) block(height int64) ([]byte, error) {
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
	if idx == r.count()-1 && int64(end) != r.Data || end <= start || int64(end) > r.Data || end-start > coreBlockMessageBytes || end-start < locatorBlockHeader {
		return nil, errLocatorDamage
	}
	data := make([]byte, end-start)
	if _, err := r.file.ReadAt(data, int64(len(locatorMagic))+int64(start)); err != nil || sha256.Sum256(data) != [32]byte(ent[4:]) {
		return nil, errLocatorDamage
	}
	return data, nil
}

func (r *locatorPart) page(i int) ([]byte, error) {
	if i < 0 || i >= r.pages(r.id) || r.file == nil {
		return nil, errLocatorDamage
	}
	width := r.width(r.id)
	first := int64(i) * locatorPageRows
	ent, e := r.pageEntry(i)
	if e != nil {
		return nil, e
	}
	data := make([]byte, int(min(locatorPageRows, r.Rows-first))*width)
	if _, err := r.file.ReadAt(data, int64(len(locatorMagic))+r.Data+first*int64(width)); err != nil || sha256.Sum256(data) != [32]byte(ent[8:]) {
		return nil, errLocatorDamage
	}
	return data, nil
}

func (r *locatorPart) eachMatch(ctx context.Context, key []byte, visit func([]byte) error) error {
	width := r.width(r.id)
	if len(key) != locatorKeyWidth(r.id) || width == 0 {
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
		if bytes.Compare(bound[:4], key[:4]) > 0 {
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
	part            *locatorPart
	minHeight       int64
	row, page       int
	buf, next       []byte
	buffer, pending []byte
	decoded         locatorKey
}

func (c *locatorCursor) readPage() error {
	r := c.part
	width := r.width(r.id)
	if width == 0 || r.file == nil || c.page >= r.pages(r.id) {
		return errLocatorDamage
	}
	if len(c.pending) == 0 {
		first := int64(c.page) * locatorPageRows
		n := int(min(locatorMergePages*locatorPageRows, r.Rows-first)) * width
		if cap(c.buffer) < n {
			c.buffer = make([]byte, n)
		}
		c.pending = c.buffer[:n]
		if _, e := r.file.ReadAt(c.pending, int64(len(locatorMagic))+r.Data+first*int64(width)); e != nil {
			return errLocatorDamage
		}
	}
	entry, e := r.pageEntry(c.page)
	if e != nil {
		return e
	}
	n := min(locatorPageRows*width, len(c.pending))
	if sha256.Sum256(c.pending[:n]) != [32]byte(entry[8:]) {
		return errLocatorDamage
	}
	c.buf, c.pending = c.pending[:n], c.pending[n:]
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
	return p.publish(ctx, locatorPath(p, id, r.Name+".loc"), r.bytes(id), func(dst io.Writer) error {
		w := bufio.NewWriterSize(dst, int(min(256<<10, r.bytes(id))))
		if _, err := io.WriteString(w, locatorMagic); err != nil {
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
				if _, e = w.Write(data); e != nil {
					return e
				}
				sum := sha256.Sum256(data)
				pos += uint32(len(data))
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
					if _, err := w.Write(buf); err != nil {
						return err
					}
					sum := sha256.Sum256(buf)
					footer = append(footer, buf[:4]...)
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
