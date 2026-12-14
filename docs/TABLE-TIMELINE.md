# Indexing fields from the Table Timeline

The Timeline mirrors the fields visible in **Table → Fields**. A track shows the coverage for that field at its original position in Bitcoin. Expanding individual transactions in the grid does not add tracks.

## Try one recent block

1. Check that Bitcoin peers are connected and header sync is on. Wait for the latest selected height. A saved header gives Gateway a block hash to check. Transaction data needs the body of that block.
2. Pull the divider up using either grip. Expand **Blocks → Transactions → Outputs**. Use the bracket button on **Value (sats)**. Enter the same recent height for **From block** and **Through block**, then choose **Apply range**.
3. Arm **Value (sats)** with the circle. Leave Live off. Press **Play** and check the selected fields, range and data required. **Cancel** leaves stored data alone.
4. To fetch a missing body, select **Use Bitcoin peers for missing blocks**. Choose **Start**. After verification the field shows a saved band. Zoom into this height to inspect a single block. **Previous view** and **Full chain** preserve the marks.
5. With no earlier data at this height, **Locking script** still has no saved script. Its original output position may already be available. Arm that field separately to keep its values.

## Choose ranges and follow new blocks

- **Global** uses the Timeline’s In and Out marks. With both clear, the range starts at Genesis and runs to the selected tip. Endpoints are inclusive.
- The bracket on a field or group sets a local range. **Visible range** copies the current view. **Full chain** starts at 0 with an open end. **Use global** removes the override. Moving a field keeps the range attached to the field.
- **Arm** selects the fields to run. A partly filled group has a mix of selected and unselected fields. **Live** follows new blocks after catch-up for armed fields with an open end. An explicit **Through block** caps that field even with Live on.
- **Play** opens a review. Only **Start** authorizes indexing. If the tip changes while reviewing an open end, reopen the review. If a block is missing, verified chunks remain. Check the first gap and start again.
- Keep the tab visible for Live. **Stop**, hiding the tab and closing the page stop further work. A write already committed can remain. Reopen the same range and start again to check earlier chunks and continue. A second window can pick up saved coverage without inheriting the first window’s Arm or Live choices.
- A shaded request is a selection. A saved range can still need a recheck. A verified band establishes which fields are available. Collapsed groups distinguish complete and partial coverage. Verifying a single block cannot establish its unspent balances.

## Arrange the tracks

**Fields** controls which tracks appear. Hiding a field removes it from active work and leaves its existing data on disk. Each built-in field has one track even if its formula is added to the workbook. Custom fields retain their Table scope and formula identity. The shared script tracks cover instructions from input, output and witness scripts.

Drag the grip on a field or category, click it for **Move to**, or use **Alt + Up/Down** within a section. Moving an output amount to a category changes its Timeline placement and leaves its Table position intact. The profile holds the category tree. The browser keeps the workbook, field placements and local ranges for this address. Export the recipe before changing profiles or browser origins.

## What a peer request can save

Gateway checks existing coverage and available local data first. The Timeline review offers peer retrieval for missing bodies when networking is enabled. With connected peers, selections of up to 32 body heights start checked. Larger selections require an explicit check. Header-only work uses the selected headers. The normal header sync runs independently.

The choice applies to this run and any approved Live follow. A later review gets a fresh choice. Gateway verifies a returned block against the selected chain. A failed response, unavailable peer or gap can pause progress. Review again when the source is available. A chain change requires rechecking the selection. A damaged saved file requires recovery.

The worker fetches up to four missing blocks per request with a 16,000,000-byte payload budget. A long range can use many requests. A full-history selection can transfer and save substantial data. Up to four recently verified payloads can be reused in memory for up to one minute, within the same folder and source settings and with peer use authorized again. The selected header and payload are checked on reuse. Only requested fields and their required inputs are indexed. Fields needing the full block serialization display a storage warning.

## Limits and verification

A selected range spans at most 1,048,576 heights. Local chunks cover up to 512 blocks or 64 MiB. A profile supports 64 finite source ranges, 128 ordinary calculation results and 64 Live source series. Live calculation storage has separate limits of 4,096 results, 16 MiB of definitions and 256 MiB of receipt data. A single Live series can grow across many blocks. Review the reported limit before starting more work.

The [indexing guide](TABLE-INDEXING.md) covers saved ranges, calculations, export and the early spend. The [audit](TABLE-TIMELINE-AUDIT.md) lists the baseline issues. See [release checks](TABLE-RELEASE-CHECKS.md) for the limits of the evidence.

## Reading saved results after a restart

Find checks a bounded source in full before using its next page. For larger sources it checks the previous chunk at the page boundary, the current chunks and the change notifications for the archive. Other reads recheck small sources of up to eight chunks and 1 MiB directly. Both saved fields and Live calculations use these checks.

An operating system can miss a file change. Large archives still rely on notifications for chunks outside the pages being checked. After copying or repairing index files externally, restart Gateway and run the full saved-range recheck before relying on existing calculations.

## Run the connected checks

Use a development binary, a recent public Bitcoin header chain and Playwright for Node. Each command creates a temporary profile, copies only public headers apart from the last one, connects to at least two Bitcoin peers and waits for the missing header. The browser uses an isolated context. Existing profile data stays in place.

```sh
python -B scripts/test-table-track-connected.py --client PATH_TO_CLIENT --headers PATH_TO_HEADERS_BIN --width 1360
python -B scripts/test-table-track-connected.py --client PATH_TO_CLIENT --headers PATH_TO_HEADERS_BIN --width 320 --layout
python -B scripts/test-table-track-connected.py --client PATH_TO_CLIENT --headers PATH_TO_HEADERS_BIN --width 390 --follow-minutes 45
```

Set `GATEWAY_TEST_BROWSER` to a browser executable if Playwright’s Chromium is unavailable. The last command waits up to 45 minutes for a real block after initial catch-up. A quiet mining interval can leave that check inconclusive. The default connected test still checks a missing body, explicit approval, verified amounts, Live scripts and restart. Run the [deterministic checks](TABLE-OFFLINE-TESTS.md) for outages, interrupted writes and competing headers as well.
