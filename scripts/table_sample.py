"""Expand the pinned public Bitcoin mainnet sample into a fresh scratch folder."""
import argparse
import hashlib
from pathlib import Path
import sys

ROOT = Path(__file__).resolve().parents[1]
FIXTURE = ROOT / "testdata" / "table-0-170.bin"
SHA256 = "5f0d9cc64990bd7aad800b9025f058bb6a1748176cc080619090d707a98cbe4f"
LAST = "00000000d1145790a8694403d4063f323d499e655c83426834d4ce2f8dd4a2ee"


def blocks(raw):
    """Read ordered mainnet blk records, with no padding, trailing data or gaps."""
    if hashlib.sha256(raw).hexdigest() != SHA256:
        raise ValueError("Incorrect public block fixture checksum")
    # Use Gateway's independent Python verifier before publishing the sample.
    sys.path.insert(0, str(ROOT / "experiment-b"))
    try:
        from bitcoin import check_pow, display_hash, hash256, parse_block
    finally:
        sys.path.pop(0)
    cursor, previous = 0, bytes(32)
    for height in range(171):
        size = int.from_bytes(raw[cursor+4:cursor+8], "little")
        if raw[cursor:cursor+4] != bytes.fromhex("f9beb4d9") or not 81 <= size <= 1024:
            raise ValueError(f"Invalid fixture record at height {height}")
        body = raw[cursor+8:cursor+8+size]
        if len(body) != size or body[4:36] != previous:
            raise ValueError(f"Broken chain at height {height}")
        previous = hash256(body[:80])
        name = display_hash(previous)
        check_pow({"block_hash": name, "bits": int.from_bytes(body[72:76], "little")})
        parse_block(body, selected_mainnet_height=height)
        cursor += 8 + size
        yield name, body
    if cursor != len(raw) or display_hash(previous) != LAST:
        raise ValueError("Incorrect sample length or final header")


def materialize(directory: Path):
    directory = Path(directory)
    rows = list(blocks(FIXTURE.read_bytes()))
    headers = directory / "headers.bin"
    sources = directory / "sources"
    sources.mkdir(parents=True, exist_ok=False)
    with headers.open("xb") as stream:
        for name, body in rows:
            with (sources / (name + ".block")).open("xb") as block:
                block.write(body)
            stream.write(body[:80])
    return headers, sources


if __name__ == "__main__":
    sys.dont_write_bytecode = True
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path, help="new directory for headers.bin and sources/")
    print(*materialize(parser.parse_args().directory), sep="\n")
