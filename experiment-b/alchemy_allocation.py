"""Allocate ordered integer intervals, independently of any protocol or unit.

Policy selects the end to read first, the destination to fill first, and
the end reserved for any remainder. Inside a destination, positions always
increase. The remainder preserves its original ordering, even on reverse reads.
"""
from bisect import bisect_left, bisect_right

DEFAULT = ("first", "first", "last")


def validate(policy):
    if (not isinstance(policy, (list, tuple)) or len(policy) != 3
            or any(choice not in ("first", "last") for choice in policy)):
        raise ValueError("Choose first or last for inputs, outputs and the remainder")
    return tuple(policy)


def allocate(total, outputs, spans, policy=DEFAULT):
    """Map sparse source spans to destinations without enumerating units.

    total is the full input size. Each (start, length) span is relative to
    this complete stream, including any gaps. Outputs are destination sizes
    in their original order. Results are six-tuples in destination order:

        span index, source offset within span, output index, output offset,
        length, source step (+1 or -1)

    The source offset refers to the first unit at the destination. The last
    destination, with index None, is the unallocated remainder in source order.
    Time is proportional to spans + outputs * log(spans + 1) + matches.
    """
    read, fill, reserve = validate(policy)
    outputs = tuple(outputs)
    if (type(total) is not int or total < 0
            or any(type(size) is not int or size < 0 for size in outputs)):
        raise ValueError("Allocation sizes must be non-negative integers")
    paid = sum(outputs)
    if paid > total:
        raise ValueError("Allocation exceeds the supplied input size")
    starts, ends = [], []
    for start, length in spans:
        if (type(start) is not int or type(length) is not int or length <= 0 or
                start < (ends[-1] if ends else 0) or start+length > total):
            raise ValueError("Allocation spans must be ordered, disjoint and within the input")
        starts.append(start)
        ends.append(start+length)
    if not starts:
        return

    def intersect(out, low, high, step):
        if low == high:
            return
        first = bisect_right(ends, low)
        last = bisect_left(starts, high)
        indices = range(first, last) if step == 1 else range(last-1, first-1, -1)
        for i in indices:
            a, b = max(low, starts[i]), min(high, ends[i])
            source = a if step == 1 else b-1
            offset = a-low if step == 1 else high-b
            yield i, source-starts[i], out, offset, b-a, step

    remainder = total-paid
    base = remainder if reserve == "first" else 0
    consumed = 0
    for i, size in enumerate(outputs):
        # Count from the selected destination end, keeping original indices.
        pos = consumed if fill == "first" else paid-consumed-size
        low = base + (pos if read == "first" else paid-pos-size)
        yield from intersect(i, low, low+size, 1 if read == "first" else -1)
        consumed += size
    low = 0 if reserve == "first" else paid
    yield from intersect(None, low, low+remainder, 1)
