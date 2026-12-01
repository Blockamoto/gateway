# Historical R16 canvas workspace review — 0.8.0

This page records the preserved R16 preview and its validation receipts.
Current R18 authoring uses a full-panel canvas and direct namespaced recipe
documents, described in [the current Recipe guide](080-TYPED-METADATA.md).

The historical isolated offline review is <http://127.0.0.1:55874/?resolve=indexes.gateway>.
Select **Recipe** to open the canvas, then **Saved recipes** to load one of the
six preserved definitions. Its profile is
`build/flow-builder-r16/saved-restart-c3/profile`. The sibling
`Start-Review.cmd` and `Stop-Review.cmd` launch or stop only this preview and
retain its profile. The executable SHA-256 is
`303440e1a9ac7a15078a40cf6246419859f9495fc407b02dc35769d74c0f1958`.

## Current document format

Current JSON and CBOR share one document tree. Fields such as `name`, `id` and
`source` are directly under `gateway.recipe`, whose version is `1`. CBOR
contains typed fields without an embedded JSON copy. Import projects normalized
JSON, which must be validated and explicitly saved as a new revision. See
[the current metadata specification](080-RECIPE-METADATA.md). The URLs,
behavior descriptions and receipts below describe R16 only.

## Workspace behavior

Selecting Recipe gives the graph the full upper work area. The resource
visualization yields its space. Saved recipes, File, JSON, Help and graph
details use compact menus over the canvas rather than a setup page above it.
The node inspector is docked on wide screens and overlays the graph on narrow
screens; closing it returns keyboard focus to the canvas.

Saved recipes still require an explicit Load. New, Load and Import retain the
unsaved replacement guard. Selection alone does not replace a draft. Late
load/import responses cannot replace newer edits or selections. Zoom, pan,
Fit and panel resizing keep executable JSON unchanged; node dragging and
Arrange retain their established saved-layout behavior.

Visible square maximize/restore controls sit at the upper-right of the upper
workspace, resource visualization and timeline. Backquote still toggles the
current panel. Escape closes an open recipe tool before restoring a maximized
panel. Focus, modal and text-entry safeguards remain in place.

Peers and Settings are workspace tabs. Their views keep the existing controls
and reuse the same workspace without discarding a recipe draft. Settings
fields remain as entered when moving between tabs. Address-bar navigation,
Back, Status and Updates route to these tabs. Narrow screens can scroll the
tab strip; the selected tab is brought into view.

Indexes lists local index status and progress first, then the existing feature
checklist. Resource remains the view for blocks, transactions, inputs, outputs
and other resources. Tracks retains its current position while its long-term
placement remains undecided.

## R16 metadata representation (historical)

R16 File actions used a `gateway.recipe` transport containing standalone recipe
JSON text. That historical representation is not the current direct document
format described above. Its receipts remain attached to the preserved R16
profile and executable.

For that R16 review, standalone JSON, saved identities and checkpoints were
unchanged. Importing metadata performed no save or execution.

## Validation scope

Validation combines component fixtures with the actual compiled local preview:
desktop and narrow layout, keyboard/focus, address navigation, service tabs,
maximize/restore, exact saved JSON, metadata roundtrips and reviewed execution
on the authentic 215-byte Bitcoin block-one fixture. A separate cloned-profile
audit checks six existing saved recipes and their committed output before and
after a process restart, with original durable files preserved.

The block-one counts example deliberately increments by two over one real
input. Its committed result is `inputs = 2`, `witness_items = 0`; it does not
assert that Bitcoin block one has two inputs. This bounded evidence is not a
full-history migration or a claim of complete Bitcoin consensus validation.

The final preview URL, binary hash and concrete validation receipts are recorded
in `build/flow-builder-r16/delivery.json`. Earlier R14/R15 profiles, the installed
client and the previous live peer preview remain separate and preserved.

Concrete evidence under `build/flow-builder-r16/`:

- `metadata-go.jsonl`: 117 passing tests/subtests, including all 57 standalone
  public recipe documents (the additional JSON file is a graph-test catalogue).
- `c3-metadata-preview/metadata-browser-evidence/result.json`: compiled exact
  file roundtrips, mixed namespaces, conflicts, explicit same-revision save,
  cancellation, stale import and narrow File menu.
- `saved-restart-c3/result.json`: six unchanged saved definitions and original
  block-one output across restart; all 41 original durable files unchanged.
- `final-workspace-review/receipt.json`: 30 compiled-shell screenshots at
  1440/430/320 pixels; draft, navigation, service tabs, focus and maximize
  checks; all 44 files in the running clone unchanged and no body downloads.
  Viewport control geometry used the existing empty block-view controller;
  that read-only review did not acquire a block.
- `release-authoring-preview/program-browser-evidence/result.json`: real
  reviewed block-one execution of the edited count graph, plus validation
  of 47 graph families.
- `release-output-preview/browser-evidence/result.json`: edited simple flow,
  exact file roundtrip and two retained tables from real block-one output.
- `compiled-assets-c3.json`: all 53 referenced compiled shell assets match
  the reviewed source.

The focused core/registry/CBOR and workspace/asset Go receipts report 78 and 57
passing tests/subtests respectively. Component and navigation evidence is in
`canvas-browser-fixture/result.json` and
`shell-navigation-startup-fenced-final/summary.json`. The latter holds initial
status while the user begins editing and verifies that its late arrival does
not change the selected pane, draft or focus. Older browser scripts with
obsolete top-level navigation assumptions are not counted as passing suites.
