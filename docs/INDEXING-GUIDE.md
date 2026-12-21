# Gateway 0.8.0 RC8 · Core indexing field guide

**Windows · Bitcoin mainnet · 16–21 December 2026**

This guide covers all 11 index and service families available in Gateway 0.7.9, plus inscription metadata as a twelfth core requirement. It follows the data from a selected block header to a saved field, a state calculation or a registration decision. The final section covers optional protocols.

**Recommended first run.** Verify the small control ranges below. Then leave one fixed, resumable job running. For the widest useful historical coverage, keep Headers syncing and backfill Raw Blocks from genesis in measured batches. For a quicker test of the new fields, run a bounded group of recent witness blocks instead. Full-chain UTXOs, complete sat tracking and validated Bitmap Parcel history have independent limits. A green header bar cannot certify those results.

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

1. Open the RC8 portable folder on D. Keep its executable, portable marker and data folder together. Use one normal Chrome profile for the test. Reopen the same executable and browser profile after a restart. The portable package starts without preloaded chain history.
2. In Gateway **Settings → Storage**, check the index and retained-block locations. Confirm both resolve to the intended drive. Check the free space on that drive again just before starting. The executable’s location alone does not establish where data is saved.
3. In connection settings select the source you intend to test. For a Gateway-only run use direct Bitcoin peers, with no mounted Bitcoin Core data or RPC source selected. Discovery remains available. Verify the selected source in the review. Offline tests can use only data already present.
4. Start with header sync. Allow it to reach the highest block you intend to test. Record the checked tip height and hash, peer estimate, last retained block and the fields already saved. Treat those as four separate observations.
5. Export existing child definitions using **Tables → Export JSON** and export the workbook and index definitions before changing profiles. A recipe export contains rules, not a copy of block history. Keep the profile and its browser origin together. A new hostname, port, profile or cleared site storage can hide a saved recipe.
6. For a bounded job use **Live off**. Look at every armed group and local range, including Raw Blocks. A local bracket overrides Global. Choose **Use global** on tracks that should inherit. Both endpoints are inclusive. For the first run, type `0` and `170` without thousands separators.
7. Keep the computer awake, the drive connected and Gateway open. If the review says the job continues with the browser closed, you can close Chrome. Reopen Timeline to check progress or pause the run. If the review says to keep the page open, leave that tab visible. With Raw Blocks already following the tip, arm another field and press **Play** to review its own range. **Stop fields only** lets Raw Blocks continue.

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

**Raw Blocks** retains complete block bytes. The track starts at the top in either setup. Arm it only when you intend to retain those bytes. Reopen a saved block offline and inspect transaction counts. Heights 0, 1, 2 and 3 should each have one transaction. Height 170 should have two. If a count is unavailable, inspect the source and field coverage first. Do not infer a count of zero.

Use **Fields → Field library → Blocks and transactions** for size, weight, virtual size, transaction counts and output sums. **Block output sats** at 170 should be 10,000,000,000. **Cumulative output sats** through 170 should be 860,000,000,000. These totals include transfers, so they differ from the value in the UTXO set.

## 3–4. Transaction locator, TXIO links, amounts and scripts

Save transaction IDs, previous transaction IDs, previous output numbers, amounts and locking scripts. Add input scripts, witness bytes and script tokens where byte-level inspection matters. The **Outpoints and UTXO inputs** library supplies additional lookup keys and creation rules.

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

## 12. Metadata is part of the core run

**Metadata hex** is the ordered concatenation of tag 5 values. **Content type hex** is the byte representation of tag 1. An inscription’s optional body is separate again. Keep the raw metadata so you can change your interpretation without changing the evidence.

1. Save the witness-based source for `835664`. Run the Inscriptions child table for that height and include **Inscription ID, Metadata hex, Tag pairs hex, Content type** and the transaction and occurrence positions.
2. In **Index → Calculate**, choose that saved source and **Parsed records → Metadata**. Inspect the recipe’s CBOR reader, select the same block as both bounds and calculate. This uses Gateway’s existing parsed-record engine. It creates a separate result. It does not automatically add decoded columns to every Inscriptions tab.
3. Expect three metadata records with positions `3437i0.835664`, `3587i0.835664` and `3973i0.835664`. All three have a name in this sample. The latter two have a first trait. Examine the decoded name, description, edition, first trait and first value. Some keys may be absent.
4. Compare each row’s metadata bytes with its tag 5 values joined in order. The standard paths include `name`, `description`, `edition`, `attributes[0].trait_type` and `attributes[0].value`. Preserve integer text exactly. A missing key, malformed CBOR, an absent tag and an empty byte string are different observations.
5. **Save result** and export JSON. To inspect another attribute, save a copy of the rules and change its reader path. Selecting a second path is useful for a spot check. Expanding arbitrary nested metadata into searchable rows and indexing every attribute still requires more work. A JSON inscription body uses a JSON reader on its body bytes, independently of CBOR.

## Check searches and recovery before the long job

- Under **Coverage & lookups** inspect the actual saved interval for each field. Start with transaction ID, previous transaction ID, output value, inscription ID and content type. Use **Build lookup** where offered. A column can still be searched by scanning saved rows. The status identifies direct scans, indexed searches or both.
- Test an exact text ID, a numeric range and a missing value. Confirm the same results after closing and reopening Gateway. The full table covers compatible saved intervals only. A dash means no value. **Not saved** means the field was outside that row’s saved coverage. Change the value type explicitly if the first visible rows lack a numeric sample.
- Check that overlapping ranges have no duplicate rows. Keep an intentional gap, then fill it and verify that the saved range expands correctly. If an old tab shows different totals, compare its profile, definition, bounds, filters and source revision before trusting either count.
- Try **Pause after chunk** on a Long run. Reopen the same run, recheck its saved prefix and continue. In a supported state job use **Pause and save** or **Save restart point**. Use **Resume** with the same rules and chain. A changed source hash requires investigation.
- Export a small range from the relevant source or result. For **Outputs** at 170, expect three rows in order with 5,000,000,000, 1,000,000,000 and 4,000,000,000 sats. Prefer JSON to preserve long IDs and exact amounts. Export can include rows outside the visible page or search, so check the range in Preview.

## Leave one job running until Monday

**Recommended broad test.** After the control runs, leave header sync on. If Raw Blocks 0–170 are already retained, begin at 171. Otherwise start at the first gap. Set a local, finite end of `10000` for the first batch, disable Live and disarm unrelated fields. Under **Play**, confirm the only intended download, range and D-drive destination. Start the batch, check that the saved end advances, then pause and resume once while you are present. A job that hits its end should stop. There is no guarantee it will occupy the entire weekend.

**For a longer run**, use the first batch to measure disk growth, errors and throughput, then set a larger explicit end you are comfortable storing. For a targeted witness test, pilot a small consecutive interval beginning at `792435` and compare bytes and time per block with the early-history pilot. Modern blocks can be much larger. Use the slowest observed rate and keep headroom for the OS, temporary writes, derived columns and lookups. A capacity warning or unexpectedly broad range is a reason to stop the review. Avoid arming every group with an open end.

**Limits that affect the plan**

| Stage | Decision |
|---|---|
| Bitcoin data | One replaceable selection, at most 512 heights and 64 MiB encoded. Use separate Long runs for reusable sources. |
| Calculation | An ordinary run admits up to 512 blocks. Long runs can span more heights, but calculation memory and output limits still apply. |
| Child fields | Independent finite jobs can split at complete block boundaries. A single oversized block cannot be split. Narrow the selected fields before retrying. |
| UTXOs, balances, sat ranges | Keep the 0–170 control results. Do not stitch independent partial states together and call the result a complete chain snapshot. |
| Saved work | Finite jobs have 64 source and 128 calculation slots per profile. Review existing work before creating many small jobs. |
| Download failures | A finite field job can retry a missing peer response three times. If it stops, note the last verified block and first gap. Restore the source and resume from saved progress. |

For a long-running **Cumulative output sats** test, use a separate pass beginning at 0. Keep the original start, fixed end and recipe when resuming. A running total needs its earlier contributions. Reopening a saved result and selecting **Replay** are different actions. Replay recomputes work.

### Monday handover

Record the build, profile, source and exact block hash for each result. Compare the last successful interval before and after restart. Include the selected field, first unexpected height, expected and observed values, and any error text. Keep the working data until the discrepancy is understood.

| Check | Before leaving | Monday |
|---|---|---|
| Active executable, browser profile and D-drive paths | | |
| Header height, hash and peer estimate | | |
| Job, armed fields, Live setting and exact bounds | | |
| Last verified height, missing intervals, free space | | |
| Control counts, UTXO totals and sat split | | |
| Inscription counts, duplicate IDs, tag coverage and metadata records | | |
| Bitmap selected, rejected and pending evidence | | |
| Lookups used, paused jobs and recovery after restart | | |

## Optional protocols and later work

After the core checks, **Calculate → Parsed records** also offers **BRC-20 messages**, **BRC-420 messages**, **BRC-420 deployments**, **BRC-420 references**, **BRC-2 messages**, **BRC-2 programs**, **BRC-2 withdrawals** and **SRC-20 messages**. For SRC-20 include outputs and locking scripts. A useful comparison is block 792435 with 394 BRC-20 messages across 31 tickers, and block 835664 with four multisig carrier matches. These are parsed records. Token validity, deployment rules, supply, holders and balances need ordered protocol-specific validation.

Other existing calculations include counter ranges, distributing a count, marking outputs and following coloured outputs. Bitmap chain digests, experimental rulesets, complete Satline history, historical inscription numbering and automatic ownership attribution are outside the weekend acceptance criteria. Keep them separate from standard District and Parcel evidence.

For more detail see [Global tables](GLOBAL-TABLES.md), [Child tables](CHILD-TABLES.md), [Timeline](TABLE-TIMELINE.md), [Secondary indexes](TABLE-SECONDARY-INDEXES.md) and [Release checks](TESTING-0.8.0.md).
