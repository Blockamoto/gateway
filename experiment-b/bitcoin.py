"""Ordered Bitcoin wire readers and block-local integrity checks (standard library only)."""

from dataclasses import dataclass, field
from hashlib import sha256

MAX_BLOCK_BYTES = 4_000_000
MAX_ROWS = 150_000  # Local materialization budget shared by all vectors.
MAX_MONEY = 2_100_000_000_000_000
MAINNET_POW_LIMIT = 0xFFFF << (8 * (0x1D - 3))
MAINNET_SEGWIT_HEIGHT = 481824
COORD = {"block_hash": "hash256", "offset": "uint", "length": "uint"}
TX_COORD = {**COORD, "tx_index": "uint", "txid": "hash256"}
SCHEMAS = {
    "headers": {**COORD, "version": "int", "previous_hash": "hash256",
                "merkle_root": "hash256", "timestamp": "uint", "bits": "uint", "nonce": "uint"},
    "transactions": {**TX_COORD, "wtxid": "hash256", "version": "int", "has_witness": "bool",
                     "input_count": "uint", "output_count": "uint", "locktime": "uint",
                     "stripped_size": "uint", "weight": "uint", "coinbase": "bool"},
    "inputs": {**TX_COORD, "input_index": "uint", "prev_txid": "hash256", "prev_vout": "uint",
               "script_offset": "uint", "script_length": "uint", "script_sig": "bytes",
               "sequence": "uint"},
    "outputs": {**TX_COORD, "output_index": "uint", "value_sats": "uint",
                "script_offset": "uint", "script_length": "uint", "script_pubkey": "bytes"},
    "witness": {**TX_COORD, "input_index": "uint", "item_index": "uint", "item_count": "uint",
                "data_offset": "uint", "data_length": "uint", "data": "bytes"},
}


class DecodeError(ValueError):
    """A field did not fit, was noncanonical, or failed a block-local integrity check."""


def hash256(data):
    return sha256(sha256(data).digest()).digest()


def display_hash(digest):
    return digest[::-1].hex()


class Cursor:
    def __init__(self, raw):
        self.raw = raw
        self.pos = 0
        self.row_budget = MAX_ROWS

    def take(self, size):
        start = self.pos
        if size < 0 or size > len(self.raw) - start:
            raise DecodeError(f"field of {size} bytes exceeds available bytes at offset {start}")
        self.pos += size
        return self.raw[start:self.pos]

    def integer(self, size, *, signed=False):
        return int.from_bytes(self.take(size), "little", signed=signed)

    def compact_size(self):
        start = self.pos
        prefix = self.integer(1)
        if prefix < 253:
            return prefix
        size, minimum = {253: (2, 253), 254: (4, 65536), 255: (8, 1 << 32)}[prefix]
        value = self.integer(size)
        if value < minimum:
            raise DecodeError(f"noncanonical CompactSize at offset {start}")
        return value

    def vector_count(self, label, minimum_item_size, *, nonempty=False):
        count = self.compact_size()
        if nonempty and count == 0:
            raise DecodeError(f"empty {label} vector at offset {self.pos}")
        if count > (len(self.raw) - self.pos) // minimum_item_size:
            raise DecodeError(f"{label} count exceeds remaining bytes at offset {self.pos}")
        if count > self.row_budget:
            raise DecodeError(f"{label} exceeds the {MAX_ROWS} row materialization budget")
        self.row_budget -= count
        return count

    def byte_string(self):
        size = self.compact_size()
        offset = self.pos
        return offset, self.take(size)


def header_row(raw):
    """Read the six wire fields from the first 80 bytes. This also accepts a header alone."""
    c = Cursor(raw)
    header = c.take(80)
    h = Cursor(header)
    return {"block_hash": display_hash(hash256(header)), "offset": 0, "length": 80,
            "version": h.integer(4, signed=True), "previous_hash": display_hash(h.take(32)),
            "merkle_root": display_hash(h.take(32)), "timestamp": h.integer(4),
            "bits": h.integer(4), "nonce": h.integer(4)}


def check_pow(header):
    bits = header["bits"]
    exponent, coefficient = bits >> 24, bits & 0x007fffff
    target = (coefficient >> (8 * (3 - exponent)) if exponent <= 3
              else coefficient << (8 * (exponent - 3)))
    if bits & 0x00800000 or not 0 < target <= MAINNET_POW_LIMIT:
        raise DecodeError("invalid compact proof-of-work target for mainnet")
    if int(header["block_hash"], 16) > target:
        raise DecodeError("header hash exceeds declared proof-of-work target")


def merkle_root(leaves, *, reject_mutated=False):
    if not leaves:
        raise DecodeError("empty Merkle tree")
    level = list(leaves)
    while len(level) > 1:
        if reject_mutated and any(level[i] == level[i + 1] for i in range(0, len(level) - 1, 2)):
            raise DecodeError("mutated transaction Merkle tree")
        if len(level) % 2:
            level.append(level[-1])
        level = [hash256(level[i] + level[i + 1]) for i in range(0, len(level), 2)]
    return level[0]


@dataclass
class ParsedBlock:
    header: dict
    transactions: list = field(default_factory=list)
    inputs: list = field(default_factory=list)
    outputs: list = field(default_factory=list)
    witness: list = field(default_factory=list)
    checks: dict = field(default_factory=dict)


def read_input(c, index):
    start = c.pos
    prev_txid, prev_vout = display_hash(c.take(32)), c.integer(4)
    offset, script = c.byte_string()
    sequence = c.integer(4)
    return {"offset": start, "length": c.pos - start, "input_index": index,
            "prev_txid": prev_txid, "prev_vout": prev_vout, "script_offset": offset,
            "script_length": len(script), "script_sig": script.hex(), "sequence": sequence}


def read_output(c, index):
    start = c.pos
    value = c.integer(8, signed=True)
    if not 0 <= value <= MAX_MONEY:
        raise DecodeError(f"output amount outside Bitcoin range at offset {start}")
    offset, script = c.byte_string()
    return {"offset": start, "length": c.pos - start, "output_index": index, "value_sats": value,
            "script_offset": offset, "script_length": len(script), "script_pubkey": script.hex()}


def read_witness_stack(c, input_index):
    count = c.vector_count("witness items", 1)
    rows = []
    for i in range(count):
        start = c.pos
        offset, data = c.byte_string()
        rows.append({"offset": start, "length": c.pos - start, "input_index": input_index,
                     "item_index": i, "item_count": count, "data_offset": offset,
                     "data_length": len(data), "data": data.hex()})
    return rows


def read_transaction(c, block, index):
    start = c.pos
    version = c.integer(4, signed=True)
    has_witness = c.raw[c.pos:c.pos + 1] == b"\x00"
    if has_witness and c.take(2) != b"\x00\x01":
        raise DecodeError(f"invalid SegWit marker or flags at offset {start + 4}")
    base_start = c.pos
    n_in = c.vector_count("inputs", 41, nonempty=True)
    inputs = [read_input(c, i) for i in range(n_in)]
    n_out = c.vector_count("outputs", 9, nonempty=True)
    outputs = [read_output(c, i) for i in range(n_out)]
    if sum(row["value_sats"] for row in outputs) > MAX_MONEY:
        raise DecodeError("total transaction output exceeds Bitcoin range")
    base_end = c.pos
    witness = []
    if has_witness:
        for i in range(n_in):
            witness.extend(read_witness_stack(c, i))
        if not witness:
            raise DecodeError("superfluous SegWit marker with all witness stacks empty")
    locktime = c.integer(4)
    full = memoryview(c.raw)[start:c.pos]
    wtx_hash = hash256(full)
    if has_witness:
        stripped = sha256(full[:4])
        stripped.update(memoryview(c.raw)[base_start:base_end])
        stripped.update(full[-4:])
        tx_hash = sha256(stripped.digest()).digest()
    else:
        tx_hash = wtx_hash
    stripped_size = 8 + base_end - base_start
    length = c.pos - start
    coinbase = n_in == 1 and inputs[0]["prev_txid"] == "00" * 32 and inputs[0]["prev_vout"] == 0xffffffff
    if coinbase != (index == 0):
        raise DecodeError("coinbase must occur exactly once as the first transaction")
    identity = {"block_hash": block.header["block_hash"], "tx_index": index, "txid": display_hash(tx_hash)}
    block.transactions.append({**identity, "offset": start, "length": length,
                               "wtxid": display_hash(wtx_hash), "version": version,
                               "has_witness": has_witness, "input_count": n_in, "output_count": n_out,
                               "locktime": locktime, "stripped_size": stripped_size,
                               "weight": 3 * stripped_size + length, "coinbase": coinbase})
    for rows, destination in ((inputs, block.inputs), (outputs, block.outputs), (witness, block.witness)):
        for row in rows:
            row.update(identity)
        destination.extend(rows)
    return tx_hash, wtx_hash


def check_witness_commitment(block, wtx_hashes, selected_mainnet_height=None):
    # Before activation an OP_RETURN with the commitment prefix was ordinary
    # output data. This exception requires an independently anchored height.
    if type(selected_mainnet_height) is int and 0 <= selected_mainnet_height < MAINNET_SEGWIT_HEIGHT:
        if block.witness:
            raise DecodeError("unexpected witness before mainnet SegWit activation")
        return False
    # BIP141 chooses the last matching coinbase output and treats the coinbase wtxid as zero.
    commitment = None
    for row in block.outputs[:block.transactions[0]["output_count"]]:
        script = row["script_pubkey"]
        if len(script) >= 76 and script.startswith("6a24aa21a9ed"):
            commitment = script[12:76]
    if commitment is None:
        if block.witness:
            raise DecodeError("witness data lacks a coinbase commitment")
        return False
    reserved = block.witness[0] if block.witness else {}
    if (reserved.get("tx_index") != 0 or reserved.get("item_count") != 1 or
            reserved.get("data_length") != 32):
        raise DecodeError("coinbase witness reserved value must be one 32-byte item")
    root = merkle_root([bytes(32), *wtx_hashes[1:]])
    if hash256(root + bytes.fromhex(reserved["data"])).hex() != commitment:
        raise DecodeError("coinbase witness commitment differs from computed commitment")
    return True


def parse_block(raw: bytes, *, selected_mainnet_height=None) -> ParsedBlock:
    if not isinstance(raw, bytes) or len(raw) > MAX_BLOCK_BYTES:
        raise DecodeError("expected raw bytes within the 4,000,000-byte block limit")
    c = Cursor(raw)
    block = ParsedBlock(header_row(c.take(80)))
    check_pow(block.header)
    count = c.vector_count("transactions", 60, nonempty=True)
    prefix_size = c.pos
    tx_hashes, wtx_hashes = [], []
    for index in range(count):
        tx_hash, wtx_hash = read_transaction(c, block, index)
        tx_hashes.append(tx_hash)
        wtx_hashes.append(wtx_hash)
    if c.pos != len(raw):
        raise DecodeError(f"trailing bytes after last transaction at offset {c.pos}")
    root = display_hash(merkle_root(tx_hashes, reject_mutated=True))
    if root != block.header["merkle_root"]:
        raise DecodeError("transaction Merkle root differs from header")
    weight = len(raw) + 3 * (prefix_size + sum(tx["stripped_size"] for tx in block.transactions))
    if weight > 4_000_000:
        raise DecodeError("block exceeds the 4,000,000-weight-unit limit")
    witness_verified = check_witness_commitment(block, wtx_hashes, selected_mainnet_height)
    block.checks = {"proof_of_work": True, "merkle_root": True, "witness_commitment": witness_verified,
                    "exact_consumption": True, "consumed_bytes": c.pos, "weight": weight,
                    "sha256": sha256(raw).hexdigest()}
    return block
