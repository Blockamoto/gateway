package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
)

// This preference belongs to interactive navigation only. A recipe, preview,
// or background scan must never acquire a durable raw copy on its account.
type visitPolicy struct {
	Enabled bool `json:"enabled"`
}

func (a *app) visitPolicyPath() string { return filepath.Join(a.dataDir, "visited-blocks.json") }

func (a *app) readVisitPolicy() (visitPolicy, error) {
	b, err := os.ReadFile(a.visitPolicyPath())
	if errors.Is(err, os.ErrNotExist) {
		return visitPolicy{}, nil
	}
	if err != nil {
		return visitPolicy{}, err
	}
	var policy visitPolicy
	if err = json.Unmarshal(b, &policy); err != nil {
		return visitPolicy{}, err
	}
	return policy, nil
}

func (a *app) handleVisitedBlocks(w http.ResponseWriter, r *http.Request) {
	if !safeLocalRequest(r) {
		jsonError(w, 403, fmt.Errorf("visited block settings require the local management interface"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		policy, err := a.readVisitPolicy()
		if err != nil {
			jsonError(w, 500, err)
			return
		}
		writeJSON(w, policy)
	case http.MethodPost:
		var q struct {
			Enabled *bool `json:"enabled"`
		}
		if !satlineBody(w, r, &q) {
			return
		}
		if q.Enabled == nil {
			jsonError(w, 400, fmt.Errorf("choose whether to keep visited blocks"))
			return
		}
		policy := visitPolicy{Enabled: *q.Enabled}
		data, err := json.Marshal(policy)
		if err == nil {
			err = atomicWriteBytes(a.visitPolicyPath(), data)
		}
		if err != nil {
			jsonError(w, 500, err)
			return
		}
		writeJSON(w, policy)
	default:
		http.Error(w, "GET or POST required", 405)
	}
}

func (a *app) retainVisitedBlock(ctx context.Context, view blockView) (bool, error) {
	// The earlier archive is already a durable source. Only an explicit
	// Raw Blocks selection should request another copy in this profile.
	if view.SourceNetwork == gatewaySourceKey {
		return false, nil
	}
	p, err := a.readVisitPolicy()
	if err != nil || !p.Enabled {
		return false, err
	}
	a.rawCoverageState()
	_, err = retainVerifiedRawBlock(ctx, a.dataDir, view, func() error {
		if err := checkIndexRunPublication(ctx); err != nil {
			return err
		}
		current, err := a.readVisitPolicy()
		if err != nil {
			return err
		}
		if !current.Enabled {
			return errIndexRunConsumerStopped
		}
		return nil
	}, a)
	if errors.Is(err, errIndexRunConsumerStopped) {
		return false, nil
	}
	return err == nil, err
}
