#!/usr/bin/env python3
"""Connected Table test using real Bitcoin peers and a disposable profile.

Pass --client and a recent --headers file. Only the public header prefix is
copied. The test catches up, exercises the real Timeline, and validates a
recent block on a second connected start. Only small ranges are submitted.
"""
import argparse
import json
import os
from pathlib import Path
import runpy
import shutil
import subprocess
import tempfile
import time
from urllib.parse import urlparse

HERE = Path(__file__).resolve().parent
LIFE = runpy.run_path(str(HERE / "test-table-index-restart.py"))


def wait_for_chain(port, minimum):
    deadline = time.monotonic() + 120
    while time.monotonic() < deadline:
        net = LIFE["request"](port, "/api/v1/network")
        state = net["headers"]
        assert net["enabled"] and not net["headers_user_paused"]
        if (net["connected"] >= 2 and state["ready"] and not state["syncing"]
                and state["header_height"] >= minimum):
            print("Connected to", net["connected"], "Bitcoin peers at", state["header_height"], flush=True)
            return state["header_height"]
        time.sleep(.4)
    raise TimeoutError("Need two connected Bitcoin peers and the expected recent header chain")


def main(args):
    source = args.client.resolve(strict=True)
    headers = args.headers.resolve(strict=True)
    size = headers.stat().st_size
    if size < 80 * 100 or size % 80:
        raise ValueError("Provide a recent file of 80-byte Bitcoin headers")
    with tempfile.TemporaryDirectory(prefix="gw-peer-") as tmp:
        folder = Path(tmp)
        client = folder / source.name
        shutil.copyfile(source, client)
        (folder / "portable.marker").touch()
        profile = folder / "blocks-on-demand-data"
        (profile / "headers").mkdir(parents=True)
        settings = dict(LIFE["OFFLINE"], network_disabled=False, headers_paused=False)
        (profile / "settings.json").write_text(json.dumps(settings), encoding="utf-8")
        # Leave the latest header out. Peer catch-up must restore at least it.
        with headers.open("rb") as src, (profile / "headers" / "headers.bin").open("wb") as dst:
            left = size - 80
            while left:
                chunk = src.read(min(left, 1024 * 1024))
                if not chunk:
                    raise EOFError("Header prefix changed during copy")
                left -= dst.write(chunk)
        if args.library:
            # Only public blocks go into the disposable process. The header
            # chain and validation still come from its active Bitcoin peers.
            from table_sample import materialize
            materialize(profile / "indexes")
        target = None
        for phase in (["layout"] if args.layout else ["save", "reopen"]):
            with LIFE["running"](client, profile, connected=True):
                runtime = json.loads((profile / "runtime.json").read_text(encoding="utf-8"))
                port = urlparse(runtime["url"]).port
                tip = wait_for_chain(port, size // 80 - 1)
                if target is None:
                    target = tip
                env = dict(os.environ, GATEWAY_TRACK_TEST_PID=str(runtime["pid"]))
                if args.library:
                    env["GATEWAY_LIBRARY_SAMPLE"] = str(folder / "library.table.json")
                    if phase == "reopen":
                        assert not list((profile / "indexes" / "sources").glob("*.block"))
                    cmd = ["node", str(HERE / "test-table-field-library-browser.js"), runtime["url"],
                           phase, str(args.width)]
                elif phase == "layout":
                    cmd = ["node", str(HERE / "test-table-timeline-browser.js"), runtime["url"],
                           "--width=" + str(args.width)]
                else:
                    cmd = ["node", str(HERE / "test-table-track-connected-browser.js"), runtime["url"],
                           phase, str(args.width), str(target), str(args.follow_minutes)]
                    if args.window:
                        cmd.append("window")
                subprocess.run(cmd, check=True, timeout=360 + 60 * args.follow_minutes, env=env)
                if not args.library:
                    assert not list((profile / "indexes" / "sources").glob("*.block")), "Raw source retained"
            if args.library and phase == "save":
                # Withhold the test fixture on the second launch. Only saved
                # sources are available to the replay, with networking enabled.
                (profile / "indexes" / "sources").rename(folder / "withheld")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", type=Path, required=True)
    parser.add_argument("--headers", type=Path, required=True, help="Recent public header chain")
    parser.add_argument("--width", type=int, choices=(1360, 390, 360, 320), default=1360)
    parser.add_argument("--window", action="store_true", help="Verify three independent rolling fields and raw block bytes")
    parser.add_argument("--library", action="store_true", help="Test field selection, indexing and replay with the public fixture")
    parser.add_argument("--layout", action="store_true", help="Only test layout and range review")
    parser.add_argument("--follow-minutes", type=int, choices=range(61), default=0, metavar="0..60",
                        help="Wait up to this long for a new peer header and its Live field data")
    args = parser.parse_args()
    if args.library and (args.layout or args.window or args.follow_minutes):
        parser.error("Use --library on its own")
    if args.layout and (args.window or args.follow_minutes):
        parser.error("Choose either --layout or --follow-minutes")
    main(args)
