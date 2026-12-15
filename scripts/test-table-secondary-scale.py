#!/usr/bin/env python3
"""Compare saved header searches with a scan and a secondary index.

Uses a connected, disposable copy of a trusted Table preview. No user profile
or block bodies are needed. A median is a measurement for this file, field,
machine and storage layout. It does not predict costs for output scripts.
"""

import argparse
from heapq import nlargest, nsmallest
from http.client import HTTPConnection
import json
from pathlib import Path
import runpy
import shutil
from statistics import median
import struct
import tempfile
import time
from urllib.parse import urlparse

CONNECTED = runpy.run_path(str(Path(__file__).with_name("test-table-track-connected.py")))
LIFE = CONNECTED["LIFE"]


def benchmark(port, headers, start, end, repeats):
    def post(route, **args):
        # Use the same deadline as Table. The normal smoke helper's 10 s
        # budget can expire on the last verification of a million headers.
        conn = HTTPConnection("127.0.0.1", port, timeout=95)
        try:
            conn.request("POST", "/api/v1/table/" + route, json.dumps(args).encode(),
                         {"Content-Type": "application/json"})
            response = conn.getresponse()
            data = response.read()
            if response.status != 200:
                raise RuntimeError((route, response.status, data[:200]))
            return json.loads(data)
        finally:
            conn.close()

    # Independent oracle using the last four bytes of each 80-byte header.
    with headers.open("rb") as file:
        file.seek(80 * start)
        raw = file.read(80 * (end - start + 1))
    count = end - start + 1
    assert len(raw) == 80 * count

    def entries():
        for pos, (nonce,) in enumerate(struct.iter_unpack("<76xI", raw)):
            yield nonce, start + pos

    needle = struct.unpack_from("<I", raw, (count // 2) * 80 + 76)[0]
    heights = [h for value, h in entries() if value == needle]
    extrema = {False: nsmallest(10, entries()), True: nlargest(10, entries())}
    then = time.perf_counter()
    source = post("segments", action="create", fields=["header"], **{"from": start, "to": end})
    for i in range((count + 511) // 512):
        if i and i % 512 == 0:
            print("Checked", i * 512, "headers", flush=True)
        assert source["state"] == "active", source.get("message")
        source = post("segments", action="advance", id=source["id"],
                      previous=source["revision"], max_blocks=512)
    assert source["state"] == "ready" and source["segments"] == (count + 511) // 512
    print("Saved", count, "headers in", source["segments"], "parts over",
          round(time.perf_counter() - then, 2), "seconds", flush=True)

    def lookup(action, **args):
        ref = dict(kind="segments", id=source["id"], revision=source["revision"])
        return post("secondary", action=action, source=ref, table="header", field="nonce", **args)

    key = dict(kind="integer", value=str(needle))
    for mode in ("scan", "index"):
        if mode == "index":
            then, tag, parts = time.perf_counter(), "", 0
            while True:
                info = lookup("build", previous=tag)["indexes"][0]
                assert parts < info["parts"] <= source["segments"]
                if info["state"] == "ready":
                    break
                assert info["state"] == "updating"
                parts, tag = info["parts"], info["etag"]
            assert info["keys"] == count
            print("Built", info["bytes"], "bytes of lookup files in",
                  round(time.perf_counter() - then, 2), "seconds", flush=True)
        timings = []
        for _ in range(repeats):
            then = time.perf_counter()
            page = lookup("filter", lower=key, upper=key)
            timings.append(1000 * (time.perf_counter() - then))
            assert page["mode"] == mode and page["total"] == len(heights) and page["missing"] == 0
            assert [r["location"]["height"] for r in page["rows"]] == heights[:10]
        print(mode, "equality search in ms, median", round(median(timings), 2),
              "individual timings", [round(n, 2) for n in timings], flush=True)
        for reverse, expected in extrema.items():
            page = lookup("filter", reverse=reverse)
            assert page["mode"] == mode and page["total"] == count and page["missing"] == 0
            assert [(int(r["key"]["value"]), r["location"]["height"]) for r in page["rows"]] == expected
    print("PASS saved nonce counts and extrema in both orders for blocks", start, "through", end)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", type=Path, required=True)
    parser.add_argument("--headers", type=Path, required=True)
    parser.add_argument("--count", type=int, default=65536, help="Latest N headers in this file, or 0 for the entire snapshot")
    parser.add_argument("--repeats", type=int, default=7)
    args = parser.parse_args()
    source = args.client.resolve(strict=True)
    headers = args.headers.resolve(strict=True)
    n, rem = divmod(headers.stat().st_size, 80)
    if not __debug__ or rem or not n or not 0 <= args.count <= n or not 1 <= args.repeats <= 50:
        parser.error("Use a complete header snapshot, valid limits and Python assertions enabled")
    with tempfile.TemporaryDirectory(prefix="gw-peer-") as temp:
        root = Path(temp)
        client = root / source.name
        shutil.copyfile(source, client)
        (root / "portable.marker").touch()
        profile = root / "blocks-on-demand-data"
        (profile / "headers").mkdir(parents=True)
        shutil.copyfile(headers, profile / "headers" / "headers.bin")
        config = dict(LIFE["OFFLINE"], network_disabled=False, headers_paused=False)
        (profile / "settings.json").write_text(json.dumps(config), encoding="utf-8")
        with LIFE["running"](client, profile, connected=True):
            info = json.loads((profile / "runtime.json").read_bytes())
            port = urlparse(info["url"]).port
            CONNECTED["wait_for_chain"](port, n - 1)
            benchmark(port, headers, n - (args.count or n), n - 1, args.repeats)


if __name__ == "__main__":
    main()
