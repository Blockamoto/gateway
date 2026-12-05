"""Recipe-defined readers over contiguous witness script tokens.

The language is data-only. Recipes specify literal prefixes and field maps,
never executable expressions. Structural matches do not verify prevouts.
"""
import base64
from dataclasses import dataclass
from itertools import groupby
from hashlib import sha256
import json
import re

import script_flow


KINDS = {"body": "bytes", "body_length": "uint", "match_index": "uint",
         "script_offset": "uint", "txid": "hash256"}
RESERVED = set(KINDS) | {"height", "tx_index", "input_index", "item_index", "token_index",
                         "pairs", "has_body", "diagnostics", "trace", "trace_truncated"}
TYPES = {"concat": "bytes", "hex": "bytes", "utf8": "text", "uint": "uint", "ref": "text"}
TRACE_TOKENS = 24


@dataclass(frozen=True)
class Reader:
    pattern: tuple
    separator: bytes
    fields: dict
    kinds: dict
    body_rule: object = None


@dataclass(frozen=True)
class BodyRule:
    parts: tuple
    media: str
    media_field: str
    max_height: str
    charset: str


_TOKEN = r"""[!#$%&'*+.^_|\x60~a-zA-Z0-9-]+"""
_MEDIA = re.compile(_TOKEN + "/" + _TOKEN)
_PARAM = re.compile(r"[ \t]*(" + _TOKEN + r')=(' + _TOKEN + r'|"(?:[^"\\\r\n]|\\[^\r\n])*")[ \t]*')


def _media_parameters(text, required):
    media, _, params = text.partition(";")
    if media.strip().lower() != required or "\n" in text or "\r" in text:
        return None
    seen = {}
    while params.strip():
        match = _PARAM.match(params)
        if not match or params[match.end():match.end()+1] not in ("", ";"):
            return None
        key, value = match.groups()
        key = key.lower()
        if value.startswith('"'):
            value = re.sub(r"\\(.)", r"\1", value[1:-1])
        if seen.setdefault(key, value) != value:
            return None
        params = params[match.end()+1:]
    return seen


def _declared_ascii(body, charset):
    """Match strict declared text against an ASCII template, without trimming."""
    charset = charset.lower()
    if charset in ("", "us-ascii", "ascii", "utf8", "utf-8"):
        # Every non-ASCII sequence, even if valid UTF-8, fails the template.
        return body
    if charset not in ("utf-16", "utf-16le", "utf-16be", "utf-32", "utf-32le", "utf-32be"):
        raise ValueError("Unresolved body charset. Choose a byte pattern or inspect the declared encoding.")
    width = 2 if charset.startswith("utf-16") else 4
    endian = charset[-2:] if charset.endswith(("le", "be")) else ""
    for order, label in (("little", "le"), ("big", "be")):
        if body.startswith((0xfeff).to_bytes(width, order)):
            if endian and endian != label:
                return None
            endian = label
            body = body[width:]
            break
    if not endian or len(body) % width:
        return None
    try:
        return body.decode(f"utf-{width*8}-{endian}", "strict").encode("ascii")
    except UnicodeError:
        return None


def _body_rule(config, kinds):
    if (not isinstance(config, dict) or set(config) - {"charset"} != {"pattern", "media", "media_field", "max_height"}
            or not all(isinstance(value, str) for value in config.values())):
        raise ValueError("Specify a body pattern, media type, media field and height limit")
    pattern, media, media_field, limit = (config[key] for key in ("pattern", "media", "media_field", "max_height"))
    if not re.fullmatch(r"[ -~]{1,256}", pattern):
        raise ValueError("Use up to 256 printable ASCII characters for the body pattern")
    if media and (not _MEDIA.fullmatch(media) or kinds.get(media_field) != "text"):
        raise ValueError("Choose a media type and a mapped text field")
    charset = config.get("charset", "bytes")
    if charset not in ("declared", "bytes") or (charset == "declared" and not media):
        raise ValueError("Declared encoding requires a media type")
    # Named captures are deterministic, bounded and non-backtracking. A
    # decimal alone yields a number. A fixed width hex string or a composite
    # capture yields its original text, preserving leading hexadecimal zeroes.
    parts = re.split(r"\{([^{}]*)\}", pattern)
    if len(parts) > 17:
        raise ValueError("Choose up to eight captures")
    decimals = set()
    for i, part in enumerate(parts):
        if not i % 2:
            if "{" in part or "}" in part or (i and (part[:1].isdigit() or (not part and i < len(parts)-1))):
                raise ValueError("Separate captures with non-digit literals")
            parts[i] = part.encode("ascii")
            continue
        name, colon, spec = part.partition(":")
        if not re.fullmatch(r"[a-z][a-z0-9_]{0,47}", name) or name in RESERVED or name in kinds:
            raise ValueError("Choose a unique lowercase name for each capture")
        tokens = (spec if colon else "u64").split("+")
        if len(tokens) > 8:
            raise ValueError("Use up to eight components per capture")
        components = []
        for token in tokens:
            if components and components[-1][0] == "uint" and not re.fullmatch(r"'[^0-9'+{}][^'+{}]*'", token):
                raise ValueError("Follow a decimal component with a non-digit separator")
            if re.fullmatch(r"hex[1-9][0-9]{0,2}", token) and int(token[3:]) <= 256:
                components.append(("hex", int(token[3:])))
            elif token in ("u8", "u16", "u32", "u64"):
                components.append(("uint", 1 << int(token[1:])))
            elif re.fullmatch(r"'[^'+{}]+'", token):
                components.append(("literal", token[1:-1].encode("ascii")))
            else:
                raise ValueError("Use hex1 to hex256, u8, u16, u32, u64 or a quoted literal")
        if len(components) == 1 and components[0][0] == "uint":
            decimals.add(name)
        kinds[name] = "uint" if name in decimals else "text"
        parts[i] = (name, tuple(components))
    if limit and limit not in decimals:
        raise ValueError("Choose a captured decimal to compare with the block height")
    return BodyRule(tuple(parts), media.lower(), media_field, limit, charset)


def _match_body(rule, body, fields, height):
    if rule.media:
        params = _media_parameters(fields.get(rule.media_field, ""), rule.media)
        if params is None:
            return False
        if rule.charset == "declared":
            body = _declared_ascii(body, params.get("charset", ""))
            if body is None:
                return False
    pos = 0
    for i, part in enumerate(rule.parts):
        if i % 2 == 0:
            if not body.startswith(part, pos):
                return False
            pos += len(part)
        else:
            name, components = part
            start = pos
            for kind, arg in components:
                if kind == "literal":
                    if not body.startswith(arg, pos):
                        return False
                    pos += len(arg)
                elif kind == "hex":
                    text = body[pos:pos+arg]
                    if len(text) != arg or not re.fullmatch(rb"[0-9a-f]+", text):
                        return False
                    pos += arg
                else:
                    digits = re.match(rb"[0-9]{1,20}", body[pos:pos+20])
                    if not digits or (digits.end() > 1 and digits[0][0] == 48):
                        return False
                    value = int(digits[0])
                    if value >= arg or (name == rule.max_height and value > height):
                        return False
                    pos += digits.end()
            fields[name] = value if len(components) == 1 and kind == "uint" else body[start:pos].decode("ascii")
    return pos == len(body)


def _literal(value, maximum=520):
    if (not isinstance(value, str) or len(value) > maximum * 2
            or not re.fullmatch(r"(?:[a-fA-F0-9]{2})*", value)):
        raise ValueError(f"Use complete hex bytes (up to {maximum})")
    return bytes.fromhex(value)


def compile_reader(encoded):
    if len(encoded) > 16384 or not re.fullmatch(r"[a-zA-Z0-9_-]+", encoded):
        raise ValueError("Invalid structure definition")
    try:
        config = json.loads(base64.urlsafe_b64decode(encoded + "=" * (-len(encoded) % 4)).decode("utf-8"))
    except (ValueError, RecursionError) as exc:
        raise ValueError("Invalid structure definition") from exc
    if not isinstance(config, dict) or set(config) - {"body_rule"} != {"name", "start", "end", "separator", "fields"}:
        raise ValueError("Specify a reader name, start sequence, end opcode, separator and fields")
    name, start, end, fields = (config[k] for k in ("name", "start", "end", "fields"))
    if not isinstance(name, str) or not name.strip() or len(name) > 80:
        raise ValueError("Give the reader a name up to 80 characters")
    if not isinstance(start, list) or not 1 <= len(start) <= 16:
        raise ValueError("Choose 1–16 start tokens")
    pattern = []
    for token in start:
        if isinstance(token, dict) and set(token) == {"push"}:
            pattern.append(("push", _literal(token["push"])))
        elif (isinstance(token, dict) and set(token) == {"op"} and
              type(token["op"]) is int and 0 <= token["op"] <= 255):
            pattern.append(("op", token["op"]))
        else:
            raise ValueError("Choose an opcode byte or pushed hex bytes for each token")
    if type(end) is not int or not (end == 80 or 97 <= end <= 255):
        raise ValueError("Choose a non-push terminator opcode")
    pattern.extend([("*", None), ("op", end)])
    if not isinstance(fields, list) or len(fields) > 16:
        raise ValueError("Define up to 16 structure fields")
    mappings, kinds = {}, KINDS.copy()
    separator = _literal(config["separator"])
    for field in fields:
        if not isinstance(field, dict) or set(field) != {"tag", "name", "type"}:
            raise ValueError("Each mapping needs a tag, field name and type")
        tag, name, kind = _literal(field["tag"], 32), field["name"], field["type"]
        if not tag or tag == separator or tag in mappings:
            raise ValueError("Use distinct nonempty tags different from the body separator")
        if (not isinstance(name, str) or not re.fullmatch(r"[a-z][a-z0-9_]{0,47}", name)
                or name in RESERVED or name in kinds):
            raise ValueError("Choose a unique lowercase field name up to 48 characters")
        if not isinstance(kind, str) or kind not in TYPES:
            raise ValueError("Choose hex, concat, utf8, ref or uint for the tag type")
        mappings[tag] = (name, kind)
        kinds[name] = TYPES[kind]
    rule = _body_rule(config["body_rule"], kinds) if "body_rule" in config else None
    return Reader(tuple(pattern), separator, mappings, kinds, rule)


def _decode(data, kind):
    if kind == "ref":
        if not 32 <= len(data) <= 36 or (32 < len(data) < 36 and not data[-1]):
            raise ValueError("Expected a txid followed by a compact or four-byte index")
        return data[:32][::-1].hex() + "i" + str(int.from_bytes(data[32:], "little"))
    if kind == "utf8":
        return data.decode("utf-8")
    if kind == "uint":
        if len(data) > 8:
            raise ValueError("Integer exceeds 64 bits")
        return int.from_bytes(data, "little")
    return data.hex()


def _record(reader, source, seq, match_index):
    trace, diagnostics, pairs, fields = [], [], [], {}
    body, seen, chunks = bytearray(), set(), {}
    in_body, pending = False, None
    for n, (op, data, offset, end) in enumerate(seq):
        if n < len(reader.pattern) - 2:
            role = "start"
        elif n == len(seq) - 1:
            role = "end"
        else:
            # The matcher's pushes* also accepts Bitcoin numeric pushes.
            # Keep their original opcodes in the trace and flag this form.
            if data is None:
                data = bytes([0x81 if op == 79 else op - 80])
                if "Numeric push" not in diagnostics:
                    diagnostics.append("Numeric push")
            if in_body:
                role = "body"
                body.extend(data)
            elif pending is not None:
                role = "value"
                pairs.append({"tag": pending.hex(), "value": data.hex()})
                if pending in reader.fields and reader.fields[pending][1] == "concat":
                    chunks.setdefault(reader.fields[pending][0], bytearray()).extend(data)
                elif pending in seen:
                    if "Repeated tag" not in diagnostics:
                        diagnostics.append("Repeated tag")
                elif pending in reader.fields:
                    name, kind = reader.fields[pending]
                    try:
                        fields[name] = _decode(data, kind)
                    except ValueError:
                        diagnostics.append(f"Invalid {kind} for {name}")
                seen.add(pending)
                pending = None
            elif data == reader.separator:
                role = "separator"
                in_body = True
            else:
                role = "tag"
                pending = data
        if n < TRACE_TOKENS:
            trace.append(dict(offset=offset, opcode=op, role=role, length=end-offset,
                              preview=(data or b"")[:16].hex()))
    if pending is not None:
        pairs.append({"tag": pending.hex(), "value": None})
        diagnostics.append("Incomplete tag/value pair")
    fields.update({name: data.hex() for name, data in chunks.items()})
    if reader.body_rule and (not in_body or not _match_body(reader.body_rule, body, fields, source["height"])):
        return None
    fields.update(txid=source["txid"], match_index=match_index,
                  script_offset=seq[0][2], body_length=len(body))
    if in_body:
        fields["body"] = body.hex()
    record = {k: source[k] for k in ("height", "tx_index", "input_index", "item_index", "token_index")}
    # Preserve all bits in nested records when the browser parses JSON.
    record.update({k: str(v) if type(v) is int and v >= 2**53 else v for k, v in fields.items()})
    record.update(has_body=in_body, pairs=pairs, diagnostics=diagnostics,
                  trace=trace, trace_truncated=len(seq) > TRACE_TOKENS)
    return dict(source, _fields=fields, value=json.dumps(record, separators=(",", ":")))


def _scope(entry):
    index, row = entry
    # A filter can leave gaps. Never stitch disjoint tokens into a prefix.
    return row["tx_index"], row["input_index"], row["item_index"], row["token_index"] - index


def read_rows(rows, reader, budget):
    results = []
    last_tx, match_index = None, 0
    for (tx, _, _, _), group in groupby(enumerate(rows), _scope):
        if tx != last_tx:
            last_tx, match_index = tx, 0
        sources = [row for _, row in group]
        seq = [row["_token"] for row in sources]
        cursor = 0
        for start, stop in script_flow.match_tokens(seq, reader.pattern):
            # Even a prefix composed entirely of pushes cannot duplicate the
            # same suffix or cause quadratic body expansion.
            if start < cursor:
                continue
            cursor = stop
            record = _record(reader, sources[start], seq[start:stop], match_index)
            # Keep transaction-wide envelope positions even when a body
            # rule skips earlier matches in the transaction.
            match_index += 1
            if record is None:
                continue
            budget["structures"] = budget.get("structures", 32_000_000) - len(record["value"])
            if budget["structures"] < 0:
                raise ValueError("Structure matches exceed the byte budget; choose fewer blocks")
            results.append(record)
    return results


class Commitment:
    kinds = {**dict.fromkeys(("outcome_hash", "chain_hash", "final_hash", "registry_hash", "block_hash"), "hash256"),
             "winner_count": "uint", "start_height": "uint", "height": "uint"}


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
