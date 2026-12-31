package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"slices"
)

// Counts and totals cannot detect a live coin accidentally moved onto a
// spent coin of equal value. Cross-check every protected outpoint against
// its creation position before replacing any files. The two stores iterate
// in different orders, so combine per-row checksums without retaining a
// second copy of the keys. This is an internal consistency check only.
type historyIdentities struct {
	count    uint64
	checksum [32]byte
}

func (c *historyIdentities) add(id []byte, height int64, at uint64) {
	var row [48]byte
	copy(row[:32], id)
	binary.BigEndian.PutUint64(row[32:], uint64(height))
	binary.BigEndian.PutUint64(row[40:], at)
	digest := sha256.Sum256(row[:])
	for i, v := range digest {
		c.checksum[i] ^= v
	}
	c.count++
}

func (plan *historyPlan) verifyIdentities(ctx context.Context, p tableStorePin) error {
	var verified historyIdentities
	compact := make([]bool, len(plan.pins))
	first, last := int64(-1), int64(-1)
	through := plan.base.Height
	// Spends can hold full transaction IDs or share Transaction Locators.
	// Read each position piece once. Skip heights with no retained coins.
	for _, piece := range p.book.Spends.Pieces {
		if piece.From > through {
			break
		}
		if e := ctx.Err(); e != nil {
			return e
		}
		part, e := piece.open(p, locatorSpenders)
		if e != nil {
			return e
		}
		e = func() error {
			defer part.close()
			for n := piece.From; n <= min(through, piece.To); n++ {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if len(plan.pins[n]) == 0 {
					continue
				}
				b, e := part.block(n)
				if e != nil {
					return e
				}
				links, e := decodeLocatorBlock(locatorSpenders, b)
				if e != nil {
					return e
				}
				d := links.outputs
				if d.compact() {
					compact[n] = true
					if first < 0 {
						first = n
					}
					last = n
					continue
				}
				for _, at := range plan.pins[n] {
					i := int(at >> 32)
					if i >= len(d.keys)/32 {
						return errLocatorDamage
					}
					verified.add(d.keys[32*i:][:32], n, at)
				}
			}
			return nil
		}()
		if e != nil {
			return e
		}
	}
	if first >= 0 {
		loc, e := readLocatorHead(p, locatorTransactions)
		if e != nil {
			return e
		}
		// One scan of each overlapping sorted run, no random lookup per coin.
		e = loc.visitStoredRange(ctx, p, first, last, func(n int64, k []byte) error {
			if !compact[n] {
				return nil
			}
			if len(k) < 38 {
				return errLocatorDamage
			}
			tx := uint64(binary.BigEndian.Uint16(k[36:]))
			pins := plan.pins[n]
			i, _ := slices.BinarySearch(pins, tx<<32)
			for ; i < len(pins) && pins[i]>>32 == tx; i++ {
				verified.add(k[:32], n, pins[i])
			}
			return nil
		})
		if e != nil {
			return e
		}
	}
	if verified != plan.identities || verified.count != plan.base.Rows {
		return errStateData
	}
	return ctx.Err()
}
