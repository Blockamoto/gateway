"""Mark a subrange of one Bitcoin output, then follow its fragments through ordered allocation.

All ranges are zero-based and half-open. The origin offset is absolute within the
seed output, not relative to the beginning of the selected slice. No absolute
sat numbers are needed. A checkpoint holds only a seed receipt and marked UTXOs.
The surrounding recipe worker supplies funding values and a verified block.
"""
from collections import defaultdict
import re

import alchemy_allocation as allocation
from alchemy_allocation import DEFAULT
from alchemy_ledger import issuance

KINDS = dict(tx_index="uint", txid="hash256", event="text", outpoint="text",
             offset="uint", length="uint", source_outpoint="text", source_offset="uint",
             origin_outpoint="text", origin_offset="uint", label="text", location="text")
ORDERED_KINDS = dict(KINDS, source_step="int", origin_step="int")
MAX_MONEY = 2_100_000_000_000_000
MAX_MOVES = 50_000
MAX_PER_OUTPUT = 4096
MAX_LIVE = 100_000
_NULL = "0"*64 + ":4294967295"


def validate(config):
    """Accept a single explicit output. An omitted length means the remainder."""
    if not isinstance(config, dict) or set(config) - {"txid", "vout", "start", "length", "label"}:
        raise ValueError("Choose one output and a labelled range")
    txid, label = config.get("txid"), config.get("label")
    if not isinstance(txid, str) or not re.fullmatch("[0-9a-f]{64}", txid):
        raise ValueError("Enter a lowercase transaction ID of 64 hex digits")
    if not isinstance(label, str) or not re.fullmatch("[a-z][a-z0-9_]{0,47}", label):
        raise ValueError("Choose a lowercase range label of up to 48 characters")
    vout, start, length = config.get("vout"), config.get("start", 0), config.get("length")
    if type(vout) is not int or not 0 <= vout < 2**32:
        raise ValueError("Enter a non-negative output index")
    if type(start) is not int or not 0 <= start < MAX_MONEY:
        raise ValueError("Invalid starting offset in satoshis")
    if length is not None and (type(length) is not int or length <= 0 or length > MAX_MONEY-start):
        raise ValueError("Choose a positive length inside the Bitcoin supply")
    return dict(txid=txid, vout=vout, start=start, length=length, label=label)


def mark(output, config):
    """Return the checkpoint fragment [offset, length, origin offset], or None."""
    config = validate(config)
    if (output["txid"], output["output_index"]) != (config["txid"], config["vout"]):
        return None
    start, length = config["start"], config["length"]
    remaining = output["value_sats"] - start
    if remaining <= 0 or (length is not None and length > remaining):
        raise ValueError("The selected range is outside the seed output")
    return [start, remaining if length is None else length, start]


def _location(output, coinbase):
    script = output["script_pubkey"]
    if script.startswith("6a") or len(script) > 20000:
        return "burned"
    return "coinbase" if coinbase else "output"


def seeds(block, height, config, policy=DEFAULT):
    """Inspect a block independently of the tracking checkpoint."""
    config = validate(config)
    policy = allocation.validate(policy)
    tx = next((tx for tx in block.transactions if tx["txid"] == config["txid"]), None)
    if tx is None:
        return []
    out = next((o for o in block.outputs if o["tx_index"] == tx["tx_index"]
                and o["output_index"] == config["vout"]), None)
    if out is None:
        raise ValueError("The selected transaction has no such output index")
    if height == 0:
        return []  # Genesis coinbase cannot enter the spendable ledger.
    start, length, origin = mark(out, config)
    point = tx["txid"] + ":" + str(config["vout"])
    row = dict(tx_index=tx["tx_index"], txid=tx["txid"], event="seed", outpoint=point,
               offset=start, length=length, source_outpoint=point, source_offset=start,
               origin_outpoint=point, origin_offset=origin, label=config["label"],
               location=_location(out, tx["coinbase"]))
    if policy != DEFAULT:
        row.update(source_step=1, origin_step=1)
    return [row]


def propagate(fragments, outputs):
    """Compatibility view of a FIFO split with an implicit stream length."""
    fragments = list(fragments)
    outputs = list(outputs)
    total = max(sum(out["value_sats"] for out in outputs),
                fragments[-1][0]+fragments[-1][1] if fragments else 0)
    for output, piece in _moves([(*f, 1) for f in fragments], outputs, total, DEFAULT):
        yield output, piece[:5]


def _moves(fragments, outputs, total, policy):
    """Compose source and seed strides, even across multiple reversals."""
    if not fragments:
        return
    lengths = (out["value_sats"] for out in outputs)
    spans = ((frag[0],frag[1]) for frag in fragments)
    for index, delta, dest, offset, size, step in allocation.allocate(total, lengths, spans, policy):
        _, _, point, source, origin, prior_step = fragments[index]
        output = None if dest is None else outputs[dest]
        yield output, (offset, size, point, source+delta, origin+delta*prior_step, step, prior_step*step)


def _append(target, offset, length, origin, origin_step=1):
    # Coalesce only if both the new and original positions are contiguous.
    # Rows still show the source output of every incoming fragment.
    if target:
        prev, size, first = target[-1][:3]
        stride = target[-1][3] if len(target[-1]) > 3 else 1
        if prev + size > offset:
            raise ValueError("Overlapping coloured ranges in an output")
        if prev + size == offset and stride == origin_step and first + size*stride == origin:
            target[-1][1] += length
            return
    if len(target) >= MAX_PER_OUTPUT:
        raise ValueError("Too many coloured fragments in a single output")
    # Keep the historical triple for forward runs and old FIFO checkpoints.
    target.append([offset, length, origin] if origin_step == 1 else [offset, length, origin, -1])


def transition(block, height, keyed, config, funding, policy=DEFAULT):
    """Process marked spends once, then settle their fees through coinbase."""
    config = validate(config)
    policy = allocation.validate(policy)
    label = config["label"]
    namespace = "colour/" + label + "/"
    receipt = namespace + "seed"
    keyed.load([receipt])
    saved = keyed.values.get(receipt)
    seed = seeds(block, height, config, policy)
    if saved and allocation.validate(saved.get("policy", DEFAULT)) != policy:
        raise ValueError("The range label already uses a different allocation policy")
    if not saved and not seed:
        return []
    if saved and saved["config"] != config:
        raise ValueError("The range label already belongs to a different seed")
    if saved and seed:
        # An outpoint alone cannot disambiguate the historical BIP30
        # duplicate coinbases. Do not silently reissue the same colour.
        raise ValueError("Duplicate seed outpoint in the selected history")
    if saved and not saved["live"]:
        return []
    txs = block.transactions
    if not txs or not txs[0]["coinbase"]:
        raise ValueError("Range tracking requires a block beginning with coinbase")
    if funding is None:
        raise ValueError("Range tracking requires previous output values")
    inputs, outputs = defaultdict(list), defaultdict(list)
    for row in block.inputs:
        i, vin = row["tx_index"], row["input_index"]
        if not i:
            continue
        point = row["prev_txid"] + ":" + str(row["prev_vout"])
        coin = funding.get((i, vin))
        if coin is None or coin.get("outpoint") != point or vin != len(inputs[i]):
            raise ValueError("Missing or inconsistent range funding input")
        inputs[i].append((point, coin["value_sats"]))
    for out in block.outputs:
        outputs[out["tx_index"]].append(out)
    if saved:
        keyed.load(namespace + p for group in inputs.values() for p, _ in group)
    start, end = issuance(height)
    reward = end-start
    origin_point = config["txid"] + ":" + str(config["vout"])
    bound = saved["end"] if saved else seed[0]["offset"] + seed[0]["length"]
    live = saved["live"] if saved else 0
    changes, fees, rows = {}, [], []
    moved = 0

    def deposit(point, loc, offset, size, origin, origin_step=1):
        nonlocal live
        if loc in ("lost", "burned"):
            return
        fragments = changes.setdefault(namespace + point, [])
        count = len(fragments)
        _append(fragments, offset, size, origin, origin_step)
        live += len(fragments) - count
        if live > MAX_LIVE:
            raise ValueError("Colour checkpoint exceeds the live fragment limit")

    for tx in [*txs[1:], txs[0]]:
        cb, i = tx["coinbase"], tx["tx_index"]
        fragments = fees if cb else []
        total = reward if cb else 0
        for point, amount in inputs[i]:
            key = namespace + point
            prior = changes.get(key, keyed.values.get(key))
            if prior:
                previous = 0
                for part in prior:
                    if len(part) not in (3, 4) or any(type(v) is not int for v in part):
                        raise ValueError("Malformed coloured fragment")
                    offset, size, origin = part[:3]
                    stride = part[3] if len(part) == 4 else 1
                    last = origin + stride*(size-1)
                    if (stride not in (-1,1) or (policy == DEFAULT and stride != 1)
                            or offset < previous or size <= 0 or offset+size > amount
                            or min(origin,last) < config["start"] or max(origin,last) >= bound):
                        raise ValueError("Invalid coloured fragment in funding checkpoint")
                    previous = offset + size
                    moved += 1
                    if moved > MAX_MOVES:
                        raise ValueError("Too many coloured fragments in this block")
                    fragments.append((total+offset, size, point, offset, origin, stride))
                changes[key] = None
                live -= len(prior)
            total += amount
        paid = sum(out["value_sats"] for out in outputs[i])
        if paid > total:
            raise ValueError("Outputs exceed funding available to the range tracker")
        remaining = sum(part[1] for part in fragments)
        # All transaction fees retain their original order. The miner takes
        # subsidy followed by fees, independently of the recipe policy.
        for output, piece in _moves(fragments, outputs[i], total, DEFAULT if cb else policy):
            offset, size, source, source_pos, origin, source_step, origin_step = piece
            remaining -= size
            if output is None and not cb:
                fees.append((reward+offset, size, source, source_pos, origin, origin_step))
                continue
            if output is None:
                point, loc, event = _NULL, "lost", "lost"
            else:
                point = tx["txid"] + ":" + str(output["output_index"])
                loc = _location(output, cb)
                event = "fee_to_coinbase" if cb else "move"
            rows.append(dict(tx_index=i, txid=tx["txid"], event=event, outpoint=point,
                             offset=offset, length=size, source_outpoint=source, source_offset=source_pos,
                             origin_outpoint=origin_point, origin_offset=origin, label=label, location=loc))
            if policy != DEFAULT:
                rows[-1].update(source_step=source_step, origin_step=origin_step)
            if len(rows) > MAX_MOVES:
                raise ValueError("Too many coloured movements in this block")
            deposit(point, loc, offset, size, origin, origin_step)
        if remaining:
            raise ValueError("Coloured value was not conserved")
        if seed and i == seed[0]["tx_index"]:
            row = seed[0]
            rows.append(row)
            deposit(row["outpoint"], row["location"], row["offset"], row["length"], row["origin_offset"])
        if not cb:
            reward += total-paid
    if live < 0:
        raise ValueError("Inconsistent coloured output checkpoint")
    for key, value in changes.items():
        # Avoid recording tombstones for marks created and spent in one block.
        if value is not None or keyed.values.get(key) is not None:
            keyed.put(key, value)
    if not saved or live != saved["live"]:
        state = dict(config=config, end=bound, live=live)
        if policy != DEFAULT:
            state["policy"] = list(policy)
        keyed.put(receipt, state)
    return rows
