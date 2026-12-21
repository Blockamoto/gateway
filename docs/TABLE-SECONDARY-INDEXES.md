# Secondary indexes in Table

For a cross-range view of a level or field, see [Global tables](GLOBAL-TABLES.md). You can build a lookup in **Coverage & lookups**. A named tab takes precedence over an automatic lookup for the same field.

Use **＋** on the left of the page controls to create an index tab. Pick the level and the field, name the tab, and choose whether to **Build automatically when this field is indexed**. You can do this in an empty recipe. The tab stays on **Waiting for data** until a compatible source is available.

- Switch between **Table** and your named tabs at the bottom of the grid. Returning to Table preserves the open rows, filters and page. In an index, use **Table** beside a match to inspect the original row.
- For an automatic index, arm the field in Timeline. **Play** lists the indexes that will be built when you press **Start**. The lookup covers the complete saved source for that field, even when the track selects a narrower part of it. Saving a compatible field from the Index dialog can also build the lookup. No tab can start an indexing job, arm a hidden field or authorize downloads by itself.
- For a manual index, choose the source and **Build index** when you want it. You can search the saved rows before building. Turning off automatic building controls creation on new sources. Existing lookups continue to follow changes to their source. **Edit index** changes the tab name or setting. Removing the tab leaves existing files and primary rows in place.
- **Recipes → Export JSON** includes the tab names, selected fields and automatic settings. Import reviews them before replacing the open recipe. No block data, index contents, local file references, verified status, armed selections or peer permissions travel with the tabs. Adding or renaming a tab changes the portable package hash while preserving the formula fingerprints and any valid saved calculations.
- A tab follows the original field. A calculated column called Block hash cannot replace the Bitcoin block hash. A formula result must match the active recipe or the exact field and its dependencies. Remove the tab before removing or renaming its underlying field.

## Try it before saving any data

1. On Table, choose **＋ → Outputs → Value (sats)**. Name the tab **Amounts**, leave automatic building on, and save it.
2. In Timeline, arm **Blocks → Transactions → Outputs → Value (sats)**. Select 0–170. Press **Play**. Look for **Secondary index · Amounts** before pressing **Start**.
3. Open **Amounts**. If there are multiple saved sources, select blocks 0–170. Search **Equals** for `4000000000`. The match is block 170, transaction 1, output 1. Choose **Table** beside it to return to that position.
4. Try **Equals** for `420` on the same source. With complete coverage, there are zero matches in these 171 blocks. On a partial source the answer covers only the displayed ranges.

## Filter, arrange and download results

Use the three-line button beside a column name to set a filter or a direction. Click a heading to sort by it. For example, filter **Block** to 151–170 and **TX index** to a minimum of 1. With output amounts saved over 0–170, only two rows remain, the 10 BTC and 40 BTC outputs in block 170. **Clear filters** restores the other rows. Row positions always refer to the original Bitcoin data.

Drag a heading to change its position. You can also open its dotted handle to move or hide it. In that menu, choose **Show** beside a hidden column to bring it back. The **Inspect** control stays anchored. Each tab has its own local column settings. Changing the order leaves the recipe, field hierarchy and Timeline in place.

**Export JSON** and **Export CSV** include all matches across every page in the chosen sort order. The download includes the visible data columns from left to right. Keep the block and position columns visible if you plan to find a row again. **Inspect** is a control and has no data in the download. CSV protects spreadsheet-sensitive text. JSON preserves the typed values and includes the selection, row count and source revision.

For partial coverage, read the checked spans before choosing **Export checked rows only**. The filename includes `partial`. Use JSON for a record of the gaps, especially for a search with no matches. CSV contains only the headings and data. A changed selection, stale source or oversized export requires a new search or a narrower range. The export limits are 150,000 rows and 64 MiB, including a separate budget for collecting the matches.

## Manage saved indexes

Use **Table → Index → Secondary indexes**. Select the saved source, table and field. Search once or choose **Build index** to keep a sorted lookup for later. You can use the same search and order in either case. The line above the results says whether Gateway scanned the saved rows or used the index.

A lookup belongs to one saved source. For instance, an amount index on a 171-block source answers questions about those 171 blocks. It makes no claim about a gap, an overlapping source or the rest of Bitcoin. The advanced dialog also works without a named tab. Use **Remove** here to drop a saved lookup while preserving its source rows.

## Try it on blocks 0–170

1. Save **Bitcoin data** for blocks 0 through 170 with **Transactions**, **Outputs** and **Amounts**. You can also use a verified long run containing those fields.
2. In **Secondary indexes** choose that source, **Outputs** and **Value (sats)**. Choose **Range** and **Integer**. Set the lower bound to `1000000000` inclusive and the upper bound to `5000000000` exclusive. Use descending order.
3. Search. The first row represents 40 BTC at block 170, TX index 1, output 1. The second represents 10 BTC at block 170, TX index 1, output 0. **Table** jumps to the original position when there is a block location.
4. Choose **Build index**. Repeat the search and compare the two positions. Choose **Equals** and search for `5000000000` to see 171 matches for exactly 50 BTC. Page forward and backward. Search for `420` to see an example of a checked range with zero matches.
5. Close Gateway, reopen it and recheck the primary source if prompted. Search again. **Remove** asks for confirmation and leaves the saved Bitcoin rows intact.

To try a formula column, save **All fields** in Bitcoin data for the same range. Open **Fields → Field library** and add **Cumulative output sats** with its two dependencies. In **Index → Calculate** run **Current Table formulas** on the complete range and save the result. Back in **Secondary indexes** choose that calculation, **Blocks** and **Cumulative output sats**, then search for exactly `860000000000`. A saved result can be inspected before replay. Use **Calculate → Replay** to verify it in the current session. Building a lookup never runs an imported function or upgrades a saved result to verified.

## What the lookup covers

| Source | Row address | Change handling |
| --- | --- | --- |
| Bitcoin data | Original positions in the saved range | Replacement or backfill checks field coverage and refreshes previously chosen columns. |
| Long run | Verified chunk and row | A fully checked prefix remains searchable when a run is active or blocked. After a restart some sources require a recheck. |
| Live data | Original location within an immutable part | An append reuses keys from retained parts. An expiring part loses its pointers in this window. |
| Saved calculation | Receipt, table and row | Works with custom formula columns and scalar fields on match, projection and snapshot rows. Each saved receipt has its own revision. |
| Live calculation | The selected saved receipt | A different receipt is a separate source. Rolling expiry removes the lookup with its receipt. |
| Block hashes | Height within the checked hash range | The current rule, header selection and saved revision must match. |

A row has at most one key per selected field. Integers use exact signed order including values larger than JavaScript's safe integer range. Text is case-sensitive in UTF-16 order. Boolean false sorts before true. In a mixed column, integers precede text, then booleans. A typed range includes only that type. Missing values produce no key. Zero, false and empty text each have their own key. Row totals and key totals can therefore differ.

Search supports equality, open and closed range ends, one-sided bounds and ordered browsing. Ties use the part's original position followed by the row ordinal. Descending order reverses both. The match count covers all pages in the checked source. Missing values are counted separately. Page cursors are bound to the source revision, column, bounds and direction. Changing any of those requires a fresh first page.

A partially saved field shows **Partial coverage** with the checked spans. Its result count says **in checked blocks** even if no rows match. For example, with only blocks 0–39 and 110–170 saved, zero matches tells you nothing about blocks 40–109. A short Bitcoin data save can have different gaps for amounts and scripts. A long run can have a checked prefix and a later target. A source with no checked rows cannot answer a search. A historical calculation still requires its complete input history. A missing block can let you search saved amounts while leaving a cumulative total unknown.

When several saved runs contain the same field, choose one in the tab. Gateway keeps their revisions and coverage separate. It never adds overlapping sources together. A single chosen run can contain many chunks. A cold source may need **Index → Long runs** to recheck the saved chunks. Use **Refresh** on the tab after rechecking. If a complete and a partial lookup are both ready, Gateway prefers the complete one on first open. You can select either source.

## Storage, refresh and cost

The design follows the [IndexedDB index and primary key model](https://www.w3.org/TR/IndexedDB-3/#index-construct). Gateway keeps a local, portable file per indexed field and source part. Each entry holds a type-preserving search key and a row number. The selected column's values therefore consume extra disk space, especially for long scripts. Other columns, complete blocks and inscription bodies are not copied into an ID lookup.

- An initial build reads the available local column. It never requests blocks, recalculates a workbook or reorders the source. Large sources publish progress in batches. A paused build can be resumed.
- A scan examines the chosen field in primary order and keeps a bounded result page. An indexed query seeks into each sorted part, merges the best matches, and reopens the relevant primary rows to check the keys and produce the locations. Work still depends on the number of parts and the cost of source verification. A small fixed range or a saved calculation can still require reading and verifying its entire file.
- Lookup files have a checksummed directory and independently checked pages. A damaged page fails when read. Rebuild the lookup to regenerate keys from the current source. The ordinary source checks in the [Timeline guide](TABLE-TIMELINE.md#reading-saved-results-after-a-restart) still apply. For large, append-only runs, Gateway saves a directory page for every 256 completed pieces and groups pages in sets of 64. Existing lookups remain readable. When reliable bounds are available, the search can skip pages outside the requested values. A broad search or sorting by another column may still need many primary rows. Narrow the selection if the request times out.
- Each previously selected lookup updates after the primary save. The primary commit is authoritative. If a refresh cannot finish, older keys cannot answer the new query. Gateway scans the current data or asks you to recheck the source. A partial build never answers a complete lookup. A conflicting edit in another tab requires a refresh.
- One encoded key can occupy up to 1 MiB and one part can hold up to 128 MiB of key bytes. Each source supports up to 1,024 lookups. Search pages contain up to 50 rows through the local endpoint and 10 in the editor. These limits are independent of the export limits.
- Uniqueness constraints, multi-entry array keys, arbitrary compound keys and a single index spanning unrelated saved sources are outside this first version. A complete export in block order can still read the primary rows directly.

## Local interface and a future independently verifiable API

The local-only endpoint `POST /api/v1/table/secondary` accepts JSON. `sources` lists saved revisions, `describe` lists eligible fields and existing indexes, `build` creates or resumes one, `remove` drops a reviewed lookup, and `filter` searches. Changes require the prior catalogue tag, or the empty string for a new index. This interface has no peer-fetch or external serving capability.

A filter response identifies the requested table and field, exact source revision and covered heights. The response includes `coverage` as inclusive spans, `partial`, and `target_to`. On a sparse Bitcoin data source, `describe` includes `field_coverage` keyed by table and field for each column that has holes. A listed column without that override covers the full fixed interval. The filter reports coverage for the selected field. Each match includes its typed key, immutable source part revision, original ordinal and any row coordinates available in the primary. The query digest binds the filtering rules and order. The client can use it to reject a page from a different request. These identifiers support consistency checks within Gateway. A remote party could fabricate its own consistent-looking files.

For a future 0.9 API, distinguish four separate checks.

| Claim | Evidence a client would need |
| --- | --- |
| This output exists | An independently accepted block header, the original transaction and a valid transaction inclusion path, then a check of the output position and amount. The [Bitcoin block header reference](https://developer.bitcoin.org/reference/block_chain.html#block-headers) explains the transaction commitment. |
| This inscription was recognized under these rules | The relevant input, the [witness commitment](https://bips.dev/141/#commitment-structure) and the exact parsing rules. An ordinary transaction ID alone cannot authenticate witness content. |
| This computed value follows from the chosen data | Versioned function, formula and recipe identities, all required inputs or an independently justified starting state, and deterministic replay or a proof of that computation. |
| This range contains every match, including a claimed zero | Independently established coverage for the full interval and rules. An authenticated ordered structure could support range and absence proofs only if the client can independently verify how its root was derived from the selected chain. |

A Bitcoin header has no commitment to an arbitrary Gateway column. A root supplied solely by the same server would leave the completeness question open. Keep local and remote interfaces separate until a verifier can detect omitted rows, changed order, fabricated keys, mixed revisions, missing history and forks. Include proof format versioning, bounded requests, cancellation and a clear distinction between verified answers, partial answers and unavailable evidence.

## Reproduce the checks

Run `python -B scripts/test-table-offline.py` from a development checkout for deterministic tests. For the connected Windows test, run `python -B scripts/test-table-track-connected.py --client PATH_TO_CLIENT --headers PATH_TO_HEADERS_BIN --secondary` with Playwright installed for Node. The runner uses its own temporary profile, connects to peers and withholds the public block sample before the second launch.
