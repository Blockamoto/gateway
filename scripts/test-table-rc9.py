"""Run real RC9 UI actions against a private portable client and public blocks."""
import argparse
import json
import os
from pathlib import Path
import runpy
import shutil
import subprocess
import tempfile

from table_sample import materialize

HERE = Path(__file__).resolve().parent
LIFE = runpy.run_path(str(HERE / "test-table-index-restart.py"))


def run(source, width, stages, report):
    with tempfile.TemporaryDirectory(prefix="gateway-rc9-") as temp:
        root = Path(temp)
        client = root / "GatewayClient.exe"
        shutil.copyfile(source, client)
        (root / "portable.marker").touch()
        profile = root / "Gateway Data"
        headers, bodies = materialize(profile / "indexes")
        (profile / "headers").mkdir()
        headers.rename(profile / "headers" / "headers.bin")
        (profile / "settings.json").write_text(json.dumps(LIFE["OFFLINE"]), encoding="utf-8")
        for stage in stages:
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
