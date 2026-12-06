# Review after the first Collections checkpoint

The first preview can find saved rows and follow them to their Bitcoin coordinates. The next pass focuses on what happens when the data changes while someone uses that view.

1. Keep pagination tied to one saved result set. Test forward, backward, search-to-detail and interrupted scans. If the underlying range changes, discard the page and offer a fresh search. A partial range still needs explicit gap reporting.
2. Review historical balances and checkpoint holdings against broken prior state. A current header alone cannot verify preceding changes. Test missing, corrupted and disconnected inputs and ensure incomplete results cannot appear final.
3. Make the read-only migration inventory identify individual legacy definitions and custom profiles when the files contain sufficient evidence. Distinguish observed metadata, inferred mapping and verified staged data.
4. Recheck navigation and scan time using the same sparse and two-block fixtures. Serve the next experimental build only after the new cases and existing checks pass. Keep the previous preview available through validation.

## Second checkpoint

- 70 focused Go tests passed. A missing, corrupted or independently rewritten earlier unit invalidates fresh position and holdings checks. A signed page continuation reuses a previous verification for up to five minutes, subject to the selected header and checkpoint remaining current.
- The compiled offline client accepted 46 drafts, retained an unsaved draft when returning from empty Collections and produced the expected three Fields results at Genesis. Edge passed collection, balance, spend, sat and top-bar navigation checks at 1290 and 390 pixels in a separate seeded profile. Mocked requests covered interrupted navigation, page expiry and restart.
- The sparse 6,150-row fixture took 307 ms on a cold miss, 31 ms on a warm miss, and 56 ms on a warm paged hit. Spend-link misses took 200 ms and 21 ms. These single observations include local machine load and do not predict full-chain performance.
- [Migration inventory](080-MIGRATION-CLI.md) separates the 26 definitions, profile instances, observed paths and evidence for checkpoints. Derived legacy state still needs independent verification before conversion. No installed data was touched.

## Next review

Measure where large searches repeat work. Keep the earlier-history check on fresh queries and make lengthy verification visible and cancellable. Confirm active searches cannot replace newer requests. Keep full historical parity and migration recovery on the roadmap until backed by repeatable evidence.

## Third checkpoint

- 75 focused Go tests passed. The same page of the 6,150-row fixture required 18 candidate digest-page reads on a fresh lookup and zero on a pinned repeat. Both paths still checked coverage and materialized the requested source row. Damaging an auxiliary page caused one pack to rebuild. This measures reads of the search pages only.
- Table can return to the verified first page within the original five-minute window. Balances can move back without recounting changes. Completed balance cursors expire after three idle minutes and only the two most recent idle sweeps are kept. Unknown or stale data still requires a new check.
- The compiled client accepted all 46 presets. Edge at 1290 and 390 pixels passed cancel and retry against a delayed holdings request, the two-block fixture and position navigation. Separate simulated 101-holder tests covered going back, returning to the first page and recovering from expiry.
- The read-only migration comparison checked frozen transaction and spend receipts, reported a missing body as a gap and rejected a rehashed incorrect transaction ID. The separate block 170 fixture compared its non-coinbase spend after reopening. Continuous legacy chains and acceleration files remain outside that evidence.

## Next review after serving

Check address and spend resolution when a funding block exists in only one index. Compare transaction IDs, values, scripts and direction against the retained source, keeping missing evidence unknown. Review the cost of range scans on denser data and whether keyboard navigation stays in the active results after a page change.
