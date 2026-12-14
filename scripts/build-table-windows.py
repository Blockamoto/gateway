#!/usr/bin/env python3
"""Build a verified Gateway Table preview for Windows x64.

From a neutral Windows or Linux checkout outside your home and GOPATH, with Python 3 and Go on PATH, run
    python scripts/build-table-windows.py --archive build/Gateway-Table.zip

The ZIP contains Genesis through block 170. No existing Gateway profile,
network access, package manager, cross-compiler or running client is needed.
"""
import argparse
import os
from pathlib import Path
import runpy
import subprocess
import sys
from tempfile import TemporaryDirectory
from zipfile import BadZipFile

ROOT = Path(__file__).resolve().parents[1]
sys.dont_write_bytecode = True


def build(archive, *, connected=False):
    if archive.suffix.lower() != ".zip":
        raise ValueError("Choose a new .zip destination")
    if archive.exists() or archive.is_symlink():
        raise FileExistsError(f"Refusing to overwrite {archive}")

    from table_sample import materialize
    package = runpy.run_path(str(ROOT / "scripts" / "package-table-preview.py"))["package"]
    env = dict(os.environ, GO111MODULE="off", CGO_ENABLED="0", GOOS="windows",
               GOARCH="amd64", GOTOOLCHAIN="local", GOPROXY="off", GOSUMDB="off",
               GOWORK="off", GOFLAGS="")
    # Relative imports put the absolute checkout identity into the binary even
    # with -trimpath. Apply the same path policy as the release builder.
    policy = runpy.run_path(str(ROOT / "scripts" / "build-release.py"))
    gopath = subprocess.check_output(["go", "env", "GOPATH"], env=env, text=True).strip()
    policy["validate_release_workspace"](ROOT, ROOT, gopath)
    with TemporaryDirectory(prefix="gateway-table-") as temp:
        work = Path(temp)
        headers, sources = materialize(work)
        client = work / "GatewayClient.exe"
        subprocess.run([
            "go", "build", "-trimpath", "-buildvcs=false",
            "-ldflags", "-s -w -X main.portablePreviewBuild=0.8.0",
            "-o", str(client), "."
        ], cwd=ROOT, env=env, check=True)
        info = subprocess.check_output(["go", "version", "-m", str(client)], env=env, text=True)
        policy["validate_release_build_info"](info)
        # package() creates the ZIP exclusively and checks every member against
        # the inputs before returning its SHA-256. Reopen it in verify-only mode.
        inputs = client, headers, sources, list(range(171)), archive
        result = package(*inputs, connected=connected)
        if result["headers"] != 171 or result != package(*inputs, verify=True, connected=connected):
            raise ValueError("The portable preview did not verify")
        return result


def main():
    cli = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    cli.add_argument("--archive", type=Path, required=True, help="New ZIP file to create")
    cli.add_argument("--connected", action="store_true", help="Enable Bitcoin peers and header sync on first launch")
    args = cli.parse_args()
    archive = args.archive.absolute()
    try:
        result = build(archive, connected=args.connected)
    except (OSError, ValueError, BadZipFile, subprocess.CalledProcessError) as error:
        cli.error(str(error))
    print(f"Verified 171 blocks  SHA-256 {result['sha256']}  {archive}")


if __name__ == "__main__":
    main()
