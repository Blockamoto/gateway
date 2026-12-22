r"""Build a Windows RC9 candidate from the exact verified GitHub source tree.

Run with Python 3.12+ on Windows in the RC9 Git checkout. Supply a new
directory outside the checkout, home directory and GOPATH, for example
    python scripts/build-rc9-candidate.py C:\GatewayBuild\RC9
The Git archive, build evidence and checked deliverables are separate.
This script never installs, publishes or launches a profile.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import runpy
import shutil
import subprocess as sp
import sys
import tarfile
import zipfile

ROOT = Path(__file__).resolve().parents[1]
NAME = "Gateway-0.8.0-RC9"


def digest(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def require(ok, message):
    if not ok:
        raise SystemExit(message)


def git(*args):
    return sp.check_output(["git", *args], cwd=ROOT, text=True).strip()


def write(path, value):
    with path.open("x", encoding="utf-8", newline="\n") as out:
        out.write(value)


def checksums(folder, items):
    files = sorted(items)
    require(all(f.is_file() and f.is_relative_to(folder) for f in files), "Incomplete payload")
    name = folder / "SHA256SUMS.txt"
    write(name, "".join(f"{digest(f)}  {f.relative_to(folder).as_posix()}\n" for f in files))
    return files + [name]


def build(stage):
    require(not stage.exists() and not stage.is_symlink(), "Choose a new staging directory")
    require(not stage.is_relative_to(ROOT), "Use a neutral location outside the checkout")
    env = dict(os.environ, GO111MODULE="off", GOTOOLCHAIN="local", GOWORK="off", CGO_ENABLED="0",
               GOPROXY="off", GOSUMDB="off", GOFLAGS="", PYTHONDONTWRITEBYTECODE="1")
    head = git("rev-parse", "HEAD")
    tree = git("rev-parse", head + "^{tree}")
    src = stage / "source"
    win = src / "build" / "windows"
    command = [sys.executable, "-B"]
    verify = command + ["scripts/verify-rc9-source.py", tree]
    sp.run(verify, cwd=ROOT, env=env, check=True)
    require(git("rev-parse", "refs/remotes/origin/codex/gateway-080-rc9") == head,
            "Check out the verified RC9 head before packaging")
    policy = runpy.run_path(str(ROOT / "scripts" / "build-release.py"))
    gopath = sp.check_output(["go", "env", "GOPATH"], env=env, text=True).strip()
    policy["validate_release_workspace"](src, src / "build" / "release-work", gopath)
    src.mkdir(parents=True)
    with sp.Popen(["git", "archive", "--format=tar", head], stdout=sp.PIPE, cwd=ROOT) as archive:
        with tarfile.open(fileobj=archive.stdout, mode="r|") as files:
            files.extractall(src, filter="data")
        require(archive.wait() == 0, "Git export failed")
    require((src / "VERSION.txt").read_text().strip() == "0.8.0", "Unexpected version")
    write(stage / "tree.txt", tree + "\n")
    write(stage / "commit.txt", head + "\n")
    sp.run(command + ["scripts/build-release.py", "--out", str(win), "--without-header-baseline"],
           cwd=src, env=env, check=True)
    audit = win / "binary-audit.json"
    sp.run(command + ["scripts/audit-release.py", "--build", str(win), "--out", str(audit)],
           cwd=src, env=env, check=True)
    report = json.loads(audit.read_bytes())
    bootstrap = json.loads((win / "release-bootstrap.json").read_bytes())
    require(report["status"] == "PASS" and not bootstrap["update_channels_supplied"]
            and bootstrap["block_hashes"]["count"] == 0, "Unexpected bootstrap or audit status")
    require(len(report["windows"]) == 4 and len(report["installer_payloads"]) == 13,
            "Unexpected candidate file list")
    for item in report["windows"]:
        binary = win / item["file"]
        require(item["machine"] == "amd64" and digest(binary) == item["sha256"], "Windows payload mismatch")
        info = sp.check_output(["go", "version", "-m", str(binary)], env=env, text=True)
        policy["validate_release_build_info"](info)
    client = (win / "GatewayClient.exe").read_bytes()
    for sample in (b"table-match-brc", b"table-match-src", b"alchemy-presets.js",
                   b"Cumulative output sats =", b"Output sats so far ="):
        require(sample not in client, "Unexpected packaged preset " + sample.decode())
    for sample in (b"table-index-chain.json", b"table-match-inscriptions.json"):
        require(sample in client, "Missing field recipe " + sample.decode())
    result = stage / "delivery"
    app = result / "Gateway"
    app.mkdir(parents=True)
    for entry in report["installer_payloads"]:
        name = entry["file"]
        require(Path(name).name == name, "Unexpected nested payload")
        source = (win if name.endswith(".exe") else src / "docs" if name.endswith(".md") else src) / name
        target = app / name
        shutil.copyfile(source, target)
        require(entry["exact_match"] and digest(target) == entry["sha256"], f"Payload mismatch in {name}")
    write(app / "portable.marker", "Gateway portable profile.\n")
    write(app / "SOURCE-REVISION.txt",
          f"Gateway 0.8.0 RC9\nhttps://github.com/Blockamoto/gateway/commit/{head}\nGit tree {tree}\n")
    write(app / "START-HERE.txt", (src / "docs" / "RC9-START.txt").read_text(encoding="utf-8"))
    payload = checksums(app, app.iterdir())
    portable = result / (NAME + "-Windows-x64.zip")
    with zipfile.ZipFile(portable, "x", compression=zipfile.ZIP_DEFLATED, compresslevel=6) as bundle:
        for f in payload:
            bundle.write(f, "Gateway/" + f.name)
    with zipfile.ZipFile(portable) as bundle:
        require(bundle.namelist() == ["Gateway/" + f.name for f in payload], "Unexpected archive member")
        for f in payload:
            require(hashlib.sha256(bundle.read("Gateway/" + f.name)).hexdigest() == digest(f),
                    f"Portable archive mismatch for {f.name}")
    setup = result / (NAME + "-Setup.exe")
    original = win / "gateway-client-v0.8.0-installer.exe"
    shutil.copyfile(original, setup)
    require(digest(setup) == digest(original), "Installer copy mismatch")
    evidence = result / "Evidence"
    evidence.mkdir()
    for item in (audit, win / "release-bootstrap.json", stage / "commit.txt", stage / "tree.txt"):
        shutil.copyfile(item, evidence / item.name)
    (result / "docs").mkdir()
    for name in ("RC9-BRIEF.md", "RC9-IMPLEMENTATION.md"):
        shutil.copyfile(src / "docs" / name, result / "docs" / name)
    shutil.copyfile(src / "Gateway-RC9-079-Scope-Guide.md", result / "Gateway-RC9-079-Scope-Guide.md")
    checksums(result, (f for f in result.rglob("*") if f.is_file()))
    sp.run(verify, cwd=ROOT, env=env, check=True)
    print("PASS", head, digest(app / "GatewayClient.exe"), result, flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("stage", type=Path)
    build(parser.parse_args().stage.absolute().resolve())
