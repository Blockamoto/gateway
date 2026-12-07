"""Typed recipe evaluator owned by the Gateway process. All node I/O uses its private pipes."""
import base64
from pathlib import Path
import sys

# -I isolates the interpreter; only the Go binary's extracted engine is added.
sys.path.insert(0, str(Path(__file__).resolve().parent))
import json
import alchemy
from engine import Engine, MAX_ROWS, MAX_PROJECTED_ROWS, collection_limit, VERSION, encoded, digest, instructions, state_definition
from bitcoin import header_row, MAX_BLOCK_BYTES, parse_block
from recipe_api import RecipeAPI
import sources
from alchemy_state import KeyedState


def write_frame(value):
    sys.stdout.buffer.write(encoded(value) + b"\n")
    sys.stdout.buffer.flush()


class GatewaySource:
    def __init__(self):
        self.recent = {}

    def request(self, op, height=0):
        write_frame({"source":op, "height":height})
        frame = json.loads(sys.stdin.buffer.readline(9_000_000))
        if "error" in frame:
            raise sources.EvidenceError(frame["error"])
        return frame["value"]

    def status(self):
        return {**self.request("status"), "blocks":list(reversed(self.recent.values()))}

    def load_height(self, height):
        result = self.request("block", height)
        raw = base64.b64decode(result["raw"], validate=True)
        anchor = result["anchor"]
        if (anchor["kind"] != "gateway" or anchor["network"] != "mainnet" or
                anchor["height"] != height or not 80 <= len(raw) <= MAX_BLOCK_BYTES or
                len(raw) != anchor["size"] or digest(raw) != anchor["sha256"] or
                header_row(raw)["block_hash"] != anchor["block_hash"]):
            raise sources.EvidenceError("Gateway body differs from its verification receipt")
        self.recent.pop(height, None)
        self.recent[height] = {"height":height, "hash":anchor["block_hash"]}
        if len(self.recent)>32:
            del self.recent[next(iter(self.recent))]
        return raw, anchor, {"height":height, "block_hash":anchor["block_hash"], **result["acquisition"]}

    def check_anchor(self, anchor):
        if anchor.get("kind") != "gateway":
            # Old archived outputs keep their original immutable evidence and ID.
            sources.check_anchor(anchor)
            if anchor["kind"] == "paste":
                return
        elif (anchor.get("network") != "mainnet" or anchor.get("evidence") not in ("gateway-selected-header", "gateway-shipped-block-hash")
              or not sources.DIGEST.fullmatch(anchor.get("sha256",""))
              or not 80 <= anchor.get("size",0) <= MAX_BLOCK_BYTES):
            raise sources.EvidenceError("Invalid Gateway source anchor")
        current = self.request("anchor", anchor["height"])
        if current["block_hash"] != anchor["block_hash"] or current["height"] != anchor["height"]:
            raise sources.EvidenceError(f"Saved block at height {anchor['height']} conflicts with the selected chain")


class SelectedBlockSource:
    """Only the single verified body already owned by the admitted Go cohort."""
    def __init__(self, frame):
        self.raw = base64.b64decode(frame["raw"], validate=True)
        self.anchor = frame["anchor"]
        if (len(self.raw) != self.anchor["size"] or digest(self.raw) != self.anchor["sha256"]
                or header_row(self.raw)["block_hash"] != self.anchor["block_hash"]):
            raise ValueError("Supplied block differs from the admitted receipt")

    def load_height(self, height):
        if height != self.anchor["height"]:
            raise ValueError("Unadmitted source height")
        return self.raw, self.anchor, {}

    def check_anchor(self, anchor):
        if anchor != self.anchor:
            raise ValueError("Unadmitted source anchor")


def lookup(keys):
    write_frame({"source":"track_keys", "keys":keys})
    frame = json.loads(sys.stdin.buffer.readline())
    if "error" in frame:
        raise ValueError(frame["error"])
    return frame["value"]


def saved_operation(lines, body):
    """One admitted saved column for one block. This path has no node I/O."""
    if not alchemy.accepts(lines):
        raise ValueError("Saved fields require a blocks recipe with one ingredient")
    steps, definition = alchemy.plan(lines)
    field = alchemy.saved_ingredient(steps, definition)
    if field is None or field != body.get("ingredient"):
        raise ValueError("Recipe does not accept this saved ingredient")
    height, block_hash = body.get("height"), body.get("block_hash")
    if (type(height) is not int or not 0 <= height <= 2147483647
            or not isinstance(block_hash, str) or not sources.DIGEST.fullmatch(block_hash)):
        raise ValueError("Invalid saved block height or hash")
    entries = body.get("rows")
    inventory = body.get("transactions")
    if (not isinstance(entries, list) or len(entries) > MAX_PROJECTED_ROWS
            or not isinstance(inventory, list) or len(inventory) > MAX_BLOCK_BYTES//60):
        raise ValueError("Supply bounded saved rows and transaction inventory")
    count = body.get("transaction_count", 0)
    if type(count) is not int or not 0 <= count <= MAX_BLOCK_BYTES//60:
        raise ValueError("Invalid saved transaction count")
    count = count or len(inventory)
    txs = {}
    previous = -1
    for tx in inventory:
        if (not isinstance(tx, dict) or type(tx.get("tx_index")) is not int
                or not previous < tx["tx_index"] < count
                or not isinstance(tx.get("txid"), str) or not sources.DIGEST.fullmatch(tx["txid"])
                or any(type(tx.get(k)) is not int or not 0 < tx[k] <= MAX_BLOCK_BYTES
                       for k in ("input_count", "output_count"))):
            raise ValueError("Invalid saved transaction inventory")
        previous = tx["tx_index"]
        txs[previous] = tx
    spec = alchemy.source_spec(lines)
    contract = None
    if spec:
        if (spec["id"],spec["revision"]) != (body.get("source_id"),body.get("source_revision")):
            raise ValueError("Source recipe revision changed")
        contract = alchemy.source_contract(spec, instructions(body["producer"]), height)
    selected = alchemy.saved_rows(field, body.get("bottle"), height, block_hash, txs, entries,
                                  spec=spec, contract=contract)
    budget = {"work": 32 * MAX_ROWS, "out": collection_limit(steps), "bytes": 32_000_000}
    state, keyed = None, None
    if definition:
        if height < definition["origin"]:
            raise ValueError("This test starts before the declared state origin")
        if height == definition["origin"]:
            state = dict.fromkeys(definition["slots"], 0)
        else:
            state = body.get("previous")
            if (not isinstance(state,dict) or set(state)!=set(definition["slots"]) or
                    any(type(v) is not int or not 0<=v<=alchemy.MAX_UINT for v in state.values())):
                raise ValueError("Insufficient history. Start at the declared state origin or resume the saved track.")
        if definition.get("keyed"):
            if body.get("preview"):
                keyed = KeyedState()
                keyed.values = body.get("preview_keys") or {}
            else:
                keyed = KeyedState(lookup)
    result = alchemy._run_steps(steps,height,block_hash,budget,selected=selected,
                                definition=definition,state=state,keyed=keyed)
    positions = ("tx_index", "input_index", "output_index", "item_index")
    rows = [dict(fields=r, **{k:r[k] for k in positions if r[k] is not None}) for r in result]
    referenced = {r["tx_index"] for r in result if r["tx_index"] is not None}
    transactions = [tx for tx in inventory if tx["tx_index"] in referenced]
    reply = {"height":height, "block_hash":block_hash, "kind":"alchemy", "schema":alchemy.result_schema(steps),
            "transactions":transactions, "transaction_count":count if count != len(transactions) else 0,
            "rows":rows}
    if definition:
        reply["checkpoint"] = {"values": state}
    if keyed:
        if body.get("preview"):
            reply["preview_keys"] = keyed.values
        else:
            reply["key_changes"] = keyed.changes
    return reply


def track_operation(api, path, body):
    recipe = body["recipe"]
    lines = instructions(recipe)
    is_blocks = lines[0] == ["blocks"]
    if path == "/internal/track/plan":
        source = {"mode":"single","height":0} if is_blocks else {"mode":"saved"}
        _, _, kind, schemas = api.engine.plan(recipe, source)
        reply = {"version":VERSION,"lines":lines,"kind":kind,"schema":schemas[-1],"runnable":is_blocks,
                 "state":state_definition(lines)}
        if alchemy.accepts(lines):
            spec = alchemy.source_spec(lines)
            if spec and "producer" in body:
                alchemy.source_contract(spec, instructions(body["producer"]))
            field = alchemy.saved_ingredient(*alchemy.plan(lines))
            if field:
                reply["saved_ingredient"] = field
        return 200, reply, None
    if path in ("/internal/track/saved", "/internal/track/collection"):
        return 200, saved_operation(lines, body), None
    if path != "/internal/track/run" or not is_blocks:
        raise ValueError("Recipe does not accept selected blocks")
    provider = SelectedBlockSource(body)
    block = parse_block(provider.raw, selected_mainnet_height=provider.anchor["height"])
    keyed = KeyedState(lookup)
    result = Engine(api.engine.profile, provider).run(recipe, {"mode":"single","height":provider.anchor["height"]},
                                                     track_positions=True, verified_block=block,
                                                     prior_state=body.get("previous"), keyed=keyed)
    inventory = [{k:tx[k] for k in ("tx_index","txid","input_count","output_count")} for tx in block.transactions]
    reply = {"kind":result.kind,"schema":result.schema,"transactions":inventory,
             "rows":[{**p,"fields":r} for p,r in zip(result.positions,result.rows)]}
    if "state" in result.payload:
        reply["checkpoint"] = {"values":result.payload["state"]}
    if keyed.changes:
        reply["key_changes"] = keyed.changes
    return 200, reply, None


def report_progress(completed, total, phase):
    write_frame({"progress": {"completed": completed, "total": total, "phase": phase}})


def main():
    if sys.version_info < (3, 10):
        raise SystemExit("Recipe Workbench requires Python 3.10 or newer")
    api = RecipeAPI(Path(sys.argv[1]), GatewaySource())
    write_frame({"ready":True})
    for line in sys.stdin.buffer:
        try:
            request = json.loads(line)
            if request["method"] == "INTERNAL":
                status, value, filename = track_operation(api,request["path"],request["body"])
            else:
                status, value, filename = api.handle(request["method"], request["path"], request.get("body") or {},
                                                     progress=report_progress if request.get("stream") else None)
            write_frame({"status":status, "body":value, "filename":filename})
        except (ValueError, OSError) as exc:
            write_frame({"status":422, "body":{"status":"unavailable_or_incomplete", "error":str(exc)}})


if __name__ == "__main__":
    main()
