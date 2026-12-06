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
