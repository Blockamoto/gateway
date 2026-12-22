# Gateway 0.8.0 RC9 · Table Timeline

Timeline shows the coverage of each field in its original block order. You can open a branch or inspect a row without creating a saved index.

## Choose a storage mode

| Choice | When another block arrives | What you can read later |
|---|---|---|
| Arm **Blocks** and enable Live | Gateway retains each complete block. Selected columns follow it. | The original block, even if a column is still catching up. |
| Arm **Blocks** and choose a rolling depth | New blocks enter a moving range. A needed older block stays protected during processing. | The retained window and any separate history you chose to save. |
| Leave **Blocks** off | Select each extraction and its Live policy individually. | The fields you saved, with sufficient row positions to place them under their parents. |

With full retention, select a child's **expansion** control to organise native bytes in columns. An expanded block can be reconstructed from the columns and the remaining bytes in their original order. Calculations have their own results and never supply missing Bitcoin bytes. The arrow beside a group only shows or hides rows.

**TX Count** follows stored full blocks. A compact count can also be retained independently. Within a known block the original transaction number comes from order. **Offset** is optional and can speed up direct access. An index on **TX ID** is a separate choice for locating an unknown transaction by its ID.

## Check header coverage

Expand **Blocks → Headers** to see **Height** and **Block hash**. Headers starts collapsed. Both rows always follow the same checked range, including in Headers Only mode. The height starts at zero. Gateway calculates the hash from the verified 80-byte header. The two rows need no Arm, Live or Play action. The six encoded fields remain in Table under Header.

**Save copy…** opens the optional saved hash range. A saved copy can cover a smaller interval than the headers. Existing copies, saved calculations and changes to visible Table columns leave the checked range unchanged. Only a separately configured lookup can require its own job.

Zoom in until the vertical lines separate individual blocks. Inside one block they separate transaction positions. Coverage and the green completion line still refer to the entire block. Zoom out to hide the lines.

## Try one recent block

1. Check that Bitcoin peers are connected and header sync is on. Wait for the latest selected height. A saved header gives Gateway a block hash to check. Transaction data needs the body of that block.
2. Pull the divider up using either grip. Expand **Blocks → Transactions → Outputs**. Use the bracket button on **Value (sats)**. Enter the same recent height for **From block** and **Through block**, then choose **Apply range**.
3. With **Blocks** off, arm **Value (sats)**. Leave Live off. Press **Play** and check the selected fields, range and data source. For full retention, arm **Blocks** first and select **Value (sats)** for expansion.
4. Check the source shown in the review and choose **Start**. If you selected Bitcoin peers in Settings, Gateway uses them automatically for missing bodies. After verification the field shows a saved band. Zoom into this height to inspect a single block. **Previous view** and **Full chain** preserve the marks.
5. With no earlier data at this height, **Locking script** still has no saved script. Its original output position may already be available. Arm that field separately to keep its values.

## Choose ranges and follow new blocks

- **Global** uses the Timeline’s In and Out marks. With both clear, the range starts at Genesis and runs to the selected tip. Endpoints are inclusive.
- The bracket on a field or group sets a local range. **Visible range** copies the current view. **Full chain** starts at 0 with an open end. **Use global** removes the override. Moving a field keeps the range attached to the field.
- **Arm** selects the fields to run. A partly filled group has a mix of selected and unselected fields. With Live off, **Global Out** is the end of the selected range. Turning **Live** on continues past Global Out to the current tip, then follows new blocks. A **local Through** is a hard stop for that field. Clear it or choose **Use global** to follow the tip.
- **Play** opens a review. Only **Start** authorizes indexing. If the tip changes while reviewing an open end, reopen the review. If a block is missing, verified chunks remain. Check the first gap and start again.
- When the review says Gateway continues with the browser closed, keep Gateway running. You can hide or close every tab. Reopen Timeline in the same profile to see progress, pause or stop. Restarting Gateway restores approved work and checks saved coverage. An explicit pause or stop stays in effect. A write already committed can remain.
- With **Blocks** already following the tip, select another field for expansion and press **Play**. Review its range and source. **Stop fields only** leaves the full-block job running. Watch the separate colour bands to see when each field catches up.
- Other windows can observe the approved job. The Blocks selection belongs to the profile. Review unsaved choices in the window where you made them.
- On Windows x64, background calculations use the WebView2 Runtime and the same Table formulas and Functions. Reopen with the same Windows account and Gateway profile. Export your editable recipe separately. A saved job is not a workbook backup. If the review requires a browser, keep the tab open.
- A shaded request is a selection. A saved range can still need a recheck. A verified band establishes which fields are available. Collapsed groups distinguish complete and partial coverage. Verifying a single block cannot establish its unspent balances.

## On-demand fields and history

The label beside a field describes what it needs to run. Shading shows what you have saved. A field marked **On demand** can still have an index.

- **Block output sats** sums the transactions in one block. A complete block 170 contains 100 BTC in outputs.
- **Cumulative output sats** at 170 is 8,600 BTC from Genesis. Include the coinbase and change once per output. Spending the same coins again adds their output values again. This measures output volume.
- Re-arming a saved calculation can reuse the existing result without reacquiring discarded blocks. The definition, source revision, range, block anchor and saved digest must still match. **Saved** describes that evidence. It does not imply the inputs were available again.
- To replay, open the saved result in **Calculate** and run it. The comparison reads compatible local columns or local block data. A match confirms the calculation on those inputs. Checking independently against Bitcoin still requires the original or reconstructed source bytes.
- For a history field, the formula supplies the starting height. A later In mark cannot reset its meaning. The review explains which earlier blocks are required before authorizing a run. A gap leaves the cumulative result unknown. Fields still use the selected end height.
- For a long running total, use a fixed Timeline range. **Calculate** remains available for individual result sets and independent replay. Rolling an accumulated field forward while pruning its inputs needs additional history protections.

**Indexes** has one track for each deliberate lookup. In Table, use **＋** to choose a key or **Coverage & lookups → Build lookup**. The [index guide](TABLE-SECONDARY-INDEXES.md) explains manual builds, Live and saved-source coverage. A global view needs no additional row copy. Naming a field ID has no effect on what is built.

Review an index after an earlier run. **Saved keys** shows where the lookup can be built now. **Save field from local data first** identifies possible local inputs. **May need download** marks uncovered intervals. The review estimates availability. Gateway checks source revisions, formulas and row alignment before reuse. **Build locally** never asks peers for missing input.

## Run a long scan on Windows

1. Extract the entire portable ZIP into a new short folder on a drive with enough free space. Keep the executable, portable marker and data directory together. Wait for Bitcoin peers and header sync. Header coverage alone cannot supply transaction amounts.
2. In **Fields → Field library**, choose **Block output sats** and add its dependency. Under Blocks, add the formula `Cumulative output sats = SUM_BEFORE([Block output sats]) + [Block output sats]`. Arm **Cumulative output sats** in Blocks on the Timeline. Leave Live off. Set a fixed **From** of 0 and a specific **Through** height. Write that height down so the selection stays the same even when the tip moves.
3. Try 0–170 first. Expect 100 BTC in outputs at block 170 and 8,600 BTC through that block. Then use a larger fixed range. Review the fields, missing inputs, selected indexes and data source under **Play**. Only press **Start** when ready for the download and storage costs.
4. Check the rate and remaining time for the current phase. The estimate updates as data arrives. It resets when the phase changes. Early blocks can be much smaller than recent blocks. The extra space estimate uses saved primary data, so leave room for larger blocks, calculation results, indexes and temporary writes.
5. To resume, reopen the same folder and recipe, arm the same field and choose the same start and end. Check **Index → Long runs** for the original end height. Review and start again. Gateway checks the saved prefix before continuing. A previously completed selection can reopen without repeating the calculation. **Replay** explicitly recomputes the result from the required origin.

Keep Gateway open while scanning. **Stop** cancels pending work. Low space, damaged data and an unconfirmed write require attention. After freeing space or restoring connectivity, recheck the range and resume. Do not delete individual files to restart a job. If the underlying chain, field rules or range change, Gateway cannot apply the original checkpoint to the changed calculation.

Long block-level running fields save up to 32,768 heights per result. The first progress checkpoint falls after 512 completed blocks on a fast scan. Subsequent checkpoints normally cover up to 4,096 additional blocks or about 30 seconds of work. A shutdown can leave work since the last successful save to repeat. Each completed result and its original data must stay available. A local checkpoint protects interrupted work. It does not prove that a remote calculation is correct.

This workflow exercises a development build. A successful header scan or a short transaction run does not establish the speed, space requirements or correctness of a full-chain transaction and balance replay.

## Choose what to retain

Use **Blocks** to keep a complete range. A field's progress can lag behind that range. In extraction mode, verified blocks used only as temporary inputs can be released after the selected work is committed. Previously retained history stays in place until you explicitly remove it.

An index storage limit in folder setup and Settings applies to the same managed data. Leave it unset to use available space. Watch both free space and the estimate for unfinished columns. Gateway can slow or pause acquisition before the next safe write. Free space or increase a limit and review progress before resuming. Choosing full history never authorises pruning under pressure.

1. Open **Live**. Leave **Most recent blocks** blank to retain the selected history, or enter a positive number of heights including the tip. The current selection still has a maximum run span. Rolling references are stored in pages.
2. With **Global** set to 100–150 and the tip at 170, a field with Live off stops at 150. A field with Live and no limit saves 100–170 and follows. A field with Live set to 5 saves 166–170. If that last field has a **local** range of 140–150, it saves 146–150 and stops. A limit never takes the start earlier than your chosen From.
3. In **Play**, check the range on each row and review the source for missing blocks. A tip change can invalidate the review. Press **Start** to approve. Gateway verifies existing coverage, checks the chain and updates each rolling field in original block order. The oldest block in that window can expire only as a replacement is saved.
4. Stop the run to change its limit. A change of start, local end, formula or limit can create a separate window. Shortening the new selection does not remove another saved range.

### Stop or remove data

Disarming stops future work for that track. Choose **Keep** to leave saved data available. **Cancel** leaves your choice unchanged. A red removal action has a separate confirmation. Inspect the affected ranges and dependencies first. Returning an expanded field to the full block preserves the original data but costs a rebuild if you want that column again. Removing an extracted field may discard its only local copy. Use **Saved fields…** in Index to review fields already disarmed. Removing a lookup leaves its source rows intact. If several child fields share a single saved result, review every field in that result before removing it. You can keep the whole result when disarming just one field.

A window limits entries **by block height**. It cannot prove that an older output has been spent. Current UTXOs need a verified state and undo history. Formulas with fixed block references require **Keep all** until their historical inputs can be pinned separately. A fixed reference can point to data outside a rolling window.

## Arrange the tracks

**Fields** controls ordinary field tracks. Use the run controls to stop approved work before changing your selection. Hiding a field leaves its existing data on disk. Height and Block hash remain under Headers. Each built-in field has one track even if its formula is added to the workbook. Custom fields retain their Table scope and formula identity. The shared script tracks cover instructions from input, output and witness scripts.

Drag the grip on a field or category, click it for **Move to**, or use **Alt + Up/Down** within a section. Moving an output amount to a category changes its Timeline placement and leaves its Table position intact. The profile holds the category tree. The browser keeps the workbook, field placements and local ranges for this address. Export the recipe before changing profiles or browser origins.

## What a peer request can save

Gateway checks existing coverage and available local data first. Review shows the source selected in Settings. If Bitcoin peers are enabled as the block source, **Start** allows Gateway to obtain missing bodies from peers. Large ranges show a download warning. Offline, mounted storage and Bitcoin Core selections do not enable direct peer requests. If Gateway cannot confirm the source, it keeps peer retrieval off.

The review applies to this run and any approved Live follow. Gateway checks the source again at the next review. Gateway verifies a returned block against the selected chain. A failed response, unavailable peer or gap can pause progress. Review again when the source is available. A chain change requires rechecking the selection. A damaged saved file requires recovery.

The six built-in header fields read the verified header file directly. If verification has yet to reach the selected height, check the range and start again after header sync catches up. An explicit index or rolling window can require its own saved input.

The field worker fetches up to four missing blocks per request with a 16,000,000-byte payload budget. The permanent **Blocks** parent retains one missing height per request. A long range can use many requests. A full-history selection can transfer and save substantial data. Up to four recently verified payloads can be reused in memory for up to one minute, within the same folder and source settings and with peer use authorized again. The selected header and payload are checked on reuse. Only requested fields and their required inputs are indexed. Fields needing the full block serialization display a storage warning.

## Limits and verification

A selected range spans at most 1,048,576 heights. Local chunks cover up to 512 blocks or 64 MiB. A profile supports 64 finite source ranges, 128 ordinary calculation results and 64 Live source series. Live calculation storage has separate limits of 4,096 results, 16 MiB of definitions and 256 MiB of receipt data. A single Live series can grow across many blocks. Review the reported limit before starting more work.

See the [indexing guide](INDEXING-GUIDE.md) and the [Windows test guide](TESTING-0.8.0.md) for sample data, search and recovery exercises.

## Reading saved results after a restart

Find checks a bounded source in full before using its next page. For larger sources it checks the previous chunk at the page boundary, the current chunks and the change notifications for the archive. Other reads recheck small sources of up to eight chunks and 1 MiB directly. Both saved fields and Live calculations use these checks.

If a file notification arrives during an otherwise successful check of a small range, Gateway can retry once. It rereads every chunk and its selected headers. This retry requires both notification sources to remain available, a range of at most 512 chunks and 8 MiB, and enough verification budget for both passes. A digest mismatch or another change during the retry prevents the range from being marked ready.

An operating system can miss a file change. Large archives still rely on notifications for chunks outside the pages being checked. After copying or repairing index files externally, restart Gateway and run the full saved-range recheck before relying on existing calculations.

## Run the connected checks

Use a development binary, a recent public Bitcoin header chain and Playwright for Node. Each command creates a temporary profile, copies only public headers apart from the last one, connects to at least two Bitcoin peers and waits for the missing header. The browser uses an isolated context. Existing profile data stays in place.

```sh
python -B scripts/test-table-track-connected.py --client PATH_TO_CLIENT --headers PATH_TO_HEADERS_BIN --width 1360
python -B scripts/test-table-track-connected.py --client PATH_TO_CLIENT --headers PATH_TO_HEADERS_BIN --width 320 --layout
python -B scripts/test-table-track-connected.py --client PATH_TO_CLIENT --headers PATH_TO_HEADERS_BIN --secondary
python -B scripts/test-table-track-connected.py --client PATH_TO_CLIENT --headers PATH_TO_HEADERS_BIN --index-tabs --width 320
python -B scripts/test-table-track-connected.py --client PATH_TO_CLIENT --headers PATH_TO_HEADERS_BIN --window --width 320
python -B scripts/test-table-track-connected.py --client PATH_TO_CLIENT --headers PATH_TO_HEADERS_BIN --width 390 --follow-minutes 45
```

Set the GATEWAY_TEST_BROWSER environment variable to a browser executable if Playwright’s Chromium is unavailable. Use only a fresh profile for recovery or removal exercises.
