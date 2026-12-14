"""Exercise real Timeline writes and restart without touching an installed profile."""
from pathlib import Path
import argparse
import json
import os
import runpy
import shutil
import subprocess
import tempfile

from table_sample import LAST, materialize

HERE = Path(__file__).resolve().parent
REST = runpy.run_path(str(HERE / "test-table-index-restart.py"))


def check(source, width, live=False, bands=False, mixed=False):
    with tempfile.TemporaryDirectory(prefix="gw-track-") as tmp:
        folder = Path(tmp)
        client = folder / source.name
        shutil.copyfile(source, client)
        (folder / "portable.marker").touch()
        profile = folder / "blocks-on-demand-data"
        headers, bodies = materialize(profile / "indexes")
        (profile / "headers").mkdir()
        headers.rename(profile / "headers" / "headers.bin")
        (profile / "settings.json").write_text(json.dumps(REST["OFFLINE"]), encoding="utf-8")

        script = HERE / ("test-table-track-live-browser.js" if live else "test-table-track-controls-browser.js")

        def phase(name):
            with REST["running"](client, profile):
                runtime = json.loads((profile / "runtime.json").read_text(encoding="utf-8"))
                env = dict(os.environ, GATEWAY_TRACK_TEST_PID=str(runtime["pid"]))
                subprocess.run(["node", str(script),
                                runtime["url"], name, str(width)], check=True, timeout=220, env=env)

        if bands or mixed:
            stage = "bands" if bands else "mixed"
            phase(stage)
            bodies.rename(folder / "offline")
            phase(stage + "-recheck")
            return

        missing = bodies / (LAST + ".block")
        parked = missing.rename(folder / "missing.block")
        phase("gap")
        if live:
            # A verified prefix has to survive even if only the latest body
            # is available at the next launch.
            bodies.rename(folder / "prefix")
            bodies.mkdir()
        parked.rename(missing)
        phase("extend" if live else "save")
        bodies.rename(folder / "offline")
        phase("recheck")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", type=Path, required=True)
    parser.add_argument("--width", type=int, action="append")
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--bands", action="store_true", help="Fill a missing range between two saved ranges")
    modes.add_argument("--live", action="store_true", help="Test Live catch-up, append and cold replay")
    modes.add_argument("--mixed", action="store_true", help="Run field overrides, a global range and Live in one review")
    args = parser.parse_args()
    for size in args.width or ([1360] if args.live else [1360, 390]):
        check(args.client.resolve(strict=True), size, args.live, args.bands, args.mixed)
