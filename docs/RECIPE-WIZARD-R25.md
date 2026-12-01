# Recipe Wizard implementation and verification

This file records the R25 design. The current branching flow is described in
[the Recipe guide](080-RECIPE-HELP.md).

The Wizard authors an ordinary nested `gateway.recipe` document. It keeps its
answers inside its mounted component when the tools page or main workspace tab
changes. Returning with Back preserves earlier answers. Editing an answer clears
the validation receipt, including while a compiler request is in flight.

The eight pages are Intent, Data, Filter, Columns, Key, History, Dependencies and
Review. The installed catalogue gates the available source contracts, field
types, operations and functions. Eleven paths cover output/input rows,
transaction locations, headers, blocks, verified bodies, inscription rows, and
running output/input/transaction/inscription totals. Output totals support either
counting or summing satoshis; they are not a UTXO balance. Whole-block paths reuse
the existing ordered editor starters before applying the reviewed selections.

Independent sparse rows have an explicit key and duplicate policy. Typed table
state counts or sums from the selected origin, grouping by a constant, block or
transaction key. A group without any matching event has no state entry; the
Wizard does not invent zero rows. Output review explains these distinctions.

Transaction and scalar inscription paths can inspect a real saved parent and pin
a compatible independent same-block scalar export by revision and semantic hash.
No parents are guessed or saved by this flow. Missing/invalid parents have an
explicit prerequisite message. Snapshot and other advanced bindings remain an
editor task, with the Wizard answers retained during that handoff.

`GatewayRecipeWizard.mount(container, callbacks)` takes `getCatalogue`, `request`,
`apply`, `select`, `showHelp`, and optional `renderShape`. The final page calls
`request('/validate', {recipe_json})`, accepts only a successful receipt for the
exact reviewed text, then asks `/preview` for `action: 'describe'`. The returned
compiler schema is preferred; an unavailable schema is disclosed and the local
planned shape remains labelled as inferred. Any example values are illustrative.

Only the explicit **Use this recipe** action calls `apply(text, receipt)`.
The editor owns the confirmation and asks even if the current draft is clean.
Cancellation preserves the exact draft and answers. Acceptance opens JSON as a
normal unsaved editable recipe. The Wizard has no Save, indexing, downloader or
run-admission operation.

Verification commands:

```text
node scripts/test-recipe-wizard.js --reference <help-reference.json> --out <fixture-batch.json>
node scripts/test-recipe-wizard-browser.js --compiler-profile <isolated-profile> --out <evidence-directory>
node scripts/test-recipe-wizard-workspace-browser.js --profile <compiled-profile> --out <evidence-directory>
```

The model test emits 79 cases covering all paths, fields and keys, grouped state,
count/sum, optional filters, exact unsigned 64-bit values, and pinned dependency
syntax. All 79 passed the existing real compiler in the dedicated preflight
profile. Compiler acceptance checks the recipe definition; it does not claim
that hypothetical dependency fixtures have stored parent coverage.

The source browser mounts the actual editor replacement hook and uses the real
compiler, while preventing saves and indexing. It checks a beginner output path,
Back correction, clean/dirty replacement cancellation and acceptance, exact-text
receipt rejection, stale validation, stateful totals, a saved-parent transport
fixture, focus, narrow widths and page-switch retention. The parent transport
fixture is labelled synthetic in the harness; its generated lookup still goes
through the real compiler. Compiled full-workspace journeys are separate from
these source checks. The final R25 C3 compiled journey passed all five groups: real
compiler shape; clean/dirty confirmation; adopted JSON; verified genesis Output
with the computed 5,000,000,000-satoshi value; temporary scalar count; workspace
retention; and 390/320-pixel review. The audit compares exact registry/run state
and relevant network settings, rather than unrelated changing peer telemetry.
Evidence is under `build/recipe-workspace-r25/c3-wizard-workspace`. Its screenshots
show the actual computed row/value and verified sample provenance beside the
canvas. The C3 first-entry test also passed with 44-pixel card clearance and
stable positions across four viewport widths. That harness now waits two iframe
animation frames after Help readiness, because the Help fetch can finish before
the graph's first visible paint; it does not edit or arrange the graph.
