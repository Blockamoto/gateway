# 0.8.0 flow-builder usability pass

The subsequent [canvas workspace and metadata pass](080-CANVAS-WORKSPACE.md)
has a separate R16 preview and validation receipts. This document retains the
R15 handoff and its preserved previews.

This pass improves the existing Recipe and Tracks workspace. It does not add a
theme engine, built-in themes, a custom-theme editor, or 0.8.1 interface modules.
The four generated visual directions remain design references under
`build/design-review-2026-11-05/design-review.html`.

The isolated offline review preview is
<http://127.0.0.1:65038/?resolve=indexes.gateway>. Its profile is
`build/flow-builder-r15/saved-restart-verified/profile`, a verified copy containing
the six saved recipes and block-one output. The previous R14 profiles remain
untouched. The matching executable and `Preview.ps1` launcher are in the sibling
`runtime` directory; pass this profile path to resume or stop only this preview.

A separate current R15 Bitcoin-peer preview is now available at
<http://127.0.0.1:50875/?resolve=peers.gateway>, with its builder at
<http://127.0.0.1:50875/?resolve=indexes.gateway>. It was verified with 10 peers,
68 fresh headers through height 974,676, and one 1,429,760-byte block request.
Headers are paused again; no derived run or Raw retention was started. See the
[live-preview handoff](080-LIVE-PEER-PREVIEW.md) for exact limits and evidence.

## What changed

- Saved recipes are visible in the Recipe pane and load automatically into its
  chooser. Selecting a saved item describes it; the explicit Load action opens
  it for editing. Selection alone does not replace the current draft. The list
  starts open, then closes after an explicit load or new-flow choice to give
  the graph room. It can be reopened without changing the draft.
- The editor identifies unsaved changes and asks before replacing them with a
  saved recipe, import or new starter. A late load cannot overwrite a newer edit
  or selection. Saving retains exact revision checks and never starts indexing.
- Validate and Save are close to the draft controls. Less common starters and
  detailed help use disclosures instead of occupying the first working view.
- Graph controls expose zoom out, the current percentage/reset, zoom in and Fit.
  Normal editing starts at a readable scale; Fit provides an explicit overview.
  Named ports, exact instructions, graph compilation, original JSON and existing
  authoring capabilities remain available.
- On narrow screens, Recipe and Tracks use the full upper work area. All pane
  tabs remain reachable. Resource and Index settings retain their existing
  behavior, and desktop pane sizes remain intact.
- The address stays on the first header row on narrow screens. Enter resolves
  it without a Go button. Back, navigation, settings and status remain reachable.

## Trying the builder

Open Recipe, choose a saved draft and select Load selected draft, or choose a
new flow. Select a node to edit its settings; use the named input controls or
click ports to change connections. Open an instruction body or inspect an
expression when more detail is needed. Zoom controls change the view, not the
executable recipe. Recipe details and tools contains the ID/name/origin and
secondary graph tools; Import, export and other starters contains file actions.
The New flow type selector chooses a starter for the New flow action, rather
than describing the currently loaded recipe.

Validate, then Save. To execute, use the centered timeline plus and the existing
upper-left Tracks workflow: New index, Use saved recipe, Add to timeline. Arm
the selected track, choose the intended range/Live participation, and use Play
to review Start. Saving, choosing a draft and adding a category do not grant an
implicit run or backfill.

The offline fixture contains authentic mainnet headers 0 and 1 and the real
215-byte block-1 body. The edited input-state example adds two for its one real
input, yielding `inputs = 2` and `witness_items = 0`. This is an edited counting
policy, not a claim that Bitcoin block 1 contains two inputs.

## Evidence and limits

The tested executable SHA-256 is
`0a1bd6f4268eff892955c7e412c7950e44e2d0082beb479a947b7ab655d5a01b`.
Final compiled-runtime evidence is under `build/flow-builder-r15`:

- `release-authoring-preview/program-browser-evidence/result.json`: the real
  program editor changes the block-1 increment, rejects an incomplete graph,
  validates/saves/imports/exports exact definitions, performs reviewed execution
  and reads the committed 2/0 result. All 47 graph families validate.
- `release-output-preview/browser-evidence/result.json`: the simple output-flow
  editor completes graph-to-save-to-reviewed-execution and reads two covered
  output tables.
- `saved-restart-verified/result.json`: six existing R14 recipes keep their exact
  JSON/revision/semantic identities and remain runnable across restart. The
  committed block-1 output and its metadata are unchanged. All 41 durable files
  remain identical in source and copy, including 24 definition and six table
  files. The audit uses a separate copy and stops only its own processes.
- `compiled-assets-release.json`: all 53 referenced compiled assets match
  current source. The first candidate's missing navigation stylesheet route was
  found and fixed before final acceptance; its failure receipt is retained.
- `go-regression.jsonl`: 58 passing named flow, identity, admission, appearance
  and portable-build safety checks. `asset-regression.jsonl`: 55 passing named
  checks covering embedded asset references. These are focused runs, not a new
  whole-package Go regression.

The focused component browser and Node receipts are in
`build/recipe-builder-r15/builder-validation.json`. They cover visible recipe
discovery, exact Load, replacement cancel/accept, Load/Save races, keyboard
focus, named ports and viewport controls that leave executable JSON unchanged.
Narrow workspace integration is recorded in
`build/recipe-builder-followup/workspace-integration-final.json`. Header,
arrival and final transaction-workspace checks are in
`build/builder-usability-evidence/navigation-validation.json`. The final actual
compiled-shell check is `build/flow-builder-r15/full-shell-review-c4/receipt.json`: 
1440/430/320px, 15 screenshots, visible heading focus after delayed Load and no
focus stealing from the parent address field. No errors or horizontal overflow;
all 42 inspected persisted files, run state and source counters remain unchanged.
The earlier asynchronous focus failure and its correction are retained in the
preceding c2 receipt and `build/recipe-builder-r15/async-focus-fix.json`.

The timeline continues to display its actual saved coverage, gaps and zoom
behavior. Custom rows retain their honest committed-output inspection contract;
the generated concepts' custom coverage cells are not implemented. Parent/child
layout remains distinct from execution dependencies. Native help and existing
Arm/Live capability distinctions remain in place.

Unsaved drafts remain in the current browser page. Replacement confirmation is
not autosave or recovery after reloading/closing that page. Large graphs still
need pan, explicit Fit or scope/expression drill-down. Existing node dragging
and Arrange view intentionally persist coordinates; the new zoom/pan/reset
controls do not. The existing expanded-pane mode remains fullscreen and hides
the global shell until restored. At narrow widths, the normal split layout still
requires internal Recipe scrolling or expansion to see the complete graph; the
component-only graph positions do not describe the full shell.

This pass does not establish positive complete-prefix native Parcel evidence,
full-chain throughput or complete accessibility conformance. It does not fetch
the missing historical prerequisite prefix. No installed profile, main branch,
0.7.9 release or Render deployment is replaced.
