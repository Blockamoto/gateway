package main

import (
	"context"
	"fmt"
	"time"
)

// At most one trial holds acquired blocks while waiting for the preview interpreter.
var workbenchPreviewFetchGate = make(chan struct{}, 1)

func (a *app) fetchWorkbenchPreview(ctx context.Context, req recipePreviewRequest, missing recipePreviewInput) (recipePreviewResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	select {
	case workbenchPreviewFetchGate <- struct{}{}:
		defer func() { <-workbenchPreviewFetchGate }()
	default:
		return recipePreviewResponse{}, fmt.Errorf("another recipe test is fetching blocks; retry when it finishes")
	}
	// The ordinary preview has already checked the recipe, origin, dependencies
	// and scope and identified a specific missing body on the selected chain.
	type trialBlock struct {
		target blockTarget
		view   blockView
		input  recipePreviewInput
	}
	blocks := make(map[int64]trialBlock, req.Count)
	for i := 0; i < req.Count; i++ {
		height := req.Input.Height + int64(i)
		target, err := a.bSelectedTarget(ctx, height)
		if err != nil {
			return recipePreviewResponse{}, err
		}
		if height == missing.Height && target.HashDisplay != missing.Hash {
			return recipePreviewResponse{}, fmt.Errorf("selected header changed at height %d; run the test again", height)
		}
		// Another height in the range may already be readable by the local
		// preview, including its legacy archive layout.
		if height != missing.Height {
			input := recipePreviewInput{Kind: "local", Height: height}
			if view, receipt, err := a.recipePreviewBlock(ctx, input, false); err == nil && receipt.Hash == target.HashDisplay {
				blocks[height] = trialBlock{target, view, receipt}
				continue
			}
		}
		body, err := a.acquireWorkbenchSourceBlock(ctx, target)
		if err != nil {
			return recipePreviewResponse{}, err
		}
		input := recipePreviewInput{Kind: "selected", Height: height, Hash: target.HashDisplay, Source: body.storage, HashSource: target.ChainAuthority, Label: "Verified selected block from " + body.storage}
		if body.storage == "" {
			input.Source = "bitcoin-peer"
			input.Label = "Verified selected block from a Bitcoin peer (in memory)"
		}
		if target.ChainAuthority == shippedHashAuthority {
			input.Label += "; matched shipped block hash"
		}
		blocks[height] = trialBlock{target, body.view, input}
	}
	for h := req.Input.Height + 1; h < req.Input.Height+int64(req.Count); h++ {
		if blocks[h].view.PreviousBlockHash != blocks[h-1].target.HashDisplay {
			return recipePreviewResponse{}, fmt.Errorf("selected blocks changed during this trial; run the test again")
		}
	}
	readBlock := func(_ context.Context, input recipePreviewInput, _ bool) (blockView, recipePreviewInput, error) {
		block, ok := blocks[input.Height]
		if !ok {
			return blockView{}, input, fmt.Errorf("height %d is outside the acquired trial scope", input.Height)
		}
		return block.view, block.input, nil
	}
	// Peer waiting has its own budget. The interpreter keeps its two-second limit.
	result := recipePreviewWithInput(ctx, req, readBlock)
	for _, block := range blocks {
		if err := a.checkWorkbenchSelectedTarget(ctx, block.target); err != nil {
			return recipePreviewResponse{}, err
		}
	}
	return result, nil
}
