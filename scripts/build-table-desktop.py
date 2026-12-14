#!/usr/bin/env python3
"""Build offline Linux and macOS Table previews without an installed profile."""
import argparse
import hashlib
import io
import os
from pathlib import Path
import plistlib
import runpy
import shutil
import struct
import subprocess
import sys
import tarfile
import tempfile
import zipfile

sys.dont_write_bytecode = True
from table_sample import materialize

ROOT = Path(__file__).resolve().parents[1]
ASSETS = ROOT / "packaging/table-desktop"
VERSION = (ROOT / "VERSION.txt").read_text().strip()
APP = "Gateway Table Preview.app"
ID = "com.blockamoto.gateway.table.preview"
PACKAGE = "gateway-table-preview"


def digest(data):
    return hashlib.sha256(data).hexdigest()


def write_zip(stream, files, executable=()):
    with zipfile.ZipFile(stream, "w", zipfile.ZIP_DEFLATED) as archive:
        for name, data in sorted(files.items()):
            info = zipfile.ZipInfo(name)
            info.create_system = 3
            info.external_attr = (0o100755 if name in executable else 0o100644) << 16
            archive.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED)


def sample(work):
    headers, sources = materialize(work)
    collect = runpy.run_path(str(ROOT / "scripts/package-table-preview.py"))["sample_files"]
    files, _, _ = collect(headers, sources, list(range(171)))
    prefix = "blocks-on-demand-data/"
    seed = {k[len(prefix):]: v for k, v in files.items() if k.startswith(prefix)}
    if len(seed) != 173 or seed["headers/headers.bin"] != headers.read_bytes():
        raise ValueError("Incomplete offline sample")
    stream = io.BytesIO()
    write_zip(stream, seed)
    resources = {k: v for k, v in files.items() if not k.startswith(prefix)}
    resources["sample.zip"] = stream.getvalue()
    resources["READ-ME.txt"] = (ASSETS / "README.txt").read_bytes()
    return resources


def compile_client(work, target, arch, checksum):
    env = dict(os.environ, GO111MODULE="off", CGO_ENABLED="0", GOOS=target, GOARCH=arch,
               GOTOOLCHAIN="local", GOPROXY="off", GOSUMDB="off", GOWORK="off", GOFLAGS="")
    binary = work / f"{target}-{arch}"
    flags = f"-s -w -X main.portablePreviewBuild={VERSION} -X main.tableSeedSHA256={checksum}"
    subprocess.run(["go", "build", "-trimpath", "-buildvcs=false", "-ldflags", flags,
                    "-o", str(binary), "."], cwd=ROOT, env=env, check=True)
    info = subprocess.check_output(["go", "version", "-m", str(binary)], text=True, env=env)
    if f"GOOS={target}" not in info or f"GOARCH={arch}" not in info:
        raise ValueError("Unexpected client platform")
    policy = runpy.run_path(str(ROOT / "scripts/build-release.py"))
    policy["validate_release_build_info"](info)
    return binary.read_bytes()


def archive_tar(path, files, executable, *, include_root=False):
    # Modes belong to archive entries only. Source permissions are never changed.
    with tarfile.open(path, "x:gz", compresslevel=3) as archive:
        directories = {str(parent) for name in files for parent in Path(name).parents}
        for directory in sorted(directories):
            if directory == "." and not include_root:
                continue
            entry = tarfile.TarInfo(directory)
            entry.type = tarfile.DIRTYPE
            entry.mode = 0o755
            archive.addfile(entry)
        for name, data in sorted(files.items()):
            entry = tarfile.TarInfo(name)
            entry.mode = 0o755 if name in executable else 0o644
            entry.size = len(data)
            archive.addfile(entry, io.BytesIO(data))


def linux(out, work, resources, arch, client):
    name = f"{PACKAGE}-{VERSION}-linux-{arch}"
    payload = {**resources, "gateway-client": client}
    portable = {f"{name}/{k}": v for k, v in payload.items()}
    portable[f"{name}/portable.marker"] = b""
    archive_tar(out / (name + ".tar.gz"), portable, {f"{name}/gateway-client"})

    base = "usr/lib/" + PACKAGE
    files = {f"{base}/{k}": v for k, v in payload.items()}
    desktop = PACKAGE + ".desktop"
    files["usr/share/applications/" + desktop] = (ASSETS / desktop).read_bytes()
    files[f"usr/share/icons/hicolor/scalable/apps/{PACKAGE}.svg"] = (ROOT / "ui/shell/gateway-mark.svg").read_bytes()
    files[f"usr/share/doc/{PACKAGE}/copyright"] = resources["LICENSE"]
    files["DEBIAN/control"] = f"""Package: {PACKAGE}
Version: {VERSION}~preview1
Architecture: {arch}
Maintainer: Gateway contributors <noreply@github.com>
Section: education
Priority: optional
Depends: xdg-utils
Recommends: www-browser
Description: Gateway Table offline development preview
 Explore Bitcoin blocks 0 through 170 in a local browser.
""".encode()
    tree = work / ("deb-" + arch)
    tree.mkdir()
    stage = work / (arch + ".tar.gz")
    archive_tar(stage, files, {base + "/gateway-client"}, include_root=True)
    subprocess.run(["tar", "-xpf", str(stage), "-C", str(tree)], check=True)
    subprocess.run(["dpkg-deb", "--root-owner-group", "-Zgzip", "-z3", "--build",
                    str(tree), str(out / (name + ".deb"))], check=True,
                   env=dict(os.environ, SOURCE_DATE_EPOCH="0"))


def universal(binaries):
    # FAT_MAGIC and fat_arch records are big-endian. Preserve each Mach-O
    # slice verbatim, including Go's ad-hoc arm64 signature.
    result = bytearray(struct.pack(">II", 0xcafebabe, 2) + bytes(40))
    for i, (binary, cpu) in enumerate(zip(binaries, (0x1000007, 0x100000c))):
        magic, actual, subtype = struct.unpack_from("<III", binary)
        if magic != 0xfeedfacf or actual != cpu:
            raise ValueError("Unexpected Mach-O slice")
        result.extend(bytes(-len(result) % 16384))
        struct.pack_into(">IIIII", result, 8 + 20*i, cpu, subtype, len(result), len(binary), 14)
        result.extend(binary)
    return bytes(result)


def icon():
    ico = (ROOT / "ui/shell/gateway.ico").read_bytes()
    types = {16: b"icp4", 32: b"icp5", 64: b"icp6", 128: b"ic07", 256: b"ic08"}
    parts = []
    for i in range(struct.unpack_from("<H", ico, 4)[0]):
        width, size, offset = struct.unpack_from("<B7xII", ico, 6 + 16*i)
        key = types.get(width or 256)
        if key:
            png = ico[offset:offset+size]
            if not png.startswith(b"\x89PNG") or len(png) != size:
                raise ValueError("Invalid source icon")
            parts.append(key + struct.pack(">I", size + 8) + png)
    body = b"".join(parts)
    return b"icns" + struct.pack(">I", len(body)+8) + body


def mac(out, work, resources, client):
    name = f"{PACKAGE}-{VERSION}-macos-universal"
    prefix = APP + "/Contents/"
    binary = prefix + "MacOS/gateway-client"
    files = {prefix + "Resources/" + k: v for k, v in resources.items()}
    files[binary] = client
    files[prefix + "Resources/Gateway.icns"] = icon()
    files[prefix + "Info.plist"] = plistlib.dumps(dict(
        CFBundleIdentifier=ID, CFBundleName="Gateway Table Preview", CFBundleExecutable="gateway-client",
        CFBundleVersion=VERSION, CFBundleShortVersionString=VERSION, CFBundlePackageType="APPL",
        CFBundleIconFile="Gateway.icns", NSHighResolutionCapable=True))
    portable = out / (name + ".zip")
    write_zip(portable, files, {binary})
    installer = "Install Gateway Table.command"
    write_zip(out / (name + "-installer.zip"),
              {**files, installer: (ASSETS / installer).read_bytes(), "READ-ME.txt": resources["READ-ME.txt"]},
              {binary, installer})
    if sys.platform == "darwin":
        target = work / "bundle"
        subprocess.run(["ditto", "-x", "-k", str(portable), str(target)], check=True)
        subprocess.run(["pkgbuild", "--component", str(target / APP), "--install-location",
                        "/Applications", "--identifier", ID, "--version", VERSION,
                        str(out / (name + ".pkg"))], check=True)


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--out", type=Path, required=True, help="New output directory")
    cli.add_argument("--target", choices=("linux", "macos", "all"), default="all")
    args = cli.parse_args()
    out = args.out.resolve()
    if out.exists() or args.out.is_symlink():
        cli.error("Choose a new output directory")
    if args.target != "macos" and not shutil.which("dpkg-deb"):
        cli.error("Linux installers require dpkg-deb")
    policy = runpy.run_path(str(ROOT / "scripts/build-release.py"))
    gopath = subprocess.check_output(["go", "env", "GOPATH"], cwd=ROOT, text=True).strip()
    policy["validate_release_workspace"](ROOT, ROOT, gopath)
    out.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=out.parent) as tmp:
        work = Path(tmp)
        products = work / "artifacts"
        products.mkdir()
        resources = sample(work)
        checksum = digest(resources["sample.zip"])
        if args.target != "macos":
            for arch in ("amd64", "arm64"):
                linux(products, work, resources, arch, compile_client(work, "linux", arch, checksum))
        if args.target != "linux":
            slices = [compile_client(work, "darwin", arch, checksum) for arch in ("amd64", "arm64")]
            mac(products, work, resources, universal(slices))
        manifest = "".join(f"{digest(p.read_bytes())}  {p.name}\n" for p in sorted(products.iterdir()))
        (products / "SHA256SUMS").write_text(manifest)
        products.rename(out)
        print(manifest, end="")


if __name__ == "__main__":
    main()
