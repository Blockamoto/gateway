# Collections pass, 6 December 2026

The experimental branch adds [Table → Collections](ALCHEMY-COLLECTIONS.md), spend links, snapshot holdings, sat position lookups, [isolated staging](080-MIGRATION-CLI.md) and editable linked claims. The stable branch remains a separate fallback. No installed profile was migrated.

## Evidence

- 194 Python tests, 64 focused Go tests and 46 compiled recipe validations passed. The editor reopened all drafts. An isolated Edge run at widths of 1290 and 390 pixels covered range gaps, exact values, bare transaction ID fallback, transaction navigation, balances, unspent holdings and sat positions. This tests layout in Edge, without testing physical phones.
- The sparse lookup test used 6,150 rows over six populated heights in three packs. The final run took 216 ms to build and miss, then 21 ms to repeat. Spend-link misses took 170 ms and 20 ms respectively. These are single local observations. A warm negative checks the source extent and page checksums, without hashing every untouched saved body.
- Numbering agreed with the earlier implementation for 16 synthetic reveals around Jubilee. Restarting from the saved state after trying an alternative branch reproduced the original rows and final state. Separate sat tests paused and resumed an indexing run with a new app instance and rejected an unavailable replacement header.
- Archived Bitmap evidence verified the first District and its Parcel relationship. A synthetic replay covered incorrect parent, duplicate claim, absent registration and transaction bounds. A full historical replay and absolute mainnet inscription-number comparison remain outstanding.
- Migration staging verified a frozen, sparse legacy-format fixture. Reopened spend-direction tests used block 170 separately. Only verified headers, retained bodies and projections rebuilt from those bodies are staged. Other legacy stores remain inventory-only.
- A wider run also exercised older native sat and inscription tests. The same 35 failures reproduced on a clean export of the prior experimental commit, 30b164c. Those tests include disabled native consumers and .sat activation. The focused results above do not establish a green legacy suite.

## Remaining work

Prioritise explicit coverage and identity when following links across revisions, then measure lookup cost over larger history. Compare staged outputs against legacy answers before extending import to derived checkpoints. Keep unknown, unavailable, checked-empty and verified facts distinct. The [migration audit](080-INDEX-MIGRATION.md) records the remaining per-index differences.
