#!/usr/bin/env python3
"""Exercise an isolated, offline shared-store desktop profile through the packaged app."""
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
EDITION = os.environ.get("GATEWAY_TEST_EDITION", "rc12")
assert EDITION in ("rc12", "rc13")
MARKER = "gateway-profile-" + EDITION + ".json"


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
        (profile / MARKER).write_bytes(('{"format":"gateway.profile/'+EDITION+'","network":"mainnet","storage":8}\n').encode("ascii"))
        for stage in stages:
            if (stage in ("offline", "from-sources-reopen", "review-offline", "engine-rollback", "engine-rebuild", "copy-reopen", "copy-clear", "transactions-reopen", "chain-state-reopen", "undo-reopen", "undo-check", "keyed-reopen", "history-reopen", "keyed-options-reopen", "keyed-history-reopen") or stage.startswith("engine") and stage.endswith("reopen")) and bodies.exists():
                bodies.rename(root / "offline")
            if stage in ("offline", "from-sources-reopen", "engine-rebuild", "keyed-reopen", "history-reopen", "keyed-options-reopen", "keyed-history-reopen"):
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
                catalog = json.loads((book / "transactions.idx").read_bytes())
                assert catalog["Format"] == 3 and len(catalog["Ranges"]) == 1
                assert catalog["Spends"]["Pieces"] and catalog["Spends"]["Runs"] and catalog["Columns"]
                assert not (book / "links").exists() and not (book / "data").exists()
                assert not (book / "fixed" / "data").exists()
                volume = catalog["Ranges"][0]
                files = list((book / "ranges").iterdir())
                assert len(files) == 1 and files[0].suffix == ".gwt" and files[0].stat().st_size == volume["Size"]
                # Walk the actual sample file independently of the Gateway reader.
                sections = set()
                with files[0].open("rb") as f:
                    assert f.read(48)[:8] == b"GWTXR01\n"
                    while f.tell() < volume["Size"]:
                        frame = f.read(56)
                        assert len(frame) == 56 and frame[:4] == b"TXF1"
                        size = int.from_bytes(frame[16:24], "little")
                        assert 0 < size <= volume["Size"] - f.tell()
                        f.seek(size, os.SEEK_CUR)
                        sections.add(frame[4])
                    assert f.tell() == volume["Size"] and {1, 4, 5} <= sections
                assert not (table / "utxo-v1").exists() and not bodies.exists()
                assert len(catalog["States"]) == 1 and not catalog["States"][0]["Recipe"]
                (book / "state-v2").rename(root / "detached-membership")
            if stage in ("keyed-deep", "keyed-rollback", "keyed-return"):
                # Use the same offline profile. Replace only the disposable
                # header prefix, first too short and then exactly restorable.
                path = profile / "headers" / "headers.bin"
                saved = root / "original-headers.bin"
                if stage == "keyed-deep":
                    assert not bodies.exists() and (root / "offline").exists()
                    shutil.copyfile(path, saved)
                checked = saved.read_bytes()
                assert len(checked) == 171 * 80
                end = {"keyed-deep": 163, "keyed-rollback": 164, "keyed-return": 170}[stage]
                path.write_bytes(checked[:(end + 1) * 80])
                if stage == "keyed-return":
                    (root / "offline").rename(bodies)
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
