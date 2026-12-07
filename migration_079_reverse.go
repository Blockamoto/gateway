package main

import (
	"context"
	"fmt"
	"os"
	"sort"

	"./internal/updateapply"
)

// A bounded sample of the actual transaction-ID query path, independent of
// the sequential comparison. The checkpoint walk proceeds newest first.
const migration079ReverseLimit = 16

type migration079ReversePosition struct {
	Height  int64
	TxIndex int
	TxID    string
	Found   bool
}

type migration079ReverseReport struct {
	State                               string
	Eligible, Checked, Matched, Missing int64
	Positions                           []migration079ReversePosition
}

type migration079ReverseSample struct {
	eligible  int64
	positions []indexLocatorRecord
}

// Keep both ends of the overlap. At most 16 positions are retained even
// when the retained source spans millions of transactions.
func (s *migration079ReverseSample) add(b indexBatch) {
	rows := transactionBatchEntries(b)
	const half = migration079ReverseLimit / 2
	for i := 0; i < len(rows); i++ {
		if len(s.positions) >= half && i < len(rows)-half {
			i = len(rows) - half
		}
		row := rows[i]
		pos := indexLocatorRecord{TxID: row.TxID, Commit: b.Checkpoint.Commitment, Height: b.Checkpoint.Height, TxIndex: int(row.TxIndex)}
		if len(s.positions) == migration079ReverseLimit {
			copy(s.positions[half:], s.positions[half+1:])
			s.positions = s.positions[:migration079ReverseLimit-1]
		}
		s.positions = append(s.positions, pos)
	}
	s.eligible += int64(len(rows))
}

func migration079ReverseRows(reader *indexStore, id string) ([]indexLocatorRecord, error) {
	legacy, err := graphShardPath(reader.dir, reader.locatorKind(), id)
	if err != nil {
		return nil, err
	}
	paths := []string{legacy}
	if reader.head.LocatorLayout == indexLocatorPackedLayout {
		packed, err := reader.packedLocatorPath(id)
		if err != nil {
			return nil, err
		}
		paths = append(paths, packed)
	}
	// The budget check in the live reader stats the shard before opening it.
	// Refuse links and special files before that first filesystem access.
	for _, path := range paths {
		for _, file := range []string{path, path + ".receipt.json"} {
			if err := updateapply.CheckPath(file); err != nil {
				return nil, err
			}
			info, err := os.Lstat(file)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil || !info.Mode().IsRegular() {
				return nil, fmt.Errorf("unsafe transaction lookup file")
			}
		}
	}
	return reader.bitcoinLocatorRecordsReadOnly(context.Background(), id)
}

func (s *migration079ReverseSample) verify(reader *indexStore) (*migration079ReverseReport, error) {
	report := &migration079ReverseReport{Eligible: s.eligible, Positions: []migration079ReversePosition{}}
	sort.Slice(s.positions, func(i, j int) bool {
		a, b := s.positions[i], s.positions[j]
		if a.Height != b.Height {
			return a.Height < b.Height
		}
		return a.TxIndex < b.TxIndex
	})
	cache := map[string][]indexLocatorRecord{}
	for _, want := range s.positions {
		rows, ok := cache[want.TxID]
		if !ok {
			var err error
			rows, err = migration079ReverseRows(reader, want.TxID)
			if err != nil {
				return nil, fmt.Errorf("reverse lookup %s: %w", want.TxID, err)
			}
			cache[want.TxID] = rows
		}
		found := false
		for _, row := range rows {
			// The same ID can have other incarnations, including on detached forks.
			if row.Commit != want.Commit {
				continue
			}
			if row.Height != want.Height || row.TxIndex != want.TxIndex {
				return nil, fmt.Errorf("reverse lookup %s conflicts with selected position %d/%d", want.TxID, want.Height, want.TxIndex)
			}
			found = true
		}
		report.Checked++
		if found {
			report.Matched++
		} else {
			report.Missing++
		}
		report.Positions = append(report.Positions, migration079ReversePosition{Height: want.Height, TxIndex: want.TxIndex, TxID: want.TxID, Found: found})
	}
	switch {
	case report.Checked == 0:
		report.State = "no_overlap"
	case report.Matched == 0:
		report.State = "missing"
	case report.Missing > 0:
		report.State = "partial"
	default:
		report.State = "matched"
	}
	return report, nil
}
