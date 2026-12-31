package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func import079FixtureWriter(t *testing.T, r import079Request) *import079Job {
	t.Helper()
	j := &import079Job{ctx: context.Background(), root: r.Destination, dest: r.Destination, source: r.Source, writers: map[string]*import079Writer{}, checkedReplays: map[string]bool{}}
	import079TestMust(t, os.Mkdir(j.root, 0700))
	import079TestMust(t, j.readHeaders())
	import079TestMust(t, j.inventory())
	j.app = &app{dataDir: j.root, headersPath: filepath.Join(j.root, "headers", "headers.bin"), settings: appSettings{CoreDisabled: true, NetworkDisabled: true, CoreMountDisabled: true}}
	import079TestWrite(t, j.app.headersPath, j.head)
	return j
}
func import079FixtureFinish(t *testing.T, j *import079Job) import079Report {
	t.Helper()
	for _, w := range j.writers {
		import079TestMust(t, w.close())
	}
	return import079Report{Profile: j.root, Saved: &j.manifest}
}
func TestTableImportRecheckAfterCommit(t *testing.T) {
	j := import079FixtureWriter(t, import079TestRequest(t, 0, 9, 170))
	import079TestMust(t, j.convertRaw())
	s := newTableSegments(j.app)
	s.verifyBudget = 1
	import079TestMust(t, j.convertRange(s, 9, 9, []string{"header", "transactions"}))
	if len(j.manifest.Segments) != 1 || j.manifest.Segments[0].From != 9 || j.manifest.Segments[0].To != 9 {
		t.Fatal("small verification budget did not preserve exactly one confirmed projection")
	}
	old := j.manifest.Segments[0]
	j.compare = true
	cold := newTableSegments(j.app)
	cold.verifyBudget = 1
	import079TestMust(t, j.convertRange(cold, 9, 9, []string{"header", "transactions"}))
	if len(j.manifest.Segments) != 2 || j.manifest.Segments[1].Revision != old.Revision {
		t.Fatal("comparison changed the stored revision")
	}
}
func TestTableImportBeyondNativeRangeLimit(t *testing.T) {
	j := import079FixtureWriter(t, import079TestRequest(t, 0, 9, 170))
	import079TestMust(t, j.convertRaw())
	// Isolate the fallback at the native cap. It must not join disjoint
	// heights, infer a script from a value, or arm further field work.
	j.manifest.Segments = make([]import079Segment, tableSegmentMaxHeads)
	j.flags[9] |= import079TX | import079Value
	j.flags[170] |= import079TX | import079Script
	import079TestMust(t, j.convertFields())
	r := import079FixtureFinish(t, j)
	if len(r.Saved.Segments) != tableSegmentMaxHeads || len(r.Saved.Notes) == 0 {
		t.Fatal("excess selections not declared")
	}
	import079TestTable(t, r, "additional_fields", 2)
	import079TestTable(t, r, "additional_locations", 3)
	rows := import079TestRows(t, r, import079TestTable(t, r, "additional_outputs", 4))
	if rows[0]["coordinate"] != "0.0.9" || rows[0]["value_sats"] != "5000000000" || rows[0]["script_pubkey"] != nil || rows[3]["value_sats"] != nil || rows[3]["script_pubkey"] == nil {
		t.Fatal("mismatched disjoint selections")
	}
}
func TestTableImportNumberingSnapshot(t *testing.T) {
	// Unit-level storage round trip. IDs and positions are illustrative,
	// anchored to a local test chain. This test never evaluates a reveal.
	j := import079FixtureWriter(t, import079TestRequest(t))
	tip, _ := j.target(170)
	c := indexCheckpoint{Definition: "inscription-numbering", Height: 170, BlockHash: tip.HashDisplay}
	n := inscriptionNumberingSnapshot{State: "complete", Profile: "storage-test", Sequence: 2, Blessed: 1, Cursed: 1}
	pages := filepath.Join(j.source, "indexes", c.Definition, "ordinal-pages")
	records := newOrdinalTree(pages, "")
	state := newOrdinalTree(pages, "")
	a, b := strings.Repeat("a", 64)+"i0", strings.Repeat("b", 64)+"i2"
	sat := uint64(0)
	for _, record := range []numberedInscription{{ID: a, Number: -1, Sequence: 0, Height: 170, BlockHash: c.BlockHash, Unbound: true}, {ID: b, Number: 0, Sequence: 1, Height: 170, BlockHash: c.BlockHash, Sat: &sat}} {
		import079TestMust(t, records.put(ordinalInscriptionKey(record.ID), record))
	}
	key := ordinalOutpointKey(strings.Repeat("c", 64), 1)
	v := inscriptionNumberingOutput{Value: 25, Inscriptions: []inscriptionAtOffset{{ID: b, Sequence: 1, Offset: 6}}}
	import079TestMust(t, state.put(key, v))
	var err error
	n.RecordsRoot, err = records.flush()
	import079TestMust(t, err)
	n.StateRoot, err = state.flush()
	import079TestMust(t, err)
	import079TestMust(t, j.numbering(c, &n))
	r := import079FixtureFinish(t, j)
	rows := import079TestRows(t, r, import079TestTable(t, r, "inscription_numbers", 2))
	for _, row := range rows {
		switch row["inscription_id"] {
		case a:
			if row["number"] != "-1" || row["sat_number"] != nil || row["unbound"] != true {
				t.Fatal("missing sat position was inferred")
			}
		case b:
			if row["number"] != "0" || row["sat_number"] != "0" {
				t.Fatal("zero and missing conflated")
			}
		default:
			t.Fatal("unexpected inscription")
		}
	}
	at := import079TestRows(t, r, import079TestTable(t, r, "numbering_positions", 1))[0]
	if at["output_key"] != key || at["inscription_id"] != b || at["offset"] != "6" {
		t.Fatal("wrong output position")
	}
	j.writers = map[string]*import079Writer{}
	n.Blessed++
	if j.numberedState(c, &n) == nil {
		t.Fatal("bad numbering totals accepted")
	}
}
func TestTableImportPendingWithoutDistrict(t *testing.T) {
	r := import079LegacySample(t, "parcel", nil)
	j := import079FixtureWriter(t, r)
	import079TestMust(t, j.convertRaw())
	import079TestMust(t, j.detachedReplays())
	// The public proof by itself cannot stand in for the selected District.
	// Simulate a historical claim referencing it, without creating an
	// invented head or evaluating the intervening fifty thousand blocks.
	var id string
	for k := range j.checkedReplays {
		id = k
	}
	if id == "" {
		t.Fatal("public evidence missing")
	}
	var proof parcelReplayReceipt079
	import079TestMust(t, import079JSON(parcelReplayReceiptPath079(j.source, id), 1<<20, &proof))
	profile, ok := bitmapCanonicalInstance(bitmapReplayParcelLegacyID)
	if !ok {
		t.Fatal("0.7.9 replay identity unavailable")
	}
	hash, _ := j.hashAt(843701)
	zero := uint64(0)
	p := bitmapParentProof{Verified: true, ReplayVersion: 3, ParentID: proof.ParentID, ChildID: proof.ChildID, ChildBlocator: proof.ChildBlocator, ParentBlocator: proof.ParentBlocator, ChildBlockHash: hash, EvaluationKind: "selected-chain-satpoint-replay-v3", EvidenceHash: id, RelationState: "verified"}
	row := bitmapDevelopmentCandidate{Kind: "parcel", District: &zero, Transaction: &zero, Blocator: proof.ChildBlocator, RevealHeight: 843701, RevealHash: hash, TxIndex: 1362, Eligibility: "eligible", Selection: "selected", Provenance: &p, SelectedParentDeclared: true, ParentBlocators: []string{proof.ParentBlocator}}
	import079TestMust(t, j.bitmapRow(profile, row, false, ""))
	result := import079FixtureFinish(t, j)
	saved := import079TestRows(t, result, import079TestTable(t, result, "parcels", 1))[0]
	if saved["outcome"] != "pending" || saved["source_selection"] != "selected" || !strings.Contains(fmt.Sprint(saved["review_note"]), "District") || saved["inscription_id"] != proof.ChildID {
		t.Fatal("missing District did not stay pending")
	}
}
func TestTableImportMultipleSecondaryBatches(t *testing.T) {
	j := import079FixtureWriter(t, import079TestRequest(t))
	j.manifest = import079ManifestData{Format: import079Format, Height: 170, HeaderDigest: j.report.HeaderDigest, Identity: j.report.Identity, Tip: j.report.Tip}
	w := j.writer("tall", "Many pages", "Historical", "label height", "label")
	// Cross a full directory page and multiple 32-part secondary commits.
	for i := 0; i < tableSegmentPageSize+2; i++ {
		import079TestMust(t, w.row(fmt.Sprintf("value-%04d", i), i%171))
		import079TestMust(t, w.flush())
	}
	r := import079FixtureFinish(t, j)
	tab := import079TestTable(t, r, "tall", tableSegmentPageSize+2)
	doc, e := json.Marshal(j.manifest)
	import079TestMust(t, e)
	import079TestWrite(t, filepath.Join(import079Dir(j.root), import079Manifest), doc)
	import079TestWrite(t, filepath.Join(import079Dir(j.root), "receipt.sha256"), []byte(import079Sum(doc)))
	import079TestMust(t, j.indexImportedKeys())
	j.compare = true
	import079TestMust(t, j.indexImportedKeys())
	pin, e := j.app.pinTableStoreLocked()
	import079TestMust(t, e)
	for _, i := range []int{0, 31, 32, tableSegmentPageSize - 1, tableSegmentPageSize, tableSegmentPageSize + 1} {
		q := import079Query{ID: tab.ID, Revision: tab.Revision, Key: "label", Limit: 1, Match: &secondaryValue{Kind: "text", Value: fmt.Sprintf("value-%04d", i)}}
		got, e := tab.results(j.ctx, pin, q)
		import079TestMust(t, e)
		if got.Total != 1 || len(got.Positions) != 1 || got.Positions[0] != int64(i) || got.Mode != "index" {
			t.Fatalf("wrong lookup for page %d", i)
		}
	}
	// Verify through the same store as a real search. A good manifest
	// cannot vouch for a damaged page of the last lookup shard.
	book, err := pin.transactionBook()
	import079TestMust(t, err)
	checked := 0
	for _, r := range book.Results {
		if r.kind() == txKeyShard {
			checked++
			if checked == tableSegmentPageSize+2 {
				f := fixtureBlob(t, pin, r.Section)
				f.change(t, f.size-1)
				if err = j.indexImportedKeys(); err == nil {
					t.Fatal("accepted changed search bytes")
				}
			}
		}
	}
	if checked != tableSegmentPageSize+2 {
		t.Fatal("missing shared lookup pieces", checked)
	}
}
