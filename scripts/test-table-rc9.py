"""Run real RC9 UI actions against a private portable client and public blocks."""
import argparse
import json
import os
from pathlib import Path
import runpy
import shutil
import subprocess
import tempfile
import time
from urllib.parse import urlparse, urlencode

from table_sample import materialize

HERE = Path(__file__).resolve().parent
LIFE = runpy.run_path(str(HERE / "test-table-index-restart.py"))


def verify_slide(profile, runtime, originals, height):
    """With Chrome closed, only the arriving source is made available."""
    port = urlparse(runtime["url"]).port
    def call(route, body=None):
        return LIFE["request"](port, "/api/v1/table/"+route, body)
    deadline = time.monotonic() + 45
    while time.monotonic() < deadline:
        view = call("field-run")
        if view["state"] == "following" and view["tracks"] and all(t["through"] == height for t in view["tracks"]):
            break
        assert view["state"] != "error", view
        time.sleep(.3)
    else:
        raise TimeoutError(view)
    sources = call("live")["sources"]
    assert len(sources) == 1, sources
    head = sources[0]
    assert (head["state"], head["keep"], head["from"], head["to"]) == ("ready", 2, height-1, height), head
    assert set(head["fields"]) == {"header", "block", "outputs.value_sats", "outputs.script_pubkey"}, head
    for pos in (height-1, height):
        params = urlencode(dict(id=head["id"],revision=head["revision"],scope="block",height=pos,offset=0,limit=1))
        row = call("segments?"+params)["rows"][0]
        assert bytes.fromhex(row["block_hex"]) == originals[pos].read_bytes()
    key = dict(kind="live", id=head["id"], revision=head["revision"])
    match = call("secondary", dict(action="filter", source=key, table="outputs", field="value_sats"))
    expected = [(5_000_000_000, h) for h in (height-1, height)]
    if height == 170:
        expected.extend([(1_000_000_000,170),(4_000_000_000,170)])
    assert match["mode"] == "index", match["mode"]
    assert [(int(r["key"]["value"]),r["location"]["height"]) for r in match["rows"]] == sorted(expected)
    assert len(list((profile / "indexes" / "sources").glob("*.block"))) <= 1
    print("PASS one shared rolling window and Live index", height-1, height, flush=True)


def run(source, width, stages, report):
    with tempfile.TemporaryDirectory(prefix="gateway-rc9-") as temp:
        root = Path(temp)
        client = root / "GatewayClient.exe"
        shutil.copyfile(source, client)
        (root / "portable.marker").touch()
        profile = root / "Gateway Data"
        headers, bodies = materialize(profile / "indexes")
        (profile / "headers").mkdir()
        checked = headers.read_bytes()
        chain = profile / "headers" / "headers.bin"
        headers.rename(chain)
        if "rolling" in stages:
            chain.write_bytes(checked[:169*80])
            archived = root / "original"
            archived.mkdir()
            by_header = {checked[h*80:(h+1)*80]: h for h in range(171)}
            originals = {}
            for src in bodies.glob("*.block"):
                height = by_header[src.read_bytes()[:80]]
                originals[height] = archived / src.name
                src.rename(originals[height])
                if 167 <= height <= 168:
                    shutil.copyfile(originals[height], src)
        (profile / "settings.json").write_text(json.dumps(LIFE["OFFLINE"]), encoding="utf-8")
        for stage in stages:
            if stage == "slide":
                for height in (169, 170, 170):
                    # Keep only the new source file for each arrival. Both
                    # earlier blocks and all sources on final restart are gone.
                    for src in bodies.glob("*.block"):
                        src.rename(root / ("used-" + src.name))
                    if chain.stat().st_size < (height+1)*80:
                        chain.write_bytes(checked[:(height+1)*80])
                        src = originals[height]
                        shutil.copyfile(src, bodies / src.name)
                    with LIFE["running"](client, profile):
                        runtime = json.loads((profile / "runtime.json").read_text(encoding="utf-8"))
                        verify_slide(profile, runtime, originals, height)
                continue
            if stage == "offline":
                bodies.rename(root / "offline")
            with LIFE["running"](client, profile):
                runtime = json.loads((profile / "runtime.json").read_text(encoding="utf-8"))
                env = dict(os.environ, GATEWAY_TRACK_TEST_PID=str(runtime["pid"]))
                js = HERE / "test-table-rc9-browser.js"
                if stage == "builtins":
                    js = HERE / "test-table-builtins-browser.js"
                subprocess.run(["node", str(js), runtime["url"], stage, str(width), str(report or "")],
                               check=True, timeout=200, env=env)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", required=True, type=Path)
    parser.add_argument("--report", type=Path)
    parser.add_argument("--width", type=int, default=1360)
    parser.add_argument("stages", nargs="*", default=["extract", "offline"])
    args = parser.parse_args()
    run(args.client, args.width, args.stages, args.report)
