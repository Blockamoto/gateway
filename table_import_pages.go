package main

// Data-only, immutable projections for columns whose earlier provenance
// cannot be represented by a fresh Bitcoin field scan (state snapshots,
// partial locators and historical decisions). Scalar columns plug into the
// same typed Table secondary reader, sorter and lookup writer as other data.
import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

const (
	import079PageRows  = 8192
	import079PageBytes = 4 << 20
	import079MaxRow    = 32 << 20
	import079MaxDoc    = 32 << 20
	import079MaxPages  = tableSegmentPageSize * tableSegmentMaxPages
	import079Kind      = "table-import"
)

func import079Dir(root string) string { return filepath.Join(root, timelineNamespace, "import-079") }
func import079CheckPrefix(ctx context.Context, path string, size int64, digest string) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	h := sha256.New()
	for size > 0 {
		if e = ctx.Err(); e != nil {
			return e
		}
		n, e := io.CopyN(h, f, min(size, 1<<20))
		if e != nil {
			return fmt.Errorf("imported header prefix is incomplete")
		}
		size -= n
	}
	if hex.EncodeToString(h.Sum(nil)) != digest {
		return fmt.Errorf("imported header prefix changed. Check the selected chain")
	}
	return nil
}
func (j *import079Job) indexImportedKeys() error {
	s := newTableSegments(j.app)
	defer import079CloseWatches(s)
	for _, t := range j.manifest.Tables {
		if t.Rows == 0 {
			continue
		}
		for _, key := range t.Keys {
			if e := j.secondary(s, t.source(), t.Layer, key); e != nil {
				return fmt.Errorf("lookup %s.%s: %w", t.Layer, key, e)
			}
		}
	}
	return nil
}

type import079Table struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	Layer    string             `json:"layer"`
	Scope    string             `json:"scope"`
	Columns  []string           `json:"columns"`
	Keys     []string           `json:"keys,omitempty"`
	KeyRows  map[string]int64   `json:"key_rows,omitempty"`
	KeyKinds map[string]string  `json:"key_kinds,omitempty"`
	From     int64              `json:"from"`
	To       int64              `json:"to"`
	Rows     int64              `json:"rows"`
	Pages    int                `json:"pages"`
	Groups   []import079PageRef `json:"directory"`
	Revision string             `json:"revision"`
}
type import079PageRef struct {
	Digest string `json:"digest"`
	First  int64  `json:"first"`
	Count  int64  `json:"count"`
}
type import079Page struct {
	Table  string              `json:"table"`
	First  int64               `json:"first"`
	Count  int64               `json:"count"`
	Values [][]json.RawMessage `json:"values"`
}
type import079Writer struct {
	j       *import079Job
	keyCols []int
	t       import079Table
	page    import079Page
	group   []import079PageRef
	size    int
}

func (t import079Table) digest() string { t.Revision = ""; return indexDigest(t) }
func (t import079Table) source() secondarySource {
	return secondarySource{Kind: import079Kind, ID: t.ID, Revision: t.Revision}
}
func (t import079Table) coverage() secondaryCoverage {
	// Source bounds describe a historical scope, never a claim that every
	// block in that interval is present, scanned or independently verified.
	return secondaryCoverage{Partial: true, TargetTo: t.To, Coverage: []bitcoinSpan{}, SourceState: "imported"}
}
func import079PagePath(root, hash string) string {
	return filepath.Join(import079Dir(root), "pages", hash[:2], hash+".gwt")
}
func (j *import079Job) writer(layer, name, scope, columns, keys string) *import079Writer {
	if w := j.writers[layer]; w != nil {
		return w
	}
	w := &import079Writer{j: j, t: import079Table{Layer: layer, ID: secondaryHash(import079Format, j.report.Identity, layer), Name: name, Scope: scope, Columns: strings.Fields(columns), Keys: strings.Fields(keys), From: -1, To: -1}}
	w.t.KeyRows = map[string]int64{}
	w.t.KeyKinds = map[string]string{}
	for _, k := range w.t.Keys {
		w.keyCols = append(w.keyCols, slices.Index(w.t.Columns, k))
	}
	j.writers[layer] = w
	return w
}
func (w *import079Writer) span(from, to int64) {
	if w.t.From < 0 || from < w.t.From {
		w.t.From = from
	}
	if to > w.t.To {
		w.t.To = to
	}
}
func (w *import079Writer) row(values ...any) error {
	if e := w.j.ctx.Err(); e != nil {
		return e
	}
	if len(values) != len(w.t.Columns) {
		return fmt.Errorf("%s column count differs (%d, expected %d)", w.t.Name, len(values), len(w.t.Columns))
	}
	buf := make([]json.RawMessage, len(values))
	size := 0
	for i, v := range values {
		b, e := json.Marshal(v)
		if e != nil {
			return e
		}
		if len(b) > 0 && (b[0] == '[' || b[0] == '{') {
			// Preserve ordered structures losslessly as inert JSON text. The key
			// engine receives scalars only. It never interprets arbitrary objects.
			b, e = json.Marshal(string(b))
			if e != nil {
				return e
			}
		}
		buf[i] = b
		size += len(b) + 1
	}
	for i, k := range w.t.Keys {
		col := w.keyCols[i]
		if col < 0 {
			return fmt.Errorf("unknown lookup field %s", k)
		}
		if bytes.Equal(buf[col], []byte("null")) {
			continue
		}
		kind := "integer"
		switch buf[col][0] {
		case '"':
			kind = "text"
		case 'f', 't':
			kind = "boolean"
		}
		if prior := w.t.KeyKinds[k]; prior != "" && prior != kind {
			return fmt.Errorf("inconsistent key types in %s.%s", w.t.Layer, k)
		}
		w.t.KeyKinds[k] = kind
		w.t.KeyRows[k]++
	}
	if size > import079MaxRow {
		return fmt.Errorf("one %s row exceeds the import byte limit", w.t.Name)
	}
	if w.page.Count > 0 && (w.size+size > import079PageBytes || w.page.Count >= import079PageRows) {
		if e := w.flush(); e != nil {
			return e
		}
	}
	if w.page.Count == 0 {
		w.page = import079Page{Table: w.t.ID, First: w.t.Rows, Values: make([][]json.RawMessage, len(values))}
	}
	for i, v := range buf {
		w.page.Values[i] = append(w.page.Values[i], v)
	}
	w.page.Count++
	w.t.Rows++
	w.size += size
	return nil
}
func (w *import079Writer) save(payload []byte) (string, error) {
	h := import079Sum(payload)
	if e := import079Put(import079PagePath(w.j.root, h), payload, w.j.compare); e != nil {
		return "", e
	}
	return h, nil
}
func (w *import079Writer) flush() error {
	if w.page.Count == 0 {
		return nil
	}
	if w.t.Pages >= import079MaxPages {
		return fmt.Errorf("%s exhausted its page budget. Nothing was published", w.t.Name)
	}
	if !w.j.compare {
		if e := w.j.space(); e != nil {
			return e
		}
	}
	var buf bytes.Buffer
	z, e := zlib.NewWriterLevel(&buf, zlib.BestSpeed)
	if e != nil {
		return e
	}
	if e = json.NewEncoder(z).Encode(w.page); e != nil {
		return e
	}
	if e = z.Close(); e != nil {
		return e
	}
	h, e := w.save(buf.Bytes())
	if e != nil {
		return e
	}
	w.group = append(w.group, import079PageRef{h, w.page.First, w.page.Count})
	w.t.Pages++
	w.page = import079Page{}
	w.size = 0
	if len(w.group) == tableSegmentPageSize {
		return w.seal()
	}
	return nil
}
func (w *import079Writer) seal() error {
	if len(w.group) == 0 {
		return nil
	}
	data, e := json.Marshal(w.group)
	if e != nil {
		return e
	}
	h, e := w.save(data)
	if e != nil {
		return e
	}
	first := w.group[0].First
	w.t.Groups = append(w.t.Groups, import079PageRef{h, first, w.t.Rows - first})
	w.group = nil
	return nil
}
func (w *import079Writer) close() error {
	if e := w.flush(); e != nil {
		return e
	}
	if e := w.seal(); e != nil {
		return e
	}
	if w.t.From < 0 {
		w.span(0, w.j.report.Headers-1)
	}
	w.t.Keys = slices.DeleteFunc(w.t.Keys, func(k string) bool { return w.t.KeyRows[k] == 0 })
	w.t.Revision = w.t.digest()
	if e := w.t.validate(w.j.report.Identity, w.j.report.Headers-1); e != nil {
		return e
	}
	w.j.manifest.Tables = append(w.j.manifest.Tables, w.t)
	return nil
}
func (t import079Table) validate(identity string, tip int64) error {
	bad := fmt.Errorf("invalid imported table %q", t.Name)
	if t.ID != secondaryHash(import079Format, identity, t.Layer) || t.Layer == "" || t.Name == "" || len(t.Name) > 384 || len(t.Columns) == 0 || len(t.Columns) > 128 || t.From < 0 || t.From > t.To || t.To > tip || t.Pages < 0 || t.Pages > import079MaxPages || len(t.Groups) != (t.Pages+tableSegmentPageSize-1)/tableSegmentPageSize || t.digest() != t.Revision {
		return bad
	}
	for i, col := range t.Columns {
		if len(col) == 0 || len(col) > 128 || slices.Contains(t.Columns[:i], col) {
			return bad
		}
	}
	for _, key := range t.Keys {
		if !slices.Contains(t.Columns, key) || t.KeyRows[key] < 1 || t.KeyRows[key] > t.Rows || !slices.Contains([]string{"text", "integer", "boolean"}, t.KeyKinds[key]) {
			return bad
		}
	}
	var n int64
	for _, g := range t.Groups {
		if !validHash(g.Digest) || g.First != n || g.Count < 1 || g.Count > tableSegmentPageSize*import079PageRows {
			return bad
		}
		n += g.Count
	}
	if n != t.Rows {
		return bad
	}
	return nil
}
func import079Data(root, hash string, max int64) ([]byte, error) {
	if !validHash(hash) {
		return nil, fmt.Errorf("invalid imported page identity")
	}
	b, e := import079Read(import079PagePath(root, hash), max)
	if e != nil || import079Sum(b) != hash {
		return nil, fmt.Errorf("missing or damaged imported page")
	}
	return b, nil
}
func (t import079Table) refs(root string, n int) ([]import079PageRef, error) {
	if n < 0 || n >= len(t.Groups) {
		return nil, fmt.Errorf("outside saved page directory")
	}
	g := t.Groups[n]
	b, e := import079Data(root, g.Digest, 256<<10)
	if e != nil {
		return nil, e
	}
	var refs []import079PageRef
	if e = json.Unmarshal(b, &refs); e != nil || len(refs) != min(tableSegmentPageSize, t.Pages-n*tableSegmentPageSize) {
		return nil, fmt.Errorf("invalid saved page directory")
	}
	next := g.First
	for _, ref := range refs {
		if ref.First != next || ref.Count < 1 || ref.Count > import079PageRows || !validHash(ref.Digest) {
			return nil, fmt.Errorf("invalid imported row positions")
		}
		next += ref.Count
	}
	if next != g.First+g.Count {
		return nil, fmt.Errorf("page directory total mismatch")
	}
	return refs, nil
}
func (t import079Table) openPage(ctx context.Context, root string, ref import079PageRef) (import079Page, error) {
	var p import079Page
	if e := ctx.Err(); e != nil {
		return p, e
	}
	b, e := import079Data(root, ref.Digest, import079MaxRow+1<<20)
	if e != nil {
		return p, e
	}
	z, e := zlib.NewReader(bytes.NewReader(b))
	if e != nil {
		return p, e
	}
	defer z.Close()
	const lim = import079MaxRow + 1<<20
	raw, e := io.ReadAll(io.LimitReader(z, lim+1))
	if e != nil || len(raw) > lim {
		return p, fmt.Errorf("incomplete imported column data")
	}
	if e = json.Unmarshal(raw, &p); e != nil || p.First != ref.First || p.Count != ref.Count || p.Table != t.ID || len(p.Values) != len(t.Columns) {
		return p, fmt.Errorf("incorrect column identities")
	}
	for _, c := range p.Values {
		if int64(len(c)) != p.Count {
			return p, fmt.Errorf("incomplete imported column")
		}
	}
	return p, ctx.Err()
}
func import079Cell(b json.RawMessage) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var item any
	if e := dec.Decode(&item); e != nil {
		return nil, e
	}
	if _, e := secondaryScalar(item); e != nil {
		return nil, e
	}
	return item, nil
}
func (p import079Page) column(t import079Table, key string) (secondaryRows, error) {
	idx := slices.Index(t.Columns, key)
	if idx < 0 {
		return secondaryRows{}, fmt.Errorf("unknown imported field")
	}
	check := func(row uint32) error {
		if int64(row) >= p.Count {
			return fmt.Errorf("outside imported rows")
		}
		return nil
	}
	return secondaryRows{Count: uint32(p.Count), At: func(i uint32) (any, error) {
		if e := check(i); e != nil {
			return nil, e
		}
		return import079Cell(p.Values[idx][i])
	}, Locate: func(i uint32) (bitcoinRow, error) {
		if e := check(i); e != nil {
			return nil, e
		}
		out := bitcoinRow{"import_row": p.First + int64(i), "import_table": t.ID}
		for _, field := range []string{"height", "block_hash", "tx_index", "txid", "input_index", "output_index", "item_index", "occurrence", "inscription_id", "coordinate", "position", "address", "district", "parcel"} {
			if k := slices.Index(t.Columns, field); k >= 0 {
				v, e := import079Cell(p.Values[k][i])
				if e != nil {
					return nil, e
				}
				if v != nil {
					out[field] = v
				}
			}
		}
		return out, nil
	}}, nil
}
func (t import079Table) secondaryData(root string) secondaryData {
	seq := &secondarySequence{count: t.Pages}
	for i := 0; i < t.Pages/tableSegmentPageSize; i++ {
		seq.pages = append(seq.pages, t.Groups[i].Digest)
	}
	seq.proofs = extendSecondaryProofs(nil, seq.pages)
	// A single verified directory page is enough to compare an unsealed
	// prefix. Never cache decoded column data or share pages across opens.
	var mu sync.Mutex
	cachedGroup := -1
	var refs []import079PageRef
	seq.at = func(i int) (secondaryPart, error) {
		if i < 0 || i >= t.Pages {
			return secondaryPart{}, errSecondaryShard
		}
		group := i / tableSegmentPageSize
		mu.Lock()
		if cachedGroup != group {
			current, e := t.refs(root, group)
			if e != nil {
				mu.Unlock()
				return secondaryPart{}, e
			}
			refs, cachedGroup = current, group
		}
		ref := refs[i%tableSegmentPageSize]
		mu.Unlock()
		return secondaryPart{Revision: ref.Digest, Open: func(ctx context.Context, table, field string) (secondaryRows, error) {
			if table != t.Layer {
				return secondaryRows{}, fmt.Errorf("unknown imported table")
			}
			p, e := t.openPage(ctx, root, ref)
			if e != nil {
				return secondaryRows{}, e
			}
			return p.column(t, field)
		}, batch: func(ctx context.Context) (func(context.Context, string, string) (secondaryRows, error), error) {
			p, e := t.openPage(ctx, root, ref)
			if e != nil {
				return nil, e
			}
			return func(ctx context.Context, table, field string) (secondaryRows, error) {
				if table != t.Layer {
					return secondaryRows{}, fmt.Errorf("incorrect imported table")
				}
				return p.column(t, field)
			}, nil
		}}, nil
	}
	return secondaryData{From: t.From, To: t.To, Scope: t.coverage(), Fields: map[string][]string{t.Layer: t.Columns}, sequence: seq}
}

// Only a completed receipt activates a table. The historical header prefix
// must still be byte-identical even when there are newer blocks at the tip.
func (a *app) importedTablesLocked(ctx context.Context, root string) (*import079ManifestData, error) {
	file := filepath.Join(import079Dir(root), import079Manifest)
	b, e := import079Read(file, import079MaxDoc)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	digest, e := import079Read(filepath.Join(import079Dir(root), "receipt.sha256"), 64)
	if e != nil || import079Sum(b) != string(digest) {
		return nil, fmt.Errorf("import receipt incomplete or damaged")
	}
	var m import079ManifestData
	if e = json.Unmarshal(b, &m); e != nil || m.Format != import079Format || !validHash(m.Identity) || !validHash(m.HeaderDigest) || m.Height < 0 || m.Height >= import079MaxHeaders/80 || len(m.Tables) > 4096 {
		return nil, fmt.Errorf("unsupported import receipt")
	}
	t, e := a.blockHashTargetLocked(m.Height)
	if e != nil || !t.LocalHeader || t.HashDisplay != m.Tip {
		return nil, fmt.Errorf("import does not match these verified headers")
	}
	if e = import079CheckPrefix(ctx, a.headersPath, (m.Height+1)*80, m.HeaderDigest); e != nil {
		return nil, e
	}
	for i, t := range m.Tables {
		if e = t.validate(m.Identity, m.Height); e != nil {
			return nil, e
		}
		if i > 0 && t.ID <= m.Tables[i-1].ID {
			return nil, fmt.Errorf("duplicate import identities")
		}
	}
	return &m, nil
}
func (a *app) openImportedLocked(ctx context.Context, pin tableStorePin, src secondarySource) (secondaryData, error) {
	m, e := a.importedTablesLocked(ctx, pin.path)
	if e != nil {
		return secondaryData{}, e
	}
	if m != nil {
		for _, t := range m.Tables {
			if t.source() == src {
				return t.secondaryData(pin.path), nil
			}
		}
	}
	return secondaryData{}, fmt.Errorf("reopen this imported table. Its source has changed")
}
func (s *tableSegments) importOptions(ctx context.Context) ([]secondaryOption, error) {
	s.app.headerChainMu.RLock()
	defer s.app.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	root, e := s.app.tableIndexRoot()
	if e != nil {
		return nil, e
	}
	m, e := s.app.importedTablesLocked(ctx, root)
	if e != nil || m == nil {
		return nil, e
	}
	var out []secondaryOption
	for _, t := range m.Tables {
		if t.Rows > 0 {
			out = append(out, secondaryOption{t.source(), t.coverage(), t.From, t.To, "Imported · " + t.Name, "partial"})
		}
	}
	return out, nil
}
