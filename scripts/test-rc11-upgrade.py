#!/usr/bin/env python3
"""Cross-version rehearsal using two fresh offline clients and the public sample only."""
import argparse
import contextlib
import hashlib
import json
from pathlib import Path
import runpy
import shutil
import tempfile
import time

from table_sample import materialize, blocks, FIXTURE

LIFE = runpy.run_path(str(Path(__file__).with_name("test-table-index-restart.py")))
HEADS = [name for name, _ in blocks(FIXTURE.read_bytes())]
FUND = "0437cd7f8525ceed2324359c2d0ba26006d92d856a9c20fa0241106ee5a597c9"
PAY = "f4184fc596403b9d638783cf57adfe4c75c605f6356fbc91338530e9831e9e16"
COINS = "state.utxo"
LOOKUPS = tuple("locators." + name for name in ("transactions", "inputs", "outputs", "spenders"))
ALL = LOOKUPS + (COINS,)
RUN, RAW, POS, UTXO = "table/field-run", "table/raw-track", "table/locators", "table/utxo"


@contextlib.contextmanager
def session(folder):
    data = folder / "Gateway Data"
    with LIFE["running"](folder / "GatewayClient.exe", data):
        runtime = json.loads((data / "runtime.json").read_text(encoding="utf-8"))
        port = int(runtime["url"].rsplit(":", 1)[1])
        yield lambda name, body=None: LIFE["request"](port, "/api/v1/" + name, body)


def install(root, source, version):
    folder = root / version
    data = folder / "Gateway Data"
    data.mkdir(parents=True)
    shutil.copy2(source, folder / "GatewayClient.exe")
    (folder / "portable.marker").touch()
    (data / "settings.json").write_text(json.dumps(LIFE["OFFLINE"]), encoding="utf-8")
    (data / f"gateway-profile-{version}.json").write_text(json.dumps(
        dict(format="gateway.profile/" + version, network="mainnet", storage=7 if version == "rc11" else 5), separators=(",", ":")) + "\n", encoding="utf-8", newline="\n")
    return folder, data


def poll(task):
    limit = time.monotonic() + 35
    while True:
        result = task()
        if result["state"] == "complete":
            return result
        if time.monotonic() > limit or result["state"] in {"error", "paused"}:
            raise RuntimeError(str(result)[:1000])
        time.sleep(.02)


def span(n, start=0):
    return {"from": start, "to": n, "from_hash": HEADS[start], "to_hash": HEADS[n]}


def capture(api, n, start=0):
    track = api("index/progress")["raw_track"]
    if not track["armed"]:
        track = api(RAW, {"armed": True, "epoch": track["epoch"]})
    api(RAW + "/run", dict(span(n, start), epoch=track["epoch"], local_only=True))
    result = poll(lambda: api("index/progress")["raw_run"])
    assert result["through"] == n


def build(api, n, ids=ALL):
    tracks = []
    for name in ids:
        row = dict(span(n), id=name, fields=["header", name])
        if name == COINS:
            row.update(amounts=True, scripts=True)
        tracks.append(row)
    api(RUN, dict(action="start", previous=api(RUN)["id"], tracks=tracks))
    job = poll(lambda: api(RUN))
    assert all(t["through"] == n and t["state"] == "complete" for t in job["tracks"]), job


def found(api, txid, vout):
    return api(UTXO, dict(txid=txid, vout=vout))["match"]


def prior(api):
    coins = api(UTXO)
    assert coins["rows"] == 169 and coins["height"] == 169
    before = found(api, FUND, 0)
    assert before["status"] == "unspent" and before["value_sats"] == 5000000000
    assert before["script_pubkey"]
    tracks = api(POS)["tracks"]
    assert len(tracks) == 4 and all(t["state"] == "ready" for t in tracks)
    hits = api(POS, dict(id=LOOKUPS[0], txid=FUND))["matches"]
    assert len(hits) == 1
    tx = hits[0]
    pos = [api(POS, dict(id=key, height=tx["height"], tx_index=tx["tx_index"],
                         **({} if i == 0 else {"child_index": 0})))["offset"]
           for i, key in enumerate(LOOKUPS[:3])]
    assert api(POS, dict(id=LOOKUPS[3], txid=FUND, vout=0))["state"] == "unknown"
    return before, pos, [t["revision"] for t in tracks], coins["revision"]


def after(api):
    stats = api(UTXO)
    assert stats["height"] == 170 and stats["rows"] == 171
    assert found(api, FUND, 0)["status"] == "absent"
    live = found(api, PAY, 1)
    assert live["status"] == "unspent" and live["value_sats"] == 4000000000 and live["script_pubkey"]
    tx = api(POS, dict(id=LOOKUPS[0], txid=PAY))["matches"]
    spent = api(POS, dict(id=LOOKUPS[3], txid=FUND, vout=0))["matches"]
    assert len(tx) == len(spent) == 1 and spent[0]["height"] == 170
    assert spent[0]["tx_index"] == 1 and spent[0]["input_index"] == 0
    positions = []
    for i, key in enumerate(LOOKUPS[:3]):
        query = dict(id=key, height=170, tx_index=1)
        if i:
            query["child_index"] = i - 1
        positions.append(api(POS, query)["offset"])
    assert positions == [215, 220, 410], positions
    check = api(POS, dict(id=LOOKUPS[2], height=170, tx_index=1, child_index=1, amount_only=True))
    assert check["value_sats"] == live["value_sats"]
    return live, positions, tx, spent, stats["total_sats"], stats["block_hash"]


def files(path):
    return {f.relative_to(path): hashlib.sha256(f.read_bytes()).digest()
            for f in path.rglob("*") if f.is_file()}


def check(before, candidate):
    with tempfile.TemporaryDirectory(prefix="rc-up-") as tmp:
        root = Path(tmp)
        old, a = install(root, before, "rc10")
        new, b = install(root, candidate, "rc11")
        src, bodies = materialize(a / "indexes")
        (a / "headers").mkdir()
        src.rename(a / "headers" / "headers.bin")
        with session(old) as api:
            capture(api, 169)
            build(api, 169)
            at169 = prior(api)
        print("PASS original profile with 170 blocks and five tracks", flush=True)
        store = Path("indexes", "blocks")
        columns = Path("timeline", "table-fields-v1")
        (b / "indexes").mkdir()
        (b / "timeline").mkdir()
        (b / "indexes" / "sources").mkdir()
        (bodies / (HEADS[170] + ".block")).rename(b / "indexes" / "sources" / (HEADS[170] + ".block"))
        for part in (store, Path("headers"), columns):
            fingerprint = files(a / part)
            (a / part).rename(b / part)
            assert files(b / part) == fingerprint and not (a / part).exists()
        lock_file = Path(__file__).resolve().parents[1] / "testdata" / "rc11-index-contract.json"
        expected = json.loads(lock_file.read_text(encoding="utf-8"))
        with session(new) as api:
            lib = api("table/index-recipes")
            assert lib["contract"] == expected["contract"]
            assert lib["output_columns"]["revision"] == expected["output_columns"]
            assert {p["id"]: p["revision"] for p in lib["programs"] if p["reviewed"]} == expected["definitions"]
            runtime = json.loads((b / "compatibility.json").read_text(encoding="utf-8"))
            assert runtime["index_recipes"] == expected
            assert runtime["index_options"] == "gateway.index.options/1"
            assert runtime["output_history"] == "gateway.output-history/1"
            assert runtime["transactions_index"] == 2 and runtime["chain_state"] == "transactions.unspent.v1"
            assert runtime["output_directory"] == "GWOUT01" and runtime["spends_manifest"] == 5
            assert runtime["readable_spends_manifests"] == [3, 4, 5]
            assert prior(api) == at169
            capture(api, 170, 170)
            build(api, 170)
            at170 = after(api)
            path = b / columns / "locators-v1" / "spenders" / "head.json"
            assert json.loads(path.read_bytes())["Version"] == runtime["spends_manifest"]
            row = api("table/output-row", dict(height=170, tx_index=1, vout=1))
            assert row["txid"] == PAY and row["offset"] == 410 and row["columns"] == 4
            assert row["state"] == "unknown" and "value_sats" not in row and "script_pubkey" not in row
        print("PASS matching stored revisions and byte positions, append 170 and check spend", flush=True)
        ((b / "indexes") / "sources").rename(root / "away")
        (b / store).rename(root / "parked")
        path = b / "headers" / "headers.bin"
        whole = path.read_bytes()
        path.write_bytes(whole[:170 * 80])
        with session(new) as api:
            assert api(UTXO)["recover_to"] == 169
            build(api, 169, [COINS])
            assert found(api, FUND, 0) == at169[0]
            assert found(api, PAY, 1)["status"] == "absent"
        print("PASS rollback without block bodies", flush=True)
        path.write_bytes(whole)
        (root / "parked").rename(b / store)
        with session(new) as api:
            build(api, 170)
            assert after(api) == at170
        with session(new) as api:
            assert after(api) == at170
        print("PASS replay from the retained archive and reopen", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--before", required=True, type=Path)
    parser.add_argument("--candidate", required=True, type=Path)
    args = parser.parse_args()
    check(args.before, args.candidate)
