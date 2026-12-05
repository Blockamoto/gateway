"""Mainnet destination identities matching Gateway's describeDestinationScript."""
from hashlib import sha256


def _legacy(data):
    checked = data + sha256(sha256(data).digest()).digest()[:4]
    n = int.from_bytes(checked, 'big')
    result = ''
    while n:
        n, digit = divmod(n, 58)
        result = '123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz'[digit] + result
    return '1' * (len(checked) - len(checked.lstrip(b'\0'))) + result


def _witness(version, program):
    # BIP173 and BIP350. Pack the padded program as 5-bit digits.
    pad = (-len(program) * 8) % 5
    bits = int.from_bytes(program, 'big') << pad
    digits = [version] + [(bits >> i) & 31 for i in range(len(program)*8 + pad - 5, -1, -5)]
    check = 1
    for v in [3, 3, 0, 2, 3] + digits + [0]*6:  # HRP expansion of bc
        top = check >> 25
        check = ((check & 0x1ffffff) << 5) ^ v
        for i, g in enumerate((0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3)):
            if top & (1 << i):
                check ^= g
    check ^= 0x2bc830a3 if version else 1
    digits.extend((check >> i) & 31 for i in range(25, -1, -5))
    return 'bc1' + ''.join('qpzry9x8gf2tvdw0s3jn54khce6mua7l'[n] for n in digits)


def destination(script_hex: str) -> str:
    """Return a payment address, exact bare public key, or empty for unknown."""
    if len(script_hex) not in (44, 46, 50, 68, 70, 134):
        return ''
    try:
        s = bytes.fromhex(script_hex)
    except ValueError:
        return ''
    if len(s) == 25 and s[:3] == b'\x76\xa9\x14' and s[-2:] == b'\x88\xac':
        return _legacy(b'\x00' + s[3:-2])
    if len(s) == 23 and s[:2] == b'\xa9\x14' and s[-1] == 0x87:
        return _legacy(b'\x05' + s[2:-1])
    if (len(s) == 22 and s[:2] == b'\x00\x14') or (len(s) == 34 and s[:2] in (b'\x00\x20', b'\x51\x20')):
        return _witness(int(s[0] == 0x51), s[2:])
    if ((len(s) == 35 and s[0] == 33 and s[1] in (2, 3)) or
            (len(s) == 67 and s[:2] == b'\x41\x04')) and s[-1] == 0xac:
        p = 2**256 - 2**32 - 977
        x = int.from_bytes(s[2:34], 'big')
        rhs = (pow(x, 3, p) + 7) % p
        y = int.from_bytes(s[34:-1], 'big') if len(s) == 67 else pow(rhs, (p+1)//4, p)
        if x < p and y < p and y*y % p == rhs:
            return s[1:-1].hex()
    return ''
