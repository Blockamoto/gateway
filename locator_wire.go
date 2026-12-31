package main

// A locator is a byte position in the ORIGINAL, witness-inclusive Bitcoin
// block. It excludes Gateway framing, the file offset and any transport bytes.
// An address never changes when a file is moved or the block is fetched again.
import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/bits"
	"slices"
)

const (
	locatorTransactions = "locators.transactions"
	locatorInputs       = "locators.inputs"
	locatorOutputs      = "locators.outputs"
	locatorSpenders     = "locators.spenders"
	locatorStride       = 3
	locatorBlockHeader  = 76 // block hash, SHA-256 of exact body, size, tx count, row count
)

var locatorIDs = [...]string{locatorTransactions, locatorInputs, locatorOutputs, locatorSpenders}
var errLegacyExpansion = errors.New("this build keeps raw blocks in wire order. Choose a locator or extract a field")
var errLocatorDamage = errors.New("saved locator data is damaged or incomplete. Rebuild this locator track")
var errLocatorStale = errors.New("saved locator belongs to a different header chain. Review the range before rebuilding")
var errLocatorOrdinal = errors.New("position is outside the saved transaction or child range")
var errLocatorMissing = errors.New("no saved locator covers this position")

func isLocator(id string) bool { return slices.Contains(locatorIDs[:], id) }

// A nonzero key width means the track also supplies a reverse lookup. An
// outpoint is an actual (TXID, uint32) pair. Never shorten its key to a prefix.
func locatorKeyWidth(id string) int {
	switch id {
	case locatorTransactions:
		return 32
	case locatorSpenders:
		return 36
	}
	return 0
}

func locatorRecordWidth(id string) int {
	switch id {
	case locatorTransactions:
		return 32 + 4 + 2
	case locatorSpenders:
		return 36 + 4 + 2 + 2
	}
	return 0
}

func addLocator(dst []byte, n int) []byte {
	return append(dst, byte(n), byte(n>>8), byte(n>>16))
}
func locator24(b []byte) int { return int(b[0]) | int(b[1])<<8 | int(b[2])<<16 }

// Search rows are sorted in display order. Height and transaction position
// keep repeated historical transaction IDs distinguishable.
// A transaction consumes at least 60 stripped bytes. Each individual
// input uses at least 41 stripped bytes. Even at 1,000,000 stripped bytes
// neither ordinal can approach 65,536. These are ordinals, never offsets.
// A previous output number preserves the full Bitcoin uint32 range. Only
// zero high bytes common to a whole file can be omitted when writing it.
type locatorKey [44]byte

func newLocatorKey(hash string, vout uint32, height int64, tx, vin int, spend bool) (locatorKey, error) {
	var k locatorKey
	if len(hash) != 64 || height < 0 || height > 1<<31-1 || tx < 0 || tx >= 1<<16 || vin < 0 || vin >= 1<<16 {
		return k, errLocatorDamage
	}
	if _, err := hex.Decode(k[:32], []byte(hash)); err != nil {
		return k, err
	}
	offset := 32
	if spend {
		binary.BigEndian.PutUint32(k[offset:], vout)
		offset += 4
	}
	binary.BigEndian.PutUint32(k[offset:], uint32(height))
	binary.BigEndian.PutUint16(k[offset+4:], uint16(tx))
	if spend {
		binary.BigEndian.PutUint16(k[offset+6:], uint16(vin))
	}
	return k, nil
}

type locatorBatch struct {
	program *indexProgram
	outputs byte
	ID      string
	From    int64
	Blocks  [][]byte
	Keys    []locatorKey
}

// Every transaction has at least one input and one output. Store only
// the cumulative EXTRA children before an interior boundary. The first
// boundary is zero and the last is the block's row count. All interior
// entries use the same width and disappear when every parent has one row.
// These are child ordinals. Actual byte locators stay three bytes each.
func locatorBoundaryWidth(rows, transactions int) int {
	return (bits.Len(uint(rows-transactions)) + 7) / 8
}

func appendLocatorBoundary(dst []byte, width, n int) []byte {
	switch width {
	case 0:
		return dst
	case 1:
		return append(dst, byte(n))
	case 2:
		return binary.LittleEndian.AppendUint16(dst, uint16(n))
	default:
		return addLocator(dst, n)
	}
}

// Children stay addressable even without the Transaction track.
// Check a shared source once per block, regardless of the number of tracks.
func appendLocatorBlock(b *blockView, batches ...*locatorBatch) error {
	return projectCheckedBlock(context.Background(), b, batches)
}

func projectCheckedBlock(ctx context.Context, b *blockView, batches []*locatorBatch, sinks ...tableProjection) error {
	if b == nil || b.Height < 0 || b.Height > 1<<31-1 || b.verifiedRawProof == nil || !b.Verification.HeaderChainMatch {
		return errLocatorDamage
	}
	raw, proof, err := exactVerifiedBlockPayload(*b)
	if err != nil {
		return err
	}
	hash := hash256(raw[:80])
	if b.Hash != reverseHex(hash[:]) {
		return errLocatorDamage
	}
	for _, q := range batches {
		if q == nil || !isLocator(q.ID) || b.Height != q.From+int64(len(q.Blocks)) {
			return errLocatorDamage
		}
		sink, e := q.projection(b, raw, proof, hash)
		if e != nil {
			return e
		}
		sinks = append(sinks, sink)
	}
	return projectTableRows(ctx, b, sinks...)
}

// Fill the boundary band in place. This avoids a separate counting pass for
// each child kind and preserves the existing three-byte position format.
func (q *locatorBatch) projection(b *blockView, raw []byte, proof *verifiedBlockBytes, hash [32]byte) (tableProjection, error) {
	var s tableProjection
	txs := b.Transactions
	if len(raw) < 81 || len(raw) > coreBlockMessageBytes || len(raw) >= 1<<24 || len(txs) == 0 || uint64(len(txs)) != b.TransactionCount {
		return s, errLocatorDamage
	}
	rows := len(txs)
	switch q.ID {
	case locatorInputs:
		rows = b.InputCount
	case locatorOutputs:
		rows = b.OutputCount
	case locatorSpenders:
		rows = b.InputCount - 1 // exclude the synthetic coinbase input
	}
	if rows < 0 || rows >= 1<<24 {
		return s, errLocatorDamage
	}
	capBytes := locatorBlockHeader
	children := q.ID == locatorInputs || q.ID == locatorOutputs
	width := 0
	if children {
		if rows < len(txs) {
			return s, errLocatorDamage
		}
		width = locatorBoundaryWidth(rows, len(txs))
		capBytes += width * (len(txs) - 1)
	}
	if q.ID != locatorSpenders {
		capBytes += 3 * rows
	}

	boundaries := width * (len(txs) - 1)
	data := make([]byte, locatorBlockHeader+boundaries, capBytes)
	copy(data[:32], hash[:])
	copy(data[32:64], proof.SHA[:])
	binary.LittleEndian.PutUint32(data[64:], uint32(len(raw)))
	binary.LittleEndian.PutUint32(data[68:], uint32(len(txs)))
	binary.LittleEndian.PutUint32(data[72:], uint32(rows))
	// The parser already counted these rows. Avoid growing and copying
	// the search keys repeatedly while traversing a large block.
	if (q.ID == locatorTransactions || q.ID == locatorSpenders) && rows <= 1<<16 {
		q.Keys = slices.Grow(q.Keys, rows)
	}
	plan := q.program
	if plan == nil {
		plan = reviewedPrograms[q.ID]
	}
	if plan == nil || plan.id != q.ID {
		return s, errLocatorDamage
	}
	pinned := plan.timeline || plan == reviewedPrograms[q.ID]
	r := beginIndex(b, plan)
	startKeys, n := len(q.Keys), 0
	s.transaction = func(tx *transactionView) error {
		r.tx(tx)
		i := tx.Index
		if tx.wireOffset < 81 || tx.Size < 10 || tx.wireOffset > len(raw)-tx.Size {
			return errLocatorDamage
		}
		if children {
			if i > 0 {
				at := locatorBlockHeader + (i-1)*width
				appendLocatorBoundary(data[:at], width, n-i)
			}
			count := len(tx.Outputs)
			if q.ID == locatorInputs {
				count = len(tx.Inputs)
			}
			if count < 1 || count > rows-n {
				return errLocatorDamage
			}
			n += count
		}
		if q.ID == locatorTransactions {
			var e error
			data, e = r.position(data, tx.wireOffset, tx.Size, pinned)
			if e != nil {
				return e
			}
			id := tx.TxID
			if plan.witnessID {
				id = tx.WTxID
			}
			key, e := newLocatorKey(id, 0, b.Height, i, 0, false)
			if e != nil {
				return e
			}
			q.Keys = append(q.Keys, key)
		}
		return nil
	}
	s.endTx = func(tx *transactionView) error { r.V[rvTxBefore] += uint64(tx.Size); return nil }
	switch q.ID {
	case locatorInputs:
		s.input = func(_ *transactionView, i int, in *inputView) error {
			r.input(i, in)
			var err error
			data, err = r.position(data, in.wireOffset, in.wireBytes, pinned)
			r.V[rvPriorInput] += uint64(in.wireBytes)
			return err
		}
	case locatorOutputs:
		s.output = func(_ *transactionView, i int, out *outputView) error {
			r.output(i, out)
			var err error
			data, err = r.position(data, out.wireOffset, out.wireBytes, pinned)
			r.V[rvPriorOutput] += uint64(out.wireBytes)
			return err
		}
	case locatorSpenders:
		s.input = func(tx *transactionView, j int, in *inputView) error {
			r.input(j, in)
			include := plan.include(&r.Row) != 0
			if pinned && include == tx.Coinbase {
				return errTimelineResult
			}
			if !include || r.Err != nil {
				r.V[rvPriorInput] += uint64(in.wireBytes)
				return r.Err
			}
			prev, e := r.uint32(plan.previous)
			if e != nil {
				return e
			}
			parent, e := r.uint32(plan.childTx)
			if e != nil {
				return e
			}
			child, e := r.uint32(plan.childInput)
			if e != nil {
				return e
			}
			if pinned && (uint32(tx.Index) != parent || uint32(j) != child || prev != in.PrevVout) {
				return errTimelineResult
			}
			if tx.Coinbase || uint64(parent) >= uint64(len(txs)) || uint64(child) >= uint64(len(txs[parent].Inputs)) {
				return errLocatorDamage
			}
			r.V[rvPriorInput] += uint64(in.wireBytes)
			key, e := newLocatorKey(in.PrevTxID, prev, b.Height, int(parent), int(child), true)
			if e != nil {
				return e
			}
			q.Keys = append(q.Keys, key)
			return nil
		}
	}
	s.finish = func() error {
		if !pinned && q.ID == locatorSpenders {
			rows = len(q.Keys) - startKeys
			binary.LittleEndian.PutUint32(data[72:], uint32(rows))
		}
		if children && n != rows || len(data) != capBytes || locatorKeyWidth(q.ID) > 0 && len(q.Keys)-startKeys != rows {
			return errLocatorDamage
		}
		if q.outputs != 0 {
			if !pinned || q.ID != locatorSpenders {
				return errLocatorDamage
			}
			dir, err := outputDirectoryFor(b, q.outputs)
			if err != nil {
				return err
			}
			data = append(data, dir...)
		}
		decoded, e := decodeLocatorBlock(q.ID, data)
		if e != nil {
			return e
		}
		// Custom locators may refer to different bytes of each row. Only
		// the reviewed record starts imply a minimum distance between them.
		if e = decoded.checkPositions(q.ID, pinned); e != nil {
			return e
		}
		q.Blocks = append(q.Blocks, data)
		return nil
	}
	return s, nil
}

type locatorBlock struct {
	hash, digest             [32]byte
	size, transactions, rows int
	parents, positions       []byte
	children                 bool
	boundaryWidth            int
	outputs                  outputDirectory
}

func decodeLocatorBlock(id string, data []byte) (locatorBlock, error) {
	var b locatorBlock
	if len(data) < locatorBlockHeader || !isLocator(id) {
		return b, errLocatorDamage
	}
	b.hash = [32]byte(data[:32])
	b.digest = [32]byte(data[32:64])
	b.size = int(binary.LittleEndian.Uint32(data[64:]))
	b.transactions = int(binary.LittleEndian.Uint32(data[68:]))
	b.rows = int(binary.LittleEndian.Uint32(data[72:]))
	if b.size < 81 || b.size > coreBlockMessageBytes || b.transactions < 1 || b.transactions > 100000 || b.rows < 0 || b.rows > b.size/9 {
		return b, errLocatorDamage
	}
	data = data[locatorBlockHeader:]
	switch id {
	case locatorSpenders:
		d, err := decodeOutputDirectory(data, b.transactions, b.size)
		b.outputs = d
		return b, err
	case locatorTransactions:
		if b.rows != b.transactions {
			return b, errLocatorDamage
		}
	case locatorInputs, locatorOutputs:
		if b.rows < b.transactions {
			return b, errLocatorDamage
		}
		b.children = true
		b.boundaryWidth = locatorBoundaryWidth(b.rows, b.transactions)
		n := b.boundaryWidth * (b.transactions - 1)
		if len(data) < n {
			return b, errLocatorDamage
		}
		b.parents, data = data[:n], data[n:]
	}
	if len(data) != locatorStride*b.rows {
		return b, errLocatorDamage
	}
	b.positions = data
	// The builder checks order once. The authenticated on-disk group can be
	// addressed in constant time without parsing any previous transactions.
	return b, nil
}

// The caller has already checked the transaction ordinal and vector size.
func (b locatorBlock) boundary(tx int) int {
	if tx == b.transactions {
		return b.rows
	}
	if tx == 0 || b.boundaryWidth == 0 {
		return tx
	}
	data := b.parents[(tx-1)*b.boundaryWidth:]
	switch b.boundaryWidth {
	case 1:
		return tx + int(data[0])
	case 2:
		return tx + int(binary.LittleEndian.Uint16(data))
	default:
		return tx + locator24(data)
	}
}

func (b locatorBlock) checkOrder(id string) error {
	return b.checkPositions(id, true)
}

func (b locatorBlock) checkPositions(id string, recordStart bool) error {
	if b.children && b.boundaryWidth > 0 {
		prev := 0
		for i := 1; i <= b.transactions; i++ {
			last := b.boundary(i)
			if last <= prev {
				return errLocatorDamage
			}
			prev = last
		}
	}
	minLen := 10
	if id == locatorInputs {
		minLen = 41
	} else if id == locatorOutputs {
		minLen = 9
	}
	if !recordStart {
		minLen = 1
	}
	prev := 81 - minLen
	for i := 0; i < len(b.positions); i += 3 {
		n := locator24(b.positions[i:])
		if n < prev+minLen || n > b.size-minLen {
			return errLocatorDamage
		}
		prev = n
	}
	return nil
}

func (b locatorBlock) at(tx, child int) (offset, end, count int, err error) {
	if tx < 0 || tx >= b.transactions || child < 0 {
		return 0, 0, 0, errLocatorOrdinal
	}
	pos := tx
	if b.children {
		first, last := b.boundary(tx), b.boundary(tx+1)
		if first >= last || last > b.rows {
			return 0, 0, 0, errLocatorDamage
		}
		count = last - first
		if child >= count {
			return 0, 0, 0, errLocatorOrdinal
		}
		pos = first + child
	} else if child != 0 {
		return 0, 0, 0, errLocatorOrdinal
	}
	i := pos * locatorStride
	if i+3 > len(b.positions) {
		return 0, 0, 0, errLocatorDamage
	}
	offset = locator24(b.positions[i:])
	end = b.size
	if i+6 <= len(b.positions) {
		end = locator24(b.positions[i+3:])
	}
	if offset < 81 || end <= offset || end > b.size {
		return 0, 0, 0, errLocatorDamage
	}
	return offset, end, count, nil
}

func (b locatorBlock) matches(target blockTarget, raw []byte) error {
	if b.hash != target.HashRaw || !target.LocalHeader {
		return errLocatorStale
	}
	if len(raw) != b.size || !bytes.Equal(raw[:80], target.ExpectedHeader) || sha256.Sum256(raw) != b.digest {
		return fmt.Errorf("locator source differs from the checked Bitcoin bytes")
	}
	return nil
}
