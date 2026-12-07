"""Offline smoke test for a compiled Gateway migrate-079 command.

Run with python scripts/test-migration-079-continuous.py PATH_TO_GATEWAY_EXE.
No application profile, node, retained block or Python dependency is required.
"""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import struct
import subprocess
import tempfile
import zlib


ROOT = Path(__file__).resolve().parents[1]
REVIEW = ROOT / "build" / "review"
# Mainnet genesis and block one. Keep only their 80-byte wire headers.
HEADERS = bytes.fromhex(
    "01000000" + "00" * 32 +
    "3ba3edfd7a7b12b27ac72c3e67768f617fc81bc3888a51323a9fb8aa4b1e5e4a"
    "29ab5f49ffff001d1dac2b7c"
    "010000006fe28c0ab6f1b372c1a6a246ae63f74f931e8365e15a089c68d6190000000000"
    "982051fd1e4ba744bbbe680e1fee14677ba1a3c3540bf7b1cdb606e857233e0e"
    "61bc6649ffff001d01e36299"
)
COMMITMENTS = (
    "007b897caacc34fcc3383418e0b43d17bbd9851a299674d0831590c0746d0414",
    "3b3034e011881affbaf3eb53171b35d4ee06a891099430319ab4c7ddf37238b7",
)


def require(ok, message):
    if not ok:
        raise AssertionError(message)


def encode(obj):
    return json.dumps(obj, separators=(",", ":")).encode("ascii")


def digest(obj):
    return hashlib.sha256(encode(obj)).hexdigest()


def frozen(vectors, name):
    match = re.search(rf"(?m)^\s*migration079{name}\s*=\s*`([^`]+)`", vectors)
    require(match, f"Frozen 0.7.9 vector {name} not found")
    return json.loads(match[1])


def output_facts(source, block_hash, fault):
    # 60a085a shared_output_facts_075.go stores content-addressed compact JSON.
    # Use the block-one coinbase output from the mainnetBlockOne wire vector.
    script = ("410496b538e853519c726a2c91e61ec11600ae1390813a627c66fb8be7947be63c52"
              "da7589379515d4e0a604f8141781e62294721166bf621e73a82cbf2342c858eeac")
    row = {"tx": 0, "output": 0, "value_sats": 5_000_000_000, "script_pub_key": script}
    anchor = {"schema": 1, "height": 1, "block_hash": block_hash, "values": True, "scripts": True}
    page = {**anchor, "outputs": [row]}
    page_hash = digest(page)
    require(page_hash == "c550fa80b85446b58dc9f8b5949b585d94ae28e2d0e6a715159285a1e5076ca1",
            "Block one output fact vector changed")
    pages = source / "indexes" / "output-facts-v1" / page_hash[:2]
    pages.mkdir(parents=True)
    if fault == "damaged-page":
        row["value_sats"] -= 1  # Preserve the original name and pinned reference.
    (pages / f"{page_hash}.json").write_bytes(encode(page))

    # The optional layer has its own checksum. It must not rewrite the
    # original immutable spender commitment or claim any staged comparison.
    layer = {**anchor, "output_facts": {"0.0.1": {"page": page_hash, "row": 0}}, "checksum": ""}
    layer["checksum"] = digest(layer)
    if fault == "damaged-enrichment":
        layer["checksum"] = "0" * 64
    layers = source / "indexes" / "txo-spender" / "output-layers" / "0"
    layers.mkdir(parents=True)
    (layers / f"1-{block_hash}.json").write_bytes(encode(layer))


def spender_fixture(source, vectors, fault):
    batch = frozen(vectors, "Spender1")
    bridge = frozen(vectors, "Bridge1")
    cp, spent = batch["checkpoint"], batch["spenders"]
    require(spent["version"] == 3 and spent["locator_ref"] == digest(bridge),
            "Frozen V3 translation commitment differs")
    require(cp["height"] == cp["from"] == bridge["height"] == 1 and
            cp["block_hash"] == bridge["block_hash"] and
            bridge["transactions"][0]["txid"] == HEADERS[116:148][::-1].hex(),
            "Translation is not anchored to the block one coinbase")
    require(cp["records_hash"] == digest({"Previous": batch["previous_block_hash"],
                                          "Spenders": spent}), "Frozen spender records differ")

    # 60a085a index_store.go commitPreparedIndexBatch uses this ordered
    # struct for the continuous writer. Sparse ingestion hashes creation
    # anchors instead, even though the V3 records themselves are identical.
    cp["dependency_fingerprint"] = digest({
        "Block": cp["block_hash"], "Parser": "gateway-inscription-occurrence-v1",
        "Reference": "03c9b87b14fe1e2c38191b860a08988345ec4e5f",
    })
    cp["commitment"] = ""
    tip = cp["commitment"] = digest(cp)
    require(tip == "64a4bb3db34b142c3a67311464c225e67991d40e70ee923a3d78f8f86ab66b19",
            "Unexpected continuous 0.7.9 spender commitment")

    root = source / "indexes" / "txo-spender"
    (root / "commits").mkdir(parents=True)
    (root / "commits" / f"{tip}.json").write_bytes(encode(batch))
    output_facts(source, cp["block_hash"], fault)
    # Go serializes map keys in lexical order when hashing layer coverage.
    layers = {key: [{"from": 1, "to": 1}] for key in ("txio-links", "txio-scripts", "txio-values")}
    layer_hash = digest({"Schema": 1, "Commitment": tip, "Complete": True, "Layers": layers})
    (root / "head.json").write_bytes(encode({
        "txio_layers_schema": 1, "txio_layers": layers, "txio_layers_complete": True,
        "txio_layers_hash": layer_hash, "commitment": tip, "retention": "ephemeral",
        "published": False,
    }))
    translations = source / "indexes" / "tx-locator" / "txio-translation-v1" / "commits"
    translations.mkdir(parents=True)
    if fault != "missing-translation":
        (translations / (spent["locator_ref"] + ".json")).write_bytes(encode(bridge))


def fixture(source, fault):
    vectors = (ROOT / "migration_079_compare_test.go").read_text(encoding="utf-8")
    (source / "headers").mkdir(parents=True)
    (source / "headers" / "headers.bin").write_bytes(HEADERS)
    locator = source / "indexes" / "tx-locator"
    commits = locator / "commits"
    commits.mkdir(parents=True)
    previous_hash = "00" * 32
    for height, expected in enumerate(COMMITMENTS):
        batch = frozen(vectors, f"Locator{height}")
        header = HEADERS[height * 80:(height + 1) * 80]
        block_hash = hashlib.sha256(hashlib.sha256(header).digest()).digest()[::-1].hex()
        cp = batch["checkpoint"]
        require(cp["height"] == height and cp["block_hash"] == block_hash, "Wrong anchor")
        require(batch["previous_block_hash"] == previous_hash == header[4:36][::-1].hex(),
                "Headers are not linked")
        # Each block has a single coinbase, so its TXID is the Merkle root.
        require(batch["transactions"]["block"]["tx"] == [{"0": header[36:68][::-1].hex()}],
                "Frozen transaction differs from the header")
        # Convert the sparse leaf to the continuous writer's compact wire
        # checkpoint while retaining the original transaction records.
        cp.update({"from": 0, "previous_commitment": COMMITMENTS[0] if height else "",
                   "commitment": ""})
        cp["commitment"] = digest(cp)
        require(cp["commitment"] == expected, f"Unexpected locator commitment at {height}")
        if height or fault != "missing-parent":
            (commits / f"{expected}.json").write_bytes(encode(batch))
        previous_hash = block_hash
    (locator / "head.json").write_bytes(encode({
        "locator_layout": "packed-buckets-v1", "commitment": COMMITMENTS[1],
        "retention": "ephemeral", "published": False,
    }))
    spender_fixture(source, vectors, fault)


def write_locator_file(path, data, midstate):
    # Go SHA-256 MarshalBinary state for files with one full compression
    # block. Freeze the state after 64 bytes and append the buffered tail.
    require(64 <= len(data) < 128, "Unexpected locator fixture length")
    state = (b"sha\x03" + bytes.fromhex(midstate) + data[64:].ljust(64, b"\0") +
             struct.pack(">Q", len(data)))
    path.write_bytes(data)
    path.with_name(path.name + ".receipt.json").write_bytes(encode({
        "schema": 1, "bytes": len(data), "sha256": hashlib.sha256(data).hexdigest(),
        "hash_state": base64.b64encode(state).decode("ascii"),
    }))


def active_fixture(source, conflict):
    # Keep the head correct. In the conflict case the Genesis slot repeats
    # the tip, with valid CRCs and a receipt for the actual table bytes.
    table = b""
    for commitment in (COMMITMENTS[1] if conflict else COMMITMENTS[0], COMMITMENTS[1]):
        raw = bytes.fromhex(commitment)
        table += raw + struct.pack("<I", zlib.crc32(raw))
    midstate = ("5e17eb9a542e289b410f6ccc2e9350a2bf3a33366560d6f21d30048222547b99" if conflict else
                "bc0f6afd760ce0e91af22a07986cb2288396839570297c6d4ca24132b3c9bbb7")
    folder = source / "indexes" / "tx-locator" / "locators-v1"
    folder.mkdir(exist_ok=True)
    write_locator_file(folder / "active-packed-commits.bin", table, midstate)


def reverse_fixture(source, conflict):
    # Retain Genesis only. This is the stock mainnet coinbase, with the
    # same 0.7.9 segment framing and catalogue offsets as the Go fixture.
    tx = bytes.fromhex(
        "0100000001" + "00" * 32 + "ffffffff4d04ffff001d010445"
        "5468652054696d65732030332f4a616e2f32303039204368616e63656c6c6f72206f6e206272696e6b206f66"
        "207365636f6e64206261696c6f757420666f722062616e6b73ffffffff0100f2052a0100000043"
        "4104678afdb0fe5548271967f1a67130b7105cd6a828e03909a67962e0ea1f61deb649f6bc3f4cef38"
        "c4f35504e51ec112de5c384df7ba0b8d578a4c702b6bf11d5fac00000000"
    )
    txid = hashlib.sha256(hashlib.sha256(tx).digest()).digest()[::-1]
    require(txid == HEADERS[36:68][::-1], "Genesis coinbase does not match its header")
    body = HEADERS[:80] + b"\x01" + tx
    block_hash = hashlib.sha256(hashlib.sha256(body[:80]).digest()).digest()
    segments = source / "indexes" / "blocks" / "segments-v3"
    segments.mkdir(parents=True)
    frame = struct.pack("<8sIQ32s", b"GWRAW3\r\n", len(body), 0, block_hash)
    (segments / "blk00000000.dat").write_bytes(frame + body)
    slot = struct.pack("<4sQ32sI40xI32s", b"GWC3", 0, block_hash, 1, len(body),
                       hashlib.sha256(body).digest())
    (segments / "catalog00000000.dat").write_bytes(slot + struct.pack("<I", zlib.crc32(slot)))

    # Legacy shards remain readable under a packed head. Both cases have a
    # correct CRC and receipt so the wrong ordinal requires a semantic check.
    shard = source / "indexes" / "tx-locator" / "locators-v1" / txid.hex()[:2]
    shard.mkdir(parents=True)
    name = txid.hex()[2:4] + ".bin"
    record = struct.pack("<B32s32sQI", 1, txid, bytes.fromhex(COMMITMENTS[0]), 0, int(conflict))
    record += struct.pack("<I", zlib.crc32(record))
    # The ordinal follows the first 64 bytes, so both cases share a midstate.
    write_locator_file(shard / name, record, "1d7932cb3bb034277d97ddabedbd376085f1c313ac1aefa0342efc1bfd82cdc5")
    return len(body)


def inventory(root):
    # Detect writes, replacement, and newly created paths, even empty folders.
    return {p.relative_to(root): (p.stat().st_mtime_ns, p.stat().st_ino,
            hashlib.sha256(p.read_bytes()).digest() if p.is_file() else None)
            for p in [root, *root.rglob("*")]}


def check(exe, scratch, fault, *, reverse=False, active=False):
    source, stage = scratch / "source", scratch / "stage"
    # Construct each source before staging it, so a missing predecessor is
    # rejected by the chain check and not by an inventory change.
    fixture(source, fault)
    if active:
        active_fixture(source, fault == "wrong-interior")
    retained = reverse_fixture(source, fault == 'wrong-ordinal') if reverse else 0
    original = inventory(source)

    # Gateway accepts ordinary drive paths and rejects device namespaces.
    local = REVIEW.resolve() / scratch.parent.name / scratch.name

    def run(action):
        return subprocess.run(
            [str(exe), "migrate-079", action, "-source", str(local / "source"), "-stage", str(local / "stage")],
            cwd=local, stdin=subprocess.DEVNULL, capture_output=True, timeout=60,
        )

    staged = run("stage")
    require(inventory(source) == original, "Stage modified the original profile")
    require(staged.returncode == 0, f"Stage failed: {staged.stderr!r}")
    receipt = json.loads(staged.stdout)
    evidence = receipt["Evidence"]
    require(evidence["HeaderCount"] == 2 and evidence["BodyCount"] == int(reverse) and
            evidence["BodyBytes"] == retained and (receipt["Projection"] is not None) == reverse, evidence)
    require((stage / "profile" / "headers" / "headers.bin").read_bytes() == HEADERS,
            "Staged headers differ")
    require(json.loads((stage / "verified-079.json").read_bytes()) == receipt, "Receipt differs")
    baseline = inventory(stage)
    compared = run("compare")
    require(inventory(source) == original, "Compare modified the original profile")
    require(inventory(stage) == baseline, "Compare modified the staged profile or receipt")
    if fault:
        locator_fault = fault in ("missing-parent", "wrong-ordinal", "wrong-interior")
        expected = b"continuous tx-locator" if locator_fault else b"continuous txo-spender"
        require(compared.returncode == 1 and not compared.stdout.strip() and
                expected in compared.stderr.lower(), f"Expected {fault} rejection: {compared!r}")
        if fault == "wrong-interior":
            require(b"active table commitment mismatch at height 0" in compared.stderr.lower(),
                    f"Expected Genesis commitment mismatch: {compared!r}")
        print(f"PASS {fault} rejected without changing either profile")
        return
    require(compared.returncode == 0, f"Compare failed: {compared.stderr!r}")
    report = json.loads(compared.stdout)
    require(report["Receipt"] == receipt["Checksum"], "Comparison used a different receipt")
    if active:
        table = report["ContinuousLocator"]["Active"]
        require(table["State"] == "matched" and table["Checked"] == 2, table)
    lookup = report["ContinuousLocator"]["Reverse"]
    if reverse:
        expected = {"State": "matched", "Checked": 1, "Matched": 1, "Missing": 0}
        require(all(lookup[key] == value for key, value in expected.items()), lookup)
        require(report["ContinuousLocator"]["ComparedRows"] == 1, report)
        print("PASS retained Genesis transaction matches the legacy reverse lookup")
        return
    require(lookup["State"] == "no_overlap", lookup)
    for name, count in (("Locator", 2), ("Spender", 1)):
        layer = report["Continuous" + name]
        expected = {"State": "no_overlap", "LegacyBlocks": count, "LegacyOnlyBlocks": count,
                    "ComparedBlocks": 0, "ComparedRows": 0, "StageOnlyBlocks": 0}
        require(all(layer[k] == v for k, v in expected.items()), layer)
        require(report[name]["LegacyBlocks"] == 0, f"{name} rows leaked into sparse coverage")
    facts = report["ContinuousSpender"]["SpendEvidence"]
    for key, count in (("VerifiedValues", 1), ("VerifiedScripts", 1),
                       ("ComparedValues", 0), ("ComparedScripts", 0)):
        require(type(facts[key]) is int and facts[key] == count, facts)
    if active:
        print("PASS both active locator commitments match the linked chain without retained bodies")
    else:
        print("PASS two linked locators, V3 spender, one verified value and script, no body comparisons")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("exe", type=Path, help="Compiled Gateway candidate")
    exe = parser.parse_args().exe.resolve(strict=True)
    require(exe.is_file(), "Candidate must be a file")
    require(REVIEW.resolve().is_relative_to(ROOT), "Review folder must stay in this checkout")
    REVIEW.mkdir(parents=True, exist_ok=True)
    # Two nested SHA-256 names in the staged recipe exceed MAX_PATH.
    # Give Python's inventory and temporary-directory cleanup extended paths.
    directory = REVIEW.resolve()
    if os.name == "nt":
        directory = Path('\\\\?\\' + str(directory))
    with tempfile.TemporaryDirectory(dir=directory, prefix="migration-079-continuous-") as tmp:
        for fault in (None, "missing-parent", "missing-translation", "damaged-page", "damaged-enrichment"):
            check(exe, Path(tmp) / (fault or "linked"), fault)
        for fault in (None, "wrong-ordinal"):
            check(exe, Path(tmp) / (fault or "reverse"), fault, reverse=True)
        for fault in (None, "wrong-interior"):
            check(exe, Path(tmp) / (fault or "active"), fault, active=True)


if __name__ == "__main__":
    main()
