#!/usr/bin/env python3
"""Exercise Timeline's running block fields on private portable profiles only.

The repository fixture covers transaction dependencies and a nonzero start.
Supply --headers for a second run crossing the old 90,000-height limit.
"""
import argparse
import json
import os
from pathlib import Path
import runpy
import shutil
import subprocess
import sys
import tempfile

sys.dont_write_bytecode = True
from table_sample import materialize

HERE = Path(__file__).resolve().parent
REST = runpy.run_path(str(HERE / "test-table-index-restart.py"))


def check(client, width, extra_headers=None):
    with tempfile.TemporaryDirectory(prefix="gw-roll-") as temp:
        folder = Path(temp)
        local = folder / "GatewayClient.exe"
        shutil.copyfile(client, local)
        (folder / "portable.marker").touch()
        profile = folder / "blocks-on-demand-data"
        sample, bodies = materialize(profile / "indexes")
        (profile / "headers").mkdir()
        headers = profile / "headers/headers.bin"
        sample.rename(headers)
        (profile / "settings.json").write_text(json.dumps(REST["OFFLINE"]), encoding="utf-8")
        last = 170
        phases = ["save", "recheck"]
        if extra_headers:
            last = 90000
            with extra_headers.open("rb") as stream:
                data = stream.read((last + 1) * 80)
            assert len(data) == (last + 1) * 80 and data.startswith(headers.read_bytes())
            headers.write_bytes(data)
            phases = ["interrupt", "resume", "recheck"]

        for phase in phases:
            with REST["running"](local, profile):
                runtime = json.loads((profile / "runtime.json").read_text(encoding="utf-8"))
                env = dict(os.environ, GATEWAY_TRACK_TEST_PID=str(runtime["pid"]))
                subprocess.run(["node", str(HERE / "test-table-field-stream-browser.js"), runtime["url"],
                                phase, str(width), str(last)], env=env, check=True, timeout=720)
            if phase == phases[0]:
                bodies.rename(folder / "withheld")
                assert not any(profile.rglob("*.block"))


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--client", type=Path, required=True)
    cli.add_argument("--width", type=int, choices=(1360, 390), default=1360)
    cli.add_argument("--headers", type=Path)
    args = cli.parse_args()
    if not __debug__:
        cli.error("Run with assertions enabled")
    binary = args.client.resolve(strict=True)
    check(binary, args.width)
    if args.headers:
        check(binary, args.width, args.headers.resolve(strict=True))
