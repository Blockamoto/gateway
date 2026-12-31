#!/usr/bin/env python3
"""Build and check shared-store RC12 or RC13 portable candidates from one clean commit.

Use Python 3.12+ on x64 Windows or Linux, a new neutral --out directory
and a complete local mainnet --headers file. The script never starts a
user profile, registers services, publishes anything or updates an install.
"""
from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import json
import os
from pathlib import Path
import re
import runpy
import shutil
import struct
import subprocess as sp
import sys
import tarfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
PRESET = re.search(r'^var gatewayCandidate = "(RC12|RC13)"$', (ROOT / "candidate.go").read_text(encoding="utf-8"), re.M)
if PRESET is None:
    raise SystemExit("Unknown Gateway candidate preset")
EDITION = PRESET.group(1)
BLANK = EDITION == "RC13"
NAME = "Gateway-0.8.0-" + EDITION
PROFILE = "gateway.profile/" + EDITION.lower()
TAG = "gateway_portable"
EXES = {"windows": "GatewayClient.exe", "linux": "gateway-client"}
ENV = dict(os.environ, GO111MODULE="off", GOTOOLCHAIN="local", GOWORK="off", CGO_ENABLED="0",
           GOPROXY="off", GOSUMDB="off", GOFLAGS="", GOARCH="amd64", GOAMD64="v1",
           PYTHONDONTWRITEBYTECODE="1")


def require(ok, reason):
    if not ok:
        raise SystemExit(reason)


def digest(p):
    with p.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def write(p, text):
    with p.open("x", encoding="utf-8", newline="\n") as f:
        f.write(text)


def write_json(p, obj):
    write(p, json.dumps(obj, indent=2, sort_keys=True) + "\n")


def git(*args):
    return sp.check_output(["git", *args], cwd=ROOT, text=True).strip()


def inventory(root):
    return {p.relative_to(root).as_posix(): digest(p)
            for p in sorted(root.rglob("*")) if p.is_file()}


def checksums(root):
    files = inventory(root)
    write(root / "SHA256SUMS.txt", "".join(f"{sha}  {n}\n" for n, sha in files.items()))
    return files


def snapshot(stage):
    require(not stage.exists() and not stage.is_symlink(), "Use a new output directory")
    require(not stage.is_relative_to(ROOT), "Stage outside the source checkout")
    require(not git("status", "--porcelain", "--untracked-files=normal"), "Commit changes before building")
    head = git("rev-parse", "HEAD")
    tree = git("rev-parse", head + "^{tree}")
    epoch = dt.datetime.fromtimestamp(int(git("show", "-s", "--format=%ct", head)), dt.timezone.utc)
    src = stage / "source"
    policy = runpy.run_path(str(ROOT / "scripts" / "build-release.py"))
    gopath = sp.check_output(["go", "env", "GOPATH"], env=ENV, text=True).strip()
    policy["validate_release_workspace"](src, src / "build" / "release-work", gopath)
    src.mkdir(parents=True)
    with sp.Popen(["git", "archive", "--format=tar", head], cwd=ROOT, stdout=sp.PIPE) as archive:
        with tarfile.open(fileobj=archive.stdout, mode="r|") as tf:
            tf.extractall(src, filter="data")
        # Git may finish with a full record of zero padding after tarfile
        # has seen the end marker. Drain it before waiting so a small Windows
        # pipe cannot leave the writer and the build waiting on each other.
        archive.stdout.read()
        require(archive.wait() == 0, "Git export failed")
    require((src / "VERSION.txt").read_text().strip() == "0.8.0", "Unexpected version")
    write(stage / "tree.txt", tree + "\n")
    write(stage / "commit.txt", head + "\n")
    return src, policy, head, tree, epoch


def build_client(src, target, out, policy):
    env = dict(ENV, GOOS=target)
    if target == "windows":
        sp.run([sys.executable, "-B", "scripts/build-icon-resources.py",
                "--out", str(src / "gateway_windows_amd64.syso")], cwd=src, env=env, check=True)
    sp.run(["go", "build", "-tags", TAG, "-trimpath", "-ldflags", "-s -w",
            "-o", str(out), "."], cwd=src, env=env, check=True)
    info = sp.check_output(["go", "version", "-m", str(out)], cwd=src, env=env, text=True)
    policy["validate_release_build_info"](info)
    for flag in ("GOARCH=amd64", "GOOS=" + target, "CGO_ENABLED=0", "-tags=" + TAG):
        require(flag in info, "Missing build setting " + flag)
    data = out.read_bytes()
    if target == "windows":
        offset = struct.unpack_from("<I", data, 0x3c)[0]
        require(data[:2] == b"MZ" and data[offset:offset+6] == b"PE\0\0\x64\x86", "Invalid Windows x64 client")
    else:
        require(data[:6] == b"\x7fELF\x02\x01" and data[18:20] == b"\x3e\x00", "Invalid Linux x64 client")
    for marker in (b"gateway.profile/", b"New Timeline track", b"save-track", b"GatewayLocators", b"locators.spenders", b"GatewayCoins", b"state.utxo", b"table-formulas.js",
                   b"gateway_block_source", b"/api/v1/settings/gateway-source", b"table-recipes.js",
                   b"GatewayIndexRecipes", b"TX_START(", b"OUTPUT_START(", b"gateway.index/1",
                   b"gateway.wire/1", b"/api/v1/table/index-recipes", b"GatewayChainState",
                   b"table-chain-state.js", b"/api/v1/table/utxo/page", b"/api/v1/table/output-row",
                   b"table-undo.js", b"/api/v1/table/utxo/undo", b"state.keyed", b"New state index",
                   b"GWOUT01", b"transactions.idx", b"transactions.unspent.v1", b"SATOSHIS(start) = LE(start, 8)", b"SCRIPT_BYTES(start)"):
        require(marker in data, "Missing " + EDITION + " runtime component " + marker.decode("ascii"))
    for marker in (b"READ_ORD_ENVELOPE", b"ORD_SCAN(", b"GatewayInscriptionsExample",
                   b"Inscriptions example", b"GatewayAlchemyProtocols", b"GatewayAlchemyPresets"):
        require(marker not in data, "Embedded protocol reader or prepared preset")
    shell = src / "ui" / "shell"
    excluded = [*list((src / "recipes").rglob("*.json")), *list((src / "recipes").rglob("*.recipe")),
                *list((src / "examples").glob("table-*.json")), *list((src / "examples").glob("rc11-keyed-*.json")),
                *list(shell.glob("recipe-*")),
                shell / "table-field-library.js", shell / "table-inscriptions-example.js",
                shell / "table-imports.js", shell / "inscription-viewport.js", shell / "bitmap-workspace.js",
                shell / "alchemy-presets.js", shell / "alchemy-protocols.js"]
    checked = 0
    for asset in excluded:
        if asset.is_file() and asset.stat().st_size >= 64:
            raw = asset.read_bytes()
            require(raw not in data and raw.replace(b"\r\n", b"\n") not in data,
                    "Found excluded preset or asset " + asset.name)
            checked += 1
    require(checked > 30, "Incomplete asset scan")
    return {"file": out.name, "platform": target, "architecture": "amd64",
            "sha256": digest(out), "bytes": len(data), "excluded_files_checked": checked}


def headers_baseline(path, folder, epoch):
    require(path.is_file() and 80 <= path.stat().st_size <= 2_000_000 * 80, "Bad header file size")
    raw = path.read_bytes()
    require(len(raw) % 80 == 0 and 0 < len(raw) <= 2_000_000 * 80, "Incomplete headers")
    tip = hashlib.sha256(hashlib.sha256(raw[-80:]).digest()).digest()[::-1].hex()
    meta = dict(schema=1, network="mainnet", count=len(raw)//80, sha256=hashlib.sha256(raw).hexdigest(),
                tip_hash=tip, created_at=epoch.isoformat().replace("+00:00", "Z"))
    folder.mkdir()
    (folder / "headers-mainnet.bin").write_bytes(raw)
    write_json(folder / "headers-mainnet.json", meta)
    return meta


def check_native(folder, target, meta):
    client = folder / EXES[target]
    output = sp.check_output([str(client), "-verify-release-bootstrap"], cwd=folder,
                             env=ENV, text=True, timeout=900,
                             creationflags=getattr(sp, "CREATE_NO_WINDOW", 0)).strip()
    if meta:
        require(f"Validated {meta['count']} mainnet headers" in output
                and meta["sha256"] in output and meta["tip_hash"] in output, "Header check failed")
    else:
        require("No release header baseline bundled." in output, "Unexpected automatic bootstrap")
    require(not (folder / "Gateway Data").exists(), "Bootstrap check opened a user profile")
    print(output, flush=True)
    return output


def add_fixture(src, folder):
    sample = runpy.run_path(str(src / "scripts" / "table_sample.py"))
    life = runpy.run_path(str(src / "scripts" / "test-table-index-restart.py"))
    profile = folder / "Gateway Data"
    headers, _ = sample["materialize"](profile / "indexes")
    (profile / "headers").mkdir()
    headers.rename(profile / "headers" / "headers.bin")
    marker = dict(format=PROFILE, network="mainnet", storage=8)
    write(profile / ("gateway-profile-" + EDITION.lower() + ".json"), json.dumps(marker, separators=(",", ":")) + "\n")
    write_json(profile / "settings.json", life["OFFLINE"])
    require(len(list((profile / "indexes" / "sources").glob("*.block"))) == 171, "Incomplete test fixtures")


def pack(root, archive, epoch):
    checksums(root)
    expected = inventory(root)
    prefix = archive.stem + "/"
    with zipfile.ZipFile(archive, "x", compression=zipfile.ZIP_DEFLATED, compresslevel=6) as z:
        for name in expected:
            entry = zipfile.ZipInfo(prefix + name, epoch.timetuple()[:6])
            entry.create_system = 3
            entry.external_attr = (0o100755 if name == EXES["linux"] else 0o100644) << 16
            entry.compress_type = zipfile.ZIP_DEFLATED
            with (root / name).open("rb") as f, z.open(entry, "w") as out:
                shutil.copyfileobj(f, out, length=1 << 20)
    with zipfile.ZipFile(archive) as z:
        require(z.namelist() == [prefix + name for name in expected], "Unexpected ZIP member")
        for name, sha in expected.items():
            info = z.getinfo(prefix + name)
            if name == EXES["linux"]:
                require(info.external_attr >> 16 & 0o111 == 0o111, "Missing Linux execute bit")
            with z.open(info) as file:
                require(hashlib.file_digest(file, "sha256").hexdigest() == sha, "Bad ZIP contents " + name)
    return dict(file=archive.name, bytes=archive.stat().st_size, sha256=digest(archive),
                members=len(expected), root=archive.stem)


def build(stage, headers):
    host = "windows" if os.name == "nt" else "linux"
    require(os.name == "nt" or sys.platform == "linux", "Use an x64 Windows or Linux host")
    src, policy, head, tree, epoch = snapshot(stage)
    receipt = json.loads((src / "testdata" / "rc12-index-contract.json").read_text(encoding="utf-8"))
    require(len(receipt["definitions"]) == 5 and all(
        re.fullmatch(r"[a-f0-9]{64}", key) for key in [receipt["contract"], receipt["output_columns"], *receipt["definitions"].values()]),
        "Missing recipe fingerprints")
    packages = stage / "packages"
    packages.mkdir()
    baseline = stage / "headers"
    meta = headers_baseline(headers, baseline, epoch)
    report = {"commit": head, "tree": tree, "candidate": NAME, "tag": TAG, "bootstrap": meta,
              "native_platform": host, "clients": [], "archives": [], "bootstrap_checks": [],
              "toolchain": sp.check_output(["go", "version"], env=ENV, text=True).strip()}
    for target in (host, "linux" if host == "windows" else "windows"):
        platform = "Windows" if target == "windows" else "Linux"
        client = stage / EXES[target]
        report["clients"].append(build_client(src, target, client, policy))
        if target == host:
            contract = sp.check_output([str(client), "compatibility"], cwd=stage, env=ENV, text=True,
                                       timeout=60, creationflags=getattr(sp, "CREATE_NO_WINDOW", 0))
            report["runtime"] = view = json.loads(contract)
            require(not (stage / "Gateway Data").exists(), "Compatibility command opened a profile")
            require(view["candidate"] == EDITION and view["sources_only"] is BLANK and
                    view["profile_storage"] == 8 and view["index_recipes"] == receipt,
                    "Runtime track preset or recipe lock differs from this candidate")
        for mode in ("Standard", "Fresh", "Offline-sample"):
            stem = f"{NAME}-{platform}-x64-{mode}"
            root = stage / "payloads" / stem
            root.mkdir(parents=True)
            shutil.copy2(client, root / client.name)
            for name in ("VERSION.txt", "LICENSE", "GO-LICENSE.txt", "THIRD-PARTY-NOTICES.txt"):
                shutil.copyfile(src / name, root / name)
            # Ordinary example imports. The client never loads them automatically.
            for name in () if BLANK else ("rc11-keyed-unspent.json", "rc11-keyed-totals.json", "rc11-keyed-history.json", "rc11-keyed-options.json"):
                sample = src / "examples" / name
                data = json.loads(sample.read_text(encoding="utf-8"))
                require(data["definition"]["storage"] == "keyed" and data["contract"] == receipt["contract"],
                        "Check the example recipe against the active reader")
                shutil.copyfile(sample, root / name)
            guides = ("RC12-GUIDE.md", "RC12-BRIEF.md")
            for name in guides:
                content = (src / "docs" / name).read_text(encoding="utf-8")
                # The longer historical reviews belong to the source tree.
                # Keep this smaller package navigable with local links only.
                content = re.sub(r"\[([^\]]+)\]\(([^)]+\.md)\)",
                                 lambda m: m[0] if m[2] in guides else m[1], content)
                write(root / name, content)
            write(root / "portable.marker", "Gateway portable profile.\n")
            write(root / "SOURCE-REVISION.txt", f"{NAME}\nLocal Git commit {head}\nTree {tree}\nRelease build tag {TAG}\n")
            note = ("Fresh installation only. No automatic updates or 0.7 migration. "
                    f"Use a separate {EDITION} profile. Other profile markers are rejected. "
                    "Read-only block access leaves the earlier profile in place.")
            write_json(root / "COMPATIBILITY.json",
                       dict(app_version="0.8.0", candidate=EDITION, profile=PROFILE, sources_only=BLANK,
                            storage_revision=8, current_outputs_format=1, undo_blocks=288,
                            transactions_index=3, chain_state="transactions.unspent.v1",
                            undo_optional=True, index_recipes=receipt,
                            custom_state_contract="gateway.keyed/1", custom_undo_max=4096,
                            index_options="gateway.index.options/1", output_history="gateway.output-history/1",
                            locator_format=4, readable_locator_formats=[3, 4],
                            spends_manifest=5, readable_spends_manifests=[3, 4, 5], output_directory="GWOUT01",
                            locator_bytes=3, raw_block_format="bitcoin-serialized-block",
                            raw_directory_format=4, raw_directory_bytes=100,
                            readable_raw_directory_formats=[3, 4], read_only_gateway_source=True,
                            calculation_formats=[1, 2, 3, 4, 5, 6],
                            block_body_schema=3, header_schema=1, network="mainnet",
                            install_mode=mode, auto_update=False, legacy_import=False, note=note))
            descriptor = json.loads((root / "COMPATIBILITY.json").read_text(encoding="utf-8"))
            for field in ("candidate", "transactions_index", "sources_only", "index_recipes",
                          "index_options", "output_history", "chain_state", "output_directory",
                          "spends_manifest", "readable_spends_manifests"):
                require(descriptor[field] == report["runtime"][field], "Runtime mismatch for " + field)
            if mode == "Fresh":
                shutil.copytree(baseline, root / "bootstrap")
                guide = ("Includes a mainnet header snapshot through height " + f"{meta['count']-1:,}.\n"
                         "Gateway checks the snapshot locally and follows new headers automatically.\n")
            elif mode == "Offline-sample":
                guide = ("Offline practice profile with public mainnet blocks 0 through 170.\n"
                         "No saved locators. Follow the first exercise in RC12-GUIDE.md.\n")
            else:
                guide = "No snapshot. Gateway syncs and follows Bitcoin headers automatically.\n"
            if mode != "Offline-sample":
                guide += ("Outbound networking and Block Headers Live start on. Manage header sync on Timeline.\n"
                          "Selecting Raw Blocks starts the full download after initial header sync.\n")
            guide += ("Only Block Headers and Raw Blocks are present. Open Recipes > Index recipes\n"
                      "and choose New Timeline track to build the other tracks yourself.\n"
                      if BLANK else "Reference tracks are available. No derived data has been indexed.\n")
            write(root / "START-HERE.txt",
                  f"Gateway 0.8.0 {EDITION}   |   {platform} x64   |   {mode}\n\n"
                  f"{note}\nKeep your earlier Gateway client and data in place.\n"
                  "To use existing blocks, quit the earlier client. In the new client, choose\n"
                  "Settings > Storage > Earlier Gateway blocks (read-only). Select the earlier\n"
                  "Gateway Data folder, save settings and leave Raw Blocks off. See RC12-GUIDE.md.\n\n"
                  f"Extract to a new writable folder. Run {client.name} from that folder.\n"
                  "Use the Gateway Data folder beside the client. Quit Gateway before moving the folder.\n\n"
                  + guide + "\nThis unsigned test candidate has no installer. See RC12-GUIDE.md for checks and limits.\n")
            if target == host and mode != "Offline-sample":
                report["bootstrap_checks"].append(check_native(root, host, meta if mode == "Fresh" else None))
            if mode == "Offline-sample":
                add_fixture(src, root)
            else:
                require(not (root / "Gateway Data").exists(), "Non-empty candidate profile")
            row = pack(root, packages / (stem + ".zip"), epoch)
            report["archives"].append(row)
            print(f"Checked {row['file']} ({row['members']} files)", flush=True)
    require(git("rev-parse", "HEAD") == head, "Source revision changed during build")
    write_json(packages / "BUILD-REPORT.json", report)
    checksums(packages)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", required=True, type=Path)
    parser.add_argument("--headers", required=True, type=Path)
    args = parser.parse_args()
    build(args.out.resolve(), args.headers.resolve(strict=True))
