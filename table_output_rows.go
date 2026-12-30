package main

// Spends is a sparse reference column. One input records (previous txid,
// vout) -> (height, tx, input) in the searchable index. The small block
// directory below supplies the reverse side of that join by output position.
// A newly spent output never requires rewriting its creation block.
import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
)

const outputMagic = "GWOUT01"
const outputHeader = len(outputMagic) + 1 + 4
const outputReference byte = 0x80

type outputDirectory struct {
	mask   byte
	count  int
	keys   []byte
	counts []byte
}

// Selections are recorded at publication, independently of current coverage.
// Absence of a reference has no meaning without checking the spend horizon.
func appendOutputHeader(d []byte, mask byte, count int) []byte {
	d = append(d, outputMagic...)
	d = append(d, mask)
	return binary.LittleEndian.AppendUint32(d, uint32(count))
}

func (d outputDirectory) compact() bool { return d.mask&outputReference != 0 }
func decodeOutputDirectory(data []byte, txs, size int) (outputDirectory, error) {
	var d outputDirectory
	if len(data) == 0 {
		return d, nil
	} // v3/v4 outpoint-only search
	if txs < 1 || txs > 100000 || len(data) < outputHeader || string(data[:len(outputMagic)]) != outputMagic {
		return d, errLocatorDamage
	}
	d.mask = data[len(outputMagic)]
	d.count = int(binary.LittleEndian.Uint32(data[len(outputMagic)+1:]))
	data = data[outputHeader:]
	if d.mask & ^(outputRoles|outputReference) != 0 || d.mask&outputSpend == 0 || d.count < txs || d.count > size/9 {
		return outputDirectory{}, errLocatorDamage
	}
	if d.compact() {
		if len(data) != txs*4 {
			return outputDirectory{}, errLocatorDamage
		}
		d.keys = data
		return d, nil
	}
	if len(data) < txs*33 {
		return outputDirectory{}, errLocatorDamage
	}
	d.keys = data[:32*txs]
	d.counts = data[32*txs:]
	c := columnReader{b: d.counts}
	remaining := d.count
	for range txs {
		n := int(c.count())
		if c.bad || n <= 0 || n > remaining {
			return outputDirectory{}, errLocatorDamage
		}
		remaining -= n
	}
	if remaining != 0 || len(c.b) != 0 {
		return outputDirectory{}, errLocatorDamage
	}
	return d, nil
}

func (d outputDirectory) at(tx, vout int) (int, int, string, error) {
	if d.compact() || tx < 0 || vout < 0 || tx >= len(d.keys)/32 {
		return 0, 0, "", errLocatorOrdinal
	}
	counts := columnReader{b: d.counts}
	first := 0
	for range tx {
		first += int(counts.count())
	}
	n := int(counts.count())
	if counts.bad || first+n > d.count {
		return 0, 0, "", errLocatorDamage
	}
	if vout >= n {
		return 0, 0, "", errLocatorOrdinal
	}
	return first + vout, n, hex.EncodeToString(d.keys[tx*32:][:32]), nil
}

// Make the position join self-contained for a standalone Spends selection.
// The engine already has all the IDs in hand. Do not reopen any raw file.
func outputDirectoryFor(b *blockView, mask byte) ([]byte, error) {
	if mask&outputSpend == 0 || mask & ^outputRoles != 0 || b.OutputCount < len(b.Transactions) || len(b.Transactions) > 100000 {
		return nil, errLocatorDamage
	}
	d := appendOutputHeader(make([]byte, 0, outputHeader+34*len(b.Transactions)), mask, b.OutputCount)
	var key [32]byte
	for j := range b.Transactions {
		tx := &b.Transactions[j]
		if tx.Index != j || len(tx.TxID) != 64 {
			return nil, errLocatorDamage
		}
		if _, err := hex.Decode(key[:], []byte(tx.TxID)); err != nil {
			return nil, errLocatorDamage
		}
		d = append(d, key[:]...)
	}
	for j := range b.Transactions {
		d = binary.AppendUvarint(d, uint64(len(b.Transactions[j].Outputs)))
	}
	return d, nil
}

// With verified permanent Transaction and Output Locators the full keys
// and boundaries are already durable. A four-byte directory hint selects
// candidate TXID pages. Only the exact height and transaction ordinal can
// establish a match. Prefix equality by itself is never an identity.
func outputReferenceBlock(block, prefixes []byte, mask byte, n int) ([]byte, error) {
	if len(block) < locatorBlockHeader || len(prefixes) != 4*int(binary.LittleEndian.Uint32(block[68:])) ||
		mask&outputSpend == 0 || mask & ^outputRoles != 0 {
		return nil, errLocatorDamage
	}
	b := make([]byte, 0, locatorBlockHeader+outputHeader+len(prefixes))
	b = append(b, block[:locatorBlockHeader]...)
	b = appendOutputHeader(b, mask|outputReference, n)
	b = append(b, prefixes...)
	if _, e := decodeLocatorBlock(locatorSpenders, b); e != nil {
		return nil, e
	}
	return b, nil
}

func (h locatorHead) reverseTransaction(ctx context.Context, p tableStorePin, target blockTarget, tx int, prefix []byte) (string, error) {
	if h.ID != locatorTransactions || tx < 0 || tx > math.MaxUint16 || len(prefix) != 4 {
		return "", errLocatorOrdinal
	}
	code := binary.BigEndian.Uint32(prefix)
	var id string
	for _, span := range h.Runs {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if target.Height < span.From || target.Height > span.To || code < span.Low || code > span.High {
			continue
		}
		r, err := span.open(p, h.ID)
		if err != nil {
			return "", err
		}
		err = r.eachTransactionPrefix(ctx, prefix, func(data []byte) error {
			if int64(binary.BigEndian.Uint32(data[32:])) != target.Height || int(binary.BigEndian.Uint16(data[36:])) != tx {
				return nil
			}
			if id != "" {
				return errLocatorDamage
			}
			id = hex.EncodeToString(data[:32])
			return nil
		})
		r.close()
		if err != nil {
			return "", err
		}
	}
	if id == "" {
		return "", fmt.Errorf("%w: no matching transaction key at block %d", errLocatorDamage, target.Height)
	}
	return id, nil
}

func (r *locatorPart) eachTransactionPrefix(ctx context.Context, prefix []byte, visit func([]byte) error) error {
	if r.id != locatorTransactions || !r.Search || len(prefix) != 4 || r.Packed != 0 {
		return errLocatorDamage
	}
	return r.visitKey(ctx, prefix, func(data []byte) error {
		if len(data) != 38 || !bytes.Equal(prefix, data[:4]) {
			return errLocatorDamage
		}
		return visit(data)
	})
}

// Share only permanent, reviewed directories for the exact checked bytes.
// A gap, rolling window or missing directory leaves the standalone form.
func (batch *locatorBatch) shareOutputKeys(ctx context.Context, p tableStorePin) error {
	if batch.ID != locatorSpenders || batch.outputs == 0 || p.programs[locatorSpenders] != nil {
		return errLocatorDamage
	}
	tx, e := readLocatorHead(p, locatorTransactions)
	if e != nil || len(tx.Runs) == 0 {
		return ctx.Err()
	}
	out, e := readLocatorHead(p, locatorOutputs)
	if e != nil || len(out.Pieces) == 0 {
		return ctx.Err()
	}
	var txReader, outReader *locatorPart
	defer func() {
		if txReader != nil {
			txReader.close()
		}
		if outReader != nil {
			outReader.close()
		}
	}()
	open := func(h locatorHead, r **locatorPart, height int64) (locatorBlock, bool) {
		if *r == nil || height > (*r).To {
			if *r != nil {
				(*r).close()
				*r = nil
			}
			piece, err := h.searchPiece(height)
			if err != nil || piece.Owner != "" {
				return locatorBlock{}, false
			}
			*r, err = piece.open(p, h.ID)
			if err != nil {
				return locatorBlock{}, false
			}
		}
		data, err := (*r).block(height)
		if err != nil {
			return locatorBlock{}, false
		}
		b, err := decodeLocatorBlock(h.ID, data)
		return b, err == nil
	}
	for i, row := range batch.Blocks {
		if err := ctx.Err(); err != nil {
			return err
		}
		height := batch.From + int64(i)
		t, ok := open(tx, &txReader, height)
		if !ok {
			continue
		}
		o, ok := open(out, &outReader, height)
		if !ok {
			continue
		}
		b, err := decodeLocatorBlock(locatorSpenders, row)
		if err != nil || b.outputs.mask != batch.outputs || len(b.outputs.keys) != 32*b.transactions {
			return errLocatorDamage
		}
		if b.hash != o.hash || b.hash != t.hash || b.digest != o.digest || b.digest != t.digest ||
			b.transactions != t.transactions || b.transactions != o.transactions || b.outputs.count != o.rows {
			continue
		}
		counts := columnReader{b: b.outputs.counts}
		prefixes := make([]byte, 4*b.transactions)
		for j := 0; j < b.transactions; j++ {
			if int(counts.count()) != o.boundary(j+1)-o.boundary(j) || counts.bad {
				return errLocatorDamage
			}
			copy(prefixes[4*j:], b.outputs.keys[32*j:32*j+4])
		}
		block, e := outputReferenceBlock(row, prefixes, batch.outputs, o.rows)
		if e != nil {
			return e
		}
		batch.Blocks[i] = block
	}
	return nil
}
