#!/usr/bin/env python3
"""Build a locally signed, ARM64 Gateway Table preview with Android SDK tools."""
import argparse
import hashlib
import os
from pathlib import Path
import runpy
import secrets
import shutil
import subprocess
import sys
from tempfile import TemporaryDirectory
import zipfile

sys.dont_write_bytecode = True
ROOT = Path(__file__).resolve().parents[1]
APP = ROOT / "packaging/android"
API = "28"


def run(*args, **kwargs):
    subprocess.run(args, check=True, **kwargs)


def signing_files(folder):
    # Local test identity only. Keep the same private files across preview upgrades.
    folder = folder.resolve()
    if folder.is_relative_to(ROOT):
        raise ValueError("Choose a private test key directory outside the repository")
    store = folder / "gateway-preview.p12"
    password = folder / "passphrase"
    if not folder.exists():
        folder.mkdir(mode=0o700, parents=True)
        with password.open("x") as output:
            output.write(secrets.token_hex(32) + "\n")
        run("keytool", "-genkeypair", "-alias", "gateway-preview", "-keyalg", "RSA",
            "-keysize", "3072", "-dname", "CN=Gateway Table local preview", "-validity", "3650",
            "-storetype", "PKCS12", "-keystore", store, "-storepass:file", password, "-noprompt")
    if not store.is_file() or not password.is_file():
        raise ValueError("Test identity incomplete. Supply a new directory or the original key pair.")
    return store, password


def build(args, tmp):
    tools = args.tools.resolve()
    jar = args.jar.resolve()
    desktop = runpy.run_path(str(ROOT / "scripts/build-table-desktop.py"))
    policy = runpy.run_path(str(ROOT / "scripts/build-release.py"))
    policy["validate_release_workspace"](ROOT, ROOT, subprocess.check_output(
        ["go", "env", "GOPATH"], cwd=ROOT, text=True).strip())
    seed = desktop["sample"](tmp)["sample.zip"]
    checksum = hashlib.sha256(seed).hexdigest()
    binary = tmp / "libgateway.so"
    flags = f"-s -w -X main.portablePreviewBuild={desktop['VERSION']} -X main.tableMobileBuild=1 -X main.tableSeedSHA256={checksum}"
    env = dict(os.environ, GOOS="android", GOARCH="arm64", GO111MODULE="off", CGO_ENABLED="0",
               GOWORK="off", GOPROXY="off", GOTOOLCHAIN="local", GOFLAGS="")
    run("go", "build", "-trimpath", "-buildvcs=false", "-ldflags", flags, "-o", binary, ".", cwd=ROOT, env=env)
    info = subprocess.check_output(["go", "version", "-m", binary], text=True, env=env)
    policy["validate_release_build_info"](info)
    if "GOOS=android" not in info or "GOARCH=arm64" not in info:
        raise ValueError("Wrong Android architecture")

    run(tools / "aapt2", "compile", "--dir", APP / "res", "-o", tmp / "resources.zip")
    unsigned = tmp / "unsigned.apk"
    run(tools / "aapt2", "link", "-I", jar, "--manifest", APP / "AndroidManifest.xml",
        "--java", tmp, "-o", unsigned, tmp / "resources.zip")
    classes, dex = tmp / "classes", tmp / "dex"
    classes.mkdir()
    dex.mkdir()
    run("java", "-m", "jdk.compiler/com.sun.tools.javac.Main", "-source", "8", "-target", "8",
        "-Xlint:-options", "-bootclasspath", os.pathsep.join(map(str, (tools / "core-lambda-stubs.jar", jar))),
        "-d", classes, APP / "GatewayActivity.java",
        tmp / "com/blockamoto/gateway/table/preview/R.java")
    run(tools / "d8", "--min-api", API, "--lib", jar, "--output", dex, *sorted(classes.rglob("*.class")))
    with zipfile.ZipFile(unsigned, "a", zipfile.ZIP_DEFLATED) as apk:
        apk.write(dex / "classes.dex", "classes.dex")
        # Android extracts this PIE executable to its managed nativeLibraryDir.
        apk.write(binary, "lib/arm64-v8a/libgateway.so")
        apk.writestr("assets/sample.zip", seed)
        for notice in ("LICENSE", "GO-LICENSE.txt", "THIRD-PARTY-NOTICES.txt"):
            apk.write(ROOT / notice, "assets/" + notice)
    aligned = tmp / "aligned.apk"
    run(tools / "zipalign", "-P", "16", "4", unsigned, aligned)
    store, password = signing_files(args.key_dir)
    signed = tmp / "signed.apk"
    run(tools / "apksigner", "sign", "--ks", store, "--ks-pass", "file:" + str(password),
        "--v4-signing-enabled", "false", "--out", signed, aligned)
    run(tools / "apksigner", "verify", "--verbose", "--print-certs", signed)
    run(tools / "zipalign", "-c", "-P", "16", "4", signed)
    with zipfile.ZipFile(signed) as apk:
        if (apk.testzip() or apk.read("assets/sample.zip") != seed or
                apk.read("lib/arm64-v8a/libgateway.so") != binary.read_bytes()):
            raise ValueError("Android archive verification failed")
    with signed.open("rb") as src, args.out.open("xb") as dst:
        shutil.copyfileobj(src, dst)
    print(hashlib.sha256(args.out.read_bytes()).hexdigest(), args.out)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--tools", type=Path, required=True, help="Android SDK build-tools/36.0.0")
    parser.add_argument("--jar", type=Path, required=True, help="SDK platforms/android-36/android.jar")
    parser.add_argument("--key-dir", type=Path, required=True, help="Private preview keys outside source and downloads")
    parser.add_argument("--out", type=Path, required=True, help="New .apk filename")
    options = parser.parse_args()
    if options.out.exists() or options.out.is_symlink() or options.out.suffix != ".apk":
        parser.error("Choose a new .apk output")
    options.out.parent.mkdir(parents=True, exist_ok=True)
    if options.key_dir.resolve().is_relative_to(options.out.parent.resolve()):
        parser.error("Keep preview keys outside the artifact directory")
    with TemporaryDirectory() as directory:
        build(options, Path(directory))
