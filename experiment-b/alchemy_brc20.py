"""Experimental classic BRC-20 projections, in transaction order.

See https://docs.nintondo.io/docs/knowledge-base/brc-20/indexing for the classic
rules. Balances belong to scripts. An inscription reserves funds until the first
spend of its sat. Reconstruct sat positions from previous amounts, never guesses
about the first output of a spend. Reuse the ordinary Alchemy envelope reader.

Scope: four-byte tickers, first ordinary envelope on input zero. No extensions,
self-mint, or full ord curse/vindication history. Assumes validated Bitcoin blocks.
"""
from bisect import bisect_right
from collections import defaultdict
import json
import re

from alchemy_address import destination
from alchemy_ledger import issuance
from alchemy_structure import Reader, read_rows
import script_flow

_SHARED = dict(height="uint", tx_index="uint", txid="hash256", event="text",
               ticker="text", inscription_id="text", amount="text",
               script_pubkey="bytes", address="text")
MODES = {
    "brc20_events": dict(_SHARED, recipient_script="bytes", recipient="text",
                         outpoint="text", max_supply="text", mint_limit="text", decimals="uint"),
    "brc20_balances": dict(_SHARED, available="text", reserved="text", total="text"),
}

_READER = Reader(script_flow.compile_pattern(["op:00", "op:63", "push:6f7264",
                                               "pushes*", "op:68"]),
                 b"", {b"\x01": ("media", "utf8")}, {"media": "text"})
_MAX = 2**64 - 1


def _quantity(value, places):
    """Return integer smallest units. Never round an amount to fit the token."""
    if not isinstance(value, str) or not re.fullmatch(r"[0-9]+(?:\.[0-9]+)?", value):
        return None
    integer, _, fraction = value.partition(".")
    integer = integer.lstrip("0")
    if len(integer) > 20 or len(fraction) > places:
        return None
    n = int((integer or "0") + fraction.ljust(places, "0"))
    return n if 0 < n <= _MAX * 10**places else None


def _display(units, places):
    if places == 0:
        return str(units)
    whole, fraction = divmod(units, 10**places)
    return f"{whole}.{fraction:0{places}d}".rstrip("0").rstrip(".")


def _invalid_constant(_):
    raise ValueError("Invalid JSON constant")


def _message(fields):
    if fields.get("media", "").split(";", 1)[0] not in ("text/plain", "application/json"):
        return None
    try:
        obj = json.loads(bytes.fromhex(fields.get("body", "")).decode("utf8"),
                         parse_constant=_invalid_constant)
        if (not isinstance(obj, dict) or obj.get("p") != "brc-20"
                or obj.get("op") not in ("deploy", "mint", "transfer")
                or not isinstance(obj.get("tick"), str) or len(obj["tick"].encode()) != 4):
            return None
        return dict(obj, tick=obj["tick"].lower())
    except (ValueError, RecursionError):
        return None


def _reveal(stack, tx, height, budget):
    """Return (has ordinary inscription, candidate message) for a Taproot input."""
    script_flow.label_scripts(stack)
    item = next((r for r in stack if r["script_candidate"]), None)
    if item is None or "6f7264" not in item["data"]:
        return False, None
    script = bytes.fromhex(item["data"])
    source = dict(tx_index=tx["tx_index"], txid=tx["txid"], height=height,
                  input_index=0, item_index=item["item_index"])
    rows = []
    try:
        for n, token in enumerate(script_flow.tokens(script)):
            rows.append(dict(source, token_index=n, _token=token))
            if len(rows) > 100_000:
                break
    except ValueError:
        return False, None
    if len(rows) > 100_000:
        raise ValueError("BRC-20 witness exceeds the bounded script token budget")
    records = read_rows(rows, _READER, budget)
    if not records:
        return False, None
    record = json.loads(records[0]["value"])
    # Ignore non-classic formats (pointer, unknown even tags, numeric pushes,
    # multiple ordinary values for one tag and incomplete tag/value pairs).
    if (record["diagnostics"] or any(int(pair["tag"][:2], 16) % 2 == 0 for pair in record["pairs"])):
        return False, None
    return True, _message(records[0]["_fields"])


def _deploy(payload):
    precision = payload.get("dec", "18")
    if not isinstance(precision, str) or not re.fullmatch("[0-9]+", precision):
        return None
    precision = precision.lstrip("0") or "0"
    if len(precision) > 2 or int(precision) > 18:
        return None
    places = int(precision)
    cap = _quantity(payload.get("max"), places)
    limit = _quantity(payload.get("lim", payload.get("max")), places)
    if cap is None or limit is None:
        return None
    return dict(decimals=places, cap=cap, limit=limit, minted=0)


class _Ledger:
    def __init__(self, keyed, height, modes):
        self.state = keyed
        self.height = height
        self.rows = {k: [] for k in modes}

    def load(self, key):
        self.state.load([key])
        return self.state.values.get(key)

    def update(self, tx, script, ticker, ins_id, event, amount, token, outpoint, recipient=None):
        places = token["decimals"]
        common = dict(height=self.height, tx_index=tx["tx_index"], txid=tx["txid"],
                      event=event, ticker=ticker, inscription_id=ins_id, amount=_display(amount, places))
        if "brc20_events" in self.rows:
            self.rows["brc20_events"].append(dict(common, script_pubkey=script, address=destination(script),
                recipient_script=recipient or "", recipient=destination(recipient or ""), outpoint=outpoint,
                max_supply=_display(token["cap"], places), mint_limit=_display(token["limit"], places),
                decimals=places))

        def change(owner, delta, lock):
            key = _balance_key(ticker, owner)
            available, reserved = self.load(key) or (0, 0)
            available += delta
            reserved += lock
            if min(available, reserved) < 0:
                raise ValueError("Inconsistent BRC-20 reservation checkpoint")
            self.state.put(key, [available, reserved] if available or reserved else None)
            if "brc20_balances" in self.rows:
                self.rows["brc20_balances"].append(dict(common, script_pubkey=owner, address=destination(owner),
                    available=_display(available, places), reserved=_display(reserved, places),
                    total=_display(available+reserved, places)))

        if event == "mint":
            change(script, amount, 0)
        elif event == "reserve":
            change(script, -amount, amount)
        elif event == "send":
            change(script, 0, -amount)
            change(recipient, amount, 0)
        elif event in ("self", "fee"):
            change(script, amount, -amount)

    def inscribe(self, tx, payload, output):
        ticker, op = payload["tick"], payload["op"]
        key = _token_key(ticker)
        token = self.load(key)
        script = output["script_pubkey"]
        point = tx["txid"] + ":" + str(output["output_index"])
        ins_id = tx["txid"] + "i0"
        if op == "deploy":
            if token:
                return None
            token = _deploy(payload)
            if token:
                self.state.put(key, token)
                self.update(tx, script, ticker, ins_id, "deploy", token["cap"], token, point)
            return None
        if not token:
            return None
        amount = _quantity(payload.get("amt"), token["decimals"])
        if amount is None:
            return None
        if op == "mint":
            if amount > token["limit"]:
                return None
            amount = min(amount, token["cap"] - token["minted"])
            if amount:
                token = dict(token, minted=token["minted"] + amount)
                self.state.put(key, token)
                self.update(tx, script, ticker, ins_id, "mint", amount, token, point)
        else:
            available, _ = self.load(_balance_key(ticker, script)) or (0, 0)
            if available >= amount:
                self.update(tx, script, ticker, ins_id, "reserve", amount, token, point)
                return [ticker, ins_id, script, amount]
        return None

    def settle(self, tx, reservation, point, output):
        ticker, ins_id, owner, amount = reservation
        token = self.load(_token_key(ticker))
        if not token:
            raise ValueError("Missing BRC-20 deployment for a pending transfer")
        recipient = output["script_pubkey"] if output else None
        event = "fee" if recipient is None else "self" if owner == recipient else "send"
        self.update(tx, owner, ticker, ins_id, event, amount, token, point, recipient)


def _token_key(ticker):
    return "brc20/token/" + ticker.encode().hex()


def _balance_key(ticker, script):
    return "brc20/balance/" + ticker.encode().hex() + "/" + script


def transition(block, height, keyed, modes, budget, *, funding=None):
    """Use one prevout pass for both views. A balance row is an updated account."""
    ledger = _Ledger(keyed, height, modes)
    inputs, outputs, stacks = defaultdict(list), defaultdict(list), defaultdict(list)
    for row in block.inputs:
        if row["tx_index"]:
            inputs[row["tx_index"]].append(row["prev_txid"] + ":" + str(row["prev_vout"]))
    for row in block.outputs:
        outputs[row["tx_index"]].append(row)
    for item in block.witness:
        if item["input_index"] == 0 and item["tx_index"]:
            stacks[item["tx_index"]].append(item.copy())
    # A combined recipe already resolved funding coins. Store just the sparse
    # inscription overlay in that case, including across checkpoint reloads.
    shared = funding is not None
    prefix = "brc20/marks/" if shared else "brc20/coin/"
    keyed.load(prefix + point for group in inputs.values() for point in group)
    start, end = issuance(height)
    reward, fee_marks = end-start, []
    txs = block.transactions
    if not txs or not txs[0]["coinbase"]:
        raise ValueError("BRC-20 tracking requires a block beginning with coinbase")
    for tx in [*txs[1:], txs[0]]:
        i = tx["tx_index"]
        outs = outputs[i]
        ends, total = [], 0
        for out in outs:
            total += out["value_sats"]
            ends.append(total)
        marks = defaultdict(list)
        available = 0
        pending, first = None, None
        payload = None
        for j, point in enumerate(inputs[i]):
            key = prefix + point
            coin = keyed.values.get(key)
            if shared:
                prior = funding.get((i, j))
                if prior is None or prior["outpoint"] != point:
                    raise ValueError("Missing input in the shared previous output lookup")
                script = prior["script_pubkey"]
                coin = [prior["value_sats"], len(script) == 68 and script.startswith("5120"),
                        *(coin or [[], None])]
            if coin is None:
                raise ValueError(f"BRC-20 missing previous output {point} at height {height}. Resume from a complete checkpoint.")
            value, taproot, occupied, reservation = coin
            if j == 0 and value and taproot and i in stacks and 0 not in occupied:
                reveal, payload = _reveal(stacks[i], tx, height, budget)
                if reveal:
                    occupied = [0, *occupied]
            # A classic transfer is inscribed at offset zero. The first spend
            # can place that sat anywhere after preceding inputs, even in fees.
            if reservation:
                pos = bisect_right(ends, available)
                ledger.settle(tx, reservation, point, outs[pos] if pos < len(outs) else None)
            for offset in occupied:
                sat = available + offset
                dest = bisect_right(ends, sat)
                if dest == len(outs):
                    fee_marks.append(reward + sat - total)
                else:
                    marks[dest].append(sat - (ends[dest-1] if dest else 0))
            available += value
            if not shared or keyed.values.get(key) is not None:
                keyed.put(key, None)
        if i:
            if available < total:
                raise ValueError("BRC-20 outputs exceed input value")
            reward += available - total
            first = bisect_right(ends, 0)
            if payload and first < len(outs):
                pending = ledger.inscribe(tx, payload, outs[first])
        else:
            for sat in fee_marks:
                dest = bisect_right(ends, sat)
                if dest < len(outs):
                    marks[dest].append(sat - (ends[dest-1] if dest else 0))
        for j, out in enumerate(outs):
            script = out["script_pubkey"]
            if height == 0 or script.startswith("6a") or len(script) > 20000:
                continue
            point = tx["txid"] + ":" + str(out["output_index"])
            taproot = len(script) == 68 and script.startswith("5120")
            # No script or token data per ordinary prevout, just sat value,
            # Taproot marker, any occupied offsets and a possible reservation.
            overlay = [marks.get(j, []), pending if j == first else None]
            if not shared or any(overlay):
                keyed.put(prefix + point, overlay if shared else [out["value_sats"], taproot, *overlay])
    return ledger.rows
