# Gateway 0.8.0 RC9 · What changed

This is the first RC9 testing pass. The [implementation brief](RC9-BRIEF.md) records the decisions. The [0.7.9 guide](../Gateway-RC9-079-Scope-Guide.md) separates the retained capabilities from the migration work still to come. Look for the build revision beside the portable client.

## Read this first

**Blocks controls what you keep.** With Blocks armed, select the fields you want arranged as columns. They follow the parent’s Live setting. The remaining data stays available. Leave Blocks off to keep selected fields independently. Each field then has its own Live choice.

**Table defines what to calculate.** One formula can use the result of another. The job reads the inputs it needs, runs the functions and collects the requested field. You can create a child table wherever its recipe has the necessary parent data.

**Indexes controls how to search.** Opening a global view, choosing an ID-like field name or importing a tab creates no search files. Add an index when you want a saved key lookup. Choose Live explicitly for future updates. Every saved lookup is listed, including one whose tab has been closed.

## Walk through a real example

Use a writable portable folder and a small checked range. A new profile needs headers first. The two examples below use public mainnet blocks 168 through 170. Do them in separate empty test profiles if you want to compare stored data.

1. Choose **Table → Timeline**. Turn on **Blocks**. Select **Transactions → Outputs → Value (sats)** and **Locking script** for expansion. Leave Live off and set the range to 168–170.
2. Press **Play**. Check the source and space review. **Start** can obtain missing blocks when direct peer retrieval is enabled. Once the run completes, open the output rows. Block 170 has three output amounts, in order, of 5,000,000,000, 1,000,000,000 and 4,000,000,000 sats.
3. Open Outputs globally. The same rows are available without a second table copy. Use **＋** beside Table to define an index on Value (sats). A manual build uses the saved rows. Search for `4000000000`. The position is block 170, transaction 1, output 1.
4. Try disarming Blocks. **Cancel** keeps the selection. **Keep existing data** ends future full-block retention and preserves the earlier range. Selected fields continue as extractions. Removing existing blocks requires a separate confirmation. Use disposable data for that check.
5. For the other path, start with **Blocks** off. Arm only Value (sats) and save the same range. In Table create the Outputs formula `Adjusted = value_sats + 20`. Save it from Timeline. Leave that definition available, create `Doubled = Adjusted * 2` and select just Doubled. The earlier field can supply it on compatible ranges. Both names are examples you type yourself.

## What the files mean

| Choice | Stored representation | How to read it later |
|---|---|---|
| Full, unexpanded | Verified block bytes and the archive directory | Open the block and parse as needed. |
| Full, expanded | A reversible arrangement of the same bytes, plus the layout and checked range records | Restore Bitcoin order when opening a full block. Original ordering supplies hierarchy. No separate per-transaction locator map is required. |
| Extracted | Selected columns with ordered counts, parent positions and evidence | Read a field on its own. Missing native bytes need another source. |
| Calculated | Recipe, source revision, result and its original row positions | Check stored integrity. Replay when matching inputs are available. |
| Search index | Key and a reference to the source row | Return to the original position. Removing the lookup leaves the rows available. |

The full-block layout moves selected bytes once. It keeps the count prefixes needed to reconstruct exactly, including empty scripts and witnesses. Rewriting a segment can temporarily require room for both versions. Some reads still reconstruct and parse the block. Expansion alone makes no guarantee of faster queries.

Compatible native selections share row boundaries when written together. Across separate non-rolling runs, matching larger layouts can share a checked object. Small and rolling layouts retain inline counts. Calculated receipts and native files use common positions with distinct physical encodings. Bookkeeping, optional lookup keys and independently saved results still cost space. There is no claim of zero redundant metadata across every possible recipe.

### TX Count, order, Offset and ID

- Headers provide the checked chain. The encoded TX Count follows the 80-byte header and becomes available with a retained body. A count-only extraction uses four payload bytes per block, plus its share of the receipt.
- Table keeps the original zero-based ordinal through `POSITION()`. The Timeline offers Offset. An explicitly saved offset needs four payload bytes per transaction. The ordinal can also guide a scan of a known block.
- A saved transaction ID needs 32 payload bytes. An explicit ID lookup adds a way back to the matching rows. Selecting a count or output amount alone does not request this directory.
- The earlier estimates of 792 GB for the example archive, 1.23 TB for an RC8 field set and 1.72 TB including script tokens describe the design discussion. They are unsuitable as RC9 capacity estimates. Contents, row counts and access choices vary by range.

### Identity and reuse

The editor retains exact source fingerprints for approval. A separate calculation identity resolves named references, argument positions and dependencies. Equivalent renames can compare equal under this normalization. It neither proves equivalence of arbitrary programs nor authorizes an imported definition.

Direct saved-result reuse covers compatible same-level formulas in the approved workbook. The active recipe needs the earlier field definition. Source, height, order, recipe, result hash and revision checks prevent joining unrelated rows. Native reconstruction also checks the selected chain and complete, compatible coverage. Incompatible, partial or missing sources cannot fill gaps by assumption. A general join across arbitrary workbooks and historical states remains outside this pass.

Header-only anchors can support a saved result without retaining all its calculation inputs. Bounded history, fixed block references, complex aggregates and some child recipes have stronger source requirements. History with no appropriate continuing checkpoint uses a fixed range. Fields stored together in a single child result must be reviewed together for removal.

### Progress, storage and recovery

- The original overlapping Timeline tracks distinguish availability, checked data and remaining work. Capture can advance while an expansion catches up. A new column can require a separate historical pass.
- The folder step and Settings share the **Index budget (MiB)**. Zero uses available space. A positive amount limits the managed data. The independent cache limit still applies to the cache. Capacity estimates include uncertainty. They cannot predict arbitrary formula output or space consumed by another process.
- Gateway reserves room before writes, limits historical lead by outstanding bytes and protects unfinished consumers at the rolling boundary. An exhausted budget can hold up capture. Free space or adjust the budget and resume from checked coverage. A permanent archive never becomes a pruned archive because the disk is full.
- **Live → Most recent blocks** accepts positive depths beyond 4,096. Blank retains the selected history. Pages hold 256 references. One checked source range currently spans up to 1,048,576 heights. This exceeds the chain used for these tests and remains an engineering limit for longer future runs. Calculation, receipt and catalogue bounds are distinct from the depth control.
- Disarming and closing a branch are separate. The removal review pins the selection, checks active jobs and dependent lookups, stages retained columns and verifies replacements. The full-block removal path is limited to the managed v3 archive. External files, legacy data and headers stay outside it. There is no automatic undo for confirmed removal.

### Evidence, Explorer and export

A checksum detects damage against a known receipt. A chain anchor identifies the selected block. Neither alone proves a saved output amount. Stronger verification requires the original or reconstructed source and recalculation. Missing evidence remains visible. Offline operation never grants peer access.

Explorer can use an explicit TX ID lookup and report where it found a match. A known block can also be opened through local data or permitted retrieval. A row position cannot supply missing transaction bytes. The saved-data export includes source details in JSON and a separate source record for CSV. Check the selected scope, fields, sort, gaps and revision before interpreting an empty result.

## Release boundary

The Bitcoin engine, editable functions, Table recipes, address and sat information and the relevant reveal, District and Parcel capabilities remain. The default package leaves out unrelated protocols and demonstration calculations. Keep user-authored definitions and the general facilities for building them.

Migration from 0.7.9, legacy profile compatibility, deeper UTXO work and public distribution are separate reviews. Use an empty test profile. The candidate carries no update channel or bundled header snapshot. The running RC8 installation is the rollback path.

## Source map for review

In the Git tree, begin with `raw_expanded_wire.go`, `bitcoin_table_columns.go`, `bitcoin_table_column_shape.go` and `bitcoin_table_join.go` for bytes and hierarchy. The retention checks live in `table_retention.go`, `table_index_budget.go` and `table_field_work.go`. Field planning and result reuse span `table_formula_inputs.go` and `ui/shell/table-inputs.js`. Review `ui/shell/table-track-jobs.js`, `ui/shell/table-index-tracks.js` and `table_explorer.go` for access, coverage and user control.
