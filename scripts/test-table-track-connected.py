#!/usr/bin/env python3
"""Connected Table test using real Bitcoin peers and a disposable profile.

Pass --client and a recent --headers file. Only the public header prefix is
copied. The test catches up, exercises the real Timeline, and validates a
recent block on a second connected start. Only small ranges are submitted.
"""
import argparse
from hashlib import sha256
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


def secondary_live_check(phase, port, profile, saved):
    """Replay the 168–170 arrivals through two rolling Live owners, then recheck them cold."""
    request = LIFE["request"]

    def live(**args):
        return request(port, "/api/v1/table/live", args)

    def search(head, action="filter", status=200, **opts):
        source = dict(kind="live", id=head["id"], revision=head["revision"])
        body = dict(source=source, action=action, table="outputs", field="value_sats", **opts)
        return request(port, "/api/v1/table/secondary", body, status)

    def check(head):
        page = search(head)
        expected = [(5000000000, h, 0, 0) for h in range(head["from"], head["to"] + 1)]
        if head["to"] == 170:
            expected.extend([(1000000000, 170, 1, 0), (4000000000, 170, 1, 1)])
        assert page["mode"] == "index" and page["total"] == len(expected)
        assert page["missing"] == 0 and not page.get("next")
        assert [(int(item["key"]["value"]), item["location"]["height"],
                 item["location"]["tx_index"], item["location"]["output_index"])
                for item in page["rows"]] == sorted(expected)
        return page

    if phase == "save":
        with (profile / "headers" / "headers.bin").open("rb") as stream:
            stream.seek(168 * 80)
            anchors = {h: sha256(sha256(stream.read(80)).digest()).digest()[::-1].hex()
                       for h in range(168, 171)}
        for height in anchors:
            for keep in (1, 3):
                previous = saved.get(keep, {})
                start = previous.get("from", height)
                owner = sha256(f"test rolling amount {keep}".encode()).hexdigest()
                current = live(action="append", previous=previous.get("revision", ""), keep=keep, owner=owner,
                               fields=["header", "transactions", "outputs", "value_sats"],
                               **{"from": start, "from_hash": anchors[start], "to": height, "to_hash": anchors[height]})
                assert current["state"] == "ready" and current["from"] == max(168, height-keep+1)
                if not previous:
                    assert search(current, "build", previous="")["indexes"][0]["state"] == "ready"
                else:
                    search(previous, status=409)
                saved[keep] = current
                saved["page", keep] = check(current)
        # The shorter window must not release a shared block in the longer one.
        assert saved[1]["from"] == 170 and saved[3]["from"] == 168
    else:
        for keep in (1, 3):
            head = saved[keep]
            current = next(item for item in request(port, "/api/v1/table/live")["sources"]
                           if item["id"] == head["id"])
            for _ in range(keep):
                if current["state"] == "ready":
                    break
                assert current["state"] == "resume"
                current = live(action="resume", id=head["id"], previous=head["revision"])
            assert current["state"] == "ready" and current["revision"] == head["revision"]
            assert check(current) == saved["page", keep]
    print("PASS rolling amount indexes", phase, "one and three retained blocks, same saved pointers", flush=True)


def secondary_check(phase, port, runtime, env, saved, profile):
    """Use only the disposable client. Access the same key page on a cold restart."""
    def api(path, data=None):
        return LIFE["request"](port, "/api/v1/" + path, data)

    def downloads():
        return (api("network").get("block_download") or {}).get("responses", 0)

    before = downloads()
    if phase == "save":
        data = api("table/bitcoin-fields", {
            "from": 0, "to": 170, "previous": "",
            "fields": ["header", "transactions", "inputs", "outputs", "value_sats", "script_pubkey"],
        })
        assert data["state"] == "ready" and data["counts"]["outputs"] == 173
        subprocess.run(["node", str(HERE / "test-table-secondary-browser.js")],
                       env=dict(env, GATEWAY_SECONDARY_TEST_URL=runtime["url"]), check=True, timeout=240)

    def lookup(action, **opts):
        return api("table/secondary", {"action": action, **opts})

    if phase == "save":
        row = next(s for s in lookup("sources")["sources"] if s["kind"] == "segments" and
                   s["from"] == 0 and s["to"] == 170 and s["state"] == "ready")
        src = {key: row[key] for key in ("kind", "id", "revision")}
        selection = dict(source=src, table="outputs", field="value_sats")
        index = lookup("build", **selection, previous="")["indexes"][0]
        assert index["state"] == "ready" and index["keys"] == 173
        saved["selection"], saved["etag"] = selection, index["etag"]
    selection = saved["selection"]
    assert lookup("describe", source=selection["source"])["indexes"][0]["etag"] == saved["etag"]
    page = lookup("filter", **selection, upper={"kind": "integer", "value": "5000000000"}, upper_open=True)
    assert page["mode"] == "index" and not page.get("next")
    assert [(r["key"]["value"], r["location"]["height"], r["location"]["tx_index"],
             r["location"]["output_index"]) for r in page["rows"]] == [
        ("1000000000", 170, 1, 0), ("4000000000", 170, 1, 1)]
    if phase == "save":
        saved["page"] = page
    else:
        assert page == saved["page"]
    secondary_live_check(phase, port, profile, saved)
    assert downloads() == before, "Secondary search caused a new block download"
    print("PASS secondary", phase, "173 indexed outputs, two matching positions, zero additional downloads", flush=True)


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
        profile = folder / ("Gateway Data" if args.rc9_window else "blocks-on-demand-data")
        (profile / "headers").mkdir(parents=True)
        settings = dict(LIFE["OFFLINE"], network_disabled=False, headers_paused=False, core_disabled=True, core_mount_disabled=True, onboarded=True)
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
        secondary = {}
        for phase in (["layout"] if args.layout else ["save", "reopen"]):
            with LIFE["running"](client, profile, connected=True):
                runtime = json.loads((profile / "runtime.json").read_text(encoding="utf-8"))
                port = urlparse(runtime["url"]).port
                tip = wait_for_chain(port, size // 80 - 1)
                if target is None:
                    target = tip
                env = dict(os.environ, GATEWAY_TRACK_TEST_PID=str(runtime["pid"]))
                if args.rc9_window:
                    cmd = ["node", str(HERE / "test-table-rc9-browser.js"), runtime["url"],
                           "network-" + phase, str(args.width)]
                elif args.library:
                    env["GATEWAY_LIBRARY_SAMPLE"] = str(folder / "library.table.json")
                    if phase == "reopen":
                        assert not list((profile / "indexes" / "sources").glob("*.block"))
                    script = "test-table-index-tabs-connected.js" if args.index_tabs else "test-table-field-library-browser.js"
                    cmd = ["node", str(HERE / script), runtime["url"],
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
                if args.secondary:
                    secondary_check(phase, port, runtime, env, secondary, profile)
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
    parser.add_argument("--rc9-window", action="store_true", help="Check two recent full blocks, expansions and one Live lookup")
    parser.add_argument("--library", action="store_true", help="Test field selection, indexing and replay with the public fixture")
    parser.add_argument("--secondary", action="store_true", help="Also verify saved key indexes through restart")
    parser.add_argument("--index-tabs", action="store_true", help="Test a portable recipe with indexes defined before data")
    parser.add_argument("--layout", action="store_true", help="Only test layout and range review")
    parser.add_argument("--follow-minutes", type=int, choices=range(61), default=0, metavar="0..60",
                        help="Wait up to this long for a new peer header and its Live field data")
    args = parser.parse_args()
    if args.index_tabs and args.secondary:
        parser.error("Use --index-tabs and --secondary in separate test profiles")
    if args.secondary or args.index_tabs:
        args.library = True
    if args.rc9_window and (args.library or args.layout or args.window or args.follow_minutes):
        parser.error("Use --rc9-window on its own")
    if args.library and (args.layout or args.window or args.follow_minutes):
        parser.error("Use --library on its own")
    if args.layout and (args.window or args.follow_minutes):
        parser.error("Choose either --layout or --follow-minutes")
    main(args)
