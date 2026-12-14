#!/usr/bin/env python3
"""Test a trusted compiled Table client in an isolated, generated portable ZIP.

python scripts/test-package-table-preview-restart.py --client build/review/field-index/new-GatewayClient.exe
Add --strict-assets to require all bundled examples and worker scripts to match
the current build exactly. Uses Node for the shipped Table worker calculations.
"""
import argparse
from hashlib import sha256
from http.client import HTTPConnection
import json
from pathlib import Path
import runpy
import subprocess
import tempfile
import time
import zipfile

HERE = Path(__file__).resolve().parent
PACK = runpy.run_path(str(HERE / "package-table-preview.py"))
LIFE = runpy.run_path(str(HERE / "test-table-index-restart.py"))
REVIEW = LIFE["REVIEW"]
RUNS = "/api/v1/table/calculations"
SOURCE = "/api/v1/table/bitcoin-fields"
FIELDS = ["header", "transactions", "inputs", "outputs", "value_sats", "script_pubkey"]
BLOCK_ONE = LIFE["ROWS"][1]["value"]
TX_ONE = "0e3e2357e806b6cdb1f70b54c3a3a17b6714ee1f0e68bebb44a74b1efd512098"
request = LIFE["request"]

# Exercise the exact worker assets served by this process. No JavaScript from
# exported recipes, user settings, remote origins or unrelated clients is used.
WORKER = """
'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs');
require('./table-expressions.js');
require('./table-state.js');
require('./table-scan.js');
const {request}=globalThis.GatewayTableScan;
const {recipe,revision,blocks}=JSON.parse(fs.readFileSync(0,'utf8'));
async function run(){
  const send=(action,args={})=>request({action:'scan:'+action,revision,...args});
  await send('start',{mode:'state',recipe,from:0,to:1});
  for(const row of blocks)await send('block',row);
  const result=await send('finish');
  assert.equal(result.head.height,1);
  assert.equal(result.tables.live,1);
  const page=await send('page',{table:'live'});
  assert.equal(page.rows[0].value_sats,'5000000000');
  if(fs.existsSync('./table-export.js')){
    require('./table-export.js');
    const {readPages,encode,coverage}=globalThis.GatewayTableExport;
    const meta={from:0,to:1,revision};
    assert.deepEqual(coverage({...meta,spans:[{from:0,to:0}]}),[{from:1,to:1}]);
    const rows=await readPages({page:(offset,limit)=>send('page',{table:'live',offset,limit})});
    assert.deepEqual(JSON.parse(await encode({format:'json',meta,rows}).text()),{metadata:meta,rows:page.rows});
    const csv=encode({format:'csv',meta,rows,columns:['value_sats']});
    assert.equal(await csv.text(),'value_sats\\r\\n5000000000\\r\\n');
  }
  process.stdout.write(Buffer.from(await send('snapshot')));
}
run().catch(err=>{console.error(err);process.exitCode=1});
"""


def sha(data):
    return sha256(data).hexdigest()


def packed(data):
    return json.dumps(data, ensure_ascii=False, separators=(",", ":")).encode()


def read_asset(port, name):
    conn = HTTPConnection("127.0.0.1", port, timeout=15)
    try:
        conn.request("GET", "/shell/" + name)
        response = conn.getresponse()
        assert response.status == 200, (name, response.status)
        data = response.read(1024 * 1024 + 1)
        assert 0 < len(data) <= 1024 * 1024
        return data
    finally:
        conn.close()


def load_assets(port, folder, preview, strict):
    folder.mkdir()
    scripts = ["table-expressions.js", "table-state.js", "table-scan.js"]
    if strict:
        scripts.append("table-export.js")
    for name in scripts:
        data = read_asset(port, name)
        if strict:
            assert data == (HERE.parent / "ui" / "shell" / name).read_bytes(), name
        with (folder / name).open("xb") as dest:
            dest.write(data)
    if strict:
        for category, names in (("state", PACK["STATE_EXAMPLES"]), ("match", PACK["MATCH_EXAMPLES"])):
            for key in names:
                path = f"examples/table-{category}-{key}.json"
                assert read_asset(port, path) == (preview / path).read_bytes(), path
        print("PASS the executable matches all reviewed JSON rules and worker sources")


def simulate(port, folder, recipe, revision):
    blocks = []
    for height in (0, 1):
        parts = {}
        for scope in ("header", "transactions", "inputs", "outputs"):
            path = f"{SOURCE}?revision={revision}&scope={scope}&height={height}"
            report = request(port, path)
            assert report["state"] == "ready" and report["revision"] == revision
            assert len(report["rows"]) == report["total"] == 1
            parts[scope] = report["rows"]
        blocks.append(dict(header=parts.pop("header")[0], selected=LIFE["ROWS"][height]["value"], parts=parts))
    payload = packed(dict(recipe=recipe, revision=revision, blocks=blocks))
    snapshot = subprocess.check_output(["node", "-e", WORKER], input=payload, cwd=folder, timeout=40,
                                      creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0))
    values = json.loads(snapshot)
    assert packed(values) == snapshot
    assert values["head"]["block_hash"] == BLOCK_ONE
    assert values["tables"]["live"][0]["txid"] == TX_ONE
    return values


def isolated_package(target, client):
    source = target / "source"
    source.mkdir()
    headers = source / "headers.bin"
    headers.write_bytes(LIFE["HEADERS"])
    samples = {}
    for i in (0, 1):
        raw = (HERE.parent / "experiment-b" / "fixtures" / f"{i}.raw").read_bytes()
        name = LIFE["ROWS"][i]["value"] + ".block"
        samples[name] = raw
        (source / name).write_bytes(raw)
    archive = target / "Private-Table.zip"
    inputs = client, headers, source, [0, 1], archive
    created = PACK["package"](*inputs)
    assert created == PACK["package"](*inputs, verify=True)
    with zipfile.ZipFile(archive) as z:
        for name in z.namelist():
            assert name.startswith(archive.stem + "/")
            path = (target / name).resolve()
            assert path.is_relative_to((target / archive.stem).resolve())
            path.parent.mkdir(parents=True, exist_ok=True)
            with path.open("xb") as f:
                f.write(z.read(name))
    return target / archive.stem, samples


def exercise(target, source, strict):
    folder, samples = isolated_package(target, source)
    profile = folder / PACK["DATA"]
    client = folder / "GatewayClient.exe"
    worker = target / "worker"
    assert (folder / "portable.marker").is_file()
    assert sha(client.read_bytes()) == sha(source.read_bytes())
    recipe = json.loads((folder / "examples/table-state-utxo.json").read_bytes())

    def port_number():
        info = json.loads((profile / "runtime.json").read_bytes())
        port = int(info["url"].rsplit(":", 1)[1])
        assert request(port, "/api/v1/runtime/ping")["pid"] == info["pid"]
        return port

    with LIFE["running"](client, profile):
        port = port_number()
        assert request(port, SOURCE)["state"] == "empty"
        assert request(port, RUNS)["runs"] == []
        load_assets(port, worker, folder, strict)
        gap = request(port, SOURCE, {"from": 0, "to": 2, "fields": FIELDS, "previous": ""})
        assert gap["state"] == "partial" and gap["gaps"] == [{"from": 2, "to": 2}], gap
        lookup = f"{SOURCE}?revision={gap['revision']}&txid={TX_ONE}&vout=0"
        assert request(port, lookup)["spend_status"] == "unknown"
    print("PASS fresh portable launch, paused peers, body gap at 2 and unknown spend status")

    with LIFE["running"](client, profile):
        port = port_number()
        assert request(port, SOURCE)["revision"] == gap["revision"]
        assert request(port, lookup)["spend_status"] == "unknown"
        saved = request(port, SOURCE, {"from": 0, "to": 1, "fields": FIELDS, "previous": gap["revision"]})
        revision = saved["revision"]
        assert saved["state"] == "ready" and saved["coverage"] == [{"from": 0, "to": 1}]
        lookup = f"{SOURCE}?revision={revision}&txid={TX_ONE}&vout=0"
        assert request(port, lookup)["spend_status"] == "unspent"
        values = simulate(port, worker, recipe, revision)
        definition = dict(format="gateway.table-run/1", runtime="table-scan/1", mode="state",
                          name=recipe["name"], recipe=recipe)
        body = {"from": 0, "to": 1, "previous": "", "block_hash": BLOCK_ONE,
                "source_revision": revision, "definition": definition, "values": values}
        run = request(port, RUNS, body)
        assert run["id"] == sha(packed(definition)) and run["values_hash"] == sha(packed(values)), run
        assert run["state"] == "ready" and run["source_revision"] == revision
        route = f"{RUNS}?id={run['id']}&revision={run['revision']}"
        assert request(port, route)["values"] == values
        request(port, RUNS, body, 409)
    print("PASS offline Bitcoin fields and worker-generated UTXO snapshot saved, stale writer rejected")

    # Remove only the two disposable body copies produced from these fixtures.
    bodies = profile / "indexes" / "sources"
    for name, raw in samples.items():
        path = bodies / name
        assert path.resolve().is_relative_to(target.resolve()) and path.read_bytes() == raw
        path.unlink()
    with LIFE["running"](client, profile):
        port = port_number()
        assert request(port, SOURCE)["revision"] == revision
        assert request(port, lookup)["spend_status"] == "unspent"
        assert request(port, RUNS)["runs"][0]["revision"] == run["revision"]
        restored = request(port, route)
        assert restored["state"] == "ready" and restored["values"] == values
        assert simulate(port, worker, recipe, revision) == values
        changed = request(port, SOURCE, {"from": 0, "to": 1, "fields": ["header"], "previous": revision})
        assert changed["revision"] != revision
        stale = request(port, route)
        assert stale["state"] == "stale" and "values" not in stale
        assert not list(bodies.glob("*.block"))
    print("PASS cold restart without bodies, exact replay and stale snapshot refusal after source replacement")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", required=True, type=Path)
    parser.add_argument("--strict-assets", action="store_true")
    args = parser.parse_args()
    client = args.client.resolve(strict=True)
    if not __debug__ or not client.is_relative_to(REVIEW.resolve()) or client.suffix.lower() != ".exe":
        parser.error("Use a trusted client in build/review and leave Python assertions enabled")
    start = time.monotonic()
    # Keep hash-named files under the Windows path limit even in nested checkouts.
    with tempfile.TemporaryDirectory(prefix="table-package-smoke-") as temporary:
        exercise(Path(temporary), client, args.strict_assets)
    print(f"PASS three private portable launches in {time.monotonic()-start:.2f} seconds")
