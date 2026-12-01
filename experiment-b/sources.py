"""Bounded offline block sources and replayable evidence from one selected-header snapshot."""

import argparse
from hashlib import sha256
import json
from pathlib import Path
import re
import tempfile

from bitcoin import MAX_BLOCK_BYTES, check_pow, header_row

FIXTURES = Path(__file__).resolve().with_name("fixtures")
MANIFEST_SHA256 = "5c099223a0b744823ab7ace23429a2e8208b1ac49fe33a83d5847392eb7e3928"
DIGEST = re.compile(r"[0-9a-f]{64}")
ANCHOR_FIELDS = {"kind", "height", "block_hash", "sha256", "size", "network", "evidence", "snapshot"}


class EvidenceError(ValueError):
    """An input or source receipt is unavailable, malformed, or differs from its anchor."""


def read_bounded(path, maximum):
    try:
        with Path(path).open("rb") as source:
            data = source.read(maximum + 1)
    except OSError as exc:
        raise EvidenceError(f"cannot read {Path(path).name}: {exc.strerror}") from exc
    if len(data) > maximum:
        raise EvidenceError(f"{Path(path).name} exceeds the {maximum}-byte input bound")
    return data


def manifest():
    data = read_bounded(FIXTURES / "selected-headers.json", 16_384)
    if sha256(data).hexdigest() != MANIFEST_SHA256:
        raise EvidenceError("selected-header manifest differs from pin")
    parsed = json.loads(data)
    receipt = read_bounded(FIXTURES / "validated-header-receipt.json", 16_384)
    if sha256(receipt).hexdigest() != parsed["receipt_sha256"]:
        raise EvidenceError("validated header receipt differs from manifest")
    r = json.loads(receipt)
    if (r["validated_headers_sha256"] != parsed["snapshot"] or
            r["validated_header_count"] != parsed["header_count"]):
        raise EvidenceError("receipt snapshot or header count differs from manifest")
    return parsed


def select_height(height):
    if type(height) is not int or height < 0:
        raise EvidenceError("height must be a nonnegative integer")
    m = manifest()
    for item in m["blocks"]:
        if item["height"] == height:
            header = header_row(bytes.fromhex(item["header"]))
            check_pow(header)
            if height >= m["header_count"] or header["block_hash"] != item["hash"]:
                raise EvidenceError("selected header identity differs from manifest")
            return m, item
    raise EvidenceError(f"height {height} is outside the retained sample set")


def retained_anchor(m, item):
    return {"kind": "retained", "height": item["height"], "block_hash": item["hash"],
            "sha256": item["sha256"], "size": item["size"], "network": m["network"],
            "evidence": "selected-header-snapshot", "snapshot": m["snapshot"]}


def catalog():
    return [{"height": item["height"], "hash": item["hash"]} for item in manifest()["blocks"]
            if (FIXTURES / f"{item['height']}.raw").is_file()]


def verify_body(raw, item):
    if len(raw) != item["size"] or sha256(raw).hexdigest() != item["sha256"]:
        raise EvidenceError(f"raw block size or SHA-256 differs for height {item['height']}")
    if raw[:80] != bytes.fromhex(item["header"]):
        raise EvidenceError("block header differs from independent selected-header excerpt")


def load_height(height):
    m, item = select_height(height)
    path = FIXTURES / f"{height}.raw"
    if height == 908657 and not path.is_file():
        raise EvidenceError("retained block 908657 is unavailable; import its pinned raw file with sources.py import-raw")
    raw = read_bounded(path, item["size"])
    verify_body(raw, item)
    return raw, retained_anchor(m, item)


def load_paste(hex_text):
    if not isinstance(hex_text, str) or len(hex_text) > 3 * MAX_BLOCK_BYTES:
        raise EvidenceError("expected bounded hexadecimal input")
    try:
        raw = bytes.fromhex(hex_text)
    except ValueError as exc:
        raise EvidenceError("invalid hexadecimal input") from exc
    if not 0 < len(raw) <= MAX_BLOCK_BYTES:
        raise EvidenceError("paste must contain between 1 and 4,000,000 bytes")
    return raw, {"kind": "paste", "height": None, "block_hash": None, "sha256": sha256(raw).hexdigest(),
                 "size": len(raw), "network": None, "evidence": "pasted", "snapshot": None}


def check_anchor(anchor):
    """Recheck source metadata without using a decoded block or opening its body file."""
    if not isinstance(anchor, dict) or set(anchor) != ANCHOR_FIELDS:
        raise EvidenceError("invalid source anchor fields")
    if (type(anchor["size"]) is not int or not 0 < anchor["size"] <= MAX_BLOCK_BYTES or
            not isinstance(anchor["sha256"], str) or not DIGEST.fullmatch(anchor["sha256"])):
        raise EvidenceError("invalid source digest or size")
    if anchor["kind"] == "retained":
        m, item = select_height(anchor["height"])
        if anchor != retained_anchor(m, item):
            raise EvidenceError("source receipt differs from selected-header evidence")
    elif anchor["kind"] == "paste":
        if (anchor["evidence"] != "pasted" or any(anchor[k] is not None for k in
                                                  ("network", "height", "block_hash", "snapshot"))):
            raise EvidenceError("pasted bytes have no independent chain position")
    else:
        raise EvidenceError("unknown source kind")


def import_raw(path):
    _, item = select_height(908657)
    raw = read_bounded(path, item["size"])
    verify_body(raw, item)
    dest = FIXTURES / "908657.raw"
    # Atomic replacement also permits verification when the source is the existing file.
    with tempfile.NamedTemporaryFile(dir=FIXTURES, prefix=".import-", delete=False) as temp:
        temporary_path = Path(temp.name)
        try:
            temp.write(raw)
        except BaseException:
            temp.close()
            temporary_path.unlink(missing_ok=True)
            raise
    try:
        temporary_path.replace(dest)
    finally:
        temporary_path.unlink(missing_ok=True)
    return dest


def verify_snapshot(path):
    """Independently reproduce the three excerpts from the original local header archive."""
    m = manifest()
    size = m["header_count"] * 80
    try:
        with Path(path).open("rb") as source:
            digest = sha256()
            remaining = size
            while remaining:
                chunk = source.read(min(remaining, 1024 * 1024))
                if not chunk:
                    raise EvidenceError("truncated header archive")
                digest.update(chunk)
                remaining -= len(chunk)
            if source.read(1) or digest.hexdigest() != m["snapshot"]:
                raise EvidenceError("header archive size or digest differs from validated receipt")
            for item in m["blocks"]:
                source.seek(80 * item["height"])
                if source.read(80).hex() != item["header"]:
                    raise EvidenceError(f"selected-header excerpt differs at height {item['height']}")
    except OSError as exc:
        raise EvidenceError(f"cannot read header archive: {exc.strerror}") from exc
    return m["snapshot"]


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    subs = cli.add_subparsers(dest="action", required=True)
    subs.add_parser("import-raw", help="import pinned block 908657 from an existing local file").add_argument("path")
    subs.add_parser("verify-snapshot", help="verify the original local R9 headers.bin against the receipt").add_argument("path")
    args = cli.parse_args()
    try:
        print(import_raw(args.path) if args.action == "import-raw" else verify_snapshot(args.path))
    except EvidenceError as exc:
        cli.exit(1, f"{exc}\n")
