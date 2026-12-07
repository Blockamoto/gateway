"""Offline reference only. Excluded from the Gateway runtime.

Ordered projections over a checkpointed map. Preview keeps only the test's keys.
In a timeline run, Go supplies touched keys from an immutable predecessor tree.
"""
from collections import defaultdict
from typing import NamedTuple
from alchemy_state import KeyedState, compact

from alchemy_address import destination
from alchemy_allocation import DEFAULT, allocate, validate

class OutputPlan(NamedTuple):
    """One subscriber to the shared outpoint map and optional interval allocator."""
    inputs: bool = False
    addressed: bool = False
    ranges: bool = False
    unspent: bool = False
    movements: bool = False

    def extend(self, op):
        if self.inputs or self.unspent or self.movements:
            raise ValueError("Choose complete outputs before refining a tracking stream")
        if op == "remove_spent":
            return self._replace(unspent=True)
        if op == "movements" and self.ranges:
            return self._replace(movements=True)
        if op == "derive_address" and not (self.addressed or self.ranges):
            return self._replace(addressed=True)
        if op == "assign_ranges" and not (self.addressed or self.ranges):
            return self._replace(ranges=True)
        raise ValueError("Choose outputs before address or range assignment, and ranges before movements")

    @property
    def spends(self):
        return self.inputs or self.unspent or self.addressed

    @property
    def creations(self):
        return not (self.inputs or self.unspent or self.movements)

    def kinds(self, policy):
        names = {"event", "outpoint", "txid", "vout", "value_sats", "script_pubkey",
                 "height", "tx_index", "coinbase", "state"}
        if self.spends or self.movements:
            names.update(("spending_txid", "input_index"))
        if self.addressed:
            names.add("address")
        if self.movements:
            names.update(("start_sat", "end_sat", "source_outpoint", "source_offset", "offset"))
            if policy != DEFAULT:
                names.update(("stride", "source_stride"))
        elif self.ranges:
            names.add("ranges")
        return {key:kind for key, kind in KINDS.items() if key in names}


# Legacy recipes subscribe to the same events as their editable equivalents.
LEGACY = {
    "outputs": OutputPlan(), "spends": OutputPlan(inputs=True),
    "utxo": OutputPlan(unspent=True), "address_history": OutputPlan(addressed=True),
    "addresses": OutputPlan(addressed=True, unspent=True),
    "historical_sat_ranges": OutputPlan(ranges=True),
    "sat_ranges": OutputPlan(ranges=True, unspent=True),
    "satline": OutputPlan(ranges=True, movements=True),
}
MODES = set(LEGACY)
SAT_MODES = {name for name, plan in LEGACY.items() if plan.ranges}
KINDS = {"event":"text", "outpoint":"text", "txid":"hash256", "vout":"uint",
         "value_sats":"uint", "script_pubkey":"bytes", "height":"uint",
         "tx_index":"uint", "coinbase":"bool", "address":"text", "state":"text",
         "ranges":"text", "spending_txid":"hash256", "input_index":"uint",
         "start_sat":"uint", "end_sat":"uint", "source_outpoint":"text",
         "source_offset":"uint", "offset":"uint", "stride":"int", "source_stride":"int"}
BIP30 = {91842:"00000000000a4d0a398161ffc163c503763b1f4360639393e0e4c8e300e0caec",
         91880:"00000000000743f190a18c5577a3c2d2a1f610ae9601ac046a38084ccb7cd721"}


class Projection:
    kinds = KINDS


def issuance(height):
    era, offset = divmod(height, 210000)
    subsidy = 5000000000 >> min(era, 64)
    start = sum(5000000000 >> n for n in range(min(era, 64))) * 210000 + subsidy * offset
    return start, start + subsidy


class _Span(NamedTuple):
    """An ordered sequence plus the previous output coordinate of its first sat."""
    first: int
    length: int
    stride: int
    source: str
    source_offset: int
    spending_txid: str
    input_index: int | None
    source_stride: int = 1

    def bounds(self, directional):
        # Keep endpoints non-negative even for a reverse selection ending on sat zero.
        low = self.first if self.stride == 1 else self.first - self.length + 1
        pair = [low, low + self.length]
        return pair + [self.stride] if directional else pair


def _read_ranges(coin, directional, txid, vin):
    offset = 0
    for part in coin["ranges"]:
        if not isinstance(part, (list, tuple)) or len(part) != (3 if directional else 2):
            raise ValueError("Checkpoint sat ranges do not match the allocation policy")
        a, b = part[:2]
        stride = part[2] if directional else 1
        if (type(a) is not int or type(b) is not int or not 0 <= a < b or
                type(stride) is not int or stride not in (-1, 1)):
            raise ValueError("Invalid sat range")
        yield _Span(a if stride == 1 else b-1, b-a, stride, coin["outpoint"], offset, txid, vin)
        offset += b-a
    if offset != coin["value_sats"]:
        raise ValueError("Sat ranges differ from the previous output amount")


def _distribute(stream, total, sizes, policy):
    spans = []
    pos = 0
    for part in stream:
        spans.append((pos, part.length))
        pos += part.length
    if pos != total:
        raise ValueError("Sat ranges differ from the available amount")
    if sum(sizes) > total:
        raise ValueError("Outputs exceed input amount or coinbase reward")
    result = defaultdict(list)
    for index, start, out, _, length, step in allocate(total, sizes, spans, policy):
        source = stream[index]
        # Sat order composes across hops. Source order refers only to this
        # hop, except for reserved fees routed through the coinbase.
        result[out].append(_Span(source.first + start * source.stride,
                                 length, step * source.stride, source.source,
                                 source.source_offset + start * source.source_stride,
                                 source.spending_txid, source.input_index,
                                 step * source.source_stride))
    return result


def _vectors(block):
    """Validate complete source positions before reading or modifying a checkpoint.

    Counts come from the transaction, never from the surviving rows. In
    particular dropping the last output must not increase the apparent fee.
    """
    txs = block.transactions
    block_hash = block.header["block_hash"]
    inputs, outputs = defaultdict(list), defaultdict(list)
    for i, tx in enumerate(txs):
        if (type(tx.get("tx_index")) is not int or tx["tx_index"] != i or
                tx.get("block_hash") != block_hash or not isinstance(tx.get("txid"), str) or not tx["txid"]):
            raise ValueError(f"Wrong transaction identity at position {i}")
    for kind, rows, groups in (("input", block.inputs, inputs), ("output", block.outputs, outputs)):
        index = kind + "_index"
        for row in rows:
            i = row.get("tx_index")
            if (type(i) is not int or not 0 <= i < len(txs) or
                    row.get("block_hash") != block_hash or row.get("txid") != txs[i]["txid"]):
                raise ValueError(f"Wrong transaction identity for {kind} at transaction {i}")
            if kind == "input" and i == 0:
                continue  # Coinbase has no funding outpoint.
            group = groups[i]
            n = row.get(index)
            if type(n) is not int or n != len(group):
                raise ValueError(f"Expected {kind} {len(group)} at transaction {i}, got {n}")
            if kind == "input":
                if (not isinstance(row.get("prev_txid"), str) or not row["prev_txid"] or
                        type(row.get("prev_vout")) is not int or not 0 <= row["prev_vout"] <= 0xffffffff):
                    raise ValueError(f"Invalid funding reference at transaction {i} input {n}")
                point = row["prev_txid"] + ":" + str(row["prev_vout"])
            else:
                if type(row.get("value_sats")) is not int or row["value_sats"] < 0:
                    raise ValueError(f"Invalid amount at transaction {i} output {n}")
                if not isinstance(row.get("script_pubkey"), str):
                    raise ValueError(f"Missing eligibility script at transaction {i} output {n}")
                point = row["txid"] + ":" + str(n)
            group.append((row, point))
        count = kind + "_count"
        for i, tx in enumerate(txs):
            if kind == "input" and i == 0:
                continue
            expected = tx.get(count)
            actual = len(groups.get(i, ()))
            if type(expected) is not int or actual != expected:
                raise ValueError(f"Expected {expected} {kind} rows at transaction {i}, got {actual}")
    return inputs, outputs


def transition(block, height, keyed, modes, budget, policy=DEFAULT):
    """Apply once per block. Rows describe changes, never a copy of the whole set."""
    policy = validate(policy)
    directional = policy != DEFAULT
    # Resolve subscriptions once per block. One branch can keep creation rows,
    # state changes and/or individual movements without replaying the block.
    requests = {mode: LEGACY.get(mode, mode) for mode in modes}
    rows = {plan: [] for plan in requests.values()}
    spends = [p for p in rows if p.spends]
    creations = [p for p in rows if p.creations]
    unspent = [p for p in rows if p.unspent]
    replacements = [p for p in rows if p.unspent or p.addressed or p.movements]
    movements = [p for p in rows if p.movements]
    sats = [p for p in rows if p.ranges]
    txs = block.transactions
    if not txs or not txs[0]["coinbase"] or any(t["coinbase"] for t in txs[1:]):
        raise ValueError("Ledger requires a single initial coinbase")
    inputs, outputs = _vectors(block)
    keyed.load("coin/"+point for group in (inputs, outputs) for items in group.values() for _, point in items)
    keyed.load("count/"+txid for txid in {t["txid"] for t in txs} | {r["prev_txid"] for r in block.inputs if r["tx_index"]})

    def emit(selected, tx, coin, event, coords=None, **extra):
        if not selected:
            return
        record = dict(coin, event=event, **extra)
        fields = dict(record)
        if "ranges" in fields:
            fields["ranges"] = compact(fields["ranges"])
        item = dict(tx_index=tx["tx_index"], txid=tx["txid"], coinbase=tx["coinbase"],
                    value=compact(record), _fields=fields, **(coords or {}))
        for plan in selected:
            if plan.addressed and not coin.get("address"):
                continue
            rows[plan].append(item)
            if len(rows[plan]) > 150000:
                raise ValueError("Ledger exceeds the result row limit")

    def erase(coin):
        k = "count/"+coin["txid"]
        count = keyed.values.get(k)
        if not count:
            raise ValueError("Missing live transaction count")
        keyed.put(k, count-1 if count > 1 else None)
        keyed.put("coin/"+coin["outpoint"], None)

    start, end = issuance(height)
    fees = [_Span(start, end-start, 1, "", 0, "", None)] if sats and start < end else []
    reward = end-start
    # Fee ranges are appended in transaction order before coinbase distribution.
    for tx in [*txs[1:], txs[0]]:
        i, txid, cb = tx["tx_index"], tx["txid"], tx["coinbase"]
        available = reward if cb else 0
        stream = fees if cb else []
        for r, point in inputs[i]:
            coin = keyed.values.get("coin/"+point)
            if not coin or coin["outpoint"] != point or coin["state"] != "unspent":
                raise ValueError(f"Missing or already spent output {point} at height {height}")
            available += coin["value_sats"]
            if sats:
                stream.extend(_read_ranges(coin, directional, txid, r["input_index"]))
            emit(spends, tx, coin, "spend",
                 {"input_index":r["input_index"]}, state="spent", spending_txid=txid, input_index=r["input_index"])
            erase(coin)
        k = "count/"+txid
        replacing = keyed.values.get(k) or 0
        if replacing and not (cb and BIP30.get(height) == block.header["block_hash"]):
            raise ValueError("Duplicate live transaction outside a historical BIP30 exception")
        if sats:
            # Subsidy always comes first. Fees retain their input order within
            # a transaction and are appended in transaction order.
            sizes = [row["value_sats"] for row, _ in outputs[i]]
            assigned = _distribute(stream, available, sizes, DEFAULT if cb else policy)
        for slot, (r, point) in enumerate(outputs[i]):
            n, value, script = r["output_index"], r["value_sats"], r["script_pubkey"]
            available -= value
            if available < 0:
                raise ValueError("Outputs exceed input amount or coinbase reward")
            coords = {"output_index":n}
            live = height != 0 and len(script) <= 20000 and not script.startswith("6a")
            status = "unspent" if live else ("burned" if height else "genesis_unspendable")
            coin = dict(outpoint=point, block_hash=block.header["block_hash"], txid=txid, vout=n, value_sats=value, height=height,
                        tx_index=i, coinbase=cb, script_pubkey=script, address=destination(script), state=status)
            if sats:
                parts = assigned[slot]
                coin["ranges"] = [part.bounds(directional) for part in parts]
                if movements:
                    offset = 0
                    for part, bounds in zip(parts, coin["ranges"]):
                        hop = "issuance" if not part.source else ("fee_to_coinbase" if cb else "output_to_output")
                        extra = {"spending_txid":part.spending_txid, "input_index":part.input_index} if part.spending_txid else {}
                        if directional:
                            extra.update(stride=part.stride, source_stride=part.source_stride)
                        emit(movements, tx, {k:v for k,v in coin.items() if k!="ranges"}, hop, coords,
                             source_outpoint=part.source, source_offset=part.source_offset, offset=offset,
                             start_sat=bounds[0], end_sat=bounds[1], **extra)
                        offset += part.length
            if live:
                prior = keyed.values.get("coin/"+point)
                if prior:
                    if not replacing:
                        raise ValueError("Unexpected live output replacement")
                    emit(replacements, tx, prior,
                         "overwrite", coords, state="bip30_destroyed")
                    erase(prior)
                    replacing -= 1
                keyed.put("coin/"+point, coin)
                keyed.put(k, (keyed.values.get(k) or 0)+1)
                emit(unspent, tx, coin, "create", coords)
            emit(creations, tx, coin, "create", coords)
        if replacing:
            raise ValueError("Incomplete BIP30 replacement")
        if not cb:
            reward += available
            if sats:
                fees.extend(assigned[None])
        elif sats and assigned[None]:
            emit(sats, tx, {"height":height,"txid":txid,"tx_index":0,"coinbase":True,
                 "state":"lost","value_sats":available,"ranges":[part.bounds(directional) for part in assigned[None]]}, "lost")
    return {mode: rows[plan] for mode, plan in requests.items()}
