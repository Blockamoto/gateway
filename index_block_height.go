package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"./internal/updateapply"
)

const blockHeightIndex = "block-height"

type blockHeightRow struct {
	Height int64  `json:"height"`
	Block  string `json:"block"`
}

type blockHeightResult struct {
	Rows       []blockHeightRow `json:"rows"`
	Total      int64            `json:"total"`
	Truncated  bool             `json:"truncated"`
	ChainState string           `json:"chain_state"`
}

// One reader lock pins the selected branch for the entire page. A projection
// never repairs a partial append or creates its own branch-membership records.
func (a *app) queryBlockHeights(ctx context.Context, at *int64, limit int) (blockHeightResult, error) {
	out := blockHeightResult{Rows: []blockHeightRow{}, ChainState: "unavailable"}
	if at != nil && *at < 0 || limit <= 0 || limit > 1000 {
		return out, fmt.Errorf("invalid block height query")
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	if _, err := os.Stat(headerAppendMarkerPath051(a.headersPath)); !errors.Is(err, os.ErrNotExist) {
		return out, fmt.Errorf("selected headers need recovery")
	}
	if err := updateapply.CheckPath(a.headersPath); err != nil {
		return out, err
	}
	f, err := os.Open(a.headersPath)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return out, err
	}
	if !info.Mode().IsRegular() || info.Size()%80 != 0 {
		return out, fmt.Errorf("incomplete selected header file")
	}
	count := info.Size() / 80
	if count == 0 {
		return out, nil
	}
	out.ChainState = "selected_chain"
	top := count - 1
	out.Total = count
	if at != nil {
		if *at >= count {
			out.Total = 0
			return out, nil
		}
		top, limit, out.Total = *at, 1, 1
	}
	var header [80]byte
	for h := top; h >= 0 && len(out.Rows) < limit; h-- {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if _, err = f.ReadAt(header[:], h*80); err != nil {
			return out, err
		}
		hash := hash256(header[:])
		event, err := recipeHeaderSourceEvent(ctx, h, reverseHex(hash[:]), header[:])
		if err != nil {
			return out, err
		}
		proposal, err := recipeNativeSourceProposal(ctx, blockHeightIndex, event)
		if err != nil {
			return out, err
		}
		out.Rows = append(out.Rows, blockHeightRow{int64(proposal.Object["height"].Uint), proposal.Object["block"].Text})
	}
	out.Truncated = int64(len(out.Rows)) < out.Total
	return out, nil
}
