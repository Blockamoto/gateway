package main

// Sparse chunks use the original counts. A gap has neither an amount nor
// script bytes in the lanes. A zero amount and an empty script still have
// their own encodings. The receipt and the entire chunk are authenticated.
import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/bits"
)

const sparseMagic = "GWTPRUN1"

var errPrunedOutput = errors.New("this output was pruned. Restore full history from the original blocks to use these details")

type outputHistory struct {
	Prune   bool
	Removed uint64
	Through int64
	Anchor  string
}

func (h outputHistory) valid() bool {
	if h.Removed == 0 {
		return h.Prune && h.Through == 0 && h.Anchor == ""
	}
	return h.Through > 0 && h.Through <= 1<<31-1 && recipeStoreHashValid(h.Anchor)
}

func nativeOutputColumns(f bitcoinFields) bool {
	return f != 0 && f & ^(columnMask("outputs.value_sats")|columnMask("outputs.script_pubkey")) == 0
}
func (s *bitcoinFieldSet) prunedAt(j int) bool {
	return s.pruned != nil && s.pruned[j>>3]&(1<<uint(j&7)) != 0
}
func (s *bitcoinFieldSet) pruneAt(j int) {
	if s.pruned == nil {
		s.pruned = make([]byte, (len(s.outputs)+7)/8)
	}
	s.pruned[j>>3] |= 1 << uint(j&7)
}
func (s *bitcoinFieldSet) validHoles() bool {
	n := len(s.outputs)
	if n == 0 || len(s.pruned) != (n+7)/8 || n%8 != 0 && s.pruned[n/8]>>uint(n%8) != 0 {
		return false
	}
	for _, b := range s.pruned {
		if b != 0 {
			return true
		}
	}
	return false
}

// Use a short list of gaps for a few spends and a bounded presence map
// otherwise. This map belongs to a particular chunk, never to Chain State.
func appendHoles(dst, m []byte) []byte {
	var tiny []byte
	last := -1
	for j, b := range m {
		for b != 0 {
			at := j*8 + bits.TrailingZeros8(b)
			tiny = binary.AppendUvarint(tiny, uint64(at-last))
			if len(tiny)+1 >= len(m) {
				return append(append(dst, 0), m...)
			}
			last = at
			b &= b - 1
		}
	}
	return append(append(dst, 1), append(tiny, 0)...)
}
func (s *bitcoinFieldSet) readHoles(c *columnReader) bool {
	start := c.b
	mode := c.take(1)
	if c.bad {
		return false
	}
	n := (len(s.outputs) + 7) / 8
	switch mode[0] {
	case 0:
		s.pruned = bytes.Clone(c.take(n))
	case 1:
		s.pruned = make([]byte, n)
		at := -1
		for {
			gap := c.count()
			if c.bad || len(start)-len(c.b) > n+1 {
				return false
			}
			if gap == 0 {
				break
			}
			at += int(gap)
			if at >= len(s.outputs) {
				return false
			}
			s.pruneAt(at)
		}
	default:
		return false
	}
	return s.validHoles() && bytes.Equal(start[:len(start)-len(c.b)], appendHoles(nil, s.pruned))
}
