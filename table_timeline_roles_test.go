package main

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// Enter these definitions independently of the embedded recipes. In
// particular, inputs and outputs use transaction_start supplied by the
// event parser. No copied defaults or inherited result directories.
func authoredTimeline() []streamDefinition {
	return []streamDefinition{
		{Name: "My transactions", Format: indexLanguage, Table: "transactions", Storage: "positions+keys", Fields: map[string]string{
			"start": "header_bytes + COMPACT_SIZE_LEN(transaction_count) + prior_transactions_bytes", "key": "txid"}},
		{Name: "My inputs", Format: indexLanguage, Table: "inputs", Storage: "positions", Fields: map[string]string{
			"start": "transaction_start + 4 + 2 * has_witness + COMPACT_SIZE_LEN(input_count) + prior_inputs_bytes"}},
		{Name: "My outputs", Format: indexLanguage, Table: "outputs", Storage: "positions", Functions: []string{"PREFIX(w, n) = 4 + 2*w + COMPACT_SIZE_LEN(n)"}, Fields: map[string]string{
			"start": "transaction_start + PREFIX(has_witness,input_count) + inputs_bytes + COMPACT_SIZE_LEN(output_count) + prior_outputs_bytes"}},
		{Name: "My spending links", Format: indexLanguage, Table: "inputs", Storage: "references", Fields: map[string]string{
			"include": "coinbase == 0", "key": "OUTPOINT(previous_txid, previous_output)", "transaction": "tx_index", "input": "input_index"}},
		{Name: "My output fields", Format: indexLanguage, Table: "outputs", Storage: "columns", Fields: map[string]string{
			"transaction": "tx_index", "key": "OUTPOINT(txid,output_index)", "value": "LE(output_start, 8)", "script_start": "output_start + 8 + COMPACT_SIZE_LEN(script_length)", "script_length": "COMPACT_SIZE(output_start + 8)"}},
		{Name: "My unspent outputs", Format: indexLanguage, Table: "inputs+outputs", Storage: "current", Fields: map[string]string{
			"remove_if": "coinbase == 0", "remove_key": "OUTPOINT(previous_txid,previous_output)",
			"create_if":  "height > 0 && script_length <= 10000 && (script_length == 0 || first_byte != 106)",
			"create_key": "OUTPOINT(txid,output_index)", "value": "value_sats", "script_start": "script_offset", "script_length": "script_length",
			"can_spend": "is_reward == 0 || age >= 100", "balanced": "input_total >= output_total"}},
	}
}

func assignTimeline(t *testing.T, h http.Handler, d streamDefinition, expect int) streamQuery {
	t.Helper()
	var l streamLibrary
	streamCall(t, h, "", nil, 200, &l)
	q := streamQuery{Action: "check-track", Definition: &d}
	var r streamCard
	streamCall(t, h, "", q, 200, &r)
	if !r.Reviewed || r.ID == "" || r.Revision == "" {
		t.Fatal("assignment was not checked", r)
	}
	q.Action, q.ID, q.Revision, q.Profile = "save-track", r.ID, r.Revision, l.Timeline.Revision
	streamCall(t, h, "", q, expect, nil)
	return q
}

func runPublicTimeline(t *testing.T, a *app, h http.Handler, through int64, ids ...string) *fieldRunView {
	t.Helper()
	q := fieldRunRequest{Action: "start", Previous: a.fieldRun.snapshot().ID}
	for _, id := range ids {
		q.Tracks = append(q.Tracks, fieldSelect(t, a, id, 0, through, false))
	}
	fieldPost(t, h, q, 200)
	return fieldWait(t, a, func(s *fieldRunView) bool { return s.State == "complete" || s.State == "error" })
}

func TestRC12FromSources(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	a.sourcesOnly = true
	h := fieldTest(t, a)
	stateFillSources(t, a, blocks, -1)
	headers, err := os.ReadFile(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	var lib streamLibrary
	streamCall(t, h, "", nil, 200, &lib)
	if len(lib.Programs) != 0 || !lib.Timeline.SourcesOnly || len(lib.Timeline.Enabled) != 0 || lib.Columns.Revision != "" {
		t.Fatal("inherited track", lib.Timeline)
	}
	ids := []string{locatorTransactions, locatorInputs, locatorOutputs, locatorSpenders, transactionsValue, transactionsScript}
	for _, id := range ids {
		tr := fieldSelect(t, a, id, 0, 170, false)
		fieldPost(t, h, fieldRunRequest{Action: "start", Tracks: []fieldRunTrack{tr}}, 409)
	}
	defs := authoredTimeline()
	for i, def := range defs[:5] {
		q := assignTimeline(t, h, def, 200)
		if i == 0 {
			streamCall(t, h, "", q, 409, nil)
		}
		q.Action = "preview-track"
		q.Example = &indexExample{Height: 170, Tx: 1, Rows: def.Table}
		streamCall(t, h, "", q, 200, nil)
	}
	if j := runPublicTimeline(t, a, h, 170, ids...); j.State != "complete" {
		t.Fatal(j)
	}
	if r := currentReply(t, h, ""); r.State != "empty" || r.Rows != 0 || r.Height != -1 {
		t.Fatal("implicit state", r)
	}
	changed := defs[0]
	changed.Name = "Replacement"
	assignTimeline(t, h, changed, 409)
	assignTimeline(t, h, defs[5], 200)
	fieldRestart(t, a)
	if e := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "detached")); e != nil {
		t.Fatal(e)
	}
	if j := runPublicTimeline(t, a, h, 170, ids[3:]...); j.State != "complete" {
		t.Fatal(j)
	}
	fieldRestart(t, a)
	streamCall(t, h, "", nil, 200, &lib)
	if len(lib.Timeline.Enabled) != 6 || len(lib.Timeline.Names) != 6 || len(lib.Programs) != 5 || lib.Columns.Definition.Name != defs[4].Name {
		t.Fatal(lib.Timeline)
	}
	initial := currentReply(t, h, "")
	if !initial.Current || initial.Rows != 171 || initial.Total == nil || *initial.Total != 850000000000 || initial.Depth != 170 {
		t.Fatal(initial)
	}
	row, e := a.savedOutput(t.Context(), 9, 0, 0)
	if e != nil || row.Spend == nil || row.State != "spent" {
		t.Fatal(row, e)
	}
	row, e = a.savedOutput(t.Context(), 170, 1, 1)
	if e != nil || row.Value == nil || *row.Value != 4000000000 || row.Script == nil || *row.Script != stateViewTest(t, blocks, 170).Transactions[1].Outputs[1].ScriptPubKey {
		t.Fatal(row, e)
	}
	fieldHeaders(t, a, headers, 165)
	if j := runPublicTimeline(t, a, h, 165, ids[3:]...); j.State != "complete" {
		t.Fatal(j)
	}
	row, e = a.savedOutput(t.Context(), 9, 0, 0)
	if e != nil || row.Spend != nil || row.Value == nil || row.State != "unspent" || row.Script == nil {
		t.Fatal(row, e)
	}
	fieldHeaders(t, a, headers, 170)
	if j := runPublicTimeline(t, a, h, 170, ids[3:]...); j.State != "complete" {
		t.Fatal(j)
	}
	if final := currentReply(t, h, ""); final.Revision != initial.Revision || final.Rows != initial.Rows || final.Depth != 170 {
		t.Fatal("replay", initial, final)
	}
	assignTimeline(t, h, defs[5], 200)
	changed = defs[5]
	changed.Name = "Another rule"
	assignTimeline(t, h, changed, 409)
}

func TestRC12NoHiddenFallback(t *testing.T) {
	for i := range authoredTimeline() {
		d := authoredTimeline()[i]
		t.Run(d.Name, func(t *testing.T) {
			a, _, blocks := readyFixture(t, 10)
			a.sourcesOnly = true
			h := fieldTest(t, a)
			stateFillSources(t, a, blocks, -1)
			ids := []string{locatorTransactions}
			switch i {
			case 0:
				d.Fields["start"] = "header_bytes + 2 + prior_transactions_bytes"
			case 1:
				d.Fields["start"] += " + 1"
				ids = []string{locatorInputs}
			case 2:
				d.Fields["start"] += " + 1"
				ids = []string{locatorOutputs}
			case 3:
				d.Fields["include"] = "1"
				ids = []string{locatorSpenders}
			case 4:
				d.Fields["value"] = "0"
				ids = []string{transactionsValue}
			case 5:
				d.Fields["create_if"] = "0"
				for _, other := range authoredTimeline()[3:5] {
					assignTimeline(t, h, other, 200)
				}
				ids = []string{locatorSpenders, transactionsValue, transactionsScript}
			}
			assignTimeline(t, h, d, 200)
			j := runPublicTimeline(t, a, h, 10, ids...)
			if j.State != "error" {
				t.Fatal("wrong formula filled a Timeline role", j)
			}
			if r := currentReply(t, h, ""); r.Current {
				t.Fatal("unverified data", r)
			}
		})
	}
	for _, expr := range []string{"has_witness", "LE(0,8)", "READ(0)", "prior_transactions_bytes"} {
		d := authoredTimeline()[5]
		d.Functions = []string{"READ(start) = BYTE(start)"}
		d.Fields["value"] = expr
		if _, err := compileTimeline(d); err == nil {
			t.Fatal("non-replayable", expr)
		}
		if _, err := compileIndex(d); err != nil {
			t.Fatal("private copy lost access to wire", err)
		}
	}
}

// The same six assignments must support sparse historical ranges and a
// single continuing Live job. No recipe copies or installed definitions.
func runAssigned(t *testing.T, a *app, h http.Handler, from, to int64, live bool) string {
	t.Helper()
	req := fieldRunRequest{Action: "start", Previous: a.fieldRun.snapshot().ID}
	for _, id := range []string{locatorTransactions, locatorInputs, locatorOutputs, locatorSpenders, transactionsValue, transactionsScript} {
		req.Tracks = append(req.Tracks, fieldSelect(t, a, id, from, to, live))
	}
	fieldPost(t, h, req, 200)
	state := "complete"
	if live {
		state = "following"
	}
	return waitAssigned(t, a, state, to)
}

func waitAssigned(t *testing.T, a *app, state string, to int64) string {
	t.Helper()
	return fieldWait(t, a, func(v *fieldRunView) bool {
		if v.State != state || len(v.Tracks) != 6 {
			return false
		}
		for _, r := range v.Tracks {
			if r.Through != to {
				return false
			}
		}
		return true
	}).ID
}

func TestRC12AssignedLiveAndGap(t *testing.T) {
	a, _, blocks := readyFixture(t, 170)
	a.sourcesOnly = true
	h := fieldTest(t, a)
	headers, err := os.ReadFile(a.headersPath)
	if err != nil {
		t.Fatal(err)
	}
	fieldHeaders(t, a, headers, 169)
	stateFillSources(t, a, blocks, 170)
	for _, def := range authoredTimeline() {
		assignTimeline(t, h, def, 200)
	}
	runAssigned(t, a, h, 9, 9, false)
	row, err := a.savedOutput(t.Context(), 9, 0, 0)
	if err != nil || row.Through == nil || *row.Through != 9 || row.State != "unknown" || row.Value == nil || *row.Value != 5000000000 {
		t.Fatal("sparse output", row, err)
	}
	if c := currentReply(t, h, ""); c.Current || c.Rows != 0 {
		t.Fatal("advanced across a gap", c)
	}
	job := runAssigned(t, a, h, 0, 169, true)
	if c := currentReply(t, h, ""); !c.Current || c.Rows != 169 || c.Height != 169 {
		t.Fatal("backfill", c)
	}
	row, err = a.savedOutput(t.Context(), 9, 0, 0)
	if err != nil || row.State != "unspent" {
		t.Fatal("unexpected initial coin", row, err)
	}
	installTableBody(t, a, blocks[170])
	fieldHeaders(t, a, headers, 170)
	if waitAssigned(t, a, "following", 170) != job {
		t.Fatal("new job replaced Live")
	}
	row, err = a.savedOutput(t.Context(), 9, 0, 0)
	if err != nil || row.State != "spent" || row.Spend == nil || row.Spend.Height != 170 || row.Spend.Tx != 1 {
		t.Fatal("missing Live spend", row, err)
	}
	if c := currentReply(t, h, ""); !c.Current || c.Rows != 171 || c.Height != 170 || c.Total == nil || *c.Total != 850000000000 || c.Depth != 170 {
		t.Fatal("wrong Live state", c)
	}
}

// Exercise both historical duplicate transaction IDs and a witness block
// through user-assigned public roles with deliberate gaps between ranges.
func TestRC12AssignedArchive(t *testing.T) {
	root := os.Getenv("GATEWAY_RC9_SAMPLE_ROOT")
	if root == "" {
		t.Skip("requires a read-only Bitcoin sample")
	}
	a, _, _ := readyFixture(t, 1)
	a.sourcesOnly = true
	ctx := t.Context()
	headers, err := os.ReadFile(filepath.Join(root, "headers", "headers.bin"))
	const modern int64 = 908657
	if err != nil || len(headers) < int(modern+2)*80 {
		t.Fatal("missing sample headers", err)
	}
	fieldHeaders(t, a, headers, int(modern+1))
	a.primeHeaderStatus()
	h := fieldTest(t, a)
	for _, def := range authoredTimeline() {
		assignTimeline(t, h, def, 200)
	}
	var block blockView
	for _, height := range []int64{91880, 91842, 91812, 91722, modern} {
		block = rc9ArchiveSample(t, height)
		installTableBody(t, a, block.verifiedRaw)
		runAssigned(t, a, h, height, height, false)
	}
	a.closeFieldRun()
	if e := os.Rename(filepath.Join(a.dataDir, "indexes", "sources"), filepath.Join(a.dataDir, "offline")); e != nil {
		t.Fatal(e)
	}
	// Reopen with no block, page, lookup, state or programme cache.
	a = &app{dataDir: a.dataDir, headersPath: a.headersPath, sourcesOnly: true}
	a.settings.NetworkDisabled = true
	a.primeHeaderStatus()
	h = fieldTest(t, a)
	for _, at := range []int64{91722, 91812} {
		next, _ := bip30ReplacementHeight(at)
		original, e := a.savedOutput(ctx, at, 0, 0)
		if e != nil || original.State != "replaced" || original.TxID == "" {
			t.Fatal(at, original, e)
		}
		replacement, e := a.savedOutput(ctx, next, 0, 0)
		if e != nil || replacement.TxID != original.TxID || replacement.State != "unknown" {
			t.Fatal(next, replacement, e)
		}
		matches, _, e := a.locatorSearch(ctx, locatorTransactions, original.TxID, nil)
		if e != nil || len(matches) != 2 || matches[0].Height != at || matches[1].Height != next {
			t.Fatal("reused ID", at, matches, e)
		}
	}
	checked := 0
	for i, tx := range block.Transactions {
		if !tx.Segwit || tx.Coinbase || tx.TxID == tx.WTxID {
			continue
		}
		j := len(tx.Outputs) - 1
		output := tx.Outputs[j]
		r, e := a.savedOutput(ctx, modern, i, j)
		if e != nil || r.TxID != tx.TxID || r.Value == nil || *r.Value != output.ValueSats || r.Script == nil || *r.Script != output.ScriptPubKey {
			t.Fatal("witness output", i, r, e)
		}
		height := modern
		input := len(tx.Inputs) - 1
		in := tx.Inputs[input]
		hits, _, e := a.locatorSearch(ctx, locatorSpenders, in.PrevTxID, &in.PrevVout)
		if e != nil || len(hits) != 1 || hits[0].Height != modern || hits[0].Tx != i || hits[0].Input == nil || *hits[0].Input != input {
			t.Fatal("spending input", i, input, hits, e)
		}
		for _, test := range []struct {
			id    string
			child *int
			want  int
		}{
			{locatorTransactions, nil, tx.wireOffset}, {locatorInputs, &input, in.wireOffset}, {locatorOutputs, &j, output.wireOffset},
		} {
			found, e := a.readLocator(ctx, locatorQuery{ID: test.id, Height: &height, Tx: &i, Child: test.child})
			if e != nil || found.Verification != "location_only" || found.Offset != test.want {
				t.Fatal("witness position", test.id, test.want, found, e)
			}
		}
		checked++
		if checked == 12 {
			break
		}
	}
	if checked != 12 {
		t.Fatal("witness sample incomplete", checked)
	}
	if c := currentReply(t, h, ""); c.Current || c.Rows != 0 {
		t.Fatal("sparse history produced state", c)
	}
}
