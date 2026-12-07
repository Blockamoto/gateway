"""Typed Alchemy steps over an already verified Bitcoin block.

An ordinary bottle is a projection at the current level. Stateful bottles
emit the running snapshot for this height and use the Workbench checkpoint.
"""
from dataclasses import dataclass
import re
import json

import alchemy_fields
import alchemy_structure
import alchemy_parse
import alchemy_allocation
import alchemy_ledger
import alchemy_operations as operations
import bitcoin

SCHEMA = {
    "bottle": "text", "value": "scalar", "group": "text", "height": "uint",
    "block_hash": "hash256", "tx_index": "uint?", "txid": "hash256?",
    "input_index": "uint?", "output_index": "uint?", "item_index": "uint?",
    "token_index": "uint?", "from_height": "uint",
}
MAX_UINT = 2**64 - 1
NAME = re.compile(r"[a-z][a-z0-9_]{0,47}")
ANCESTORS = {"block": (), "tx": ("block",), "input": ("tx", "block"),
             "output": ("tx", "block"), "witness": ("input", "tx", "block")}
ORDINAL = {"tx": "tx_index", "input": "input_index", "output": "output_index",
           "witness": "item_index", "token": "token_index"}
NUMERIC = ("uint", "int")
REDUCE = ("sum", "count", "min", "max")


def accepts(lines):
    return lines[0] == ["blocks"] and any(line[0] == "ingredient" for line in lines)


@dataclass(frozen=True)
class Stream:
    level: str
    kind: str
    field: str
    btc: bool = False
    structure: object = None

    def whole_instruction(self):
        return (self.level == "token" and self.kind == "text" and not self.structure and self.field in
                ("decoded_input_script", "decoded_output_script", "decoded_witness_script"))

    def parents(self):
        if self.level == "token" and self.field.startswith("saved_"):
            # The serialized token carries its own input/output coordinates.
            # Only tx and block are common to all script families.
            return ("tx", "block")
        if self.level == "token":
            parent = alchemy_fields.field_parent(self.field)
            return (parent, *ANCESTORS[parent])
        return ANCESTORS[self.level]


def predicate(stream, args):
    if len(args) != 2:
        raise ValueError("Use filter <origin|eq|ge|le|contains> <value>")
    op, value = args
    if op == "origin":
        if stream.level == "block" or value not in ("normal", "coinbase"):
            raise ValueError("Choose a transaction field and origin normal or coinbase")
        return op, value
    if op == "contains" and stream.kind in ("bytes", "text", "hash256"):
        if stream.kind != "text":
            if not re.fullmatch(r"(?:[a-fA-F0-9]{2})+", value):
                raise ValueError("Use complete hexadecimal bytes")
            return "contains_bytes", bytes.fromhex(value)
        return op, value
    if op != "eq" and not (op in ("le", "ge") and stream.kind in NUMERIC):
        raise ValueError("Invalid filter for this ingredient")
    if stream.kind in NUMERIC:
        if stream.btc:
            if not re.fullmatch(r"[0-9]{1,20}(?:\.[0-9]{1,8})?", value):
                raise ValueError("Use a BTC amount with at most eight decimal places")
            whole, _, fraction = value.partition(".")
            value = int(whole)*100_000_000 + int(fraction.ljust(8, "0"))
        elif re.fullmatch(r"-?[0-9]{1,30}", value):
            value = int(value)
        else:
            raise ValueError("Use an integer")
    elif stream.kind == "bool":
        if value not in ("true", "false"):
            raise ValueError("Use true or false")
        value = value == "true"
    elif stream.kind in ("bytes", "hash256"):
        if not re.fullmatch(r"(?:[0-9a-fA-F]{2})+", value) or (stream.kind == "hash256" and len(value) != 64):
            raise ValueError("Use complete hexadecimal bytes or a full hash")
        value = value.lower()
    return op, value


SAVED_TYPES = {"number":"uint", "uint":"uint", "sats":"uint", "int":"int",
               "hex":"bytes", "text":"text", "bool":"bool"}


def source_spec(lines):
    choices = [(i, line[1:]) for i, line in enumerate(lines) if line[0] == "source"]
    if not choices:
        return None
    i, args = choices[0]
    if (len(choices) != 1 or i != (2 if lines[1][0] == "state" else 1)
            or len(args) not in (5, 6)
            or not re.fullmatch("[a-z0-9][a-z0-9_-]{0,63}", args[0])
            or not re.fullmatch("[a-f0-9]{64}", args[1]) or not NAME.fullmatch(args[2])
            or args[3] not in SAVED_TYPES or args[4] not in (*ANCESTORS, "token")
            or len(args) == 6 and not re.fullmatch("[a-zA-Z_][a-zA-Z_0-9]{0,63}", args[5])):
        raise ValueError("Use one source <id> <revision> <vial> <type> <level> [column] after blocks and optional state")
    return dict(id=args[0], revision=args[1], bottle=args[2], kind=args[3], level=args[4],
                column=args[5] if len(args)==6 else "", ingredient=f"saved_{args[4]}_{args[3]}")


def source_contract(spec, producer, height=None):
    # Check the producer even for an empty, fully covered block. Sample rows
    # cannot prove which collection exists, or what its declared output is.
    if not accepts(producer):
        raise ValueError("The selected source must be an Alchemy recipe")
    steps, state = plan(producer)
    origin = state["origin"] if state else 0
    active, saved = True, {}
    for op, args, stream in steps:
        if op == "ingredient":
            active = height is None or height >= origin
        elif op == "branch":
            active = saved[args[0]]
        elif height is not None and op in ("between", "since"):
            active = active and height >= args[0] and (op == "since" or args[1] is None or height <= args[1])
        if op != "collect":
            continue
        saved[args[0]] = active
        if args[0] != spec["bottle"]:
            continue
        if not active:
            raise ValueError(f"Insufficient history: source vial outside its declared range at height {height}")
        level = stream.level if len(args)==1 else "block"
        kind = stream.kind
        if spec["column"]:
            if kind != "record" or spec["column"] not in stream.structure.kinds:
                raise ValueError("This record field is not declared by the source vial")
            kind = stream.structure.kinds[spec["column"]]
        elif kind == "record":
            kind = "text"  # serialized record
        if stream.btc:
            kind = "text"
        expected = SAVED_TYPES[spec["kind"]]
        if level != spec["level"] or not (kind == expected or
                (kind=="hash256" and expected=="bytes") or
                (kind=="int" and spec["kind"]=="number")):
            raise ValueError("The saved vial type or level differs from the recipe")
        return kind, ("interval" if args[1] else "running") if len(args)>1 else level
    raise ValueError("The selected source vial does not exist at that revision")


def plan(lines):
    spec = source_spec(lines)
    stream, origin, collected = None, None, False
    steps, slots, saved = [], [], {}
    # Intern paths so the same operation feeding several bottles executes
    # once. A branch from a named bottle inherits that bottle's exact path.
    paths, saved_paths, programs, stores = {}, {}, {}, {}
    path, parent = None, None
    keyed = False
    sat_policy = None
    seed, saved_seeds, colours = None, {}, {}
    output_steps = {"outputs", "inputs", "creation_status", "derive_address", "assign_ranges",
                    "remove_spent", "movements"}
    tracking, saved_tracking = None, {}
    for n, (op, *args) in enumerate(lines[1:], 2):
        try:
            if op == "source":
                continue
            if op == "state":
                if (n != 2 or len(args) != 2 or args[0] != "from"
                        or not re.fullmatch(r"0|[1-9][0-9]{0,9}", args[1]) or int(args[1]) > 2147483647):
                    raise ValueError("Put state from <height> immediately after blocks")
                origin = int(args[1])
                continue
            if op not in ("branch", "collect", "memory"):
                edge = (None if op == "ingredient" else (path, parent), tuple(lines[n-1]))
                path, parent = paths.setdefault(edge, len(paths)), None
            if op not in ("mark", "propagate", "collect", "branch"):
                seed = None
            if op not in output_steps and op not in ("branch", "collect"):
                tracking = None
            if op in ("ingredient", "branch"):
                if stream and not collected:
                    raise ValueError("Collect this stream before starting another")
                if len(args) != 1:
                    raise ValueError("Choose one field or named bottle")
                if op == "ingredient":
                    if spec:
                        if args[0] != spec["ingredient"]:
                            raise ValueError("Every branch must start from the pinned source vial")
                        level, kind = spec["level"], SAVED_TYPES[spec["kind"]]
                    else:
                        level, kind = alchemy_fields.field_info(args[0])
                        # Preserve an untouched source through collect/branch. No
                        # ledger runs until a tracking operation actually uses it.
                        if args[0] in ("decoded_input", "decoded_output"):
                            tracking = args[0]
                    stream = Stream(level, kind, args[0])
                else:
                    seed = saved_seeds.get(args[0])
                    tracking = saved_tracking.get(args[0])
                    stream = saved.get(args[0])
                    if not stream:
                        raise ValueError("Branch from an earlier per-block bottle")
                    path, parent = saved_paths[args[0]]
                collected = False
            elif not stream:
                raise ValueError("Choose an ingredient first")
            elif op == "collect":
                if not args or not NAME.fullmatch(args[0]) or args[0] in saved or len(saved) >= 16:
                    raise ValueError("Use up to 16 unique lowercase bottle names")
                name, *mode = args
                if not mode:
                    saved[name] = stream
                    saved_paths[name] = (path, parent)
                    if tracking is not None:
                        saved_tracking[name] = tracking
                    if seed is not None:
                        saved_seeds[name] = seed
                else:
                    if stream.kind not in NUMERIC or origin is None:
                        raise ValueError("Running bottles require state from <height> and numeric values")
                    if mode == ["running"]:
                        args = [name, 0]
                    elif (len(mode) == 2 and mode[0] == "every" and re.fullmatch(r"[1-9][0-9]{0,9}", mode[1])
                          and int(mode[1]) <= 2147483647):
                        args = [name, int(mode[1])]
                    else:
                        raise ValueError("Use collect <name> running or collect <name> every <blocks>")
                    slots.append(name)
                    saved[name] = None
                collected = True
            else:
                collected = False
                if op == "mark":
                    import alchemy_colour
                    if lines[n-2] != ["ingredient", "decoded_tx"]:
                        raise ValueError("Mark an output on complete transactions")
                    seed = operations.mark_config(args)
                    args = seed
                    stream = Stream("tx", "record", stream.field, structure=operations.Record(alchemy_colour.KINDS))
                elif op == "propagate":
                    if len(args) not in (0, 3) or seed is None or origin != 0:
                        raise ValueError("Propagate needs an unfiltered mark and state from 0")
                    policy = alchemy_allocation.validate(args or alchemy_allocation.DEFAULT)
                    args = dict(label=seed["label"], seed=seed, policy=policy)
                    if colours.setdefault(seed["label"], args) != args:
                        raise ValueError("Use different colour labels for different ranges or allocation rules")
                    if policy != alchemy_allocation.DEFAULT:
                        import alchemy_colour
                        stream = Stream("tx", "record", stream.field, structure=operations.Record(alchemy_colour.ORDERED_KINDS))
                    seed, keyed = None, True
                elif op == "allocate":
                    if stream.kind != "uint":
                        raise ValueError("Distribute requires a non-negative count")
                    args = operations.allocation_config(args)
                    stream = Stream(stream.level, "record", stream.field, structure=operations.Record(operations.ALLOCATION_KINDS))
                elif op in output_steps:
                    if op != "assign_ranges" and args:
                        raise ValueError(f"{op} takes no arguments")
                    if origin != 0:
                        raise ValueError("Tracking requires state from 0")
                    if op in ("outputs", "inputs", "creation_status"):
                        legacy = op != "creation_status" and lines[n-2] == ["ingredient", "decoded_tx"]
                        if not (legacy or (op == "inputs" and tracking == "decoded_input") or
                                (op == "creation_status" and tracking == "decoded_output")):
                            raise ValueError("Choose complete inputs for spend resolution or outputs for creation status")
                        request = alchemy_ledger.OutputPlan(inputs=op == "inputs")
                        policy = None
                    else:
                        if tracking == "decoded_output":
                            request, policy = alchemy_ledger.OutputPlan(), None
                        elif isinstance(tracking, tuple):
                            request, policy = tracking
                        else:
                            raise ValueError("This step needs an unfiltered output stream")
                        request = request.extend(op)
                        if op == "assign_ranges":
                            policy = alchemy_allocation.validate(args)
                            if sat_policy is not None and policy != sat_policy:
                                raise ValueError("Use one sat allocation rule per recipe. Compare different rules in separate recipes")
                            sat_policy = policy
                        # Fuse consecutive steps into one subscription. Preserve
                        # an intermediate result if the recipe collected it.
                        if steps[-1][0] == "ledger":
                            steps.pop()
                    tracking = None if op == "creation_status" else (request, policy)
                    keyed = True
                    op, args = "ledger", [request, *(policy or ())]
                    stream = Stream("tx", "record", stream.field, structure=operations.Record(request.kinds(policy)))
                elif op == "ledger":
                    if (origin != 0 or len(args) not in (1, 4) or args[0] not in alchemy_ledger.MODES or
                            lines[n-2] != ["ingredient", "decoded_tx"]):
                        raise ValueError("Ledger requires state from 0 and unfiltered decoded transactions")
                    if args[0] in alchemy_ledger.SAT_MODES:
                        policy = alchemy_allocation.validate(args[1:] or alchemy_allocation.DEFAULT)
                        if sat_policy is not None and policy != sat_policy:
                            raise ValueError("Use one sat allocation rule per recipe. Compare different rules in separate recipes")
                        sat_policy = policy
                    elif len(args) != 1:
                        raise ValueError("Only sat ledgers take allocation rules")
                    keyed = True
                    stream = Stream("tx", "record", stream.field, structure=alchemy_ledger.Projection)
                elif op == "number_positions":
                    if origin != 0 or len(args) != 1 or lines[n-2] != ["ingredient", "decoded_tx"]:
                        raise ValueError("Number marked positions requires complete transactions and state from 0")
                    args, kinds = operations.position_config(args[0])
                    keyed = True
                    stream = Stream("tx", "record", stream.field, structure=operations.Record(kinds))
                elif op == "link_claims":
                    if len(args) != 1 or steps[-1][0] != "number_positions":
                        raise ValueError("Link claims directly after Number marked positions")
                    args, kinds = operations.claim_config(args[0], steps[-1][1], stream.structure.kinds)
                    stream = Stream("tx", "record", stream.field, structure=operations.Record(kinds))
                elif op in ("track", "resolve"):
                    if len(args) != 1 or lines[n-2] != ["ingredient", "decoded_tx"]:
                        raise ValueError("Choose complete transactions for this reader")
                    kinds = operations.schema(op, args[0])
                    if not kinds:
                        raise ValueError("Unknown transaction reader")
                    if op == "track":
                        if origin != 0:
                            raise ValueError("Tracking spends requires state from 0")
                        keyed = True
                    stream = Stream("tx", "record", stream.field, structure=operations.Record(kinds))
                elif op == "memory":
                    if origin is None or stream.kind != "record":
                        raise ValueError("Memory requires a record and state from <height>")
                    kinds = stream.structure.kinds
                    if parent is None and operations.MEMORY_KINDS.keys() & kinds.keys() and not isinstance(stream.structure, operations.Record):
                        raise ValueError("Choose other names for reserved memory result fields")
                    def parse_literal(kind, comparison, literal):
                        return predicate(Stream(stream.level, kind, stream.field), [comparison, literal])[1]
                    rule = operations.memory_rule(args, kinds, parse_literal)
                    operations.bind_memory(stores, path, rule, kinds)
                    program = programs.setdefault(path, [])
                    node = (parent, rule)
                    if node not in program:
                        program.append(node)
                    parent = program.index(node)
                    args = (path, program, parent, getattr(stream.structure, "format", None))
                    keyed = True
                    stream = Stream(stream.level, "record", stream.field,
                                    structure=operations.Record({**kinds, **operations.MEMORY_KINDS}))
                elif op == "tally":
                    if (origin is None or len(args) != 2 or args[0] != "by" or stream.kind != "record"
                            or args[1] not in stream.structure.kinds):
                        raise ValueError("Tally by requires a record key and state from <height>")
                    keyed = True
                    args = [args[1], n]
                    stream = Stream(stream.level, "uint", stream.field)
                elif op in ("encode", "decode"):
                    codec = operations.CODECS.get((op, args[0])) if len(args) == 1 else None
                    if not codec or (codec[0] != stream.kind and not (codec[0] == "bytes" and stream.kind == "hash256")):
                        raise ValueError("Choose a compatible encoding and source type")
                    stream = Stream(stream.level, codec[1], stream.field)
                elif op == "commit":
                    if (origin is None or len(args) != 3 or args[0] != "by" or
                            stream.kind != "record" or stream.level != "token" or
                            not isinstance(stream.structure, alchemy_structure.Reader) or
                            stream.structure.kinds.get(args[1]) != "uint" or
                            not re.fullmatch(r"[0-9a-fA-F]{64}", args[2]) or
                            lines[n-2] != ["first", "by", args[1]]):
                        raise ValueError("Commit by requires the previous first-by numeric key and a 32-byte registry hash")
                    keyed = True
                    args = [args[1], args[2].lower(), n]
                    stream = Stream("block", "record", stream.field, structure=alchemy_structure.Commitment)
                elif op in ("first", "unseen"):
                    if (origin is None or len(args) != 2 or args[0] != "by" or stream.kind != "record"
                            or args[1] not in stream.structure.kinds):
                        raise ValueError("First occurrence requires a record key and state from <height>")
                    if op == "unseen":
                        stream = Stream(stream.level, "bool", stream.field)
                    keyed = True
                    args = [args[1], n]
                elif op == "between":
                    if (len(args) != 2 or any(not re.fullmatch(r"0|[1-9][0-9]{0,9}", v)
                            or int(v) > 2147483647 for v in (args[:1] if args[-1] == "*" else args))):
                        raise ValueError("Use between <first height> <last height or *>")
                    args = [int(args[0]), None if args[1] == "*" else int(args[1])]
                    if args[1] is not None and args[1] < args[0]:
                        raise ValueError("End height must be at least the start height")
                elif op == "sequence":
                    if origin is None or len(args) not in (1,2) or args[0] not in ("up","down"):
                        raise ValueError("Sequence requires state from <height>, up or down and an optional first number")
                    if len(args) == 2 and (not re.fullmatch(r"0|-?[1-9][0-9]{0,18}",args[1])
                                           or not -(2**63) <= int(args[1]) < 2**63):
                        raise ValueError("Use a signed 64-bit integer as the first number")
                    keyed = True
                    first = int(args[1]) if len(args) == 2 else None
                    args = [f"sequence/{n}", args[0], first]
                    stream = Stream(stream.level, "uint" if args[1] == "up" and first is None else "int", stream.field)
                elif op == "since":
                    if (len(args) != 1 or not re.fullmatch(r"0|[1-9][0-9]{0,9}", args[0])
                            or int(args[0]) > 2147483647):
                        raise ValueError("Choose a nonnegative starting block height")
                    args = [int(args[0])]
                elif op == "parse":
                    if len(args) != 2:
                        raise ValueError("Use parse json or parse cbor followed by a field definition")
                    reader = alchemy_parse.compile_reader(args[0], args[1], stream.kind)
                    args = [reader]
                    stream = Stream(stream.level, "record", stream.field, structure=reader)
                elif op == "opcodes":
                    if len(args) != 1 or not stream.whole_instruction():
                        raise ValueError("Use opcodes <all|comma-separated bytes> on whole script instructions")
                    if args[0] == "all":
                        args = None
                    else:
                        choices = args[0].split(",")
                        if len(choices) > 256 or any(not re.fullmatch(r"0|[1-9][0-9]{0,2}", value)
                                                     or int(value) > 255 for value in choices):
                            raise ValueError("Choose comma-separated decimal opcodes from 0 to 255")
                        args = frozenset(map(int, choices))
                        if len(args) != len(choices):
                            raise ValueError("Choose each opcode only once")
                elif op == "instruction":
                    if len(args) != 1 or not stream.whole_instruction():
                        raise ValueError("Choose a field from whole script instructions")
                    field = alchemy_fields.field_parent(stream.field) + "_" + args[0]
                    level, kind = alchemy_fields.field_info(field)
                    if level != "token":
                        raise ValueError("Choose a script instruction field")
                    stream = Stream(level, kind, field)
                elif op == "structure":
                    if (len(args) != 1 or stream.field != "decoded_witness_script"
                            or stream.level != "token" or stream.kind != "text" or stream.structure):
                        raise ValueError("Read structure requires witness script candidate tokens")
                    reader = alchemy_structure.compile_reader(args[0])
                    args = [reader]
                    stream = Stream(stream.level, "record", stream.field, structure=reader)
                elif op == "field":
                    if (len(args) != 1 or stream.kind != "record"
                            or args[0] not in stream.structure.kinds):
                        raise ValueError("Choose a field of this structure")
                    stream = Stream(stream.level, stream.structure.kinds[args[0]], stream.field,
                                    structure=stream.structure)
                elif op in REDUCE:
                    if len(args) != 2 or args[0] != "by" or args[1] not in stream.parents():
                        raise ValueError("Group by an enclosing Bitcoin level")
                    if op != "count" and stream.kind not in NUMERIC:
                        raise ValueError("Choose a numeric field for this operation")
                    stream = Stream(args[1], "uint" if op == "count" else stream.kind,
                                    stream.field, stream.btc and op != "count")
                elif op == "filter":
                    if len(args) == 3 and args[0] == "opcode" and stream.whole_instruction():
                        _, test, target = args
                        if test not in ("eq", "ne") or not re.fullmatch(r"[0-9]{1,3}", target) or int(target) > 255:
                            raise ValueError("Use filter opcode <eq|ne> with an opcode from 0 to 255")
                        op, args = "filter_opcode", (test, int(target))
                    elif len(args) == 3 and stream.kind == "record":
                        key, test, target = args
                        if key not in stream.structure.kinds or test == "origin":
                            raise ValueError("Choose an available record field and comparison")
                        child = Stream(stream.level, stream.structure.kinds[key], stream.field)
                        op, args = "filter_field", (key, *predicate(child, [test, target]))
                    else:
                        args = predicate(stream, args)
                elif op == "slice" and stream.kind == "bytes":
                    if (len(args) != 2 or not all(re.fullmatch(r"[0-9]{1,8}", n) for n in args)
                            or int(args[1]) < 1):
                        raise ValueError("Use slice <byte offset> <positive byte length>")
                    args = [int(n) for n in args]
                elif op == "measure" and args == ["bytes"] and stream.kind in ("bytes", "hash256"):
                    stream = Stream(stream.level, "uint", stream.field)
                elif op == "hash256" and not args and stream.kind in ("bytes", "hash256"):
                    stream = Stream(stream.level, "hash256", stream.field)
                elif op == "btc" and not args and not stream.btc and stream.kind == "uint":
                    stream = Stream(stream.level, stream.kind, stream.field, True)
                else:
                    raise ValueError("Unsupported operation for this ingredient")
            steps.append((op, args, stream))
        except ValueError as exc:
            raise ValueError(f"Line {n}: {exc}") from exc
    if not collected:
        raise ValueError("End each branch with collect <name>")
    if keyed:
        return steps, {"origin":origin, "slots":slots, "keyed":True,
                       "ledger":any(op == "ledger" for op, _, _ in steps)}
    if origin is not None and not slots:
        raise ValueError("Only running or recurring bottles need a state declaration")
    return steps, {"origin": origin, "slots": slots} if slots else None


def matches(row, op, target):
    value = row["value"]
    if op == "origin":
        return row["coinbase"] == (target == "coinbase")
    if op == "ge":
        return value >= target
    if op == "le":
        return value <= target
    if op == "contains_bytes":
        return target in bytes.fromhex(value)
    if op == "contains":
        return target in value
    return value == target


def reduce_rows(rows, op, stream):
    if stream.level == "block" and not rows and op in ("count", "sum"):
        return [{"value": 0}]
    groups = {}
    keys = [ORDINAL[k] for k in (*stream.parents(), stream.level) if k != "block"]
    # At any level the rows are in Bitcoin order. Retain original ordinals
    # and just the identity of the parent, even after filtering children.
    for row in rows:
        key = tuple(row[k] for k in keys)
        if key not in groups:
            dst = {k: row[k] for k in keys}
            if "tx_index" in dst:
                dst.update(txid=row["txid"], coinbase=row["coinbase"])
            dst["value"] = 1 if op == "count" else row["value"]
            groups[key] = dst
        else:
            dst = groups[key]
            if op == "count":
                dst["value"] += 1
            elif op == "sum":
                dst["value"] += row["value"]
            elif op == "min":
                dst["value"] = min(dst["value"], row["value"])
            else:
                dst["value"] = max(dst["value"], row["value"])
    return list(groups.values())


# Only operations whose complete input is present in one scalar column may
# run from a saved projection. New operations require an explicit review.
_SAVED_OPS = frozenset((*REDUCE, "ingredient", "branch", "collect", "filter",
                        "btc", "measure", "slice", "hash256", "encode", "decode", "since", "between"))


def saved_ingredient(steps, definition):
    if steps and steps[0][2].field.startswith("saved_"):
        return steps[0][2].field
    if definition is not None or any(op not in _SAVED_OPS for op, _, _ in steps):
        return None
    fields = {s.field for op, _, s in steps if op == "ingredient"}
    if len(fields) != 1:
        return None
    field, = fields
    if field != "raw_block" and alchemy_fields.field_info(field)[1] in ("uint", "int", "bool", "bytes", "hash256"):
        return field
    return None


def _saved_scalar(value, kind):
    if kind in NUMERIC:
        if isinstance(value, str) and re.fullmatch(r"0|-?[1-9][0-9]{0,19}", value):
            value = int(value)
        lo, hi = (0, MAX_UINT) if kind == "uint" else (-2**63, 2**63-1)
        if type(value) is int and lo <= value <= hi:
            return value
    elif kind == "bool" and type(value) is bool:
        return value
    elif (kind in ("bytes", "hash256") and isinstance(value, str) and len(value) % 2 == 0
          and (kind != "hash256" or len(value) == 64)
          and len(value) <= 2*bitcoin.MAX_BLOCK_BYTES and re.fullmatch("[0-9a-f]*", value)):
        return value
    raise ValueError("Saved value does not match its ingredient type")


def saved_rows(field, bottle, height, block_hash, transactions, rows, *, spec=None, contract=None):
    """Validate redundant storage coordinates and restore the source stream.

    Go verifies the producer recipe, chain and block receipt. The transaction
    inventory can be sparse, so use the original index, never the list offset.
    """
    if not isinstance(bottle, str) or not NAME.fullmatch(bottle):
        raise ValueError("Select a saved source bottle")
    if spec:
        if spec["bottle"] != bottle or field != spec["ingredient"]:
            raise ValueError("Saved collection does not match the selected vial")
        level = spec["level"]
        kind, group = contract
    else:
        level, kind = alchemy_fields.field_info(field)
        group = level
    coords = set(Stream(level, kind, field).parents()) | {level}
    required = {ORDINAL[key] for key in coords if key != "block"}
    previous = None
    selected = []
    for entry in rows:
        fields = entry.get("fields") if isinstance(entry, dict) else None
        if (not isinstance(fields, dict) or fields.keys() != SCHEMA.keys()
                or fields["bottle"] != bottle or fields["group"] != group
                or fields["block_hash"] != block_hash
                or type(fields["height"]) is not int or fields["height"] != height
                or type(fields["from_height"]) is not int or not 0 <= fields["from_height"] <= height
                or group == level and fields["from_height"] != height):
            raise ValueError("Saved row differs from the selected block or source bottle")
        value = fields["value"]
        if spec and spec["column"]:
            if not isinstance(value, str) or not isinstance((record := json.loads(value)), dict):
                raise ValueError("Expected a collected record")
            if record.get(spec["column"]) is None:
                continue  # optional field absent, just like the native field operation
            value = record[spec["column"]]
        if spec and kind == "text":
            if not isinstance(value, str):
                raise ValueError("Expected saved text")
        else:
            value = _saved_scalar(value, kind)
        row = dict(height=height, block_hash=block_hash, value=value)
        for key in ORDINAL.values():
            value = fields[key]
            if key != "token_index" and (type(entry.get(key)) is not type(value) or entry.get(key) != value):
                raise ValueError("Saved row and source coordinates disagree")
            if key in required or spec and value is not None:
                if type(value) is not int or not 0 <= value < bitcoin.MAX_BLOCK_BYTES:
                    raise ValueError("Invalid saved source coordinate")
                row[key] = value
            elif value is not None:
                raise ValueError("Unexpected source coordinate for saved ingredient")
        position = tuple(row[k] for k in ORDINAL.values() if k in required)
        if spec and ("item_index" in row and "input_index" not in row or
                     "input_index" in row and "output_index" in row or
                     "tx_index" not in row and any(k in row for k in ("input_index","output_index","item_index"))):
            raise ValueError("Invalid saved record coordinates")
        if not spec and previous is not None and position <= previous:
            raise ValueError("Saved coordinates must be distinct and in Bitcoin order")
        previous = position
        if "tx_index" in row:
            tx = transactions.get(row["tx_index"])
            if (not tx or fields["txid"] != tx["txid"] or row.get("input_index", -1) >= tx["input_count"]
                    or row.get("output_index", -1) >= tx["output_count"]):
                raise ValueError("Saved coordinates differ from the transaction inventory")
            row.update(txid=tx["txid"], coinbase=row["tx_index"] == 0)
            if field in ("input_count","output_count") and tx[field] != row["value"]:
                raise ValueError("Saved count differs from the transaction inventory")
        elif fields["txid"] is not None:
            raise ValueError("A block field cannot have a transaction ID")
        identity = "item_index" if field == "witness_index" else "token_index" if field.endswith("_token_index") else field
        if identity in row and row[identity] != row["value"]:
            raise ValueError("Saved ingredient contradicts its source identity")
        selected.append(row)
    return selected


def run_saved(steps, definition, field, height, block_hash, selected, budget):
    if field is None or saved_ingredient(steps, definition) != field:
        raise ValueError("This recipe cannot run from the selected saved field")
    return _run_steps(steps, height, block_hash, budget, selected=selected)


def run_block(steps, definition, raw, height, block, state, budget, keyed=None):
    if steps and steps[0][2].field.startswith("saved_"):
        raise ValueError("This recipe requires a verified collection input, never a raw block")
    modes = {args[0] for op,args,_ in steps if op == "ledger"}
    tracks = {args[0] for op,args,_ in steps if op == "track"}
    if any(op == "number_positions" for op,_,_ in steps):
        tracks.add("inscriptions")
    if any(op == "propagate" for op,_,_ in steps):
        tracks.add("colour")
    # A combined recipe uses the shared spend ledger once. A position-only
    # scan can use the much smaller previous-amount projection instead.
    positions = tracks.intersection(("inscriptions", "colour"))
    brc20 = tracks.intersection(("brc20_events", "brc20_balances"))
    if tracks and (modes or "prevouts" in tracks or (positions and brc20)):
        modes.add("spends")
    policy = next((tuple(args[1:]) for op,args,_ in steps if op == "ledger" and len(args) == 4),
                  alchemy_allocation.DEFAULT)
    ledger = alchemy_ledger.transition(block, height, keyed, modes, budget, policy=policy) if modes else {}
    projections = operations.project(steps, raw, block, height, keyed, budget, ledger)
    return _run_steps(steps, height, block.header["block_hash"], budget, definition=definition,
                      raw=raw, block=block, state=state, keyed=keyed, ledger=ledger, projections=projections)


def _run_steps(steps, height, block_hash, budget, *, selected=None, definition=None,
               raw=None, block=None, state=None, keyed=None, ledger=None, projections=None):
    saved, rows, output = {}, [], []
    memory = {}
    reused = {args[0] for op, args, _ in steps if op == "branch"}
    # The editor repeats an ingredient when sibling branches don't collect
    # their parent. Keep at most one unfiltered instruction vector per block.
    # Projections and predicates return new rows. Every use is still charged
    # against the work budget, just like an explicit branch.
    last_use = {s.field:i for i,(op,_,s) in enumerate(steps) if op == "ingredient" and s.whole_instruction()}
    script_field, instructions = None, None
    # Gates belong to the path. Inactive branches must not emit zero counts,
    # run stateful operations or retain an old total beyond their end height.
    active, lower = True, 0
    for index, (op, args, stream) in enumerate(steps):
        if op == "ingredient":
            active, lower = True, 0
            if selected is not None:
                rows = selected
            elif index+1 < len(steps) and steps[index+1][0] in ("ledger", "track", "resolve", "mark", "number_positions"):
                rows = []  # Ledger reads the verified transaction vectors directly.
            elif args[0] == script_field:
                rows = instructions
            else:
                rows = alchemy_fields.extract(raw, height, args[0], block)
            if args[0] in last_use:
                if index < last_use[args[0]]:
                    script_field, instructions = args[0], rows
                else:
                    script_field, instructions = None, None
        elif op == "branch":
            rows, active, lower = saved[args[0]]
        elif op == "between":
            start, end = args
            lower = max(start, lower)
            active = active and height >= start and (end is None or height <= end)
            if not active:
                rows = []
        elif not active:
            if op == "collect" and args[0] in reused:
                saved[args[0]] = ([], False, lower)
            continue
        elif op == "number_positions":
            rows = projections[("positions", args["id"])]
        elif op == "link_claims":
            rows = projections[("claims", args["id"])]
        elif op == "allocate":
            rows = operations.distribute(rows, budget, *args)
        elif op == "ledger":
            rows = ledger[args[0]]
        elif op == "mark":
            import alchemy_colour
            rows = operations.records("colour", alchemy_colour.seeds(block, height, args), block, height, budget)
        elif op == "propagate":
            rows = projections[("colour", args["label"])]
        elif op in ("track", "resolve"):
            rows = projections[args[0]]
        elif op == "memory":
            path, program, position, reader_format = args
            if path not in memory:
                memory[path] = operations.memory_rows(rows, keyed, program, budget, reader_format)
            rows = memory[path][position]
        elif op == "tally":
            rows = operations.tally(rows, keyed, *args)
        elif op in ("encode", "decode"):
            rows = operations.converted(rows, op, args[0], budget)
        elif op == "commit":
            rows = alchemy_structure.commit(rows, keyed, height, block.header["block_hash"], *args)
        elif op in ("first", "unseen"):
            rows = keyed.first(rows, *args, check=op == "unseen")
        elif op == "sequence":
            rows = [dict(row, value=operations.next_number(keyed, *args)) for row in rows]
        elif op == "since":
            if height < args[0]:
                rows = []
        elif op == "parse":
            rows = alchemy_parse.read_rows(rows, args[0], budget)
        elif op == "structure":
            rows = alchemy_structure.read_rows(rows, args[0], budget)
        elif op == "field":
            key = args[0]
            rows = [dict(r, value=r["_fields"][key]) for r in rows if key in r["_fields"]]
        elif op == "opcodes":
            # Match original instructions in order, including repeated occurrences.
            # Explicit "all" keeps the current selection, including prior filters.
            if args is not None:
                rows = [r for r in rows if r["_token"][0] in args]
        elif op == "instruction":
            rows = list(alchemy_fields.project_instruction(rows, stream.field))
        elif op == "filter_opcode":
            test, target = args
            rows = [r for r in rows if (r["_token"][0] == target) == (test == "eq")]
        elif op == "filter_field":
            key, test, target = args
            rows = [r for r in rows if key in r["_fields"] and
                    matches({"value":r["_fields"][key]}, test, target)]
        elif op == "filter":
            rows = [r for r in rows if matches(r, *args)]
        elif op in REDUCE:
            rows = reduce_rows(rows, op, stream)
        elif op == "slice":
            offset, length = args
            end = offset + length
            if any(len(row["value"]) < end * 2 for row in rows):
                raise ValueError(f"Byte slice at offset {offset} with length {length} exceeds field bounds")
            rows = [dict(r, value=r["value"][offset*2:end*2]) for r in rows]
        elif op == "measure":
            rows = [dict(r, value=len(r["value"])//2) for r in rows]
        elif op == "hash256":
            rows = [dict(r, value=bitcoin.display_hash(bitcoin.hash256(bytes.fromhex(r["value"])))) for r in rows]
        elif op == "collect":
            name, level, start, snapshot = args[0], stream.level, height, rows
            if len(args) == 2:
                interval = args[1]
                start = max(lower, definition["origin"])
                if interval:
                    start = max(start, height-height % interval)
                previous = 0 if start == height else state[name]
                # Signed streams use two's complement in unsigned checkpoint slots.
                signed = stream.kind == "int"
                if signed and previous >= 2**63:
                    previous -= 2**64
                total = previous + sum(row["value"] for row in rows)
                if signed and not -(2**63) <= total < 2**63:
                    raise ValueError(f"Signed 64-bit state overflow for {name}")
                if not signed and not 0 <= total <= MAX_UINT:
                    raise ValueError(f"Unsigned 64-bit state overflow for {name}")
                state[name] = total & MAX_UINT
                snapshot, level = [{"value":total}], "interval" if interval else "running"
            elif name in reused:
                saved[name] = (rows, active, lower)
            budget["out"] -= len(snapshot)
            if budget["out"] < 0:
                raise ValueError("Alchemy exceeds the result row limit; select fewer blocks or fields")
            for row in snapshot:
                value = row["value"]
                if stream.kind == "record" and isinstance(stream.structure, alchemy_parse.Reader):
                    value = alchemy_parse.record_value(stream.structure, row["_fields"])
                elif stream.btc:
                    value = f"{value//100000000}.{value%100000000:08d}"
                elif type(value) is int and abs(value) >= 2**53:
                    value = str(value)
                if isinstance(value, str):
                    budget["bytes"] -= len(value)
                    if budget["bytes"] < 0:
                        raise ValueError("Collected fields exceed the byte budget")
                fields = {k: row.get(k) for k in SCHEMA}
                fields.update(bottle=name, value=value, group=level, height=height,
                              block_hash=block_hash, from_height=start)
                output.append(fields)
        budget["work"] -= len(rows)
        if budget["work"] < 0:
            raise ValueError("Alchemy exceeds the intermediate row budget; select fewer blocks")
    return output

