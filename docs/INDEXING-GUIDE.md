# Gateway 0.8.0 RC9 · Core indexing field guide

**Windows · Bitcoin mainnet**

This guide maps the 11 index and service families from Gateway 0.7.9 to the current Table tools. The exercises use public Bitcoin data. They describe how to inspect and build data in a new profile. Import of an earlier profile requires a separate migration review.

**Recommended first run.** Start with a small range and use the controls below to inspect the results. See [Timeline](TABLE-TIMELINE.md) for how Blocks, extraction, expansion and index retention work together.

### Follow one field

Suppose you want every output of block 170. Select **Outputs → Value (sats)** with the Blocks parent off. You have asked to retain amounts and their original row positions. Press **Play** and review the source. Open **Browse indexed data → Outputs** after the run. Sorting those three outputs preserves the original transaction and output numbers.

Turn on **Blocks** before collecting a different range if you want the whole block. An expansion arranges selected native bytes in columns while retaining the rest. Stored count coverage follows the available blocks. An additional formula output uses its own column. Neither a display label nor an extra calculated column changes the Bitcoin byte order.

To reuse an earlier result, keep its compatible formula in the active recipe and select the new field. Gateway checks the required row scope, saved coverage and definitions. Missing rows can require the original block. A receipt can detect changes to a saved file. For independent confirmation of its Bitcoin content, obtain the verified input and recompute the result.

## Choose the right control

| When you want to… | Use this in Gateway | What persists |
|---|---|---|
| Check the chain and its tip | **Status** and the header sync setting | Selected, checked headers. Peer height is an estimate. |
| Choose what to calculate or retain | **Table → Fields** and the **Timeline** below Table | Armed fields acquire coverage when you start a run. Adding a formula alone saves the definition. |
| Define one or more records per parent | **Table → Tables → Child table editor** | A browser-local definition with editable JavaScript functions and formulas. |
| Reuse the same Bitcoin inputs for several calculations | **Table → Index → Long runs** | A named source with a fixed range and verified chunks. **Bitcoin data** offers a smaller replaceable selection. |
| Produce historical state or parsed records | **Table → Index → Calculate** | A calculation over one selected saved source. Choose **Save result** to keep the output. |
| Browse a whole level across ranges | **Table → Tables → Browse indexed data** | Choose a level or custom child table and **All fields**. The tab combines compatible, saved ranges. |
| Accelerate a search | **Coverage & lookups** on the open table | A secondary lookup over existing column values. Building it cannot recover absent values. |

The **Block range** at the top of a global table limits the rows you see. The brackets **on Timeline** control the blocks a job processes. Opening a block, zooming or filtering a table changes the view. Confirm the actual job bounds in **Play** before pressing **Start**.

## Prepare the Windows run

1. Open a fresh RC9 portable folder. Keep the executable and portable marker together. Use one Chrome profile and reopen the same executable and browser origin after a restart. The portable package starts without preloaded chain history.
2. In Gateway **Settings → Storage**, check the index and retained-block locations. Confirm both resolve to the intended drive. Check the free space on that drive again just before starting. The executable’s location alone does not establish where data is saved.
3. In connection settings select the source you intend to test. For a Gateway-only run use direct Bitcoin peers, with no mounted Bitcoin Core data or RPC source selected. Discovery remains available. Verify the selected source in the review. Offline tests can use only data already present.
4. Start with header sync. Allow it to reach the highest block you intend to test. Record the checked tip height and hash, peer estimate, last retained block and the fields already saved. Treat those as four separate observations.
5. Export existing child definitions using **Tables → Export JSON** and export the workbook and index definitions before changing profiles. A recipe export contains rules, not a copy of block history. Keep the profile and its browser origin together. A new hostname, port, profile or cleared site storage can hide a saved recipe.
6. For a bounded job leave **Live** off. Check Blocks and each selected range. Local brackets override Global. Choose **Use global** on tracks that should inherit the shared marks. Endpoints are inclusive. For the first run type 0 and 170 without thousands separators.
7. Keep the drive connected and Gateway open. The review identifies jobs that continue with the browser closed. For those jobs reopen Timeline to check progress, pause or stop. With Blocks already following the tip, select another field for expansion. **Stop fields only** lets capture continue.

## The four control ranges

| Inclusive heights | Primary question | Known check |
|---|---|---|
| `0–170` | Do the basic chain, money, UTXO and sat calculations agree? | 171 blocks, 172 transactions and 173 outputs. Block 170 includes the spend of the block 9 payout. |
| `792435–792438` | Do global inscription rows, content filters and the first District work? | 877 + 127 + 830 + 986 = 2,820 inscriptions. Exact content type `image/png` returns 483. |
| `835664–835664` | Does CBOR metadata resolve independently of the content body? | Three metadata records, starting at transaction 3437, occurrence 0. |
| `841922–841922` | Can the engine preserve separate inscriptions in one witness? | Transaction 2006, input 0, witness 1 has two rows. Joined body lengths are 7,328 and 365 bytes. |

Use `843701–843701` separately for the Parcel missing-evidence test. Sampling a later block is useful precisely because the result must stay unresolved. Do not convert a gap into an empty interval.

## Save reusable sources before calculating

1. Choose **Table → Index → Long runs → New run**. For heights 0 through 170, select **All fields**. This small control includes Headers, Raw blocks, Transactions, Inputs, Outputs, Amounts, Locking scripts, Input scripts, Witness items and Instructions. Use it once to test the entire path. Saving every source and derived column over the whole chain is much more expensive.
2. Choose **One chunk**, inspect the verified range and source, then **Start run** if any blocks remain. If the dialog requests missing data, review the source before proceeding. Check that the verified end is 170. Select that specific run in **Calculate**. Source verification and a finished calculation each have their own progress.
3. Create separate later sources for the inscription, metadata and Parcel checks. The minimum for a witness-based parsed recipe is **Headers, Transactions, Inputs, Witness items**. Add **Outputs and Locking scripts** for output carriers. Retain raw blocks only where you want exact serialized bytes or later reprocessing.
4. A source can serve several recipes. In **Calculate**, check **Saved data**, choose **Recipe** and, where offered, **From block** and **As of block**. Run **Calculate**, inspect the chosen output table, then **Save result**. Change one option at a time and give edited rules a distinct name. Use **Save rules** if you need a portable copy of the recipe.
5. If a saved range is unavailable after a restart, open it in **Long runs** and recheck it before calculating. When the smaller **Bitcoin data** view offers **Replace range**, stop and check which results still depend on that selection. A separate long run protects the earlier range.

## 1–2. Headers, block hashes and raw bytes

Use **Headers Only** for the lightest chain check. Both startup modes check headers first. Table reads Version, Previous hash, Merkle root, Timestamp, Bits and Nonce directly from the verified 80-byte record. The position identifies the one header in a block. There is no extra Header ID to index.

Open **Browse indexed data → Headers**. Check Genesis at height 0 and a recent header. Compare the last checked block hash with Table at that exact height, even if the peer estimate has just changed. A page of 30 consecutive heights from genesis spans 0 through 29.

Arm the **Blocks** parent for full retention. Reopen a saved block offline and inspect **TX Count**. Heights 0, 1, 2 and 3 should each have one transaction. Height 170 should have two. If a count is unavailable, inspect source and coverage. An unknown count must stay unknown.

Use **Fields → Field library → Blocks and transactions** for size, weight, virtual size, transaction counts and output sums. **Block output sats** at 170 should be 10,000,000,000. **Cumulative output sats** through 170 should be 860,000,000,000. These totals include transfers, so they differ from the value in the UTXO set.

## 3–4. Transaction locator, TXIO links, amounts and scripts

Keep transaction IDs, previous transaction IDs, previous output numbers, amounts and locking scripts for the following exercise. Add input scripts, witness bytes or script tokens where byte-level inspection matters. Transaction numbers come from their original order. Offset is optional. Choose an explicit TX ID lookup under **Indexes** for fast ID searches.

1. In **Browse indexed data → Outputs**, set the viewing range to block 9. Choose transaction 0, output 0. It pays 5,000,000,000 sats.
2. Choose **Related… → Spending inputs**. Expect block 170, transaction 1, input 0. Follow **Referenced output** back to block 9. The join uses both the previous transaction ID and output number.
3. In **Transactions**, search the spending ID as exact text. Open **Outputs in TX** and expect 1,000,000,000 and 4,000,000,000 sats in order. The coinbase output is a separate transaction.
4. Click an amount heading to open that field alone, then **All fields** to return. Original positions must survive filtering, sorting and projection. Keep duplicate transaction ID occurrences visible by block and position.

A missing spend in a partial input table means the spend status is unknown. A missing amount differs from zero. An empty script differs from a script that has never been saved.

## 5. UTXO membership at an exact height

Use **Calculate → With full history → Unspent outputs** on the continuous source beginning at height 0. Run through 169 and inspect the block 9 outpoint. Repeat through 170. Save or export each observation before replacing a result.

| At the end of block | Live outputs | Total sats | Block 9 payout |
|---|---:|---:|---|
| 0 | 0 | 0 | Genesis is excluded |
| 9 | 9 | 45,000,000,000 | Present |
| 169 | 169 | 845,000,000,000 | Present |
| 170 | 171 | 850,000,000,000 | Spent, with both replacement outputs present |

Read **Live** for the selected snapshot and **History** and **Spends** for how it changed. Inspect height, outpoint, amount, coinbase flag and script at the same selected hash. An immature coinbase can appear in the UTXO set before it is spendable. These tests check the projection over known history. Gateway does not independently perform all Bitcoin Core consensus, script or maturity checks.

**Scale limit.** Ordered state has a combined 180,000-record or 48 MiB budget. Its checkpoint has a 32 MiB limit. Several records can arise from a single transaction. The short run passed. A full-chain UTXO set needs a larger, recoverable state store and comparison against an independently verified Bitcoin Core snapshot at the same block hash.

## 6–7. Address history and current balances

Add the **Payment destinations** fields. Keep Script type, Payment address, Bare public key, Destination, Payment sats and the output position. Early public-key outputs can have a destination without a conventional address. Keep the original script for anything the decoder cannot classify.

Use **Calculate → Selected blocks → Address payments** to list receipts. Find the block 9 payment by its actual destination and save the result. Under **With full history → Address balances**, compare 169 and 170. Follow the outgoing spend and compare the new payments at 170. Account for change returning to the original destination. The old payment remains in history even after the outpoint leaves the live set. A recent slice only establishes payments inside that slice.

## 8. Sat issuance, ordered ranges and movement

**Fields → Field library → Sat issuance** gives the new subsidy, first and last sats, issuance offsets, names and rarity. For later locations, choose **Calculate → With full history → Ordered output ranges**. Use **Range movements** to inspect transfers and **Follow the spend from block 9** to isolate the control case.

The interval includes its start and excludes its end. The block 9 payout held `[45000000000, 50000000000)`. At 170, transaction 1 split it into `[45000000000, 46000000000)` on output 0 and `[46000000000, 50000000000)` on output 1. Reverse-search sat `45999999999` and then `46000000000`. The first sits at offset 999,999,999 of output 0. The next sits at offset 0 of output 1.

A separate synthetic fee check accounted for two claimed fee sats and one unclaimed sat. The issuance formulas alone cannot follow fees, locate later spends or bind inscriptions. These ordered calculations need continuous input history from genesis or a matching saved checkpoint. Allocation rules are configurable. The interval allocator itself is built into the existing Table runner.

## 9. Inscriptions and the reveal transaction

1. In **Table → Tables**, choose **Inscriptions example**. A new example gets a distinct name if you already have Inscriptions. Keep your existing definition so it can still open its own saved results. Use **Find a field** to inspect any formula, then **Functions for this table** to inspect its helpers. Filtering the list does not remove fields.
2. Check **Parent rows → Witness items**. The count expression produces one row per complete envelope in a candidate script. One witness may produce zero, one or many rows. A lone `ord` push is insufficient. Choose **Check formulas → Save table**.
3. In Timeline expand **Blocks → Transactions → Inputs → Witness items** and the saved child name. For the control range, arm all 46 fields to inspect the complete supplied recipe. To minimize long-run storage, arm only the columns needed for your queries. Saving the definition alone does not index rows.
4. Set a local range of `792435–792438`, Live off. Review the fields, data source, block bounds and lookup work under **Play**. Select **Start**. If you separately collect only a subset of fields, the other columns will have partial coverage.
5. Open the named table in **Browse indexed data → All fields**. Use **Show all rows** if you arrived via one witness. Compare 2,820 rows across four blocks. Build a lookup for **Content type** and search for `image/png` as exact text. Expect 483 matches. Search an **Inscription ID** as text and follow **Related…** back to its transaction and witness.
6. Repeat the child run at `841922`. Search for the following second inscription ID.

```text
5955a1d5dc4492bbd68838df50447b0a010713c5d656536462b62441d964fa9bi1
```

Expect transaction 2006, input 0, witness 1, occurrence 1 and 365 body bytes. The first occurrence at that witness has 7,328 bytes. Try sorting, reopening and searching again. An occurrence counts within its witness. The suffix after `i` counts across the reveal transaction in source order. Neither is the historical inscription number.

### What the 46 fields cover

| Field group | What to inspect |
|---|---|
| Identity and position | Inscription ID, reveal transaction ID, block height, transaction number, input, witness, envelope number and transaction ordinal. Script offset is relative to the witness script. Block offset is relative to the serialized block. End exclusive points just past the envelope. |
| Content | Content type and encoding, body presence, first body push offset, byte length and SHA-256 of the joined push values. A body can be absent. An empty body has length zero. |
| Tags 1, 2, 3, 5 | Declared type, little-endian pointer, ordered parent references and count, joined metadata hex. A parent ID is a declaration. Verify the spend separately. |
| Tags 7, 9, 11, 13 | Metaprotocol, content encoding, delegate and rune commitment. A delegate may point elsewhere for content. A commitment alone cannot establish that a rune was etched. |
| Tags 17, 19 | Joined properties bytes and the declared property encoding. Properties and inscription metadata are separate data. |
| Tags 15, 66, 255 | The two no-op tags and explicit unbinding tag. **Unbound by tags** also covers unrecognized even fields. It cannot determine every reason an inscription might be unbound. |
| Evidence and errors | Original tag numbers, ordered tag pairs, raw hex companions, overflow storage, envelope summary and flags for duplicates, incomplete fields, push-number instructions and stutter. Unknown bytes stay inspectable. |

If you need the entire content, add this field **before saving a new definition**. Keep a distinct recipe name for this heavier projection.

```text
Body hex = ORD_BODY(data, [Body pushes offset], [End exclusive])
```

This joins the pushed byte values in order and excludes the push instructions. It does not decompress content or execute it. The default size and hash are sufficient for most comparisons. Avoid saving large content twice unless the extra copy serves a specific purpose.

The 13-block check compared 8,093 envelopes from 7,761 witnesses with an independent reader, including one witness holding 100 inscriptions and 16 inscriptions without inline bodies. All 46 fields and opt-in body bytes agreed on that sample. Two edge cases remain. Gateway checks control-block length and version more strictly than the [ord reader](https://github.com/ordinals/ord/blob/5a0d2d770bac965de52763e11958d43063239c02/src/inscriptions/envelope.rs). Text containing an embedded NUL returns an empty display result with its original hex retained. See the [Ordinals field definitions](https://docs.ordinals.com/inscriptions.html#fields).

## 10. Bitmap Districts

Choose **Index → Calculate → Parsed records → District claims**. Start at `792435`. For the first pass set the end to that same height. Inspect the records in original order. The source has 3,139 transactions and 877 inscriptions. Expect one selected District registration, District zero, at transaction 953, occurrence 0.

| Check | Expected evidence |
|---|---|
| Position | `953i0.792435` |
| Claim body | `0.bitmap`, hex `302e6269746d6170` |
| Content type | `text/plain;charset=utf-8` |
| Inscription ID | `86539aff946c437af8088955827b7e6ff48fc6192836d4071b697b5359b7a732i0` |

Keep the original ASCII body and its content hash. Inspect the district number, reveal position, eligibility, selection status, reason and winner reference. A District uses canonical decimal text followed by `.bitmap`. The height being claimed must be eligible. A declared charset cannot repair incorrect body bytes.

For a first-winner claim the earlier history matters, including blocks with no matching claims. Rerun on isolated block `835664` without the prefix. The result should be partial, with no selected winner. If the interface asks for the missing prefix instead, preserve that warning. A matching string alone is insufficient evidence.

## 11. Bitmap Parcels and parent provenance

Choose **Parsed records → Parcel claims**. A candidate has the form `transaction.district.bitmap`. For the control candidate `0.0.bitmap` inspect block `843701`, transaction 1362, occurrence 0. Its reveal is in input 1. The parent spend is in input 0. This exercises a real case where the two inputs differ.

To check a claim, retain the following evidence together.

1. The selected District and its original inscription ID. Preserve every parent tag, including additional parents.
2. The parcel’s transaction number and the selected target block’s hash and transaction count. The number has to be within that block.
3. Evidence of the parent’s location before the reveal and the input spending it **in the claimant’s transaction**. Another transaction in that block is insufficient.
4. Earlier candidate history from `792435`, the applicable rules and the first eligible claim for the same pair.

The archived test verified 11 parent movements. The parent reference checked out, but the registration stayed **pending** because the evidence could not exclude an earlier winner. An ordinary match run cannot supply all the external funding, target and pre-block location evidence by itself. Save the pending result and identify the missing evidence. Do not promote it to registered ownership. This is a remaining gap against the validated 0.7.9 Parcel feature. See [Ordinals provenance](https://docs.ordinals.com/inscriptions/provenance.html).

## Migration notes

The Inscriptions recipe can retain native evidence such as tag bytes and the positions of envelopes. Keep any original interpretation rules when comparing older records. Protocol-specific examples outside the migration scope are set aside for later review. The function editor and custom tables remain available.

Inspect the originals in their own profile. Full body, lean position and lookup-only data carry different information. Missing District or parent evidence leaves a Parcel pending. Preserve pending and experimental results separately from validated results.

## Check searches and recovery before the long job

- Under **Coverage & lookups** inspect the actual saved interval for each field. Start with transaction ID, previous transaction ID, output value, inscription ID and content type. Use **Build lookup** where offered. A column can still be searched by scanning saved rows. The status identifies direct scans, indexed searches or both.
- Test an exact text ID, a numeric range and a missing value. Confirm the same results after closing and reopening Gateway. The full table covers compatible saved intervals only. A dash means no value. **Not saved** means the field was outside that row’s saved coverage. Change the value type explicitly if the first visible rows lack a numeric sample.
- Check that overlapping ranges have no duplicate rows. Keep an intentional gap, then fill it and verify that the saved range expands correctly. If an old tab shows different totals, compare its profile, definition, bounds, filters and source revision before trusting either count.
- Try **Pause after chunk** on a Long run. Reopen the same run, recheck its saved prefix and continue. In a supported state job use **Pause and save** or **Save restart point**. Use **Resume** with the same rules and chain. A changed source hash requires investigation.
- Export a small range from the relevant source or result. For **Outputs** at 170, expect three rows in order with 5,000,000,000, 1,000,000,000 and 4,000,000,000 sats. Prefer JSON to preserve long IDs and exact amounts. Export can include rows outside the visible page or search, so check the range in Preview.

## After a restart

Compare saved ranges, the selected header hash and the final complete row of each requested field. Confirm that a stopped job stays stopped. A Live job can be ahead of one of its expanded columns. Check the oldest unfinished range before making retention changes. Keep full history if rebuilding from peers is impractical. Export the workbook, index definitions and custom child tables before moving to a different browser profile.
