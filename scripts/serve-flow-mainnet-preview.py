#!/usr/bin/env python3
"""Start an isolated flow preview with a fully checked mainnet header baseline.

The source package, baseline and supplied blocks are read-only inputs. A new
runtime/profile is created beneath --out. Gateway itself checks every imported
header; this script does not turn a file length or a copied tip into authority.
The process remains running, and its status API reports import/sync progress.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import shutil
import subprocess
import time
from urllib.request import Request, urlopen


def digest(path):
    value = hashlib.sha256()
    with path.open('rb') as source:
        for chunk in iter(lambda: source.read(1024 * 1024), b''):
            value.update(chunk)
    return value.hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--preview', type=Path, required=True)
    parser.add_argument('--out', type=Path, required=True)
    parser.add_argument('--headers-baseline', type=Path, required=True)
    parser.add_argument('--headers-metadata', type=Path, required=True)
    parser.add_argument('--block', type=Path, action='append', default=[])
    parser.add_argument('--online', action='store_true',
                        help='allow Bitcoin peer acquisition after local header validation')
    args = parser.parse_args()
    preview, out = args.preview.resolve(), args.out.resolve()
    baseline, metadata_path = args.headers_baseline.resolve(), args.headers_metadata.resolve()
    if out.exists():
        parser.error('--out must be new; existing profiles and artifacts are preserved')
    manifest = json.loads((preview / 'artifact-manifest.json').read_text(encoding='utf-8'))
    if manifest.get('kind') != 'local-portable-development-preview' or manifest.get('installers') is not False:
        parser.error('--preview must be a portable development preview')
    metadata = json.loads(metadata_path.read_text(encoding='utf-8-sig'))
    count = metadata.get('count', 0)
    if metadata.get('schema') != 1 or metadata.get('network') != 'mainnet' or not 1 <= count <= 2_000_000:
        parser.error('invalid mainnet baseline metadata')
    if baseline.stat().st_size != count * 80 or digest(baseline) != metadata.get('sha256'):
        parser.error('baseline size/digest mismatch')
    with baseline.open('rb') as source:
        source.seek(-80, os.SEEK_END)
        tip = hashlib.sha256(hashlib.sha256(source.read(80)).digest()).digest()[::-1].hex()
    if tip != metadata.get('tip_hash'):
        parser.error('baseline tip mismatch')

    runtime_dir, profile = out / 'runtime', out / 'profile'
    runtime_dir.mkdir(parents=True)
    profile.mkdir()
    for name, expected in manifest['files'].items():
        relative = PurePosixPath(name)
        if relative.is_absolute() or '..' in relative.parts or ':' in name or '\\' in name:
            raise ValueError('unsafe package member: ' + name)
        source, target = preview / name, runtime_dir / name
        if digest(source) != expected:
            raise ValueError('package file fingerprint mismatch: ' + name)
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(source, target)
    shutil.copy2(preview / 'artifact-manifest.json', runtime_dir / 'artifact-manifest.json')
    bootstrap = runtime_dir / 'bootstrap'
    bootstrap.mkdir(exist_ok=True)
    shutil.copy2(baseline, bootstrap / 'headers-mainnet.bin')
    shutil.copy2(metadata_path, bootstrap / 'headers-mainnet.json')
    if digest(bootstrap / 'headers-mainnet.bin') != metadata['sha256']:
        raise ValueError('baseline changed during copy')

    sources = profile / 'indexes' / 'sources'
    sources.mkdir(parents=True)
    seeded = []
    for path in args.block:
        raw = path.read_bytes()
        if len(raw) < 81:
            raise ValueError('short block fixture: ' + str(path))
        block_hash = hashlib.sha256(hashlib.sha256(raw[:80]).digest()).digest()[::-1].hex()
        (sources / (block_hash + '.block')).write_bytes(raw)
        seeded.append(dict(source=str(path.resolve()), block_hash=block_hash,
                           bytes=len(raw), sha256=hashlib.sha256(raw).hexdigest()))

    settings = dict(network_disabled=not args.online, headers_paused=False,
                    core_disabled=True, core_mount_disabled=True, serve_data=False,
                    serve_gateway_data=False, share_cache=False, onboarded=True,
                    lan_discovery=False, graph_index=False, cache_blocks=False,
                    privacy_mode=True, update_checks=False)
    (profile / 'settings.json').write_text(json.dumps(settings), encoding='utf-8')
    with (out / 'process.log').open('wb') as log:
        process = subprocess.Popen([str(runtime_dir / 'GatewayClient.exe'), '-data', str(profile),
                                    '-background', '-no-tray', '-http', '127.0.0.1:0'],
                                   cwd=runtime_dir, stdout=log, stderr=log,
                                   creationflags=subprocess.CREATE_NO_WINDOW if os.name == 'nt' else 0)
    deadline = time.monotonic() + 45
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError('preview exited during startup; see process.log')
        try:
            runtime = json.loads((profile / 'runtime.json').read_text(encoding='utf-8-sig'))
            assert runtime['pid'] == process.pid
            request = Request(runtime['url'] + '/api/v1/runtime/ping',
                              headers={'X-Gateway-Token': runtime['token']})
            with urlopen(request, timeout=3) as response:
                assert json.load(response)['pid'] == process.pid
            receipt = dict(url=runtime['url'], pid=process.pid, profile=str(profile),
                           runtime=str(runtime_dir), online=args.online,
                           baseline_source=str(baseline), baseline=metadata,
                           header_validation='pending runtime completion; inspect /api/v1/status',
                           seeded_blocks=seeded,
                           executable_sha256=manifest['files']['GatewayClient.exe'])
            (out / 'preview.json').write_text(json.dumps(receipt, indent=2) + '\n', encoding='utf-8')
            print(json.dumps(receipt))
            return
        except (OSError, ValueError, KeyError, AssertionError):
            time.sleep(.1)
    raise TimeoutError('startup timed out; see process.log and retained runtime/profile')


if __name__ == '__main__':
    main()
