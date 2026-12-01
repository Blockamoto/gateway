#!/usr/bin/env python3
"""Exercise an existing isolated mainnet preview through its public API.

Requires serve-flow-mainnet-preview.py's receipt and matching live PID. Saves
bounded custom flows only; this does not manufacture native/full-chain coverage.
"""
import argparse
import hashlib
import json
from pathlib import Path
import time
from urllib.parse import urlencode, urlparse
from urllib.error import HTTPError
from urllib.request import Request, urlopen


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--preview-run', type=Path, required=True)
    parser.add_argument('--out', type=Path, required=True)
    parser.add_argument('--height', type=int, required=True)
    parser.add_argument('--end-height', type=int)
    parser.add_argument('--protocols', action='store_true')
    parser.add_argument('--recipe', action='append', choices=[
        'core/bitcoin-input-state', 'protocols/ord-reveals-from-bitcoin',
        'protocols/ord-properties-from-bitcoin', 'protocols/ord-metadata-from-bitcoin',
        'protocols/bitmap-districts-from-bitcoin', 'protocols/bitmap-parcel-claims-from-bitcoin',
        'protocols/ord-inventory-from-bitcoin', 'protocols/bitmap-districts-from-bitcoin-v2',
        'protocols/bitmap-parcels-from-bitcoin-v4-retained-raw',
        'protocols/bitmap-parcels-from-bitcoin-v4-tx-locators',
        'protocols/bitmap-parcels-from-bitcoin-v4-txio-links'])
    args = parser.parse_args()
    root, out = args.preview_run.resolve(), args.out.resolve()
    if out.exists():
        parser.error('--out must be new')
    receipt = json.loads((root / 'preview.json').read_text(encoding='utf-8'))
    runtime = json.loads((root / 'profile/runtime.json').read_text(encoding='utf-8-sig'))
    if runtime['pid'] != receipt['pid'] or urlparse(runtime['url']).hostname != '127.0.0.1':
        parser.error('runtime does not match the isolated preview receipt')
    out.mkdir(parents=True)

    def api(path, data=None):
        request = Request(runtime['url'] + path,
                          data=None if data is None else json.dumps(data, separators=(',', ':')).encode(),
                          headers={'Content-Type': 'application/json',
                                   'X-Gateway-Token': runtime['token']})
        try:
            with urlopen(request, timeout=30) as response:
                return json.load(response)
        except HTTPError as error:
            raise RuntimeError(str(error.code) + ' ' + path + ': ' + error.read().decode('utf-8', errors='replace')) from error

    assert api('/api/v1/runtime/ping')['pid'] == receipt['pid']
    status = api('/api/v1/status')
    assert status['header_bootstrap_state'] == 'ready', status
    end = args.height if args.end_height is None else args.end_height
    assert status['header_height'] >= end >= args.height >= 0, status
    files = ['core/bitcoin-input-state']
    if args.protocols:
        files += ['protocols/' + name + '-from-bitcoin' for name in (
            'ord-reveals', 'ord-properties', 'ord-metadata',
            'bitmap-districts', 'bitmap-parcel-claims')]
    if args.recipe:
        files = list(dict.fromkeys(args.recipe))
    saved = []
    evidence = dict(kind='bounded-mainnet-public-api', passed=False,
                    profile=receipt['profile'], executable_sha256=receipt['executable_sha256'],
                    height=args.height, end_height=end, header_status=status, native_coverage=False,
                    full_chain_index_validation=False, runs=[], outputs=[])
    try:
        for name in files:
            definition = json.loads((Path(receipt['runtime']) / 'recipes' / (name + '.json')).read_text(encoding='utf-8'))
            key = 'qa-mn-' + str(args.height) + '-' + hashlib.sha256(str(out).encode()).hexdigest()[:6] + '-' + name.split('/')[-1]
            definition['gateway']['recipe'].update(id=key, name=key, origin=args.height)
            validated = api('/api/v1/index/recipes/validate', dict(recipe=definition))
            assert validated['validated'], validated
            item = api('/api/v1/index/recipes', dict(recipe=definition))
            assert item['runnable'] and item['semantic_hash'] == validated['semantic_hash'], item
            assert item['json_sha256'] == validated['json_sha256'] == hashlib.sha256(item['recipe_json'].encode()).hexdigest()
            saved.append(item)
        for reused in (False, True):
            request = dict(**{'in': args.height}, out=end,
                           consumers=[dict(index=item['recipe']['id'], armed=True) for item in saved])
            plan = api('/api/v1/index/run/plan', request)
            assert plan['ready'] and not plan.get('requires_genesis'), plan
            started = time.monotonic()
            api('/api/v1/index/run/start', dict(request=request, plan_id=plan['plan_id']))
            deadline = time.monotonic() + max(300, (end - args.height + 1) * 90)
            while time.monotonic() < deadline:
                result = api('/api/v1/index/run')['run']
                if result['state'] not in ('running', 'preparing', 'stopping'):
                    evidence['runs'].append(dict(reused=reused, elapsed_seconds=time.monotonic()-started, result=result))
                    assert result['state'] == 'complete', result
                    counts = result['counts']
                    assert counts['source_reads'] == (0 if reused else end - args.height + 1), counts
                    assert counts['inscription_extractions'] == 0, counts
                    if not reused:
                        assert counts['ordered_source_verifications'] == end - args.height + 1, counts
                    break
                time.sleep(.2)
            else:
                raise TimeoutError('bounded flow run exceeded its explicit deadline')
        for item in saved:
            params = dict(id=item['recipe']['id'], revision=item['revision'],
                          semantic_hash=item['semantic_hash'], height=end, limit=1000)
            output = api('/api/v1/index/recipes/output?' + urlencode(params))
            assert output['state'] == 'covered', output
            (out / (item['recipe']['id'] + '.json')).write_text(json.dumps(output, indent=2)+'\n', encoding='utf-8')
            evidence['outputs'].append(dict(id=item['recipe']['id'], revision=item['revision'],
                                           semantic_hash=item['semantic_hash'], json_sha256=item['json_sha256'],
                                           row_count=output.get('row_count'), state_entry_count=output.get('state_entry_count')))
        evidence['passed'] = True
    finally:
        (out / 'result.json').write_text(json.dumps(evidence, indent=2)+'\n', encoding='utf-8')
    print(json.dumps(dict(passed=True, height=args.height, end_height=end, recipes=len(saved), result=str(out / 'result.json'))))


if __name__ == '__main__':
    main()
