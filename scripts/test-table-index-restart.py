#!/usr/bin/env python3
"""Run a local Table preview through offline saves and clean process restarts.

python scripts/test-table-index-restart.py --client build/review/field-index/new-GatewayClient.exe
Supply --headers for a separate local headers.bin. Only the first three headers
are copied. Without --headers, use the pinned 0.7.9 fixture. No bodies required.
"""
import argparse
from contextlib import contextmanager
from hashlib import sha256
from http.client import HTTPConnection
import json
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
REVIEW = ROOT / "build" / "review"
ROUTE = "/api/v1/table/block-hashes"
REF = json.loads((ROOT / "testdata/table-header-reference-079.json").read_text(encoding="utf-8"))
HEADERS = b"".join(bytes.fromhex(r["header_hex"]) for r in REF["rows"][:3])
ROWS = [{"height": r["height"], "value": r["block_hash"]} for r in REF["rows"][:3]]
OFFLINE = dict(network_disabled=True, headers_paused=True, core_disabled=True, core_mount_disabled=True,
               privacy_mode=True, serve_data=False, serve_gateway_data=False, share_cache=False,
               cache_blocks=False, lan_discovery=False, ord_enabled=False, onboarded=True)


def request(port, path, data=None, status=200):
    # Local connection only. No proxies, redirects or discovery of other clients.
    conn = HTTPConnection("127.0.0.1", port, timeout=10)
    try:
        body = None if data is None else json.dumps(data).encode()
        conn.request("GET" if body is None else "POST", path, body, {"Content-Type": "application/json"})
        response = conn.getresponse()
        raw = response.read()
        assert response.status == status, (path, status, response.status, raw[:220])
        if path == ROUTE:
            assert response.getheader("Cache-Control") == "no-store"
        return json.loads(raw)
    finally:
        conn.close()


@contextmanager
def running(client, profile, *, connected=False):
    # Deliberately omit -data. A standalone launch must pick up this profile.
    runtime = profile / "runtime.json"
    assert not runtime.exists()
    proc = subprocess.Popen([str(client), "-background", "-no-tray", "-http", "127.0.0.1:0"],
                            cwd=client.parent, creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0),
                            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        deadline = time.monotonic() + 45
        while time.monotonic() < deadline:
            assert proc.poll() is None, "Test client exited during startup"
            try:
                info = json.loads(runtime.read_text(encoding="utf-8"))
                assert info["pid"] == proc.pid
                match = re.fullmatch(r"http://127\.0\.0\.1:(\d+)", info["url"])
                assert match, "Test process must have a local runtime"
                port = int(match[1])
                assert request(port, "/api/v1/runtime/ping")["pid"] == proc.pid
                break
            except (OSError, json.JSONDecodeError):
                time.sleep(0.05)
        else:
            raise TimeoutError("Waiting for the isolated portable profile")
        try:
            settings = request(port, "/api/v1/settings")["settings"]
            expected_settings = dict(OFFLINE)
            if connected:
                expected_settings.update(network_disabled=False, headers_paused=False)
            for key, expected in expected_settings.items():
                assert settings[key] is expected, f"Unexpected test setting {key}"
            yield lambda *args: request(port, ROUTE, *args)
        finally:
            # Check ownership again before issuing the graceful quit request.
            assert proc.poll() is None and request(port, "/api/v1/runtime/ping")["pid"] == proc.pid
            assert request(port, "/api/v1/runtime/quit", {})["quitting"]
            assert proc.wait(timeout=25) == 0 and not runtime.exists()
    finally:
        if proc.poll() is None:
            proc.terminate()  # Only this subprocess, and only if the test failed.
            proc.wait(timeout=10)


def exercise(folder, source, headers):
    profile = folder / "blocks-on-demand-data"
    profile.mkdir()
    (folder / "portable.marker").touch()
    client = folder / "GatewayClient.exe"
    shutil.copyfile(source, client)
    (profile / "settings.json").write_text(json.dumps(OFFLINE), encoding="utf-8")
    header_file = profile / "headers" / "headers.bin"
    header_file.parent.mkdir()
    header_file.write_bytes(headers)
    column = profile / "recipe-workbench" / "table-fields-v1" / "block-hash.bin"

    with running(client, profile) as api:
        initial = api()
        assert initial["state"] == "empty" and initial["rows"] == [] and not column.exists()
        assert initial["source"] == REF["reference"]["formula"] and initial["revision"] == ""
        payload = {"source": initial["source"], "fingerprint": initial["fingerprint"],
                   "from": 0, "to": 1, "previous": "", "rows": ROWS[:2]}
        saved = api(payload)
        assert saved["state"] == "ready" and saved["rows"] == ROWS[:2]
        assert (saved["from"], saved["to"]) == (0, 1)
        original = column.read_bytes()
        assert sha256(original).hexdigest() == saved["revision"] and len(original) == saved["bytes"]
        assert sha256(original[:-32]).digest() == original[-32:]
        assert original[-96:-32] == b"".join(bytes.fromhex(r["value"]) for r in ROWS[:2])
        mtime = column.stat().st_mtime_ns
    print(f"PASS saved 0.7.9 reference hashes at heights 0 and 1 in {len(original)} bytes")

    restart = time.perf_counter()
    with running(client, profile) as api:
        start = time.perf_counter()
        assert api() == saved
        now = time.perf_counter()
        print(f"PASS cold restart and read {(now-restart)*1000:.1f} ms, GET {(now-start)*1000:.1f} ms")
        write = dict(payload, previous=saved["revision"])
        assert api(write) == saved
        assert column.stat().st_mtime_ns == mtime and column.read_bytes() == original
        api(dict(write, fingerprint="0" * 64), 400)
        api(dict(write, rows=[ROWS[0], dict(ROWS[1], value=ROWS[2]["value"])]), 409)
        newer = api(dict(write, to=2, rows=ROWS))
        assert newer["rows"] == ROWS and newer["revision"] != saved["revision"]
        api(write, 409)
        assert api() == newer, "Stale writer displaced newer coverage"
        assert api(dict(write, previous=newer["revision"])) == saved
    print("PASS idempotent save, changed formula, bad hash and competing revisions")

    # Simulate disk damage while the app is stopped. A valid checksum alone
    # must not let an incorrect value through the selected-header comparison.
    altered = original[:-64] + bytes.fromhex(ROWS[2]["value"])
    for state, checksum in (("damaged", original[-32:]), ("stale", sha256(altered).digest())):
        column.write_bytes(altered + checksum)
        with running(client, profile) as api:
            rejected = api()
            assert rejected["state"] == state and rejected["rows"] == [], rejected
            api(write, 409)
            assert column.read_bytes() == altered + checksum
            assert api(dict(write, previous=rejected["revision"])) == saved
            assert column.read_bytes() == original
    print("PASS checksum failure, incorrect rechecksummed value and verified repair")

    header_file.write_bytes(headers[:80])
    with running(client, profile) as api:
        missing = api()
        assert missing["state"] == "unavailable" and missing["rows"] == [], missing
        api(write, 409)
        assert column.read_bytes() == original
    header_file.write_bytes(headers)
    with running(client, profile) as api:
        assert api() == saved and column.read_bytes() == original
        assert not any(profile.rglob("*.block"))
    print("PASS offline missing header refusal and byte-identical recovery after restoration")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", type=Path, required=True)
    parser.add_argument("--headers", type=Path)
    args = parser.parse_args()
    if not __debug__:
        parser.error("Run without -O so the verification checks are active")
    client = args.client.resolve(strict=True)
    if not client.is_relative_to(REVIEW.resolve()) or client.suffix.lower() != ".exe":
        parser.error("Use a local preview executable under build/review")
    headers = HEADERS
    if args.headers:
        with args.headers.open("rb") as seed:
            headers = seed.read(len(HEADERS))
        assert headers == HEADERS, "Source differs from the frozen reference"
    start = time.perf_counter()
    with tempfile.TemporaryDirectory(prefix="table-index-smoke-") as temp:
        exercise(Path(temp), client, headers)
    print(f"PASS six isolated portable launches in {time.perf_counter()-start:.2f} s")


if __name__ == "__main__":
    main()
