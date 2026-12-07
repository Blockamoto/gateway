"""Reusable Alchemy conversions, stateful selectors and allocation."""
import base64
import hashlib
import json
import operator
import re
from dataclasses import dataclass

import alchemy_allocation
import alchemy_state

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
            digest = hashlib.sha256(alchemy_state.compact(row["_fields"][name]).encode()).hexdigest()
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
                raw = alchemy_state.compact(parts).encode()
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
            value = alchemy_state.compact(visible)
            budget["records"] = budget.get("records", 64_000_000) - len(value)
            if budget["records"] < 0:
                raise ValueError("Memory result budget exceeded")
            output.append(dict(row, _fields={**fields, **result}, value=value))
    return outputs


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
    last_position, occurrence = None, 0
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
        # Keep fragments at one Bitcoin position distinct even if several
        # source rows share that position. Assign before any downstream filter.
        position = tuple(row.get(k) for k in ("tx_index", "input_index", "output_index",
                                               "item_index", "token_index"))
        if position != last_position:
            last_position, occurrence = position, 0
        for _, source, dest, offset, length, step in alchemy_allocation.allocate(total, sizes, [(0,total)], policy):
            fields = dict(event="remainder" if dest is None else "allocation", total=total,
                          source_offset=source, offset=offset, length=length, source_step=step)
            if dest is not None:
                fields["destination"] = dest
            if len(result) >= min(150000, budget["work"]):
                raise ValueError("Distribute exceeds the intermediate row budget")
            value = record_json("allocation", fields, budget)
            result.append(dict(row, value=value, _fields=fields, occurrence_index=occurrence))
            occurrence += 1
    return result


def record_json(mode, fields, budget):
    visible = {k: str(v) if type(v) is int and abs(v) >= 2**53 else v for k,v in fields.items()}
    value = alchemy_state.compact(dict(_alchemy_operation=mode, **visible))
    budget["records"] = budget.get("records", 64_000_000) - len(value)
    if budget["records"] < 0:
        raise ValueError("Reader budget exceeded. Select fewer blocks")
    return value
