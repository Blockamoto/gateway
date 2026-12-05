"""Structural Bitcoin witness/script views. Match patterns come entirely from the recipe."""
import re
from array import array


def label_scripts(items):
    """Annotate the script position while the complete, ordered witness stack is in hand."""
    for item in items:
        item["script_candidate"] = False
    if len(items) < 2:
        return
    stack = items[:-1] if items[-1]["data"].startswith("50") else items
    if len(stack) < 2:
        return
    control = bytes.fromhex(stack[-1]["data"])
    if (33 <= len(control) <= 33 + 32 * 128 and (len(control) - 33) % 32 == 0
            and control[0] & 0xfe == 0xc0):
        stack[-2]["script_candidate"] = True


def tokens(script):
    """Yield (opcode, pushed bytes or None, start, end). Invalid lengths reject the script."""
    pos = 0
    while pos < len(script):
        start = pos
        op = script[pos]
        pos += 1
        size = None
        if op <= 75:
            size = op
        elif 76 <= op <= 78:
            width = 1 << (op - 76)
            if pos + width > len(script):
                raise ValueError("truncated script push length")
            size = int.from_bytes(script[pos:pos+width], "little")
            pos += width
        data = None
        if size is not None:
            if size > len(script) - pos:
                raise ValueError("truncated script push")
            data = script[pos:pos+size]
            pos += size
        yield op, data, start, pos


def compile_pattern(parts):
    if not 1 <= len(parts) <= 16:
        raise ValueError("match needs 1–16 script tokens")
    pattern = []
    for i, part in enumerate(parts):
        if part == "pushes*":
            if i == 0 or i != len(parts)-2 or not re.fullmatch(r"op:[0-9a-fA-F]{2}", parts[-1]):
                raise ValueError("pushes* must follow a prefix and precede a final non-push opcode")
            end = int(parts[-1][3:], 16)
            if end <= 78 or end == 79 or 81 <= end <= 96:
                raise ValueError("pushes* needs a non-push terminator")
            pattern.append(("*", None))
        elif re.fullmatch(r"op:[0-9a-fA-F]{2}", part):
            pattern.append(("op", int(part[3:], 16)))
        elif re.fullmatch(r"push:(?:[0-9a-fA-F]{2})*", part):
            pattern.append(("push", bytes.fromhex(part[5:])))
        else:
            raise ValueError("match accepts op:HH, push:HEX and pushes*")
    return pattern


def matches(script, pattern):
    # Keep lookahead bounded by a script, and never interpret bytes inside pushes as opcodes.
    seq = []
    for token in tokens(script):
        if len(seq) >= 100_000:
            raise ValueError("Script exceeds bounded token budget")
        seq.append(token)
    for start, stop in match_tokens(seq, pattern):
        yield seq[start][2], seq[stop-1][3]


def match_tokens(seq, pattern):
    """Return token-index spans, retaining exact source offsets for Alchemy."""
    wildcard = any(kind == "*" for kind, _ in pattern)
    jump = array("I")
    if wildcard:
        jump = array("I", [0]) * (len(seq)+1)
        end = len(seq)
        for pos in reversed(range(len(seq))):
            op, data, _, _ = seq[pos]
            if data is None and op != 79 and not 81 <= op <= 96:
                end = pos
            jump[pos] = end
        jump[len(seq)] = len(seq)
    for start in range(len(seq)):
        pos = start
        for kind, value in pattern:
            if kind == "*":
                pos = jump[pos]
                continue
            if pos == len(seq):
                break
            op, data, _, _ = seq[pos]
            if (op if kind == "op" else data) != value:
                break
            pos += 1
        else:
            yield start, pos
