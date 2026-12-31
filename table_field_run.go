package main

// Native Table work belongs to the profile. The browser reviews a selection
// once and then only observes it. Neither polling nor opening a tab starts work.
// The journal stores intent. Coverage always comes from the existing checked
// Table sources, including after a crash between a commit and its reply.
import (
	"./internal/fieldhost"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

const fieldRunLimit = 64

type fieldRunTrack struct {
	ID         string   `json:"id"`
	Fields     []string `json:"fields"`
	From       int64    `json:"from"`
	To         int64    `json:"to"`
	FromHash   string   `json:"from_hash"`
	ToHash     string   `json:"to_hash"`
	Follow     bool     `json:"follow"`
	AllowPeers bool     `json:"allow_peers"`
	Keep       int      `json:"keep,omitempty"`
	Owner      string   `json:"owner,omitempty"`
	Secondary  bool     `json:"secondary,omitempty"`
	Amounts    bool     `json:"amounts,omitempty"`
	Scripts    bool     `json:"scripts,omitempty"`
	NoUndo     bool     `json:"no_undo,omitempty"`
	UndoLimit  *int     `json:"undo_limit,omitempty"`
	Recipe     string   `json:"recipe,omitempty"`
	// Fingerprint of the definition approved in the Table editor. Program
	// source is never part of a status response, track label or URL.
	Formula    string `json:"formula,omitempty"`
	Definition string `json:"definition,omitempty"`
	Origin     int64  `json:"origin,omitempty"`
}
type fieldRunRequest struct {
	Action   string            `json:"action"`
	Previous string            `json:"previous"`
	Tracks   []fieldRunTrack   `json:"tracks,omitempty"`
	Raw      *rawRangeRequest  `json:"raw,omitempty"`
	RawID    string            `json:"raw_id,omitempty"`
	Track    string            `json:"track,omitempty"`
	Books    map[string]string `json:"books,omitempty"`
}
type fieldRunProgress struct {
	fieldRunTrack
	Proof   string `json:"proof,omitempty"`
	State   string `json:"state"`
	Through int64  `json:"through"`
	Target  int64  `json:"target"`
	First   int64  `json:"first"`
	Message string `json:"message"`
}
type fieldRunView struct {
	ID       string             `json:"id"`
	Sequence uint64             `json:"sequence"`
	State    string             `json:"state"`
	Store    string             `json:"-"`
	Message  string             `json:"message,omitempty"`
	Tracks   []fieldRunProgress `json:"tracks"`
	Engine   bool               `json:"engine,omitempty"`
	books    map[string]string
}
type fieldRunIntent struct {
	Schema   int          `json:"schema"`
	Store    string       `json:"store"`
	Run      fieldRunView `json:"run"`
	Checksum string       `json:"checksum"`
	Approval []byte       `json:"approval,omitempty"`
}
type fieldRunController struct {
	op      sync.Mutex // admission, pause/stop, startup and worker handoff
	mu      sync.Mutex // short progress snapshots only
	view    fieldRunView
	service *tableSegments
	cancel  context.CancelFunc
	done    chan struct{}
	closed  bool
}

func (v fieldRunView) active() bool {
	return v.State == "indexing" || v.State == "following" || v.State == "waiting"
}
func (v fieldRunView) clone() fieldRunView {
	v.Tracks = slices.Clone(v.Tracks) // field masks are immutable
	return v
}
func (c *fieldRunController) snapshot() *fieldRunView {
	if c.service == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.view.clone()
	v.Engine = fieldhost.Supported
	if v.State == "" {
		v.State = "idle"
	}
	return &v
}
func (c *fieldRunController) active() bool { v := c.snapshot(); return v != nil && v.active() }
func (c *fieldRunController) publish(v fieldRunView) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v.Sequence = c.view.Sequence + 1
	c.view = v.clone()
}
func (c *fieldRunController) drain() {
	if c.cancel != nil {
		c.cancel()
		<-c.done
		c.done, c.cancel = nil, nil
	}
}
func fieldIntentPath(root string) string {
	return filepath.Join(root, "indexes", "table-field-run.json")
}
func (a *app) jobPath(c *fieldRunController) string {
	if c == &a.recipeRun {
		return filepath.Join(a.dataDir, "indexes", "table-recipe-run.json")
	}
	return fieldIntentPath(a.dataDir)
}
func saveFieldIntent(root string, v fieldRunView) error {
	return saveJobIntent(root, fieldIntentPath(root), v)
}
func saveJobIntent(root, path string, v fieldRunView) error {
	if v.ID == "" && v.State == "idle" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	doc := fieldRunIntent{Schema: 1, Store: v.Store, Run: v}
	doc.Run = v.clone()
	for i := range doc.Run.Tracks {
		doc.Run.Tracks[i].Proof = ""
	}
	if (v.active() || v.State == "paused") && len(v.books) > 0 {
		raw, err := json.Marshal(v.books)
		if err != nil {
			return err
		}
		if len(raw) > 6<<20 {
			return fmt.Errorf("the approved formulas need more than 6 MiB. Select fewer at once")
		}
		doc.Approval, err = fieldhost.Protect(raw, v.approvalKey(root), false)
		if err != nil {
			return err
		}
	}
	doc.Checksum = indexDigest(doc)
	b, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	return atomicWriteBytes(path, b)
}
func fieldStoreKey(pin tableStorePin) string {
	return indexDigest([]string{pin.path, pin.namespace})
}

// Only original serialized columns use this path. A derived column, formula
// or child table cannot silently turn into a job for its inputs.
func fieldRunFields(id string) []string {
	if isLocator(id) || statefulID(id) {
		return []string{"header", id}
	}
	if mask := columnMask(id); mask != 0 {
		return mask.names()
	}
	switch id {
	case "blocks.version", "blocks.previous_hash", "blocks.merkle_root", "blocks.timestamp", "blocks.bits", "blocks.nonce":
		return []string{"header"}
	case "source.block":
		return []string{"header", "block"}
	default:
		return nil
	}
}
func (t fieldRunTrack) valid() error {
	expected := fieldRunFields(t.ID)
	got, err := parseBitcoinFields(t.Fields)
	mask, _ := parseBitcoinFields(expected)
	if t.Recipe != "" && ((!isLocator(t.ID) && !statefulID(t.ID)) || !recipeStoreHashValid(t.Recipe)) {
		return fmt.Errorf("review the index recipe revision")
	}
	if t.ID == keyedTrack && t.Recipe == "" {
		return fmt.Errorf("select a saved keyed recipe")
	}
	if t.UndoLimit != nil && (t.Recipe == "" || !statefulID(t.ID) || *t.UndoLimit < 0 || *t.UndoLimit > maxStateUndo || t.NoUndo != (*t.UndoLimit == 0)) {
		return fmt.Errorf("review the saved Undo limit")
	}
	if !statefulID(t.ID) && t.NoUndo || t.ID != coinTrack && (t.Amounts || t.Scripts) {
		return fmt.Errorf("coin fields require the UTXO Set")
	}
	if statefulID(t.ID) && (t.From != 0 || t.Keep != 0 || t.FromHash != genesisHashDisplay) {
		return fmt.Errorf("current state needs a continuous chain from genesis. Its undo window is independent of Live")
	}
	if isLocator(t.ID) || statefulID(t.ID) {
		if !slices.Equal(t.Fields, []string{"header", t.ID}) || t.Formula != "" || t.Secondary {
			return fmt.Errorf("review the selected lookup or state track")
		}
		expected = []string{"header", t.ID}
		got, mask, err = 3, 3, nil
	}
	if got.has("expanded") {
		return errLegacyExpansion
	}
	if t.Formula != "" {
		if !fieldhost.Supported || len(expected) > 0 || len(t.ID) == 0 || len(t.ID) > 2048 || !recipeStoreHashValid(t.Formula) || !recipeStoreHashValid(t.Definition) || err != nil || !got.has("header") || t.Origin < 0 || t.Origin > t.From || t.Keep == 0 && t.Origin != t.From {
			return fmt.Errorf("review the selected Table formula")
		}
	} else if len(expected) == 0 || err != nil || got != mask || t.Origin != 0 || t.Definition != "" {
		return fmt.Errorf("review the selected Table columns")
	}
	// State is a continuous cursor. Its lifetime is independent of the
	// maximum size of any one immutable, paged Table result.
	validRange := tableSegmentRange(t.From, t.To)
	if statefulID(t.ID) {
		validRange = t.To >= 0 && t.To <= 1<<31-1
	}
	if !validRange || !recipeStoreHashValid(t.FromHash) || !recipeStoreHashValid(t.ToHash) {
		return fmt.Errorf("a field needs both checked ends of its range")
	}
	if t.Keep < 0 || t.Keep > tableWindowMax || t.Keep == 0 && t.Owner != "" || t.Keep > 0 && (!recipeStoreHashValid(t.Owner) || t.To-t.From >= int64(t.Keep)) {
		return fmt.Errorf("review the field's Live retention limit")
	}
	if t.ID == "source.block" && t.Keep == 0 {
		return fmt.Errorf("use the Raw Blocks archive for Keep all")
	}
	if len(expected) == 1 && !t.Secondary || t.ID == "source.block" && t.Secondary {
		return fmt.Errorf("review the index selection")
	}
	return nil
}
func (a *app) fieldRunPin(tracks []fieldRunProgress, store string) (tableStorePin, error) {
	var none tableStorePin
	if len(tracks) < 1 || len(tracks) > fieldRunLimit {
		return none, fmt.Errorf("select 1 to %d Table fields", fieldRunLimit)
	}
	a.headerChainMu.RLock()
	defer a.headerChainMu.RUnlock()
	v, err := a.openBlockHashesLocked()
	if err != nil {
		return none, err
	}
	defer v.close()
	seen := map[string]bool{}
	groups := map[string][]fieldRunTrack{}
	for _, t := range tracks {
		if t.Owner != "" {
			groups[t.Owner] = append(groups[t.Owner], t.fieldRunTrack)
		}
		if err = t.valid(); err != nil {
			return none, err
		}
		if seen[t.ID] {
			return none, fmt.Errorf("a field is already running")
		}
		seen[t.ID] = true
		for _, p := range []struct {
			n    int64
			hash string
		}{{t.From, t.FromHash}, {t.To, t.ToHash}} {
			if store != "" && statefulID(t.ID) && t.Follow && p.n > 0 {
				continue
			}
			x, e := v.at(p.n)
			if e != nil || !x.LocalHeader || x.HashDisplay != p.hash {
				return none, fmt.Errorf("the selected header changed at block %d. Review the range", p.n)
			}
		}
	}
	for _, g := range groups {
		if len(g) < 2 {
			continue
		}
		parent := false
		base := g[0]
		for _, r := range g {
			if r.Keep != base.Keep || r.From != base.From || r.To != base.To || r.AllowPeers != base.AllowPeers || r.Follow != base.Follow || r.Formula != "" {
				return none, fmt.Errorf("review the rolling fields together")
			}
			if r.ID == "source.block" {
				parent = true
				continue
			}
			m := columnMask(r.ID)
			if m == 0 || m.has("transactions.offset") || m.has("transactions.txid") || m.scope("operations") {
				return none, fmt.Errorf("only native expansions can share the rolling Blocks range")
			}
		}
		if !parent {
			return none, fmt.Errorf("select Blocks to share a rolling window")
		}
	}
	gatewayIndexFolderMu.RLock()
	defer gatewayIndexFolderMu.RUnlock()
	pin, err := a.pinTableStoreLocked()
	if err == nil && store != "" && store != fieldStoreKey(pin) {
		err = fmt.Errorf("the index folder changed. Review the Table range")
	}
	if err == nil {
		err = pin.writable()
	}
	if err == nil {
		if err = pin.resolveTimeline(); err != nil {
			return none, err
		}
		for _, t := range tracks {
			if t.Recipe == "" && t.Formula == "" {
				if role := timelineRole(t.ID); role != "" && pin.program(role) == nil {
					return none, errMissingRole
				}
			}
			if t.Recipe != "" {
				if err = pin.bindProgram(t.ID, t.Recipe); err != nil {
					return none, err
				}
			}
		}
	}
	return pin, err
}

func (a *app) handleFieldRun(w http.ResponseWriter, r *http.Request) {
	a.handleFieldJob(w, r, &a.fieldRun)
}
func (a *app) handleFieldJob(w http.ResponseWriter, r *http.Request, c *fieldRunController) {
	w.Header().Set("Cache-Control", "no-store")
	if !localTableRequest(r) {
		jsonError(w, 403, fmt.Errorf("local management required"))
		return
	}
	if r.URL.RawQuery != "" {
		jsonError(w, 400, fmt.Errorf("no parameters expected"))
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, c.snapshot())
		return
	}
	if !indexMethod(w, r, http.MethodPost) {
		return
	}
	if mt, _, e := mime.ParseMediaType(r.Header.Get("Content-Type")); e != nil || mt != "application/json" {
		jsonError(w, 415, fmt.Errorf("application/json required"))
		return
	}
	var req fieldRunRequest
	var raw json.RawMessage
	if !boundedIndexRequestBody(w, r, &raw, 6<<20) {
		return
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if recipeValidateJSON(raw) != nil || dec.Decode(&req) != nil {
		jsonError(w, 400, fmt.Errorf("invalid Table job request"))
		return
	}
	if err := a.changeFieldJob(c, req); err != nil {
		jsonError(w, 409, err)
		return
	}
	writeJSON(w, map[string]any{"field_run": c.snapshot(), "raw_run": a.rawRange.snapshot()})
}

func (a *app) changeFieldRun(q fieldRunRequest) error {
	return a.changeFieldJob(&a.fieldRun, q)
}

// One intent per lane. Both workers acquire the same Table publication slot.
// A copied recipe cannot cancel a live track, adopt a rolling source, start
// a raw capture, or write a reviewed store, even after a restart.
func (a *app) validateJob(c *fieldRunController, t fieldRunTrack) error {
	if (c == &a.recipeRun) != (t.Recipe != "") || t.Recipe != "" && (t.Keep != 0 || t.Owner != "") {
		return fmt.Errorf("review copies separately from the main Timeline")
	}
	return nil
}
func (a *app) changeFieldJob(c *fieldRunController, q fieldRunRequest) error {
	if c == &a.recipeRun && (q.Raw != nil || q.RawID != "" || len(q.Books) > 0) {
		return fmt.Errorf("copies only use their own recipe selection")
	}
	for _, t := range q.Tracks {
		if err := a.validateJob(c, t); err != nil {
			return err
		}
	}
	c.op.Lock()
	defer c.op.Unlock()
	if c.closed || c.service == nil {
		return fmt.Errorf("Gateway is closing")
	}
	prev := *c.snapshot()
	if q.Previous != prev.ID {
		return fmt.Errorf("the active field selection changed. Reopen the review")
	}
	if q.Action != "start" && (len(q.Tracks) != 0 || q.Raw != nil || len(q.Books) != 0) {
		return fmt.Errorf("a control cannot change the approved range")
	}
	if q.Raw != nil && q.RawID != "" {
		return fmt.Errorf("check the active Raw Blocks run")
	}
	if q.Action != "remove" && q.Track != "" {
		return fmt.Errorf("unexpected track selection")
	}
	v := prev.clone()
	var pin tableStorePin
	var err error
	switch q.Action {
	case "start":
		if prev.State == "paused" || len(q.Tracks) == 0 {
			return fmt.Errorf("resume the paused job or review new fields")
		}
		if !prev.active() {
			v = fieldRunView{}
		}
		v.Tracks = slices.DeleteFunc(v.Tracks, func(t fieldRunProgress) bool { return t.State == "complete" || t.State == "error" })
		for _, t := range q.Tracks {
			v.Tracks = append(v.Tracks, fieldRunProgress{fieldRunTrack: t, State: "indexing", Through: t.From - 1, First: t.From, Target: t.To, Message: "Checking saved Table data…"})
		}
		v.State = "indexing"
	case "pause":
		if !v.active() {
			return fmt.Errorf("no running Table fields to pause")
		}
		v.State = "paused"
	case "resume":
		if v.State != "paused" {
			return fmt.Errorf("the Table job is not paused")
		}
		v.State = "indexing"
	case "cancel":
		if !v.active() && v.State != "paused" {
			return fmt.Errorf("no active Table job")
		}
		v.State = "stopped"
	case "remove":
		if !v.active() && v.State != "paused" {
			return fmt.Errorf("no active Table job")
		}
		n := len(v.Tracks)
		v.Tracks = slices.DeleteFunc(v.Tracks, func(t fieldRunProgress) bool { return t.ID == q.Track })
		if len(v.Tracks) == n {
			return fmt.Errorf("the field is not active")
		}
		if len(v.Tracks) == 0 {
			v.State = "stopped"
		}
	default:
		return fmt.Errorf("unknown Table job action")
	}
	if err = v.bindBooks(q); err != nil {
		return err
	}
	if v.active() {
		pin, err = a.fieldRunPin(v.Tracks, v.Store)
		if err != nil {
			return err
		}
		if c == &a.recipeRun && q.Action == "start" {
			for _, fresh := range q.Tracks {
				if !statefulID(fresh.ID) {
					continue
				}
				gatewayIndexFolderMu.RLock()
				err = pin.readCoins(context.Background(), func(_ *tableStateDB, h stateHead) error {
					_, e := pin.reviewState(h, fresh)
					return e
				})
				gatewayIndexFolderMu.RUnlock()
				if err != nil {
					return err
				}
			}
		}
		v.Store = fieldStoreKey(pin)
		if _, err = v.useTransactions(pin); err != nil {
			return err
		}
	}
	// Raw Blocks has its own checkpoints and peer controller. A join never
	// replaces its request or widens the previously approved raw range.
	rc := &a.rawRange
	rc.op.Lock()
	defer rc.op.Unlock()
	raw := rc.snapshot()
	if rc.closed {
		return fmt.Errorf("Gateway is closing")
	}
	if q.RawID != "" && (!raw.locked() || raw.ID != q.RawID) {
		return fmt.Errorf("Raw Blocks changed. Check progress")
	}
	if q.Raw != nil {
		if _, busy := rawBatchOwners.Load(a); busy || raw.locked() {
			return fmt.Errorf("a Raw Blocks job already exists")
		}
		if err = a.checkRawRange(*q.Raw); err != nil {
			return err
		}
	}
	c.drain()
	// The writer may have finished a chunk while the request was checked.
	// Carry over its progress for display only. Never use it to skip a read.
	last := *c.snapshot()
	for i := range v.Tracks {
		for _, t := range last.Tracks {
			if prev.active() || prev.State == "paused" {
				if t.ID == v.Tracks[i].ID && t.State != "complete" && t.State != "error" {
					v.Tracks[i] = t
				}
			}
		}
	}
	recoverLast := func(e error) error {
		if last.active() {
			if p, x := a.fieldRunPin(last.Tracks, last.Store); x == nil {
				a.launchFieldJob(c, last, p)
			} else {
				last.State = "error"
				last.Message = x.Error()
				c.publish(last)
			}
		}
		return e
	}
	v.ID = randomRequestID()
	v.Message = ""
	if v.State == "stopped" {
		v.Message = "Field indexing stopped. Verified chunks are kept."
	}
	if v.State == "paused" {
		v.Message = "Field indexing paused. Verified chunks are kept."
	}
	if err = saveJobIntent(a.dataDir, a.jobPath(c), v); err != nil {
		return recoverLast(err)
	}
	if q.Raw != nil {
		_, err = a.beginRawRange(rawRangeRun{rawRangeRequest: *q.Raw, ID: randomRequestID()})
	} else if q.RawID != "" && q.Action != "start" {
		_, err = a.controlRawRange(q.RawID, q.Action)
	}
	if err != nil {
		if e := saveJobIntent(a.dataDir, a.jobPath(c), last); e != nil {
			v.State = "error"
			v.Message = "Check the saved Table request before restarting: " + e.Error()
			c.publish(v)
			return errors.New(v.Message)
		}
		return recoverLast(err)
	}
	if v.active() {
		a.launchFieldJob(c, v, pin)
	} else {
		c.publish(v)
	}
	return nil
}

func (a *app) closeFieldRun() {
	a.fieldRun.closeJob()
	a.recipeRun.closeJob()
}
func (c *fieldRunController) closeJob() {
	c.op.Lock()
	defer c.op.Unlock()
	c.closed = true
	c.drain()
}
func (a *app) restoreFieldRun() {
	a.restoreJob(&a.fieldRun)
	a.restoreJob(&a.recipeRun)
}
func (a *app) restoreJob(c *fieldRunController) {
	c.op.Lock()
	defer c.op.Unlock()
	if c.closed || c.service == nil || c.snapshot().State != "idle" {
		return
	}
	var doc fieldRunIntent
	err := utxoReadJSON(context.Background(), a.jobPath(c), 12<<20, &doc)
	if os.IsNotExist(err) {
		return
	}
	saved := doc.Checksum
	doc.Checksum = ""
	v := doc.Run
	for i := range v.Tracks {
		v.Tracks[i].Proof = ""
	}
	v.Store = doc.Store
	if err != nil || doc.Schema != 1 || saved != indexDigest(doc) || len(v.ID) != 24 || !validHash(doc.Store) || len(v.Tracks) > fieldRunLimit {
		c.publish(fieldRunView{State: "error", Message: "Saved field request is damaged. Review the selected fields."})
		return
	}
	if !v.active() && v.State != "paused" {
		if v.State == "complete" || v.State == "error" || v.State == "stopped" {
			c.publish(v)
		}
		return
	}
	for _, t := range v.Tracks {
		if err := a.validateJob(c, t.fieldRunTrack); err != nil {
			c.publish(fieldRunView{State: "error", Message: err.Error()})
			return
		}
	}
	if err := v.restoreBooks(a.dataDir, doc.Approval); err != nil {
		v.State = "error"
		v.Message = err.Error()
		c.publish(v)
		return
	}
	pin, err := a.fieldRunPin(v.Tracks, v.Store)
	if err == nil {
		// Replace a saved full selection once, including a paused intent.
		// Re-protect its existing approved formulas with the new selection.
		var changed bool
		if changed, err = v.useTransactions(pin); changed && err == nil {
			err = saveJobIntent(a.dataDir, a.jobPath(c), v)
		}
	}
	if err != nil {
		v.State = "error"
		v.Message = err.Error()
		c.publish(v)
		return
	}
	for i := range v.Tracks {
		t := &v.Tracks[i]
		t.Through = t.From - 1
		t.Target = t.To
		t.First = t.From
		t.State = "indexing"
		t.Message = "Rechecking saved Table data…"
	}
	if v.State == "paused" {
		c.publish(v)
		return
	}
	v.State = "indexing"
	v.Message = ""
	a.launchFieldJob(c, v, pin)
}
func (a *app) launchFieldJob(c *fieldRunController, v fieldRunView, pin tableStorePin) {
	parent := context.Background()
	if a.network != nil && a.network.ctx != nil {
		parent = a.network.ctx
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	c.done, c.cancel = done, cancel
	c.publish(v)
	a.startUpdateAwareWorker(func() {
		defer close(done)
		defer cancel()
		runner := fieldRunner{service: c.service, pin: pin, view: v}
		err := runner.work(ctx, c.publish)
		if ctx.Err() != nil {
			return
		}
		v = runner.view
		if err != nil {
			v.State = "error"
			v.Message = err.Error()
		}
		if e := saveJobIntent(a.dataDir, a.jobPath(c), v); e != nil {
			v.State = "error"
			v.Message = "Unable to save Table run state: " + e.Error()
		}
		c.publish(v)
	})
}
