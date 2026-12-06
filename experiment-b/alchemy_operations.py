"""Reusable Alchemy conversions, stateful selectors and transaction projections."""
import base64
import hashlib
import json
import operator
import re
from dataclasses import dataclass

import alchemy_allocation
import alchemy_fields
import alchemy_ledger
import alchemy_structure
import script_flow

CODECS = {
    ("encode", "utf8"): ("text", "bytes"), ("decode", "utf8"): ("bytes", "text"),
    ("encode", "hex"): ("bytes", "text"), ("decode", "hex"): ("text", "bytes"),
    ("encode", "base64"): ("bytes", "text"), ("decode", "base64"): ("text", "bytes"),
}


def convert(value, action, codec):
    if codec == "utf8":
        return value.encode().hex() if action == "encode" else bytes.fromhex(value).decode("utf-8")
    if codec == "hex":
        if not re.fullmatch(r"(?:[a-fA-F0-9]{2})*", value):
            raise ValueError("Expected complete hex bytes")
        return value.lower()
    if action == "encode":
        return base64.b64encode(bytes.fromhex(value)).decode("ascii")
    raw = base64.b64decode(value, validate=True)
    if base64.b64encode(raw).decode() != value:
        raise ValueError("Expected canonical Base64")
    return raw.hex()


def converted(rows, action, codec, budget):
    result = []
    for row in rows:
        try:
            value = convert(row["value"], action, codec)
        except (ValueError, UnicodeError) as exc:
            raise ValueError(f"Cannot {action} {codec} at block {row.get('height', '?')}: {exc}") from exc
        budget["codec"] = budget.get("codec", 64_000_000) - len(value)
        if budget["codec"] < 0:
            raise ValueError("Conversion budget exceeded. Select fewer blocks")
        result.append(dict(row, value=value))
    return result


def next_number(keyed, key, direction, first=None):
    """Checkpoint the count consumed, independently of the starting value."""
    if direction not in ("up", "down"):
        raise ValueError("Choose up or down for a sequence")
    if key not in keyed.values:
        keyed.load([key])
    if first is None:
        first = 0 if direction == "up" else -1
    count = keyed.values.get(key)
    if count is None:
        count = 0
    if type(first) is not int or not -(2**63) <= first < 2**63 or type(count) is not int or count < 0:
        raise ValueError("Invalid sequence checkpoint or first number")
    value = first + (count if direction == "up" else -count)
    if not -(2**63) <= value < 2**63:
        raise ValueError("Invalid sequence checkpoint or exhausted counter")
    keyed.put(key, count + 1)
    return value


def tally(rows, keyed, name, step):
    """Namespace by step so branches can count independently across checkpoints."""
    pairs = []
    for row in rows:
        if name in row["_fields"]:
            digest = hashlib.sha256(alchemy_ledger.compact(row["_fields"][name]).encode()).hexdigest()
            pairs.append((f"tally/{step}/{digest}", row))
    keyed.load(key for key, _ in pairs)
    result = []
    for key, row in pairs:
        count = (keyed.values.get(key) or 0) + 1
        if count >= 2**64:
            raise ValueError("Running count overflow")
        keyed.put(key, count)
        result.append(dict(row, value=count))
    return result


@dataclass(frozen=True)
class Record:
    kinds: dict


MEMORY_KINDS = dict(memory_found="bool", memory_applied="bool", memory_before="uint",
                    memory_after="uint", memory_status="text")
COMPARISONS = {name: getattr(operator, name) for name in ("eq", "ne", "gt", "ge", "lt", "le")}


@dataclass(frozen=True)
class MemoryRule:
    store: str
    action: str
    keys: tuple
    value: str
    condition: tuple = ()


def memory_rule(args, kinds, parse_literal):
    if len(args) not in (4, 8):
        raise ValueError("Use memory <store> <lookup|first|put|add|subtract> <keys> <value|-> [if field comparison literal]")
    store, action, names, value, *condition = args
    keys = tuple(names.split(","))
    if not re.fullmatch(r"[a-z][a-z0-9_]{0,47}", store) or action not in ("lookup", "first", "put", "add", "subtract"):
        raise ValueError("Choose a lowercase memory name and a supported action")
    if not 1 <= len(keys) <= 4 or len(set(keys)) != len(keys) or any(k not in kinds or k in MEMORY_KINDS for k in keys):
        raise ValueError("Choose one to four distinct source fields as memory keys")
    if action == "lookup":
        if value != "-":
            raise ValueError("Use - as the value for a memory lookup")
    elif kinds.get(value) not in ("uint", "int", "text"):
        raise ValueError("Choose an integer field or decimal integer text for the memory value")
    if condition:
        marker, name, op, literal = condition
        if marker != "if" or name not in kinds or op not in COMPARISONS:
            raise ValueError("Choose a source field and comparison for the memory condition")
        comparison = {"ne":"eq", "gt":"ge", "lt":"le"}.get(op, op)
        condition = (name, op, parse_literal(kinds[name], comparison, literal))
    return MemoryRule(store, action, keys, value, tuple(condition))


def bind_memory(stores, path, rule, kinds):
    """Bind key slots by type and position, even for lookups before the first write."""
    signature = tuple(kinds[name] for name in rule.keys)
    if rule.store not in stores:
        stores[rule.store] = (path, signature, {}, None)
    source, expected, positions, writer = stores[rule.store]
    if source != path:
        raise ValueError("Use one source per memory store. Put conditions on adjacent memory steps")
    if signature != expected:
        raise ValueError("Memory keys must match in count and type at each position")
    for pos, name in enumerate(rule.keys):
        if positions.setdefault(name, pos) != pos:
            raise ValueError("Keep shared memory key fields in the same order")
    if rule.action != "lookup":
        if writer is not None and writer != rule.keys:
            raise ValueError("Use the same ordered key fields for writes. Only lookups may use aliases")
        stores[rule.store] = (source, expected, positions, rule.keys)


def _memory_change(rule, fields, found, before):
    if rule.condition:
        name, op, literal = rule.condition
        if fields.get(name) is None or not COMPARISONS[op](fields[name], literal):
            return "skipped", before
    if rule.action == "lookup":
        return ("found" if found else "missing"), before
    if rule.action == "first" and found:
        return "exists", before
    value = fields.get(rule.value)
    if isinstance(value, str) and re.fullmatch(r"0|[1-9][0-9]{0,19}", value):
        value = int(value)
    if type(value) is not int or not 0 <= value < 2**64:
        return "invalid_value", before
    if rule.action == "add":
        if before + value >= 2**64:
            return "overflow", before
        value += before
    elif rule.action == "subtract":
        if not found or before < value:
            return "insufficient", before
        value = before - value
    return ("updated" if found else "inserted"), value


def memory_rows(rows, keyed, program, budget, reader_format):
    """Evaluate adjacent rules per source row, never crediting a later row early."""
    if len(rows) * len(program) > min(budget["work"], 150000):
        raise ValueError("Memory exceeds the intermediate row budget")
    outputs = [[] for _ in program]
    # Group keys before evaluating to use the checkpoint's bulk lookup path.
    # Aliases select different source columns. Only the ordered values enter
    # the digest, keeping earlier checkpoints and same-key recipes compatible.
    keys = {}
    for _, rule in program:
        store, names = rule.store, rule.keys
        if (store, names) in keys:
            continue
        batch = []
        for row in rows:
            parts = [row["_fields"].get(k) for k in names]
            key = None
            if None not in parts:
                raw = alchemy_ledger.compact(parts).encode()
                budget["memory_keys"] = budget.get("memory_keys", 64_000_000) - len(raw)
                if budget["memory_keys"] < 0:
                    raise ValueError("Memory key budget exceeded")
                key = f"memory/{store}/" + hashlib.sha256(raw).hexdigest()
            batch.append(key)
        keys[store, names] = batch
    keyed.load(k for batch in keys.values() for k in batch if k is not None)
    jobs = [(output, parent, rule, keys[rule.store, rule.keys])
            for output, (parent, rule) in zip(outputs, program)]

    for index, row in enumerate(rows):
        # Preserve extra reader metadata and structured fields (e.g. ranges).
        if row["value"] is None:
            original = dict(_alchemy_reader=reader_format, **row["_fields"])
        else:
            original = json.loads(row["value"])
        for output, parent, rule, batch in jobs:
            fields = row["_fields"] if parent is None else outputs[parent][-1]["_fields"]
            key = batch[index]
            prior = keyed.values.get(key)
            if prior is not None and (type(prior) is not int or not 0 <= prior < 2**64):
                raise ValueError("Invalid memory checkpoint")
            found, before = prior is not None, prior or 0
            status, after = ("missing_key", before) if key is None else _memory_change(rule, fields, found, before)
            applied = status in ("inserted", "updated")
            if applied:
                keyed.put(key, after)
            result = dict(memory_status=status, memory_found=found, memory_applied=applied,
                          memory_before=before, memory_after=after)
            visible = {k:str(v) if type(v) is int and abs(v) >= 2**53 else v
                       for k,v in {**original, **result}.items()}
            value = alchemy_ledger.compact(visible)
            budget["records"] = budget.get("records", 64_000_000) - len(value)
            if budget["records"] < 0:
                raise ValueError("Memory result budget exceeded")
            output.append(dict(row, _fields={**fields, **result}, value=value))
    return outputs


TX = dict(tx_index="uint", txid="hash256", event="text")
READERS = {
    "omni": dict(TX, output_index="uint", carrier="text", payload="bytes",
                 version="uint", message_id="uint", property_id="uint", amount="uint"),
    "references": dict(TX, source_id="text", content_type="text", input_index="uint", script_offset="uint"),
}
PREVOUT = dict(TX, input_index="uint", previous_txid="hash256", previous_vout="uint",
               previous_height="uint", value_sats="uint", script_pubkey="bytes", outpoint="text")


def schema(op, mode):
    if op == "resolve":
        if mode in READERS:
            return READERS[mode]
        import alchemy_protocols
        return alchemy_protocols.MODES.get(mode)
    if mode == "prevouts":
        return PREVOUT
    if mode == "inscriptions":
        import alchemy_ord
        return alchemy_ord.MODES[mode]
    import alchemy_brc20
    return alchemy_brc20.MODES.get(mode)


def omni(block):
    """Omni Class C. Combine marker-prefixed first pushes in output order."""
    parts = {}
    for out in block.outputs:
        if not out["script_pubkey"].startswith("6a"):
            continue
        try:
            tokens = script_flow.tokens(bytes.fromhex(out["script_pubkey"])[1:])
            _, data, _, _ = next(tokens)
            if not data or not data.startswith(b"omni"):
                continue
            for _ in tokens:
                pass
        except (StopIteration, ValueError):
            continue
        _, payload = parts.setdefault(out["tx_index"], (out["output_index"], bytearray()))
        payload.extend(data[4:])
    for index, (position, payload) in parts.items():
        if len(payload) < 4:
            continue
        record = dict(tx_index=index, txid=block.transactions[index]["txid"], output_index=position,
                      event="message", carrier="Class C", payload=payload.hex(),
                      version=int.from_bytes(payload[:2], "big"), message_id=int.from_bytes(payload[2:4], "big"))
        if payload[:4] == bytes(4) and len(payload) == 16:
            record.update(event="simple_send", property_id=int.from_bytes(payload[4:8], "big"),
                          amount=int.from_bytes(payload[8:], "big"))
        yield record


def references(raw, height, block, budget):
    config = dict(name="Recursive reference", start=[{"op":0},{"op":99},{"push":"6f7264"}],
                  end=104, separator="", fields=[dict(tag="01", name="content_type", type="utf8")])
    token = base64.urlsafe_b64encode(alchemy_ledger.compact(config).encode()).decode().rstrip("=")
    reader = alchemy_structure.compile_reader(token)
    rows = alchemy_fields.extract(raw, height, "decoded_witness_script", block)
    for row in alchemy_structure.read_rows(rows, reader, budget):
        fields = row["_fields"]
        body = bytes.fromhex(fields.get("body", ""))
        match = re.fullmatch(rb"/content/([0-9a-f]{64}i(?:0|[1-9][0-9]{0,9}))", body)
        if match and int(match[1][65:]) < 2**32:
            yield dict(tx_index=row["tx_index"], txid=row["txid"], event="recursive_reference",
                       input_index=row["input_index"], script_offset=fields["script_offset"],
                       source_id=match[1].decode(), content_type=fields.get("content_type",""))


def previous(spends):
    for row in spends:
        fields = row["_fields"]
        yield dict(event="spent", tx_index=row["tx_index"], txid=row["txid"], input_index=row["input_index"],
                   previous_txid=fields["txid"], previous_vout=fields["vout"], previous_height=fields["height"],
                   value_sats=fields["value_sats"], script_pubkey=fields["script_pubkey"], outpoint=fields["outpoint"])


ALLOCATION_KINDS = dict(event="text", total="uint", destination="uint", source_offset="uint",
                        offset="uint", length="uint", source_step="int")


def allocation_config(args):
    if len(args) != 4 or not re.fullmatch(r"(?:0|[1-9][0-9]{0,19})(?:,(?:0|[1-9][0-9]{0,19})){0,31}", args[0]):
        raise ValueError("Distribute requires 1 to 32 comma-separated capacities and three direction choices")
    sizes = tuple(map(int, args[0].split(",")))
    if sum(sizes) >= 2**64:
        raise ValueError("Total capacity exceeds the unsigned 64-bit limit")
    return sizes, alchemy_allocation.validate(args[1:])


def distribute(rows, budget, capacities, policy):
    result = []
    for row in rows:
        total = row["value"]
        if type(total) is not int or not 0 <= total < 2**64:
            raise ValueError("Distribute needs an unsigned 64-bit count")
        if not total:
            continue
        # Fill up to each capacity. Keep the original destination numbers
        # even when some are empty or we fill from the other end.
        sizes = list(capacities)
        remaining = total
        order = range(len(sizes))
        for i in order if policy[1] == "first" else reversed(order):
            sizes[i] = min(remaining, sizes[i])
            remaining -= sizes[i]
        for _, source, dest, offset, length, step in alchemy_allocation.allocate(total, sizes, [(0,total)], policy):
            fields = dict(event="remainder" if dest is None else "allocation", total=total,
                          source_offset=source, offset=offset, length=length, source_step=step)
            if dest is not None:
                fields["destination"] = dest
            if len(result) >= min(150000, budget["work"]):
                raise ValueError("Distribute exceeds the intermediate row budget")
            value = record_json("allocation", fields, budget)
            result.append(dict(row, value=value, _fields=fields))
    return result


def record_json(mode, fields, budget):
    visible = {k: str(v) if type(v) is int and abs(v) >= 2**53 else v for k,v in fields.items()}
    value = alchemy_ledger.compact(dict(_alchemy_operation=mode, **visible))
    budget["records"] = budget.get("records", 64_000_000) - len(value)
    if budget["records"] < 0:
        raise ValueError("Reader budget exceeded. Select fewer blocks")
    return value


def records(mode, items, block, height, budget):
    rows = []
    for fields in items:
        tx = block.transactions[fields["tx_index"]]
        value = record_json(mode, fields, budget)
        if len(rows) >= 150000:
            raise ValueError("Reader budget exceeded. Select fewer blocks")
        coords = {k:fields[k] for k in ("input_index","output_index") if k in fields}
        rows.append(dict(tx_index=tx["tx_index"], txid=tx["txid"], coinbase=tx["coinbase"],
                         height=height, value=value, _fields=fields, **coords))
    return rows


def previous_amounts(block, height, keyed):
    """Minimal outpoint -> value projection for position-only trackers.

    The source is a verified block. Earlier outputs in this same block are
    visible to later transactions. Reusing an outpoint at a historical BIP30
    duplicate overwrites the old coin, as in the complete ledger.
    """
    from collections import defaultdict
    inputs, outputs = defaultdict(list), defaultdict(list)
    for row in block.inputs:
        if row["tx_index"]:
            point = row["prev_txid"] + ":" + str(row["prev_vout"])
            inputs[row["tx_index"]].append((row["input_index"], point))
    for row in block.outputs:
        if height and not row["script_pubkey"].startswith("6a") and len(row["script_pubkey"]) <= 20000:
            outputs[row["tx_index"]].append(row)
    keyed.load("amount/"+point for group in inputs.values() for _, point in group)
    funding = {}
    for tx in block.transactions:
        index = tx["tx_index"]
        for vin, point in inputs[index]:
            amount = keyed.values.get("amount/"+point)
            if amount is None:
                raise ValueError(f"Missing or spent funding output {point} at height {height}")
            funding[index,vin] = dict(value_sats=amount, outpoint=point)
            keyed.put("amount/"+point, None)
        for out in outputs[index]:
            keyed.put("amount/"+tx["txid"]+":"+str(out["output_index"]), out["value_sats"])
    return funding


def mark_config(args):
    import alchemy_colour
    if (len(args) != 5 or not re.fullmatch("[0-9a-f]{64}", args[0]) or
            not re.fullmatch("[a-z][a-z0-9_]{0,47}", args[4]) or
            any(not re.fullmatch(r"0|[1-9][0-9]{0,15}", v) for v in args[1:3]) or
            not re.fullmatch(r"[*]|[1-9][0-9]{0,15}", args[3])):
        raise ValueError("Mark requires a transaction ID, output index, start offset, length or *, and label")
    config = dict(txid=args[0],vout=int(args[1]),start=int(args[2]),
                  length=None if args[3]=="*" else int(args[3]), label=args[4])
    alchemy_colour.validate(config)
    return config


POSITION_NAMES = dict(inscription_id="position_id", inscription_number="number", curse="reason",
                      cursed="flagged", vindicated="accepted_after_cutoff", reinscription="repeated")


def position_config(token):
    import alchemy_ord
    if not re.fullmatch("[a-zA-Z0-9_-]{1,4096}", token):
        raise ValueError("Invalid position rule encoding")
    try:
        config = json.loads(base64.urlsafe_b64decode(token + "=" * (-len(token)%4)))
    except (ValueError, RecursionError) as exc:
        raise ValueError("Invalid position rule data") from exc
    if not isinstance(config, dict):
        raise ValueError("Choose position rules")
    names = config.pop("names", {})
    if not isinstance(names, dict) or any(key not in POSITION_NAMES or value != POSITION_NAMES[key]
                                         for key, value in names.items()):
        raise ValueError("Invalid position field names")
    config = alchemy_ord.rules(config)
    identity = hashlib.sha256(json.dumps([config,names], sort_keys=True).encode()).hexdigest()
    kinds = dict(alchemy_ord.MODES["inscriptions"], sequence_number="int")
    if "parent_tag" in config:
        kinds.update(alchemy_ord.PARENT_KINDS)
    return dict(id=identity, rules=config, names=names), {names.get(k,k):v for k,v in kinds.items()}


CLAIM_KINDS = dict(registered_id="text", target_count="uint", parent_matches="bool",
                   within_target="bool", claim_status="text", claim_valid="bool", claim_winner_id="text")


def claim_config(token, position, kinds):
    """A numeric registration names a block. A child names an item in that block."""
    if not re.fullmatch("[A-Za-z0-9_-]{1,4096}", token):
        raise ValueError("Invalid linked claim rules")
    try:
        raw = base64.urlsafe_b64decode(token + "=" * (-len(token) % 4))
        config = json.loads(raw.decode("utf8"))
    except (ValueError, RecursionError) as exc:
        raise ValueError("Invalid linked claim rules") from exc
    fields = {"registry_pattern", "claim_pattern", "registry_key", "item_key", "media", "start"}
    if (not isinstance(config, dict) or set(config) != fields or
            not all(isinstance(config[k], str) for k in fields - {"start"})):
        raise ValueError("Choose registration and child patterns, keys, media and starting height")
    rules = position["rules"]
    start = config["start"]
    if ("parent_tag" not in rules or type(start) is not int or
            not max(rules["start"], rules.get("number_from", 0)) <= start <= 2147483647):
        raise ValueError("Verify parent links and begin recording positions before checking claims")
    root, item = config["registry_key"], config["item_key"]
    if root == item or {root, item}.intersection(kinds.keys() | CLAIM_KINDS.keys() | MEMORY_KINDS.keys()):
        raise ValueError("Choose two distinct, unused numeric capture names")

    def pattern(name, expected):
        schema = dict(kinds)
        rule = alchemy_structure._body_rule(dict(pattern=config[name], media=config["media"],
                media_field="content_type", max_height="", charset="bytes"), schema)
        if schema.keys() - kinds.keys() != expected or any(schema[key] != "uint" for key in expected):
            raise ValueError("Use one decimal for registration and both decimals for a claim")
        return rule

    digest = hashlib.sha256(json.dumps([position["id"], config], sort_keys=True).encode()).hexdigest()
    return dict(id=digest, position=position["id"], start=start, root=root, item=item,
                identity=position["names"].get("inscription_id", "inscription_id"),
                registry=pattern("registry_pattern", {root}),
                claim=pattern("claim_pattern", {root, item})), {**kinds, **CLAIM_KINDS, root:"uint", item:"uint"}


def linked_claims(rows, config, block, height, keyed):
    """Join claims to earlier registrations, target counts and verified spends.

    Numbering settles fees at the end of the block. Registration priority is
    instead physical transaction order and the envelope ordinal within it.
    """
    prefix = "links/" + config["id"] + "/"
    cursor = prefix + "through"
    keyed.load([cursor])
    if height and keyed.values.get(cursor) != height-1:
        raise ValueError(f"Insufficient claim history through height {height-1}")
    keyed.put(cursor, height)
    keyed.put("tx_count/" + str(height), len(block.transactions))
    if height < config["start"]:
        return []
    return _claim_decisions(rows, config, height, keyed)


def _claim_decisions(rows, config, height, keyed):
    """Evaluate one ordered batch against supplied counts and registration evidence."""
    prefix = "links/" + config["id"] + "/"
    selected, keys = [], set()
    for row in rows:
        body = bytes.fromhex(row["body"])
        for role in ("registry", "claim"):
            captures = {"content_type":row["content_type"]}
            if not alchemy_structure._match_body(config[role], body, captures, height):
                continue
            target = captures[config["root"]]
            registration = prefix + "registered/" + str(target)
            winner = None
            if target <= height:
                keys.add(registration)
            if role == "claim":
                winner = prefix + "winner/" + str(target) + "/" + str(captures[config["item"]])
                if target <= height:
                    keys.update((winner, "tx_count/" + str(target)))
            identity = row[config["identity"]]
            ordinal = int(identity.rsplit("i", 1)[1])
            selected.append(((row["tx_index"], ordinal), row, identity, captures, target, registration, winner))
            break

    keyed.load(sorted(keys))
    result = []
    for _, row, identity, captures, target, registration, winner in sorted(selected, key=lambda event:event[0]):
        registered = keyed.values.get(registration)
        if winner is None:
            if target <= height and registered is None:
                keyed.put(registration, identity)
            continue
        previous = keyed.values.get(winner)
        count = keyed.values.get("tx_count/" + str(target)) if target <= height else None
        if target <= height and (type(count) is not int or count < 1):
            raise ValueError(f"Missing target transaction count at height {target}")
        within = count is not None and captures[config["item"]] < count
        matches = registered is not None and registered in json.loads(row["verified_parents"])
        if target > height:
            status = "future_target"
        elif registered is None:
            status = "missing_registration"
        elif not within:
            status = "outside_target"
        elif not matches:
            status = "parent_mismatch"
        elif previous is not None:
            status = "duplicate"
        else:
            status = "accepted"
            previous = identity
            keyed.put(winner, identity)
        if count is not None:
            captures["target_count"] = count
        result.append(dict(row, **captures, registered_id=registered or "", within_target=within,
                           parent_matches=matches, claim_valid=status == "accepted",
                           claim_status=status, claim_winner_id=previous or ""))
    return result


def position_rows(config, block, height, keyed, funding, budget):
    import alchemy_ord
    # Branches with identical rules share one transition. Independent rules
    # must never share counters or occupied positions.
    prefix = "positions/" + config["id"] + "/"
    def lookup(keys):
        keyed.load(prefix+k for k in keys)
        return {k:keyed.values.get(prefix+k) for k in keys}
    state = alchemy_ledger.KeyedState(lookup)
    items = alchemy_ord.transition(block, height, state, {"inscriptions"}, budget,
                                   funding=funding, ruleset=config["rules"])["inscriptions"]
    for key, value in state.changes.items():
        keyed.put(prefix+key, value)
    names = config["names"]
    if not names:
        return items
    return [dict({names.get(k,k):v for k,v in row.items()}, event="mark") for row in items]


def project(steps, raw, block, height, keyed, budget, ledger):
    selected = {args[0] for op,args,_ in steps if op in ("track", "resolve")}
    result = {}
    tracking = selected.intersection(("brc20_events","brc20_balances"))
    funding = None
    colours = {args["label"]:args for op,args,_ in steps if op == "propagate"}
    positions = {args["id"]:args for op,args,_ in steps if op == "number_positions"}
    if (tracking or colours or positions or "inscriptions" in selected) and "spends" in ledger:
        funding = {(row["tx_index"],row["input_index"]):row["_fields"] for row in ledger["spends"]}
    if positions:
        if funding is None:
            funding = previous_amounts(block, height, keyed)
        for key, config in positions.items():
            result["positions",key] = position_rows(config, block, height, keyed, funding, budget)
    # Repeated branches share both the registration transition and results.
    claims = {args["id"]:args for op,args,_ in steps if op == "link_claims"}
    for key, config in claims.items():
        source = result["positions",config["position"]]
        result["claims",key] = linked_claims(source, config, block, height, keyed)
    if colours:
        import alchemy_colour
        if funding is None:
            funding = previous_amounts(block, height, keyed)
        for name,config in colours.items():
            result["colour",name] = alchemy_colour.transition(block, height, keyed, config["seed"], funding, policy=config["policy"])
    if "inscriptions" in selected:
        import alchemy_ord
        selected.remove("inscriptions")
        if funding is None:
            funding = previous_amounts(block, height, keyed)
        result.update(alchemy_ord.transition(block, height, keyed, {"inscriptions"}, budget, funding=funding))
    if tracking:
        import alchemy_brc20
        result.update(alchemy_brc20.transition(block, height, keyed, tracking, budget, funding=funding))
    for mode in selected - tracking:
        if mode == "prevouts":
            result[mode] = previous(ledger["spends"])
        elif mode == "references":
            result[mode] = references(raw, height, block, budget)
        elif mode == "omni":
            result[mode] = omni(block)
        else:
            import alchemy_protocols
            result[mode] = alchemy_protocols.resolve(block, height, mode)
    return {mode:records(mode[0] if isinstance(mode,tuple) else mode, items, block, height, budget)
            for mode,items in result.items()}
