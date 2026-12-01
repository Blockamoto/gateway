#!/usr/bin/env python3
"""Compare actual 0.7.9 and current native stores on new offline profiles.

The old executable creates the seed through the public API. Separate clones are
continued by the old and current executables. No native head, receipt, registry,
or selected-header authority is synthesized by this test.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import time
from urllib.error import HTTPError
from urllib.parse import urlencode
from urllib.request import Request, urlopen


FIRST, LAST = 792435, 792436
DISTRICT = 'bitmap-districts-standard-v1'
OLD_PARCEL, PARCEL = 'bitmap-parcels-standard-v1-replay', 'bitmap-parcels-standard-v1-replay-v4'
STORES = ('inscriptions', 'inscription-tx-locator', 'bitmap-development-v1/' + DISTRICT)


def require(value, message):
    if not value:
        raise AssertionError(message)


def digest(path):
    h = hashlib.sha256()
    with path.open('rb') as stream:
        for part in iter(lambda: stream.read(1024 * 1024), b''):
            h.update(part)
    return h.hexdigest()


def read(path):
    return json.loads(path.read_text(encoding='utf-8-sig'))


def write(path, value):
    path.write_text(json.dumps(value, indent=2) + '\n', encoding='utf-8')


def snapshot(profile):
    result = {}
    for store in STORES:
        directory = profile / 'indexes' / store
        for path in sorted(directory.rglob('*')):
            if path.is_file():
                result[path.relative_to(profile).as_posix()] = digest(path)
    return result


class Runtime:
    def __init__(self, binary, profile, log, evidence):
        self.binary, self.profile, self.log_path, self.evidence = binary, profile, log, evidence
        self.process = self.stream = None
        self.info = None

    def start(self):
        require(not self.log_path.exists(), 'preserve existing runtime log')
        self.stream = self.log_path.open('wb')
        env = dict(os.environ)
        # Process-local isolation also covers any optional OS ownership registry.
        env['LOCALAPPDATA'] = str(self.profile.parent / 'local-appdata')
        env['APPDATA'] = str(self.profile.parent / 'roaming-appdata')
        args = [str(self.binary), '-data', str(self.profile), '-background', '-no-tray', '-http', '127.0.0.1:0']
        self.process = subprocess.Popen(args, cwd=self.binary.parent, stdout=self.stream, stderr=self.stream,
                                        env=env, creationflags=subprocess.CREATE_NO_WINDOW if os.name == 'nt' else 0)
        started = time.monotonic()
        while time.monotonic() - started < 60:
            require(self.process.poll() is None, 'owned runtime exited during startup')
            try:
                self.info = read(self.profile / 'runtime.json')
                require(self.info['pid'] == self.process.pid, 'waiting for this owned runtime')
                require(self.info['url'].startswith('http://127.0.0.1:'), 'non-loopback runtime')
                require(self.api('/api/v1/runtime/ping')['pid'] == self.process.pid, 'wrong ping process')
                self.evidence.append(dict(kind='start', profile=str(self.profile), pid=self.process.pid,
                                          executable_sha256=digest(self.binary), arguments=args))
                return self
            except (OSError, ValueError, KeyError, AssertionError):
                time.sleep(.1)
        raise TimeoutError('runtime startup exceeded 60 seconds')

    def api(self, path, body=None, expected=(200,)):
        headers = {'Content-Type': 'application/json'}
        if self.info.get('token'):
            headers['X-Gateway-Token'] = self.info['token']
        req = Request(self.info['url'] + path, headers=headers,
                      data=None if body is None else json.dumps(body, separators=(',', ':')).encode())
        try:
            with urlopen(req, timeout=120) as response:
                status, value = response.status, json.load(response)
        except HTTPError as error:
            status, value = error.code, json.loads(error.read())
        require(status in expected, 'unexpected response ' + path + ': ' + str(status) + ' ' + str(value)[:1000])
        return value

    def ready(self, initial=False):
        started = time.monotonic()
        while time.monotonic() - started < 900:
            status = self.api('/api/v1/status')
            if status.get('ready') and status.get('header_height', -1) >= LAST:
                state = status.get('header_bootstrap_state')
                # An already checked cloned chain need not expose an import-
                # only bootstrap state. Initial seed validation still must.
                if state == 'ready' or not initial and state in (None, '', 'skipped'):
                    require(status.get('network_disabled', True), 'offline status changed')
                    return {key: status.get(key) for key in ('ready', 'header_height', 'header_count', 'header_bootstrap_state', 'headers_paused', 'network_disabled')}
            time.sleep(.4)
        raise TimeoutError('ordinary header validation exceeded 900 seconds')

    def stop(self):
        if self.process and self.process.poll() is None:
            try:
                self.api('/api/v1/runtime/quit', {})
                self.process.wait(timeout=30)
            except (OSError, TimeoutError, AssertionError, ValueError, subprocess.TimeoutExpired):
                self.process.terminate()
                self.process.wait(timeout=20)
        if self.stream:
            self.stream.close()


def run(runtime, mode, hashes, end, wanted, conventional_ids):
    request = dict(**{'in': FIRST}, out=end, in_hash=hashes[FIRST], out_hash=hashes[end],
                   consumers=[dict(index=DISTRICT, armed=True),
                              dict(index='inscriptions', armed=True, mode=mode, conventional_ids=conventional_ids)])
    plan = runtime.api('/api/v1/index/run/plan', request)
    require(plan['ready'] and not plan.get('requires_genesis'), 'bounded native plan not ready')
    started = time.monotonic()
    response = runtime.api('/api/v1/index/run/start', dict(request=request, plan_id=plan['plan_id']))
    identity = response['run']['id']
    while time.monotonic() - started < 300:
        result = runtime.api('/api/v1/index/run')['run']
        require(result['id'] == identity, 'owned run replaced')
        if result['state'] not in ('preparing', 'running', 'pausing', 'stopping'):
            require(result['state'] == 'complete', 'native run failed: ' + str(result)[:2000])
            require(result['counts']['source_reads'] == wanted, 'source reuse/continuation differs')
            return dict(elapsed_seconds=time.monotonic() - started, request=request, plan=plan, result=result)
        time.sleep(.2)
    raise TimeoutError('bounded native run exceeded 300 seconds')


def query(runtime, height, mode):
    district = runtime.api('/api/v1/bitmap/view?' + urlencode(dict(instance=DISTRICT, limit=100)))
    inscriptions = runtime.api('/api/v1/index/query?' + urlencode(dict(index='inscriptions', height=height, limit=1000)))
    require(district['state'] == 'ready' and district['snapshot']['height'] == height, 'District checkpoint missing')
    require(inscriptions['scanned'] and inscriptions['inventory_complete'] and inscriptions['checkpoint']['height'] == height,
            'inscription checkpoint/inventory missing')
    require(inscriptions['rows'][0]['mode'] == mode, 'retention mode changed')
    if height == FIRST:
        require(inscriptions['total'] == 877 and district['result']['winner_count'] == 1, 'authentic nonempty seed differs')
    return dict(district=district, inscriptions=inscriptions)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--old-binary', type=Path, required=True)
    parser.add_argument('--new-binary', type=Path, required=True)
    parser.add_argument('--source-preview', type=Path, required=True)
    parser.add_argument('--out', type=Path, required=True)
    parser.add_argument('--modes', nargs='+', choices=('lean', 'full'), default=['lean', 'full'])
    parser.add_argument('--conventional-ids', action='store_true', help='Also exercise the optional sparse ID sidecar.')
    args = parser.parse_args()
    out = args.out.resolve(); require(not out.exists(), 'output must be new')
    old, current = args.old_binary.resolve(), args.new_binary.resolve()
    source = args.source_preview.resolve(); receipt = read(source / 'preview.json')
    baseline = Path(receipt['baseline_source']); metadata = receipt['baseline']
    require(digest(baseline) == metadata['sha256'] and baseline.stat().st_size == metadata['count'] * 80,
            'genuine baseline differs from receipt')
    hashes, bodies = {}, {}
    with baseline.open('rb') as headers:
        for height in (FIRST, LAST):
            headers.seek(height * 80); header = headers.read(80)
            h = hashlib.sha256(hashlib.sha256(header).digest()).digest()[::-1].hex()
            path = source / 'profile' / 'indexes' / 'sources' / (h + '.block')
            require(path.read_bytes()[:80] == header, 'source body differs from authentic selected header')
            hashes[height], bodies[height] = h, path
    out.mkdir(parents=True)
    binaries = {}
    for label, binary in [('legacy', old), ('current', current)]:
        directory = out / (label + '-runtime'); directory.mkdir(); (directory / 'bootstrap').mkdir()
        binaries[label] = directory / 'GatewayClient.exe'; shutil.copy2(binary, binaries[label])
        shutil.copy2(baseline, directory / 'bootstrap' / 'headers-mainnet.bin')
        write(directory / 'bootstrap' / 'headers-mainnet.json', metadata)
        require(digest(binary) == digest(binaries[label]), 'copied executable changed')
        # No installed marker, updater helper, installer or update configuration is copied.
        (directory / 'portable.marker').write_bytes(b'')
    evidence = dict(kind='compiled-native-079-to-080-upgrade-control', passed=False,
                    conventional_ids=args.conventional_ids,
                    old_executable_sha256=digest(old), new_executable_sha256=digest(current),
                    baseline_sha256=metadata['sha256'], baseline_count=metadata['count'],
                    real_blocks=[dict(height=h, hash=hashes[h], bytes=bodies[h].stat().st_size, sha256=digest(bodies[h])) for h in (FIRST, LAST)],
                    processes=[], modes={}, limits=['Only authentic two-block native inscription/District coverage; not full-chain migration.',
                    'Frozen V3 receives catalogue/read-only/refusal checks, not a synthesized nonempty compiled Parcel generation.',
                    'Header/raw integrity does not establish full Bitcoin consensus.'])
    live = None
    try:
        for mode in args.modes:
            area = out / mode; area.mkdir(); seed = area / 'legacy-seed'; seed.mkdir()
            settings = dict(network_disabled=True, headers_paused=False, core_disabled=True, core_mount_disabled=True,
                            serve_data=False, serve_gateway_data=False, share_cache=False, onboarded=True,
                            lan_discovery=False, graph_index=False, cache_blocks=False, privacy_mode=True, update_checks=False)
            write(seed / 'settings.json', settings); (seed / 'indexes' / 'sources').mkdir(parents=True)
            for h, body in bodies.items():shutil.copy2(body, seed / 'indexes' / 'sources' / (hashes[h] + '.block'))
            item = evidence['modes'][mode] = {}
            live = Runtime(binaries['legacy'], seed, area / 'legacy-seed.log', evidence['processes'])
            live.start()
            item['initial_header_validation'] = live.ready(initial=True)
            item['seed_run'] = run(live, mode, hashes, FIRST, 1, args.conventional_ids); item['seed_outputs'] = query(live, FIRST, mode)
            item['old_v3_definition'] = live.api('/api/v1/index/rules?' + urlencode(dict(index=OLD_PARCEL)))
            live.stop(); live = None
            sealed = snapshot(seed); require(sealed, 'missing native seed files')
            if args.conventional_ids:
                require(any('inscription-tx-locator/' in p for p in sealed), 'missing optional ID native store')
            item['seed_files'] = sealed; write(area / 'legacy-seed-files.json', sealed)
            clones = {label: area / label for label in ('legacy-control', 'upgraded')}
            for clone in clones.values():shutil.copytree(seed, clone)
            control_files = None
            for label, binary in [('legacy-control', binaries['legacy']), ('upgraded', binaries['current'])]:
                profile = clones[label]; live = Runtime(binary, profile, area / (label + '.log'), evidence['processes'])
                live.start()
                result = item[label] = {'header_status': live.ready(), 'before': query(live, FIRST, mode)}
                require(snapshot(profile) == sealed, 'opening/querying rewrote native seed files: ' + label)
                result['reuse'] = run(live, mode, hashes, FIRST, 0, args.conventional_ids)
                require(snapshot(profile) == sealed, 'reuse rewrote native seed files: ' + label)
                if label == 'upgraded':
                    old_definition = live.api('/api/v1/index/rules?' + urlencode(dict(index=OLD_PARCEL)))
                    new_definition = live.api('/api/v1/index/rules?' + urlencode(dict(index=PARCEL)))
                    require(not old_definition['buildable'] and old_definition['profile_hash'] == item['old_v3_definition']['profile_hash'], 'frozen V3 identity/gate changed')
                    require(new_definition['buildable'] and new_definition['profile_hash'] != old_definition['profile_hash'], 'current V4 identity alias')
                    result['parcel_definitions'] = {k: {field: v.get(field) for field in ('id', 'buildable', 'classification', 'profile_hash')} for k, v in [('v3', old_definition), ('v4', new_definition)]}
                    for identity in (OLD_PARCEL, PARCEL):
                        view = live.api('/api/v1/bitmap/view?' + urlencode(dict(instance=identity, limit=10)))
                        require(view.get('snapshot') is None, 'opening migrated profile adopted or created Parcel coverage')
                result['continuation'] = run(live, mode, hashes, LAST, 1, args.conventional_ids)
                result['after'] = query(live, LAST, mode)
                live.stop(); live = None
                after = snapshot(profile); write(area / (label + '-files.json'), after)
                immutable = {p: h for p, h in sealed.items() if '/commits/' in p or '/pages/' in p}
                require(all(after.get(p) == h for p, h in immutable.items()), 'continuation rewrote immutable old files')
                result['immutable_seed_files_preserved'] = len(immutable)
                if label == 'legacy-control':control_files = after
                else:
                    require(after == control_files, 'compiled current continuation differs from compiled 0.7.9 native bytes')
                    require(result['after']['inscriptions']['rows'] == item['legacy-control']['after']['inscriptions']['rows'], 'full/lean query rows differ')
                    result['exact_control_file_parity'] = len(after)
            require(snapshot(seed) == sealed, 'sealed old seed modified')
            item['passed'] = True; write(out / 'result.json', evidence)
        evidence['passed'] = True
    except BaseException as error:
        evidence['error'] = str(error)
        if live and live.info and live.process.poll() is None:
            try:
                evidence['last_run'] = live.api('/api/v1/index/run')
            except Exception:
                pass
        raise
    finally:
        if live:live.stop()
        write(out / 'result.json', evidence)
    print(json.dumps(dict(passed=True, modes={m: {'exact_native_files': v['upgraded']['exact_control_file_parity'], 'seed_occurrences': v['seed_outputs']['inscriptions']['total']} for m,v in evidence['modes'].items()}, evidence=str(out / 'result.json'))))


if __name__ == '__main__':
    main()
