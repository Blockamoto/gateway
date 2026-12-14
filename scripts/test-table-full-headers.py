"""Exercise a disposable Gateway's entire selected header range, without peers.

Pass a localhost URL, --temporary-profile and --headers <Genesis-first headers.bin>.
Run with --stop-after 261, restart the same copy, rerun without the stop,
then restart once more and supply --verify-only to check the durable result.
This checks the selected local chain. It does not validate transaction bodies.
"""
import argparse
import hashlib
import http.client
import json
from pathlib import Path
import struct
import time
from urllib.parse import urlencode, urlsplit

ROUTE = "/api/v1/table/segments"
GENESIS = "000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f"


def require(ok, detail):
    if not ok:
        raise RuntimeError(detail)


def verify(rows, start, f, previous):
    for height, row in enumerate(rows, start=start):
        header = f.read(80)
        require(len(header) == 80, f"short header at {height}")
        digest = hashlib.sha256(hashlib.sha256(header).digest()).digest()
        version, parent, merkle, seconds, bits, nonce = struct.unpack("<i32s32sIII", header)
        expected = dict(height=height, block_hash=digest[::-1].hex(),
                        previous_hash=parent[::-1].hex(), merkle_root=merkle[::-1].hex(),
                        header_hex=header.hex(), timestamp=seconds, version=version,
                        bits=bits, nonce=nonce)
        require(previous == parent, f"broken predecessor at {height}")
        require(height > 0 or expected["block_hash"] == GENESIS, "wrong Genesis")
        for key, value in expected.items():
            require(value == row.get(key), f"mismatch at {height} in {key}")
        previous = digest
    return previous


def run(args, conn):
    started = time.monotonic()

    def call(method="POST", **params):
        if method == "POST":
            conn.request(method, ROUTE, json.dumps(params), {"Content-Type": "application/json"})
        else:
            conn.request(method, ROUTE + "?" + urlencode(params))
        response = conn.getresponse()
        raw = response.read()
        require(response.status == 200, (response.status, raw[:240]))
        return json.loads(raw)

    count, extra = divmod(args.headers.stat().st_size, 80)
    require(count >= 1 and not extra, "headers.bin length must be a multiple of 80")
    state = call(action="create", fields=["header"], **{"from": 0, "to": count - 1})
    if args.verify_only:
        require(state["through"] == count - 1, "complete the run before --verify-only")
    print("initial", state["state"], state["segments"], state["verified_through"], flush=True)
    while state["state"] != "ready":
        require(state["state"] in ("resume", "active"), state)
        if args.stop_after and state["checked_segments"] >= args.stop_after:
            print("Paused after", state["checked_segments"], "chunks at", state["verified_through"])
            return
        action = "resume" if state["state"] == "resume" else "advance"
        require(not args.verify_only or action == "resume", "refused unexpected write")
        earlier = state
        state = call(action=action, id=state["id"], previous=state["revision"])
        require(state["checked_segments"] == earlier["checked_segments"] + 1 and
                earlier["verified_through"] < state["verified_through"] <= count - 1, state)
        if state["checked_segments"] % 250 == 0:
            print(action, state["checked_segments"], state["verified_through"], flush=True)
    require(state["through"] == state["verified_through"] == count - 1, state)
    print("ready", state["segments"], state["bytes"], "bytes", round(time.monotonic()-started, 1), "s", flush=True)
    height, previous = 0, bytes(32)
    with args.headers.open("rb") as f:
        for chunk in range(state["segments"]):
            offset = 0
            while True:
                page = call("GET", id=state["id"], revision=state["revision"],
                            chunk=chunk, scope="header", offset=offset, limit=500)
                rows = page.get("rows")
                require(page["revision"] == state["revision"] and
                        page["from"] + offset == height and rows, f"unexpected page {chunk}/{offset}")
                previous = verify(rows, height, f, previous)
                height += len(rows)
                offset += len(rows)
                if height == page["to"] + 1:
                    break
                require(height <= page["to"], "overlapping records")
            if (chunk+1) % 250 == 0:
                print("compared", height, flush=True)
        require(not f.read(1) and height == count and previous[::-1].hex() == state["to_hash"], "tip mismatch")
    print("PASS", count, "headers, all fields, hashes and predecessor links in",
          round(time.monotonic()-started, 1), "s")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("url")
    parser.add_argument("--headers", type=Path, required=True)
    parser.add_argument("--temporary-profile", action="store_true", required=True)
    parser.add_argument("--stop-after", type=int)
    parser.add_argument("--verify-only", action="store_true")
    args = parser.parse_args()
    url = urlsplit(args.url)
    require(url.scheme == "http" and url.hostname == "127.0.0.1" and url.port, "loopback URL required")
    connection = http.client.HTTPConnection(url.hostname, url.port, timeout=90)
    try:
        run(args, connection)
    finally:
        connection.close()
