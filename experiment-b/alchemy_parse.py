"""Bounded, typed field projections from JSON documents or CBOR data items."""
import base64
from dataclasses import dataclass
import json
import re

import cbor_reader


TYPES = {"uint": "uint", "text": "text", "hex": "bytes", "bool": "bool"}


@dataclass(frozen=True)
class Reader:
    format: str
    input_kind: str
    paths: dict
    kinds: dict


def _unique(pairs):
    obj = {}
    for key, value in pairs:
        if key in obj:
            raise ValueError("Ambiguous duplicate key")
        obj[key] = value
    return obj


def _reject_constant(_):
    raise ValueError("Non-JSON numeric literal")


def compile_reader(fmt, token, input_kind):
    if fmt not in ("json", "cbor") or (input_kind != "bytes" and not (fmt == "json" and input_kind == "text")):
        raise ValueError("Parse JSON needs text or bytes. Parse CBOR needs bytes")
    if len(token) > 16384 or not re.fullmatch(r"[A-Za-z0-9_-]+", token):
        raise ValueError("Invalid parser definition")
    try:
        raw = base64.urlsafe_b64decode(token + "=" * (-len(token) % 4))
        if base64.urlsafe_b64encode(raw).rstrip(b"=").decode() != token:
            raise ValueError("Noncanonical parser token")
        fields = json.loads(raw.decode("utf-8"), object_pairs_hook=_unique, parse_constant=_reject_constant)
    except (ValueError, RecursionError) as exc:
        raise ValueError("Invalid parser definition") from exc
    if not isinstance(fields, list) or not 1 <= len(fields) <= 32:
        raise ValueError("Choose 1–32 parsed fields")
    paths, kinds = {}, {}
    for field in fields:
        if not isinstance(field, dict) or set(field) != {"name", "path", "type"}:
            raise ValueError("Each parsed field needs a name, path and type")
        name, path, kind = field["name"], field["path"], field["type"]
        if (not isinstance(name, str) or not re.fullmatch(r"[a-z][a-z0-9_]{0,47}", name)
                or name in paths or name in ("prototype", "constructor")):
            raise ValueError("Choose distinct lowercase field names up to 48 characters")
        if not isinstance(kind, str) or kind not in TYPES:
            raise ValueError("Choose text, uint, hex or bool")
        if (not isinstance(path, list) or len(path) > 16 or any(
                not ((type(key) is int and 0 <= key <= 4095) or
                     (isinstance(key, str) and len(key) <= 256 and not re.search(r"[\ud800-\udfff]", key)))
                for key in path)):
            raise ValueError("Use at most 16 keys or zero-based array positions per field")
        paths[name], kinds[name] = tuple(path), TYPES[kind]
    return Reader(fmt, input_kind, paths, kinds)


def _from_cbor(node):
    kind = node["type"]
    if kind == "map":
        # A numeric key is not an array index or its decimal text spelling.
        return _unique((pair["key"]["value"], _from_cbor(pair["value"]))
                       for pair in node["entries"] if pair["key"]["type"] == "text")
    if kind == "array":
        return [_from_cbor(item) for item in node["items"]]
    if kind == "bytes":
        return bytes.fromhex(node["hex"])
    if kind == "integer":
        return int(node["value"])
    if kind in ("text", "boolean"):
        return node["value"]
    return None  # Ignore unsupported values, including semantic tags.


def _from_json(raw, budget):
    # Bound nesting and collection growth before the standard decoder allocates
    # containers. Ignore delimiters inside strings, including escaped quotes.
    text = raw.decode("utf-8")
    quoted, depth, count = False, 0, 1
    for match in re.finditer(r'\\.|"|[\[\]{},:]', text, re.S):
        token = match[0]
        if token == '"':
            quoted = not quoted
        elif not quoted and len(token) == 1:
            if token in "[{":
                depth += 1
            elif token in "]}":
                depth -= 1
            if token in "[{,:":
                count += 1
            if depth > 64 or count > 16_384:
                raise ValueError("Excessive JSON nesting or size")
    budget["json_nodes"] = budget.get("json_nodes", 100_000) - count
    if budget["json_nodes"] < 0:
        raise cbor_reader.CBORLimitError("JSON run item limit exceeded")
    # Floats are never coerced to integers. In particular 1e+40 and 1.0 do
    # not become accepted uint values through binary floating-point rounding.
    data = json.loads(text, object_pairs_hook=_unique, parse_constant=_reject_constant,
                      parse_float=lambda _: None, parse_int=lambda n: int(n) if len(n) <= 20 else None)
    return data


def _project(item, path, kind):
    for key in path:
        if type(key) is int and isinstance(item, list) and key < len(item):
            item = item[key]
        elif isinstance(key, str) and isinstance(item, dict) and key in item:
            item = item[key]
        else:
            return None
    if kind == "uint":
        if isinstance(item, str) and re.fullmatch(r"0|[1-9][0-9]{0,19}", item):
            item = int(item)
        if type(item) is int and 0 <= item < 2**64:
            return item
    elif kind == "bool" and type(item) is bool:
        return item
    elif kind == "text" and isinstance(item, str):
        item.encode("utf-8")  # Reject isolated surrogate escapes.
        return item
    elif kind == "bytes":
        if isinstance(item, bytes):
            return item.hex()
        if isinstance(item, str) and len(item) % 2 == 0 and re.fullmatch(r"[a-fA-F0-9]*", item):
            return item.lower()
    return None


def record_value(reader, fields):
    visible = {name: str(v) if type(v) is int and v >= 2**53 else v for name,v in fields.items()}
    return json.dumps({"_alchemy_reader":reader.format, **visible}, separators=(",",":"))


def read_rows(rows, reader, budget):
    results = []
    if reader.format == "cbor" and "parse_cbor" not in budget:
        budget["parse_cbor"] = cbor_reader.CBORBudget()
    for row in rows:
        try:
            value = row["value"]
            raw = bytes.fromhex(value) if reader.input_kind == "bytes" else value.encode("utf-8")
            budget["parse_bytes"] = budget.get("parse_bytes", 8_000_000) - len(raw)
            if budget["parse_bytes"] < 0:
                raise cbor_reader.CBORLimitError("Parser input budget exceeded. Choose fewer blocks")
            if reader.format == "cbor":
                obj = _from_cbor(cbor_reader.decode_cbor(raw, budget["parse_cbor"]))
            else:
                obj = _from_json(raw, budget)
            fields = {}
            for name, path in reader.paths.items():
                item = _project(obj, path, reader.kinds[name])
                if item is not None:
                    if isinstance(item, str):
                        budget["parse_fields"] = budget.get("parse_fields", 32_000_000) - len(item)
                        if budget["parse_fields"] < 0:
                            raise cbor_reader.CBORLimitError("Parsed values exceed the byte budget")
                    fields[name] = item
        except cbor_reader.CBORLimitError:
            raise  # Do not silently claim a complete index if the budget ran out.
        except (ValueError, RecursionError):
            continue
        if fields:
            results.append(dict(row, _fields=fields, value=None))
    return results
