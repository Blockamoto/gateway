package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

// Exercise the real saved sparse producer, not the native collector which has
// a separate physical output contract. The local header slot authenticates this
// bounded raw fixture; it does not claim an imported full mainnet header chain.
func TestRecipeInventorySparsePublicMainnetPersistence(t *testing.T) {
	ctx := context.Background()
	a := runTestApp(t)
	block, _ := recipeDependencyReferenceBlock(t)
	raw, _, err := exactVerifiedBlockPayload(block)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(a.headersPath, os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.WriteAt(raw[:80], block.Height*80)
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	a.setStatus(func(s *appStatus) {
		s.HeaderCount, s.HeaderHeight, s.TipHash = block.Height+1, block.Height, block.Hash
	})
	block.Verification.HeaderChainMatch = true
	block.inscriptionExtraction = nil
	want, err := extractInscriptionOccurrences(block) // frozen, explicit oracle
	if err != nil || len(want.Occurrences) != 877 || len(want.Diagnostics) == 0 {
		t.Fatalf("real fixture oracle: occurrences=%d diagnostics=%d err=%v", len(want.Occurrences), len(want.Diagnostics), err)
	}
	calls := 0
	a.indexRunSourceBlock = func(_ context.Context, target blockTarget, _ string) (blockView, error) {
		if target.Height != block.Height || target.HashDisplay != block.Hash {
			return blockView{}, fmt.Errorf("unexpected inventory source %v", target)
		}
		calls++
		return block, nil
	}
	d := nativeInventoryBitcoinTestProgram(t).definition
	d.ID, d.Name, d.Origin = "saved-inventory-mainnet", "Saved complete inventory", block.Height
	document, err := recipeMarshalDocument(d)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{"recipe": json.RawMessage(document)})
	if err != nil {
		t.Fatal(err)
	}
	view := registryView(t, indexInterfaceCall(indexInterfaceHandler(a), "POST", "/api/v1/index/recipes", string(payload)))
	height := block.Height
	request := indexRunRequest{In: &height, Out: &height, Consumers: []indexRunSelection{{Index: d.ID, Armed: true}}}
	for _, reuse := range []bool{false, true} {
		plan, err := a.planIndexRun(ctx, request)
		if err != nil || !plan.Ready || plan.RequiresGenesis {
			t.Fatal(plan, err)
		}
		if _, err = a.startIndexRun(ctx, request, plan.PlanID); err != nil {
			t.Fatal(err)
		}
		done := waitRecipeSparseLargeRun(t, a)
		reads := int64(1)
		if reuse {
			reads = 0
		}
		if done.Run.State != "complete" || done.Run.Counts.SourceReads != reads || done.Run.Counts.OrderedSourceVerifications != reads || done.Run.Counts.InscriptionExtractions != 0 || calls != 1 {
			t.Fatalf("public saved inventory reuse=%v calls=%d: %+v", reuse, calls, done.Run)
		}
	}

	// Reopen via a fresh app with no source callback. All returned rows must come
	// from the exact persisted sparse unit, with selected-header read fencing.
	reopened := &app{dataDir: a.dataDir, headersPath: a.headersPath, settings: a.settings, status: a.getStatus()}
	seen := map[string]bool{}
	reveals, diagnostics, offset, unit := 0, 0, 0, ""
	wantReveals := map[string]inscriptionOccurrence{}
	for _, occurrence := range want.Occurrences {
		wantReveals[inscriptionCoordinate(uint32(occurrence.TxIndex), occurrence.Index, occurrence.BlockHeight)] = occurrence
	}
	for {
		page, _, err := reopened.readRecipeOutput(ctx, d.ID, view.Revision, view.SemanticHash, height, offset, 1000, unit)
		if err != nil || page["state"] != "covered" || page["row_count"] != len(want.Occurrences)+len(want.Diagnostics) {
			t.Fatal("reopened inventory output", page, err)
		}
		unit = page["unit"].(string)
		rows := page["rows"].([]recipeStoreRow)
		if len(rows) == 0 {
			t.Fatal("inventory output pagination made no progress", page)
		}
		for _, row := range rows {
			var key []string
			var value struct {
				Ordinal, Ref, ID, Code string
				ContentHash            string `json:"content_hash"`
				TxIndex                int    `json:"tx_index"`
				InputIndex             int    `json:"input_index"`
				HasOffset              bool   `json:"has_offset"`
				Offset                 int
			}
			if json.Unmarshal([]byte(row.Key), &key) != nil || len(key) != 2 || seen[row.Key] || json.Unmarshal(row.Value, &value) != nil {
				t.Fatal("invalid or duplicate stored inventory row", row.Key)
			}
			seen[row.Key] = true
			switch key[0] {
			case "reveals":
				occurrence, exists := wantReveals[key[1]]
				if !exists || value.Ref != key[1] || value.ID != occurrence.ID || value.ContentHash != occurrence.ContentSHA256 {
					t.Fatal("persisted reveal differs from frozen inventory", row.Key)
				}
				reveals++
			case "diagnostics":
				ordinal, err := strconv.Atoi(key[1])
				if err != nil || ordinal < 0 || ordinal >= len(want.Diagnostics) || value.Ordinal != key[1] {
					t.Fatal("persisted diagnostic key differs", row.Key)
				}
				w := want.Diagnostics[ordinal]
				offset := value.Offset
				if !value.HasOffset {
					if offset != 0 {
						t.Fatal("absent diagnostic offset is not canonical")
					}
					offset = -1
				}
				if value.Code != w.Code || value.TxIndex != w.TxIndex || value.InputIndex != w.InputIndex || offset != w.ScriptOffset {
					t.Fatalf("persisted diagnostic differs: %+v want %+v", value, w)
				}
				diagnostics++
			default:
				t.Fatal("unexpected inventory table", key[0])
			}
		}
		next, more := page["next_offset"]
		if !more {
			break
		}
		offset = int(next.(uint64))
	}
	if reveals != len(want.Occurrences) || diagnostics != len(want.Diagnostics) {
		t.Fatalf("stored inventory counts: %d/%d want %d/%d", reveals, diagnostics, len(want.Occurrences), len(want.Diagnostics))
	}
	t.Logf("owned mainnet %d persisted and reopened: reveals=%d diagnostics=%d unit=%s", height, reveals, diagnostics, unit)
}

func TestRecipeInventorySparseDiagnosticKeysAndValues(t *testing.T) {
	ctx := context.Background()
	p := nativeInventoryBitcoinTestProgram(t)
	valid := inscriptionTestScript(nil, []byte("body"))
	block := inscriptionTestBlock(inscriptionTestTx([]byte{0x4c}, valid[:len(valid)-1], []byte{0, 99, 3, 'o', 'r', 'd', 0xac, 104}))
	want, err := extractInscriptionOccurrences(block) // controlled diagnostic oracle
	if err != nil || len(want.Diagnostics) != 3 {
		t.Fatal(want.Diagnostics, err)
	}
	spool, err := newRecipeSparseSpool(ctx, t.TempDir(), p)
	if err != nil {
		t.Fatal(err)
	}
	defer spool.Close()
	rows := []recipeRowProposal{}
	err = p.evaluateOrderedSparseEventsInto(ctx, func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeFlowControlledEvents(block, sink)
	}, func(row recipeRowProposal) error {
		rows = append(rows, row)
		return spool.Add(row)
	})
	if err != nil || len(rows) != len(want.Diagnostics) {
		t.Fatal("complete diagnostic sparse proposals", rows, err)
	}
	seen := map[string]bool{}
	for i, row := range rows {
		w := want.Diagnostics[i]
		ordinal := strconv.Itoa(i)
		offset := w.ScriptOffset
		if offset < 0 {
			offset = 0
		}
		expected := map[string]any{"ordinal": ordinal, "tx_index": json.Number(strconv.Itoa(w.TxIndex)), "input_index": json.Number(strconv.Itoa(w.InputIndex)), "has_offset": w.ScriptOffset >= 0, "offset": json.Number(strconv.Itoa(offset)), "code": w.Code}
		if row.Table != "diagnostics" || row.Key != ordinal || indexDigest(row.Value) != indexDigest(expected) {
			t.Fatalf("diagnostic row %d: %+v want %+v", i, row, expected)
		}
		seen[w.Code] = true
	}
	for _, kind := range []string{"malformed_script", "unterminated_envelope", "non_push_envelope_opcode"} {
		if !seen[kind] {
			t.Fatal("missing diagnostic kind", kind)
		}
	}
	for _, mutation := range []string{"missing", "different", "nontext"} {
		t.Run(mutation, func(t *testing.T) {
			row := rows[0]
			row.Value = map[string]any{}
			for key, value := range rows[0].Value {
				row.Value[key] = value
			}
			switch mutation {
			case "missing":
				delete(row.Value, "ordinal")
			case "different":
				row.Value["ordinal"] = "1"
			case "nontext":
				row.Value["ordinal"] = json.Number("0")
			}
			s, err := newRecipeSparseSpool(ctx, t.TempDir(), p)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if err = s.Add(row); err == nil || !strings.Contains(err.Error(), "key differs") {
				t.Fatal("sparse storage admitted a diagnostic key mismatch", err)
			}
		})
	}
	got, err := nativeInventoryBitcoinCollect(ctx, block, func(sink func(map[string]recipeOrderedValue) error) error {
		return recipeFlowControlledEvents(block, sink)
	})
	if err != nil {
		t.Fatal(err)
	}
	compareNativeInventoryCandidate(t, block, got)
	policy, err := nativeOrdParentPipelinePolicyFingerprint080()
	if err != nil {
		t.Fatal(err)
	}
	profile, err := bitmapReplayParcelV4Profile()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("inventory diagnostic correction: bundle=%s JSON=%s policy=%s parcel_profile=%s", nativeInventoryBitcoinCandidateSemantic, recipeStoreHash(nativeInventoryBitcoinJSON), policy, bitmapProfileHash(profile))
}
