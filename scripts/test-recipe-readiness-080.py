#!/usr/bin/env python3
"""Time identical public recipe operations on a disposable real-data seed copy."""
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
HEIGHT = 792436
FIXTURES = [('core', 'core/bitcoin-input-state'), ('inventory', 'protocols/ord-inventory-from-bitcoin')]


def identity(view):
    return {key: view[key] for key in ('recipe', 'recipe_json', 'json_sha256', 'semantic_hash', 'revision', 'validated', 'runnable')}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--binary', type=Path, required=True)
    parser.add_argument('--seed', type=Path, required=True)
    parser.add_argument('--out', type=Path, required=True)
    parser.add_argument('--compare', type=Path)
    args = parser.parse_args()
    out, seed, binary = args.out.resolve(), args.seed.resolve(), args.binary.resolve()
    m.require(not out.exists(), 'output must be new')
    sealed = m.snapshot(seed)
    m.require(sealed == m.read(seed.parent / 'legacy-seed-files.json'), 'old native seed changed')
    settings = m.read(seed / 'settings.json')
    m.require(settings['network_disabled'] and settings['core_disabled'] and settings['core_mount_disabled']
              and not settings['lan_discovery'] and not settings['serve_data'] and not settings['serve_gateway_data'], 'seed is not isolated')
    baseline_dir = seed.parent.parent / 'current-runtime' / 'bootstrap'
    baseline = baseline_dir / 'headers-mainnet.bin'
    with baseline.open('rb') as stream:
        stream.seek(HEIGHT * 80)
        header = stream.read(80)
    block_hash = hashlib.sha256(hashlib.sha256(header).digest()).digest()[::-1].hex()
    body = seed / 'indexes' / 'sources' / (block_hash + '.block')
    m.require(body.read_bytes()[:80] == header, 'real raw body/header mismatch')
    out.mkdir(parents=True)
    runtime_dir, profile = out / 'runtime', out / 'profile'
    runtime_dir.mkdir()
    copied_binary = runtime_dir / 'GatewayClient.exe'
    shutil.copy2(binary, copied_binary)
    shutil.copytree(baseline_dir, runtime_dir / 'bootstrap')
    (runtime_dir / 'portable.marker').write_bytes(b'')
    shutil.copytree(seed, profile)
    m.require(m.digest(binary) == m.digest(copied_binary), 'binary copy changed')
    m.require(m.snapshot(profile) == sealed, 'seed copy changed')
    (out / 'definitions').mkdir()
    evidence = dict(kind='compiled-public-recipe-readiness', passed=False, binary=str(binary), binary_sha256=m.digest(binary),
                    seed=str(seed), seed_native_files=sealed, height=HEIGHT, block_hash=block_hash,
                    raw_sha256=m.digest(body), processes=[], timings=[], recipes={}, runs=[], outputs={},
                    limits=['One genuine block and two fixed custom recipes; timings are observations, not throughput guarantees.',
                            'The sealed native seed remains unchanged; this is custom recipe execution, not additional native coverage.'])
    live = None

    def timed(name, path, body=None):
        start = time.perf_counter()
        value = live.api(path, body)
        evidence['timings'].append(dict(operation=name, seconds=time.perf_counter() - start))
        return value

    def check_native():
        m.require(m.snapshot(profile) == sealed and m.snapshot(seed) == sealed, 'custom operation changed seeded native files')

    def execute(label, reads):
        request = dict(**{'in': HEIGHT}, out=HEIGHT, in_hash=block_hash, out_hash=block_hash,
                       consumers=[dict(index=item['recipe']['id'], armed=True) for item in evidence['recipes'].values()])
        plan = timed('plan:' + label, '/api/v1/index/run/plan', request)
        m.require(plan['ready'] and not plan.get('requires_genesis'), 'custom plan not ready')
        started = time.perf_counter()
        run_start = timed('start:' + label, '/api/v1/index/run/start', dict(request=request, plan_id=plan['plan_id']))
        while time.perf_counter() - started < 600:
            result = live.api('/api/v1/index/run')['run']
            m.require(result['id'] == run_start['run']['id'], 'owned run replaced')
            if result['state'] not in ('running', 'preparing', 'stopping', 'pausing'):
                break
            time.sleep(.1)
        elapsed = time.perf_counter() - started
        evidence['timings'].append(dict(operation='run:' + label, seconds=elapsed))
        evidence['runs'].append(dict(label=label, request=request, plan=plan, result=result, elapsed_seconds=elapsed))
        m.require(result['state'] == 'complete' and result['counts']['source_reads'] == reads, 'custom execution/source reuse failed')
        m.require(result['counts']['inscription_extractions'] == 0, 'custom execution used native extraction')
        outputs = {}
        for name, saved in evidence['recipes'].items():
            params = dict(id=saved['recipe']['id'], revision=saved['revision'], semantic_hash=saved['semantic_hash'], height=HEIGHT, limit=1000)
            pages = []
            page_dir = out / 'outputs' / label / name
            page_dir.mkdir(parents=True)
            output_started = time.perf_counter()
            while len(pages) < 1000:
                output = timed('output:' + name + ':' + label + ':page' + str(len(pages)), '/api/v1/index/recipes/output?' + urlencode(params))
                m.require(output['state'] == 'covered', 'custom output not covered')
                canonical = json.dumps(output, sort_keys=True, separators=(',', ':')).encode()
                (page_dir / (str(len(pages)) + '.json')).write_bytes(canonical + b'\n')
                pages.append(dict(sha256=hashlib.sha256(canonical).hexdigest(), rows=len(output['rows']),
                                  next_offset=output.get('next_offset'), next_cursor=output.get('next_cursor'), unit=output.get('unit')))
                if 'next_offset' in output:
                    m.require(output['next_offset'] > params.get('offset', 0), 'output offset did not advance')
                    params.update(offset=output['next_offset'], unit=output['unit'])
                elif output.get('next_cursor'):
                    m.require(output['next_cursor'] != params.get('cursor'), 'output cursor did not advance')
                    params.update(cursor=output['next_cursor'], unit=output['unit'])
                else:
                    break
            else:
                raise AssertionError('output exceeded bounded pagination budget')
            evidence['timings'].append(dict(operation='output:' + name + ':' + label, seconds=time.perf_counter() - output_started))
            outputs[name] = dict(pages=pages, rows=sum(page['rows'] for page in pages))
        if evidence['outputs']:
            m.require(outputs == evidence['outputs']['initial'], 'reuse/restart output differs')
        evidence['outputs'][label] = outputs
        check_native()
        m.write(out / 'result.json', evidence)

    try:
        live = m.Runtime(copied_binary, profile, out / 'initial.log', evidence['processes'])
        started = time.perf_counter(); live.start(); evidence['initial_header_status'] = live.ready()
        evidence['timings'].append(dict(operation='startup:initial', seconds=time.perf_counter() - started))
        for name, fixture in FIXTURES:
            definition = m.read(Path(__file__).resolve().parent.parent / 'recipes' / (fixture + '.json'))
            definition['gateway']['recipe'].update(id='qa-readiness-080-' + name, name='qa-readiness-080-' + name, origin=HEIGHT)
            m.write(out / 'definitions' / (name + '.json'), definition)
            validated = timed('validate:' + name, '/api/v1/index/recipes/validate', dict(recipe=definition))
            m.require(validated['validated'], 'recipe did not validate')
            saved = timed('save:' + name, '/api/v1/index/recipes', dict(recipe=definition))
            m.require(saved['runnable'] and saved['semantic_hash'] == validated['semantic_hash']
                      and saved['json_sha256'] == validated['json_sha256']
                      and saved['json_sha256'] == hashlib.sha256(saved['recipe_json'].encode()).hexdigest(), 'saved identity differs')
            evidence['recipes'][name] = identity(saved)
            for number in range(1, 4):
                value = timed('read:' + name + ':' + str(number), '/api/v1/index/recipes?' + urlencode(dict(id=saved['recipe']['id'], revision=saved['revision'])))
                m.require(identity(value) == identity(saved), 'warm read changed exact recipe identity')
            check_native()
            m.write(out / 'result.json', evidence)
        execute('initial', 1)
        execute('reuse', 0)
        live.stop(); live = None
        check_native()
        live = m.Runtime(copied_binary, profile, out / 'restart.log', evidence['processes'])
        started = time.perf_counter(); live.start(); evidence['restart_header_status'] = live.ready()
        evidence['timings'].append(dict(operation='startup:restart', seconds=time.perf_counter() - started))
        for name, saved in evidence['recipes'].items():
            value = timed('read:' + name + ':restart', '/api/v1/index/recipes?' + urlencode(dict(id=saved['recipe']['id'], revision=saved['revision'])))
            m.require(identity(value) == saved, 'restart changed exact recipe identity')
        execute('restart-reuse', 0)
        live.stop(); live = None
        check_native()
        if args.compare:
            previous = m.read(args.compare.resolve())
            m.require(previous['passed'] and previous['seed_native_files'] == sealed
                      and previous['recipes'] == evidence['recipes'] and previous['outputs'] == evidence['outputs'],
                      'before/after exact identity or output comparison failed')
            before = {v['operation']: v['seconds'] for v in previous['timings']}
            evidence['comparison'] = dict(previous=str(args.compare.resolve()), exact_recipe_identity=True, exact_outputs=True,
                    timings=[dict(operation=v['operation'], before_seconds=before[v['operation']], after_seconds=v['seconds'],
                                  before_over_after=before[v['operation']] / v['seconds']) for v in evidence['timings']])
        evidence['passed'] = True
    except BaseException as error:
        evidence['error'] = str(error)
        raise
    finally:
        if live:
            live.stop()
        m.write(out / 'result.json', evidence)
    print(json.dumps(dict(passed=True, binary_sha256=evidence['binary_sha256'], timings=evidence['timings'], result=str(out / 'result.json'))))


if __name__ == '__main__':
    main()
