#!/usr/bin/env python3
"""Build a local Windows portable preview, without installers or update delivery."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import zipfile

from hash_snapshot import capture, FILES as HASH_FILES


ROOT = Path(__file__).resolve().parents[1]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--go', default='go', help='existing Go executable')
    version = (ROOT / 'VERSION.txt').read_text(encoding='utf-8').strip()
    parser.add_argument('--out', type=Path, default=ROOT / 'build' / ('portable-v' + version + '-reviewed'))
    parser.add_argument('--archive', type=Path, help='separate ZIP destination; existing archives are preserved')
    source = parser.add_mutually_exclusive_group()
    source.add_argument('--headers-baseline', type=Path, help='genesis-first mainnet headers used to generate and check the shipped hashes')
    source.add_argument('--without-header-baseline', action='store_true', help='package without shipped hashes (default)')
    args = parser.parse_args()
    if Path(args.go).is_file():
        args.go = str(Path(args.go).resolve())
    out = args.out.resolve()
    archive = (args.archive or out.parent / ('Gateway-v' + version + '-reviewed-portable-preview-windows-amd64.zip')).resolve()
    if archive.exists():
        parser.error('archive already exists; choose a new --archive path')
    out.mkdir(parents=True, exist_ok=True)
    subprocess.run([sys.executable, str(ROOT / 'scripts' / 'build-icon-resources.py'),
                    '--out', str(ROOT / 'gateway_windows_amd64.syso')], cwd=ROOT, check=True,
                   stdout=subprocess.DEVNULL)
    env = dict(os.environ, GO111MODULE='off', CGO_ENABLED='0', GOOS='windows', GOARCH='amd64')
    meta = capture(args.headers_baseline, out/'bootstrap')
    flags = '-s -w -X main.portablePreviewBuild=' + version
    if args.headers_baseline:
        flags += ' -X main.releaseHashSnapshotSHA256=' + meta['sha256']
    subprocess.run([args.go, 'build', '-trimpath', '-ldflags', flags,
                    '-o', str(out / 'GatewayClient.exe'), '.'], cwd=ROOT, env=env, check=True)
    # Start at sign-in invokes the sibling GUI launcher, even in a portable build.
    subprocess.run([args.go, 'build', '-trimpath', '-ldflags', '-s -w -H windowsgui',
                    '-o', str(out / 'GatewayOnDemand.exe'), '.'],
                   cwd=ROOT / 'packaging' / 'gateway-launcher', env=env, check=True)
    if args.headers_baseline:
        check = ['-verify-hash-source', str(args.headers_baseline.resolve())]
        if sys.platform == 'win32':
            subprocess.run([str(out/'GatewayClient.exe'), *check], check=True)
        else:
            # Validate with a native client reading the same external payload.
            import tempfile
            with tempfile.TemporaryDirectory() as temp:
                verifier = Path(temp)/'gateway-client'
                (Path(temp)/'bootstrap').mkdir()
                for name in HASH_FILES:
                    shutil.copy2(out/'bootstrap'/name, Path(temp)/'bootstrap'/name)
                host = dict(os.environ, GO111MODULE='off', CGO_ENABLED='0')
                host.pop('GOOS',None)
                host.pop('GOARCH',None)
                subprocess.run([args.go,'build','-trimpath','-ldflags',flags,'-o',str(verifier),'.'], cwd=ROOT, env=host, check=True)
                subprocess.run([str(verifier),*check], check=True)
    identity = json.loads((ROOT / 'browser-companion' / 'PREVIEW-IDENTITY.json').read_text(encoding='utf-8'))
    subprocess.run([args.go, 'build', '-trimpath', '-ldflags',
                    '-s -w -X main.extensionID=' + identity['extension_id'],
                    '-o', str(out / 'GatewayPreviewNativeHost.exe'), '.'],
                   cwd=ROOT / 'packaging' / 'native-host', env=env, check=True)
    (out / 'portable.marker').write_bytes(b'')
    companion = out / 'browser-companion'
    companion.mkdir(exist_ok=True)
    companion_names = ('manifest.json', 'service-worker.js', 'search.js', 'content.js',
                       'popup.js', 'popup.html', 'PREVIEW-IDENTITY.json',
                       'Register-PreviewNativeHost.ps1', 'TESTING-PREVIEW.md')
    for name in companion_names:
        shutil.copy2(ROOT / 'browser-companion' / name, companion / name)
    preview_manifest = json.loads((companion / 'manifest.json').read_text(encoding='utf-8'))
    preview_manifest['key'] = identity['key']
    preview_manifest['name'] += ' - Local Preview'
    (companion / 'manifest.json').write_text(json.dumps(preview_manifest, indent=2) + '\n', encoding='utf-8')
    worker = (companion / 'service-worker.js').read_text(encoding='utf-8')
    production_host = "const HOST = 'com.gateway.client';"
    if worker.count(production_host) != 1:
        raise RuntimeError('Companion host binding changed; review preview packaging')
    (companion / 'service-worker.js').write_text(worker.replace(
        production_host, "const HOST = '" + identity['host'] + "';"), encoding='utf-8')
    shutil.copy2(ROOT / 'browser-companion' / 'Test-PreviewCompanion.js', out / 'Test-PreviewCompanion.js')
    for name in ('LICENSE', 'THIRD-PARTY-NOTICES.txt', 'GO-LICENSE.txt', 'COMPATIBILITY.json'):
        shutil.copy2(ROOT / name, out / name)
    review_docs = ['TESTING-0.8.0.md', 'REVIEW-0.8.0.md']
    review_docs.extend(path.name for path in sorted((ROOT / 'docs').glob('080-*.md')))
    for name in review_docs:
        shutil.copy2(ROOT / 'docs' / name, out / name)
    recipe_names = []
    for path in sorted((ROOT / 'recipes').rglob('*.json')):
        # Private policy candidates deliberately lack public source admission.
        # Keep them in the development tree, out of the runnable examples.
        if path.relative_to(ROOT / 'recipes').parts[0] == 'candidates':
            continue
        name = path.relative_to(ROOT).as_posix()
        (out / name).parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(path, out / name)
        recipe_names.append(name)
    shutil.copy2(ROOT / 'scripts' / 'portable-preview.ps1', out / 'Preview.ps1')
    (out / 'Start-Preview.cmd').write_text('@echo off\npowershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0Preview.ps1"\n', encoding='ascii')
    (out / 'Stop-Preview.cmd').write_text('@echo off\npowershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0Preview.ps1" -Stop\n', encoding='ascii')
    revision = subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=ROOT, text=True).strip()
    dirty = bool(subprocess.check_output(['git', 'status', '--porcelain', '--untracked-files=normal'], cwd=ROOT, text=True))
    names = ['GatewayClient.exe', 'GatewayOnDemand.exe', 'LICENSE', 'THIRD-PARTY-NOTICES.txt', 'GO-LICENSE.txt',
             'COMPATIBILITY.json', 'Preview.ps1', 'Start-Preview.cmd', 'Stop-Preview.cmd']
    names.extend('bootstrap/' + name for name in HASH_FILES)
    names.extend(review_docs)
    names.extend(recipe_names)
    names.extend(['GatewayPreviewNativeHost.exe', 'portable.marker', 'Test-PreviewCompanion.js'])
    names.extend('browser-companion/' + name for name in companion_names)
    manifest = dict(version=version, kind='local-portable-development-preview', source_revision=revision,
                    source_dirty=dirty, block_hashes=meta, updates='disabled at build time', installers=False,
                    files={name: hashlib.sha256((out / name).read_bytes()).hexdigest() for name in names})
    (out / 'artifact-manifest.json').write_text(json.dumps(manifest, indent=2) + '\n', encoding='utf-8')
    with zipfile.ZipFile(archive, 'w', compression=zipfile.ZIP_DEFLATED) as package:
        for name in names + ['artifact-manifest.json']:
            package.write(out / name, arcname=name)
    print(json.dumps(dict(directory=str(out), archive=str(archive),
                         sha256=hashlib.sha256(archive.read_bytes()).hexdigest(), **manifest), indent=2))


if __name__ == '__main__':
    main()
