"""Offline comparison helper for test-table-state-flows.js --legacy only."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile
from types import SimpleNamespace

ROOT = Path(__file__).resolve().parents[1]
RELEASE = "42d40acc06e7049fd476106906186ba10060a6e6"


def compare(target, data):
    # A private copy of the final pre-retirement Python rules. No data store,
    # network fetch, embedded interpreter, or persistent environment change.
    sys.dont_write_bytecode = True
    for name in ("alchemy_ledger", "alchemy_address", "alchemy_colour", "alchemy_allocation"):
        path = "experiment-b/" + name + ".py"
        source = subprocess.check_output(["git", "show", RELEASE + ":" + path], cwd=ROOT)
        (target / (name + ".py")).write_bytes(source)
    sys.path.insert(0, str(target))
    import alchemy_allocation as allocator
    import alchemy_ledger as ledger
    import alchemy_colour as labels

    result = []
    for policy in data["policies"]:
        old = (policy["input_order"] == "reverse", policy["output_order"] == "reverse", policy["reserve"] == "tail")
        order = tuple("last" if reverse else "first" for reverse in old)
        reference = {"allocation": [], "transfers": [], "movements": [], "lost": []}
        for total, capacities, spans in data["batches"]:
            parts = list(allocator.allocate(total, capacities, spans, order))
            reference["allocation"].append(parts)
        marked, full = ledger.KeyedState(), ledger.KeyedState()
        amounts = {}
        for row in data["blocks"]:
            b = SimpleNamespace(header=row, transactions=row["transactions"], inputs=[], outputs=[])
            funding = {}
            for tx in b.transactions:
                i, txid = tx["tx_index"], tx["txid"]
                for source in tx["inputs"]:
                    b.inputs.append(dict(source, tx_index=i))
                    if i:
                        point = source["prev_txid"] + ":" + str(source["prev_vout"])
                        funding[i, source["input_index"]] = dict(value_sats=amounts.pop(point), outpoint=point)
                for item in tx["outputs"]:
                    b.outputs.append(dict(item, tx_index=i, txid=txid))
                    amounts[txid + ":" + str(item["output_index"])] = item["value_sats"]
            height = row["height"]
            for event in labels.transition(b, height, marked, data["mark"], funding, policy=order):
                reference["transfers"].append(dict(event, height=height))
            for cell in ledger.transition(b, height, full, {"satline"}, {}, policy=order)["satline"]:
                fields = cell["_fields"]
                if fields["event"] == "lost":
                    for part in json.loads(fields["ranges"]):
                        reference["lost"].append([height, part[0], part[1], part[2] if len(part)>2 else 1])
                    continue
                reference["movements"].append([
                    height, fields["event"], fields["outpoint"], fields["offset"], fields["start_sat"], fields["end_sat"],
                    fields.get("stride", 1), fields["source_outpoint"], fields["source_offset"],
                    fields.get("source_stride", 1), fields.get("spending_txid", ""), fields.get("input_index")
                ])
        result.append(reference)
    return result


if __name__ == "__main__":
    working = ROOT / "build" / "review"
    working.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=working, prefix="table-state-legacy-") as temp:
        json.dump(compare(Path(temp), json.load(sys.stdin)), sys.stdout)
