"""Read protocol messages from a parsed mainnet block, without asserting ownership.

Wire formats follow ord's runestone.rs, Counterparty Core's gettxinfo, issuance
and messagetype readers, and stampchain-io/btc_stamps transaction_utils.
No fetching, rendering, template execution or previous-output lookups.
"""
import base64
from collections import defaultdict
import json

from alchemy_parse import _from_cbor
from cbor_reader import decode_cbor
from script_flow import tokens

_COMMON = dict(tx_index="uint", txid="hash256", output_index="uint",
               event="text", carrier="text", payload="bytes")
MODES = {
    "counterparty": dict(_COMMON, message_id="uint", asset="text", quantity="text",
                         description="text"),
    "stamps": dict(_COMMON, asset="text", content_type="text", content="bytes", protocol="text"),
    "runes": dict(_COMMON, rune_id="text", rune="text", amount="text", destination="uint",
                  symbol="text", divisibility="uint", flaw="text", details="text"),
}


def _pushes(script):
    data = bytearray()
    for _, chunk, *_ in tokens(script):
        if chunk is None:
            raise ValueError("non-push opcode")
        data.extend(chunk)
    return bytes(data)


def _integers(payload):
    number = shift = 0
    for byte in payload:
        if shift > 126 or (shift == 126 and byte & 0x7c):
            raise ValueError("varint overflow")
        number |= (byte & 127) << shift
        if byte < 128:
            yield number
            number = shift = 0
        else:
            shift += 7
    if shift:
        raise ValueError("unterminated varint")


def _rune_name(number, spacers):
    letters = []
    while number >= 0:
        number, digit = divmod(number, 26)
        letters.append(chr(65 + digit))
        number -= 1
    return "".join(("\u2022" if i and spacers & (1 << (i-1)) else "") + letter
                   for i, letter in enumerate(reversed(letters)))


def _rune_id(block, tx):
    if block >= 1 << 64 or tx >= 1 << 32 or (block == 0 and tx):
        raise ValueError("invalid rune ID")
    return f"{block}:{tx}"


class _EdictLimit(ValueError):
    pass


def _runestone(payload, count, height, index):
    values = iter(_integers(payload))
    fields = {}
    edicts = []
    for tag in values:
        if tag == 0:
            block = tx = 0
            for delta in values:
                pos, amount, dest = (next(values, None) for _ in range(3))
                if dest is None:
                    raise ValueError("trailing integers")
                block += delta
                tx = pos if delta else tx + pos
                # count itself is the special distribute-across-outputs value.
                if dest > count:
                    raise ValueError("invalid edict output")
                edicts.append(dict(event="edict", rune_id=_rune_id(block, tx),
                                   amount=str(amount), destination=dest))
                if len(edicts) > 150_000:
                    raise _EdictLimit("Too many runestone edicts in one transaction")
            break
        value = next(values, None)
        if value is None:
            raise ValueError("truncated field")
        if tag % 2 and tag not in (1, 3, 5):
            continue
        if tag not in (1, 2, 3, 4, 5, 6, 8, 10, 12, 14, 16, 18, 20, 22):
            raise ValueError("unknown even tag")
        group = fields.setdefault(tag, [])
        if not group or tag == 20 and len(group) == 1:
            group.append(value)
        elif tag % 2 == 0:
            raise ValueError("duplicate even tag")

    def take(tag, default=None):
        return fields.pop(tag, [default])[0]

    events = []
    flags = take(2, 0)
    if flags & 1:
        event = dict(event="etching", rune_id=_rune_id(height, index))
        rune, spacers, symbol, divisibility = take(4), take(3, 0), take(5), take(1, 0)
        if rune is not None:
            event["rune"] = _rune_name(rune, spacers if spacers < 1 << 27 else 0)
        if symbol is not None and symbol <= 0x10ffff and not 0xd800 <= symbol <= 0xdfff:
            event["symbol"] = chr(symbol)
        event["divisibility"] = divisibility if divisibility <= 38 else 0
        premine = take(6, 0)
        event["amount"] = str(premine)
        terms = {"turbo": bool(flags & 4)}
        if flags & 2:
            cap, amount = take(8), take(10)
            if premine + (cap or 0) * (amount or 0) >= 1 << 128:
                raise ValueError("supply overflow")
            for key, value in (("cap", cap), ("mint_amount", amount)):
                if value is not None:
                    terms[key] = str(value)
            for tag, key in ((12, "height_start"), (14, "height_end"),
                             (16, "offset_start"), (18, "offset_end")):
                n = take(tag)
                if n is not None:
                    if n >= 1 << 64:
                        raise ValueError("invalid mint terms")
                    terms[key] = str(n)
        event["details"] = ", ".join(f"{k}={v}" for k, v in terms.items())
        events.append(event)
        flags &= ~7
    if flags:
        raise ValueError("unknown flag")
    if 20 in fields:
        mint = fields.pop(20)
        if len(mint) != 2:
            raise ValueError("incomplete mint")
        events.append(dict(event="mint", rune_id=_rune_id(*mint)))
    pointer = take(22)
    if pointer is not None:
        if pointer >= count:
            raise ValueError("invalid pointer")
        events.append(dict(event="pointer", destination=pointer))
    if any(tag % 2 == 0 for tag in fields):
        raise ValueError("unused even tag")
    return events + edicts or [dict(event="runestone")]


def _runes(outputs, height, index):
    for n, script in outputs:
        if not script.startswith(b"\x6a\x5d"):
            continue
        payload = b""
        try:
            payload = _pushes(script[2:])
            events = _runestone(payload, len(outputs), height, index)
        except _EdictLimit:
            raise
        except ValueError as err:
            events = [dict(event="cenotaph", flaw=str(err))]
        # One payload per transaction. Repeating it for every edict would
        # turn a bounded script into quadratic storage.
        events[0]["payload"] = payload.hex()
        for event in events:
            event.update(output_index=n, carrier="OP_RETURN OP_13")
        return events
    return []


_XCP = b"CNTRPRTY"
_NAMES = {
    0: "send", 2: "enhanced_send", 3: "mpma", 4: "sweep", 10: "order",
    11: "btcpay", 12: "dispenser", 13: "dispense", 20: "issuance",
    21: "subasset_issuance", 22: "issuance", 23: "subasset_issuance",
    30: "broadcast", 40: "bet", 50: "dividend", 60: "burn", 70: "cancel",
    80: "rps", 81: "rpsresolve", 90: "fairminter", 91: "fairmint",
    100: "utxo", 101: "attach", 102: "detach", 110: "destroy",
}


def _mask(key, length):
    """Counterparty's historical ARC4 obfuscation restarts on each output."""
    table = list(range(256))
    j = 0
    for i in range(256):
        j = (j + table[i] + key[i % len(key)]) & 255
        table[i], table[j] = table[j], table[i]
    i = j = 0
    result = bytearray()
    for _ in range(length):
        i = (i + 1) & 255
        j = (j + table[i]) & 255
        table[i], table[j] = table[j], table[i]
        result.append(table[(table[i] + table[j]) & 255])
    return result


def _multisig(script):
    if not (script and 81 <= script[0] <= 83 and script[-2:] in (b"\x52\xae", b"\x53\xae")
            and len(script) <= 205):
        return
    try:
        keys = [k for _, k, *_ in tokens(script[1:-2])]
    except ValueError:
        return
    if len(keys) == script[-2]-80 and all(k and len(k) in (33, 65) for k in keys):
        return keys


def _asset(value):
    if value in (0, 1):
        return ("BTC", "XCP")[value]
    if value >= 26 ** 12 + 1:
        return "A" + str(value)
    if value < 26 ** 3:
        return str(value)
    name = ""
    while value:
        value, unit = divmod(value, 26)
        name = chr(65 + unit) + name
    return name


def _message(raw, height):
    if not raw:
        return
    width = 1 if raw[0] and height >= 489956 else 4
    if len(raw) <= width:
        return
    kind = int.from_bytes(raw[:width], "big")
    body = raw[width:]
    row = dict(message_id=kind, event=_NAMES.get(kind, "unknown"), payload=raw.hex())
    if kind not in (0, 2, 20, 21, 22, 23):
        return row
    if height >= 902000 and kind and 0x80 <= body[0] <= 0x9f:
        try:
            items = _from_cbor(decode_cbor(body))
        except ValueError:
            items = None
        size = 4 if kind == 2 else 9 if kind in (21, 23) else 7
        if (isinstance(items, list) and len(items) == size and
                all(type(x) is int and 0 <= x < 1 << 64 for x in items[:2])):
            row.update(asset=_asset(items[0]), quantity=str(items[1]))
            if kind != 2:
                desc = items[-1]
                if isinstance(desc, bytes):
                    desc = desc.decode("utf-8", "replace")
                if isinstance(desc, str):
                    row["description"] = desc
            return row
    if len(body) < 16 or kind == 0 and len(body) != 16 or kind == 2 and len(body) < 37:
        return
    row.update(asset=_asset(int.from_bytes(body[:8], "big")),
               quantity=str(int.from_bytes(body[8:16], "big")))
    if kind in (20, 21, 22, 23):
        if kind in (21, 23):
            start = 20 if height >= 753500 else 18
            if len(body) < start:
                return
            start += body[start-1]
        else:
            start = 19 if height >= 753500 else 26 if height >= 283272 else 17
        if len(body) < start:
            return
        desc = body[start:]
        if height < 745825 and kind in (20, 22) and 0 < len(desc) <= 42:
            desc = desc[1:1+desc[0]]
        row["description"] = desc.decode("utf-8", "replace")
    return row



def _counterparty(outputs, key, height, witness):
    chunks, carriers, first = [], [], None
    mask = b""

    def unmask(raw):
        nonlocal mask
        if not key:
            return b""
        if len(mask) < len(raw):
            mask = _mask(key, max(64, len(raw)))
        return bytes(a ^ b for a, b in zip(raw, mask))

    for n, script in outputs:
        if script[:1] == b"\x6a":
            try:
                chunk = _pushes(script[1:])
            except ValueError:
                continue
            carrier = "OP_RETURN"
            if not chunk.startswith(_XCP):
                chunk = unmask(chunk)
        elif len(script) == 25 and script[:3] == b"\x76\xa9\x14" and script[-2:] == b"\x88\xac":
            carrier = "P2PKH"
            framed = unmask(script[3:23])
            if not framed or framed[0] >= len(framed):
                continue
            chunk = framed[1:1+framed[0]]
        elif (keys := _multisig(script)):
            carrier = "multisig"
            if height < 333500 and len(keys) == 2:
                part = keys[1]
                chunk = part[1:1+part[0]]
                if chunks:
                    chunk = _XCP + chunk
            else:
                framed = unmask(b"".join(k[1:-1] for k in keys[:-1]))
                if not framed or framed[0] >= len(framed):
                    continue
                chunk = framed[1:1+framed[0]]
        else:
            continue
        if not chunk.startswith(_XCP):
            continue
        if first is None:
            first = n
        chunks.append(chunk[len(_XCP):])
        if carrier not in carriers:
            carriers.append(carrier)
    if not chunks:
        return
    raw = b"".join(chunks)
    if not raw and height >= 902000 and len(witness) == 3:
        # Canonical reveal shape only. Authentication also requires prevouts.
        leaf = bytes.fromhex(witness[1]["data"])
        if len(leaf) >= 37 and leaf[:2] == b"\x00\x63" and leaf[-35:-33] == b"\x68\x20" and leaf[-1] == 172:
            try:
                raw = _pushes(leaf[2:-35]).removeprefix(_XCP)
                carriers.append("witness")
            except ValueError:
                return
    row = _message(raw, height)
    if row:
        row.update(output_index=first, carrier=" + ".join(carriers))
        return row


def _content(data):
    for signature, mime in ((b"\x89PNG\r\n\x1a\n", "image/png"), (b"\xff\xd8\xff", "image/jpeg"),
                            (b"GIF87a", "image/gif"), (b"GIF89a", "image/gif"),
                            (b"\x00asm", "application/wasm"), (b"ID3", "audio/mpeg")):
        if data.startswith(signature):
            return "STAMP", mime
    if data.startswith(b"RIFF") and data[8:12] == b"WEBP":
        return "STAMP", "image/webp"
    if data.lstrip().startswith(b"<svg"):
        return "STAMP", "image/svg+xml"
    try:
        text = data.decode("utf-8")
    except UnicodeDecodeError:
        return "STAMP", "application/octet-stream"
    if text.lstrip().startswith(("{", "[")):
        try:
            obj = json.loads(text)
            p = obj.get("p", obj.get("P")) if isinstance(obj, dict) else None
            if isinstance(p, str) and p.upper() in ("SRC-20", "SRC-721", "SRC-721R", "SRC-101"):
                return p.upper(), "application/json"
            return "STAMP", "application/json"
        except (ValueError, RecursionError):
            pass
    return "STAMP", "text/plain" if text.isprintable() else "application/octet-stream"


def _stamps(outputs, key, height, witness):
    message = _counterparty(outputs, key, height, witness)
    description = message.get("description", "") if message else ""
    witness_hashes = [(n, s[2:]) for n, s in outputs if len(s) == 34 and s.startswith(b"\x00\x20")]
    marker = description.lower().find("stamp:")
    if marker != -1:
        encoded = description[marker+6:].strip().split(";", 1)[-1].strip()
        carrier = message["carrier"]
        if witness_hashes and height >= 833000:
            # Classic OLGA inscriptions carry the actual file outside the
            # issuance description, prefixed by its two-byte big-endian length.
            data = b"".join(part for _, part in witness_hashes)
            size = int.from_bytes(data[:2], "big")
            if not 0 < size <= len(data)-2:
                return []
            content = data[2:2+size]
            carrier += " + P2WSH"
        else:
            try:
                content = base64.b64decode(encoded, validate=True)
            except ValueError:
                return []
        if not content:
            return []
        protocol, mime = _content(content)
        return [dict(event="issuance", output_index=message["output_index"], asset=message["asset"],
                     carrier=carrier, payload=message["payload"], content=content.hex(),
                     protocol=protocol, content_type=mime)]
    p2wsh = [(n, data) for n, data in witness_hashes if n]
    if height < 793068:
        return []
    if p2wsh and height >= 865000:
        index, carrier = p2wsh[0][0], "P2WSH"
        raw = b"".join(k for _, k in p2wsh)
    else:
        parts = [(n, keys) for n, s in outputs if s[:1] == b"\x51" and
                 (keys := _multisig(s)) and len(keys) == 3]
        if not key or not parts:
            return []
        index, carrier = parts[0][0], "multisig"
        raw = b"".join(k[1:-1] for _, keys in parts for k in keys[:-1])
        raw = bytes(a ^ b for a, b in zip(raw, _mask(key, len(raw))))
    size = int.from_bytes(raw[:2], "big")
    if size <= 6 or size > len(raw)-2 or raw[2:8] != b"stamp:":
        return []
    content = raw[8:2+size]
    protocol, mime = _content(content)
    return [dict(event="message", output_index=index, carrier=carrier,
                 payload=raw[2:2+size].hex(), content=content.hex(), content_type=mime,
                 protocol=protocol)]


def resolve(block, height, mode):
    """Return typed message events in wire order. Integer token amounts stay exact as text."""
    if mode not in MODES:
        raise ValueError("Unknown protocol reader")
    if height < {"counterparty": 278270, "stamps": 779652, "runes": 840000}[mode]:
        return []
    outputs = defaultdict(list)
    for record in block.outputs:
        outputs[record["tx_index"]].append((record["output_index"], bytes.fromhex(record["script_pubkey"])))
    by_input, witness = {}, defaultdict(list)
    if mode != "runes":
        by_input = {r["tx_index"]: bytes.fromhex(r["prev_txid"]) for r in block.inputs if r["input_index"] == 0}
        for item in block.witness:
            if item["input_index"] == 0:
                witness[item["tx_index"]].append(item)
    result = []
    for tx in block.transactions:
        index = tx["tx_index"]
        scripts = outputs[index]
        if mode == "runes":
            rows = _runes(scripts, height, index)
        elif tx.get("coinbase"):
            continue
        elif mode == "counterparty":
            message = _counterparty(scripts, by_input.get(index), height, witness[index])
            rows = [message] if message else []
        else:
            rows = _stamps(scripts, by_input.get(index), height, witness[index])
        for row in rows:
            row.update(tx_index=index, txid=tx["txid"])
            result.append(row)
            if len(result) > 150_000:
                raise ValueError("Protocol reader exceeds the result row limit")
    return result
