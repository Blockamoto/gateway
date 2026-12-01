#!/usr/bin/env python3
"""Exercise native optional IDs and a genuine old orphan through public runs."""
import argparse
import hashlib
import importlib.util
import json
from pathlib import Path
import shutil
import time
from urllib.parse import urlencode

spec = importlib.util.spec_from_file_location('migration', Path(__file__).with_name('test-native-upgrade-080.py'))
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)


def run(runtime, mode, hashes, end, ids, wanted, failure=False):
    request = dict(**{'in': m.FIRST}, out=end, in_hash=hashes[m.FIRST], out_hash=hashes[end],
                   consumers=[dict(index='inscriptions', armed=True, mode=mode, conventional_ids=ids)])
    plan = runtime.api('/api/v1/index/run/plan', request)
    m.require(plan['ready'], 'native optional-ID plan not ready')
    started = time.perf_counter()
    response = runtime.api('/api/v1/index/run/start', dict(request=request, plan_id=plan['plan_id']))
    while time.perf_counter() - started < 600:
        result = runtime.api('/api/v1/index/run')['run']
        m.require(result['id'] == response['run']['id'], 'owned run replaced')
        if result['state'] not in ('running', 'preparing', 'stopping', 'pausing'):
            break
        time.sleep(.1)
    m.require(result['counts']['source_reads'] == wanted, 'unexpected native source reads')
    if failure:
        detail = json.dumps(result)
        m.require(result['state'] != 'complete' and 'Conventional ID locators require explicit repair' in detail
                  and 'disable Conventional IDs to continue' in detail, 'old orphan did not report explicit repair')
    else:
        m.require(result['state'] == 'complete', 'native optional-ID run failed: ' + str(result)[:1500])
    return dict(request=request, plan=plan, result=result, elapsed_seconds=time.perf_counter() - started)


def inventory(runtime, height, mode):
    value = runtime.api('/api/v1/index/query?' + urlencode(dict(index='inscriptions', height=height, limit=1000)))
    m.require(value['inventory_complete'] and value['checkpoint']['height'] == height
              and value['rows'][0]['mode'] == mode and value['total'] == (877 if height == m.FIRST else 127), 'native inventory differs')
    return value


def related(profile, view):
    primary = m.read(profile / 'indexes' / 'inscriptions' / 'head.json')
    directory = profile / 'indexes' / 'inscription-tx-locator'
    head = m.read(directory / 'head.json')
    batch = m.read(directory / 'commits' / (head['commitment'] + '.json'))
    payload = batch['transactions']
    m.require(payload['source_commitment'] == primary['commitment'] and batch['checkpoint']['height'] == view['checkpoint']['height']
              and batch['checkpoint']['block_hash'] == view['checkpoint']['block_hash'], 'optional locator is not bound to the current primary')
    positions = {int(c.split('i')[0]) for c in view['rows'][0]['inscriptions']}
    entries = payload['block']['tx']
    m.require({int(next(iter(e))) for e in entries} == positions and len(entries) == len(positions), 'optional locator positions differ')
    return dict(head=head, checkpoint=batch['checkpoint'], source_commitment=payload['source_commitment'], conventional_ids=entries)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--binary', type=Path, required=True)
    parser.add_argument('--seed', type=Path, required=True)
    parser.add_argument('--broken-seed', type=Path, required=True)
    parser.add_argument('--out', type=Path, required=True)
    parser.add_argument('--fresh-result', type=Path, help='Reuse completed same-binary fresh-mode evidence and rerun only old-orphan recovery.')
    args = parser.parse_args()
    seed, broken, binary, out = args.seed.resolve(), args.broken_seed.resolve(), args.binary.resolve(), args.out.resolve()
    m.require(not out.exists(), 'output must be new')
    before_seed, before_broken = m.snapshot(seed), m.snapshot(broken)
    m.require(before_seed == m.read(seed.parent / 'legacy-seed-files.json') and before_broken == m.read(broken.parent / 'legacy-seed-files.json'), 'sealed old source changed')
    m.require(not (broken / 'indexes' / 'inscription-tx-locator' / 'head.json').exists(), 'old orphan fixture has an active locator head')
    settings = m.read(seed / 'settings.json')
    m.require(settings['network_disabled'] and settings['core_disabled'] and settings['core_mount_disabled']
              and not settings['lan_discovery'] and not settings['serve_data'] and not settings['serve_gateway_data'], 'seed isolation differs')
    out.mkdir(parents=True)
    runtime_dir = out / 'runtime'; runtime_dir.mkdir()
    copied_binary = runtime_dir / 'GatewayClient.exe'; shutil.copy2(binary, copied_binary)
    baseline_dir = seed.parent.parent / 'current-runtime' / 'bootstrap'
    shutil.copytree(baseline_dir, runtime_dir / 'bootstrap')
    (runtime_dir / 'portable.marker').write_bytes(b'')
    m.require(m.digest(binary) == m.digest(copied_binary), 'executable copy changed')
    hashes = {}
    with (baseline_dir / 'headers-mainnet.bin').open('rb') as stream:
        for height in (m.FIRST, m.LAST):
            stream.seek(height * 80); header = stream.read(80)
            value = hashlib.sha256(hashlib.sha256(header).digest()).digest()[::-1].hex()
            m.require((seed / 'indexes' / 'sources' / (value + '.block')).read_bytes()[:80] == header, 'genuine source changed')
            hashes[height] = value
    evidence = dict(kind='compiled-native-optional-ids', passed=False, binary_sha256=m.digest(binary), processes=[], modes={},
                    genuine_old_orphan=str(broken), limits=['Two authenticated real blocks; not full-chain coverage.'])
    if args.fresh_result:
        prior_path = args.fresh_result.resolve(); prior = m.read(prior_path)
        m.require(prior['binary_sha256'] == evidence['binary_sha256']
                  and all(prior['modes'].get(mode, {}).get('passed') for mode in ('lean', 'full')), 'fresh-mode evidence does not match')
        for mode in ('lean', 'full'):
            m.require(m.snapshot(prior_path.parent / mode / 'profile') == m.read(prior_path.parent / mode / 'final-files.json'), 'completed fresh-mode files changed')
        evidence['modes'] = prior['modes']
        evidence['fresh_result'] = dict(path=str(prior_path), sha256=m.digest(prior_path))
    live = None
    try:
        for mode in (() if args.fresh_result else ('lean', 'full')):
            area = out / mode; area.mkdir(); profile = area / 'profile'; profile.mkdir()
            # Only genuine headers/settings/raw inputs are copied into a fresh
            # native profile. No native heads or receipts are fabricated.
            shutil.copytree(seed / 'headers', profile / 'headers')
            shutil.copy2(seed / 'settings.json', profile / 'settings.json')
            shutil.copytree(seed / 'indexes' / 'sources', profile / 'indexes' / 'sources')
            item = evidence['modes'][mode] = {}
            live = m.Runtime(copied_binary, profile, area / 'initial.log', evidence['processes']); live.start(); item['headers'] = live.ready()
            item['first'] = run(live, mode, hashes, m.FIRST, True, 1)
            item['first_inventory'] = inventory(live, m.FIRST, mode); item['first_ids'] = related(profile, item['first_inventory'])
            sealed = m.snapshot(profile)
            item['reuse'] = run(live, mode, hashes, m.FIRST, True, 0)
            m.require(m.snapshot(profile) == sealed, 'reuse changed native files')
            live.stop(); live = None
            live = m.Runtime(copied_binary, profile, area / 'restart.log', evidence['processes']); live.start(); live.ready()
            m.require(inventory(live, m.FIRST, mode) == item['first_inventory'] and related(profile, item['first_inventory']) == item['first_ids'], 'reopen changed native output')
            item['restart_reuse'] = run(live, mode, hashes, m.FIRST, True, 0)
            m.require(m.snapshot(profile) == sealed, 'restart/reuse changed native files')
            item['continuation'] = run(live, mode, hashes, m.LAST, True, 1)
            item['final_inventory'] = inventory(live, m.LAST, mode); item['final_ids'] = related(profile, item['final_inventory'])
            live.stop(); live = None
            after = m.snapshot(profile)
            immutable = {p: h for p, h in sealed.items() if '/commits/' in p or '/pages/' in p}
            m.require(all(after.get(p) == h for p, h in immutable.items()), 'continuation changed immutable native history')
            item['immutable_files_preserved'] = len(immutable); item['passed'] = True
            m.write(area / 'first-files.json', sealed); m.write(area / 'final-files.json', after); m.write(out / 'result.json', evidence)
        area = out / 'old-orphan'; area.mkdir(); profile = area / 'profile'; shutil.copytree(broken, profile)
        item = evidence['old_orphan'] = {}
        live = m.Runtime(copied_binary, profile, area / 'diagnostic.log', evidence['processes']); live.start(); live.ready()
        m.require(m.snapshot(profile) == before_broken, 'reopen adopted or changed old orphan files')
        item['diagnostic'] = run(live, 'lean', hashes, m.LAST, True, 0, failure=True)
        m.require(m.snapshot(profile) == before_broken, 'repair refusal changed old native files')
        item['inventory_after_refusal'] = inventory(live, m.FIRST, 'lean')
        item['explicit_stop'] = live.api('/api/v1/index/run/control', dict(action='stop', id=item['diagnostic']['result']['id']))
        m.require(item['explicit_stop']['run']['state'] == 'cancelled', 'repair run did not stop')
        # Restart after the explicit Stop also proves its admission boundary is
        # durable before the user changes the optional-ID choice.
        live.stop(); live = None
        live = m.Runtime(copied_binary, profile, area / 'explicit-opt-out.log', evidence['processes']); live.start(); live.ready()
        m.require(m.snapshot(profile) == before_broken, 'stop/reopen changed old native files')
        item['explicit_ids_off_continuation'] = run(live, 'lean', hashes, m.LAST, False, 1)
        item['inventory_after_ids_off'] = inventory(live, m.LAST, 'lean')
        live.stop(); live = None
        after = m.snapshot(profile)
        orphan_files = {p: h for p, h in before_broken.items() if '/inscription-tx-locator/' in p}
        m.require({p: h for p, h in after.items() if '/inscription-tx-locator/' in p} == orphan_files, 'explicit opt-out adopted/rewrote old orphan')
        item['orphan_files_unchanged'] = len(orphan_files); item['passed'] = True
        m.require(m.snapshot(seed) == before_seed and m.snapshot(broken) == before_broken, 'original sealed seed changed')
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
        if live:
            live.stop()
        m.write(out / 'result.json', evidence)
    print(json.dumps(dict(passed=True, modes=list(evidence['modes']), old_orphan=evidence['old_orphan']['passed'], result=str(out / 'result.json'))))


if __name__ == '__main__':
    main()
