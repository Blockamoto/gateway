package main

// Bitcoin-only events with exact input scripts and witness stacks. The older
// ordered source remains byte-for-byte compatible with its existing consumers.
import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
)

const recipeBitcoinEventsSource = "bitcoin.events"
const recipeBitcoinEventsProfile = "gateway-bitcoin-input-witness-events-v1"

func recipeBitcoinEventSource(source string) bool {
	return source == "bitcoin.ordered" || source == recipeBitcoinEventsSource
}

func recipeBitcoinEventsFields() []recipeFieldCapability {
	fields := recipeTablesFields()
	for _, group := range []struct {
		names    []string
		kind     string
		optional bool
	}{
		{[]string{"wtxid"}, "text", false},
		{[]string{"input_count", "version_bits", "lock_time"}, "uint", false},
		{[]string{"segwit"}, "bool", false},
		{[]string{"sequence"}, "uint", true},
		{[]string{"script_sig"}, "bytes", true},
		{[]string{"witness"}, "list", true},
	} {
		for _, name := range group.names {
			fields = append(fields, recipeFieldCapability{Path: []string{name}, Type: recipeTypeSpec{Types: []string{group.kind}, Optional: group.optional}})
		}
	}
	return fields
}

// Caller must supply its privately reparsed raw block. No protocol envelopes,
// script execution or inscription interpretation happens in this source.
func recipeBitcoinEventsWalk(ctx context.Context, block blockView, sink func(map[string]recipeOrderedValue) error) error {
	return recipeBitcoinEventsWalkProjected(ctx, block, nil, sink)
}

func recipeBitcoinEventsWalkProjected(ctx context.Context, block blockView, projection recipeEventProjection, sink func(map[string]recipeOrderedValue) error) error {
	if sink == nil {
		return fmt.Errorf("Bitcoin event sink required")
	}
	// The adapter needs these routing fields privately even when the program
	// does not read them. Remove only those additions before exposing an event.
	fields := projection
	if projection != nil {
		fields = make(recipeEventProjection, len(projection)+2)
		for name, needed := range projection {
			fields[name] = needed
		}
		fields["kind"], fields["tx_index"] = true, true
	}
	emit := func(event map[string]recipeOrderedValue) error {
		if !projection.has("kind") {
			delete(event, "kind")
		}
		if !projection.has("tx_index") {
			delete(event, "tx_index")
		}
		return sink(event)
	}
	commonFields := []string{"kind", "height", "block", "txid", "tx_index", "coinbase", "output_count", "wtxid", "input_count", "version_bits", "lock_time", "segwit"}
	commonCapacity := fields.count(commonFields...)
	capacity := recipeVerifiedEventCapacity{Common: commonCapacity,
		Input:  commonCapacity + fields.count("prev_txid", "prev_vout", "input_index", "input_ref", "sequence", "script_sig", "witness"),
		Output: commonCapacity + fields.count("vout", "value", "script"), fields: fields}
	var inputIndex int
	input := func(event map[string]recipeOrderedValue, tx transactionView, i int) error {
		if i < 0 || i >= len(tx.Inputs) || tx.Inputs[i].N != i {
			return fmt.Errorf("invalid Bitcoin input ordinal")
		}
		in := tx.Inputs[i]
		script, err := hex.DecodeString(in.ScriptSig)
		if err != nil {
			return err
		}
		var witness []recipeOrderedValue
		if fields.has("witness") {
			witness = make([]recipeOrderedValue, 0, len(in.Witness))
		}
		for _, item := range in.Witness {
			if err = ctx.Err(); err != nil {
				return err
			}
			data, e := hex.DecodeString(item)
			if e != nil {
				return e
			}
			if fields.has("witness") {
				witness = append(witness, rovBytes(data))
			}
		}
		fields.put(event, "kind", rovText("input"))
		fields.put(event, "input_index", rovUint(uint64(i)))
		if fields.has("input_ref") {
			event["input_ref"] = rovText(inputCoordinate(i, tx.Index, block.Height))
		}
		if fields.has("prev_txid") {
			event["prev_txid"] = rovText(in.PrevTxID)
			if in.Coinbase {
				event["prev_txid"] = rovText(strings.Repeat("0", 64))
			}
		}
		fields.put(event, "prev_vout", rovUint(uint64(in.PrevVout)))
		fields.put(event, "sequence", rovUint(uint64(in.Sequence)))
		if fields.has("script_sig") {
			event["script_sig"] = rovBytes(script)
		}
		if fields.has("witness") {
			event["witness"] = recipeOrderedValue{Kind: "list", List: witness}
		}
		return emit(event)
	}
	return recipeVerifiedWalkWithCapacity(ctx, block, capacity, func(event map[string]recipeOrderedValue) error {
		tx := block.Transactions[int(event["tx_index"].Uint)]
		fields.put(event, "wtxid", rovText(tx.WTxID))
		fields.put(event, "input_count", rovUint(uint64(len(tx.Inputs))))
		fields.put(event, "version_bits", rovUint(uint64(uint32(tx.Version))))
		fields.put(event, "lock_time", rovUint(uint64(tx.LockTime)))
		fields.put(event, "segwit", rovBool(tx.Segwit))
		switch event["kind"].Text {
		case "tx_begin":
			inputIndex = 0
			if err := emit(event); err != nil {
				return err
			}
			if tx.Coinbase {
				coinbase := make(map[string]recipeOrderedValue, capacity.Input)
				for k, v := range event {
					coinbase[k] = v
				}
				return input(coinbase, tx, 0)
			}
			return nil
		case "input":
			i := inputIndex
			inputIndex++
			return input(event, tx, i)
		default:
			return emit(event)
		}
	})
}

func recipeBitcoinEventsFromBlock(ctx context.Context, block blockView, sink func(map[string]recipeOrderedValue) error) error {
	if ctx == nil {
		return fmt.Errorf("Bitcoin event context required")
	}
	var source *recipeOrderedOwnedSource
	if prepared := runPrepared(ctx); prepared != nil && prepared.block.Height == block.Height && prepared.block.Hash == block.Hash {
		if prepared.orderedErr != nil {
			return prepared.orderedErr
		}
		source = prepared.orderedSource
	}
	if source == nil {
		var err error
		source, err = recipeOrderedSourceFromBlock(ctx, block)
		if err != nil {
			return err
		}
	}
	return recipeBitcoinEventsWalk(ctx, source.block, sink)
}
