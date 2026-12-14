# Table Timeline audit

This review compares the code at `3e48ba1` with tags `v0.7.8` and `v0.7.9`. The findings describe that revision. The checklist applies to later builds.

**One enabled Table column owns one Timeline track.** Expanding a row in the grid, saving a range or adding a built-in formula to a workbook should never create a second track. A category groups tracks. It has no work of its own.

## What changed

The earlier Timeline kept compact rows, aligned controls, sibling ordering, mixed group arming and miniature coverage bands when a group was closed. Version 0.7.9 added Shift-hover and Shift-click at saved boundaries. Keep those interactions alongside Table’s compact scrubber, Previous view and Full chain. The old index catalogue and profile recipe picker have no role in field selection.

| Priority | Finding at the reviewed revision | Consequence |
| --- | --- | --- |
| High | [Table fields](../ui/shell/table-fields.js) changed grid visibility privately. [Timeline rows](../ui/shell/table-index.js) came from the workbook, saved sources, segments, calculations and a detached Block hash. | A fresh workbook could show no field tracks. Saving work could add several rows for one field. |
| High | [Setup](../setup_base_recipe.go) could prepare an armed Base recipe with Live enabled. [Transport](../ui/shell/index-transport.js) restored prepared recipes independently of visible rows and saved a run draft when marks changed. | Hiding old rows alone could leave an invisible selection for Play. Keep Table controls separate from existing work and preserve saved data. |
| High | [Saved sources](../ui/shell/table-sources.js) passed aggregate coverage to Timeline. [Long runs](../ui/shell/table-segments.js) omitted field membership. The workbook used only the first matching calculation. | A gap in one field could hide a valid neighbour. A result saved over several intervals could look incomplete. |
| Interaction | [Presentation](../ui/shell/index-presentation.js) supplied grips and settings only to profile rows. Field refresh replaced the entire list and restored only a field’s first button. | Refresh could lose the active control, open menu, scroll anchor or drag. Disclosure and sibling selection needed their own field identities. |
| Interaction | [Timeline](../ui/shell/index-timeline.js) retained handlers for an empty track map. Field lanes used summary canvases. Shift preview looked up recipes, and the saved interval outline was gone. | Keyboard and touch could miss the lane. In a direct probe, Block hash painted blocks 9–170 while `indexBounds` returned no intervals. |

## Connected preview

The [Timeline guide](TABLE-TIMELINE.md) explains how to repeat the checks. Field visibility now creates the track list directly. The workbook, scope and original position identify a field. Categories store placement separately. Play reviews the armed tracks and their individual bounds. Starting, stopping and following use Table storage.

On the connected profile, the reviewed **Value (sats)** range ended at height 980,186 while **Locking script** advanced to 980,187 from peers. A fresh process checked the saved work and extended the Live field through 980,188. The fixed range stayed at its original height. The narrow layout check also verifies that the category edit menu has no disclosure arrow.

A short mainnet run does not establish full-chain performance. Recheck resource use, Windows recovery and full-history results before release.

## Regression checklist

Use a disposable profile. Compare the rendered headers with all expanded tracks and record requests, focus and the selected position before and after each gesture.

- [x] At the baseline, [the grid definitions](../ui/shell/bitcoin-sheet.js) give **34 enabled fields out of 69**. Check Blocks, Header, Transactions, Inputs, Outputs, Witness items and Script tokens. Include each mandatory position. Header belongs under Blocks and uses block keys, including `header_id`. Keep one shared Script tokens field set across input, output and witness contexts.
- [x] Toggle a field, show all, restore defaults, then add all 45 [catalogue formulas](../ui/shell/table-derived.js). An exact copy stays at its native column. Add, edit, rename, import and remove custom fields. A custom `Block hash = 9` must never inherit the native hash’s saved range. Distinguish repeated names by scope and origin.
- [ ] Move a field and a whole category with the grip and Alt+Up/Down. Confirm the insertion point, sibling boundaries, contiguous descendants and focus after the move. Test touch, cancellation, reload and hiding then restoring a field. Preserve nested disclosure and provide a keyboard alternative to dragging.
- [ ] Open field help and settings. Escape returns focus to the initiating control. Poll, resize and switch tabs with an unfinished formula. Inspecting a label keeps the draft, playhead and I/O target. Shift-selection follows displayed sibling order. Delete on a mark cannot act on an unrelated index.
- [ ] Check aligned ruler, lanes, playhead and range shading at desktop and phone widths, including 601–700 px. Try one block, both view edges, offscreen marks, drag cancellation, zoom and parent navigation. Show one readable range label. Keep handles reachable when endpoints coincide.
- [ ] Exercise click, tap, drag, pinch, wheel, Space-drag, arrows, Shift-skip, Home/End and Enter/Escape. A pan must not also select. Keep shortcuts out of text inputs, menus and dialogs. Previous view and Full chain preserve marks and position.
- [x] Verify each field’s own saved intervals. The [backfill fixture](../bitcoin_table_storage_test.go) has Inputs at 0–1 and amounts only at 1. Check gaps, overlapping runs, checked prefixes, source changes and same-height forks. Distinguish loaded, saved, replayed and pending work.
- [ ] Test individual and mixed group Arm states. Review the exact fields before Play. Check catch-up, advancing tip, hard Out, Pause, Resume, Stop, restart and missing data. Live must follow only supported, explicitly selected work. Layout changes and navigation must never start indexing.
- [x] Use the [offline Live tests](../bitcoin_table_live_test.go) to follow 171 tips, restart and recheck the earliest saved formula. Confirm that finite ranges and calculations keep their original IDs and counts. Verify results on both sides of the 256th chunk and reject a damaged reference page.
