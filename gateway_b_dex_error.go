package main

import (
	"./internal/updateapply"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
)

// A committed receipt proves which pool and height were requested. Never
// propagate the filesystem path or expose os.ErrNotExist as a coverage gap.
type bDexPageProblem struct {
	Pool   string `json:"pool"`
	Status string `json:"status"`
	Height int64  `json:"height"`
}

func (p *bDexPageProblem) Error() string {
	kind := "Block"
	if p.Pool == "range" {
		kind = "Range"
	}
	action := "Restore the matching shared data from backup or repair this saved result in Table."
	if p.Status == "unreadable" {
		action = "Check access to the index storage and try again."
	}
	return fmt.Sprintf("%s DEX page at height %d is %s (%s-dex-v1). %s", kind, p.Height, p.Status, p.Pool, action)
}
func (p bDexPage) problem(status string) *bDexPageProblem {
	pool := "block"
	if p.Range {
		pool = "range"
	}
	return &bDexPageProblem{Pool: pool, Status: status, Height: p.Height}
}
func bDexProblem(err error) *bDexPageProblem {
	var problem *bDexPageProblem
	errors.As(err, &problem)
	return problem
}
func bDexReadError(p bDexPage, err error) error {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, os.ErrNotExist):
		return p.problem("missing")
	case errors.Is(err, errBTrackExtent), errors.Is(err, errBTrackChecksum), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return p.problem("damaged")
	default:
		return p.problem("unreadable")
	}
}

// A warm negative lookup or skipped page may not materialize any rows. If a
// pool pack was removed, truncated or modified since its sidecar was built,
// revalidate the requested receipts before trusting counts. A stamp change
// alone is never proof of damage: unrelated recipes can append to the pool.
// Returned rows are always checked by digest, even if timestamps match.
func bLookupDexStamp(s *bTrackStore, p bTrackPackIndex) [2][2]int64 {
	var stamps [2][2]int64
	for _, slot := range p.Slots {
		if slot == nil || slot.Receipt == "" {
			continue
		}
		for i := range stamps {
			pool := s.dexPool(i == 1)
			path := pool.groupPath(p.First, ".pack")
			if updateapply.CheckPath(path) != nil {
				stamps[i][0] = -2
				continue
			}
			info, err := os.Stat(path)
			if errors.Is(err, os.ErrNotExist) {
				stamps[i][0] = -1
				continue
			}
			if err != nil || !info.Mode().IsRegular() {
				stamps[i][0] = -2
				continue
			}
			stamps[i] = [2]int64{info.Size(), info.ModTime().UnixNano()}
		}
		break
	}
	return stamps
}
