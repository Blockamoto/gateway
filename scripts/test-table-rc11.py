#!/usr/bin/env python3
"""Exercise an isolated, offline RC11 desktop profile through the packaged app."""
import argparse
import hashlib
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
MARKER = "gateway-profile-rc11.json"


def digest(tree):
    return {p.relative_to(tree).as_posix(): hashlib.sha256(p.read_bytes()).hexdigest()
            for p in tree.rglob("*") if p.is_file()}


def run(source, width, stages, report):
    with tempfile.TemporaryDirectory(prefix="gateway-rc11-") as temp:
        root = Path(temp)
        client = root / ("GatewayClient.exe" if os.name == "nt" else "GatewayClient")
        shutil.copy2(source, client)
        (root / "portable.marker").touch()
        profile = root / "Gateway Data"
        headers, bodies = materialize(profile / "indexes")
        (profile / "headers").mkdir()
        headers.rename(profile / "headers" / "headers.bin")
        (profile / "settings.json").write_text(json.dumps(LIFE["OFFLINE"]), encoding="utf-8")
        old = digest(profile)
        probe = subprocess.run([str(client), "-background", "-no-tray", "-http", "127.0.0.1:0"],
                               cwd=root, timeout=15, capture_output=True,
                               creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
        assert probe.returncode and old == digest(profile), "Unmarked existing profile was changed"
        (profile / MARKER).write_bytes(b'{"format":"gateway.profile/rc11","network":"mainnet","storage":6}\n')
        for stage in stages:
            if (stage in ("offline", "review-offline", "engine-rollback", "engine-rebuild", "copy-reopen", "copy-clear", "transactions-reopen", "chain-state-reopen") or stage.startswith("engine") and stage.endswith("reopen")) and bodies.exists():
                bodies.rename(root / "offline")
            if stage == "offline" or stage == "engine-rebuild":
                # A locators run can also save the raw segments. Move every
                # source in this disposable fixture out of the reader's path.
                segments = profile / "indexes" / "blocks"
                if segments.exists():
                    segments.rename(root / "offline-segments")
            if stage == "engine-rebuild":
                # This test owns a temporary profile. Leave only the primary
                # fields and locators for a clean rebuild of membership.
                table = profile / "timeline" / "table-fields-v1"
                book = table / "transactions-v1"
                assert (book / "transactions.idx").is_file()
                assert not (table / "utxo-v1").exists() and not bodies.exists()
                (book / "unspent").rename(root / "detached-membership")
            if stage == "engine-rollback":
                # Only shorten the disposable sample. Neither funding nor
                # spending block bodies are available to the recovery pass.
                with (profile / "headers" / "headers.bin").open("r+b") as f:
                    assert f.seek(0, os.SEEK_END) == 171 * 80
                    f.truncate(170 * 80)
            if stage == "restore":
                (root / "offline").rename(bodies)
                if (root / "offline-segments").exists():
                    (root / "offline-segments").rename(profile / "indexes" / "blocks")
            if stage == "setup":
                settings = dict(LIFE["OFFLINE"], onboarded=False)
                (profile / "settings.json").write_text(json.dumps(settings), encoding="utf-8")
                LIFE["OFFLINE"]["onboarded"] = False
            with LIFE["running"](client, profile):
                runtime = json.loads((profile / "runtime.json").read_text(encoding="utf-8"))
                env = dict(os.environ, GATEWAY_TRACK_TEST_PID=str(runtime["pid"]))
                subprocess.run(["node", str(HERE / "test-table-rc11-browser.js"), runtime["url"],
                                stage, str(width), str(report or "")], check=True, timeout=165, env=env)
            if stage in ("header-controls", "header-reopen"):
                # The first stage deliberately leaves Live armed, the second
                # disarms it. Keep the independent offline-network check.
                LIFE["OFFLINE"]["headers_paused"] = stage == "header-reopen"
            assert not any((profile / "blocks" / d).exists() for d in ("raw", "hex", "json"))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", required=True, type=Path)
    parser.add_argument("--report", type=Path)
    parser.add_argument("--width", type=int, default=1360)
    parser.add_argument("stages", nargs="*", default=["locators", "reopen"])
    args = parser.parse_args()
    run(args.client, args.width, args.stages, args.report)
