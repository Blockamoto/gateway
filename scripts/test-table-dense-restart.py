#!/usr/bin/env python3
"""Single-height stress check with an existing archive of public mainnet data.

Requires Python, Node, Playwright, a trusted --client executable and --archive
with headers/headers.bin from Genesis plus indexes/sources/<hash>.block for
908657. The archive is read only. No existing app profile is opened or copied.
"""
import argparse
from hashlib import sha256
import json
from pathlib import Path
import runpy
import shutil
import subprocess
import sys
import tempfile
sys.dont_write_bytecode = True

ROOT = Path(__file__).resolve().parents[1]
LIFE = runpy.run_path(str(ROOT / "scripts/test-table-index-restart.py"))
HEIGHT = 908657
FIELDS = "header block transactions inputs outputs value_sats script_pubkey script_sig witnesses operations".split()


def exercise(client, archive):
    with tempfile.TemporaryDirectory(prefix="gw-dense-") as temp:
        folder = Path(temp)
        profile = folder / "blocks-on-demand-data"
        (profile / "headers").mkdir(parents=True)
        (profile / "settings.json").write_text(json.dumps(LIFE["OFFLINE"]), encoding="utf-8")
        (folder / "portable.marker").touch()
        local = folder / "GatewayClient.exe"
        shutil.copyfile(client, local)
        with (archive / "headers/headers.bin").open("rb") as src:
            chain = src.read(80 * (HEIGHT + 1))
        assert len(chain) == 80 * (HEIGHT + 1)
        header = chain[-80:]
        h = sha256(sha256(header).digest()).digest()[::-1].hex()
        (profile / "headers/headers.bin").write_bytes(chain)
        del chain
        sources = profile / "indexes/sources"
        sources.mkdir(parents=True)
        path = archive / "indexes/sources" / (h + ".block")
        assert not path.is_symlink() and path.stat().st_size == 1569487
        with path.open("rb") as raw:
            assert raw.read(80) == header
        shutil.copyfile(path, sources / path.name)

        def url():
            return json.loads((profile / "runtime.json").read_text(encoding="utf-8"))["url"]

        def browser(phase, row):
            subprocess.run(["node", "scripts/test-table-dense-browser.js", url(),
                            "--temporary-profile", phase, json.dumps({"id": row["id"]})],
                           cwd=ROOT, check=True, timeout=300)

        with LIFE["running"](local, profile):
            port = int(url().rsplit(":", 1)[1])
            api = "/api/v1/table/segments"
            plan = LIFE["request"](port, api, {"action": "create", "fields": FIELDS, "from": HEIGHT, "to": HEIGHT})
            assert plan["from_hash"] == plan["to_hash"] == h
            saved = LIFE["request"](port, api, {"action": "advance", "id": plan["id"], "previous": plan["revision"]})
            assert saved["state"] == "ready" and saved["segments"] == 1
            browser("save", saved)
        sources.rename(folder / "outside-profile")
        assert not any(profile.rglob("*.block"))
        with LIFE["running"](local, profile):
            browser("replay", saved)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", type=Path, required=True)
    parser.add_argument("--archive", type=Path, required=True)
    args = parser.parse_args()
    if not __debug__:
        parser.error("Run with assertions enabled")
    exercise(args.client.resolve(strict=True), args.archive.resolve(strict=True))
