"""Experimental mainnet Ord inscription numbering over the shared spend ledger.

Reference: ordinals/ord src/inscriptions/envelope.rs, src/chain.rs and
src/index/updater/inscription_updater.rs. Mainnet activation heights only.
This projection records the location at creation. Track occupied offsets
only on outputs with inscriptions. Values come from Alchemy's spend ledger.
No absolute sat numbers, full UTXO copy or ownership snapshot are needed.
Requires uninterrupted verified history from Genesis. This is not a full ord
index: direct parent links are opt-in. No gallery, delegation, fee or charm
index. Mainnet numbering has not been checked by replaying the entire chain.
"""
import re
from collections import defaultdict

from alchemy_ledger import compact
from alchemy_positions import follow
from alchemy_structure import _decode
import script_flow

FIRST_INSCRIPTION = 767430
JUBILEE = 824544
MODES = {"inscriptions": dict(
    txid="hash256", height="uint", tx_index="uint", input_index="uint",
    inscription_id="text", inscription_number="int", sequence_number="uint",
    event="text", curse="text", cursed="bool", vindicated="bool",
    reinscription="bool", unbound="bool", outpoint="text",
    offset="uint", location="text", content_type="text", body_length="uint", body="bytes",
)}
PARENT_KINDS = dict(claimed_parents="text", verified_parents="text", parent_id="text",
                    claimed_parent_id="text",
                    parent_verified="bool", invalid_parent_count="uint")
_COUNTERS = ("ord/blessed", "ord/cursed", "ord/sequence", "ord/unbound", "ord/lost")


FLAGS = ("unrecognized_even_field", "duplicate_field", "incomplete_field", "not_in_first_input",
         "not_at_offset_zero", "pointer", "pushnum", "stutter", "reinscription")
DEFAULT_RULES = dict(marker="6f7264", start=FIRST_INSCRIPTION, cutoff=JUBILEE, flags=list(FLAGS),
                     regular="up", flagged="down", sequence="up", pointer_tag="02", media_tag="01")


def rules(config):
    """Validate declarative marker, predicate precedence, activation and counters."""
    optional = {"pointer_tag", "media_tag"}
    extensions = {"parent_tag", "number_from", "regular_first", "flagged_first", "sequence_first"}
    if (not isinstance(config, dict) or set(config) - DEFAULT_RULES.keys() - extensions
            or DEFAULT_RULES.keys() - set(config) - optional):
        raise ValueError("Choose a marker, start, cutoff, flags and counter directions")
    config = {**DEFAULT_RULES, **config}
    for key in ("marker", "pointer_tag", "media_tag", "parent_tag"):
        if key not in config:
            continue
        text = config[key]
        limit = 520 if key == "marker" else 32
        if (not isinstance(text, str) or not 0 < len(text) <= 2*limit
                or not re.fullmatch(r"(?:[0-9a-f]{2})+", text)):
            raise ValueError(f"Use 1 to {limit} lowercase hex bytes for {key}")
    if config["pointer_tag"] == config["media_tag"]:
        raise ValueError("Choose distinct position and media tags")
    if config.get("parent_tag") in (config["pointer_tag"], config["media_tag"]):
        raise ValueError("Choose a parent tag distinct from position and media tags")
    for key in ("start", "cutoff", "number_from"):
        height = config.get(key, 0)
        if type(height) is not int or not 0 <= height <= 2147483647:
            raise ValueError(f"Choose a valid block height for {key}")
    # State keys are hashes of normalized rules. Omitted and explicit
    # defaults must produce the same keys as existing checkpoints.
    if not config.get("number_from"):
        config.pop("number_from", None)
    starts = {}
    for key in ("regular", "flagged", "sequence"):
        if config[key] not in ("up", "down"):
            raise ValueError(f"Choose up or down for {key}")
        default = "0" if config[key] == "up" else "-1"
        first = config.get(key+"_first", default)
        if (not isinstance(first, str) or not re.fullmatch(r"0|-?[1-9][0-9]{0,18}", first)
                or not -(2**63) <= int(first) < 2**63):
            raise ValueError(f"Use a signed 64-bit decimal string for {key}_first")
        starts[key] = int(first)
        if first == default:
            config.pop(key+"_first", None)
    if config["regular"] == config["flagged"]:
        if starts["regular"] != starts["flagged"]:
            raise ValueError("Shared counters need the same first number")
    else:
        up, down = ("regular","flagged") if config["regular"] == "up" else ("flagged","regular")
        if starts[down] >= starts[up]:
            raise ValueError("The descending counter must start below the ascending counter")
    flags = config["flags"]
    if (not isinstance(flags, list) or len(flags) > len(FLAGS)
            or any(flag not in FLAGS for flag in flags) or len(set(flags)) != len(flags)):
        raise ValueError("Choose unique position checks in priority order")
    return {**config, "flags": list(flags)}


def _envelopes(stack, marker=b"ord", pointer_tag=b"\x02", media_tag=b"\x01", parent_tag=None):
    """Read the unversioned witness leaf, including ord's historical quirks.

    Unlike ordinary Taproot classification, ord selects the second-to-last
    item after the optional annex without checking control or prevout type.
    Reject the entire input on a malformed push, even after a complete match.
    """
    if len(stack) < 2:
        return []
    leaf = -3 if stack[-1].startswith("50") else -2
    if len(stack) < -leaf or marker.hex() not in stack[leaf]:
        return []
    results = []
    phase = "seek"
    stutter = False
    try:
        for op, data, _, _ in script_flow.tokens(bytes.fromhex(stack[leaf])):
            if phase == "seek":
                if data == b"":
                    phase = "if"
                continue
            if phase in ("if", "marker"):
                if phase == "if" and op == 99:
                    phase = "marker"
                elif phase == "marker" and data == marker:
                    phase = "payload"
                    pending = None
                    fields = {}
                    claims = []
                    malformed = 0
                    body = bytearray()
                    content = duplicate = pushnum = even = False
                else:
                    stutter = data == b""
                    phase = "if" if stutter else "seek"
                continue
            if op == 104:
                pointer = fields.get(pointer_tag)
                # A pointer with non-zero bytes beyond u64 is ignored, but
                # the field's presence still counts for historical curses.
                target = None
                if pointer is not None and not any(pointer[8:]):
                    target = int.from_bytes(pointer[:8], "little")
                results.append(dict(even=even, duplicate=duplicate, incomplete=pending is not None,
                                    pointer=pointer is not None, target=target, pushnum=pushnum,
                                    stutter=stutter, content_type=fields.get(media_tag, b"").decode("utf8", "replace"),
                                    body=body.hex(), body_length=len(body)))
                if parent_tag is not None:
                    results[-1].update(parents=claims, malformed=malformed + int(pending == parent_tag))
                if len(results) > 150000:
                    raise OverflowError("Too many inscription envelopes")
                phase = "seek"
                continue
            if data is None:
                if op == 79 or 81 <= op <= 96:
                    data = bytes([129 if op == 79 else op-80])
                    pushnum = True
                else:
                    phase, stutter = "seek", False
                    continue
            if content:
                body.extend(data)
            elif pending is not None:
                if pending == parent_tag:
                    try:
                        claims.append(_decode(data, "ref"))
                    except ValueError:
                        malformed += 1
                if pending in fields:
                    duplicate = True
                # Only configured tags are recognized. After taking the
                # first value, a duplicate pointer is an unknown even field.
                if (pending[0] % 2 == 0 and pending != parent_tag
                        and (pending not in (pointer_tag, media_tag) or pending in fields)):
                    even = True
                fields.setdefault(pending, data)
                pending = None
            elif not data:
                content = True
            else:
                pending = data
    except ValueError:
        return []
    except OverflowError as exc:
        raise ValueError(str(exc)) from exc
    return results


def _curse(env, vin, ordinal, previous, flags=FLAGS):
    # One exceptional mark alone does not flag its first ordinary reuse.
    facts = dict(unrecognized_even_field=env["even"], duplicate_field=env["duplicate"],
                 incomplete_field=env["incomplete"], not_in_first_input=vin,
                 not_at_offset_zero=ordinal, pointer=env["pointer"], pushnum=env["pushnum"],
                 stutter=env["stutter"], reinscription=previous and (previous[0] > 1 or not previous[1]))
    return next((name for name in flags if facts[name]), "")


def transition(block, height, keyed, modes, budget, *, funding=None, ruleset=None):
    """Read marked events, follow positions, then number them at settlement."""
    from alchemy_operations import next_number

    if funding is None:
        raise ValueError("Position tracking needs the shared funding ledger")
    config = DEFAULT_RULES if ruleset is None else rules(ruleset)
    parent_tag = bytes.fromhex(config["parent_tag"]) if "parent_tag" in config else None
    active = height >= config["start"]
    numbering = height >= config.get("number_from", 0)
    first = {name:int(config[name+"_first"]) if name+"_first" in config else None
             for name in ("regular", "flagged", "sequence")}
    result = {mode: [] for mode in modes}
    rows = result["inscriptions"]
    stacks, events = defaultdict(list), defaultdict(dict)
    if active:
        tags = tuple(bytes.fromhex(config[k]) for k in ("marker", "pointer_tag", "media_tag"))
        for item in block.witness:
            if item["tx_index"]:
                stacks[item["tx_index"], item["input_index"]].append(item["data"])
        for (i, vin), stack in stacks.items():
            found = _envelopes(stack, *tags, parent_tag=parent_tag)
            if found:
                events[i][vin] = [(env["target"], env) for env in found]
    if events and numbering:
        keyed.load(_COUNTERS)

    spent_ids = set()

    def inspect_inputs(statuses):
        spent_ids.clear()
        for status in statuses:
            spent_ids.update(status[2:])

    def merge_ids(left, right):
        # Movement owns these lists. Retain every ID sharing an offset,
        # without copying an ever-growing list for each new mark.
        left[:2] = [2, False]
        left.extend(right[2:])
        return left

    def create(env, tx, vin, ordinal, index, previous, value):
        curse = _curse(env, vin, ordinal, previous, config["flags"])
        unbound = not value or env["even"]
        row = dict(event="inscribe", txid=tx["txid"], height=height, tx_index=tx["tx_index"], input_index=vin,
                   inscription_id=tx["txid"]+"i"+str(index), curse=curse, reinscription=bool(previous),
                   unbound=unbound, cursed=bool(curse) and height < config["cutoff"],
                   vindicated=bool(curse) and height >= config["cutoff"],
                   content_type=env["content_type"], body=env["body"], body_length=env["body_length"])
        status = [1, bool(curse)]
        if parent_tag is not None:
            claims = env["parents"]
            verified = list(dict.fromkeys(ref for ref in claims if ref in spent_ids))
            invalid = env["malformed"] + sum(ref not in spent_ids for ref in claims)
            # A registry can check a single claim independently of the spend.
            # Never pick an arbitrary parent from malformed or mixed claims.
            single = not env["malformed"] and len(set(claims)) == 1
            row.update(claimed_parents=compact(claims), verified_parents=compact(verified),
                       claimed_parent_id=claims[0] if single else "",
                       parent_id=verified[0] if verified else "", invalid_parent_count=invalid,
                       parent_verified=bool(verified) and not invalid)
            status.append(row["inscription_id"])
        return row, status, not unbound

    def assign(row, location, point, offset):
        # The router must retain prior occupancy, lost value, and fees even
        # when we choose to begin numbering later than marker recognition.
        if row["unbound"]:
            location, point = "unbound", "0"*64 + ":0"
            offset = next_number(keyed, "ord/unbound", "up")
        elif location == "lost":
            point = "0"*64 + ":4294967295"
        if not numbering:
            return
        counter = "flagged" if row["cursed"] else "regular"
        direction = config[counter]
        # One counter per direction prevents duplicate numbers when both
        # classes share a direction and preserves the original checkpoint keys.
        key = "ord/cursed" if direction == "down" else "ord/blessed"
        number = next_number(keyed, key, direction, first[counter])
        row.update(location=location, outpoint=point, offset=offset, inscription_number=number,
                   sequence_number=next_number(keyed, "ord/sequence", config["sequence"], first["sequence"]))
        rows.append(row)

    # Only one vs two or more prior events matters to this record shape.
    follow(block, height, keyed, funding, events, "ord/", active=active, create=create,
           merge=lambda a, b: [2, False], settle=assign,
           inspect_inputs=inspect_inputs if parent_tag else None,
           merge_moving=merge_ids if parent_tag else None)
    return result
