package main

// Policy-level differentials use an explicit synthetic Bitcoin fact reader.
// Raw ownership, imported-fact persistence and public lookup transport have
// separate tests; no synthetic fact reader is installed in production.
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

type ordControllerTestBackend struct {
	*memorySatlineBackend
	spend        func(satlinePoint) (spenderLookupView, error)
	transactions []string
}

func (b *ordControllerTestBackend) Transaction(id string, height int64) (satlineTxEvidence, error) {
	b.transactions = append(b.transactions, id)
	return b.memorySatlineBackend.Transaction(id, height)
}
func (b *ordControllerTestBackend) SpenderPoint(p satlinePoint) (spenderLookupView, error) {
	if b.spend != nil {
		return b.spend(p)
	}
	return b.memorySatlineBackend.Spender(p.TxID, p.Vout)
}

type ordControllerTestState struct {
	backend *ordControllerTestBackend
	reader  *satlineResolver
	hashAt  func(int64) (string, error)
	reads   []string
	result  recipeOrderedValue
	aborted bool
}

func (s *ordControllerTestState) ReadOrdered(ctx context.Context, key recipeStateKey) (recipeOrderedValue, error) {
	if err := ctx.Err(); err != nil {
		return recipeOrderedValue{}, err
	}
	if key.Table != "chain_evidence" {
		return recipeOrderedValue{}, fmt.Errorf("unexpected test read %s", key.Table)
	}
	s.reads = append(s.reads, key.Key)
	k, err := recipeParseChainEvidenceKey(key.Key)
	if err != nil {
		return recipeOrderedValue{}, err
	}
	if k.Kind == "anchor" {
		if err := ordRequireSelected(s.hashAt, k.Height, k.Hash); err != nil {
			return recipeChainEvidenceUnavailable(err)
		}
		return recipeChainEvidenceObject(map[string]recipeOrderedValue{"height": rovUint(uint64(k.Height)), "block": rovText(k.Hash)}), nil
	}
	if block, present := s.backend.blocks[k.Height]; present {
		s.reader.cacheBlock(block)
	}
	if k.Kind == "value" {
		tx := s.backend.blocks[k.Height].Transactions[k.TxIndex]
		input := tx.Inputs[k.Input]
		value, err := s.reader.prevoutValue(input.PrevTxID, input.PrevVout, k.Height)
		if err != nil {
			return recipeChainEvidenceUnavailable(err)
		}
		return recipeChainEvidenceObject(map[string]recipeOrderedValue{"value": rovUint(value)}), nil
	}
	if k.Kind == "spend" {
		spend, err := s.backend.SpenderPoint(satlinePoint{Height: k.Height, BlockHash: k.Hash, TxIndex: k.TxIndex, TxID: k.TxID, Vout: k.Vout, Offset: k.Offset})
		if err != nil {
			return recipeChainEvidenceUnavailable(err)
		}
		f := map[string]recipeOrderedValue{"confirmed_state": rovText(spend.ConfirmedState), "note": rovText(spend.Note), "transaction_present": rovBool(spend.Transaction != nil), "transaction_txid": rovText(""), "height_present": rovBool(spend.Height >= 0), "height": rovUint(0), "block_hint": rovText(spend.BlockHash), "vin_present": rovBool(spend.SpendingVin >= 0), "vin": rovUint(0), "vin_display": rovText(strconv.Itoa(spend.SpendingVin)), "snapshot_present": rovBool(spend.Snapshot != nil), "snapshot_height": rovUint(0), "snapshot_hash": rovText(""), "provider": rovText(spend.Provider)}
		if spend.Transaction != nil {
			f["transaction_txid"] = rovText(spend.Transaction.TxID)
		}
		if spend.Height >= 0 {
			f["height"] = rovUint(uint64(spend.Height))
		}
		if spend.SpendingVin >= 0 {
			f["vin"] = rovUint(uint64(spend.SpendingVin))
		}
		if spend.Snapshot != nil {
			f["snapshot_height"], f["snapshot_hash"] = rovUint(uint64(spend.Snapshot.Height)), rovText(spend.Snapshot.Hash)
		}
		return recipeChainEvidenceObject(f), nil
	}
	value, err := recipeChainEvidenceRawValue(key.Key, s.backend.blocks)
	if err != nil {
		return recipeChainEvidenceUnavailable(err)
	}
	return value, nil
}
func (s *ordControllerTestState) PutOrdered(_ context.Context, key recipeStateKey, value recipeOrderedValue) error {
	if key.Table != "relationships" || s.result.Kind != "" {
		return fmt.Errorf("unexpected controller output")
	}
	s.result = value
	return nil
}
func (*ordControllerTestState) DeleteOrdered(context.Context, recipeStateKey) error {
	return fmt.Errorf("unexpected controller delete")
}
func (s *ordControllerTestState) AbortOrdered() { s.aborted = true }

func ordControllerTestDefinition(t *testing.T) recipeDefinition {
	t.Helper()
	raw, err := os.ReadFile("recipes/protocols/ord-parent-satpoint-replay-from-bitcoin.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) > 256<<10 {
		t.Fatal("public controller exceeds admitted document size")
	}
	d, err := parseRecipe(raw)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func ordControllerTestProgram(t *testing.T, point satlinePoint, childIndex int) recipeOrderedProgram {
	t.Helper()
	d := ordControllerTestDefinition(t)
	request := recipeOrderedValue{Kind: "object", Object: map[string]recipeOrderedValue{
		"enabled": rovBool(true), "child_tx_index": rovUint(uint64(childIndex)), "point_height": rovUint(uint64(point.Height)), "point_block": rovText(point.BlockHash), "point_txid": rovText(point.TxID), "point_tx_index": rovUint(uint64(point.TxIndex)), "point_vout": rovUint(uint64(point.Vout)), "point_offset": rovUint(point.Offset),
	}}
	count := 0
	for i := range d.Flow.Nodes {
		n := &d.Flow.Nodes[i]
		if n.Kind != "literal" {
			continue
		}
		var value recipeOrderedValue
		if json.Unmarshal(n.Literal, &value) == nil && value.Kind == "object" && value.Object["point_height"].Kind == "uint" {
			n.Literal, _ = json.Marshal(request)
			count++
		}
	}
	if count != 1 {
		t.Fatal("controller request literal count", count)
	}
	derived, err := recipeFlowProgramDerive(d.ID, d.Name, d.Origin, d.Flow)
	if err != nil {
		t.Fatal(err)
	}
	program, err := parseOrderedRecipeProgram(derived.Ordered, true, derived.ExecutionProfile)
	if err != nil {
		t.Fatal(err)
	}
	return program
}

func TestOrdParentControllerPublicAdmissionAndDisabledRequest(t *testing.T) {
	d := ordControllerTestDefinition(t)
	if _, err := compileRecipe(d); err != nil {
		t.Fatal(err)
	}
	p, err := parseOrderedRecipeProgram(d.Ordered, true, d.ExecutionProfile)
	if err != nil {
		t.Fatal(err)
	}
	state := &ordControllerTestState{}
	err = recipeOrderedExecuteStateStream(context.Background(), p, state, func(yield func(map[string]recipeOrderedValue) error) error {
		return yield(map[string]recipeOrderedValue{"kind": rovText("tx_end"), "tx_index": rovUint(0)})
	}, nil)
	if err != nil || len(state.reads) != 0 || state.result.Kind != "" {
		t.Fatal("disabled controller acquired evidence or emitted", err, state.reads, state.result)
	}
}

func TestOrdParentControllerFrozenPolicyDifferential(t *testing.T) {
	for _, name := range []string{"direct", "normal", "fee", "unclaimed", "burned", "burned_direct", "unknown", "disagreement", "empty_state", "unsupported", "nil_transaction", "unspent", "old_snapshot", "stale_snapshot", "stale_point", "stale_hop", "later_point", "same_transaction_point", "fee_late_spending_index", "missing_trailing_unused", "missing_trailing_fee", "missing_preceding_fee", "bad_vin_hint", "offset_outside"} {
		t.Run(name, func(t *testing.T) {
			origin, moved, extra, childID := testID(1300), testID(1301), testID(1302), testID(1303)
			before := testBlock(100, testCoinbase(origin, 100), testTx(extra, nil, 20))
			spending := testTx(moved, []inputView{{PrevTxID: extra, PrevVout: 0}, {PrevTxID: origin, PrevVout: 0}}, 50, 60)
			move := testBlock(101, testCoinbase(testID(1304), subsidyAtHeight(101)+10), spending)
			child := testTx(childID, []inputView{{PrevTxID: moved, PrevVout: 1}}, 60)
			end := testBlock(102, testCoinbase(testID(1305), subsidyAtHeight(102)), child)
			point := satlinePoint{TxID: origin, Vout: 0, Offset: 40, Height: 100, BlockHash: before.Hash, TxIndex: 0}
			var override func(satlinePoint) (spenderLookupView, error)
			switch name {
			case "direct", "burned_direct":
				end.Transactions[1].Inputs = []inputView{{PrevTxID: origin, PrevVout: 0}}
			case "fee", "unclaimed", "fee_late_spending_index":
				point.Offset = 95
				end.Transactions[1].Inputs = []inputView{{PrevTxID: move.Transactions[0].TxID, PrevVout: 0}}
				if name == "unclaimed" {
					move.Transactions[0].Outputs[0].ValueSats = subsidyAtHeight(101)
				}
				if name == "fee_late_spending_index" {
					end = testBlock(101, move.Transactions[0], end.Transactions[1], spending)
					move = end
				}
			case "missing_trailing_unused", "missing_trailing_fee":
				move.Transactions[1].Inputs = append(move.Transactions[1].Inputs, inputView{N: 2, PrevTxID: testID(1399)})
				if name == "missing_trailing_fee" {
					point.Offset = 95
				}
			case "missing_preceding_fee":
				point.Offset = 95
				move = testBlock(101, move.Transactions[0], testTx(testID(1398), []inputView{{PrevTxID: testID(1399)}}, 1), testTx(moved, []inputView{{PrevTxID: origin}}, 90))
			case "offset_outside":
				point.Offset = 100
			case "later_point":
				point.Height, point.BlockHash = end.Height+1, testID(1490)
			case "same_transaction_point":
				point.Height, point.BlockHash, point.TxIndex = end.Height, end.Hash, 1
			}
			if strings.HasPrefix(name, "burned") {
				before.Transactions[0].Outputs[0].ScriptPubKey = "6a"
			}
			memory := &memorySatlineBackend{blocks: map[int64]blockView{before.Height: before, move.Height: move, end.Height: end}, tip: end.Height}
			selected := selectedOrdTestChain(memory)
			if name == "later_point" {
				memory.blocks[point.Height] = testBlock(point.Height, testCoinbase(testID(1491), 1))
				point.BlockHash = memory.blocks[point.Height].Hash
			}
			switch name {
			case "unknown", "disagreement", "empty_state", "unsupported", "nil_transaction", "unspent", "old_snapshot", "stale_snapshot":
				state := map[string]string{"unknown": "unknown", "disagreement": "provider_disagreement", "empty_state": "", "unsupported": "future_knowledge", "nil_transaction": "confirmed_spent", "unspent": "unspent_at_snapshot", "old_snapshot": "unspent_at_snapshot", "stale_snapshot": "unspent_at_snapshot"}[name]
				override = func(satlinePoint) (spenderLookupView, error) {
					spend := spenderLookupView{ConfirmedState: state, Note: "bounded knowledge"}
					if strings.Contains(name, "snapshot") || name == "unspent" {
						spend.Snapshot = &chainSnapshot{Height: end.Height, Hash: end.Hash}
						if name == "old_snapshot" {
							spend.Snapshot.Height, spend.Snapshot.Hash = before.Height, before.Hash
						}
						if name == "stale_snapshot" {
							spend.Snapshot.Hash = testID(1492)
						}
					}
					return spend, nil
				}
			case "bad_vin_hint":
				override = func(p satlinePoint) (spenderLookupView, error) {
					s, e := memory.Spender(p.TxID, p.Vout)
					s.SpendingVin = 999
					return s, e
				}
			}
			if name == "stale_point" || name == "stale_hop" {
				base := selected
				selected = func(h int64) (string, error) {
					if name == "stale_point" && h == point.Height || name == "stale_hop" && h == move.Height {
						return testID(1493), nil
					}
					return base(h)
				}
			}
			oldBackend := &ordControllerTestBackend{memorySatlineBackend: memory, spend: override}
			old := newSatlineResolver(oldBackend)
			old.cacheBlock(before)
			wantState, wantReason, wantVin, wantPoint := ordParentAtReveal(old, point, end.Transactions[1], end.Height, 1, selected)
			newBackend := &ordControllerTestBackend{memorySatlineBackend: memory, spend: override}
			state := &ordControllerTestState{backend: newBackend, reader: newSatlineResolver(newBackend), hashAt: selected}
			state.reader.cacheBlock(before)
			p := ordControllerTestProgram(t, point, 1)
			err := recipeOrderedExecuteStateStream(context.Background(), p, state, func(yield func(map[string]recipeOrderedValue) error) error {
				return yield(map[string]recipeOrderedValue{"kind": rovText("tx_end"), "height": rovUint(uint64(end.Height)), "block": rovText(end.Hash), "tx_index": rovUint(1), "txid": rovText(end.Transactions[1].TxID)})
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			row := state.result.Object
			gotPoint := satlinePoint{Height: int64(row["point_height"].Uint), BlockHash: row["point_block"].Text, TxID: row["point_txid"].Text, TxIndex: int(row["point_tx_index"].Uint), Vout: uint32(row["point_vout"].Uint), Offset: row["point_offset"].Uint}
			gotVin := -1
			if row["vin_present"].Bool {
				gotVin = int(row["vin"].Uint)
			}
			if row["state"].Text != wantState || row["reason"].Text != wantReason || gotVin != wantVin || gotPoint != wantPoint || !reflect.DeepEqual(newBackend.transactions, oldBackend.transactions) {
				t.Fatalf("candidate %s %q vin%d point%+v amount reads%v; frozen %s %q vin%d point%+v amount reads%v", row["state"].Text, row["reason"].Text, gotVin, gotPoint, newBackend.transactions, wantState, wantReason, wantVin, wantPoint, oldBackend.transactions)
			}
		})
	}
}

func TestOrdParentControllerCanceled(t *testing.T) {
	p := ordControllerTestProgram(t, satlinePoint{Height: 100, BlockHash: testID(1), TxID: testID(2)}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	state := &ordControllerTestState{}
	err := recipeOrderedExecuteStateStream(ctx, p, state, func(yield func(map[string]recipeOrderedValue) error) error {
		t.Fatal("canceled source read")
		return nil
	}, nil)
	if !errors.Is(err, context.Canceled) || state.result.Kind != "" {
		t.Fatal("cancellation changed", err)
	}
}

func TestOrdParentControllerHopBoundBIP30AndPagedFacts(t *testing.T) {
	for _, name := range []string{"hop_128", "bip30_guard", "bip30_before_replacement", "paged_inputs_outputs"} {
		t.Run(name, func(t *testing.T) {
			origin := testID(1500)
			before := testBlock(100, testCoinbase(origin, 100))
			memory := &memorySatlineBackend{blocks: map[int64]blockView{before.Height: before}}
			point := satlinePoint{TxID: origin, Height: before.Height, BlockHash: before.Hash}
			var end blockView
			switch name {
			case "hop_128":
				previous := origin
				for h := int64(101); h <= 228; h++ {
					id := testID(uint64(2000 + h))
					memory.blocks[h] = testBlock(h, testCoinbase(testID(uint64(3000+h)), subsidyAtHeight(h)), testTx(id, []inputView{{PrevTxID: previous}}, 100))
					previous = id
				}
				end = testBlock(230, testCoinbase(testID(4000), subsidyAtHeight(230)), testTx(testID(4001), []inputView{{PrevTxID: testID(4999)}}, 1))
			case "bip30_guard", "bip30_before_replacement":
				before = testBlock(91722, testCoinbase(origin, 100))
				point.Height, point.BlockHash = before.Height, before.Hash
				memory.blocks = map[int64]blockView{before.Height: before}
				height := int64(91880)
				if name == "bip30_before_replacement" {
					height--
				}
				end = testBlock(height, testCoinbase(testID(4002), subsidyAtHeight(height)), testTx(testID(4003), []inputView{{PrevTxID: origin}}, 100))
			case "paged_inputs_outputs":
				values, inputs := make([]uint64, 300), make([]inputView, 300)
				for i := range values {
					values[i], inputs[i] = 1, inputView{PrevTxID: origin, PrevVout: uint32(i)}
				}
				before = testBlock(100, testCoinbase(origin, values...))
				memory.blocks[100] = before
				memory.blocks[101] = testBlock(101, testCoinbase(testID(4004), subsidyAtHeight(101)), testTx(testID(4005), inputs, values...))
				point.Vout = 299
				end = testBlock(102, testCoinbase(testID(4006), subsidyAtHeight(102)), testTx(testID(4007), []inputView{{PrevTxID: testID(4005), PrevVout: 299}}, 1))
			}
			memory.blocks[end.Height], memory.tip = end, end.Height
			selected := selectedOrdTestChain(memory)
			old := newSatlineResolver(memory)
			old.cacheBlock(before)
			wantState, wantReason, wantVin, wantPoint := ordParentAtReveal(old, point, end.Transactions[1], end.Height, 1, selected)
			backend := &ordControllerTestBackend{memorySatlineBackend: memory}
			state := &ordControllerTestState{backend: backend, reader: newSatlineResolver(backend), hashAt: selected}
			program := ordControllerTestProgram(t, point, 1)
			err := recipeOrderedExecuteStateStream(context.Background(), program, state, func(yield func(map[string]recipeOrderedValue) error) error {
				return yield(map[string]recipeOrderedValue{"kind": rovText("tx_end"), "height": rovUint(uint64(end.Height)), "block": rovText(end.Hash), "tx_index": rovUint(1), "txid": rovText(end.Transactions[1].TxID)})
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			row := state.result.Object
			gotPoint := satlinePoint{Height: int64(row["point_height"].Uint), BlockHash: row["point_block"].Text, TxID: row["point_txid"].Text, TxIndex: int(row["point_tx_index"].Uint), Vout: uint32(row["point_vout"].Uint), Offset: row["point_offset"].Uint}
			gotVin := -1
			if row["vin_present"].Bool {
				gotVin = int(row["vin"].Uint)
			}
			if row["state"].Text != wantState || row["reason"].Text != wantReason || gotVin != wantVin || gotPoint != wantPoint {
				t.Fatalf("candidate %s %q vin%d point%+v; frozen %s %q vin%d point%+v", row["state"].Text, row["reason"].Text, gotVin, gotPoint, wantState, wantReason, wantVin, wantPoint)
			}
		})
	}
}
