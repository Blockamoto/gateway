"""Alchemy's field shelf, projected from the existing Bitcoin reader.

Run `python alchemy_fields.py` to regenerate the browser catalogue after an edit.
"""
from itertools import groupby
import json
from pathlib import Path

import bitcoin
import script_flow


# Each field has a stable ID in the recipe. The final tuple item, if present,
# aliases an existing wire reader field whose name would otherwise be ambiguous.
_FIELDS = {}


def _group(group, level, specs):
    for key, label, kind, *alias in specs:
        if key in _FIELDS:
            raise ValueError(f"duplicate Alchemy field {key}")
        _FIELDS[key] = (group, level, label, kind, alias[0] if alias else key)


_group("Block", "block", [
    ("block_hash", "Block hash", "hash256"),
    ("transaction_count", "Transaction count", "uint"),
    ("block_size", "Size in bytes", "uint"),
    ("block_weight", "Block weight", "uint"),
    ("block_offset", "Block offset", "uint"),
    ("count_offset", "Count offset", "uint"),
    ("count_length", "Count length", "uint"),
    ("raw_block", "Raw bytes", "bytes"),
    ("decoded_block", "Decoded block (legacy)", "text"),
    ("stored_block", "Fields", "text"),
    ("derived_block", "Derived fields", "text"),
])
_group("Header", "block", [
    ("decoded_header", "Header", "text"),
    ("header_version", "Version", "int", "version"),
    ("previous_hash", "Previous hash", "hash256"),
    ("merkle_root", "Merkle root", "hash256"),
    ("timestamp", "Timestamp", "uint"),
    ("bits", "Target bits", "uint"),
    ("nonce", "Nonce", "uint"),
    ("header_offset", "Header offset", "uint", "offset"),
    ("header_length", "Header length", "uint", "length"),
    ("header_bytes", "Header bytes", "bytes"),
])
_group("Block", "block", [
    ("height", "Block height", "uint"),
    ("difficulty_period", "Difficulty period", "uint"),
    ("halving_era", "Halving era", "uint"),
    ("subsidy_sats", "Subsidy", "uint"),
])
_group("Transaction", "tx", [
    ("decoded_tx", "Transactions", "text"),
    ("txid", "Transaction ID", "hash256"),
    ("tx_index", "Transaction number", "uint"),
    ("wtxid", "Witness transaction ID", "hash256"),
    ("tx_version", "Version", "int", "version"),
    ("coinbase", "Coinbase", "bool"),
    ("input_count", "Input count", "uint"),
    ("output_count", "Output count", "uint"),
    ("has_witness", "Has witness", "bool"),
    ("marker", "SegWit marker", "uint"),
    ("flag", "SegWit flag", "uint"),
    ("locktime", "Lock time", "uint"),
    ("tx_offset", "Transaction offset", "uint", "offset"),
    ("tx_length", "Transaction length", "uint", "length"),
    ("stripped_size", "Stripped size", "uint"),
    ("tx_weight", "Weight", "uint", "weight"),
    ("tx_bytes", "Transaction bytes", "bytes"),
    ("tx_stripped_bytes", "Bytes without witness", "bytes"),
])
_group("Input", "input", [
    ("decoded_input", "Inputs", "text"),
    ("input_index", "Input number", "uint"),
    ("prev_txid", "Previous transaction ID", "hash256"),
    ("prev_vout", "Previous output number", "uint"),
    ("script_sig", "Unlocking script", "bytes"),
    ("sequence", "Sequence", "uint"),
    ("input_offset", "Input offset", "uint", "offset"),
    ("input_length", "Input length", "uint", "length"),
    ("input_script_offset", "Script offset", "uint", "script_offset"),
    ("input_script_length", "Script length", "uint", "script_length"),
    ("input_bytes", "Input bytes", "bytes"),
    ("witness_count", "Witness item count", "uint"),
    ("witness_stack", "Encoded witness stack", "bytes"),
])
_group("Output", "output", [
    ("decoded_output", "Outputs", "text"),
    ("value_sats", "Amount", "uint"),
    ("script_pubkey", "Locking script", "bytes"),
    ("output_index", "Output number", "uint"),
    ("output_offset", "Output offset", "uint", "offset"),
    ("output_length", "Output length", "uint", "length"),
    ("output_script_offset", "Script offset", "uint", "script_offset"),
    ("output_script_length", "Script length", "uint", "script_length"),
    ("output_bytes", "Output bytes", "bytes"),
])
_group("Witness", "witness", [
    ("decoded_witness", "Witness items", "text"),
    ("witness_item", "Item bytes", "bytes", "data"),
    ("witness_index", "Item number", "uint", "item_index"),
    ("witness_offset", "Item offset", "uint", "offset"),
    ("witness_length", "Encoded item length", "uint", "length"),
    ("witness_data_offset", "Data offset", "uint", "data_offset"),
    ("witness_data_length", "Data length", "uint", "data_length"),
    ("witness_encoded", "Length and data", "bytes"),
    ("script_candidate", "Taproot script candidate", "bool"),
])
for _parent, _title in [("input", "Input script"), ("output", "Output script"),
                        ("witness", "Witness script candidate")]:
    _group(_title, "token", [
        ("decoded_" + _parent + "_script", _title + " instructions", "text", "decoded_token"),
        (_parent + "_opcode", "Opcode", "uint", "opcode"),
        (_parent + "_push", "Pushed data", "bytes", "push"),
        (_parent + "_push_length", "Push length", "uint", "push_length"),
        (_parent + "_push_prefix", "Length prefix bytes", "bytes", "push_prefix"),
        (_parent + "_is_push", "Pushes data", "bool", "is_push"),
        (_parent + "_token_index", "Token number", "uint", "token_index"),
        (_parent + "_token_offset", "Token offset", "uint", "offset"),
        (_parent + "_token_length", "Token length", "uint", "length"),
        (_parent + "_token_bytes", "Token bytes", "bytes", "bytes"),
        (_parent + "_token_error", "Malformed push", "bool", "error"),
    ])


# These are projections of serialized fields only. A transaction ID, derived
# height, or stripped transaction has no single source span in the block.
_HEADER_SPANS = {
    "decoded_header": (0, 80), "header_version": (0, 4), "previous_hash": (4, 36),
    "merkle_root": (36, 68), "timestamp": (68, 72), "bits": (72, 76), "nonce": (76, 80),
}
_WIRE = set(_HEADER_SPANS) | {
    "stored_block", "transaction_count", "decoded_tx", "tx_version", "marker", "flag",
    "input_count", "output_count", "locktime", "decoded_input", "prev_txid", "prev_vout",
    "input_script_length", "script_sig", "sequence", "witness_count", "witness_stack",
    "decoded_output", "value_sats", "output_script_length", "script_pubkey",
    "decoded_witness", "witness_data_length", "witness_item",
}
for _parent in ("input", "output", "witness"):
    _WIRE.update(("decoded_" + _parent + "_script", _parent + "_opcode", _parent + "_push",
                  _parent + "_push_length", _parent + "_push_prefix"))

# A source projection is a first-class ingredient. It therefore works with
# filters, saved fields and the normal sparse coordinate/collection machinery.
_SOURCES = {}
for _field in sorted(_WIRE):
    _title, _level, _label, _, _ = _FIELDS[_field]
    for _mode, _kind in (("bytes", "bytes"), ("offset", "uint")):
        _id = "source_" + _mode + "_" + _field
        _SOURCES[_id] = (_field, _mode)
        _group(_title, _level, [(_id, _label + " · " + _mode, _kind)])


def field_info(field):
    if not isinstance(field, str) or field not in _FIELDS:
        raise ValueError(f"Unknown Alchemy field: {field}")
    _, level, _, kind, _ = _FIELDS[field]
    return level, kind


def field_parent(field):
    if field_info(field)[0] == "token":
        if field in _SOURCES:
            field = _SOURCES[field][0]
        return field.removeprefix("decoded_").split("_", 1)[0]
    return None


def _json(value):
    return json.dumps(value, separators=(",", ":"))


def _project(row, *keys):
    return {key: row[key] for key in keys}


def _header(block):
    return _project(block.header, "version", "previous_hash", "merkle_root", "timestamp", "bits", "nonce")


def _output(row):
    return _project(row, "value_sats", "script_length", "script_pubkey")


def _item(row):
    return _project(row, "data_length", "data")


def _inputs(block):
    # Witness stacks follow the outputs on the wire. Attach each to its input
    # by original position, including empty stacks in SegWit transactions.
    witness = iter(block.witness)
    item = next(witness, None)
    for row in block.inputs:
        data = _project(row, "prev_txid", "prev_vout", "script_length", "script_sig", "sequence")
        if block.transactions[row["tx_index"]]["has_witness"]:
            stack = []
            while (item is not None and item["tx_index"] == row["tx_index"]
                   and item["input_index"] == row["input_index"]):
                stack.append(_item(item))
                item = next(witness, None)
            data.update(witness_count=len(stack), witness=stack)
        yield row, data


def _transactions(block):
    inputs, outputs = _inputs(block), iter(block.outputs)
    for row in block.transactions:
        data = {"version": row["version"]}
        if row["has_witness"]:
            data.update(marker=0, flag=1)
        data.update(input_count=row["input_count"],
                    inputs=[next(inputs)[1] for _ in range(row["input_count"])],
                    output_count=row["output_count"],
                    outputs=[_output(next(outputs)) for _ in range(row["output_count"])],
                    locktime=row["locktime"])
        yield row, data


def _block_value(raw, height, block, key):
    if key in block.header:
        return block.header[key]
    if key == "stored_block":
        return _json({"header": _header(block), "transaction_count": len(block.transactions),
                      "transactions": [tx for _, tx in _transactions(block)]})
    if key == "decoded_header":
        return _json(_header(block))
    if key == "derived_block":
        names = ("block_hash", "block_size", "block_weight", "height", "difficulty_period",
                 "halving_era", "subsidy_sats")
        return _json({name: _block_value(raw, height, block, name) for name in names})
    if key == "decoded_block":
        # Preserve serialized order, including empty witness stacks. A child
        # inherits its parent's identity rather than repeating hashes per item.
        def child(row):
            return {k: v for k, v in row.items() if k not in ("block_hash", "tx_index", "txid")}
        txs = [dict(tx, inputs=[], outputs=[]) for tx in block.transactions]
        for tx in txs:
            tx.pop("block_hash")
            if tx["has_witness"]:
                tx.update(marker=0, flag=1)
        for row in block.inputs:
            txs[row["tx_index"]]["inputs"].append(dict(child(row), witness=[]))
        for row in block.outputs:
            txs[row["tx_index"]]["outputs"].append(child(row))
        for row in block.witness:
            txs[row["tx_index"]]["inputs"][row["input_index"]]["witness"].append(child(row))
        decoded = {"header": block.header, "transaction_count": len(txs), "transactions": txs,
                   "block_size": len(raw), "block_weight": block.checks["weight"],
                   "count_offset": 80, "count_length": txs[0]["offset"] - 80, "block_offset": 0}
        if type(height) is int and height >= 0:
            for name in ("height", "difficulty_period", "halving_era", "subsidy_sats"):
                decoded[name] = _block_value(raw, height, block, name)
        return json.dumps(decoded, separators=(",", ":"))
    if key == "raw_block":
        return raw.hex()
    if key == "header_bytes":
        return raw[:80].hex()
    if key == "block_weight":
        return block.checks["weight"]
    if key == "block_size":
        return len(raw)
    if key == "transaction_count":
        return len(block.transactions)
    if key == "block_offset":
        return 0
    if key == "count_offset":
        return 80
    if key == "count_length":
        return block.transactions[0]["offset"] - 80
    if type(height) is not int or height < 0:
        raise ValueError("Chain fields need an anchored mainnet height")
    # Zero-based periods on Bitcoin mainnet. This is the subsidy ceiling,
    # not the actual amount claimed by the miner and not transaction fees.
    era = height // 210_000
    return {"height": height, "difficulty_period": height // 2016,
            "halving_era": era, "subsidy_sats": 5_000_000_000 >> min(era, 64)}[key]


def _stacks(raw, block, encoded, span=False):
    """Walk already-parsed item boundaries; empty stacks have no item rows."""
    it = iter(block.witness)
    for tx in block.transactions:
        if not tx["has_witness"]:
            if not encoded and not span:
                for i in range(tx["input_count"]):
                    yield dict(tx, input_index=i), 0
            continue
        cursor = bitcoin.Cursor(raw)
        # Stripped serialization includes the final four lock-time bytes,
        # and omits the two bytes for the SegWit marker and flag.
        cursor.pos = tx["offset"] + tx["stripped_size"] - 2
        for i in range(tx["input_count"]):
            start = cursor.pos
            count = cursor.compact_size()
            count_end = cursor.pos
            for _ in range(count):
                item = next(it)
                cursor.pos = item["offset"] + item["length"]
            if span:
                yield dict(tx, input_index=i), start, cursor.pos if encoded else count_end
                continue
            value = raw[start:cursor.pos].hex() if encoded else count
            yield dict(tx, input_index=i), value


def _labelled_items(block):
    for _, rows in groupby(block.witness, lambda row: (row["tx_index"], row["input_index"])):
        stack = [row.copy() for row in rows]
        script_flow.label_scripts(stack)
        yield from stack


def _tokens(script):
    # Coinbase data and output scripts can end in a malformed push. Expose
    # that remainder once, without turning its payload into fake instructions.
    end = 0
    try:
        for op, data, start, end in script_flow.tokens(script):
            yield op, data, start, end, False
    except ValueError:
        yield script[end], None, end, len(script), True


def _script_values(block, parent, key, span=False):
    if parent == "witness":
        records = ((row, "data", "data_offset") for row in _labelled_items(block)
                   if row["script_candidate"])
    elif parent == "output":
        records = ((row, "script_pubkey", "script_offset") for row in block.outputs)
    else:
        records = ((row, "script_sig", "script_offset") for row in block.inputs)
    for row, data_key, offset_key in records:
        script = bytes.fromhex(row[data_key])
        for n, (op, data, start, end, error) in enumerate(_tokens(script)):
            token = (op, data, start, end)
            if span:
                bounds = _instruction_span(key, token)
                if bounds is not None:
                    yield dict(row, token_index=n), row[offset_key] + bounds[0], row[offset_key] + bounds[1]
                continue
            source = (script, row[offset_key], error)
            value = _instruction_value(key, token, source, n)
            if value is None:
                continue
            result = dict(row, token_index=n)
            if key == "decoded_token":
                # These references stay private. Filtering and branching retain
                # the original bytes without reparsing the script or display text.
                result["_token"] = token
                result["_script_source"] = source
            yield result, value


def _instruction_span(key, token):
    op, data, start, end = token
    if key in ("push", "push_length", "push_prefix"):
        if data is None:
            return None
        # For direct pushes the opcode itself encodes the length. Only
        # OP_PUSHDATA1/2/4 have extra little-endian prefix bytes.
        payload = end - len(data)
        if key == "push":
            return payload, end
        if key == "push_prefix" or op >= 76:
            start += 1
        return start, payload
    return start, start + 1 if key == "opcode" else end


def _instruction_value(key, token, source, index):
    op, data, start, end = token
    script, base, error = source
    if key == "decoded_token":
        record = {"opcode": op}
        if data is not None:
            record["push"] = data.hex()
        if error:
            record.update(error=True, remainder=script[start + 1:end].hex())
        return _json(record)
    if key == "push_length":
        return len(data) if data is not None else None
    if key in ("bytes", "push", "push_prefix"):
        bounds = _instruction_span(key, token)
        return script[bounds[0]:bounds[1]].hex() if bounds is not None else None
    return {"opcode": op, "token_index": index, "is_push": data is not None,
            "offset": base + start, "length": end - start, "error": error}[key]


def project_instruction(rows, field):
    """Use the same projection for filtered instructions as for direct reads."""
    key = _FIELDS[field][-1]
    for row in rows:
        value = _instruction_value(key, row["_token"], row["_script_source"], row["token_index"])
        if value is not None:
            result = dict(row, value=value)
            del result["_token"], result["_script_source"]
            yield result


def _wire_values(raw, block, field, level, mode):
    for row, start, end in _wire_spans(raw, block, field, level):
        yield row, start if mode == "offset" else raw[start:end].hex()


def _wire_spans(raw, block, field, level):
    """Half-open intervals in the original block, including CompactSize prefixes
    only when the prefix itself or the complete enclosing record is requested.
    """
    if level == "block":
        if field == "stored_block":
            yield None, 0, len(raw)
        elif field == "transaction_count":
            yield None, 80, block.transactions[0]["offset"]
        else:
            yield None, *_HEADER_SPANS[field]
        return
    if level == "token":
        yield from _script_values(block, field_parent(field), _FIELDS[field][-1], span=True)
        return
    if field in ("witness_stack", "witness_count"):
        # A non-SegWit input has no witness-count byte, even though the
        # interpreted count conventionally evaluates to zero for this case.
        yield from _stacks(raw, block, field == "witness_stack", span=True)
        return
    rows = {"tx": block.transactions, "input": block.inputs,
            "output": block.outputs, "witness": block.witness}[level]
    first_input = first_output = 0
    for row in rows:
        start = row["offset"]
        end = start + row["length"]
        if field in ("decoded_input", "decoded_output", "decoded_tx", "decoded_witness"):
            # Input wire records exclude the discontiguous witness stacks.
            yield row, start, end
        elif field == "tx_version":
            yield row, start, start + 4
        elif field in ("marker", "flag"):
            if row["has_witness"]:
                pos = start + (4 if field == "marker" else 5)
                yield row, pos, pos + 1
        elif field == "input_count":
            yield row, start + (6 if row["has_witness"] else 4), block.inputs[first_input]["offset"]
            first_input += row["input_count"]
        elif field == "output_count":
            first_input += row["input_count"]
            last = block.inputs[first_input - 1]
            yield row, last["offset"] + last["length"], block.outputs[first_output]["offset"]
            first_output += row["output_count"]
        elif field in ("sequence", "locktime"):
            yield row, end - 4, end
        elif field == "prev_txid":
            yield row, start, start + 32
        elif field == "prev_vout":
            yield row, start + 32, start + 36
        elif field in ("input_script_length", "output_script_length"):
            yield row, start + (36 if level == "input" else 8), row["script_offset"]
        elif field in ("script_sig", "script_pubkey"):
            yield row, row["script_offset"], row["script_offset"] + row["script_length"]
        elif field == "value_sats":
            yield row, start, start + 8
        elif field == "witness_data_length":
            yield row, start, row["data_offset"]
        elif field == "witness_item":
            yield row, row["data_offset"], end
        else:
            raise ValueError(f"No source span for {field}")


def _values(raw, block, field, level, key):
    if level == "token":
        yield from _script_values(block, field_parent(field), key)
        return
    if key in ("decoded_tx", "decoded_input"):
        for row, data in (_transactions(block) if key == "decoded_tx" else _inputs(block)):
            yield row, _json(data)
        return
    if key in ("witness_stack", "witness_count"):
        yield from _stacks(raw, block, key == "witness_stack")
        return
    records = {"tx": block.transactions, "input": block.inputs,
               "output": block.outputs, "witness": block.witness}[level]
    if key == "script_candidate":
        records = _labelled_items(block)
    for row in records:
        if key == "decoded_output":
            value = _json(_output(row))
        elif key == "decoded_witness":
            value = _json(_item(row))
        elif key in ("marker", "flag"):
            if not row["has_witness"]:
                continue
            value = raw[row["offset"] + (4 if key == "marker" else 5)]
        elif key == "tx_stripped_bytes":
            start = row["offset"]
            end = start + row["length"]
            if row["has_witness"]:
                # Version + input and output vectors + lock time. Skip marker,
                # flags and all stacks so hashing this projection gives txid.
                base_end = start + row["stripped_size"] - 2
                value = (raw[start:start + 4] + raw[start + 6:base_end] + raw[end - 4:end]).hex()
            else:
                value = raw[start:end].hex()
        elif key in ("tx_bytes", "input_bytes", "output_bytes", "witness_encoded"):
            value = raw[row["offset"]:row["offset"] + row["length"]].hex()
        else:
            value = row[key]
        yield row, value


def extract(raw, height, field, block=None):
    """Return one selected field plus the exact position of each original row."""
    level, _ = field_info(field)
    key = _FIELDS[field][-1]
    if block is None:
        block = bitcoin.parse_block(raw, selected_mainnet_height=height)
    base = {"height": height, "block_hash": block.header["block_hash"]}
    if field in _SOURCES:
        original, mode = _SOURCES[field]
        values = _wire_values(raw, block, original, level, mode)
        if level == "block":
            return [dict(base, value=next(values)[1])]
    elif level == "block":
        return [dict(base, value=_block_value(raw, height, block, key))]
    else:
        values = _values(raw, block, field, level, key)
    rows = []
    for row, value in values:
        if len(rows) >= 100_000:
            raise ValueError("Alchemy field exceeds the 100,000 row budget for this block")
        tx = block.transactions[row["tx_index"]]
        result = dict(base, value=value, tx_index=tx["tx_index"], txid=tx["txid"],
                      coinbase=tx["coinbase"])
        for coord in ("input_index", "output_index", "item_index", "token_index", "_token", "_script_source"):
            if coord in row:
                result[coord] = row[coord]
        rows.append(result)
    return rows



def catalogue():
    kinds = {"uint": "number", "int": "number", "hash256": "hex",
             "bool": "bool", "bytes": "hex", "text": "text"}
    for key, (group, level, label, kind, _) in _FIELDS.items():
        field = dict(id=key, group=group, label=label, type="sats" if key in ("value_sats", "subsidy_sats") else kinds[kind],
                     level=level)
        if level == "token":
            field["parent"] = field_parent(key)
        if key in _WIRE:
            field.update(sourceBytes="source_bytes_" + key, sourceOffset="source_offset_" + key)
        elif key in _SOURCES:
            original, mode = _SOURCES[key]
            field.update(sourceOf=original, sourceKind=mode, hidden=True)
        yield field


def browser_catalogue():
    rows = [json.dumps(row, separators=(",", ":")) for row in catalogue()]
    return ("// Generated by experiment-b/alchemy_fields.py. Edit the field shelf there.\n"
            "window.GatewayAlchemyFields = [\n  " + ",\n  ".join(rows) + "\n];\n")


if __name__ == "__main__":
    path = Path(__file__).resolve().parents[1] / "ui/shell/alchemy-fields.js"
    path.write_text(browser_catalogue(), encoding="utf-8", newline="\n")
