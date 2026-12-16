package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Only a proof of the checked prefix lives in memory. The bytes continue to
// belong to headers.bin. Lock order: headerChainMu, then tableHeaders.mu.
type tableHeaderProof struct {
	info        os.FileInfo
	count       int64
	hash, issue string
}
type tableHeaderPrefix struct {
	mu    sync.Mutex
	proof tableHeaderProof
	watch *segmentWatch
}

func (v tableHeaderProof) matches(info os.FileInfo) bool {
	return v.info != nil && info != nil && v.info.Size() == info.Size() && v.info.ModTime().Equal(info.ModTime()) && os.SameFile(v.info, info)
}

// The native writer already verified linkage, median time, work and retargets.
// Only an exact continuation of the last checked file can extend that proof.
func (a *app) extendTableHeaderProof(before os.FileInfo, from, to int64, last []byte) {
	c := &a.tableHeaders
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.proof.matches(before) || c.proof.count != from || before.Size() != from*80 || len(last) != 80 {
		return
	}
	info, e := os.Stat(a.headersPath)
	if e != nil || !os.SameFile(info, before) || info.Size() != to*80 {
		return
	}
	digest := hash256(last)
	c.watch = c.watch.refresh(filepath.Dir(a.headersPath), false)
	c.proof = tableHeaderProof{info: info, count: to, hash: reverseHex(digest[:])}
}

// Restart, file replacement and out-of-band mutations require a fresh check.
// Keep only a difficulty interval of history plus one bounded batch. Stop at
// the first bad record so a valid prefix remains usable without certifying gaps.
func (a *app) tableHeaderProofLocked(ctx context.Context, f *os.File, info os.FileInfo) (tableHeaderProof, error) {
	c := &a.tableHeaders
	c.mu.Lock()
	defer c.mu.Unlock()
	dir := filepath.Dir(a.headersPath)
	if c.proof.matches(info) && c.watch.current(dir) {
		return c.proof, nil
	}
	c.watch = c.watch.refresh(dir, false)
	c.proof = tableHeaderProof{}
	out := tableHeaderProof{info: info}
	const interval = 2016
	buf := make([]byte, 2*interval*80)
	var last []byte
	for base := int64(0); base < info.Size()/80; {
		end := min(base+interval, info.Size()/80)
		start := max(int64(0), base-interval)
		offset := (base - start) * 80
		if _, e := f.ReadAt(buf[offset:(end-start)*80], base*80); e != nil {
			return tableHeaderProof{}, e
		}
		read := func(n int64) ([]byte, error) {
			if n < start || n >= end {
				return nil, fmt.Errorf("missing header dependency at %d", n)
			}
			at := (n - start) * 80
			return buf[at : at+80], nil
		}
		for h := base; h < end; h++ {
			if e := ctx.Err(); e != nil {
				return tableHeaderProof{}, e
			}
			raw, _ := read(h)
			if h == 0 {
				d := hash256(raw)
				if reverseHex(d[:]) != genesisHashDisplay {
					out.issue = "Wrong Bitcoin genesis"
					break
				}
			}
			if err := verifyConnectedHeaderWithReader(read, h, raw); err != nil {
				out.issue = fmt.Sprintf("Header %d failed verification: %v", h, err)
				break
			}
			last = raw
			out.count = h + 1
		}
		if out.issue != "" || end == info.Size()/80 {
			break
		}
		copy(buf[:interval*80], buf[offset:offset+interval*80])
		last = buf[(interval-1)*80 : interval*80]
		base = end
	}
	if last != nil {
		d := hash256(last)
		out.hash = reverseHex(d[:])
	}
	current, e := os.Stat(a.headersPath)
	if e != nil || !out.matches(current) || c.watch != nil && !c.watch.current(dir) {
		return tableHeaderProof{}, fmt.Errorf("headers changed during verification")
	}
	c.proof = out
	return out, nil
}
