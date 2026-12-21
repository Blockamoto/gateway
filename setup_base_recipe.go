package main

import (
	"context"
	"errors"
	"fmt"
)

var (
	errSetupTimelineChanged = errors.New("Timeline changed. Reopen setup or settings to refresh your Base recipe")
	errSetupTimelineLocked  = errors.New("finish the current run before changing the Base selection")
)

// Setup selects native consumers. It never writes track definitions, changes
// another consumer's range, or resumes a user's paused admission.
// Caller holds setupMu. Keep indexRunMu through both durable writes.
func (a *app) configureBaseRecipe(ctx context.Context, s *setupProgress, choice firstRecipeOptions, revision *uint64) (uint64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	choice.Headers, choice.Hashes = true, true
	id := "headers"
	if choice.Blocks {
		id = "blocks"
	}

	a.indexRunMu.Lock()
	defer a.indexRunMu.Unlock()
	if err := a.loadIndexRunLocked(); err != nil {
		return 0, err
	}
	prior := cloneIndexRunDocument(a.indexRunState)
	retention := setupRetentionFor(prior)
	unchanged := s.BaseRecipeID == id && s.FirstRecipe != nil && *s.FirstRecipe == choice && retention.Enabled == choice.Blocks
	if retention.Locked || a.rawRange.snapshot().locked() {
		// Live progress may have advanced the revision while this read-only
		// choice was on screen. Leave the admitted run entirely alone.
		if unchanged {
			return prior.Revision, a.saveSetupProgress(*s, nil)
		}
		return 0, errSetupTimelineLocked
	}
	// Older setup clients can still initialize a fresh profile. A subsequent
	// change requires the revision shown when the user made the choice.
	if revision != nil && *revision != prior.Revision || revision == nil && prior.Configured && !unchanged {
		return 0, errSetupTimelineChanged
	}
	if unchanged {
		return prior.Revision, a.saveSetupProgress(*s, nil)
	}
	var commit func() error
	req := cloneIndexRunDocument(prior).Prepared
	if c, found := runSelection(req, "blocks"); choice.Blocks || (found && c.Armed) {
		fresh := !prior.Configured && req.In == nil && req.Out == nil && len(req.Consumers) == 0
		if fresh {
			zero := int64(0)
			req.In = &zero
		}
		for i, c := range req.Consumers {
			if c.Index == "blocks" {
				req.Consumers[i].Armed = choice.Blocks
				req.Consumers[i].Live = choice.Blocks && (c.Live || a.indexRunState.Run == nil && req.Out == nil)
			}
		}
		if !found {
			req.Consumers = append(req.Consumers, indexRunSelection{Index: "blocks", Armed: true, Live: req.Out == nil})
		}
		normalized, err := normalizeStoredIndexRunRequest(req)
		if err != nil {
			return 0, err
		}
		commit = func() error {
			a.indexRunState.Prepared = normalized
			a.indexRunState.Configured = true
			if err := a.persistIndexRunLocked(); err != nil {
				a.indexRunState = prior
				return err
			}
			return nil
		}
	}
	s.BaseRecipeID, s.BaseRecipeRevision, s.FirstRecipe = id, "", &choice
	err := a.saveSetupProgress(*s, commit)
	return a.indexRunState.Revision, err
}

type setupAdmissionKey struct{}

func (a *app) enterBaseRecipe(ctx context.Context, s setupProgress, explicit bool, revision uint64) error {
	a.settingsMu.RLock()
	settings := a.settings
	a.settingsMu.RUnlock()
	if (!settings.AwaitingFirstRecipe && !explicit) || s.FirstRecipe == nil {
		return nil
	}
	d := a.indexRunSnapshot()
	if d.Run != nil && (!explicit || d.Run.State != "complete" && d.Run.State != "cancelled") {
		return nil
	}
	if s.FirstRecipe.Blocks {
		if d.Revision != revision {
			return errSetupTimelineChanged
		}
		if settings.NetworkDisabled || settings.HeadersPaused && !settings.AwaitingFirstRecipe {
			return fmt.Errorf("enable networking and resume headers before starting Raw blocks")
		}
		req := d.Prepared
		c, ok := runSelection(req, "blocks")
		if !ok || !c.Armed || !c.Live || c.Recipe || c.Rebuild || req.Out != nil || req.In != nil && *req.In != 0 {
			return nil
		}
		for _, other := range req.Consumers {
			if other.Index != "blocks" && other.Armed {
				return nil
			}
		}
		// Use the coordinator's native raw consumer and normal verification,
		// retention, multi-peer lookahead and selected-chain publication fences.
		if _, err := a.startIndexRun(context.WithValue(ctx, setupAdmissionKey{}, d.Revision), req, ""); err != nil {
			return err
		}
	}
	if err := a.updateSettings(func(next *appSettings) {
		if explicit && !next.AwaitingFirstRecipe {
			next.AutoHeaderFields = ""
		} else if next.AwaitingFirstRecipe && !next.NetworkDisabled {
			next.AwaitingFirstRecipe = false
			next.HeadersPaused = false
			next.MaintainHeaderMirror = true
			next.AutoHeaderFields = ""
		}
	}); err != nil {
		return err
	}
	a.needHeaders(0)
	return nil
}
