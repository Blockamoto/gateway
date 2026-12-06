"""Follow arbitrary tags at Bitcoin output offsets, in spend order.

The caller supplies events by transaction and input, a key prefix, and
callbacks. No script format, token identity or numbering rule is assumed.
The checkpoint holds only occupied offsets, with caller-defined status.
"""
from bisect import bisect_right
from collections import defaultdict

from alchemy_ledger import issuance


def _output_ends(outputs):
    ends, total = [], 0
    for output in outputs:
        total += output["value_sats"]
        ends.append(total)
    return ends, total


def follow(block, height, keyed, funding, events, prefix, *, active, create, merge, settle,
           inspect_inputs=None, merge_moving=None):
    """Follow sparse markers. Each event is (optional output-stream offset, data).

    create(data, tx, vin, ordinal, index, previous, value) returns a record,
    a list of fields for the position and whether it survives the spend.
    merge combines two statuses at one offset. settle(record, location,
    outpoint, offset) receives new records in stable settlement order.
    inspect_inputs sees all prior statuses before any event in its transaction.
    merge_moving can retain richer history than the occupancy-only merge.
    Fees settle last, after the subsidy and fees of preceding transactions.
    """
    txs = block.transactions
    if not txs or not txs[0]["coinbase"]:
        raise ValueError("Position tracking requires coinbase first")
    inputs, outputs = defaultdict(list), defaultdict(list)
    keys = defaultdict(list)
    for item in block.inputs:
        i, vin = item["tx_index"], item["input_index"]
        if i:
            prior = funding.get((i, vin))
            if prior is None or vin != len(inputs[i]):
                raise ValueError("Missing or out-of-order funding input")
            inputs[i].append(prior["value_sats"])
            keys[i].append(prefix+"out/" + item["prev_txid"] + ":" + str(item["prev_vout"]))
    for out in block.outputs:
        outputs[out["tx_index"]].append(out)
    start, end = issuance(height)
    reward = end-start
    fees = []
    fee_marks = {}
    lost = prefix+"lost"
    if active:
        keyed.load(key for group in keys.values() for key in group)

    def route(marks, tx, bounds):
        new = defaultdict(list)
        total = bounds[-1] if bounds else 0
        for pos, status in marks.items():
            vout = bisect_right(bounds, pos)
            if vout == len(bounds):
                if not tx["coinbase"]:
                    fee_marks[reward + pos - total] = status
                continue
            out = outputs[tx["tx_index"]][vout]
            if out["script_pubkey"].startswith("6a") or len(out["script_pubkey"]) > 20000:
                continue
            relative = pos - (bounds[vout-1] if vout else 0)
            new[out["output_index"]].append([relative, *status])
        for vout, data in new.items():
            keyed.put(prefix+"out/" + tx["txid"] + ":" + str(vout), sorted(data))

    def assign(events_here, tx, bounds):
        # Stable for multiple events at one position.
        for pos, row in sorted(events_here, key=lambda pair: pair[0]):
            output = bisect_right(bounds, pos)
            if output == len(bounds):
                offset = (keyed.values.get(lost) or 0) + pos - (bounds[-1] if bounds else 0)
                settle(row, "lost", None, offset)
            else:
                out = outputs[tx["tx_index"]][output]
                point = tx["txid"] + ":" + str(out["output_index"])
                location = "burned" if out["script_pubkey"].startswith("6a") else "coinbase" if tx["coinbase"] else "output"
                settle(row, location, point, pos - (bounds[output-1] if output else 0))

    def remember(positions, pos, status, combine=merge):
        positions[pos] = combine(positions[pos], status) if pos in positions else status

    for tx in txs[1:]:
        i = tx["tx_index"]
        ends, total_output = _output_ends(outputs[i])
        occupied, moving, floating = {}, {}, []
        total_input = index = 0
        if inspect_inputs and i in events:
            # Include later inputs and prior same-block spends, never marks
            # created by this transaction itself.
            inspect_inputs(mark[1:] for key in keys[i] for mark in (keyed.values.get(key) or ()))
        for vin, value in enumerate(inputs[i]):
            start = total_input
            total_input += value
            key = keys[i][vin]
            prior = keyed.values.get(key) if active else None
            if prior:
                for offset, *status in prior:
                    if not 0 <= offset < value:
                        raise ValueError("Tracked position exceeds funding output")
                    pos = start + offset
                    remember(occupied, pos, status)
                    remember(moving, pos, status, merge_moving or merge)
                keyed.put(key, None)
            for ordinal, (pointer, data) in enumerate(events.get(i, {}).get(vin, ())):
                pos = pointer if pointer is not None and 0 <= pointer < total_output else start
                row, status, retain = create(data, tx, vin, ordinal, index, occupied.get(pos), value)
                index += 1
                remember(occupied, pos, status)
                if retain:
                    remember(moving, pos, status, merge_moving or merge)
                if pos < total_output:
                    floating.append((pos, row))
                else:
                    fees.append((reward + pos - total_output, row))
        if total_output > total_input:
            raise ValueError("Transaction spends more than its funding")
        route(moving, tx, ends)
        assign(floating, tx, ends)
        reward += total_input - total_output

    ends, claimed = _output_ends(outputs[0])
    if claimed > reward:
        raise ValueError("Coinbase exceeds available funding")
    route(fee_marks, txs[0], ends)
    if fees or reward > claimed:
        keyed.load([lost])
    assign(fees, txs[0], ends)
    if reward > claimed:
        keyed.put(lost, (keyed.values.get(lost) or 0) + reward - claimed)
