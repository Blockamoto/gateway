package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// A reviewed Keep all range is independent of the coordinated index head.
// Only this explicit admission may resume on startup. The raw catalog, never
// the advisory Through field, decides which block to acquire next.
type rawRangeRequest struct {
	Epoch    string `json:"epoch"`
	From     int64  `json:"from"`
	To       int64  `json:"to"`
	FromHash string `json:"from_hash"`
	ToHash   string `json:"to_hash"`
	Follow   bool   `json:"follow"`
	// The approved source follows direct peer settings, including offline
	// transitions. It does not describe whether peers are available now.
	AllowPeers bool `json:"allow_peers"`
	// Explicit opt-in. Omission keeps the wire format of existing peer jobs,
	// and an empty or ambiguous source can never authorize a download.
	LocalOnly bool `json:"local_only,omitempty"`
}
type rawRangeRun struct {
	rawRangeRequest
	ID          string `json:"id"`
	State       string `json:"state"`
	Through     int64  `json:"through"`
	LiveThrough int64  `json:"checked_tip,omitempty"`
	Message     string `json:"message"`
}
type rawRangeIntent struct {
	Schema   int         `json:"schema"`
	Run      rawRangeRun `json:"run"`
	Checksum string      `json:"checksum"`
}
type rawRangeController struct {
	op     sync.Mutex // admission, stop, resume and shutdown
	mu     sync.Mutex // snapshot and worker transitions
	run    rawRangeRun
	cancel context.CancelFunc
	done   chan struct{}
	closed bool
}

func (s rawRangeRun) active() bool { return s.State == "running" || s.State == "waiting" }
func (s rawRangeRun) locked() bool { return s.active() || s.State == "paused" }
func (c *rawRangeController) snapshot() rawRangeRun {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.run
}
func (a *app) setRawProgress(out *indexStatusView) {
	out.FieldRun = a.fieldRun.snapshot()
	out.RawTrack = rawTrackFor(out.Run)
	out.RawRun = nil
	if r := a.rawRange.snapshot(); r.State != "" && (r.locked() || r.Epoch == out.RawTrack.Epoch || r.ID == "") {
		out.RawRun = &r
		out.RawTrack.Locked = out.RawTrack.Locked || r.locked()
	}
}
func rawIntentPath(root string) string { return filepath.Join(root, "indexes", "raw-range.json") }
func storeRawIntent(root string, r rawRangeRun) error {
	doc := rawRangeIntent{1, r, indexDigest(r)}
	b, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	return atomicWriteBytes(rawIntentPath(root), b)
}

func (q rawRangeRequest) valid() bool {
	return q.AllowPeers != q.LocalOnly && q.Epoch != "" && q.From >= 0 && q.To >= q.From && q.To <= 2147483647 && q.To-q.From < 1048576 && validHash(q.FromHash) && validHash(q.ToHash)
}

func (a *app) checkRawRange(q rawRangeRequest) error {
	if !q.valid() {
		return fmt.Errorf("review the Raw Blocks range and source")
	}
	d, err := readIndexRunDocument(a.dataDir)
	if err != nil {
		return err
	}
	st := rawTrackFor(d)
	if st.Locked || !st.Armed || st.Epoch != q.Epoch {
		return fmt.Errorf("Raw Blocks selection changed or busy. Review the range again")
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	v, err := a.openBlockHashesLocked()
	if err != nil {
		return err
	}
	defer v.close()
	first, e := v.at(q.From)
	if e != nil || !first.LocalHeader || first.HashDisplay != q.FromHash {
		return fmt.Errorf("checked header changed at block %d", q.From)
	}
	last, e := v.at(q.To)
	if e != nil || !last.LocalHeader || last.HashDisplay != q.ToHash {
		return fmt.Errorf("checked header changed at block %d", q.To)
	}
	return nil
}

func (a *app) handleRawRange(w http.ResponseWriter, r *http.Request) {
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	var result rawRangeRun
	var err error
	c := &a.rawRange
	c.op.Lock()
	defer c.op.Unlock()
	if c.closed {
		jsonError(w, 409, fmt.Errorf("Gateway is closing"))
		return
	}
	if r.URL.Path == "/api/v1/table/raw-track/control" {
		var cmd struct {
			ID     string `json:"id"`
			Action string `json:"action"`
		}
		if !indexRequestBody(w, r, &cmd) {
			return
		}
		result, err = a.controlRawRange(cmd.ID, cmd.Action)
	} else {
		q := rawRangeRequest{From: -1, To: -1}
		if !indexRequestBody(w, r, &q) {
			return
		}
		if !q.valid() {
			jsonError(w, 400, fmt.Errorf("select a checked Raw Blocks range and confirm its source"))
			return
		}
		if _, busy := rawBatchOwners.Load(a); busy || c.snapshot().locked() {
			jsonError(w, 409, fmt.Errorf("stop the existing Raw Blocks run first"))
			return
		}
		result, err = a.beginRawRange(rawRangeRun{rawRangeRequest: q, ID: randomRequestID()})
	}
	if err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, result)
}

// Called with op held. Coordinate with setup, prepare and other writers so
// two tabs cannot replace a running request or race a changed selection.
func (a *app) beginRawRange(r rawRangeRun) (rawRangeRun, error) {
	c := &a.rawRange
	a.indexMu.Lock()
	defer a.indexMu.Unlock()
	a.indexRunMu.Lock()
	defer a.indexRunMu.Unlock()
	if a.indexCancel != nil {
		return r, fmt.Errorf("another index writer is active")
	}
	if err := a.checkRawRange(r.rawRangeRequest); err != nil {
		return r, err
	}
	parent := context.Background()
	if a.network != nil && a.network.ctx != nil {
		parent = a.network.ctx
	}
	if err := parent.Err(); err != nil {
		return r, err
	}
	r.LiveThrough = r.To
	r.State, r.Message, r.Through = "running", "Checking saved Raw Blocks…", r.From-1
	if err := storeRawIntent(a.dataDir, r); err != nil {
		return r, err
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	c.mu.Lock()
	c.run, c.cancel, c.done = r, cancel, done
	c.mu.Unlock()
	a.startUpdateAwareWorker(func() {
		defer close(done)
		defer cancel()
		err := a.workRawRange(ctx, r)
		c.mu.Lock()
		defer c.mu.Unlock()
		if ctx.Err() != nil || c.run.ID != r.ID || !c.run.active() {
			return
		}
		if err != nil {
			c.run.State, c.run.Message = "error", err.Error()
		} else {
			c.run.State, c.run.Message = "complete", fmt.Sprintf("Raw Blocks verified through block %d.", c.run.Through)
		}
		if e := storeRawIntent(a.dataDir, c.run); e != nil {
			c.run.State = "error"
			c.run.Message += " Unable to save run status: " + e.Error()
		}
	})
	return r, nil
}

func (a *app) controlRawRange(id, action string) (rawRangeRun, error) {
	c := &a.rawRange
	c.mu.Lock()
	r := c.run
	if id == "" || id != r.ID || !r.locked() {
		c.mu.Unlock()
		return r, fmt.Errorf("the Raw Blocks run changed. Check progress")
	}
	switch action {
	case "resume":
		c.mu.Unlock()
		if r.State != "paused" {
			return r, fmt.Errorf("Raw Blocks is not paused")
		}
		return a.beginRawRange(r)
	case "pause":
		r.State, r.Message = "paused", "Raw Blocks paused. Completed blocks are kept."
	case "cancel":
		r.State, r.Message = "cancelled", "Raw Blocks stopped. Completed blocks are kept."
	default:
		c.mu.Unlock()
		return r, fmt.Errorf("unknown Raw Blocks action")
	}
	// Persist explicit intent before acknowledging it. Drain any admitted
	// publication before allowing the next run to recheck coverage.
	if err := storeRawIntent(a.dataDir, r); err != nil {
		r = c.run
		c.mu.Unlock()
		return r, err
	}
	c.run = r
	if c.cancel != nil {
		c.cancel()
	}
	done := c.done
	c.mu.Unlock()
	if done != nil {
		<-done
	}
	return r, nil
}

func (a *app) closeRawRange() {
	c := &a.rawRange
	c.op.Lock()
	defer c.op.Unlock()
	c.closed = true
	c.mu.Lock()
	if c.cancel != nil {
		c.cancel()
	}
	done := c.done
	c.mu.Unlock()
	if done != nil {
		<-done
	}
}

// Startup is the sole recovery path. Status GETs never start a writer.
// No implicit admission for old setup checkpoints or browser jobs.
func (a *app) restoreRawRange() {
	c := &a.rawRange
	c.op.Lock()
	defer c.op.Unlock()
	if c.closed || c.snapshot().State != "" {
		return
	}
	var doc rawRangeIntent
	err := utxoReadJSON(context.Background(), rawIntentPath(a.dataDir), 16384, &doc)
	if os.IsNotExist(err) {
		return
	}
	r := doc.Run
	if err != nil || doc.Schema != 1 || doc.Checksum != indexDigest(r) || len(r.ID) != 24 || !r.rawRangeRequest.valid() {
		r = rawRangeRun{State: "error", Message: "Saved Raw Blocks request is damaged. Review the range before starting."}
	} else if r.active() {
		if _, e := a.beginRawRange(r); e == nil {
			return
		} else {
			r.State, r.Message = "error", e.Error()
			_ = storeRawIntent(a.dataDir, r)
		}
	} else if r.State != "paused" && r.State != "complete" && r.State != "cancelled" && r.State != "error" {
		r.State, r.Message = "error", "Unknown saved Raw Blocks state. Review the range before starting."
	}
	c.mu.Lock()
	c.run = r
	c.mu.Unlock()
}

// Return only the first uncovered interval. Never use the old baseline run
// checkpoint, or assume a high saved block implies a contiguous prefix.
func rawFirstGap(ranges []heightInterval, from, to int64) (int64, int64) {
	n := from
	for _, span := range ranges {
		if span.To < n {
			continue
		}
		if span.From > n {
			return n, min(to, span.From-1)
		}
		n = span.To + 1
		if n > to {
			break
		}
	}
	return min(n, to+1), to
}

func (a *app) rawRangeInventory(r rawRangeRun) (rawCoverageView, int64, string, error) {
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	v, err := a.openBlockHashesLocked()
	if err != nil {
		return rawCoverageView{}, 0, "", err
	}
	defer v.close()
	h := &timelineLocalReader{lookup: &v, count: v.headerCount}
	end := r.To
	if r.Follow && v.headerCount-1 > end {
		end = v.headerCount - 1
	}
	t, err := v.at(end)
	if err != nil || !t.LocalHeader {
		return rawCoverageView{}, 0, "", fmt.Errorf("checked header missing at block %d", end)
	}
	return a.rawCoverageSnapshot(h, nil, nil), end, t.HashDisplay, nil
}

// Both the initial setup consumer and Timeline admissions stay cancellable
// while the header track catches up. Timeline can still read checked local
// bytes with synchronization deliberately off. Downloads have a separate gate.
func (a *app) waitRawHeaders(ctx context.Context, allowCheckedLocal bool, report func(string) error) error {
	last := ""
	for a.getStatus().HeaderCatchupPending {
		a.settingsMu.RLock()
		settings := a.settings
		a.settingsMu.RUnlock()
		if allowCheckedLocal && (settings.NetworkDisabled || settings.HeadersPaused) {
			return ctx.Err()
		}
		if !settings.CoreDisabled && !settings.MaintainHeaderMirror {
			if core := inspectCore(settings); core.Connected && !core.InitialBlockDownload && validHash(core.BestBlockHash) {
				return ctx.Err()
			}
		}
		message := "Waiting for Block Headers to finish initial sync. Raw Blocks will start automatically."
		if settings.NetworkDisabled {
			message = "Waiting for Block Headers. Enable outbound networking in Settings."
		} else if settings.HeadersPaused {
			message = "Waiting for Block Headers. Arm the header track to continue."
		}
		if report != nil && message != last {
			if err := report(message); err != nil {
				return err
			}
			last = message
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return ctx.Err()
}

func (a *app) canDownloadRaw(approved bool) bool {
	return approved && !a.getStatus().HeaderCatchupPending && a.rawWindowPeers()
}

func (a *app) workRawRange(ctx context.Context, r rawRangeRun) error {
	c := &a.rawRange
	progress := func(state, msg string, height, end int64) error {
		c.mu.Lock()
		defer c.mu.Unlock()
		if ctx.Err() != nil || c.run.ID != r.ID || !c.run.active() {
			return context.Canceled
		}
		was := c.run.State
		c.run.State, c.run.Message, c.run.Through = state, msg, height
		// The approved end is immutable even when Live advances. Only the
		// visible projection changes. Restart always rechecks the original pins.
		if r.Follow && end >= r.To {
			c.run.LiveThrough = end
		}
		if state == "waiting" && was != "waiting" {
			return storeRawIntent(a.dataDir, c.run)
		}
		return nil
	}
	sourceChanged := a.tableSourceChanges()
	delay := time.Second
	rechecking := false
	sleep := func(d time.Duration) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-sourceChanged:
			sourceChanged = a.tableSourceChanges()
			delay, rechecking = time.Second, true
			return nil
		case <-time.After(d):
			return nil
		}
	}
	// Local legacy Table receipts count for this pass only. On restart the
	// raw catalog is read again and every non-native span must reverify.
	cursor := r.From
	var lastSaved string
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := a.checkRawRange(r.rawRangeRequest); err != nil {
			return err
		}
		// Checked local blocks remain usable offline. Recheck the initial
		// header gate on reconnect, before enabling remote acquisition.
		if err := a.waitRawHeaders(ctx, true, func(message string) error {
			rechecking = true
			current := c.snapshot()
			return progress("waiting", message, current.Through, current.LiveThrough)
		}); err != nil {
			return err
		}
		coverage, end, last, err := a.rawRangeInventory(r)
		if err != nil {
			return err
		}
		if !coverage.Complete {
			if coverage.State == "partial" && coverage.Reason != "" {
				return fmt.Errorf("checking Raw Blocks: %s", coverage.Reason)
			}
			if err = progress("running", "Checking saved Raw Blocks…", r.From-1, end); err != nil {
				return err
			}
			if err = sleep(250 * time.Millisecond); err != nil {
				return err
			}
			continue
		}
		if lastSaved != "" {
			current, e := a.blockHashTarget(cursor - 1)
			if e != nil || !current.LocalHeader || current.HashDisplay != lastSaved {
				return fmt.Errorf("selected chain changed at block %d. Recheck the range", cursor-1)
			}
		}
		first, through := rawFirstGap(coverage.Ranges, cursor, end)
		if first > end {
			if err = progress("running", fmt.Sprintf("Raw Blocks verified through block %d. Following checked headers.", end), end, end); err != nil {
				return err
			}
			if !r.Follow {
				return nil
			}
			if err = sleep(2 * time.Second); err != nil {
				return err
			}
			continue
		}
		if rechecking || c.snapshot().State != "waiting" {
			rechecking = false
			if err = progress("running", fmt.Sprintf("Saving Raw Blocks from block %d.", first), first-1, end); err != nil {
				return err
			}
		}
		guard := func() error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			// The pinned tip commits to the entire prefix. The worker also compares
			// each individual block to the current header at publication.
			t, e := a.blockHashTarget(end)
			if e != nil || !t.LocalHeader || t.HashDisplay != last {
				return fmt.Errorf("checked header changed at block %d. Review the range", end)
			}
			return nil
		}
		next := first
		peers := a.canDownloadRaw(r.AllowPeers)
		err = a.retainRawSource(ctx, first, through, peers, guard, func(height int64, hash string) error {
			if height != next || !validHash(hash) {
				return fmt.Errorf("unexpected Raw Blocks receipt at %d", height)
			}
			next++
			cursor, lastSaved = next, hash
			delay = time.Second
			return progress("running", fmt.Sprintf("Saved Raw Blocks through block %d.", height), height, end)
		}, func(missing int64, count int) error {
			delay = time.Second
			noun := "blocks"
			if count == 1 {
				noun = "block"
			}
			return progress("running", fmt.Sprintf("Block %d pending. Verified and saved %d later %s.", missing, count, noun), missing-1, end)
		})
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil {
			continue
		}
		if !errors.Is(err, errRawWaitingPeers) && !tableStorageFull(err) && !errors.Is(err, errIndexBackpressure) {
			return err
		}
		msg := a.tableBlockWait(next, r.AllowPeers, true)
		if tableStorageFull(err) {
			msg = fmt.Sprintf("Storage paused at block %d. %s", next, err.Error())
		}
		if errors.Is(err, errIndexBackpressure) {
			msg = errIndexBackpressure.Error()
		}
		if err = progress("waiting", msg, next-1, end); err != nil {
			return err
		}
		if err = sleep(delay); err != nil {
			return err
		}
		if !rechecking {
			delay = min(10*time.Second, delay*2)
		}
	}
}

func (a *app) tableBlockWait(height int64, allowed, raw bool) string {
	a.settingsMu.RLock()
	settings := a.settings
	a.settingsMu.RUnlock()
	local := fmt.Sprintf("Waiting for local block %d. ", height)
	switch {
	case !allowed:
		if settings.tablePeerSource() {
			return local + "This run is local only. Stop and press Play to review peer access."
		}
		return local + "Peer downloads are off for this run."
	case !settings.tablePeerSelected():
		return local + "Bitcoin peers are not the selected block source."
	case settings.NetworkDisabled:
		return local + "Offline. Enable outbound networking in Settings to resume downloads automatically."
	case raw && a.getStatus().HeaderCatchupPending:
		if settings.HeadersPaused {
			return local + "Arm Block Headers to finish the initial sync."
		}
		return local + "Waiting for Block Headers to finish initial sync."
	default:
		return fmt.Sprintf("Waiting for Bitcoin peers at block %d. Retrying automatically.", height)
	}
}
