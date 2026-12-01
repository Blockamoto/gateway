# Indexes progress bars (R19)

The main **Indexes** tab displays separate saved-coverage and run-window metrics for each visible index, including saved recipes. Opening the tab only reads status; it does not start indexing, acquire blocks, or change prepared consumers.

## What the percentages measure

- **Indexed coverage** counts the union of verified whole-block ranges, excluding explicit gaps, from the index's first applicable block through the observed selected local-chain tip. The displayed count and block range state the denominator. Snapshot age is visible. A known, completely inspected empty inventory can show 0%.
- **Retained Raw coverage** counts only the complete Gateway retained-block inventory. Temporary cache entries, mounted providers, and availability claims do not imply Raw retention.
- **Local headers** measures coverage of the locally selected chain. Its 100% is not a claim of network synchronization or transaction validation.
- **Run window** counts committed blocks in an admitted contiguous consumer window. Staged work is excluded. Paused work retains its committed fraction. Completed, failed, and cancelled windows are labeled **Last run** with the outcome.
- **Live window** describes only the current bounded window. Its target can move; 100% does not mean live indexing has permanently finished.

Missing or partial inventories, occurrence-only evidence, sparse run modes, snapshot projections, unknown targets, unavailable indexes, and unverified chain anchors show **Unknown** without a numeric progressbar. Sat output coverage and current-address snapshots are not converted into block-height percentages. Saved recipe runs must match the displayed recipe revision and semantic hash.

## Observation checks

The status/progress response includes additive `observation.details_chain_current` and `observation.run_chain_current` flags. Bounded local-header reads compare the cached coverage tip, run target, and committed consumer block hashes with the current selected chain. A tip change or reorg invalidates the corresponding percentage until evidence is refreshed. These checks do not contact peers or Core, write files, or repair stores. Status and refresh failures suppress numeric metrics.

The renderer preserves keyboard focus and open explanations across polls. Known metrics expose counts and scope through native progress elements and accessible labels; unknown metrics use a neutral, nonnumeric rail. Very small nonzero values use `<0.1%`, and incomplete values near completion use `>99.9%`.

## Validation

- `scripts/test-index-progress.js`: pure model cases for coverage unions, gaps, scope, unknowns, finite/live/paused runs, anchors, errors, recipe identity, and rounding.
- `gateway_index_progress_test.go`: local selected-chain observation checks, bounded reads, read-only behavior, and failure reporting. The shell asset test verifies delivery of the new helper.
- `scripts/test-index-progress-browser.js`: actual Indexes UI with representative API fixtures, saved recipe loading/inspection, narrow layouts, focus, accessibility, contrast, and no mutation requests.
- `scripts/test-index-progress-runtime-browser.js`: read-only checks against an explicitly selected compiled preview, source/asset parity, actual native coverage and completed run data, screenshots, and unchanged run/download state.

R19 review evidence is stored under `build/index-progress-r19`. The isolated populated profile is a copy of retained two-block native test evidence. Headers remain paused and prepared consumers are off; no indexing or historical download is needed to inspect these bars. Older profiles and binaries remain separate.
