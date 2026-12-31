#!/usr/bin/env python3
"""Exercise a packaged RC12 or RC13 in a new, offline profile.

With no --archive this uses only the 171 public sample blocks. The optional
archive test copies a bounded contiguous prefix from an earlier Gateway v3
archive. Only the new workspace receives writes. Leave --work unset for an
ephemeral test, or supply a new path to inspect the results after shutdown.
"""
import argparse
import contextlib
import hashlib
import json
import os
from pathlib import Path
import runpy
import shutil
import struct
import subprocess
import tempfile
import time
import zlib

from table_sample import materialize

HERE = Path(__file__).resolve().parent
TEST = runpy.run_path(str(HERE / "test-rc11-upgrade.py"))
LOOKUPS, POS, UTXO, RUN = [TEST[k] for k in ("LOOKUPS", "POS", "UTXO", "RUN")]
COLUMNS = ("outputs.value_sats", "outputs.script_pubkey")
TRACKS = LOOKUPS + COLUMNS
LIB = "table/index-recipes"


@contextlib.contextmanager
def session(exe, profile):
    with TEST["LIFE"]["running"](exe, profile):
        runtime = json.loads((profile / "runtime.json").read_text(encoding="utf-8"))
        port = int(runtime["url"].rsplit(":", 1)[1])
        yield lambda name, body=None: TEST["LIFE"]["request"](port, "/api/v1/" + name, body)


def register(api):
    """Submit independent formulas. No definitions come from the installed reference tracks."""
    def assign(name, table, storage, functions=(), **fields):
        lib = api(LIB)
        definition = dict(name=name, format="gateway.index/1", storage=storage, table=table,
                          fields=fields, functions=functions)
        card = api(LIB, dict(action="check-track", definition=definition))
        api(LIB, dict(action="save-track", profile=lib["timeline"]["revision"], id=card["id"],
                      revision=card["revision"], definition=definition))

    assign("Transaction starts", "transactions", "positions+keys", key="txid",
           start="header_bytes + COMPACT_SIZE_LEN(transaction_count) + prior_transactions_bytes")
    assign("My inputs", "inputs", "positions",
           start="transaction_start + 4 + 2*has_witness + COMPACT_SIZE_LEN(input_count) + prior_inputs_bytes")
    assign("My outputs", "outputs", "positions", ["PREFIX(w,n) = 4 + 2*w + COMPACT_SIZE_LEN(n)"],
           start="transaction_start + PREFIX(has_witness,input_count) + inputs_bytes + COMPACT_SIZE_LEN(output_count) + prior_outputs_bytes")
    assign("Spending inputs", "inputs", "references", transaction="tx_index", input="input_index",
           include="coinbase == 0", key="OUTPOINT(previous_txid,previous_output)")
    assign("My fields", "outputs", "columns", transaction="tx_index", key="OUTPOINT(txid,output_index)",
           value="LE(output_start,8)", script_start="output_start+8+COMPACT_SIZE_LEN(script_length)",
           script_length="COMPACT_SIZE(output_start+8)")
    assign("Unspent outputs", "inputs+outputs", "current", remove_if="coinbase == 0",
           remove_key="OUTPOINT(previous_txid,previous_output)",
           create_if="height > 0 && script_length <= 10000 && (script_length == 0 || first_byte != 106)",
           create_key="OUTPOINT(txid,output_index)", value="value_sats", script_start="script_offset",
           script_length="script_length", can_spend="is_reward == 0 || age >= 100",
           balanced="input_total >= output_total")
    assert len(api(LIB)["timeline"]["names"]) == 6


def copy_prefix(source, profile, tip):
    # A test fixture, never a recovery or migration tool. Require the
    # original writer's contiguous append order. Stop on any gap.
    count = tip + 1
    with (source / "headers" / "headers.bin").open("rb") as file:
        headers = file.read(count * 80)
    assert len(headers) == count * 80
    (profile / "headers").mkdir()
    (profile / "headers" / "headers.bin").write_bytes(headers)
    path = Path("indexes", "blocks", "segments-v3")
    target = profile / path
    target.mkdir(parents=True)
    parts = {}
    for first in range(0, count, 4096):
        stem = f"catalog{first // 4096:08d}"
        file = source / path / (stem + ".dat")
        if not file.exists():
            file = file.with_suffix(".c4.dat")
        size = 128 if file.name == stem + ".dat" else 100
        n = min(4096, count - first)
        with file.open("rb") as src:
            raw = src.read(size * n)
        assert len(raw) == n * size
        for j in range(n):
            row = raw[j*size:(j+1)*size]
            h = first + j
            assert row[:4] == (b"GWC3" if size == 128 else b"GWC4")
            assert zlib.crc32(row[:-4]) == struct.unpack_from("<I", row, size - 4)[0]
            assert struct.unpack_from("<Q", row, 4)[0] == h
            header = headers[h*80:h*80+80]
            assert hashlib.sha256(hashlib.sha256(header).digest()).digest() == row[12:44]
            part, offset, length = struct.unpack_from("<IQI", row, size - 52)
            assert offset == parts.get(part, 0) and 81 <= length <= 4_000_000
            parts[part] = offset + 52 + length
            assert parts[part] <= 128 << 20
        (target / file.name).write_bytes(raw)
    for part, end in parts.items():
        name = f"blk{part:08d}.dat"
        with (source / path / name).open("rb") as src, (target / name).open("xb") as out:
            left = end
            while left:
                b = src.read(min(1 << 20, left))
                assert b
                out.write(b)
                left -= len(b)
    print(f"Copied {count:,} raw frames in {len(parts)} files", flush=True)


def run_tracks(api, headers, tip, ids=TRACKS, *, timeout=3 * 3600):
    def anchor(h):
        return hashlib.sha256(hashlib.sha256(headers[h*80:h*80+80]).digest()).digest()[::-1].hex()
    args = [dict(id=key, fields=["header", key], to=tip, to_hash=anchor(tip),
                 from_hash=anchor(0), **{"from": 0}) for key in ids]
    api(RUN, dict(action="start", previous=api(RUN)["id"], tracks=args))
    begin = last = time.monotonic()
    while True:
        job = api(RUN)
        if job["state"] == "complete":
            assert {t["id"] for t in job["tracks"]} == set(ids)
            assert all(t["through"] == tip and t["state"] == "complete" for t in job["tracks"])
            return
        assert job["state"] not in ("error", "paused", "blocked"), job
        now = time.monotonic()
        assert now - begin < timeout, job
        if now - last > 30:
            print(int(now - begin), "seconds", [i["through"] for i in job["tracks"]], flush=True)
            last = now
        time.sleep(.04 if tip < 300 else .5)


def state(api, tip, earliest=None):
    r = api(UTXO)
    assert r["current"] and r["height"] == tip and r["derived"], r
    start = max(0, tip - 288) if earliest is None else earliest
    assert r["undo"] == tip - start and r["earliest"] == start, r
    # Spot checks against independently replayed checkpoints. The optional
    # TestRC12PublishedCoins additionally verifies every live key and value.
    known = {170: (171, 850_000_000_000), 8760: (8344, 43_800_000_000_000),
             100000: (71888, 499_990_000_000_000), 250000: (6802755, 1_149_986_480_131_183)}
    if tip in known:
        assert (r["rows"], r["total_sats"]) == known[tip], r
    return {k: r[k] for k in ("rows", "total_sats", "height", "block_hash", "undo")}


def check_rows(api):
    hits = api(POS, dict(id=LOOKUPS[0], txid=TEST["PAY"]))["matches"]
    assert len(hits) == 1 and hits[0]["height"] == 170 and hits[0]["tx_index"] == 1
    spent = api(POS, dict(id=LOOKUPS[3], txid=TEST["FUND"], vout=0))["matches"]
    assert len(spent) == 1 and spent[0]["height"] == 170 and spent[0]["input_index"] == 0
    row = api("table/output-row", dict(height=170, tx_index=1, vout=1))
    assert row["txid"] == TEST["PAY"] and row["offset"] == 410
    assert row["value_sats"] == 4_000_000_000 and row["script_pubkey"]
    return row["script_pubkey"]


def invoke(client, *args):
    return subprocess.run([str(client), *args], cwd=client.parent, timeout=25, capture_output=True,
                          creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))


def exercise(client, root, archive, tip, timeout):
    folder = root / "probe"
    folder.mkdir()
    exe = folder / ("GatewayClient.exe" if os.name == "nt" else "gateway-client")
    shutil.copy2(client, exe)
    (folder / "portable.marker").touch()
    compatible = invoke(exe, "compatibility")
    compatible.check_returncode()
    view = json.loads(compatible.stdout)
    edition = view["candidate"].lower()
    assert edition in ("rc12", "rc13") and view["sources_only"] == (edition == "rc13")
    assert view["profile_storage"] == 8 and view["transactions_index"] == 3
    expected = json.loads((HERE.parent / "testdata" / "rc12-index-contract.json").read_text(encoding="utf-8"))
    assert view["index_recipes"] == expected
    profile = folder / "Gateway Data"
    assert not profile.exists()
    for foreign in ("rc11", "rc12" if edition == "rc13" else "rc13"):
        other = root / foreign
        other.mkdir()
        marker = dict(format="gateway.profile/" + foreign, network="mainnet", storage=7 if foreign == "rc11" else 8)
        (other / ("gateway-profile-" + foreign + ".json")).write_bytes((json.dumps(marker, separators=(",", ":")) + "\n").encode())
        (other / "keep").write_bytes(b"untouched")
        saved = TEST["files"](other)
        assert invoke(exe, "-data", str(other), "-no-open", "status").returncode
        assert TEST["files"](other) == saved
    print("PASS contract and rejection of two foreign profiles", flush=True)
    profile.mkdir()
    (profile / "settings.json").write_text(json.dumps(TEST["LIFE"]["OFFLINE"]), encoding="utf-8")
    marker = dict(format="gateway.profile/" + edition, network="mainnet", storage=8)
    (profile / ("gateway-profile-" + edition + ".json")).write_bytes((json.dumps(marker, separators=(",", ":")) + "\n").encode())
    path = profile / "headers" / "headers.bin"
    if archive:
        copy_prefix(archive, profile, tip)
    else:
        source, bodies = materialize(profile / "indexes")
        path.parent.mkdir()
        source.rename(path)
    headers = path.read_bytes()
    with session(exe, profile) as api:
        lib = api(LIB)
        assert not lib.get("warnings") and lib["timeline"]["sources_only"] == (edition == "rc13")
        if edition == "rc13":
            assert not lib["programs"] and not lib["output_columns"]["revision"] and not lib["timeline"]["enabled"]
            register(api)
        else:
            assert {p["id"]:p["revision"] for p in lib["programs"] if p["reviewed"]} == expected["definitions"]
            assert lib["output_columns"]["revision"] == expected["output_columns"]
        if not archive:
            TEST["capture"](api, tip)
        run_tracks(api, headers, tip, timeout=timeout)
        before = state(api, tip)
        script = check_rows(api)
        print("PASS indexed", before, flush=True)
    table = profile / "timeline" / "table-fields-v1"
    store = table / "transactions-v1"
    book = json.loads((store / "transactions.idx").read_bytes())
    assert len(book["Ranges"]) and len(book["Lookups"]) == 3 and book["States"]
    assert len(book["Columns"]) in (1, 2) and book["Spends"]["Pieces"]
    assert not (table / "locators-v1").exists() and (store / "state-v2").is_dir()
    assert len(list((store / "ranges").glob("*.gwt"))) == len(book["Ranges"])
    print("PASS shared ownership across", len(book["Ranges"]), "range files", flush=True)
    if not archive:
        bodies.rename(root / "sources")
    raw = profile / "indexes" / "blocks"
    raw.rename(root / "parked")
    with session(exe, profile) as api:
        assert check_rows(api) == script and state(api, tip) == before
    at = max(1, tip - 288)
    path.write_bytes(headers[:80*(at+1)])
    with session(exe, profile) as api:
        assert api(UTXO)["recover_to"] == at
        run_tracks(api, headers, at, TRACKS[3:])
        earlier = state(api, at, tip - before['undo'])
        if at < 170:
            assert TEST["found"](api, TEST["FUND"], 0)["status"] == ("unspent" if at >= 9 else "absent")
        print("PASS offline recovery", earlier, flush=True)
    path.write_bytes(headers)
    with session(exe, profile) as api:
        run_tracks(api, headers, tip, TRACKS[3:])
        assert check_rows(api) == script and state(api, tip) == before
    (root / "parked").rename(raw)
    print("PASS offline restart, rollback and replay", flush=True)
    return dict(candidate=edition, **before)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", required=True, type=Path)
    parser.add_argument("--work", type=Path)
    parser.add_argument("--archive", type=Path)
    parser.add_argument("--through", type=int, default=170)
    parser.add_argument("--timeout", type=int, default=10800, help="Maximum seconds for the initial build")
    args = parser.parse_args()
    if args.timeout < 1:
        parser.error("Timeout must be positive")
    if not __debug__:
        parser.error("Assertions must be enabled")
    if not 170 <= args.through <= 250000 or not args.archive and args.through != 170:
        parser.error("Use 170 for the public sample or an archive through 170 to 250000")
    if args.work:
        root = args.work.resolve()
        if args.archive and root.is_relative_to(args.archive.resolve()):
            parser.error("Use a workspace outside the archive")
        root.mkdir(parents=True)
        report = exercise(args.client, root, args.archive, args.through, args.timeout)
        (root / "result.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    else:
        with tempfile.TemporaryDirectory(prefix="gateway-shared-") as tmp:
            exercise(args.client, Path(tmp), args.archive, args.through, args.timeout)
