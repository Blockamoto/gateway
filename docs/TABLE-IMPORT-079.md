# Bring Gateway 0.7.9 indexes into Table

Use Gateway Table Migrator for a stopped Gateway 0.7.9 profile. You can leave a different Gateway profile running. No Python, Alchemy, old executable or network access is required.

1. Close the old client. Keep the original folder and any separate archive together as they were when saved. The selected source must contain `headers/headers.bin` and the index files being converted. External stores are not discovered or followed.
2. Open `GatewayTableMigrator.exe` from the portable folder, or run `GatewayClient.exe table-import wizard`. Choose the old **data** folder and a new local folder outside the source. Pick a drive with room for a second copy of retained blocks, new columns and searches.
3. Select **Inspect folders**. Review the inventory, gaps, space estimate and warnings. Inspection creates no destination. Check the source and destination again before choosing **Create Table copy**.
4. Use **Stop safely** to interrupt. To continue, select **Resume or compare an existing import**, choose the same folders, inspect and select **Resume**. Existing checked objects can be reused. Large source walks and verification can repeat. Changed source identities require fresh review and a new copy.
5. Select **Compare with source** before opening the copy. Close the copy before comparing again. Compare checks the original saved material against its projection and the stored lookup pages. Keep the old data until you have independently checked everything you rely on.
6. Select **Open offline copy**. In **Table → Tables → Browse imported tables**, check historical records, search the available keys and choose **Check native fields** to recheck cold projections. **Review editable Inscriptions** opens the current Table recipe for review. Save it and review the desired fields and range in Timeline to calculate a new index. This is a separate action that needs the underlying inputs.

## How coverage works

| Saved source | How Gateway represents it |
|---|---|
| Headers | Checked header bytes, including the automatic Height and Block Hash views |
| Blocks and standalone sources | Exact retained serialized blocks, checked against the header chain. Gaps, pruned bodies and hash-only positions remain empty. |
| Transaction locator | Original transaction positions and IDs. Checked bodies can also supply native transaction columns and exact searches. |
| Spender and output facts | Input links, output positions, available values and scripts. Selections are independent. |
| Unspent outputs | The old checkpoint's saved outputs |
| Address state | Balances at the saved checkpoint |
| Address history | Saved receipts and spends in their historical positions |
| Sat state | Current ranges at that checkpoint and separate historical records, including saved Satline evidence where present |
| Inscriptions | Saved witness positions, IDs, metadata and bodies as available. Lean scans can lack IDs and bodies entirely. |
| Reveal transaction locator | Reveal-specific lookups, including partial browse results |
| Bitmap | District and Parcel candidates and outcomes by generation, evidence and interpretation. Detached parent evidence does not increase Raw Blocks coverage. Missing required support leaves a claim unresolved. |

Historical numbering, lookup-only records and partial observations stay within their saved scope. They never fill missing Timeline positions. Historical decisions are records of the old rules. They do not authorize new calculations or assert present-day balances, ownership, consensus validity or a winning claim. Rebuild current editable fields through Table. The tool runs no legacy recipe or imported code and carries over no private authentication key, browser session, remote source or Live job.

## Output and limits

The destination is a separate container. `Table import.json` pins the source identity. During staging `Pending Table profile` holds the work. Only successful publication renames it to `Gateway Data`. The copy starts with peers, header downloads and local Bitcoin Core discovery disabled. Existing Gateway installations and their data folders stay in place. There is no in-place merge. Keep the newly created profile intact. Open it through the wizard or use `GatewayClient.exe -data "<new folder>\Gateway Data"`.

- The space estimate is advisory. The converter checks free space as it works and stops below a 128 MiB reserve. An existing, active, overlapping or redirected location can prevent conversion. Avoid editing or moving either folder during the operation.
- A stopped profile needs a complete, valid header prefix. This reader limits headers to 160 MiB. It checks header linkage, work and difficulty and validates available bodies and commitments. It does not execute Bitcoin scripts or rebuild a full consensus UTXO set.
- Native projections use the ordinary Table store, currently up to 64 saved ranges. For additional disjoint selections, the migrator preserves the retained bytes and stores extra transaction and output facts in searchable historical tables. It does not bridge missing heights. A single range is limited to 1,048,576 heights.
- Historical tables are immutable and anchored to the original header chain. Each table allows up to 1,048,576 pages. A page targets at most 8,192 rows or 4 MiB before compression. A single encoded row may reach 32 MiB. A damaged or unsupported record can stop the job. Review the exact error and use the original for recovery.
- A smaller old profile may contain only browse results or checkpoints. Missing facts remain unknown. A lookup hit proves a saved observation within its source, never completeness of a wider range. Indexing from a sparse profile requires the missing blocks if you choose to calculate additional fields.

## Command line

Run from the Gateway app directory. Keep paths quoted. The destination's parent must already exist. The optional `-expected` pins the identity from inspection. `-progress` writes progress to standard error. Use the same source and container for resume and verification.

```powershell
.\GatewayClient.exe table-import inspect -source "E:\Old Gateway data" -destination "E:\Table copy"
.\GatewayClient.exe table-import stage -source "E:\Old Gateway data" -destination "E:\Table copy" -expected "<identity from inspection>" -progress
.\GatewayClient.exe table-import resume -source "E:\Old Gateway data" -destination "E:\Table copy" -progress
.\GatewayClient.exe table-import verify -source "E:\Old Gateway data" -destination "E:\Table copy" -progress
```

Use the resume command only if staging was interrupted. The GUI uses a temporary local port. Exit the wizard when finished.
