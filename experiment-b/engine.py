"""Finite typed row pipelines for the Gateway B experiment."""
import hashlib
import itertools
import json
import os
from pathlib import Path
import re
import tempfile
from dataclasses import dataclass

import alchemy
from alchemy_state import KeyedState
import bitcoin
import sources
from cbor_reader import CBORBudget, CBORDecodeError, decode_cbor
from script_flow import compile_pattern, label_scripts, matches, tokens

VERSION = "gateway-b/1"
MAX_HEIGHTS = 32
MAX_ROWS = 100_000
# Field projections replace one decoded record with several scalar cells.
# Keep work, value bytes, transaction inventory and other recipes bounded as before.
MAX_PROJECTED_ROWS = 150_000


def collection_limit(steps):
    return MAX_PROJECTED_ROWS if any(op == "collect" and len(args) == 3
                                     for op, args, _ in steps) else MAX_ROWS

BLOCK = {"block_hash": "hash256?", "offset": "uint", "length": "uint", "raw": "bytes"}
BLOCK_FIELDS = {**BLOCK, **bitcoin.SCHEMAS["headers"], "header_offset": "uint", "header_length": "uint",
                "transaction_count": "uint", "count_offset": "uint", "count_length": "uint"}
ID = re.compile(r"[a-f0-9]{64}")
FIELD = re.compile(r"[a-z][a-z0-9_]{0,47}")
MAX_STATE_UINT = 2**64 - 1
BYTE_TRANSFORMS = {"slice":"bytes", "uintle":"uint", "hash256":"hash256",
                   "compactsize":"uint", "utf8":"text", "cbor":"cbor"}
VIEWS = {"inputs": "input_rows", "outputs": "output_rows", "witnesses": "witness_rows"}
CHILD = {"inputs": dict(bitcoin.SCHEMAS["inputs"]), "outputs": dict(bitcoin.SCHEMAS["outputs"]),
         "witnesses": {**bitcoin.SCHEMAS["witness"], "script_candidate": "bool"}}
TX = {**bitcoin.SCHEMAS["transactions"], **{v: f"list<{k}>" for k, v in VIEWS.items()}}
MATCH = {"block_hash": "hash256", "tx_index": "uint", "txid": "hash256", "input_index": "uint",
         "item_index": "uint", "offset": "uint", "length": "uint", "span": "bytes"}
TOKEN = {**{k:v for k,v in MATCH.items() if k!="span"}, "token_index":"uint",
         "opcode":"uint","is_push":"bool","data":"bytes"}
DEFINITIONS = {k: list(v.items()) for k, v in CHILD.items()}
NATIVE_FIELDS = {"blocks":BLOCK, "headers":bitcoin.SCHEMAS["headers"], "transactions":TX,
                 **CHILD, "tapscripts":CHILD["witnesses"], "matches":MATCH, "tokens":TOKEN}


def encoded(obj):
    return json.dumps(obj, ensure_ascii=True, separators=(",", ":"), allow_nan=False).encode()


def digest(data):
    return hashlib.sha256(data).hexdigest()


def instructions(recipe):
    if not isinstance(recipe, str) or len(recipe) > 16_384:
        raise ValueError("Recipe must be text under 16 KiB")
    lines = [line.split() for line in recipe.splitlines() if line.strip()]
    if not 1 <= len(lines) <= 64:
        raise ValueError("Enter 1–64 instructions, one per line")
    return lines


def scope(source):
    if not isinstance(source, dict):
        raise ValueError("Select a block scope")
    mode = source.get("mode")
    if mode == "paste":
        data = source.get("hex")
        if not isinstance(data, str) or not data.strip() or len(data) > 8_200_000:
            raise ValueError("Paste a bounded hex block")
        return mode, data
    def height(n):
        if type(n) is not int or not 0 <= n <= 2_147_483_647:
            raise ValueError("Heights must be non-negative integers")
        return n
    if mode == "single":
        heights = [height(source.get("height"))]
    elif mode == "list":
        values = source.get("heights")
        if not isinstance(values, list) or not 1 <= len(values) <= MAX_HEIGHTS:
            raise ValueError("Choose 1–32 explicit heights")
        heights = sorted({height(v) for v in values})
        if len(heights) != len(values):
            raise ValueError("Repeated block height")
    elif mode == "range":
        lo, hi = height(source.get("start")), height(source.get("end"))
        if not 1 <= hi-lo+1 <= MAX_HEIGHTS:
            raise ValueError("Choose an inclusive finite range of 1–32 blocks")
        heights = list(range(lo, hi+1))
    else:
        raise ValueError("Choose a single height, an explicit list, a finite range, or pasted bytes.")
    return mode, heights


def literal(value, typ):
    if typ in ("uint", "int"):
        if not re.fullmatch(r"-?[0-9]+", value) or (typ == "uint" and value.startswith("-")):
            raise ValueError("Expected integer predicate")
        return int(value)
    if typ == "bool":
        if value not in ("true", "false"):
            raise ValueError("Use true or false")
        return value == "true"
    if typ in ("hash256", "hash256?", "bytes"):
        if not re.fullmatch(r"(?:[0-9a-fA-F]{2})*", value) or (typ.startswith("hash256") and len(value) != 64):
            raise ValueError("Invalid hex predicate")
        return value.lower()
    if typ.startswith("list<") or typ == "cbor":
        raise ValueError("where requires a scalar field")
    return value


def step_schema(kind, fields, words):
    op, *args = words
    if op == "state":
        return kind, fields  # state_definition checks the declaration and its position.
    if op in ("previous", "remember", "accumulate"):
        if len(args) != 3 or args[1] != "as" or not FIELD.fullmatch(args[2]):
            raise ValueError(f"Use {op} <source> as <name>")
        source, name = args[0], args[2]
        if op != "previous" and fields.get(source) != "uint" and not (op == "accumulate" and source == "1"):
            raise ValueError(f"{op} requires an unsigned integer field")
        if op == "remember":
            return kind, fields
        if name in fields or name in NATIVE_FIELDS.get(kind, {}):
            raise ValueError(f"Choose a new result column: {name}")
        return kind, {**fields, name:"uint"}
    if op == "block_fields" and not args and kind == "blocks" and "raw" in fields:
        if (fields.keys() & BLOCK_FIELDS.keys()) - BLOCK.keys():
            raise ValueError("block_fields would overwrite an existing field")
        return kind, {**fields, **BLOCK_FIELDS}
    if op in ("headers","transactions") and not args and kind == "blocks" and "raw" in fields:
        return op, dict(bitcoin.SCHEMAS["headers"] if op == "headers" else TX)
    if op in VIEWS and not args and fields.get(VIEWS[op]) == f"list<{op}>":
        return op, dict(CHILD[op])
    if op == "tapscripts" and not args and kind == "witnesses" and "script_candidate" in fields:
        return op, fields
    if op == "match" and kind == "tapscripts" and set(CHILD["witnesses"]) <= fields.keys():
        compile_pattern(args)
        return "matches", dict(MATCH)
    if op == "tokens" and not args and kind == "matches" and set(MATCH) <= fields.keys():
        return "tokens", dict(TOKEN)
    if op == "where" and len(args) == 2 and args[0] in fields:
        literal(args[1], fields[args[0]])
        return kind, fields
    if op == "select" and args and len(set(args)) == len(args) and all(a in fields for a in args):
        return kind, {a: fields[a] for a in args}
    if op == "number":
        if len(args) != 6 or args[::2] != ["by", "from", "as"] or args[3] not in ("0", "1"):
            raise ValueError("Use number by <field> from <0|1> as <column>")
        group, column = args[1], args[5]
        if fields.get(group) not in ("uint", "int", "bool", "bytes", "text", "hash256", "hash256?"):
            raise ValueError(f"number by requires an existing scalar field: {group}")
        if not FIELD.fullmatch(column) or column in fields or column in NATIVE_FIELDS.get(kind, {}):
            raise ValueError(f"Choose a new field name for the number column: {column}")
        return kind, {**fields, column: "uint"}
    if op in BYTE_TRANSFORMS:
        expected = {"slice":5,"compactsize":4}.get(op,3)
        if (len(args) == expected and args[-2] == "as" and FIELD.fullmatch(args[-1])
                and args[-1] not in fields and args[-1] not in NATIVE_FIELDS.get(kind, {})
                and fields.get(args[0]) == "bytes"):
            if op == "slice" and not all(re.fullmatch(r"[0-9]{1,8}", n) for n in args[1:3]):
                raise ValueError("slice needs non-negative byte offset and length")
            if op == "compactsize" and not re.fullmatch(r"[0-9]{1,8}", args[1]):
                raise ValueError("compactsize needs a non-negative byte offset")
            return kind, {**fields, args[-1]: BYTE_TRANSFORMS[op]}
    raise ValueError(f"Invalid instruction for {kind}: {' '.join(words)}")


def state_definition(lines):
    if alchemy.accepts(lines):
        return alchemy.plan(lines)[1]
    uses = [line for line in lines if line[0] in ("state", "previous", "remember", "accumulate")]
    if not uses:
        return None
    if (lines[0] != ["blocks"] or len(lines) < 2 or lines[1][:2] != ["state", "from"]
            or len(lines[1]) != 3 or not re.fullmatch(r"0|[1-9][0-9]{0,9}", lines[1][2])
            or int(lines[1][2]) > 2_147_483_647 or any(line[0] == "state" for line in lines[2:])):
        raise ValueError("Place state from <first block height> immediately after blocks")
    slots = []
    for line in uses:
        if line[0] in ("remember", "accumulate"):
            if len(line) != 4 or line[2] != "as" or not FIELD.fullmatch(line[3]) or line[3] in slots:
                raise ValueError("Each state slot needs one named remember or accumulate writer")
            slots.append(line[3])
    if not 1 <= len(slots) <= 16:
        raise ValueError("Declare 1–16 state slots with remember or accumulate")
    for line in uses:
        if line[0] == "previous" and (len(line) != 4 or line[1] not in slots):
            raise ValueError("previous requires a slot written by this recipe")
    return {"origin":int(lines[1][2]), "slots":slots}


@dataclass
class Result:
    payload: dict
    metrics: dict
    id: str
    positions: list | None = None

    @property
    def kind(self): return self.payload["kind"]
    @property
    def rows(self): return self.payload["rows"]
    @property
    def schema(self): return dict(self.payload["schema"])
    @property
    def anchors(self): return self.payload["anchors"]


def source_positions(rows):
    """Record decoder-owned ordinals before recipe-defined columns can use similar names."""
    return [dict(row, _position={key:row[key] for key in ("tx_index","input_index","output_index","item_index") if key in row})
            for row in rows]


def block_fields(row):
    # The header and the longest CompactSize fit in 89 bytes, even for a multi-MB block.
    prefix = bytes.fromhex(row["raw"][:178])
    header = bitcoin.header_row(prefix)
    cursor = bitcoin.Cursor(prefix)
    cursor.take(header["length"])
    count_offset = cursor.pos
    count = cursor.compact_size()
    return {**row, **header, "length":len(row["raw"]) // 2,
            "header_offset":header["offset"], "header_length":header["length"],
            "transaction_count":count, "count_offset":count_offset, "count_length":cursor.pos - count_offset}


def framed_rows(block):
    txs = [dict(tx, input_rows=[],output_rows=[],witness_rows=[]) for tx in block.transactions]
    for view, children in (("inputs",block.inputs),("outputs",block.outputs),("witnesses",block.witness)):
        for row in children:
            txs[row["tx_index"]][VIEWS[view]].append(row)
    for tx in txs:
        for _, stack in itertools.groupby(tx["witness_rows"], key=lambda x:x["input_index"]):
            label_scripts(list(stack))
    return txs


def atomic_write(path, data):
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as f:
        tmp = Path(f.name)
        try:
            f.write(data)
            f.flush()
            os.fsync(f.fileno())
        except BaseException:
            f.close()
            tmp.unlink(missing_ok=True)
            raise
    try:
        os.replace(tmp, path)
    finally:
        tmp.unlink(missing_ok=True)


class Engine:
    def __init__(self, profile, provider=sources):
        self.provider = provider
        self.profile = Path(profile)
        self.profile.mkdir(parents=True, exist_ok=True)

    def saved(self, key):
        if not ID.fullmatch(key):
            raise ValueError("Use a complete 64-character producer ID")
        path = self.profile / (key + ".json")
        if not path.is_file():
            raise ValueError("Saved producer unavailable in this profile")
        data = path.read_bytes()
        if digest(data) != key:
            raise ValueError("Saved producer integrity check failed")
        payload = json.loads(data)
        if payload.get("version") != VERSION or payload.get("definitions") != json.loads(encoded(DEFINITIONS)):
            raise ValueError("Saved producer contract has changed")
        for anchor in payload["anchors"]:
            self.provider.check_anchor(anchor)
        return payload

    def producers(self):
        return [json.loads(p.read_text(encoding="utf-8")) for p in sorted(self.profile.glob("*.label"))]

    def save(self, result, name):
        if not isinstance(name,str) or not 1 <= len(name.strip()) <= 80:
            raise ValueError("Name the saved producer (1–80 characters)")
        for anchor in result.anchors:
            self.provider.check_anchor(anchor)
        data = encoded(result.payload)
        if digest(data) != result.id:
            raise ValueError("Run integrity check failed")
        atomic_write(self.profile / (result.id+".json"), data)
        info = {"id":result.id,"name":name.strip(),"kind":result.kind,"count":len(result.rows)}
        atomic_write(self.profile / (result.id+".label"), encoded(info))
        return info

    def plan(self, recipe, source):
        lines = instructions(recipe)
        if alchemy.accepts(lines):
            if scope(source)[0] == "paste":
                raise ValueError("Alchemy needs selected block heights")
            steps, _ = alchemy.plan(lines)
            return lines, None, "alchemy", [BLOCK] + [alchemy.result_schema(steps)] * (len(lines)-1)
        state_definition(lines)
        parent = None
        if lines[0] == ["blocks"]:
            scope(source)
            kind, schema = "blocks", BLOCK
        elif len(lines[0]) == 2 and lines[0][0] == "saved":
            if not isinstance(source,dict) or source.get("mode") != "saved":
                raise ValueError("A saved producer inherits its exact original block scope")
            parent = self.saved(lines[0][1])
            kind, schema = parent["kind"], dict(parent["schema"])
        else:
            raise ValueError("Start with blocks or saved <producer ID>")
        schemas = [schema]
        for i, line in enumerate(lines[1:], 2):
            try:
                kind, schema = step_schema(kind,schema,line)
            except ValueError as e:
                raise ValueError(f"Line {i}: {e}") from e
            schemas.append(schema)
        return lines, parent, kind, schemas

    def run(self, recipe, source, *, track_positions=False, verified_block=None, prior_state=None, keyed=None, progress=None):
        lines, parent, kind, schemas = self.plan(recipe,source)
        metrics = {"blocks_decoded":0, "saved_rows_read":0, "header_reads":0}
        budgets = {"slice":8_000_000, "utf8":8_000_000, "cbor":CBORBudget(),
                   "stage_rows":[0]*len(lines), "match_bytes":[0]*len(lines)}
        receipts = []
        if kind == "alchemy" and parent is None:
            steps, definition = alchemy.plan(lines)
            if alchemy.source_spec(lines):
                raise ValueError("Run this recipe from its pinned collection")
            if definition and definition.get("keyed") and keyed is None:
                if prior_state is not None:
                    raise ValueError("A prior keyed checkpoint is required")
                keyed = KeyedState()
        else:
            definition = state_definition(lines)
        state = None
        if definition:
            mode, heights = scope(source)
            if mode == "paste" or heights[-1]-heights[0]+1 != len(heights):
                raise ValueError("State needs consecutive selected block heights")
            if prior_state is None:
                if heights[0] != definition["origin"]:
                    raise ValueError(f"Start this stateful test at its declared height {definition['origin']}")
                state = dict.fromkeys(definition["slots"], 0)
            else:
                if (not isinstance(prior_state, dict) or set(prior_state) != set(definition["slots"]) or len(heights) != 1
                        or heights[0] <= definition["origin"] or any(
                            type(v) is not int or not 0 <= v <= MAX_STATE_UINT for v in prior_state.values())):
                    raise ValueError("Invalid previous state for this block and recipe")
                state = prior_state.copy()
        if parent is None:
            checks = []
            mode, selection = scope(source)
            rows, anchors = [], []
            total_bytes = 0
            items = [selection] if mode == "paste" else selection
            for item in items:
                if mode == "paste":
                    raw, anchor = sources.load_paste(item)
                elif self.provider is sources:
                    raw, anchor = sources.load_height(item)
                else:
                    raw, anchor, receipt = self.provider.load_height(item)
                    receipts.append(receipt)
                total_bytes += len(raw)
                if total_bytes > 16_000_000:
                    raise ValueError("Selected bodies exceed the 16 MB run budget. Choose fewer blocks.")
                rows.append({"block_hash":anchor["block_hash"],"offset":0,"length":len(raw),"raw":raw.hex()})
                anchors.append(anchor)
                if progress and kind == "alchemy":
                    progress(len(anchors), 2 * len(items), "reading")
        else:
            checks = list(parent["checks"])
            receipts = list(parent.get("source_receipts", []))
            rows, anchors = parent["rows"], parent["anchors"]
            metrics["saved_rows_read"] = len(rows)
        if kind == "alchemy" and parent is None:
            budget = {"work": 32 * MAX_ROWS, "out": collection_limit(steps), "bytes": 32_000_000}
            output = []
            for i, (row, anchor) in enumerate(zip(rows, anchors)):
                raw = bytes.fromhex(row["raw"])
                block = verified_block if verified_block is not None else bitcoin.parse_block(
                    raw, selected_mainnet_height=anchor["height"])
                if definition and i and block.header["previous_hash"] != anchors[i-1]["block_hash"]:
                    raise ValueError("Selected stateful test blocks have different ancestry")
                checks.append({"block_hash":block.header["block_hash"], **block.checks})
                metrics["blocks_decoded"] += 1
                output.extend(alchemy.run_block(steps, definition, raw, anchor["height"], block, state, budget, keyed))
                if progress:
                    progress(len(rows) + i + 1, 2 * len(rows), "processing")
            rows = source_positions(output) if track_positions else output
        elif definition:
            output = []
            for i, (row, anchor) in enumerate(zip(rows, anchors)):
                if i and bitcoin.header_row(bytes.fromhex(row["raw"][:160]))["previous_hash"] != anchors[i-1]["block_hash"]:
                    raise ValueError("Selected stateful test blocks have different ancestry")
                output.extend(self._pipeline(lines, schemas, [row], [anchor], checks, metrics, budgets,
                                             track_positions, verified_block, state))
            rows = output
        else:
            rows = self._pipeline(lines, schemas, rows, anchors, checks, metrics, budgets,
                                  track_positions, verified_block, None)
        positions = None
        if track_positions:
            positions = [row["_position"] for row in rows]
            rows = [{field:row[field] for field in schemas[-1]} for row in rows]
        payload = {"version":VERSION,"instructions":lines,"kind":kind,"schema":list(schemas[-1].items()),
                   "definitions":DEFINITIONS,"anchors":anchors,"checks":checks,"rows":rows}
        if state is not None:
            payload["state"] = state
        if receipts:
            payload["source_receipts"] = receipts
        if self.provider is not sources:
            for anchor in anchors:
                self.provider.check_anchor(anchor)
        data = encoded(payload)
        return Result(payload,metrics,digest(data),positions)

    def _pipeline(self, lines, schemas, rows, anchors, checks, metrics, budgets, track_positions, verified_block, state):
        previous = state.copy() if state is not None else None
        if track_positions:
            rows = [dict(row, _position={}) for row in rows]
        for n, (op,*args) in enumerate(lines[1:]):
            if op == "state":
                continue
            elif op == "previous":
                rows = [{**row, args[2]:previous[args[0]]} for row in rows]
            elif op == "remember":
                if rows:
                    state[args[2]] = rows[-1][args[0]]
            elif op == "accumulate":
                source, slot = args[0], args[2]
                total = previous[slot]
                accumulated = []
                for row in rows:
                    total += 1 if source == "1" else row[source]
                    if total > MAX_STATE_UINT:
                        raise ValueError(f"Line {n+2}: unsigned 64-bit state overflow for {slot}")
                    accumulated.append({**row,slot:total})
                state[slot] = total
                rows = accumulated
            elif op == "transactions":
                parsed = []
                mainnet_heights = {a["block_hash"]: a["height"] for a in anchors
                                   if a["network"] == "mainnet" and a["kind"] in ("retained", "gateway")}
                for r in rows:
                    raw = bytes.fromhex(r["raw"])
                    block_hash = bitcoin.display_hash(bitcoin.hash256(raw[:80]))
                    block = verified_block if verified_block is not None else bitcoin.parse_block(raw, selected_mainnet_height=mainnet_heights.get(block_hash))
                    checks.append({"block_hash":block.header["block_hash"], **block.checks})
                    metrics["blocks_decoded"] += 1
                    parsed.extend(framed_rows(block))
                rows = source_positions(parsed) if track_positions else parsed
            elif op == "block_fields":
                rows = [block_fields(r) for r in rows]
                metrics["header_reads"] += len(rows)
            elif op == "headers":
                rows = [bitcoin.header_row(bytes.fromhex(r["raw"])) for r in rows]
                if track_positions:
                    rows = source_positions(rows)
                metrics["header_reads"] += len(rows)
            elif op in VIEWS:
                rows = [child for r in rows for child in r[VIEWS[op]]]
                if track_positions:
                    rows = source_positions(rows)
            elif op == "tapscripts":
                rows = [r for r in rows if r["script_candidate"]]
            elif op == "match":
                pattern = compile_pattern(args)
                hits = []
                for row in rows:
                    script = bytes.fromhex(row["data"])
                    for start,end in matches(script,pattern):
                        budgets["match_bytes"][n] += end-start
                        if budgets["match_bytes"][n] > 4_000_000:
                            raise ValueError("Matched bytes exceed output budget")
                        hit = {k: row[k] for k in MATCH if k not in ("offset","length","span")}
                        hits.append({**hit,"offset":row["data_offset"]+start,"length":end-start,
                                     "span":script[start:end].hex()})
                        if len(hits) > MAX_ROWS:
                            raise ValueError("Match count exceeds bounded row budget")
                rows = source_positions(hits) if track_positions else hits
            elif op == "tokens":
                found = []
                for row in rows:
                    coords = {k:row[k] for k in MATCH if k not in ("offset","length","span")}
                    for i,(opcode,data,start,end) in enumerate(tokens(bytes.fromhex(row["span"]))):
                        if len(found) >= MAX_ROWS:
                            raise ValueError("Token count exceeds bounded row budget")
                        found.append({**coords,"offset":row["offset"]+start,"length":end-start,
                                      "token_index":i,"opcode":opcode,"is_push":data is not None,
                                      "data":(data or b"").hex()})
                rows = source_positions(found) if track_positions else found
            elif op == "where":
                field, value = args
                expected = literal(value, schemas[n][field])
                rows = [r for r in rows if r[field] == expected]
            elif op == "select":
                # The track browser retains source coordinates independently of the projection.
                rows = [dict({k:r[k] for k in args}, **({"_position": r["_position"]} if track_positions else {}))
                        for r in rows]
            elif op == "number":
                group, start, column = args[1], int(args[3]), args[5]
                counters = {}
                numbered = []
                for row in rows:
                    key = row[group]
                    value = counters.get(key, start)
                    numbered.append({**row, column: value})
                    counters[key] = value + 1
                rows = numbered
            else:
                transformed = []
                for row_index, row in enumerate(rows):
                    raw = bytes.fromhex(row[args[0]])
                    if op == "slice":
                        off, length = map(int,args[1:3])
                        if off+length > len(raw):
                            raise ValueError("slice exceeds field bounds")
                        budgets["slice"] -= length
                        if budgets["slice"] < 0:
                            raise ValueError("Sliced fields exceed the byte budget for this run")
                        value = raw[off:off+length].hex()
                    elif op == "compactsize":
                        cursor = bitcoin.Cursor(memoryview(raw))
                        cursor.take(int(args[1]))
                        value = cursor.compact_size()
                    elif op == "uintle":
                        if len(raw) not in (1,2,4,8):
                            raise ValueError("uintle requires 1, 2, 4 or 8 bytes")
                        value = int.from_bytes(raw, "little")
                    elif op == "cbor":
                        try:
                            value = decode_cbor(raw, budget=budgets["cbor"])
                        except CBORDecodeError as exc:
                            raise ValueError(f"Line {n+2}, row {row_index+1}, field {args[0]}: {exc}") from exc
                    elif op == "utf8":
                        budgets["utf8"] -= len(raw)
                        if budgets["utf8"] < 0:
                            raise ValueError("UTF-8 fields exceed the byte budget for this run")
                        try:
                            value = raw.decode("utf-8", errors="strict")
                        except UnicodeDecodeError as exc:
                            raise ValueError(f"Line {n+2}, row {row_index+1}: invalid UTF-8 in {args[0]} "
                                             f"at byte offset {exc.start} ({exc.reason})") from exc
                    else:
                        value = bitcoin.display_hash(bitcoin.hash256(raw))
                    transformed.append({**row,args[-1]:value})
                rows = transformed
            budgets["stage_rows"][n] += len(rows)
            if budgets["stage_rows"][n] > MAX_ROWS:
                raise ValueError("Output exceeds bounded row budget")
        return rows
