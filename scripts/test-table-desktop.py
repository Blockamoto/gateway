#!/usr/bin/env python3
"""Inspect locally built desktop products and cold restart native clients in a sandbox."""
import argparse
import hashlib
import io
import json
import os
from pathlib import Path
import platform
import plistlib
import runpy
import struct
import subprocess
import sys
import tarfile
from tempfile import TemporaryDirectory
from unittest.mock import patch
import zipfile

sys.dont_write_bytecode = True
from table_sample import FIXTURE, blocks

HERE = Path(__file__).resolve().parent
LIFE = runpy.run_path(str(HERE / "test-table-index-restart.py"))
FIELDS = "header block transactions inputs outputs value_sats script_pubkey script_sig witnesses operations".split()
SAMPLE = list(blocks(FIXTURE.read_bytes()))
NATIVE = {"x86_64": "amd64", "aarch64": "arm64", "arm64": "arm64"}.get(platform.machine())


def check_sample(raw):
    with zipfile.ZipFile(io.BytesIO(raw)) as archive:
        assert len(archive.namelist()) == 173
        settings = json.loads(archive.read("settings.json"))
        for key, value in LIFE["OFFLINE"].items():
            assert settings[key] == value
        assert archive.read("headers/headers.bin") == b"".join(body[:80] for _, body in SAMPLE)
        for name, body in SAMPLE:
            assert archive.read("indexes/sources/" + name + ".block") == body


def restart(client, profile, home):
    # No -data override. Check the real installed/portable profile selection.
    route = "/api/v1/table/bitcoin-fields"
    with patch.dict(os.environ, {"HOME": str(home), "XDG_DATA_HOME": str(home / "data"),
                                 "PATH": "/usr/bin:/bin", "TMPDIR": str(home)}, clear=True):
        for attempt in range(2):
            with LIFE["running"](client, profile):
                runtime = json.loads((profile / "runtime.json").read_bytes())
                port = int(runtime["url"].split(":")[-1])
                read = LIFE["request"]
                saved = read(port, route)
                if not attempt:
                    assert saved["state"] == "empty"
                    saved = read(port, route, {"from": 0, "to": 170, "fields": FIELDS, "previous": ""})
                    revision = saved["revision"]
                assert saved["state"] == "ready" and saved["revision"] == revision
                assert saved["counts"]["transactions"] == 172 and saved["counts"]["outputs"] == 173
                lookup = read(port, route + "?revision=" + revision + "&height=170&tx_index=1&input_index=0")
                assert lookup["rows"][0]["height"] == 9 and lookup["spend_status"] == "spent"
    print("PASS native first launch and cold restart", client.name, profile.parent.name)


def linux(path, root, home):
    arch = path.name.split("-")[-1].split(".")[0]
    if path.suffix == ".deb":
        assert subprocess.check_output(["dpkg-deb", "-f", path, "Architecture"], text=True).strip() == arch
        subprocess.run(["dpkg-deb", "-x", path, root], check=True)
        folder = root / "usr/lib/gateway-table-preview"
        desktop = root / "usr/share/applications/gateway-table-preview.desktop"
        assert "Exec=/usr/lib/gateway-table-preview/gateway-client" in desktop.read_text().splitlines()
        assert (root / "usr/share/icons/hicolor/scalable/apps/gateway-table-preview.svg").is_file()
        assert not (folder / "portable.marker").exists()
        profile = home / "data/gateway-table-preview/blocks-on-demand-data"
    else:
        with tarfile.open(path) as archive:
            archive.extractall(root, filter="data")
        folder = root / path.name.removesuffix(".tar.gz")
        assert (folder / "portable.marker").is_file()
        profile = folder / "blocks-on-demand-data"
    client = folder / "gateway-client"
    raw = client.read_bytes()
    assert raw[:4] == b"\x7fELF" and int.from_bytes(raw[18:20], "little") == {"amd64": 62, "arm64": 183}[arch]
    assert os.access(client, os.X_OK)
    check_sample((folder / "sample.zip").read_bytes())
    if sys.platform == "linux" and NATIVE == arch:
        restart(client, profile, home)


def mac(path, root, home):
    prefix = "Gateway Table Preview.app/Contents/"
    with zipfile.ZipFile(path) as archive:
        assert archive.testzip() is None
        info = plistlib.loads(archive.read(prefix + "Info.plist"))
        assert info["CFBundlePackageType"] == "APPL"
        exe = prefix + "MacOS/" + info["CFBundleExecutable"]
        assert archive.getinfo(exe).external_attr >> 16 & 0o111
        assert archive.read(prefix + "Resources/" + info["CFBundleIconFile"])[:4] == b"icns"
        check_sample(archive.read(prefix + "Resources/sample.zip"))
        data = archive.read(exe)
        assert struct.unpack_from(">II", data) == (0xcafebabe, 2)
        end = 48
        for i, expected in enumerate([0x1000007, 0x100000c]):
            cpu, subtype, offset, size, alignment = struct.unpack_from(">5I", data, 8 + 20*i)
            assert cpu == expected and alignment == 14 and offset % 16384 == 0 and offset >= end
            assert struct.unpack_from("<III", data, offset) == (0xfeedfacf, cpu, subtype)
            end = offset + size
        assert end == len(data)
        if path.name.endswith("-installer.zip"):
            installer = "Install Gateway Table.command"
            assert archive.getinfo(installer).external_attr >> 16 & 0o111
            subprocess.run(["sh", "-n"], input=archive.read(installer), check=True)
        elif sys.platform == "darwin":
            subprocess.run(["ditto", "-x", "-k", path, root], check=True)
            restart(root / exe, home / "Library/Application Support/Gateway Table Preview/blocks-on-demand-data", home)


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("directory", type=Path, help="Trusted local build output only")
    args = cli.parse_args()
    folder = args.directory.resolve()
    manifest = (folder / "SHA256SUMS").read_text().splitlines()
    names = [line.split("  ")[1] for line in manifest]
    assert names and len(names) == len(set(names))
    assert set(names) == {p.name for p in folder.iterdir() if p.name != "SHA256SUMS"}
    if any("-linux-" in name for name in names):
        for arch in ("amd64", "arm64"):
            for suffix in (".deb", ".tar.gz"):
                assert any(name.endswith("-linux-" + arch + suffix) for name in names)
    if any("-macos-" in name for name in names):
        for suffix in ("-universal.zip", "-universal-installer.zip"):
            assert any(name.endswith(suffix) for name in names)
    for line in manifest:
        checksum, name = line.split("  ")
        path = folder / name
        assert path.name == name and hashlib.sha256(path.read_bytes()).hexdigest() == checksum
        with TemporaryDirectory() as tmp:
            home = Path(tmp) / "test home"
            home.mkdir()
            root = Path(tmp) / "test install"
            root.mkdir()
            if name.endswith((".deb", ".tar.gz")):
                linux(path, root, home)
            elif name.endswith(".zip"):
                mac(path, root, home)
            elif name.endswith(".pkg") and sys.platform == "darwin":
                subprocess.run(["pkgutil", "--expand", path, root / "expanded"], check=True)
            else:
                raise ValueError(name)
        print("PASS", name)


if __name__ == "__main__":
    if not __debug__:
        sys.exit("Run without Python optimization to enable assertions")
    main()
