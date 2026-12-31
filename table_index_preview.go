package main

// Preview runs the same compiled expressions on one checked, local row. It
// never creates an index, reads the coin database or authorizes a download.
import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
)

type indexExample struct {
	Height int64  `json:"height"`
	Tx     int    `json:"tx"`
	Rows   string `json:"rows"`
	Child  int    `json:"child"`
}

type indexPreview struct {
	Revision string      `json:"revision"`
	Hash     string      `json:"block_hash"`
	Fields   [][2]string `json:"fields"`
	Note     string      `json:"note,omitempty"`
}

func (a *app) previewIndex(ctx context.Context, plan *indexProgram, x *indexExample) (indexPreview, error) {
	var z indexPreview
	if x == nil || x.Height < 0 || x.Height > math.MaxInt32 || x.Tx < 0 || x.Child < 0 ||
		x.Rows != plan.definition.Table && !(plan.stateful() && (x.Rows == "outputs" || x.Rows == "inputs")) ||
		x.Rows == "transactions" && x.Child != 0 {
		return z, errors.New("select a valid row for this recipe")
	}
	target, e := a.blockHashTarget(x.Height)
	if e != nil || !target.LocalHeader {
		return z, errors.New("choose a height with a checked header")
	}
	body, e := a.tableOpenBlock(ctx, target, false)
	if errors.Is(e, errTableMissing) {
		body, e = a.openSavedBitcoinTableBlock(ctx, target, new(nativeTableHint))
	}
	if errors.Is(e, errTableMissing) {
		return z, errors.New("the example needs a local block. Choose an available height")
	}
	if e != nil {
		return z, e
	}
	b := &body.view
	if b.Hash != target.HashDisplay || b.verifiedRawProof == nil || !integrityVerified(*b) {
		return z, errors.New("the selected bytes could not be checked")
	}
	if x.Tx >= len(b.Transactions) {
		return z, fmt.Errorf("this block contains %d transactions. Count from zero", len(b.Transactions))
	}
	tx := &b.Transactions[x.Tx]
	r := beginIndex(b, plan)
	for i := 0; i < x.Tx; i++ {
		r.V[rvTxBefore] += uint64(b.Transactions[i].Size)
	}
	r.tx(tx)
	reference, size := tx.wireOffset, tx.Size
	switch x.Rows {
	case "inputs":
		if x.Child >= len(tx.Inputs) {
			return z, fmt.Errorf("this transaction has %d inputs. Count from zero", len(tx.Inputs))
		}
		in := &tx.Inputs[x.Child]
		for i := 0; i < x.Child; i++ {
			r.V[rvPriorInput] += uint64(tx.Inputs[i].wireBytes)
		}
		r.input(x.Child, in)
		reference, size = in.wireOffset, in.wireBytes
	case "outputs":
		if x.Child >= len(tx.Outputs) {
			return z, fmt.Errorf("this transaction has %d outputs. Count from zero", len(tx.Outputs))
		}
		out := &tx.Outputs[x.Child]
		for i := 0; i < x.Child; i++ {
			r.V[rvPriorOutput] += uint64(tx.Outputs[i].wireBytes)
		}
		r.output(x.Child, out)
		reference, size = out.wireOffset, out.wireBytes
	case "transactions":
	default:
		return z, errLocatorOrdinal
	}
	v := indexPreview{Revision: plan.hash, Hash: b.Hash}
	add := func(key string, value any) { v.Fields = append(v.Fields, [2]string{key, fmt.Sprint(value)}) }
	add("Row starts at", reference)
	switch plan.id {
	case timelineColumns:
		value, at, length, e := r.outputFields(x.Child, &tx.Outputs[x.Child], outputValue|outputScript)
		if e != nil || plan.childTx(&r.Row) != uint64(x.Tx) || r.Err != nil {
			return z, errTimelineResult
		}
		add("Key", fmt.Sprintf("%s:%d", tx.TxID, x.Child))
		add("Amount", fmt.Sprintf("%d sats", value))
		add("Script starts at", at)
		add("Script length", length)
	case locatorTransactions, locatorInputs, locatorOutputs:
		data, err := r.position(nil, reference, size, plan.timeline)
		if err != nil {
			return z, err
		}
		at := locator24(data)
		add("Formula byte", at)
		add("Within row", fmt.Sprintf("+%d", at-reference))
		add("Locator (hex)", hex.EncodeToString(data))
		add("Raw byte", fmt.Sprintf("0x%02x", r.Raw[at]))
		if plan.id == locatorTransactions {
			if plan.witnessID {
				add("Search ID", tx.WTxID)
			} else {
				add("Search ID", tx.TxID)
			}
		}
		if x.Rows == "outputs" {
			add("Amount", fmt.Sprintf("%d sats", r.V[rvAmount]))
			add("Script starts at", r.V[rvScriptAt])
			add("Script length", r.V[rvScriptLength])
		}
	case keyedTrack:
		if e := r.bindStateBlock(b); e != nil {
			return z, e
		}
		rule, id := plan.keyed.output, tx.TxID
		if x.Rows == "inputs" {
			rule, id = plan.keyed.input, tx.Inputs[x.Child].PrevTxID
		}
		key, e := plan.keyed.keyAt(r, rule, id)
		if e != nil {
			return z, e
		}
		add("Uses event", key != "")
		if len(key) == 36 {
			add("Key", fmt.Sprintf("%s:%d", id, binary.BigEndian.Uint32([]byte(key[32:]))))
		}
		if len(key) == 8 {
			add("Key", binary.BigEndian.Uint64([]byte(key)))
		}
		v.Note = "Preview checks the event and key only. Actions depend on the previous value at this point in the run."
	case coinTrack, locatorSpenders:
		if plan.id == coinTrack {
			v.Note = "One event only. Membership, maturity and totals require the ordered state run."
		}
		if x.Rows == "inputs" {
			include := plan.include
			if plan.id == coinTrack {
				include = plan.spend
			}
			keep := include(&r.Row) != 0
			add("Use input", keep)
			if keep {
				if tx.Coinbase {
					return z, errors.New("a coinbase input has no previous output")
				}
				prev, err := r.uint32(plan.previous)
				if err != nil {
					return z, err
				}
				add("Previous ID", tx.Inputs[x.Child].PrevTxID)
				add("Output", prev)
				if plan.id == locatorSpenders {
					ti, e := r.uint32(plan.childTx)
					if e != nil {
						return z, e
					}
					ci, e := r.uint32(plan.childInput)
					if e != nil || uint64(ti) >= uint64(len(b.Transactions)) || uint64(ci) >= uint64(len(b.Transactions[ti].Inputs)) {
						return z, errLocatorOrdinal
					}
					add("Spending tx", ti)
					add("Spending input", ci)
				}
			}
		} else {
			amount := plan.value(&r.Row)
			keep := plan.include(&r.Row) != 0
			add("Create row", keep)
			add("Value formula", fmt.Sprintf("%d sats", amount))
			if keep {
				n, e := r.uint32(plan.number)
				if e != nil {
					return z, e
				}
				add("Transaction ID", tx.TxID)
				add("Output", n)
				at, count := plan.scriptAt(&r.Row), plan.scriptLen(&r.Row)
				if at > uint64(len(r.Raw)) || count > uint64(len(r.Raw))-at {
					return z, errors.New("script selection exceeds the block")
				}
				add("Script starts at", at)
				add("Script length", count)
			}
		}
	}
	if r.Err != nil {
		return z, r.Err
	}
	return v, a.checkWorkbenchSelectedTarget(ctx, target)
}
