# Isolated 0.7.9 import

This offline CLI reads a stopped 0.7.9 profile, leaving the original in place. The supported formats match the mainnet header and retained body writers in revision 60a085a. Format recognition does not prove which executable created a particular directory.

## Run the comparison

Use a new destination under an existing parent folder. The commands below use example Windows paths. Replace the executable name with the local Gateway binary if it differs.

~~~powershell
.\Gateway.exe migrate-079 inventory -source D:\Gateway079
.\Gateway.exe migrate-079 stage -source D:\Gateway079 -stage E:\GatewayComparison
.\Gateway.exe migrate-079 verify -source D:\Gateway079 -stage E:\GatewayComparison
~~~

Inventory prints JSON and does not write a manifest. Stage creates a separate profile under E:\GatewayComparison\profile. Allow enough disk space for new retained bodies, the selected header file and the Alchemy collection. Body conversion needs the normal Alchemy Python 3.10+ runtime. A large import reads the entire retained history more than once.

Only trust a completed comparison when verified-079.json exists and verify succeeds. A failure can leave a partial directory without a receipt. Choose a new directory for another attempt. The command never switches the active profile. To inspect the copy, explicitly point a separate Gateway instance at the staged profile. Opening it for normal use can change its data and invalidate later comparisons.

## What is verified

- The Genesis-first headers/headers.bin file must contain complete 80-byte Bitcoin mainnet headers. Verification includes proof of work, difficulty, links and timestamps. An outstanding append marker blocks the import. The file limit is 160 MiB.
- Each published, unpruned height slot in indexes/blocks/segments-v3 must have a valid GWC3 catalogue checksum, selected header, GWRAW3 frame, payload digest and verified block structure. Only these retained bodies are re-emitted. Missing coverage stays missing. Unpublished frames, hash-only references, caches and external providers are excluded.
- The v3 receipt records separate ordered digests of blocks, transaction IDs and input/output facts. It counts all inputs, non-coinbase spend references and outputs. Verification opens each saved collection and compares IDs, positions, prevouts, sat amounts and locking scripts with the decoded retained blocks. It repeats the source inventory and compares counts, coverage and digests. This is structural block verification, without full script consensus validation.
- InventoryOnly names other index folders. Their contents, settings, secrets, execution state, protocol rule sets, legacy reverse indexes and historical checkpoints stay with the old installation. No completion flags are copied. A headers-only source produces a headers-only staging profile. Existing v2 receipts remain verifiable and reversible at their original scope. Use a new destination to add the v3 inventory. Earlier formats are unsupported.

## Read the legacy inventory

Both inventory and stage return a **Legacy** section. Keep the resulting report private because it includes local paths, saved profile names and rule choices.

- **Catalogue** describes the 26 definitions from revision 60a085a, including the nine fixed Bitmap profiles and two lookup-only definitions. Dependencies and built-in fingerprints here describe the software. A catalogue entry alone says nothing about which indexes a user saved.
- **Registered** lists custom instances only after the original schema 2 reader validates the checksum of `indexes/bitmap-profiles-v2/registry.json`, the named rule answers and their producer bindings. Compare the instance ID, configuration revision, profile hash, answers and start height. A District can name its attached Chain. A Parcel or Chain identifies its producer by ID and hash. The registry digest and draft count are separate. Drafts never establish a registered definition. An absent or invalid registry yields no registered instances.
- **Observed** lists recognized directories independently. A custom folder without a trusted registry match stays unregistered. For supported head.json pointers, the reader checks the named commit digest and index identity, then compares the referenced block hash to the source headers. **MatchesHeader** applies only to that checkpoint. The dependency fingerprint identifies a recorded dependency and does not prove the dependent history exists. Unsupported store layouts, inactive pointers, external locations and standalone retention manifests cannot establish a current checkpoint through this scan.
- **InventoryOnly** retains the list of other top-level entries. The scan never opens every state page, follows external stores or adopts execution state. It does not certify old ranges, replay rules, answer queries from legacy indexes, or convert any Bitmap data. Only **Evidence** establishes verified header and retained block coverage.

Stage compares the inventory again before writing its receipt. Verify rejects changes to the recorded metadata or profile bindings. A change solely inside an uninspected state tree can go undetected.

## Inspect the projected data

The editable recipe **Imported transaction links and outputs** creates five collections. Each row retains the source block hash and position.

| Collection | Value | Position |
| --- | --- | --- |
| transaction_ids | Transaction ID | Transaction |
| previous_ids | Referenced transaction ID | Spending transaction and input |
| previous_outputs | Referenced output number | Spending transaction and input |
| amounts | Integer satoshis | Creating transaction and output |
| locking_scripts | Exact scriptPubKey bytes in hex | Creating transaction and output |

Use the staged recipe ID and revision from the receipt for collection searches and TXIO queries. The normal lookup APIs build their own search files on demand. For example, query `/api/v1/index/txio?recipe=ID&revision=REV&outpoint=TXID:0&from=0&to=170` to find a creation and any observed spend. Use `height=170&tx_index=1&input_index=0` in place of `outpoint=TXID:0` to follow a spending input back to its reference. A coinbase input carries a null prevout and never counts as a spend.

A gap can hide a creation or a spend. A recorded input still identifies its prevout when the funding block is absent. The amount and script of that prevout require the creation record. An empty spend list by itself never proves an output is unspent. The importer does not reconstruct complete balances, UTXO membership, sat ranges, inscription history, witness columns or derived protocol state.

## Compare legacy transaction and spend records with staged collections

Stop both profiles, then run the optional read-only check against a completed v2 or v3 stage.

~~~powershell
.\Gateway.exe migrate-079 compare -source D:\Gateway079 -stage E:\GatewayComparison
~~~

The command first runs normal verification. It then reads the original published singleton receipts under `indexes/browse/tx-locator` and `indexes/browse/txo-spender`. Transaction point windows take precedence over older point leaves and the singleton head. The tool validates receipt identities, record digests and selected block anchors. It compares transaction IDs at absolute positions and, for every overlapping spending block, the spending transaction, input ordinal and referenced TXID and output number. V3 uses the original immutable translation catalogue, including pending outpoints. A missing or corrupt required bridge, stale anchor or conflicting answer fails the check without changing either profile or its receipt.

The **Locator** and **Spender** sections report independent coverage. **ComparedBlocks** counts shared heights, including a verified coinbase-only block with zero spend rows. **LegacyOnlyBlocks** counts old heights without a retained body in the staged projection. **StageOnlyBlocks** counts retained heights without that legacy receipt. **ComparedRows** counts equivalent transaction or spend answers. Each layer reports `matched` only for equal, nonempty coverage, `partial` for unequal coverage with some overlap, and `no_overlap` when no result can be compared. A successful command can still report gaps. The membership digest identifies the sparse evidence at comparison time. The receipt itself is unchanged.

**ContinuousLocator** reports the native transaction chain separately from sparse **Locator** receipts. The comparison follows the local `indexes/tx-locator/head.json` commitment back to its declared start, one checkpoint at a time. It checks predecessor links, block anchors, dependency fingerprints and the Merkle root of the ordered TXIDs, including at heights without retained bodies. Both legacy TXID arrays and complete position records are supported. A peer publishing flag does not affect local visibility. The continuous membership digest is the tip commitment. A missing or empty head reports `unavailable`. Unreferenced files cannot establish coverage. An unsupported layout, broken link or bad transaction list fails the comparison.

For example, if the old chain covers blocks 0 and 1 and the staged recipe has only block 1, expect `partial`, one compared block and `FirstLegacyOnly` equal to 0. With neither body, expect `no_overlap`. The old transaction list can still be checked against its header, but no result is counted as compared without a corresponding staged record. Sparse locators receive the same Merkle check. The command never fetches a missing block or changes either profile.

When a continuous locator head exists, **ContinuousLocator.Reverse** reports a separate sample of the transaction search files. `Eligible` counts positions shared with the staged projection. The tool checks all of them up to 16. For larger overlaps it takes the first eight and last eight in checkpoint order (newest block first, transactions in block order). `Positions` lists the exact height, transaction index, TXID and result. Multiple occurrences of one TXID remain separate.

- `matched` means each sampled position resolved under its selected commitment.
- `missing` or `partial` means none or only some resolved. The original transaction inventory can still match. An old fork alone cannot establish a hit.
- `no_overlap` means there was no retained transaction to check.

The reader checks legacy shards and, for packed heads, the selected inner bucket. It disables repair and rejects corrupt receipts, data without a receipt and conflicting selected positions. Each distinct TXID gets one bounded lookup. Other buckets remain unchecked.

**ContinuousLocator.Active** and **ContinuousSpender.Active** compare the active-height table with the linked checkpoints, including heights without retained bodies. If both table and receipt are absent, the state is `unavailable`. An incomplete pair, invalid size, digest mismatch, damaged slot or conflicting commitment stops comparison. A matched table reports `Checked` for the visible range. After a rewind, `ExtraSlots` counts acknowledged slots beyond the head. Their checksums are checked but their commitments do not extend the visible chain. The reader loads at most 64 MiB per table and never repairs the source.

**ContinuousSpender** walks the native spend chain independently. It checks the original dependency fingerprint, checkpoint ancestry, layer metadata and immutable V3 translations, including heights without a staged body. For V2 and V3 the ordered transaction IDs must reproduce each header's Merkle root. For overlapping blocks the transaction input, previous transaction ID and output number must agree with the rebuilt recipe. A coinbase-only block can match with zero spend rows. A missing translation or conflicting spend stops the command without a partial report.

Both `Spender.SpendEvidence` (sparse) and `ContinuousSpender.SpendEvidence` (linked) report funding checks separately. In each report, `FullyPositionedBlocks` counts legacy blocks where every input has a funding position, including blocks with no spends. `UnresolvedInputs` counts inputs without that position. An outpoint can match by transaction ID and output number while its position remains unknown.

For inputs with a declared position, `MatchedFunding` counts those whose funding block is staged and whose transaction ID, transaction index and output number agree with that block. `UnavailableFunding` counts positions outside staged coverage. A missing or damaged answer inside coverage stops the check. A transaction in the same block must precede the spender. The command reads each distinct funding height at most once per spending block. Each comparison layer can reuse up to 128 validated funding inventories with a combined limit of 65,536 transaction summaries. Unavailable answers and read errors are never cached. A match identifies an output at that position. It cannot by itself resolve which duplicate transaction ID was spendable or establish a balance.

Only the continuous report uses the following output counters. The sparse report keeps amounts and scripts in the independent layers described below.

`DeclaredValueBlocks` and `DeclaredScriptBlocks` count coverage declarations across the legacy chain, including later enrichment where recorded. The declaration counts alone do not establish coverage.

The comparison checks immutable output pages from the original spend record and later enrichment. `VerifiedValues` and `VerifiedScripts` count distinct output positions whose stored fields passed the page, block and row checks. `ComparedValues` and `ComparedScripts` count the subset that also matched rebuilt outputs. One verified script and zero compared scripts means its stored record passed integrity checks but no retained body was available for independent confirmation. Amount zero and an empty script are valid, distinct from missing data.

**SparseValues** and **SparseScripts** report separate receipts under `indexes/browse/txio-values` and `indexes/browse/txio-scripts`. Neither requires a spender index. Even if a page contains both fields, each layer owns only its selected field. `ComparedRows` counts matched outputs. Without the original block or an output inventory, the reader can authenticate references but cannot establish completeness. A conflicting amount, script or reference, a missing declared layer, or damage to a required page stops comparison without repairing the source.

This is a comparison of selected stored facts. It does not validate every acceleration file, prior-output positions against missing funding blocks, balances or unspentness. An unsupported derived store cannot be converted through this check. Retiring the receipt prevents further comparisons.

### Reproduce the offline checks

Run `python scripts/test-migration-079-continuous.py PATH_TO_GATEWAY_EXE` from the repository with a compiled client. The script checks two linked mainnet headers with and without the Genesis body. It compares a valid reverse result and rejects a rehashed wrong transaction position. With no retained bodies it also checks two active slots and rejects an incorrect first slot with a valid checksum and recomputed receipt. It verifies rejection of a missing predecessor, missing translation, damaged output page or damaged enrichment record and checks both directory trees for writes. The Go test `TestMigration079CompareContinuousLocator` also covers full and partial overlap, a mixed legacy chain, invalid layouts and tampering.

## Withdraw a comparison

~~~powershell
.\Gateway.exe migrate-079 rollback -stage E:\GatewayComparison
~~~

Rollback renames the verified receipt to retired-079.json. Both profiles stay intact. It does not delete the staging data or change any app settings. Continue using the original profile for 0.7.9. The checksum detects changes to the receipt and is not a digital signature.
