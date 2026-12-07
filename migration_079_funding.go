package main

import (
	"fmt"
	"sort"
)

type migration079Funding struct {
	height     int64
	tx, output int
	id         string
}

// A reader is private to one frozen comparison and layer. Retain only
// validated transaction summaries, never complete bodies or missing answers.
// Fixed-length IDs and two explicit ceilings bound the retained payload.
const (
	migration079MaxInventories  = 128
	migration079MaxTransactions = 65536
)

type migration079SpendCheck struct {
	layer        *migration079ComparisonLayer
	continuous   bool
	cached       map[int64][]bTrackTransaction
	order        []int64
	transactions int
}

func (c *migration079SpendCheck) inventory(height int64, read func(int64) ([]bTrackTransaction, error)) ([]bTrackTransaction, error) {
	if rows, ok := c.cached[height]; ok {
		return rows, nil
	}
	rows, err := read(height)
	if err != nil || len(rows) == 0 || len(rows) > migration079MaxTransactions {
		return rows, err
	}
	if c.cached == nil {
		c.cached = make(map[int64][]bTrackTransaction)
	}
	for len(c.order) >= migration079MaxInventories || c.transactions+len(rows) > migration079MaxTransactions {
		oldest := c.order[0]
		c.order = c.order[1:]
		c.transactions -= len(c.cached[oldest])
		delete(c.cached, oldest)
	}
	c.cached[height] = append([]bTrackTransaction(nil), rows...)
	c.order = append(c.order, height)
	c.transactions += len(rows)
	return rows, nil
}

// Group each spend batch by funding height and reuse same-block transactions.
// A known outpoint alone does not authenticate a particular TXID incarnation.
func (e *migration079SpendCoverage) checkFunding(refs []migration079Funding, current bTrackResult, read func(int64) ([]bTrackTransaction, error)) error {
	sort.Slice(refs, func(i, j int) bool { return refs[i].height < refs[j].height })
	var inventory []bTrackTransaction
	for i, ref := range refs {
		if i == 0 || refs[i-1].height != ref.height {
			inventory = current.Transactions
			if ref.height != current.Height {
				var err error
				inventory, err = read(ref.height)
				if err != nil {
					return fmt.Errorf("funding block %d: %w", ref.height, err)
				}
			}
		}
		if inventory == nil {
			e.UnavailableFunding++
			continue
		}
		if ref.tx < 0 || ref.tx >= len(inventory) || inventory[ref.tx].Index != ref.tx || inventory[ref.tx].ID != ref.id || ref.output < 0 || ref.output >= inventory[ref.tx].Outputs {
			return fmt.Errorf("funding position differs at height %d transaction %d output %d", ref.height, ref.tx, ref.output)
		}
		e.MatchedFunding++
	}
	return nil
}
