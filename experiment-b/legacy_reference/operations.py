"""Test-only historical oracles for spend, parent and commitment vectors.

Never imported by the production editor, planner or worker.
"""
import base64
import hashlib
from hashlib import sha256
import json
import re

import alchemy_structure
from alchemy_operations import MEMORY_KINDS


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


def commit(rows, keyed, height, source, key, registry, step):
    """Commit first occurrences, starting at the first zero key, including later empty blocks.

    The registry is a literal input to the digest. It does not authenticate
    the user's reader or prove any of its input records.
    """
    slot = f"commit/{step}"
    keyed.load([slot])
    last = keyed.values.get(slot)
    if last is None:
        if not any(r["_fields"].get(key) == 0 for r in rows):
            return []
        last = dict(start_height=height, height=height-1, final_hash="00"*32, chain_hash="00"*32)
    if last["height"] + 1 != height:
        raise ValueError("Commit requires consecutive block heights")
    ids = []
    for row in rows:
        record = row["_fields"]
        txid, index = record["txid"], record["match_index"]
        if not re.fullmatch(r"[a-fA-F0-9]{64}", txid) or not 0 <= index < 2**32:
            raise ValueError("Commit requires a transaction ID and a 32-bit match index")
        ids.append(bytes.fromhex(txid) + index.to_bytes(4, "big"))
    if len(set(ids)) != len(ids):
        raise ValueError("Cannot commit a duplicate record identity")
    outcome = sha256(b"".join(sorted(ids))).hexdigest()
    chain = sha256(bytes.fromhex(last["chain_hash"] + outcome)).hexdigest()
    final = sha256(bytes.fromhex(last["final_hash"] + source + registry + chain)).hexdigest()
    result = dict(height=height, block_hash=source, start_height=last["start_height"], winner_count=len(ids),
                  outcome_hash=outcome, chain_hash=chain, final_hash=final, registry_hash=registry)
    keyed.put(slot, result)
    return [dict(height=height, _fields=result, value=json.dumps(result, separators=(",", ":")))]
