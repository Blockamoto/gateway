# Evidence and limits

[Gateway RC10 review](README.md) · 51 of 52 · Evidence and decisions · **Review method**

This review covers the Windows portable Gateway **0.8.0 RC10** client at source revision **c4f8443**. The local design plan was present at **23727c6**. The measured profile was inspected on **23 December 2026 at 11:57 UTC**.

## Read-only file comparison

Recorded lengths and modification times before and after inspecting 372 active files and two bootstrap files. They stayed stable. Parsed the headers, segment frames, catalogue and hash records. Compared block identities, record checks, body digests and stored positions. No client files were changed.

Independently parsed every transaction in blocks 0–102,833 and checked transaction Merkle roots. Compared every position, transaction grouping and sorted key record to those bytes. The range predates SegWit. It cannot establish witness coverage or current-chain performance.

| Independent comparison | Matches |
| --- | --- |
| Transaction starts and corresponding ID search keys | 233,978 of each |
| Input starts, including coinbase inputs | 315,845 |
| Output starts | 290,074 |
| Exact spender rows | 213,011 |

## Isolated checks

Each track reopened on its own using a block 170 test source. Tests covered missing bodies, restoration and an unknown spending result. Separate Go and JavaScript checks exercised saved columns, formula inputs and restart behavior. A 434,499 example checked shared boundaries and serialized custom results. The UTXO example used a separate in-memory model.

## Limits

These checks establish the observed files and paths. They do not prove consensus validation, every feature combination, elapsed lookup speed, complete mainnet behavior or a shipping UTXO implementation. Size calculations are logical lengths.

## Review point

Refresh the ledger after a later-chain run before committing to any change in record format.

## Evidence

Gateway RC10 · [RC10-ARCHITECTURE.md](../RC10-ARCHITECTURE.md) · [RC10-UTXO-PLAN.md](../RC10-UTXO-PLAN.md)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[48  Where the bytes went](48-size.md) · [49  The cost of the four lookup stores](49-costs.md) · [50  Two raw archive discrepancies](50-recovery.md)
