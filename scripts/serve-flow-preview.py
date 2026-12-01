#!/usr/bin/env python3
"""Start the local flow preview in a NEW offline mainnet block-1 profile.

The process stays running for review. Its runtime token stays in runtime.json.
Existing profiles are never opened or changed by this helper.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import time
from urllib.request import Request, urlopen


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--preview', required=True, type=Path)
    parser.add_argument('--out', required=True, type=Path)
    args = parser.parse_args()
    preview, out = args.preview.resolve(), args.out.resolve()
    if out.exists():
        parser.error('--out must be new; existing data is preserved')
    profile = out / 'profile'
    (profile / 'headers').mkdir(parents=True)
    genesis = bytes.fromhex('01000000' + '00' * 32 +
        '3ba3edfd7a7b12b27ac72c3e67768f617fc81bc3888a51323a9fb8aa4b1e5e4a' + '29ab5f49ffff001d1dac2b7c')
    block = bytes.fromhex('01000000' + '6fe28c0ab6f1b372c1a6a246ae63f74f931e8365e15a089c68d6190000000000' +
        '982051fd1e4ba744bbbe680e1fee14677ba1a3c3540bf7b1cdb606e857233e0e' + '61bc6649ffff001d01e36299' +
        '010100000001' + '00' * 32 + 'ffffffff0704ffff001d0104ffffffff0100f2052a010000004341' +
        '0496b538e853519c726a2c91e61ec11600ae1390813a627c66fb8be7947be63c52da7589379515d4e0a604f8141781e62294721166bf621e73a82cbf2342c858ee' + 'ac00000000')
    block_hash = hashlib.sha256(hashlib.sha256(block[:80]).digest()).digest()[::-1].hex()
    assert len(block) == 215 and block_hash == '00000000839a8e6886ab5951d76f411475428afc90947ee320161bbf18eb6048'
    (profile / 'headers' / 'headers.bin').write_bytes(genesis + block[:80])
    sources = profile / 'indexes' / 'sources'
    sources.mkdir(parents=True)
    (sources / (block_hash + '.block')).write_bytes(block)
    settings = dict(network_disabled=True, headers_paused=True, core_disabled=True,
        core_mount_disabled=True, serve_data=False, serve_gateway_data=False, share_cache=False,
        onboarded=True, lan_discovery=False, graph_index=False, cache_blocks=False,
        privacy_mode=True, satline_use_peers=False, update_checks=False)
    (profile / 'settings.json').write_text(json.dumps(settings), encoding='utf-8')
    with (out / 'process.log').open('wb') as log:
        process = subprocess.Popen([str(preview / 'GatewayClient.exe'), '-data', str(profile),
            '-background', '-no-tray', '-http', '127.0.0.1:0'], cwd=preview, stdout=log, stderr=log,
            creationflags=subprocess.CREATE_NO_WINDOW if os.name == 'nt' else 0)
    deadline = time.monotonic() + 45
    while time.monotonic() < deadline:
        assert process.poll() is None, 'preview exited during startup; see process.log'
        try:
            runtime = json.loads((profile / 'runtime.json').read_text(encoding='utf-8-sig'))
            assert runtime['pid'] == process.pid
            req = Request(runtime['url'] + '/api/v1/runtime/ping', headers={'X-Gateway-Token': runtime['token']})
            with urlopen(req, timeout=3) as response:
                assert json.load(response)['pid'] == process.pid
            result = dict(url=runtime['url'], pid=process.pid, profile=str(profile),
                          fixture=dict(height=1, hash=block_hash), preview=str(preview))
            (out / 'preview.json').write_text(json.dumps(result, indent=2), encoding='utf-8')
            print(json.dumps(result))
            return
        except (OSError, ValueError, KeyError, AssertionError):
            time.sleep(.1)
    raise TimeoutError('startup timed out; see process.log')


if __name__ == '__main__':
    main()
