"""Capture ordered block hashes for fresh installs. Clients validate the captured
records against the source headers before a package can be delivered."""
import hashlib
import json
import os
from pathlib import Path

FILES = ('hashes-mainnet.bin', 'hashes-mainnet.json')


def capture(source, bootstrap):
    bootstrap.mkdir(parents=True, exist_ok=True)
    if any((bootstrap/name).exists() for name in ('headers-mainnet.bin', 'headers-mainnet.json')):
        raise SystemExit('Build output contains a legacy header snapshot. Choose a clean output directory.')
    metadata = dict(schema=1, network='mainnet', format='bitcoin-sha256d-wire-order-v1',
                    count=0, sha256='', tip_hash='')
    records = bytearray()
    if source is not None:
        pending = Path(str(source) + '.append-pending')
        if pending.exists():
            raise SystemExit('Header source has an unfinished append; use a completed snapshot.')
        with source.open('rb') as stream:
            size = os.fstat(stream.fileno()).st_size
            if size < 80 or size % 80 or size > 2_000_000*80:
                raise SystemExit('Hash snapshot requires 1–2,000,000 complete mainnet headers.')
            remaining = size
            while remaining:
                batch = stream.read(min(remaining, 80*8192))
                if not batch or len(batch) % 80:
                    raise SystemExit('Header source changed during capture.')
                for offset in range(0, len(batch), 80):
                    header = batch[offset:offset+80]
                    records.extend(hashlib.sha256(hashlib.sha256(header).digest()).digest())
                remaining -= len(batch)
        if pending.exists():
            raise SystemExit('Header source has an unfinished append; retry capture.')
        metadata.update(count=size//80, sha256=hashlib.sha256(records).hexdigest(),
                        tip_hash=records[-32:][::-1].hex())
    (bootstrap/FILES[0]).write_bytes(records)
    (bootstrap/FILES[1]).write_text(json.dumps(metadata, indent=2)+'\n', encoding='utf-8')
    return metadata
