#!/usr/bin/env python3
"""Check Long runs → Calculate through a real shutdown with no raw blocks left.

Supply --client with the freshly built local GatewayClient and NODE_PATH containing
Playwright. Optionally supply a local headers.bin to exercise over 512 heights.
Everything runs offline under a new portable profile at each viewport.
"""
import argparse
import json
from pathlib import Path
import runpy
import shutil
import subprocess
import sys
import tempfile

sys.dont_write_bytecode = True
from table_sample import materialize

ROOT = Path(__file__).resolve().parents[1]
HELPERS = runpy.run_path(str(ROOT / "scripts/test-table-index-restart.py"))
FIELDS = "header block transactions inputs outputs value_sats script_pubkey script_sig witnesses operations".split()


def check(client, width, extra_headers):
    with tempfile.TemporaryDirectory(prefix="gw-cont-") as temp:
        folder = Path(temp)
        profile = folder / "blocks-on-demand-data"
        sample, sources = materialize(profile / "indexes")
        (profile / "headers").mkdir()
        headers = profile / "headers/headers.bin"
        sample.rename(headers)
        if extra_headers:
            with extra_headers.open("rb") as stream:
                data = stream.read(80*600)
            assert len(data) == 80*600 and data.startswith(headers.read_bytes())
            headers.write_bytes(data)
        local = folder / "GatewayClient.exe"
        shutil.copyfile(client, local)
        (folder / "portable.marker").touch()
        (profile / "settings.json").write_text(json.dumps(HELPERS["OFFLINE"]), encoding="utf-8")

        def launch(phase):
            info = json.loads((profile / "runtime.json").read_text(encoding="utf-8"))
            args = ["node", "scripts/test-table-continuous-browser.js", info["url"],
                    "--temporary-profile", phase, str(width)]
            if extra_headers:
                args.append("--headers")
            subprocess.run(args, cwd=ROOT, check=True, timeout=220)

        with HELPERS["running"](local, profile):
            info = json.loads((profile / "runtime.json").read_text(encoding="utf-8"))
            port = int(info["url"].rsplit(":", 1)[1])

            def post(**body):
                return HELPERS["request"](port, "/api/v1/table/segments", body)

            def prepare(start, end, fields, count):
                row = post(action="create", fields=fields, **{"from": start, "to": end})
                for _ in range(count):
                    assert row["state"] == "active", row
                    row = post(action="advance", id=row["id"], previous=row["revision"],
                               max_blocks=64 if fields == FIELDS else 512)
                assert row["state"] == "ready" and row["segments"] == count, row
                return row

            prepare(0, 170, FIELDS, 3)
            prepare(9, 170, FIELDS, 3)
            if extra_headers:
                prepare(0, 599, ["header"], 2)
            launch("save")
        # Detach the source bodies. Restart tests may only use verified chunks.
        sources.rename(folder / "outside-profile")
        assert not any(profile.rglob("*.block"))
        with HELPERS["running"](local, profile):
            launch("resume")
        print(f"PASS continuous offline restart, {width}px", flush=True)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--client", type=Path, required=True)
    cli.add_argument("--headers", type=Path)
    cli.add_argument("--width", type=int, choices=(1360, 390))
    if not __debug__:
        cli.error("Run with assertions enabled")
    args = cli.parse_args()
    for viewport in ([args.width] if args.width else [1360, 390]):
        check(args.client.resolve(strict=True), viewport, args.headers)
