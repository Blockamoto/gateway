package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

// One bounded Table publication at a time. Each round first looks at the
// verified tip and *all* interested tracks. A newly mined block can overtake
// a backfill without sharing its cursor. Raw acquisition has its own worker.
type fieldRunner struct {
	replay      [2]replayKeys
	source      *transactionReader
	service     *tableSegments
	engine      *fieldRuntime
	pin         tableStorePin
	view        fieldRunView
	tip         int64
	anchor      string
	raw         rawRangeRun
	shares      []fieldShare
	phase       map[string]bool
	retry       map[string]time.Time
	blockRetry  map[string]time.Time // source changes reset these waits only
	lookups     map[string]string
	snapshots   bitcoinFieldResult
	shortStamp  os.FileInfo
	locators    map[string]locatorHead
	coinStore   *tableStateDB
	coinHead    stateHead
	coinFork    int64
	restored    bool
	undoChecked bool
}
type fieldShare struct {
	id          string
	first, last int64
}
type fieldCandidate struct {
	index            int
	at, end, planEnd int64
	need             bitcoinFields
	live             bool
	ahead            bool
	source           *tableSegmentStatus
	cold             *tableSegmentStatus
	lookup           *secondarySource
	peers            bool
	projections      []int
	rewindState      bool
}
type fieldWorkKey struct{}
type fieldWorkBoundary struct {
	pin           tableStorePin
	deadline      time.Time
	layoutThrough int64
	group         *fieldProjectionGroup
}

// The range can outlive an open settings panel. Check the original root
// under the same directory lock as the native writer before committing.
func checkFieldPin(ctx context.Context, pin tableStorePin) error {
	if w, ok := ctx.Value(fieldWorkKey{}).(fieldWorkBoundary); ok {
		if pin.path != w.pin.path || pin.namespace != w.pin.namespace || !os.SameFile(pin.info, w.pin.info) {
			return fmt.Errorf("the selected Table index folder changed")
		}
	}
	return ctx.Err()
}

func (f *fieldRunner) readSources(ctx context.Context) ([]tableSegmentStatus, error) {
	a, s := f.service.app, f.service
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	if err := f.pin.check(); err != nil {
		return nil, err
	}
	v, e := a.openBlockHashesLocked()
	if e != nil {
		return nil, e
	}
	defer v.close()
	check := func(n int64, h string) error {
		x, err := v.at(n)
		if err != nil || !x.LocalHeader || x.HashDisplay != h {
			return fmt.Errorf("verified header changed at block %d. Recheck the selected fields", n)
		}
		return nil
	}
	// Current state can detach recent blocks without their bodies. Other
	// consumers still have to prove their own selected ranges independently.
	if e = f.prepareTransactions(ctx, v); e != nil {
		return nil, e
	}
	hasState := f.source != nil || slices.ContainsFunc(f.view.Tracks, func(t fieldRunProgress) bool { return t.ID == coinTrack && t.State != "error" })
	if f.anchor != "" && !hasState {
		if e = check(f.tip, f.anchor); e != nil {
			return nil, e
		}
	}
	for i := range f.view.Tracks {
		t := &f.view.Tracks[i]
		if t.State == "error" {
			continue
		}
		if e = check(t.From, t.FromHash); e != nil {
			if hasState && t.ID != coinTrack {
				t.State, t.Message = "error", e.Error()
				continue
			}
			return nil, e
		}
		if t.ID == coinTrack {
			if e = f.readCoinSource(ctx, v, t); e != nil {
				t.State = "error"
				t.Message = e.Error()
				t.Through = -1
				continue
			}
			if t.Follow {
				continue
			}
		}
		if e = check(t.To, t.ToHash); e != nil {
			if !hasState {
				return nil, e
			}
			t.State = "error"
			t.Message = e.Error()
			continue
		}
	}
	tip := v.headerCount - 1
	x, e := v.at(tip)
	if e != nil || !x.LocalHeader {
		return nil, fmt.Errorf("the verified header tip is unavailable")
	}
	f.tip, f.anchor = tip, x.HashDisplay
	f.restored = false
	if f.source != nil {
		// The original plans can extend past a shortened chain. Rewind
		// first, before classifying those longer sources as unavailable.
		if f.coinFork < f.coinHead.tip().Height {
			return nil, nil
		}
		p := f.source.pin
		if f.coinFork >= 0 && p.book.commonThrough() > tip {
			if err := p.withUndoPrefix(ctx, v, func(u undoColumnView) error { return u.checkBoundary(ctx, p) }); err != nil {
				return nil, err
			}
			f.restored = true
		}
	}
	if e = f.readLocatorSources(ctx, v); e != nil {
		return nil, e
	}
	// A state or position run has its own cursor. Do not inventory unrelated
	// saved column plans on each turn. The block reader still validates any
	// source it actually uses, including a retained Table segment.
	needsPlan := func(t fieldRunProgress) bool {
		return t.State != "error" && t.Formula == "" && !isLocator(t.ID) && t.ID != coinTrack
	}
	if !slices.ContainsFunc(f.view.Tracks, needsPlan) {
		return nil, nil
	}
	var list []tableSegmentStatus
	for _, live := range []bool{false, true} {
		pin := f.pin
		pin.live = live
		ids, err := pin.listHeads()
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			h, err := pin.readHead(id)
			if err != nil {
				return nil, fmt.Errorf("a saved Table source could not be checked: %w", err)
			}
			used := false
			for _, t := range f.view.Tracks {
				if !needsPlan(t) {
					continue
				}
				if t.Owner != "" && (h.Window == nil || h.Window.Owner != t.Owner) || t.Owner == "" && h.Window != nil {
					continue
				}
				mask := f.fieldMask(t.fieldRunTrack)
				if h.Plan.Fields.provides(mask) {
					used = true
					break
				}
			}
			if used {
				list = append(list, s.progress(ctx, pin, &h))
			}
		}
	}
	return list, nil
}

// A prior short selection may have holes within a single field. Read its
// checked coverage once per file generation. Never use the catalogue bounds
// as evidence for a missing body.
func (f *fieldRunner) short(ctx context.Context) error {
	a := f.service.app
	gatewayIndexFolderMu.RLock()
	path, err := a.bitcoinFieldPath()
	gatewayIndexFolderMu.RUnlock()
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		f.shortStamp = nil
		f.snapshots = bitcoinFieldResult{}
		return nil
	}
	if err != nil {
		return err
	}
	last := f.shortStamp
	if last != nil && os.SameFile(info, last) && info.Size() == last.Size() && info.ModTime().Equal(last.ModTime()) {
		return nil
	}
	q, err := parseBitcoinFieldQuery("")
	if err != nil {
		return err
	}
	result, _, err := a.readBitcoinFields(ctx, q)
	if err != nil {
		return err
	}
	f.shortStamp = info
	f.snapshots = result
	return nil
}
func (f *fieldRunner) shortSpans(t fieldRunTrack, mask bitcoinFields) []bitcoinSpan {
	s := f.snapshots
	if t.Owner != "" || s.State != "ready" && s.State != "partial" {
		return nil
	}
	got, _ := parseBitcoinFields(s.Fields)
	if t.ID == "blocks.transaction_count" && !mask.has("expanded") && got.has("transactions") {
		mask, _ = parseBitcoinFields([]string{"header", "transactions"})
	} else if t.ID == "blocks.transaction_count" && !mask.has("expanded") && got.has("block") {
		mask, _ = parseBitcoinFields([]string{"header", "block"})
	}
	if !got.columnar() && mask.columnar() && got.provides(mask) {
		mask = mask.readMask()
	}
	if got&mask != mask {
		return nil
	}
	spans := []bitcoinSpan{{s.From, s.To}}
	for _, name := range mask.names() {
		if name == "header" {
			continue
		}
		cover, ok := s.FieldCoverage[name]
		if !ok {
			cover = s.Coverage
		}
		var merged []bitcoinSpan
		for _, x := range spans {
			for _, y := range cover {
				if l, r := max(x.From, y.From), min(x.To, y.To); l <= r {
					merged = append(merged, bitcoinSpan{l, r})
				}
			}
		}
		spans = merged
	}
	return spans
}
func fieldFirstGap(spans []bitcoinSpan, first, end int64) (int64, int64) {
	slices.SortFunc(spans, func(a, b bitcoinSpan) int {
		if a.From < b.From {
			return -1
		}
		if a.From > b.From {
			return 1
		}
		return 0
	})
	at := first
	for _, r := range spans {
		if at > r.To {
			continue
		}
		if r.From > at {
			return at, min(end, r.From-1)
		}
		at = r.To + 1
		if at > end {
			return end + 1, end
		}
	}
	return at, end
}

// The reviewed Blocks selection and its native rolling expansions have
// one owner. Publish one reversible object per height. Derived results and
// standalone extractions retain their own owner and progress.
func (f *fieldRunner) fieldMask(t fieldRunTrack) bitcoinFields {
	own, _ := parseBitcoinFields(t.Fields)
	if t.Keep == 0 || t.Owner == "" || t.Formula != "" {
		return own
	}
	var all bitcoinFields
	for _, row := range f.view.Tracks {
		if row.Owner != t.Owner {
			continue
		}
		added, _ := parseBitcoinFields(row.Fields)
		all |= added
	}
	if all.has("block") {
		return all
	}
	return own
}

func (got bitcoinFields) provides(mask bitcoinFields) bool {
	if got&mask == mask {
		return true
	}
	if !mask.columnar() || got.columnar() || mask.has("expanded") || mask.has("block") {
		return false
	}
	if mask == columnCountOnly {
		return got.has("transactions") || got.has("block")
	}
	read := mask.readMask()
	return got&read == read
}

func (f *fieldRunner) candidate(index int, list []tableSegmentStatus) (fieldCandidate, error) {
	row := &f.view.Tracks[index]
	t := row.fieldRunTrack
	mask := f.fieldMask(t)
	end := t.To
	if t.Follow {
		end = max(end, f.tip)
	}
	first := t.From
	if t.Keep > 0 {
		first = max(first, end-int64(t.Keep)+1)
	}
	row.Target, row.First = end, first
	if f.restored && trackRole(t) != 0 && t.Owner == "" && !t.Secondary && end <= f.tip {
		row.Through, row.State = end, "complete"
		row.Message = fmt.Sprintf("Recovered Chain State through block %d. Later history is outside the selected chain.", end)
		if t.Follow {
			row.State = "following"
		}
		return fieldCandidate{index: index, at: end + 1, end: end}, nil
	}
	if t.ID == coinTrack {
		return f.coinCandidate(index, end)
	}
	if isLocator(t.ID) {
		return f.locatorCandidate(index, first, end)
	}
	// Permanent expansions always read their retained archive. Once the
	// parent finishes, the children still cannot form a peer-sharing round.
	c := fieldCandidate{index: index, need: mask, live: t.Follow || t.Keep > 0, peers: t.AllowPeers && mask.body() && !mask.has("expanded")}
	spans := f.shortSpans(t, mask)
	var sources []*tableSegmentStatus
	for i := range list {
		s := &list[i]
		if s.Owner != t.Owner {
			continue
		}
		got, _ := parseBitcoinFields(s.Fields)
		if mask.columnar() && got.has("expanded") != mask.has("expanded") {
			continue
		}
		if !got.provides(mask) {
			continue
		}
		if t.Keep > 0 && (s.Keep != t.Keep || got != mask || s.Through > end) {
			return c, fmt.Errorf("the selected Live window changed. Reopen it before continuing")
		}
		if s.From > end || s.To < first && t.Keep == 0 && s.To < first-1 {
			continue
		}
		switch s.State {
		case "ready", "active", "blocked", "resume":
		default:
			return c, fmt.Errorf("check the saved source at block %d: %s", s.From, s.Message)
		}
		if s.VerifiedThrough >= s.From {
			spans = append(spans, bitcoinSpan{s.From, s.VerifiedThrough})
		}
		sources = append(sources, s)
	}
	c.at, c.end = fieldFirstGap(spans, first, end)
	row.Through = c.at - 1
	// A track whose verified prefix reaches the original selected tip is
	// eligible for priority on every later block, regardless of row order.
	c.ahead = t.Follow && (f.phase[t.ID] || c.at > t.To)
	if c.at > end {
		if t.Secondary {
			c.lookup = f.nextLookup(t, mask, first, end, sources)
			if c.lookup != nil {
				row.State = "indexing"
				row.Message = "Checking the index…"
				return c, nil
			}
		}
		row.State = "complete"
		row.Message = fmt.Sprintf("Verified through block %d.", end)
		if t.Follow {
			row.State = "following"
			row.Message = fmt.Sprintf("Following after block %d.", end)
			f.phase[t.ID] = true
		}
		return c, nil
	}
	for _, s := range sources {
		if s.State == "resume" && (s.From <= c.at && s.Through >= c.at || t.Keep > 0 || s.To == c.at-1 && s.Live && s.From >= t.From) {
			c.cold = s
			break
		}
		if s.From > c.at && s.Through >= s.From {
			c.end = min(c.end, s.From-1)
		}
		got, _ := parseBitcoinFields(s.Fields)
		if got != mask && (!mask.columnar() || !f.canExtendColumns(t, got)) {
			continue
		}
		if t.Keep > 0 {
			// Slide from the original retained tail. A long interruption
			// never turns an empty interval into fabricated coverage.
			c.source = s
			c.at = s.Through + 1
			c.end = c.at
		} else if s.Live && c.live && s.From >= t.From && s.To == c.at-1 && tableSegmentRange(s.From, c.at) {
			c.source = s
			c.end = min(c.end, s.From+tableSegmentPageSize*tableSegmentMaxPages-1)
		} else if !s.Live && !c.live && s.From >= first && s.Through == c.at-1 && s.To >= c.at && s.To <= c.end {
			c.source = s
			c.end = s.To
		}
	}
	c.planEnd = c.end
	if t.Keep > 0 {
		c.end = c.at
	}
	row.State = "indexing"
	row.Message = fmt.Sprintf("Checking block %d.", c.at)
	if c.cold != nil {
		row.Message = fmt.Sprintf("Rechecking saved chunks (%d of %d).", c.cold.Checked, c.cold.Segments)
		return c, nil
	}
	raw := f.raw
	if raw.locked() && (raw.Follow || c.at <= raw.To) {
		if c.at < raw.From {
			c.end = min(c.end, raw.From-1)
		} else {
			// A live archive is the single owner of peer retrieval here.
			// Never download the same block independently for a field.
			c.peers = false
			if c.at > raw.Through {
				row.State = "waiting"
				row.Message = fmt.Sprintf("Waiting for Raw blocks at %d.", c.at)
			} else {
				c.end = min(c.end, raw.Through)
			}
		}
	}
	return c, nil
}

// Extending a shared column source is permissible only while every
// member is still selected for that same range and permission set.
func (f *fieldRunner) canExtendColumns(target fieldRunTrack, got bitcoinFields) bool {
	var selected bitcoinFields
	for _, row := range f.view.Tracks {
		t := row.fieldRunTrack
		if t.Formula != "" || row.State == "error" || t.Keep != 0 || t.From != target.From || t.To != target.To || t.Follow != target.Follow || t.AllowPeers != target.AllowPeers {
			continue
		}
		m, _ := parseBitcoinFields(t.Fields)
		if m.columnar() && m.has("expanded") == got.has("expanded") {
			selected |= m
		}
	}
	return selected&got == got
}
func (f *fieldRunner) release(share fieldShare) {
	if h := f.service.peerBodies; h != nil {
		h.mu.Lock()
		delete(h.rounds, share.id)
		h.mu.Unlock()
	}
}

// A full-block window can advance only when the source it will evict
// is no longer needed. All tracks participating in its atomic publication
// move together. Each independent consumer reports its own durable prefix.
func (f *fieldRunner) needsRollingSource(c fieldCandidate) string {
	if c.lookup != nil || c.cold != nil || c.source == nil || !c.need.has("block") ||
		c.source.Keep < 1 || c.source.Through-c.source.From+1 < int64(c.source.Keep) {
		return ""
	}
	first := c.source.From
	for i := range f.view.Tracks {
		r := &f.view.Tracks[i]
		if i == c.index || r.Owner == c.source.Owner || r.From > first || (!r.Follow && r.To < first) ||
			r.Through >= first || len(r.Fields) == 1 && r.Fields[0] == "header" {
			continue
		}
		if r.State == "complete" || r.State == "following" {
			continue
		}
		return r.ID
	}
	return ""
}

func (f *fieldRunner) choose(list []tableSegmentStatus) *fieldCandidate {
	var work []fieldCandidate
	waiting, following, failed := false, false, false
	calculating := false
	f.view.Message = ""
	for i := range f.view.Tracks {
		t := &f.view.Tracks[i]
		if t.State == "error" {
			failed = true
			continue
		}
		previous := t.Message
		if t.Formula != "" {
			if f.engine == nil {
				t.State = "error"
				t.Message = "Review the selected Table recipe."
			} else {
				f.engine.progress(t, f.tip)
			}
			switch t.State {
			case "following":
				following = true
			case "waiting":
				waiting = true
			case "indexing":
				calculating = true
			case "error":
				failed = true
			}
			continue
		}
		c, err := f.candidate(i, list)
		if err != nil {
			t.State = "error"
			t.Message = err.Error()
			failed = true
			continue
		}
		if now := time.Now(); t.State == "indexing" && (now.Before(f.retry[t.ID]) || now.Before(f.blockRetry[t.ID])) {
			t.State = "waiting"
			t.Message = previous
		}
		switch t.State {
		case "waiting":
			waiting = true
		case "following":
			following = true
		case "indexing":
			work = append(work, c)
		}
	}
	work = slices.DeleteFunc(work, func(c fieldCandidate) bool {
		if consumer := f.needsRollingSource(c); consumer != "" {
			waiting = true
			t := &f.view.Tracks[c.index]
			t.State = "waiting"
			t.Message = fmt.Sprintf("Keeping block %d until %s finishes. Check that field if progress has stopped.", c.source.From, consumer)
			return true
		}
		return false
	})
	// Retain temporary peer bytes across every participating field's turn,
	// only inside its reviewed 16-height window, and release on all exits.
	f.shares = slices.DeleteFunc(f.shares, func(s fieldShare) bool {
		for _, c := range work {
			if c.peers && s.first <= c.at && c.at <= s.last {
				return false
			}
		}
		f.release(s)
		return true
	})
	for i := range f.view.Tracks {
		t := f.view.Tracks[i]
		if t.State == "error" || t.State == "waiting" && f.view.Message == "" {
			f.view.Message = t.ID + " · " + t.Message
			if t.State == "error" {
				break
			}
		}
	}
	switch {
	case len(work) > 0 || calculating:
		f.view.State = "indexing"
	case waiting:
		f.view.State = "waiting"
	case following:
		f.view.State = "following"
	case failed:
		f.view.State = "error"
	default:
		f.view.State = "complete"
	}
	if len(work) == 0 {
		return nil
	}
	slices.SortStableFunc(work, func(a, b fieldCandidate) int {
		// A primary at the moving tip outranks even a large lookup build.
		if a.ahead && b.ahead && (a.lookup == nil) != (b.lookup == nil) {
			if a.lookup == nil {
				return -1
			}
			return 1
		}
		if a.ahead != b.ahead {
			if a.ahead {
				return -1
			}
			return 1
		}
		if a.at != b.at {
			if a.at < b.at {
				return -1
			}
			return 1
		}
		if f.view.Tracks[a.index].ID == "source.block" {
			return -1
		}
		if f.view.Tracks[b.index].ID == "source.block" {
			return 1
		}
		return 0
	})
	// Use the same checked input for a compatible native column, locators
	// and current state. Prefer the column collector when the earliest
	// candidate happens to be a position or state track. Rolling ownership,
	// peer permissions, gaps and checkpoint verification still take priority.
	if len(work[0].projections) > 0 {
		for i, c := range work[1:] {
			if c.canProject() && c.at == work[0].at && c.peers == work[0].peers && c.ahead == work[0].ahead {
				work[0], work[i+1] = work[i+1], work[0]
				break
			}
		}
	}
	pick := &work[0]
	if pick.cold != nil || pick.lookup != nil || pick.rewindState {
		return pick
	}
	// A finite plan keeps its original end; only the size of its next step
	// changes. Tied fields stay together. A later cursor never skips a gap.
	canShare := false
	first := f.view.Tracks[pick.index].fieldRunTrack
	if pick.source != nil {
		pick.need, _ = parseBitcoinFields(pick.source.Fields)
	}
	for _, other := range work[1:] {
		// A fresh joint selection owns one set of row boundaries. A prior
		// plan keeps its original identity until its last acknowledged chunk.
		if other.rewindState {
			continue
		}
		peer := f.view.Tracks[other.index].fieldRunTrack
		if (len(pick.projections) > 0 || pick.canProject()) && len(other.projections) > 0 && pick.at == other.at && pick.peers == other.peers {
			pick.projections = append(pick.projections, other.index)
			pick.end = min(pick.end, other.end)
			continue
		}
		if pick.source == nil && other.source == nil && other.cold == nil && other.lookup == nil && pick.at == other.at && pick.planEnd == other.planEnd && first.From == peer.From && first.To == peer.To && first.Follow == peer.Follow && first.Keep == 0 && peer.Keep == 0 && first.AllowPeers == peer.AllowPeers && pick.need.columnar() && other.need.columnar() && pick.need.has("expanded") == other.need.has("expanded") {
			pick.need |= other.need
		}
		if other.at > pick.at {
			pick.end = min(pick.end, other.at-1)
		}
		if other.at == pick.at {
			pick.end = min(pick.end, pick.at+31)
		}
		if pick.peers && other.peers && other.at >= pick.at && other.at <= pick.at+15 {
			canShare = true
		}
	}
	if canShare {
		found := false
		for _, s := range f.shares {
			if s.first <= pick.at && pick.at <= s.last {
				found = true
				break
			}
		}
		if !found && len(f.shares) < 2 {
			f.shares = append(f.shares, fieldShare{indexDigest(randomRequestID())[:32], pick.at, min(pick.at+15, f.tip)})
		}
	}
	return pick
}

func (c fieldCandidate) canProject() bool {
	return c.cold == nil && c.lookup == nil && !c.rewindState && c.need.columnar() &&
		c.need.scope("transactions") && !c.need.has("expanded") && !c.need.has("block")
}

func (f *fieldRunner) step(ctx context.Context, c fieldCandidate) error {
	if c.rewindState {
		return f.rewindCoins(ctx, c)
	}
	if len(c.projections) > 0 {
		return f.advanceProjections(ctx, c)
	}
	return f.stepColumn(ctx, c)
}

func (f *fieldRunner) stepColumn(ctx context.Context, c fieldCandidate) error {
	s := f.service
	t := &f.view.Tracks[c.index]
	if c.lookup != nil {
		return f.advanceLookup(ctx, t, *c.lookup)
	}
	if c.cold != nil {
		prev := c.cold
		n := tableResumeMaxChunks
		req := tableSegmentRequest{Action: "resume", ID: prev.ID, Previous: prev.Revision, MaxChunks: &n}
		result, _, err := s.readSegment(ctx, "", &req, prev.Live)
		if err != nil {
			return err
		}
		status, ok := result.(tableSegmentStatus)
		if !ok || status.State == "damaged" || status.State == "stale" || status.State == "unavailable" {
			return fmt.Errorf("cannot recheck saved chunks: %s", status.Message)
		}
		if status.Checked <= prev.Checked && status.State == "resume" {
			return fmt.Errorf("saved chunks changed during verification. Recheck the range")
		}
		if status.Keep > 0 && status.State == "ready" {
			_, _, err = s.resumeWindow(ctx, status)
		}
		return err
	}
	// The service lock is shared with every ordinary Table request. Release
	// it between chunks, including when the historical range spans years.
	from, to := c.at, c.end
	if c.source != nil {
		from = c.source.From
	}
	blocks := int(min(int64(bitcoinFieldMaxBlocks), c.end-c.at+1))
	if blocks < 1 {
		return fmt.Errorf("the reviewed field range changed")
	}
	finiteEnd := t.Target
	if !c.live && c.source == nil {
		// Do not create one finite source per scheduler turn. A later saved
		// island ends this plan, but a peer window or another track does not.
		finiteEnd = c.planEnd
	}
	if c.live {
		to = c.at + int64(blocks) - 1
	} else {
		to = finiteEnd
	}
	req := tableSegmentRequest{Fields: c.need.names(), From: &from, To: &to, Keep: t.Keep, Owner: t.Owner, AllowPeers: c.peers}
	for _, r := range f.shares {
		if c.peers && c.at >= r.first && c.at <= r.last {
			req.ShareID = r.id
			req.ShareFrom = &r.first
			req.ShareTo = &r.last
			if c.live {
				to = min(to, r.last)
			}
			break
		}
	}
	if c.live || c.source == nil {
		start, e := s.app.blockHashTarget(from)
		if e != nil || !start.LocalHeader {
			return fmt.Errorf("missing checked header at block %d", from)
		}
		end, e := s.app.blockHashTarget(to)
		if e != nil || !end.LocalHeader {
			return fmt.Errorf("missing checked header at block %d", to)
		}
		req.FromHash, req.ToHash = start.HashDisplay, end.HashDisplay
		if c.source != nil && (c.source.FromHash != req.FromHash || c.source.Through != c.at-1) {
			return fmt.Errorf("Live range changed. Check the saved data")
		}
	}
	var result any
	var err error
	if c.live {
		req.Action = "append"
		if c.source != nil {
			req.Previous = c.source.Revision
		}
		result, _, err = s.appendLive(ctx, req)
	} else {
		if c.source == nil {
			status, _, e := s.create(ctx, req)
			if e != nil {
				return e
			}
			if status.Through >= c.at {
				return nil
			}
			c.source = &status
		}
		req.Action = "advance"
		req.ID = c.source.ID
		req.Previous = c.source.Revision
		req.MaxBlocks = &blocks
		result, _, err = s.advance(ctx, req)
	}
	if err != nil {
		return err
	}
	status, ok := result.(tableSegmentStatus)
	if !ok {
		return fmt.Errorf("unexpected Table save response")
	}
	if status.State == "blocked" && status.BlockedReason == "space" {
		return fmt.Errorf("%w for the next column. %s", errTableStoreFull, status.Message)
	}
	if status.State == "blocked" && (status.BlockedReason == "peer" || status.BlockedReason == "missing") && status.VerifiedThrough < c.at {
		return fmt.Errorf("Missing local block %d. %s", c.at, status.Message)
	}
	// A committed append may invalidate more watched data than can be
	// checked in a single request. Use the ordinary bounded recheck on
	// the next turn. Never count Through as verified or refetch the span.
	if status.State == "resume" && status.Checked < status.Segments &&
		status.Through >= c.at && status.Through <= c.end && status.From == from && status.Live == c.live {
		return nil
	}
	if status.VerifiedThrough < c.at || status.VerifiedThrough > c.end {
		return fmt.Errorf("check the saved field at block %d. %s", c.at, status.Message)
	}
	return nil
}

func (f *fieldRunner) turn(ctx context.Context) (bool, error) {
	s := f.service
	select {
	case s.slot <- struct{}{}:
		defer func() { <-s.slot }()
	case <-ctx.Done():
		return false, ctx.Err()
	}
	f.raw = s.app.rawRange.snapshot()
	if err := f.short(ctx); err != nil {
		return false, err
	}
	list, err := f.readSources(ctx)
	if err != nil {
		return false, err
	}
	if f.source != nil && f.coinFork < f.coinHead.tip().Height {
		return true, f.recoverTransactions(ctx)
	}
	if f.source != nil && !f.undoChecked {
		if err := f.prepareUndoHeaders(ctx); err != nil {
			return false, err
		}
		f.undoChecked = true
	}
	c := f.choose(list)
	if c == nil {
		if f.view.State == "error" {
			return false, nil
		}
		return f.catchUpTransactions(ctx)
	}
	t := &f.view.Tracks[c.index]
	// Keep the original source permission in the journal. Local work needs
	// neither a peer budget nor a sharing round while Settings is offline.
	approved := c.peers
	c.peers = approved && s.app.rawWindowPeers()
	boundary := fieldWorkBoundary{pin: f.pin, deadline: time.Now().Add(900 * time.Millisecond)}
	if c.need.has("expanded") {
		// The physical layout can cover the rest of this reviewed plan in a
		// single file pass. Receipts and progress remain bounded by this step.
		boundary.layoutThrough = min(c.planEnd, t.Target)
	}
	step, done := context.WithTimeout(context.WithValue(ctx, fieldWorkKey{}, boundary), 90*time.Second)
	defer done()
	err = f.step(step, *c)
	if err == nil {
		if t.State != "waiting" {
			delete(f.retry, t.ID)
			delete(f.blockRetry, t.ID)
		}
		return true, nil
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	// Retry low space, missing bodies and a contended writer. An
	// ambiguous commit, a broken anchor or a damaged segment is terminal.
	if tableStorageFull(err) {
		t.State = "waiting"
		t.Message = "Storage paused. " + err.Error()
		f.retry[t.ID] = time.Now().Add(10 * time.Second)
	} else if errors.Is(err, errTablePeerSettings) || strings.HasPrefix(err.Error(), "Missing local block ") {
		t.State = "waiting"
		t.Message = s.app.tableBlockWait(c.at, approved, false)
		if !approved && t.AllowPeers {
			// A retained parent owns acquisition for this field.
			t.Message = err.Error()
		}
		if f.blockRetry == nil {
			f.blockRetry = make(map[string]time.Time)
		}
		f.blockRetry[t.ID] = time.Now().Add(3 * time.Second)
	} else if strings.Contains(err.Error(), "another Bitcoin field save is in progress") {
		t.State = "waiting"
		t.Message = err.Error()
		f.retry[t.ID] = time.Now().Add(3 * time.Second)
	} else {
		t.State = "error"
		t.Message = err.Error()
	}
	return true, nil
}
func (f *fieldRunner) work(ctx context.Context, publish func(fieldRunView)) error {
	defer f.closeCoins()
	sourceChanged := f.service.app.tableSourceChanges()
	f.engine = f.startRuntime(ctx)
	defer f.engine.close()
	f.phase = map[string]bool{}
	f.retry = map[string]time.Time{}
	f.lookups = map[string]string{}
	defer func() {
		if len(f.shares) == 0 {
			return
		}
		f.service.slot <- struct{}{}
		defer func() { <-f.service.slot }()
		for _, s := range f.shares {
			f.release(s)
		}
	}()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		advanced, err := f.turn(ctx)
		if err != nil {
			return err
		}
		if !f.view.active() {
			// launchFieldRun publishes the terminal state after the writer
			// has closed and the final intent is durable. Advertising completion
			// here let a quit cancel that save and relaunch the job on restart.
			return nil
		}
		publish(f.view)
		if !advanced {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-sourceChanged:
				sourceChanged = f.service.app.tableSourceChanges()
				clear(f.blockRetry)
			case <-time.After(time.Second):
			}
		}
	}
}
