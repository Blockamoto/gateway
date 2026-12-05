"""Check policy combinations against explicit small lists of individual sats."""
from itertools import product
import json
import unittest

from alchemy_allocation import DEFAULT
from alchemy_ledger import KeyedState, SAT_MODES, transition, issuance
from test_alchemy_ledger import block


def unpack(ranges):
    values = []
    for part in ranges:
        low, high = part[:2]
        ordered = list(range(low, high))
        values.extend(ordered if len(part) == 2 or part[2] == 1 else ordered[::-1])
    return values


def oracle(inputs, sizes, policy):
    read, write, reserve = policy
    amounts = [n for values in inputs for n in values]
    remaining = len(amounts)-sum(sizes)
    if reserve == "first":
        fee, data = amounts[:remaining], amounts[remaining:]
    else:
        data, fee = amounts[:sum(sizes)], amounts[sum(sizes):]
    if read == "last":
        data.reverse()
    targets = [None] * len(sizes)
    indices = list(range(len(sizes)))
    if write == "last":
        indices.reverse()
    for index in indices:
        targets[index], data = data[:sizes[index]], data[sizes[index]:]
    return targets, fee


class LedgerAllocationTests(unittest.TestCase):
    def test_all_policies_hops_fees_and_resume(self):
        for policy in product(("first", "last"), repeat=3):
            with self.subTest(policy=policy):
                store = {}

                def apply(height, *txs):
                    # Reload the previous checkpoint through a JSON round trip.
                    state = KeyedState(lambda keys: {k:store.get(k) for k in keys})
                    rows = transition(block(height, *txs), height, state, SAT_MODES, {}, policy=policy)
                    store.update(json.loads(json.dumps(state.changes)))
                    return rows

                apply(1, ("fund", [], [(5, ""), (9, "")]))
                start = issuance(1)[0]
                initial = [list(range(start, start+5)), list(range(start+5, start+14))]
                first, f1 = oracle(initial, [3, 0, 8], policy)
                second, f2 = oracle([first[2], first[0]], [4, 5], policy)
                reward = issuance(2)[1]-issuance(2)[0]
                rows = apply(2, ("mine", [], [(reward, ""), (4, ""), (1, "")]),
                             ("a", [("fund", 0), ("fund", 1)], [(3, ""), (0, ""), (8, "")]),
                             ("b", [("a", 2), ("a", 0)], [(4, ""), (5, "")]))
                fees = f1 + f2
                expected = {"fund:0": initial[0], "fund:1": initial[1],
                            "a:0": first[0], "a:1": [], "a:2": first[2],
                            "b:0": second[0], "b:1": second[1],
                            "mine:1": fees[:4], "mine:2": fees[4:]}
                for record in rows["historical_sat_ranges"] + rows["sat_ranges"]:
                    coin = json.loads(record["value"])
                    if coin["outpoint"] == "mine:0":
                        self.assertEqual(coin["ranges"][0][:2], list(issuance(2)))
                        continue
                    self.assertEqual(unpack(coin["ranges"]), expected[coin["outpoint"]])
                    for part in coin["ranges"]:
                        self.assertEqual(len(part), 2 if policy == DEFAULT else 3)
                for point in ("a:1", "b:0", "b:1", "mine:1", "mine:2"):
                    self.assertEqual(unpack(store["coin/"+point]["ranges"]), expected[point])
                for record in rows["satline"]:
                    fields = record["_fields"]
                    self.assertEqual("stride" in fields, policy != DEFAULT)
                    self.assertEqual("source_stride" in fields, policy != DEFAULT)
                    if fields["event"] == "issuance":
                        continue
                    source = expected[fields["source_outpoint"]]
                    dest = expected[fields["outpoint"]]
                    low, high = fields["start_sat"], fields["end_sat"]
                    for k in range(high-low):
                        sat = low+k if fields.get("stride", 1) == 1 else high-1-k
                        self.assertEqual(sat, dest[fields["offset"]+k])
                        self.assertEqual(sat, source[fields["source_offset"]+k*fields.get("source_stride", 1)])
                # Re-spend the fee-bearing output after restoring the checkpoint.
                third, f3 = oracle([expected["mine:1"]], [2], policy)
                rows = apply(3, ("cb", [], [(reward, "")]), ("c", [("mine", 1)], [(2, "")]))
                self.assertEqual(unpack(store["coin/c:0"]["ranges"]), third[0])
                lost = json.loads(rows["satline"][-1]["value"])
                self.assertEqual(lost["event"], "lost")
                self.assertEqual(unpack(lost["ranges"]), f3)

    def test_invalid_policy_or_checkpoint(self):
        state = KeyedState()
        funding = block(1, ("a", [], [(4, "")]))
        with self.assertRaises(ValueError):
            transition(funding, 1, state, SAT_MODES, {}, policy=("last", "first", "none"))
        self.assertFalse(state.values)
        policy = ("last", "first", "last")
        transition(funding, 1, state, SAT_MODES, {}, policy)
        spend = block(2, ("cb", [], []), ("b", [("a", 0)], [(3, "")]))
        with self.assertRaisesRegex(ValueError, "allocation policy"):
            transition(spend, 2, state, SAT_MODES, {})
        state.values["coin/a:0"]["ranges"][0][2] = 0
        with self.assertRaisesRegex(ValueError, "Invalid sat range"):
            transition(spend, 2, state, SAT_MODES, {}, policy)

    def test_zero_subsidy_and_full_spend(self):
        h = 33 * 210000
        state = KeyedState()
        rows = transition(block(h, ("cb", [], [(0, "")])), h, state, SAT_MODES, {},
                          ("last", "last", "first"))
        self.assertEqual(rows["satline"], [])
        self.assertEqual(state.values["coin/cb:0"]["ranges"], [])


if __name__ == "__main__":
    unittest.main()

