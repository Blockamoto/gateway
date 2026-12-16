package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"./internal/updateapply"
)

// A progress poll must not reconstruct every disk-backed presence projection.
// Full status and all actual queries keep their existing validation paths.
const indexStatusDetailInterval = 30 * time.Second
const indexStatusPollBudget = 8 << 20

type indexStatusObservation struct {
	DetailsChainCurrent           bool   `json:"details_chain_current"`
	RunChainCurrent               bool   `json:"run_chain_current"`
	DetailsError                  string `json:"details_error,omitempty"`
	ProgressError                 string `json:"progress_error,omitempty"`
	Mode                          string `json:"mode"`
	DetailsObservedAt             string `json:"details_observed_at"`
	DetailsAgeMilliseconds        int64  `json:"details_age_milliseconds"`
	DetailsRefreshing             bool   `json:"details_refreshing"`
	DetailsRefreshIntervalSeconds int    `json:"details_refresh_interval_seconds"`
}

// Percentages must not attach an older cached coverage map or durable paused
// run to a changed selected chain. This bounded read checks only local header
// anchors; it never contacts Core/peers, repairs files, or starts work.
func (a *app) observeIndexProgressChain(out *indexStatusView) {
	if out.Observation == nil {
		return
	}
	out.HeaderFields.Enabled = false
	out.HeaderFields.Through = -1
	out.HeaderFields.Hash = ""
	out.HeaderFields.Issue = ""
	out.Observation.DetailsChainCurrent = false
	out.Observation.RunChainCurrent = false
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	if _, err := os.Stat(headerAppendMarkerPath051(a.headersPath)); !os.IsNotExist(err) {
		return
	}
	if updateapply.CheckPath(a.headersPath) != nil {
		return
	}
	f, err := os.Open(a.headersPath)
	if err != nil {
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size()%80 != 0 {
		return
	}
	verified, err := a.tableHeaderProofLocked(context.Background(), f, info)
	if err == nil {
		out.HeaderFields.Through = verified.count - 1
		out.HeaderFields.Hash = verified.hash
		out.HeaderFields.Enabled = verified.count > 0
		out.HeaderFields.Issue = verified.issue
	}
	h := &timelineLocalReader{file: f, count: info.Size() / 80, hashes: make(map[int64]string)}
	out.Observation.DetailsChainCurrent = out.Timeline.TipKnown && out.Timeline.TipHeight == h.count-1 && h.matches(out.Timeline.TipHeight, out.Timeline.TipHash)
	// Keep inventory freshness independent of the current selected header.
	// Progress polls can advance the ruler without treating old body maps as
	// current or admitting a peer's estimate into the Table calculation range.
	if out.Observation.Mode == "progress" && out.Timeline.TipKnown && !out.Observation.DetailsChainCurrent {
		var raw [80]byte
		if _, err := f.ReadAt(raw[:], (h.count-1)*80); err == nil {
			digest := hash256(raw[:])
			out.Timeline.TipHeight, out.Timeline.TipHash, out.Timeline.TipKnown = h.count-1, reverseHex(digest[:]), true
			out.Timeline.TipTime = time.Unix(int64(binary.LittleEndian.Uint32(raw[68:72])), 0).UTC().Format(time.RFC3339)
			if out.Timeline.TargetHeight <= out.Timeline.TipHeight {
				out.Timeline.TargetHeight, out.Timeline.TargetSource = -1, ""
			}
		}
	}
	// Reuse the verified segment inventory instead of counting downloaded
	// messages or reconstructing a second Table copy of raw Bitcoin blocks.
	if out.Observation.Mode == "progress" {
		for i := range out.Timeline.Tracks {
			if out.Timeline.Tracks[i].ID == "blocks" {
				retained := a.rawCoverageSnapshot(h, nil, nil)
				out.Timeline.Tracks[i].RetainedCoverage = &retained
				break
			}
		}
	}
	run := out.Run.Run
	if run == nil || len(run.Consumers) > 512 || !h.matches(run.TargetHeight, run.TargetHash) {
		return
	}
	for _, progress := range run.Consumers {
		if progress.State == "off" || progress.AdmissionState == "off" {
			continue
		}
		if progress.Height >= progress.From && (!validHash(progress.BlockHash) || !h.matches(progress.Height, strings.ToLower(progress.BlockHash))) {
			return
		}
	}
	out.Observation.RunChainCurrent = true
}

type indexStatusPollCache struct {
	table      tableRevisionState
	mu         sync.Mutex
	buildMu    sync.Mutex
	raw        []byte
	at         time.Time
	completed  time.Time // cooldown is measured separately from the observation age
	err        error
	refreshing bool
	done       chan struct{}
	build      func() indexStatusView // fixed before use in isolated tests only
}

func statusObservation(mode string, at time.Time, refreshing bool) *indexStatusObservation {
	age := time.Since(at).Milliseconds()
	if age < 0 {
		age = 0
	}
	return &indexStatusObservation{Mode: mode, DetailsObservedAt: at.UTC().Format(time.RFC3339Nano), DetailsAgeMilliseconds: age, DetailsRefreshing: refreshing, DetailsRefreshIntervalSeconds: int(indexStatusDetailInterval / time.Second)}
}

func (a *app) refreshIndexStatusProgress(out *indexStatusView) string {
	var progressErrors []string
	out.Run = a.indexRunSnapshot()
	out.RawTrack = rawTrackFor(out.Run)
	if out.Run.Error != "" {
		progressErrors = append(progressErrors, "run: "+out.Run.Error)
	}
	out.Job = a.indexJobSnapshot()
	if jobs, err := a.indexJobsSnapshot(); err == nil {
		out.Jobs = jobs
	} else {
		progressErrors = append(progressErrors, "queue: "+err.Error())
	}
	out.Browse = resolvedIngestionCapabilities(out.Run)
	a.settingsMu.RLock()
	networkEnabled := !a.settings.NetworkDisabled
	out.HeaderFields = headerFieldStatus{Through: -1, Paused: a.settings.HeadersPaused, Offline: !networkEnabled}
	a.settingsMu.RUnlock()
	// Do not wait for the slow inventory refresh to show peer advertisements.
	if a.network != nil {
		st := a.displayHeaderStatus()
		out.Timeline.TargetHeight, out.Timeline.TargetSource = -1, ""
		if networkEnabled && st.HeaderTargetHeight > out.Timeline.TipHeight && st.HeaderTargetHeight > 0 {
			out.Timeline.TargetHeight, out.Timeline.TargetSource = st.HeaderTargetHeight, st.HeaderTargetSource
		}
		out.Timeline.Syncing, out.Timeline.HeaderState = st.Syncing, st.HeaderState
	}
	peersAvailable := networkEnabled && a.network != nil && len(a.network.listSessions()) > 0
	for n := range out.Providers {
		if out.Providers[n].ID == "blocks" && out.Providers[n].Provider == "gateway_cache" {
			out.Providers[n].OnDemand = peersAvailable
		}
	}
	return strings.Join(progressErrors, "; ")
}

func (a *app) indexStatusSnapshot() indexStatusView {
	c := &a.indexStatusPoll
	c.buildMu.Lock()
	defer c.buildMu.Unlock()
	at := time.Now()
	var out indexStatusView
	if c.build != nil {
		out = c.build()
	} else {
		out = a.indexStatus()
	}
	progressError := a.refreshIndexStatusProgress(&out)
	out.Observation = statusObservation("details", at, false)
	out.Observation.ProgressError = progressError
	a.observeIndexProgressChain(&out)
	out.TableRevision = a.tableRevision(&out)
	// Progress always replaces these fields from live state. Keep Jobs:
	// a failed queue read falls back to the last successful list.
	details := out
	details.Run = indexRunDocument{}
	details.Job = indexJob{}
	details.Browse = nil
	details.Observation = nil
	raw, err := json.Marshal(details)
	if err == nil && len(raw) > indexStatusPollBudget {
		err = fmt.Errorf("detailed index status exceeds the bounded progress snapshot budget")
	}
	c.mu.Lock()
	// A slow build must not be immediately due again. Preserve its start time
	// as the honest age of the observed details, even when publication fails.
	c.completed = time.Now()
	if err == nil {
		c.raw = raw
		c.at = at
	}
	c.err = err
	c.mu.Unlock()
	return out
}

func (a *app) startIndexStatusRefreshLocked() {
	c := &a.indexStatusPoll
	c.refreshing = true
	c.done = make(chan struct{})
	go func() {
		a.indexStatusSnapshot()
		c.mu.Lock()
		c.refreshing = false
		close(c.done)
		c.mu.Unlock()
	}()
}

func (a *app) indexProgressStatus(ctx context.Context) (indexStatusView, error) {
	c := &a.indexStatusPoll
	for {
		if err := ctx.Err(); err != nil {
			return indexStatusView{}, err
		}
		c.mu.Lock()
		if len(c.raw) == 0 {
			if c.err != nil && time.Since(c.completed) < indexStatusDetailInterval {
				err := c.err
				c.mu.Unlock()
				return indexStatusView{}, err
			}
			if !c.refreshing {
				c.err = nil
				a.startIndexStatusRefreshLocked()
			}
			done := c.done
			c.mu.Unlock()
			select {
			case <-ctx.Done():
				return indexStatusView{}, ctx.Err()
			case <-done:
				continue
			}
		}
		if time.Since(c.completed) >= indexStatusDetailInterval && !c.refreshing {
			a.startIndexStatusRefreshLocked()
		}
		raw, at, refreshing, detailsErr := c.raw, c.at, c.refreshing, c.err
		c.mu.Unlock()
		var out indexStatusView
		if err := json.Unmarshal(raw, &out); err != nil {
			return out, err
		}
		progressError := a.refreshIndexStatusProgress(&out)
		out.Observation = statusObservation("progress", at, refreshing)
		out.Observation.ProgressError = progressError
		if detailsErr != nil {
			out.Observation.DetailsError = detailsErr.Error()
		}
		a.observeIndexProgressChain(&out)
		out.TableRevision = a.tableRevision(&out)
		return out, nil
	}
}
