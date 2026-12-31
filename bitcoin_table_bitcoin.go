package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
)

// A bounded snapshot of Bitcoin source fields. Table's formula workbooks and
// the optional materialized Block hash column have independent lifetimes.
// All references below are ordinals in original wire order, never display
// ranks. Fields that need the same script bytes share a single blob.
const (
	bitcoinFieldMaxBlocks = 512
	bitcoinFieldMaxBytes  = 64 << 20
	bitcoinFieldSchema    = 1
	bitcoinFieldFile      = "bitcoin.bin"
)

var bitcoinFieldNames = []string{"header", "block", "transactions", "inputs", "outputs", "value_sats", "script_pubkey", "script_sig", "witnesses", "operations"}
var bitcoinMaskNames = append(slices.Clone(bitcoinFieldNames), bitcoinColumnNames...)

type bitcoinFields uint32

func (f bitcoinFields) has(name string) bool {
	i := slices.Index(bitcoinMaskNames, name)
	return i >= 0 && f&(1<<i) != 0
}

func (f bitcoinFields) names() []string {
	var names []string
	for _, name := range bitcoinMaskNames {
		if f.has(name) {
			names = append(names, name)
		}
	}
	return names
}

func parseBitcoinFields(names []string) (bitcoinFields, error) {
	var fields bitcoinFields
	for _, name := range names {
		i := slices.Index(bitcoinMaskNames, name)
		if i < 0 || fields.has(name) {
			return 0, fmt.Errorf("unknown or repeated Bitcoin field %q", name)
		}
		fields |= 1 << i
	}
	if !fields.has("header") {
		return 0, fmt.Errorf("include header for the selected chain identity")
	}
	for _, dep := range [][2]string{{"inputs", "transactions"}, {"outputs", "transactions"}, {"value_sats", "outputs"}, {"script_pubkey", "outputs"}, {"script_sig", "inputs"}, {"witnesses", "inputs"}} {
		if fields.has(dep[0]) && !fields.has(dep[1]) {
			return 0, fmt.Errorf("%s requires %s", dep[0], dep[1])
		}
	}
	if fields.has("operations") && !fields.has("script_sig") && !fields.has("script_pubkey") && !fields.has("witnesses") {
		return 0, fmt.Errorf("operations requires a selected script or witness field")
	}
	return fields, fields.validateColumns()
}

type bitcoinFieldMeta struct {
	Magic            [8]byte
	Schema, Verifier uint32
	Genesis          [32]byte
	From, To         int64
	Fields           bitcoinFields
}

func newBitcoinFieldMeta(from, to int64, f bitcoinFields) bitcoinFieldMeta {
	g, _ := displayHashRaw(genesisHashDisplay)
	return bitcoinFieldMeta{[8]byte{'G', 'W', 'B', 'T', 'C', 'F', 'L', 'D'}, bitcoinFieldSchema, blockVerifierVersion, g, from, to, f}
}

type bitcoinHeaderRecord struct {
	Header                     [80]byte
	Length, BodyStart, TxCount uint32
	// Beginning of each scope in this height, even for sparse gaps.
	Start [5]uint32
}
type bitcoinTxRecord struct {
	TxID                                             [32]byte
	Block, Index, Offset, Length, Stripped, Locktime uint32
	Version                                          int32
	InputCount, OutputCount, InputStart, OutputStart uint32
}
type bitcoinScriptRecord struct{ Offset, Size, Blob uint32 }
type bitcoinInputRecord struct {
	Prev                                             [32]byte
	Vout, Tx, Index, Offset, Length, Sequence, Items uint32
	Script                                           bitcoinScriptRecord
}
type bitcoinOutputRecord struct {
	Tx, Index, Offset, Length uint32
	Script                    bitcoinScriptRecord
	Eligible                  uint8
}
type bitcoinWitnessRecord struct {
	Input, Index, Offset uint32
	Item                 bitcoinScriptRecord
	Candidate            uint8
}

const (
	bitcoinOpInput uint32 = iota
	bitcoinOpOutput
	bitcoinOpWitness
)

// The order directories retain *all* occurrences, including repeated IDs.
// The outpoint lookup uses the encoded prevout, not transaction row order.
type bitcoinFieldSet struct {
	pruned        []byte // Missing spent output fields, indexed by the original position.
	columnDigests []byte
	additional    bitcoinFields
	segments      map[int64]*bitcoinFieldSet
	meta          bitcoinFieldMeta
	headers       []bitcoinHeaderRecord
	transactions  []bitcoinTxRecord
	inputs        []bitcoinInputRecord
	outputs       []bitcoinOutputRecord
	amounts       []uint64
	witnesses     []bitcoinWitnessRecord
	// Each operation is (source ordinal << 2 | kind, token index, script offset).
	operations          []uint32
	blobs               []byte
	txOrder, inputOrder []uint32
}

func (s *bitcoinFieldSet) vectors() []any {
	return []any{&s.headers, &s.transactions, &s.inputs, &s.outputs, &s.amounts, &s.witnesses, &s.operations, &s.blobs, &s.txOrder, &s.inputOrder}
}
func (s *bitcoinFieldSet) cursor() [5]uint32 {
	return [5]uint32{uint32(len(s.transactions)), uint32(len(s.inputs)), uint32(len(s.outputs)), uint32(len(s.witnesses)), uint32(len(s.operations) / 3)}
}
func (s *bitcoinFieldSet) size() int {
	// Account for the sorted references even before they are populated.
	return binary.Size(s.meta) + 10*4 + sha256.Size + binary.Size(s.headers) + binary.Size(s.transactions) + binary.Size(s.inputs) + binary.Size(s.outputs) + binary.Size(s.amounts) + binary.Size(s.witnesses) + len(s.operations)*4 + len(s.blobs) + 4*(len(s.transactions)+len(s.inputs))
}

var errBitcoinFieldSize = errors.New("Bitcoin fields exceed 64 MiB. Choose fewer heights or fields")

func (s *bitcoinFieldSet) script(ctx context.Context, b *blockView, offset, size int, source, index uint32, keep bool) (bitcoinScriptRecord, error) {
	field := bitcoinScriptRecord{Offset: uint32(offset), Size: uint32(size)}
	if !keep {
		return field, nil
	}
	if offset < 0 || size < 0 || offset > len(b.verifiedRaw)-size {
		return field, fmt.Errorf("script outside the verified block")
	}
	raw := b.verifiedRaw[offset : offset+size]
	if s.meta.Fields.has("block") {
		field.Blob = s.headers[len(s.headers)-1].BodyStart + field.Offset
	} else {
		field.Blob = uint32(len(s.blobs))
		s.blobs = append(s.blobs, raw...)
	}
	if s.meta.Fields.scope("operations") {
		for pos, token := 0, uint32(0); pos < len(raw); token++ {
			if token%4096 == 0 {
				if err := ctx.Err(); err != nil {
					return field, err
				}
				if s.size() > bitcoinFieldMaxBytes {
					return field, errBitcoinFieldSize
				}
			}
			s.operations = append(s.operations, index<<2|source, token, uint32(pos))
			t := recipeStreamScriptHeader(raw, pos)
			if !t.valid {
				break
			}
			pos = t.end
		}
	}
	return field, nil
}

func (s *bitcoinFieldSet) addWitness(ctx context.Context, b *blockView, in *inputView, ordinal uint32) error {
	p := byteParser{b: b.verifiedRaw, off: in.witnessOffset}
	count, _, err := p.varIntRaw()
	if err != nil || count != uint64(len(in.Witness)) {
		return fmt.Errorf("inconsistent witness count")
	}
	candidate := tableWitnessScriptCandidate(in.Witness)
	for i, item := range in.Witness {
		if i%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
			if s.size() > bitcoinFieldMaxBytes {
				return errBitcoinFieldSize
			}
		}
		w := bitcoinWitnessRecord{Input: ordinal, Index: uint32(i), Offset: uint32(p.off)}
		if i == candidate {
			w.Candidate = 1
		}
		n, _, err := p.varIntRaw()
		if err != nil || n > uint64(p.remaining()) || int(n) != len(item)/2 {
			return fmt.Errorf("inconsistent witness length")
		}
		w.Item, err = s.script(ctx, b, p.off, int(n), bitcoinOpWitness, uint32(len(s.witnesses)), true)
		if err != nil {
			return err
		}
		p.off += int(n)
		s.witnesses = append(s.witnesses, w)
	}
	return nil
}

func bitcoinOutputEligible(height int64, script []byte) bool {
	return height > 0 && len(script) <= 10000 && (len(script) == 0 || script[0] != 0x6a)
}

func (s *bitcoinFieldSet) addBody(ctx context.Context, b *blockView) error {
	return s.addProjectedBody(ctx, b, nil)
}
func (s *bitcoinFieldSet) addProjectedBody(ctx context.Context, b *blockView, group *fieldProjectionGroup) error {
	fields := s.meta.Fields.readMask()
	slot := len(s.headers) - 1
	h := &s.headers[slot]
	if !integrityVerified(*b) || b.verifiedRawProof == nil || len(b.verifiedRaw) < 81 || !bytes.Equal(h.Header[:], b.verifiedRaw[:80]) || b.Height != s.meta.From+int64(slot) {
		return fmt.Errorf("Bitcoin body does not match its selected header")
	}
	h.Length = uint32(len(b.verifiedRaw))
	h.TxCount = uint32(len(b.Transactions))
	if group != nil && group.only {
		return group.project(ctx, b)
	}
	if s.meta.Fields.has("expanded") {
		sum := sha256.Sum256(b.verifiedRaw)
		s.columnDigests = append(s.columnDigests, sum[:]...)
	}
	if fields.has("block") {
		h.BodyStart = uint32(len(s.blobs))
		s.blobs = append(s.blobs, b.verifiedRaw...)
	}
	if !fields.has("transactions") {
		return nil
	}
	column := s.columnProjection(ctx, b, slot, fields)
	if group != nil {
		return group.project(ctx, b, column)
	}
	return projectTableRows(ctx, b, column)
}

func (s *bitcoinFieldSet) columnProjection(ctx context.Context, b *blockView, slot int, fields bitcoinFields) tableProjection {
	var ordinal uint32
	roles := outputColumnRoles(s.meta.Fields)
	var outputRows *indexRows
	if roles != 0 {
		program, _ := ctx.Value(columnProgramKey{}).(*indexProgram)
		if program == nil {
			program = outputColumnProgram
		}
		outputRows = beginIndex(b, program)
	}
	var field tableProjection
	field.transaction = func(tx *transactionView) error {
		if s.size() > bitcoinFieldMaxBytes {
			return errBitcoinFieldSize
		}
		j := tx.Index
		if outputRows != nil {
			outputRows.tx(tx)
			if outputRows.program.childTx(&outputRows.Row) != uint64(j) || outputRows.Err != nil {
				return errTableSegmentDamage
			}
		}
		id, err := displayHashRaw(tx.TxID)
		if err != nil {
			return err
		}
		ordinal = uint32(len(s.transactions))
		s.transactions = append(s.transactions, bitcoinTxRecord{
			TxID: id, Block: uint32(slot), Index: uint32(j), Offset: uint32(tx.wireOffset), Length: uint32(tx.Size), Stripped: uint32(tx.StrippedSize),
			Version: tx.Version, Locktime: tx.LockTime, InputCount: uint32(len(tx.Inputs)), OutputCount: uint32(len(tx.Outputs)),
			InputStart: uint32(len(s.inputs)), OutputStart: uint32(len(s.outputs)),
		})
		return nil
	}
	if fields.has("inputs") {
		field.input = func(tx *transactionView, i int, in *inputView) error {
			var err error
			row := bitcoinInputRecord{Tx: ordinal, Index: uint32(i), Offset: uint32(in.wireOffset), Length: uint32(tableInputBytes(in)), Vout: in.PrevVout, Sequence: in.Sequence, Items: uint32(len(in.Witness))}
			if in.Coinbase {
				row.Vout = math.MaxUint32
			} else {
				row.Prev, err = displayHashRaw(in.PrevTxID)
				if err != nil {
					return err
				}
			}
			row.Script, err = s.script(ctx, b, in.scriptOffset, len(in.ScriptSig)/2, bitcoinOpInput, uint32(len(s.inputs)), fields.has("script_sig"))
			if err != nil {
				return err
			}
			s.inputs = append(s.inputs, row)
			return nil
		}
	}
	if fields.has("outputs") {
		field.output = func(tx *transactionView, i int, out *outputView) error {
			var err error
			row := bitcoinOutputRecord{Tx: ordinal, Index: uint32(i), Offset: uint32(out.wireOffset), Length: uint32(8 + tableScriptBytes(out.ScriptPubKey))}
			value, at, size := out.ValueSats, out.scriptOffset, len(out.ScriptPubKey)/2
			if outputRows != nil {
				value, at, size, err = outputRows.outputFields(i, out, roles)
				if err != nil {
					return err
				}
				outputRows.V[rvPriorOutput] += uint64(out.wireBytes)
			}
			row.Script, err = s.script(ctx, b, at, size, bitcoinOpOutput, uint32(len(s.outputs)), fields.has("script_pubkey"))
			if err != nil {
				return err
			}
			// Eligibility only. The script may still enforce additional conditions.
			if bitcoinOutputEligible(b.Height, b.verifiedRaw[row.Script.Offset:row.Script.Offset+row.Script.Size]) {
				row.Eligible = 1
			}
			s.outputs = append(s.outputs, row)
			if fields.has("value_sats") {
				s.amounts = append(s.amounts, value)
			}

			return nil
		}
	}
	if fields.has("witnesses") || outputRows != nil {
		field.endTx = func(tx *transactionView) error {
			if outputRows != nil {
				outputRows.V[rvTxBefore] += uint64(tx.Size)
			}
			// Witness vectors follow all outputs on the wire.
			if fields.has("witnesses") && tx.Segwit {
				for i := range tx.Inputs {
					if err := s.addWitness(ctx, b, &tx.Inputs[i], s.transactions[ordinal].InputStart+uint32(i)); err != nil {
						return err
					}
				}
			}
			return nil
		}
	}
	return field
}

func (s *bitcoinFieldSet) txLess(a, b uint32) bool {
	x, y := &s.transactions[a], &s.transactions[b]
	if x.TxID != y.TxID {
		return bytes.Compare(x.TxID[:], y.TxID[:]) < 0
	}
	return a < b
}
func (s *bitcoinFieldSet) inputLess(a, b uint32) bool {
	x, y := &s.inputs[a], &s.inputs[b]
	if x.Prev != y.Prev {
		return bytes.Compare(x.Prev[:], y.Prev[:]) < 0
	}
	if x.Vout != y.Vout {
		return x.Vout < y.Vout
	}
	return a < b
}
func bitcoinOrder(n int, less func(uint32, uint32) bool) []uint32 {
	v := make([]uint32, n)
	for i := range v {
		v[i] = uint32(i)
	}
	sort.Slice(v, func(i, j int) bool { return less(v[i], v[j]) })
	return v
}

// Read the bounded source interval under one chain lock. Opening and checking
// headers.bin for every height dominated long header-only runs on Windows.
// Release before any body lookup. Publication still rechecks the entire saved
// interval against the current selected chain under the publication locks.
func (a *app) tableHeaderBatch(ctx context.Context, from, to int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !bitcoinFieldBounds(from, to) {
		return nil, fmt.Errorf("invalid Bitcoin field interval")
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	return a.tableHeaderBatchLocked(from, to)
}

func (a *app) tableHeaderBatchLocked(from, to int64) ([]byte, error) {
	v, err := a.openBlockHashesLocked()
	if err != nil {
		return nil, err
	}
	defer v.close()
	if to >= v.headerCount {
		return nil, fmt.Errorf("selected local header unavailable at height %d", max(from, v.headerCount))
	}
	data := make([]byte, (to-from+1)*80)
	if _, err := v.headers.ReadAt(data, from*80); err != nil {
		return nil, err
	}
	return data, nil
}

// appendBitcoinHeight stages one height. The ordinary Table view can retain
// sparse header-only rows. A segmented run instead stops before the first
// gap or over-budget row, without retrying an entire chunk.
func (a *app) appendBitcoinHeight(ctx context.Context, s *bitcoinFieldSet, h int64, headers []byte, saved *bitcoinFieldSet, peers *tablePeerBudget, group *fieldProjectionGroup) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	start := (h - s.meta.From) * 80
	header := headers[start : start+80 : start+80]
	s.headers = append(s.headers, bitcoinHeaderRecord{Header: [80]byte(header), Start: s.cursor()})
	if s.meta.Fields.body() {
		hash := hash256(header)
		target := blockTarget{Height: h, HashDisplay: reverseHex(hash[:]), HashRaw: hash, ExpectedHeader: header, LocalHeader: true, LocatorPeer: "local headers", ChainAuthority: "bod_headers"}
		if s.meta.Fields == columnCountOnly {
			n, size, e := rawCatalogCount(ctx, a.dataDir, target)
			if e != nil {
				return e
			}
			if n > 0 {
				rec := &s.headers[len(s.headers)-1]
				rec.TxCount, rec.Length = n, size
				return nil
			}
		}
		body, err := a.tableOpenBlock(ctx, target, false)
		if errors.Is(err, errTableMissing) && saved != nil && h >= saved.meta.From && h <= saved.meta.To {
			prior, i := saved.at(h)
			old := prior.headers[i]
			if prior.available(i).has("block") && bytes.Equal(old.Header[:], target.ExpectedHeader) {
				// Reopen explicitly retained bytes after a transient source disappears.
				body.view, err = parseBlockAtTarget(target, prior.blobs[old.BodyStart:old.BodyStart+old.Length], "Table raw block", true)
				if err == nil {
					err = a.checkWorkbenchSelectedTarget(ctx, target)
				}
			}
		}
		if errors.Is(err, errTableMissing) && (group != nil || s.meta.Fields.columnar() || peers != nil && peers.sharedActive()) {
			body, err = a.openSavedBitcoinTableBlock(ctx, target, new(nativeTableHint))
		}
		if errors.Is(err, errTableMissing) && peers != nil {
			body, err = peers.open(ctx, a, target)
		}
		if errors.Is(err, errTableMissing) {
			return errTableMissing
		}
		if err == nil {
			err = s.addProjectedBody(ctx, &body.view, group)
		}
		if err != nil {
			return fmt.Errorf("block %d: %w", h, err)
		}
	}
	if s.size() > bitcoinFieldMaxBytes {
		return errBitcoinFieldSize
	}
	return nil
}

func (s *bitcoinFieldSet) finishBitcoinFields() {
	if s.meta.Fields.columnar() {
		return
	}
	s.txOrder = bitcoinOrder(len(s.transactions), s.txLess)
	s.inputOrder = bitcoinOrder(len(s.inputs), s.inputLess)
}

func (a *app) collectBitcoinFields(ctx context.Context, m bitcoinFieldMeta, saved *bitcoinFieldSet) (*bitcoinFieldSet, error) {
	headers, err := a.tableHeaderBatch(ctx, m.From, m.To)
	if err != nil {
		return nil, err
	}
	s := &bitcoinFieldSet{meta: m}
	for h := m.From; h <= m.To; h++ {
		if err := a.appendBitcoinHeight(ctx, s, h, headers, saved, nil, nil); err != nil && !errors.Is(err, errTableMissing) {
			return nil, err
		}
	}
	s.finishBitcoinFields()
	return s, nil
}

// Reading or saving any scope is conditional on the entire saved header
// interval still matching. The header-only verifier also checks continuity.
func (s *bitcoinFieldSet) verifyLocked(ctx context.Context, a *app) (string, error) {
	values := make([]byte, 0, len(s.headers)*32)
	for i := range s.headers {
		h := hash256(s.headers[i].Header[:])
		for j := 31; j >= 0; j-- {
			values = append(values, h[j])
		}
	}
	return a.verifyTableHashesLocked(ctx, tableFieldRange{tableFieldSpec: tableBlockHashSpec(), From: s.meta.From, To: s.meta.To}, values)
}
