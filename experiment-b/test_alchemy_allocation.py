"""Allocation semantics checked against an independent per-unit model."""
import itertools
import unittest

from alchemy_allocation import DEFAULT, allocate, validate

POLICIES = tuple(itertools.product(("first","last"),repeat=3))


def reference(total, outputs, spans, policy):
    read, fill, reserve = policy
    units = [None]*total
    for i,(start,size) in enumerate(spans):
        for offset in range(size):
            units[start+offset] = (i,offset)
    paid = sum(outputs)
    if reserve == "first":
        rest, units = units[:total-paid], units[total-paid:]
    else:
        rest, units = units[paid:], units[:paid]
    if read == "last":
        units.reverse()
    result = [[None]*n for n in outputs]
    order = list(range(len(outputs)))
    if fill == "last":
        order.reverse()
    for i in order:
        for j in range(outputs[i]):
            result[i][j] = units.pop(0)
    return result + [rest]


def expanded(total, outputs, spans, policy):
    destinations = [[None]*n for n in outputs] + [[None]*(total-sum(outputs))]
    for i, src, dest, dst, size, stride in allocate(total, outputs, spans, policy):
        assert stride in (-1,1) and size > 0
        row = destinations[-1 if dest is None else dest]
        for n in range(size):
            ordinal = src+n*stride
            assert row[dst+n] is None and 0 <= ordinal < spans[i][1]
            row[dst+n] = i,ordinal
    return destinations


class AllocationTests(unittest.TestCase):
    def test_exhaustive_small_partitions_and_subsets(self):
        # Every assignment of up to five units across three output bins and
        # a remainder. Mark every subset, including the empty set and gaps.
        for n in range(6):
            for bins in itertools.product(range(n+1),repeat=3):
                if sum(bins) > n:
                    continue
                for mask in range(1<<n):
                    spans = [(i,1) for i in range(n) if mask & (1<<i)]
                    if mask == (1<<n)-1 and n:
                        spans = [(0,n)]
                    for policy in POLICIES:
                        self.assertEqual(expanded(n,bins,spans,policy),reference(n,bins,spans,policy),
                                         (n,bins,spans,policy))

    def test_generic_record_batches_and_sparse_intervals(self):
        # Think of two batches of serialised records on a conveyor, a sample
        # cutter removing surplus, and four bins. No Bitcoin-specific units.
        source = "ABCDEFGHIJKLMNOP"
        spans = [(0,3),(3,5),(10,3),(15,1)]
        bins = [2,0,6,4]
        for policy in POLICIES:
            self.assertEqual(expanded(len(source),bins,spans,policy),
                             reference(len(source),bins,spans,policy))
        for policy,expected in zip(POLICIES,[
            ["BC","DEF","A"], ["AB","CDE","F"], ["EF","BCD","A"], ["DE","ABC","F"],
            ["FE","DCB","A"], ["ED","CBA","F"], ["CB","FED","A"], ["BA","EDC","F"]
        ]):
            rows = expanded(6,[2,3],[(0,6)],policy)
            self.assertEqual(["".join(source[j] for _,j in row) for row in rows], expected)

    def test_giant_batches_are_intervals(self):
        n = 10**32
        self.assertEqual(list(allocate(n,[n-42,40],[(0,n)],("last","last","first"))),
                         [(0,n-41,0,0,n-42,-1),(0,n-1,1,0,40,-1),(0,0,None,0,2,1)])
        self.assertEqual(list(allocate(n,[],[(8,1),(n-1,1)],("last","first","last"))),
                         [(0,0,None,8,1,1),(1,0,None,n-1,1,1)])

    def test_invalid_inputs_and_default(self):
        self.assertEqual(validate(list(DEFAULT)),DEFAULT)
        for p in ["fifo",(),("first","last"),("first","last","top"),None]:
            with self.assertRaises(ValueError):
                validate(p)
        for total,outputs,spans in [(True,[],[]),(1,[2],[]),(1,[-1],[]),(1,[1.0],[]),
                                     (0,[],[(0,1)]),(5,[1],[(0,0)]),(2,[],[(0,2),(1,1)]),
                                     (3,[1],[(1,1),(0,1)])]:
            with self.assertRaises(ValueError):
                list(allocate(total,outputs,spans))


if __name__ == "__main__":
    unittest.main()
