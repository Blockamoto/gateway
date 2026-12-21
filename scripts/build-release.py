#!/usr/bin/env python3
"""Build the same Gateway Client payload for portable and installer releases.
Requires Python 3 and Go 1.23+; dependencies are local and no network fetches are needed.
"""
from __future__ import annotations
import argparse, base64, hashlib, json, os, re, shutil, subprocess, sys
from contextlib import contextmanager
from pathlib import Path
from urllib.parse import urlsplit

from hash_snapshot import capture, FILES as HASH_FILES
from installer_guides import guide_names

@contextmanager
def installer_workspace(work: Path, *, migrator: bool=False):
    # With relative imports Go records the main package path even under
    # -trimpath. A random staging name changes the installer on every rebuild.
    work = work.resolve(strict=True)
    temp = work / ('gateway-table-migrator' if migrator else 'gateway-installer')
    try:
        temp.mkdir(mode=0o700)
    except FileExistsError:
        raise SystemExit(f'Installer staging already exists at {temp}. Choose a clean --work-dir.') from None
    owner = temp.lstat()
    try:
        yield temp
    finally:
        if temp.resolve(strict=True) != temp or not os.path.samestat(owner, temp.lstat()):
            raise SystemExit('Installer staging location changed. No files were removed.')
        shutil.rmtree(temp)

def public_object(pairs):
    value = {}
    for key, item in pairs:
        if key in value:
            raise ValueError('Duplicate provisioning field')
        value[key] = item
    return value

def personal_package_path(value: str) -> bool:
    # GOPATH-off builds retain synthetic absolute package identities even with
    # -trimpath. Inspect those identities, not ordinary Windows API strings.
    value = value.replace('\\', '/')
    if value.startswith('_/'):
        value = value[1:]
    if re.match(r'^/[A-Za-z]_/', value):
        value = value[1] + ':' + value[3:]
    return bool(re.match(r'^(?:[A-Za-z]:)?/(?:Users|home|Documents and Settings)/[^/]+(?:/|$)', value, re.I)
                or re.match(r'^(?:[A-Za-z]:)?/root(?:/|$)', value, re.I))

def validate_release_workspace(root: Path, work: Path, gopath: str) -> None:
    root, work = root.resolve(), work.resolve()
    if personal_package_path(str(root)) or root.is_relative_to(Path.home().resolve()):
        raise SystemExit('Release source must be in a neutral workspace outside personal home directories; see BUILDING.md.')
    if any(root.is_relative_to(Path(entry).resolve()) for entry in gopath.split(os.pathsep) if entry):
        raise SystemExit('Release source must be outside GOPATH because Gateway uses relative imports.')
    if not work.is_relative_to(root) or personal_package_path(str(work)):
        raise SystemExit('Release installer work directory must stay inside the neutral source workspace.')

def validate_release_build_info(info: str) -> None:
    paths = [line.strip().split('\t', 1)[1] for line in info.splitlines() if line.strip().startswith('path\t')]
    if len(paths) != 1 or personal_package_path(paths[0]):
        raise SystemExit('Release executable has missing or personal Go package build information; use a neutral source workspace.')

def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument('--out', type=Path, required=True)
    parser.add_argument('--table-migrator',action='store_true',help='also build the standalone Windows Table migration wizard')
    parser.add_argument('--headers-baseline', type=Path, help='explicit mainnet headers.bin input; validated by the built runtime before delivery')
    parser.add_argument('--without-header-baseline', action='store_true', help='build without a block hash snapshot (default)')
    parser.add_argument('--update-channels', type=Path, help='independently approved public channel descriptor; contains no secrets')
    parser.add_argument('--work-dir', type=Path, help='installer staging parent; defaults to build/release-work inside the source workspace')
    args = parser.parse_args()
    if args.headers_baseline and args.without_header_baseline:
        parser.error('Choose only one baseline option.')
    root = Path(__file__).resolve().parents[1]
    version = (root/'VERSION.txt').read_text().strip()
    out = args.out.resolve(); out.mkdir(parents=True, exist_ok=True)
    bootstrap = out/'bootstrap'; bootstrap.mkdir(exist_ok=True)
    replacements = {}
    hash_metadata = capture(args.headers_baseline, bootstrap)
    if args.update_channels:
        channels = args.update_channels.read_bytes()
        if len(channels) > 64*1024:
            raise SystemExit('Public channel descriptor exceeds 64 KiB.')
        # Reject unknown/secret-bearing fields before bytes enter any executable.
        # The runtime repeats complete URL/key/channel validation after building.
        try:
            document = json.loads(channels,object_pairs_hook=public_object)
            if set(document) != {'schema','channels'} or document['schema'] != 1:
                raise ValueError('Invalid descriptor schema')
            if not isinstance(document['channels'],list) or len(document['channels']) > 2:
                raise ValueError('Invalid channels')
            for channel in document['channels']:
                if set(channel) != {'id','label','publisher_url','trusted_key'}:
                    raise ValueError('Only public channel fields permitted')
                url = urlsplit(channel['publisher_url'])
                if url.scheme not in ('http','https') or not url.hostname or url.username is not None or url.password is not None or url.query or url.fragment:
                    raise ValueError('Publisher URL must not contain credentials')
                key = channel['trusted_key']
                if set(key) != {'key_id','public_key'}:
                    raise ValueError('Only public key fields permitted')
                public = base64.b64decode(key['public_key'],validate=True)
                if len(public) != 32 or hashlib.sha256(public).hexdigest()[:32] != key['key_id']:
                    raise ValueError('Invalid public key identity')
        except (ValueError,TypeError,KeyError):
            raise SystemExit('Invalid public-only channel descriptor; no secrets may be embedded.')
        target = bootstrap/'update-channels.json'; target.write_bytes(channels)
        replacements[str(root/'assets/bootstrap/update-channels.json')] = str(target)
    overlay = bootstrap/'overlay.json'; overlay.write_text(json.dumps({'Replace':replacements}))
    base = dict(os.environ, GO111MODULE='off', CGO_ENABLED='0', GOARCH='amd64')
    work = (args.work_dir or root/'build/release-work').resolve()
    if not args.without_header_baseline:
        gopath = subprocess.check_output(['go', 'env', 'GOPATH'], env=base, text=True).strip()
        validate_release_workspace(root, work, gopath)
    work.mkdir(parents=True, exist_ok=True)
    subprocess.run([sys.executable,str(root/'scripts/build-icon-resources.py')],check=True)
    def build(cwd: Path, target: str, name: str, gui: bool=False) -> None:
        env = dict(base, GOOS=target)
        overlay_args = ['-overlay', str(overlay)] if cwd == root else []
        flags = '-s -w' + (' -H windowsgui' if gui else '')
        if name == 'GatewayTableMigrator.exe':
            flags += ' -X main.import079Entry=wizard'
        if (cwd == root or name == 'GatewayTableMigrator.exe') and args.headers_baseline:
            flags += ' -X main.releaseHashSnapshotSHA256=' + hash_metadata['sha256']
        subprocess.run(['go', 'build', *overlay_args, '-trimpath', '-ldflags', flags,
                        '-o', str(out/name), '.'], cwd=cwd, env=env, check=True)
        if not args.without_header_baseline:
            info = subprocess.check_output(['go', 'version', '-m', str(out/name)], env=base, text=True)
            validate_release_build_info(info)
    build(root, 'linux', 'gateway-client')
    build(root/'packaging/update-helper', 'linux', 'gateway-update-helper')
    build(root, 'windows', 'GatewayClient.exe')
    if args.table_migrator:
        # The linker reads .syso resources from disk even with a Go overlay.
        # Use the exact same compilation inputs in a separate build directory
        # so concurrent client builds always retain their own Windows identity.
        with installer_workspace(work, migrator=True) as temp:
            env = dict(base, GOOS='windows')
            inputs = json.loads(subprocess.check_output(['go','list','-json','.'],cwd=root,env=env))
            for name in sorted(set(inputs['GoFiles'] + inputs.get('SFiles',[]) + inputs['EmbedFiles'])):
                output = temp/name
                output.parent.mkdir(parents=True,exist_ok=True)
                shutil.copyfile(replacements.get(str(root/name),root/name),output)
            shutil.copytree(root/'internal',temp/'internal')
            resource = temp/'gateway_windows_amd64.syso'
            subprocess.run([sys.executable,str(root/'scripts/build-icon-resources.py'),'--table-migrator','--out',str(resource)],check=True)
            build(temp, 'windows', 'GatewayTableMigrator.exe', True)
    native = out/('GatewayClient.exe' if sys.platform == 'win32' else 'gateway-client')
    verify_args = ['-verify-hash-source', str(args.headers_baseline.resolve())] if args.headers_baseline else ['-verify-release-bootstrap']
    verification = subprocess.check_output([str(native), *verify_args], text=True)
    print(verification.strip())
    (out/'release-bootstrap.json').write_text(json.dumps({'block_hashes':hash_metadata,'update_channels_supplied':bool(args.update_channels),'validation':verification.strip()},indent=2)+'\n')
    build(root/'packaging/update-helper', 'windows', 'GatewayUpdateHelper.exe', True)
    build(root/'packaging/gateway-launcher', 'windows', 'GatewayOnDemand.exe', True)
    with installer_workspace(work) as temp:
        payload = temp/'payload'; payload.mkdir()
        for name in ('GatewayClient.exe', 'GatewayOnDemand.exe', 'GatewayUpdateHelper.exe'):
            shutil.copy2(out/name, payload/name)
        shutil.copy2(root/'COMPATIBILITY.json', payload/'COMPATIBILITY.json')
        for notice in ('LICENSE', 'THIRD-PARTY-NOTICES.txt', 'GO-LICENSE.txt'):
            shutil.copy2(root/notice, payload/notice)
        for guide in guide_names(version):
            shutil.copy2(root/'docs'/guide, payload/guide)
        (payload/'bootstrap').mkdir()
        for name in HASH_FILES:
            shutil.copy2(bootstrap/name, payload/'bootstrap'/name)
        installer = (root/'packaging/windows-installer/main.go.txt').read_text(encoding='utf-8').replace('__GATEWAY_VERSION__', version)
        (temp/'main.go').write_text(installer, encoding='utf-8')
        shutil.copytree(root/'internal', temp/'internal')
        shutil.copy2(root/'packaging/windows-installer/gateway_windows_amd64.syso',temp/'gateway_windows_amd64.syso')
        build(temp, 'windows', f'gateway-client-v{version}-installer.exe', True)
    print('Built Linux and Windows clients/update helpers, native launcher and embedded-payload installer:', out)

if __name__ == '__main__':
    main()
