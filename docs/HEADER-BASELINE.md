# Mainnet hash snapshot and optional Bitcoin headers

Fresh packages include `bootstrap/hashes-mainnet.bin` and `bootstrap/hashes-mainnet.json`. Each height occupies 32 bytes at offset `height * 32`, beginning with mainnet genesis. Records use the raw double-SHA-256 digest of each serialized header in Bitcoin wire order. Reverse the 32 bytes to display a conventional block hash.

## Build and verification

Supply a completed genesis-first mainnet header file using `--headers-baseline PATH` with `scripts/build-release.py` or `scripts/build-portable-preview.py`. Both builders derive the ordered records and pin their SHA-256 in the client. The native build check compares every record to the source while applying Gateway's normal linkage, proof-of-work, difficulty, retarget, median-time-past and future-time rules. An incomplete append or invalid record fails the build. The original header file stays in the build workspace. For a development build without the snapshot, pass `--without-header-baseline`.

Run `GatewayClient.exe -verify-release-bootstrap` (Linux: `./gateway-client -verify-release-bootstrap`) to check an installed payload without opening a profile. To repeat all source checks, supply `-verify-hash-source PATH`. The metadata gives the exact record count, tip and digest. The executable checks the digest against its build pin or a recognized earlier release pin. When advancing the public snapshot, retain the previous published digest in the runtime's trusted pins for app-only upgrades.

## Runtime

A new profile can immediately resolve covered heights and hashes using the shipped snapshot. It starts with zero retained headers. In Network, resume Headers to build an independently checked header chain. Existing selected headers and explicit synchronization preferences are reused. A selected header takes precedence at its height. Gateway uses the shipped suffix only when the selected prefix agrees at the boundary.

`GET /api/v1/status` reports `hash_snapshot_count`, `hash_snapshot_height` and `hash_snapshot_tip_hash` alongside the independent header count, height and tip. `GET /api/v1/hashes?height=N` and `?hash=HEX` look up the immutable shipped identity in either direction. A block body is fetched separately on demand. Its verification records which checks completed.

| Package | Contents |
| --- | --- |
| Fresh ZIP, Windows installer and portable preview | Ordered block hashes and metadata beside the application |
| App update ZIP | Application files. An installed snapshot and profile survive the update |
| Block hashes ZIP | The same 32-byte records and metadata |
| Legacy header feed | Separately provisioned signed chunks of 80-byte headers for optional verification |

## Signed header feed

The publisher validates the selected GitHub release's source identity and header artifact, then divides the snapshot into deterministic compressed chunks of at most 10,000 headers. A separately domain-signed Ed25519 manifest binds network, sequence, issue/expiry times, source release, total count/tip and each chunk's range, anchor, length and digest.

Clients use an independently provisioned public key. App and header sequences are separate; the highest verified sequence and same-sequence digest are preserved per key. Header metadata expires within the client's maximum validity window of 31 days. Size and expansion bounds apply before import.

Only chunks intersecting the missing suffix are fetched. A chunk overlapping saved data is compared exactly before appending. Already complete chunks and an already-ahead store need no downloads. Every appended header still passes normal validation. A mismatched anchor preserves local history and leaves ordinary peer synchronization available.

Configured checks also check signed header delivery in the background; Settings has no separate header-update button. Header pause and outbound-network disable prevent acquisition. A header-feed error does not block app updates or ordinary peer synchronization. Reaching the publisher's tip does not establish that the Bitcoin network has no newer headers.

See [updates](UPDATES.md) for source trust and operational renewal status.
