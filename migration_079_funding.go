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

// Group the current spend batch by funding height. Keep only one staged
// inventory at a time and reuse the current block for intra-block spends.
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
