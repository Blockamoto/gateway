#!/usr/bin/env python3
"""Check native District + Lean IndexRun on an existing isolated mainnet preview.

Requires serve-flow-mainnet-preview.py's receipt, completed header validation,
the seeded authentic block 792435, and no existing District/Lean checkpoints.
An optional end height continues both producers across additional seeded blocks.
Does not synthesize profiles, sources, native heads, saved recipes or proof prefixes.
Only the bounded native cohort is started; Parcel requests are plan-only checks.
"""
import argparse
import hashlib
import json
from pathlib import Path
import time
from urllib.error import HTTPError
from urllib.parse import urlencode, urlparse
from urllib.request import Request, urlopen


HEIGHT = 792435
BLOCK_HASH = '000000000000000000035d4eee4c3b3864b503ed5c6b35a92de219529b34ca2c'
RAW_SHA256 = '7d43ce185049a994e0e5c1241b13823773a5d9da37679353c596465a472594fa'
DISTRICT = 'bitmap-districts-standard-v1'
PARCEL = 'bitmap-parcels-standard-v1-replay-v4'
LEGACY_PARCEL = 'bitmap-parcels-standard-v1-replay'


def require(condition, message, detail=None):
    if not condition:
        raise RuntimeError(message + ('' if detail is None else ': ' + json.dumps(detail)))


def sha256_file(path):
    digest = hashlib.sha256()
    with path.open('rb') as source:
        for part in iter(lambda: source.read(1024 * 1024), b''):
            digest.update(part)
    return digest.hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--preview-run', type=Path, required=True)
    parser.add_argument('--out', type=Path, required=True)
    parser.add_argument('--end-height', type=int, default=HEIGHT,
                        help='last seeded mainnet height for optional native range continuation')
    args = parser.parse_args()
    if args.end_height < HEIGHT:
        parser.error('--end-height must be at least 792435')
    root, out = args.preview_run.resolve(), args.out.resolve()
    if out.exists():
        parser.error('--out must be a new evidence directory')
    receipt = json.loads((root / 'preview.json').read_text(encoding='utf-8'))
    profile = Path(receipt['profile']).resolve()
    runtime_dir = Path(receipt['runtime']).resolve()
    require(profile == root / 'profile' and runtime_dir == root / 'runtime',
            'preview receipt does not identify the isolated mainnet profile')
    require(not out.is_relative_to(profile) and not out.is_relative_to(runtime_dir),
            'evidence output must be outside the runtime and native profile')
    runtime = json.loads((profile / 'runtime.json').read_text(encoding='utf-8-sig'))
    address = urlparse(runtime['url'])
    require(address.scheme == 'http' and address.hostname == '127.0.0.1'
            and address.port and not address.username and not address.password
            and runtime['url'] == receipt['url'] and runtime['pid'] == receipt['pid'],
            'runtime does not match the isolated preview receipt')
    require(sha256_file(runtime_dir / 'GatewayClient.exe') == receipt['executable_sha256'],
            'running preview executable differs from its receipt')
    manifest = json.loads((runtime_dir / 'artifact-manifest.json').read_text(encoding='utf-8'))
    require(manifest['files']['GatewayClient.exe'] == receipt['executable_sha256'],
            'executable is not the packaged preview')
    source = profile / 'indexes' / 'sources' / (BLOCK_HASH + '.block')
    require(source.is_file() and source.stat().st_size == 1834669
            and sha256_file(source) == RAW_SHA256, 'authentic seeded block 792435 is required')
    out.mkdir(parents=True)
    evidence = dict(
        kind='bounded-native-mainnet-public-index-run', passed=False,
        profile=str(profile), executable_sha256=receipt['executable_sha256'],
        source_revision=manifest.get('source_revision'), source_dirty=manifest.get('source_dirty'),
        fixture=dict(height=HEIGHT, block_hash=BLOCK_HASH, bytes=1834669, sha256=RAW_SHA256),
        expected=dict(native_district_winners=1, native_district_candidates=1,
                      native_lean_occurrences=877, transaction_count=3139),
        count_note='The earlier custom District flow has two state entries: one winner and '
                   'one candidate for 0.bitmap. This is one native winner, not two. '
                   'All expected counts above describe block 792435 only, not the optional range.',
        requested_range=dict(first_height=HEIGHT, end_height=args.end_height,
                             block_count=args.end_height-HEIGHT+1),
        limits=['One bounded authentic native range starting at the actual District origin; no synthetic heights.',
                'No production Parcel proof prefix or positive native Parcel coverage is created.',
                'Selected header and raw integrity checks do not establish complete Bitcoin consensus.',
                'Bounded range timing is not a full-chain throughput measurement.',
                'Legacy V3 checks cover catalogue refusal and an empty read-only view; '
                'saved V3 receipt compatibility has separate Go evidence.'],
        runs=[], range_runs=[], refusals=[])
    owned_run = None

    def api(path, data=None, allowed=(200,)):
        request = Request(runtime['url'] + path,
                          data=None if data is None else json.dumps(data, separators=(',', ':')).encode(),
                          headers={'Content-Type': 'application/json', 'X-Gateway-Token': runtime['token']})
        try:
            with urlopen(request, timeout=60) as response:
                code, value = response.status, json.load(response)
        except HTTPError as error:
            code = error.code
            value = json.loads(error.read().decode('utf-8'))
        require(code in allowed, 'unexpected API response: ' + path, dict(status=code, response=value))
        return code, value

    def get(path):
        return api(path)[1]

    def bitmap_view(instance):
        return get('/api/v1/bitmap/view?' + urlencode(dict(instance=instance, limit=100)))

    def lean_view(height=HEIGHT):
        return get('/api/v1/index/query?' + urlencode(dict(index='inscriptions', height=height, limit=1000)))

    def run_native(request, wanted):
        nonlocal owned_run
        _, plan = api('/api/v1/index/run/plan', request)
        require(plan['ready'] and not plan.get('requires_genesis', False),
                'bounded native cohort is not admitted', plan)
        require(plan['target_height'] == request['out'] and plan['target_hash'] == request['out_hash'],
                'plan target changed', plan)
        started = time.monotonic()
        _, start = api('/api/v1/index/run/start', dict(request=request, plan_id=plan['plan_id']))
        owned_run = start['run']['id']
        timeout = max(300, wanted * 30)
        deadline = started + timeout
        while time.monotonic() < deadline:
            result = get('/api/v1/index/run')['run']
            require(result['id'] == owned_run, 'native test run was replaced', result)
            if result['state'] not in ('running', 'preparing', 'stopping', 'pausing'):
                require(result['state'] == 'complete', 'native run did not complete', result)
                break
            time.sleep(.2)
        else:
            raise TimeoutError('bounded native run exceeded ' + str(timeout) + ' seconds')
        counts = result['counts']
        require(counts['source_reads'] == wanted and counts.get('ordered_source_verifications', 0) == wanted
                and counts['inscription_extractions'] == 0,
                'native source sharing/reuse or no-host-parser contract changed', counts)
        return dict(elapsed_seconds=time.monotonic()-started, plan=plan, result=result)

    def range_outputs(end_hash):
        district, lean = bitmap_view(DISTRICT), lean_view(args.end_height)
        require(district['state'] == 'ready' and district['complete_scope'],
                'native District range is not complete', district)
        for name, checkpoint in [('District', district['snapshot']), ('Lean', lean['checkpoint'])]:
            require(checkpoint is not None and checkpoint['height'] == args.end_height
                    and checkpoint['block_hash'] == end_hash,
                    name + ' checkpoint is not the requested range endpoint', checkpoint)
        require(lean['chain_state'] == 'selected_chain' and lean['inventory_complete']
                and lean['known'] and lean['scanned'] and lean['total_known']
                and lean['transaction_count_known'] and lean['known_occurrences'] == lean['total'],
                'native Lean endpoint inventory is incomplete', lean)
        require(len(lean['rows']) == 1 and lean['rows'][0]['mode'] == 'lean'
                and lean['rows'][0]['inventory_complete'],
                'native endpoint retention mode or inventory authority differs', lean['rows'])
        return dict(district=district, inscriptions=lean)

    def no_parcel_heads():
        views = {}
        for instance in (PARCEL, LEGACY_PARCEL):
            view = bitmap_view(instance)
            require(view['instance'] == instance and view['state'] == 'not_built'
                    and view['snapshot'] is None, 'Parcel unexpectedly has published coverage', view)
            head = profile / 'indexes' / 'bitmap-development-v1' / instance / 'head.json'
            require(not head.exists(), 'Parcel head unexpectedly exists: ' + instance)
            views[instance] = view
        return views

    def native_outputs():
        district, lean = bitmap_view(DISTRICT), lean_view()
        require(district['state'] == 'ready' and district['complete_scope'],
                'native District is not complete', district)
        snapshot = district['snapshot']
        require(snapshot['height'] == HEIGHT and snapshot['block_hash'] == BLOCK_HASH,
                'District checkpoint is not the requested authentic block', snapshot)
        require(district['result']['winner_count'] == 1 and district['result']['candidate_count'] == 1,
                'native District counts differ from the pinned real fixture', district['result'])
        require(len(district['candidates']) == 1 and not district['has_more']
                and district['candidates'][0]['blocator'] == '953i0.792435'
                and district['candidates'][0]['selection'] == 'selected',
                'native District winner coordinates changed', district['candidates'])
        require(lean['chain_state'] == 'selected_chain' and lean['inventory_complete']
                and lean['known'] and lean['scanned'] and lean['total_known']
                and lean['total'] == 877 and lean['known_occurrences'] == 877
                and not lean['truncated'] and lean['transaction_count_known']
                and lean['transaction_count'] == 3139, 'native Lean inventory is incomplete', lean)
        require(len(lean['rows']) == 1 and lean['rows'][0]['mode'] == 'lean'
                and len(lean['rows'][0]['inscriptions']) == 877
                and len(set(lean['rows'][0]['inscriptions'])) == 877
                and '953i0.792435' in lean['rows'][0]['inscriptions'],
                'native Lean coordinates or retention mode differ', lean['rows'])
        require(lean['checkpoint']['height'] == HEIGHT and lean['checkpoint']['block_hash'] == BLOCK_HASH,
                'Lean checkpoint differs from shared native source', lean['checkpoint'])
        return dict(district=district, inscriptions=lean)

    try:
        require(get('/api/v1/runtime/ping')['pid'] == receipt['pid'], 'preview PID changed')
        status = get('/api/v1/status')
        require(status['header_bootstrap_state'] == 'ready' and status['header_height'] >= args.end_height,
                'Gateway has not completed selected header validation', status)
        evidence['header_status'] = status
        end_hash = BLOCK_HASH
        if args.end_height > HEIGHT:
            seeded = {row['block_hash']: row for row in receipt['seeded_blocks']}
            range_sources = []
            # These are the runtime's already validated selected headers. The
            # native run still independently owns and verifies every raw body.
            with (profile / 'headers' / 'headers.bin').open('rb') as headers:
                for height in range(HEIGHT, args.end_height + 1):
                    headers.seek(height * 80)
                    header = headers.read(80)
                    require(len(header) == 80, 'selected header is missing at ' + str(height))
                    block_hash = hashlib.sha256(hashlib.sha256(header).digest()).digest()[::-1].hex()
                    raw_path = profile / 'indexes' / 'sources' / (block_hash + '.block')
                    require(block_hash in seeded and raw_path.is_file(),
                            'range body was not seeded at ' + str(height))
                    raw = raw_path.read_bytes()
                    raw_sha = hashlib.sha256(raw).hexdigest()
                    require(len(raw) > 80 and raw[:80] == header
                            and raw_sha == seeded[block_hash]['sha256']
                            and len(raw) == seeded[block_hash]['bytes'],
                            'seeded body differs from receipt or selected header at ' + str(height))
                    require(height != HEIGHT or block_hash == BLOCK_HASH,
                            'selected range does not start at the pinned authentic block')
                    range_sources.append(dict(height=height, block_hash=block_hash,
                                              bytes=len(raw), sha256=raw_sha))
            evidence['range_sources'] = range_sources
            end_hash = range_sources[-1]['block_hash']
        initial = get('/api/v1/index/run')
        require(not initial.get('run') or initial['run']['state'] in
                ('complete', 'complete_with_errors', 'paused', 'failed', 'cancelled'),
                'another run is active; use an idle isolated preview', initial)
        require(bitmap_view(DISTRICT)['snapshot'] is None and not lean_view()['scanned'],
                'first-run shared acquisition requires empty native District/Lean stores')
        evidence['parcel_views_before'] = no_parcel_heads()

        definitions = {}
        for instance in (DISTRICT, 'inscriptions', PARCEL, LEGACY_PARCEL):
            definition = get('/api/v1/index/rules?' + urlencode(dict(index=instance)))
            require(definition['id'] == instance, 'catalogue returned a different identity')
            if instance != LEGACY_PARCEL:
                require(definition['buildable'] and not definition.get('locked', False),
                        'current native writer unavailable', instance)
                executable = definition.get('executable_recipe', {})
                require(executable.get('source') == 'bitcoin.events'
                        and executable.get('execution_profile') == 'gateway-ordered-streaming-v2',
                        'native catalogue is not bound to the active Bitcoin-byte producer', instance)
            else:
                require(not definition['buildable'] and definition.get('classification') == 'legacy',
                        'old V3 is not preserved as a non-buildable legacy definition', definition)
            definitions[instance] = {key: definition.get(key) for key in
                ('id', 'buildable', 'locked', 'classification', 'start_height', 'arbitrary_start',
                 'rule_hash', 'profile_hash', 'executable_recipe_hash', 'executable_equivalence')}
        require(definitions['inscriptions']['arbitrary_start'], 'Lean unexpectedly requires a genesis prefix')
        require(definitions[DISTRICT]['start_height'] == HEIGHT
                and definitions[PARCEL]['profile_hash'] != definitions[LEGACY_PARCEL]['profile_hash'],
                'native origin or versioned Parcel profile boundary changed')
        evidence['definitions'] = definitions

        request = dict(**{'in': HEIGHT}, out=HEIGHT, in_hash=BLOCK_HASH, out_hash=BLOCK_HASH,
                       consumers=[dict(index=DISTRICT, armed=True),
                                  dict(index='inscriptions', armed=True, mode='lean', conventional_ids=False)])
        commitments = None
        for reused in (False, True):
            run = run_native(request, 0 if reused else 1)
            outputs = native_outputs()
            current = {key: value['snapshot' if key == 'district' else 'checkpoint']['commitment']
                       for key, value in outputs.items()}
            require(not reused or current == commitments, 'reuse changed native commitments', current)
            commitments = current
            evidence['runs'].append(dict(scope='first_block', height=HEIGHT, reused=reused,
                                         commitments=current, **run))
            (out / ('native-reuse.json' if reused else 'native-first.json')).write_text(
                json.dumps(outputs, indent=2) + '\n', encoding='utf-8')

        if args.end_height > HEIGHT:
            range_request = dict(request, out=args.end_height, out_hash=end_hash)
            range_commitments = None
            for reused in (False, True):
                wanted = 0 if reused else args.end_height - HEIGHT
                run = run_native(range_request, wanted)
                outputs = range_outputs(end_hash)
                current = {key: value['snapshot' if key == 'district' else 'checkpoint']['commitment']
                           for key, value in outputs.items()}
                require(not reused or current == range_commitments,
                        'range reuse changed native commitments', current)
                range_commitments = current
                evidence['range_runs'].append(dict(
                    scope='range', first_height=HEIGHT, end_height=args.end_height,
                    reused=reused, expected_new_source_blocks=wanted, commitments=current, **run))
                (out / ('native-range-reuse.json' if reused else 'native-range-first.json')).write_text(
                    json.dumps(outputs, indent=2) + '\n', encoding='utf-8')

        # All normal dependencies are named, but this deliberately bounded In
        # cannot claim the absent genesis proof prefix. Never Start this plan.
        parcel_request = dict(**{'in': HEIGHT}, out=HEIGHT,
                              consumers=[dict(index=DISTRICT, armed=True), dict(index='blocks', armed=True),
                                         dict(index=PARCEL, armed=True, parcel_evidence_route='retained-raw')])
        _, refused = api('/api/v1/index/run/plan', parcel_request)
        require(not refused['ready'] and refused.get('requires_genesis'),
                'bounded native Parcel request bypassed its genesis proof prefix', refused)
        parcel_progress = next(c for c in refused['consumers'] if c['index'] == PARCEL)
        require(any('block zero' in note for note in refused['notes'])
                and 'coverage gaps from genesis' in parcel_progress['reason'],
                'Parcel refusal does not establish the intended missing-prefix boundary', refused)
        evidence['refusals'].append(dict(kind='current_v4_missing_prefix', request=parcel_request, plan=refused))
        old_request = dict(**{'in': HEIGHT}, out=HEIGHT, consumers=[dict(index=LEGACY_PARCEL, armed=True)])
        code, old_refusal = api('/api/v1/index/run/plan', old_request, allowed=(400, 409))
        require(bool(old_refusal.get('error')), 'legacy V3 plan was not refused', old_refusal)
        evidence['refusals'].append(dict(kind='legacy_v3_execution', status=code, response=old_refusal))
        evidence['parcel_views_after'] = no_parcel_heads()
        require(get('/api/v1/index/run')['run']['id'] == owned_run,
                'plan-only refusal changed the completed native run')
        evidence['passed'] = True
    except Exception as error:
        evidence['error'] = str(error)
        if owned_run:
            try:
                current = get('/api/v1/index/run').get('run')
                if current and current['id'] == owned_run and current['state'] in ('running', 'preparing', 'waiting'):
                    evidence['pause_on_failure'] = api('/api/v1/index/run/control',
                                                       dict(id=owned_run, action='pause'))[1]
            except Exception as pause_error:
                evidence['pause_error'] = str(pause_error)
        raise
    finally:
        (out / 'result.json').write_text(json.dumps(evidence, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(dict(passed=True, result=str(out / 'result.json'), end_height=args.end_height,
                          first_block=dict(height=HEIGHT, native_district_winners=1,
                                           native_district_candidates=1, native_lean_occurrences=877))))


if __name__ == '__main__':
    main()
