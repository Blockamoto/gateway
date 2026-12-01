"""Read one CBOR data item into a JSON-safe typed tree.

Maps retain every key and value in wire order, including duplicate and compound
keys. Tags retain their number and child without interpretation. Integers and
float values use strings so consumers can read them exactly across JSON
implementations. Floats also retain their width and original payload bits.

This is a structural reader. It accepts non-preferred integer and length
encodings and joins indefinite strings. The tree does not retain string chunk
boundaries or length encodings. Sequences, tag-specific validation and
application-specific map key equivalence are outside its scope.
"""

import math
import struct


MAX_INPUT_BYTES = 4_000_000
MAX_DEPTH = 64  # Root depth is zero.
MAX_NODES = 16_384  # Includes string chunks.
MAX_CONTAINER_ITEMS = 4_096  # Array elements or map pairs.
MAX_STRING_CHUNKS = 4_096  # Per indefinite string, including empty chunks.
MAX_RUN_BYTES = 8_000_000
MAX_RUN_NODES = 100_000


class CBORDecodeError(ValueError):
    """The input does not contain one well-formed item with valid UTF-8."""


class CBORLimitError(CBORDecodeError):
    """A resource limit stopped inspection. The item may still be valid CBOR."""


class CBORBudget:
    """Accumulate input bytes and inspected items, including failed decodes."""

    def __init__(self):
        self.input_bytes = 0
        self.nodes = 0

    def charge_input(self, size):
        if size > MAX_RUN_BYTES - self.input_bytes:
            raise CBORLimitError("CBOR run input byte limit exceeded")
        self.input_bytes += size

    def charge_node(self):
        if self.nodes >= MAX_RUN_NODES:
            raise CBORLimitError("CBOR run node limit exceeded")
        self.nodes += 1


class _Reader:
    def __init__(self, data, budget):
        self.data = data
        self.budget = budget
        self.pos = 0
        self.nodes = 0

    def take(self, size):
        start = self.pos
        if size > len(self.data) - start:
            raise CBORDecodeError(f"truncated CBOR at byte {start}")
        self.pos += size
        return self.data[start:self.pos]

    def argument(self, additional):
        if additional < 24:
            return additional
        if additional <= 27:
            return int.from_bytes(self.take(1 << (additional - 24)), "big")
        raise CBORDecodeError(f"reserved CBOR additional information at byte {self.pos - 1}")

    def count_node(self):
        if self.nodes >= MAX_NODES:
            raise CBORLimitError(f"CBOR node limit exceeded at byte {self.pos}")
        if self.budget is not None:
            self.budget.charge_node()
        self.nodes += 1

    def consume_break(self):
        if self.pos == len(self.data):
            raise CBORDecodeError(f"unterminated indefinite CBOR item at byte {self.pos}")
        if self.data[self.pos] != 0xff:
            return False
        self.pos += 1
        return True

    def string_part(self, major, length):
        start = self.pos
        data = self.take(length)
        if major == 2:
            return data.hex()
        try:
            return data.decode("utf-8")
        except UnicodeDecodeError as exc:
            raise CBORDecodeError(f"invalid CBOR UTF-8 at byte {start + exc.start}") from exc

    def string(self, major, length):
        if length is None:
            parts = []
            while not self.consume_break():
                if len(parts) >= MAX_STRING_CHUNKS:
                    raise CBORLimitError(f"CBOR string chunk limit exceeded at byte {self.pos}")
                self.count_node()
                head = self.take(1)[0]
                if head >> 5 != major or head & 31 == 31:
                    raise CBORDecodeError(f"invalid CBOR string chunk at byte {self.pos - 1}")
                parts.append(self.string_part(major, self.argument(head & 31)))
            value = "".join(parts)
        else:
            value = self.string_part(major, length)
        if major == 2:
            return {"type": "bytes", "hex": value}
        return {"type": "text", "value": value}

    def container(self, major, count, depth):
        if count is not None and count > MAX_CONTAINER_ITEMS:
            raise CBORLimitError(f"CBOR container limit exceeded at byte {self.pos}")
        items = []
        while count is None or len(items) < count:
            if count is None and self.consume_break():
                break
            if len(items) >= MAX_CONTAINER_ITEMS:
                raise CBORLimitError(f"CBOR container limit exceeded at byte {self.pos}")
            child = self.item(depth + 1)
            if major == 5:
                child = {"key": child, "value": self.item(depth + 1)}
            items.append(child)
        if major == 4:
            return {"type": "array", "items": items}
        return {"type": "map", "entries": items}

    def simple_or_float(self, additional):
        if additional in (20, 21):
            return {"type": "boolean", "value": additional == 21}
        if additional == 22:
            return {"type": "null"}
        if additional == 23:
            return {"type": "undefined"}
        if 25 <= additional <= 27:
            size = 1 << (additional - 24)
            payload = self.take(size)
            number, = struct.unpack({2: ">e", 4: ">f", 8: ">d"}[size], payload)
            if math.isnan(number):
                value = "NaN"
            elif math.isinf(number):
                value = "Infinity" if number > 0 else "-Infinity"
            else:
                value = repr(number)
            return {"type": "float", "value": value, "bits": size * 8, "hex": payload.hex()}
        code = self.argument(additional)
        if additional == 24 and code < 32:
            raise CBORDecodeError(f"invalid two-byte CBOR simple value at byte {self.pos - 2}")
        return {"type": "simple", "value": code}

    def item(self, depth):
        if depth > MAX_DEPTH:
            raise CBORLimitError(f"CBOR depth limit exceeded at byte {self.pos}")
        self.count_node()
        head = self.take(1)[0]
        major, additional = head >> 5, head & 31
        if additional == 31 and major not in (2, 3, 4, 5):
            raise CBORDecodeError(f"unexpected CBOR break or indefinite item at byte {self.pos - 1}")
        if major == 7:
            return self.simple_or_float(additional)
        arg = None if additional == 31 else self.argument(additional)
        if major <= 1:
            return {"type": "integer", "value": str(arg if major == 0 else -1 - arg)}
        if major in (2, 3):
            return self.string(major, arg)
        if major in (4, 5):
            return self.container(major, arg, depth)
        return {"type": "tag", "tag": str(arg), "value": self.item(depth + 1)}


def decode_cbor(raw: bytes, budget: CBORBudget | None = None) -> dict:
    """Read exactly one item. Malformed and over-budget inputs raise typed errors."""
    if not isinstance(raw, bytes):
        raise TypeError("decode_cbor requires bytes")
    if budget is not None:
        budget.charge_input(len(raw))
    if len(raw) > MAX_INPUT_BYTES:
        raise CBORLimitError(f"CBOR input exceeds {MAX_INPUT_BYTES} bytes")
    reader = _Reader(raw, budget)
    result = reader.item(0)
    if reader.pos != len(raw):
        raise CBORDecodeError(f"trailing CBOR data at byte {reader.pos}")
    return result
