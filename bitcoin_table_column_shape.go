package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"io"
	"os"

	"./internal/updateapply"
)

// A block count vector and the child counts partition the rows of every
// selected column. Large identical vectors in separately scheduled chunks
// share one immutable object. An extra file for a few counts costs more than
// the data it would share. Keep small ranges and one-block rolling objects
// self contained. The verification and read budgets count the full logical
// bytes, even when another track already owns the same shape.
const minSharedShape = 2048

func (f bitcoinFields) canShareShape() bool {
	return f.columnar() && !f.has("block") && !f.has("expanded") && f.scope("transactions")
}

func (r tableSegmentRef) validShape(h *tableSegmentHead) bool {
	return r.Shape == "" || h.Window == nil && h.Plan.Fields.canShareShape() && recipeStoreHashValid(r.Shape) &&
		r.Shape != r.Hash && r.Bytes >= int64(columnReceiptSize+minSharedShape)
}

// Read the boundary from the canonical writer. Never add a label next to
// an individual count. The ordinary column decoder still validates each
// count against the owning field's scope on reopen.
func (s *bitcoinFieldSet) shapePrefix(data []byte) (int, error) {
	f := s.meta.Fields
	if !f.canShareShape() || len(data) < columnReceiptSize+minSharedShape {
		return 0, nil
	}
	c := columnReader{b: data[columnReceiptSize:]}
	c.take(4 * len(s.headers))
	counts := 0
	if f.scope("inputs") || f.has("transactions.input_count") {
		counts += len(s.transactions)
	}
	if f.scope("outputs") || f.has("transactions.output_count") {
		counts += len(s.transactions)
	}
	if f.scope("witnesses") || f.has("inputs.item_count") || f.has("witnesses.item_count") {
		counts += len(s.inputs)
	}
	for range counts {
		c.count()
	}
	if c.bad {
		return 0, errTableSegmentDamage
	}
	n := len(data) - columnReceiptSize - len(c.b)
	if n < minSharedShape {
		return 0, nil
	}
	return n, nil
}

func shapeReceipt(receipt []byte, shape string) []byte {
	h := sha256.New()
	h.Write(receipt)
	h.Write([]byte(shape))
	return h.Sum([]byte("GWTSHAP1"))
}

// The caller supplies a freshly encoded, owned buffer. After publishing its
// shape, reuse those bytes for the shortened receipt and value payload. Do
// not overwrite a previous source, even when a save is interrupted.
func (p tableStorePin) writeColumnChunk(ctx context.Context, s *bitcoinFieldSet, data []byte, allowShared bool) (tableSegmentRef, error) {
	ref := tableSegmentRef{From: s.meta.From, To: s.meta.To, Bytes: int64(len(data))}
	if allowShared && s.pruned == nil {
		split, err := s.shapePrefix(data)
		if err != nil {
			return ref, err
		}
		if split > 0 {
			if !bytes.Equal(data[:columnReceiptSize], s.columnReceipt()) {
				return ref, errTableSegmentDamage
			}
			ref.Shape, err = p.putTxBlob(ctx, txShape, s, data[columnReceiptSize:columnReceiptSize+split])
			if err != nil {
				return ref, err
			}
			receipt := shapeReceipt(data[:columnReceiptSize], ref.Shape)
			data = data[split:]
			copy(data, receipt)
		}
	}
	key, err := p.putTxBlob(ctx, txColumns, s, data)
	ref.Hash = key
	return ref, err
}

// Validate both objects before accepting cached coverage or a new Live
// receipt. Each digest is independently bounded by the declared byte count.
func (p tableStorePin) checkShape(ref tableSegmentRef, n int) error {
	if ref.Shape == "" {
		if int64(n) != ref.Bytes {
			return errTableSegmentDamage
		}
		return nil
	}
	if n < columnReceiptSize || ref.Bytes-int64(n) < minSharedShape || ref.Bytes > bitcoinFieldMaxBytes ||
		!recipeStoreHashValid(ref.Shape) {
		return errTableSegmentDamage
	}
	path := p.segmentBlobPath(ref.Shape)
	if err := updateapply.CheckPath(path); err != nil {
		return err
	}
	f, digest, size, err := openBitcoinFieldFile(path)
	if f != nil {
		f.Close()
	}
	if err != nil {
		return err
	}
	if f == nil || digest != ref.Shape || int64(n+size) != ref.Bytes {
		return errTableSegmentDamage
	}
	return nil
}

// A single allocation restores the ordinary column image. Hash the bytes
// actually read, so a concurrent replacement cannot supply different counts.
func (p tableStorePin) readColumnChunk(file io.ReaderAt, r tableSegmentRef, n int) ([]byte, error) {
	if n < columnReceiptSize || int64(n) > r.Bytes || r.Bytes > bitcoinFieldMaxBytes {
		return nil, errTableSegmentDamage
	}
	split := int(r.Bytes) - n
	if (r.Shape == "") != (split == 0) || split != 0 && (split < minSharedShape || !recipeStoreHashValid(r.Shape)) {
		return nil, errTableSegmentDamage
	}
	raw := make([]byte, int(r.Bytes))
	if _, err := file.ReadAt(raw[split:], 0); err != nil {
		return nil, err
	}
	if recipeStoreHash(raw[split:]) != r.Hash {
		return nil, errTableSegmentDamage
	}
	if split == 0 {
		return raw, nil
	}
	copy(raw[:columnReceiptSize], raw[split:split+columnReceiptSize])
	if _, ranged := file.(*txSection); ranged {
		rawShape, e := p.txReadBytes(r.Shape, r.From, txShape, int64(split))
		if e != nil || len(rawShape) != split {
			return nil, errTableSegmentDamage
		}
		copy(raw[columnReceiptSize:columnReceiptSize+split], rawShape)
		return raw, nil
	}
	path := p.segmentBlobPath(r.Shape)
	if err := updateapply.CheckPath(path); err != nil {
		return nil, err
	}
	shape, err := os.Open(path)
	if err != nil {
		return nil, errTableSegmentDamage
	}
	defer shape.Close()
	st, err := shape.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() != int64(split) {
		return nil, errTableSegmentDamage
	}
	b := raw[columnReceiptSize : columnReceiptSize+split]
	if _, err = shape.ReadAt(b, 0); err != nil || recipeStoreHash(b) != r.Shape {
		return nil, errTableSegmentDamage
	}
	return raw, nil
}
