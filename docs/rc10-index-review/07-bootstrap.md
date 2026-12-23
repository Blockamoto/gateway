# Block Height and header bootstrap

[Gateway RC10 review](README.md) · 07 of 52 · Headers and block storage · **Derived index and package**

**Block Height** resolves a height to a hash using the header at that position. A compatible packaged hash source can extend available coverage when supported. The working chain and the Fresh package input have separate lifetimes.

## Three things that can look alike

| Source | Contents | Lifetime |
| --- | --- | --- |
| bootstrap/headers-mainnet.bin | Initial 80-byte headers, with adjacent metadata | Shipped beside the Fresh executable. |
| headers/headers.bin | Current header chain | Profile data, maintained as the chain changes. |
| Optional shipped hash source | Precomputed block hashes in an older supported format | A code path exists. This RC10 package had no separate hash snapshot. |

## Measured overlap

The packaged file had **981,180 headers** or **78,494,400 bytes**. Its metadata file used 263 bytes. A byte comparison confirmed that the entire packaged file matched the start of the working header file. The latter had another 125 headers at the time of inspection.

The packaged copy is outside the active index total. The two files have different owners. One supports a repeatable first launch, the other records the current profile.

## Review choice

If occupied disk space after setup matters, compare a one-time verified import with keeping the package ready for another fresh profile. A smaller download for users who already have headers is another option. Any eventual cleanup needs to respect package ownership and the ability to create a new profile.

## Review point

Record the package cost separately. No bootstrap file was removed, and header bootstrap says nothing about the current set of unspent outputs.

## Evidence

Gateway RC10 · [shipped_hashes.go](../../shipped_hashes.go) · [index_block_height.go](../../index_block_height.go) · [RC10-ARCHITECTURE.md](../RC10-ARCHITECTURE.md)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[06  Block Headers](06-headers.md) · [39  Starting from a snapshot](39-snapshot.md) · [48  Where the bytes went](48-size.md)
