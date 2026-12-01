# Recipe canvas and typed metadata â€” 0.8.0

The Recipe canvas fills its entire workspace panel. File, Recipes, JSON, Help, draft status, Validate and Save sit in a compact overlay toolbar. Graph controls and node details also overlay the canvas, so opening a tool does not resize the graph.

New flow type starts with **Event program Â· output rows**. Event programs expose declarations, event loops, state and expressions. Simple projections remain explicit choices for transaction IDs and output fields. Find a primitive selects and reveals a node; Program returns to the declarations and event loop. Fit, zoom, keyboard pan and touch navigation change only the view.

## Author and inspect

1. Open the current preview and select **Recipe**. Use **Recipes** to load a saved draft, or choose a type in **New flow type** and select **New flow**.
2. Edit the graph or open **JSON**. The public document places the executable fields directly under `gateway.recipe`; unrelated namespaces remain part of the document.
3. Select **Validate draft**, then **Save draft** when ready. The toolbar's status control opens the full draft and validation messages. Saving does not start a run.
4. Open **File â†’ Inscription metadata â†’ Preview fields**. This prepares a CBOR snapshot without downloading or saving it.
5. Use **Recipe fields**, child rows, breadcrumbs or a JSON path such as `["gateway","recipe","name"]`. The inspector shows actual CBOR types, values and bounded raw bytes.
6. Select **Export metadata CBOR** to download the prepared document, or use **Import inscription metadata** to inspect and import a local CBOR file.

Escape closes the current tool and restores its focus target. Optional panels scroll within the Recipe workspace. Draft replacement requires the existing unsaved-change decision, and delayed loads or imports cannot override newer edits or navigation.

## One document tree

JSON and CBOR have the same namespace paths: `gateway.recipe.id`, `.name`, `.source`, `.version`, and the recipe's nested fields. There is no embedded JSON-string recipe or separate definition copy. The recipe version is `1`; graph version fields describe graph structure within it.

Exact JSON saves, loads and downloads preserve their UTF-8 bytes and JSON fingerprint. Graph edits replace only the recipe subtree, retaining unrelated JSON namespace text exactly.

**CBOR import normalizes JSON text; validate and save as a new revision.** Whitespace, key order and numeric spelling may change. The resulting JSON can therefore have a different JSON hash, semantic fingerprint and saved revision. Numeric values are encoded without passing through JavaScript floating point.

CBOR-only fields outside the recipe remain in the imported metadata template and inspector. The UI identifies these fields as omitted from JSON downloads. CBOR export preserves them; incompatible namespace collisions fail explicitly. The [document and API specification](080-RECIPE-METADATA.md) describes the exact shape, number encoding, preservation rules and limits.

## Verification

Source-level UI evidence is under `build/flow-builder-r18/overlay-component-c6/`. It covers full-panel canvas bounds at desktop and narrow sizes, toolbar ordering and non-overlap, bounded tool scrolling, exact nested JSON requests, a saved document with more than 100,000 values in an unrelated namespace, preservation of opaque JSON numeric tokens, and asynchronous draft/focus guards. Graph-mode evidence is under `build/flow-builder-r18/graph-modes-c2/`.

The following suites exercise a fresh compiled offline preview:

```text
node scripts/test-recipe-metadata-typed-browser.js --profile <offline-preview-profile>
node scripts/test-recipe-metadata-browser.js --profile <offline-preview-profile>
```

The typed suite checks actual namespace paths and CBOR bytes, explicit normalized imports, exact JSON saves, invalid-document inspection, opaque entries, pagination and stale inspection responses. The second suite covers template preservation, namespace collisions, cancelled replacement, context clearing on Load and delayed import fencing. Each writes its result and screenshots beside the supplied profile. Run state and download counters are checked independently of authoring actions. Compiled-preview results belong to that preview's evidence directory; source fixture results alone do not claim compiled-runtime validation.

Both suites passed on the final R18 c4 compiled offline preview. Evidence is under `build/flow-builder-r18/c4-metadata-preview/typed-metadata-browser-evidence/` and `metadata-browser-evidence/`. The typed inspector screenshots at 1440, 430 and 320 pixels were visually reviewed; its tool panel remains within Recipe bounds and scrolling it does not move the Recipe toolbar. The two suites made two explicit UI saves in total, with unchanged run state and block-download counters. These authoring checks do not execute a recipe.
