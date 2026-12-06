# Recipe learning and reference system

For the experimental Alchemy bench, use [Memory and parent links](ALCHEMY-MEMORY.md). The instructions below cover the earlier Recipe tab and Wizard.

Open the **Recipe** tab. The graph opens on the left and the **Recipe Guide**
opens on the right. Its first action opens the **Wizard**. The tools toolbar
contains **File**, **Edit**, **Recipes**, **Flow**, **Find**, **JSON**,
**Output**, **Wizard** and **Help**. The graph and tools use the same draft.

The guide home links to getting started, the first-index walkthrough, canvas
controls, ports and connections, JSON, inscription metadata and reference
search. The pinned toolbar has **Back**, **Home**, **Forward**, **Up** and search.
The pinned footer shows the path to the current topic. In the scrolling contents,
select a title to read it or use its chevron to show its children.

**Maximise** gives the guide the full workspace width. **Restore** returns to
the split. **Close** releases the space to the graph. Use **Expand recipe tools**
at the canvas edge to reopen the same page. At narrow widths the tools use the
available content area and closing them reveals the graph. Switching workspace
tabs retains the draft and guide reading position for the current session.

## Build a draft and see what it writes

In a typed Flow, select a function call and open **Function → Byte formats**.
Choose **JSON item (UTF-8)** to read exact number tokens and ordered member
pairs, **Unsigned LEB128 (128-bit)** for an exact integer at a byte offset, or
**ARC4 historical transform** for a legacy carrier with a supplied key.
**CBOR item** and **Brotli decompress** use the existing decoders. The node
lists its input order. In Recipe Help, search the function name for result
fields. Check the returned state before reading a value.

Open **Wizard** to choose one row per matching item or a running total.
The next questions depend on your answers. A running output total can either
count outputs or sum their values. A row recipe can ask which fields to keep.
Review shows what Gateway chose automatically and lets you revisit choices.

For example, choose **Inscription reveals → Keep metadata**. The reveal
reference identifies the row. Its `metadata_hex` column carries the raw bytes
of metadata tag 05 as hexadecimal text. Reveals without the tag are skipped.
Reading individual keys inside those bytes requires a separate decoding step.
You can inspect the fields and any filter in Review before adopting the draft.

After testing a reveal recipe, choose **Inspect metadata** beside a computed
row to read the CBOR value. Open a map entry or array element to explore it.
Integer values keep their exact digits. Duplicate and non-text keys have
their own entries. You can copy the original hexadecimal encoding even when
the value is malformed. An empty field is identified separately. The action is available for a
column that every write to its table takes directly from the reveal’s
`metadata_hex` field, including a renamed column. The result keeps its
original draft identity, row key and input block.
The installed compiler checks the definition before the Wizard asks to replace
your current draft. After confirming, you can edit it in JSON or on the canvas.
Advanced contracts and richer programs can be authored in the ordinary editor.

Open **Output** on any draft to see its tables, keys and known columns.
An illustrative row uses type placeholders or literal values from the recipe.
To compute a row, select a bundled Bitcoin block or an available local height
and choose **Test exact draft**. For example, the transaction locator on
bundled **Block 1** returns its single coinbase transaction. The result shows
the verified input hash and the fingerprint of the exact text that ran.

Computed rows are grouped by output table. Each named column shows what the
row returned for that field. A missing field has its own label. JSON null,
false, and an empty string remain distinct. Expand a row to read its exact
JSON, including complete numbers and nested values.

A test uses temporary state and reads up to two blocks. It checks a two-second
evaluation deadline and displays at most 100 rows. Use **Refresh inputs** to
rescan available local data. A verified block with
zero matching events produces a valid empty result. If a body is missing,
an ordered recipe needs earlier state, or a pinned dependency is required, the
page explains which prerequisite applies. Native and streaming contracts with
additional execution requirements can still be described. **Cancel test** stops
the request. Editing the draft clears the previous result.

The five **File** starter buttons create editable examples. Each adjacent
**?** opens its own guide article. **Recipes** contains the saved definitions
already present in the profile.

## Learning path

The guide has five explicit starting points: **Learn the basics**, **Understand
the concepts**, **Build a recipe**, **Run and use results**, and **Exact
reference**. These are navigable overview pages, with progressively disclosed
children, rather than labels placed on a flat catalogue. The beginner path links
to the next practical step early. Concepts explain documents and metadata,
sources and storage, values and variables, and programs and saved results.
Authoring groups the canvas, walkthroughs, actual menus, metadata inspection and
AI guidance. Validation, execution, limits and troubleshooting sit together in
the later run-and-results path.

Every article has one explicit curriculum parent in the versioned
`navigation` data in `recipe-help-content.js`. The reader combines that data with
the installed reference to build the actual navigation tree. A breadcrumb is
the real parent path to an entry. Contextual links let the same concept be
reached from another workflow without copying or relocating its canonical page.

Start with **Start here**, **How the parts fit together** and **A practical first
editing session**. These explain a recipe, source, event, field, operation, table,
key, saved definition and reviewed run in ordinary language. The canvas practice
tutorial walks through the actual Output values starter, ID/name editing, field
selection, retained key, validation and saving. It stops before execution.

The detailed articles explain the tools pages, graph and node controls, named
ports and connection types. They cover source, storage and profile choices,
scalar and typed expressions, instructions, variables, tables, dependencies,
lookups and exports. The JSON and metadata articles cover exact identity,
namespaces, CBOR inspector types, selectors, paging and preservation. Limits
and troubleshooting have their own paths. Diagrams
show the source-to-result workflow and the FIFO range pipeline. The glossary and
generated reference remain searchable alongside this beginner material.

**Tutorials are download-only.** Download the complete JSON, then use the existing
**File → Import JSON** flow and its modified-draft replacement decision. Help does
not directly adopt a recipe, save a definition, arm a track or execute an index.

## Canonical reference hierarchy

- **Source → exact contract → event fields** retains history, storage and source
  profile context. A scalar source field and an ordered contract field with the
  same short name remain separate. Exact-path and dynamic-tail bindings also
  retain distinct entries.
- **Function purpose → function name → signature → arguments** separates the
  eight practical families from exact callable variants. A signature shared by
  several source contracts keeps one page with all admitted scopes; source
  pages link to it. No source relationship is inferred from its purpose group.
- **Function name or instruction → structured result → member** keeps a fixed
  shape under its producer. CBOR map-pair members sit below `cbor_item.pairs`;
  frozen groups entries sit below the `builder_freeze` instruction. Input-defined
  object/list shapes keep their explicit policy instead of invented members.
- **Grammar family → structure → property** groups recipe/table declarations,
  scalar forms, typed forms, external bindings, graph serialization and metadata
  transport. Canvas node/port names, metadata actions/types/paths, installed
  binding lists and limits have their own exact reference domains.
- **Walkthrough → checked JSON example** keeps prerequisites and expected results
  next to the download. The output-values JSON belongs to the Bitcoin walkthrough
  and is linked from the canvas exercise. Glossary terms belong to the glossary.

Unknown future function names and structures remain visible in explicit new-item
groups. A genuinely unassigned article is reported by the model audit. An empty
fallback group is not a reason to display an empty navigation branch. Current
entries are never silently merged merely because they share a short label.

The pure navigation audit checks the actual tree for one placement per entry,
valid parents, complete breadcrumbs, cycles, unreachable nodes, exact article
crosslink targets, producer/member ownership, exhaustive purpose groups and
preserved source-profile/dynamic-tail variants. Deliberate duplicate, missing and
unassigned cases verify that drift produces a diagnostic. It uses the reader's
actual exported model, rather than a second implementation of the hierarchy.

Run `node scripts/test-recipe-help-navigation.js --reference <help-reference.json>`
alongside the existing model and preservation checks. The independent R23
preservation check compares the captured R22 reference and all 759 legacy entry
IDs, exact executable reference values and tutorial documents; reorganization
may add navigation pages but must retain the full article corpus.

## Installed reference and drift

`GET /api/v1/index/recipes/help-reference` is a local-management, GET-only,
no-store endpoint accepting no user/query input. Its bounded response contains:

- Reference/package version, current application and public standard versions,
  source fingerprint and a fingerprint of the entire reference response.
- The exact current compiler capability catalogue, including source/state
  variants, signatures, field types, optional/invalid status, built-in bindings
  and declared storage contracts.
- Structural fields reflected from the current recipe, graph, dependency,
  lookup/export and metadata request/response/inspection types, plus the actual
  typed instruction/value/range wire forms.
- Current compiler/interpreter and metadata bounds.
- Complete nested tutorial JSON, compiled by this build, with semantic hashes,
  prerequisites, steps, expected results, limitations and verification scope.
- A coverage inventory with counts of sources, function names, source-field
  paths/bindings, contracts, syntax groups and tutorials.

Narrative meanings are maintained in `ui/shell/recipe-help-content.js`. Each
current function, argument, source field, structural property and limit has a
plain-language explanation. Contract-specific meanings take precedence over a
shared name; for example scalar reveal `content_type` is text, while ordered
reveal-table `content_type` is exact bytes. New signatures without an explanation
are explicitly marked undocumented rather than assigned invented behavior.

Structured results are individually searchable too: 11 fixed result/binding
groups contain 42 members, including CBOR item/map-pair descriptors, script
tokens and token lists, Brotli status, range split `taken`/`rest`, destination
classification, list/token loop bindings and frozen groups-builder entries.
Tests evaluate small inputs through the actual interpreter and compare exact
member names/types, as well as representative meaning checks. Every currently
advertised object/list-producing function must have either one of those checked
shapes or an explicit input-defined result policy. Arbitrary members preserved
by `object_set`, list operations and member lookups are not falsely presented as
a fixed global schema.

The source fingerprint covers all non-test recipe implementation files, the
editor bindings and Help content/reader/host assets. A source-manifest test fails
if a new recipe Go file is omitted. Reference tests compare the catalogue to the
real implementation and verify narrative coverage for current sources,
functions, arguments, fields, operations and admitted node kinds. The complete
recipe still requires compilation: a list of available signatures is not a
promise that every cross-product of source, storage and profile is supported.

## Checked tutorials

| Tutorial | Checked behavior | Boundary |
| --- | --- | --- |
| Transaction IDs | Scalar interpreter emits one expected transaction row from a synthetic event. | No balance, spend state or live-chain claim. |
| Output values | Installed output-values definition emits the exact genesis output reference, block hash and 5,000,000,000 amount from the bundled offline fixture. | Creation value is not proof of unspent status. |
| Text inscription reveals | Real extraction from a bounded synthetic witness envelope feeds the scalar recipe; exact content-type matching and rejection are checked. | A reveal coordinate is not conventional ID, inscription number or present ownership. |
| Sat ranges | Installed FIFO ranges definition is compiled and evaluated on the bundled genesis and block-one fixtures in temporary private/native generations; physical batch/head parity is checked. | This does not create new mainnet history in the review profile. A real run still needs an admitted continuous prefix. |

All four pass the public registry compiler as complete nested documents. Typed
literal uint values use decimal strings; the sparse output adapter emits exact
JSON numeric tokens for uint row members. Clients must preserve integer precision.

The browser creation exercise checks the real UI sequence independently of the
downloaded examples. Its saved definition is a QA artifact only and is never run.

## Connections and visual meaning

Connections use rounded right-angle routes. Wires that share a port branch near the pin. A short break in one line marks a crossing. Automatically placed cards can move a short distance to make room. Moving a card yourself preserves its saved coordinates. Execution
is solid with triangle ports, declarations are dashed with square ports, values
are solid with circle ports, and table references are dotted with double-square
ports. Green, amber, blue and purple accents reinforce these distinctions. Printed
node kinds and named ports provide meaning without requiring colour perception.

A click or Enter/Space selects a connection and shows its exact endpoints.
Selection does not remove it. **Find → Find connection** exposes every connection
individually, including connections hidden by the current graph focus.
**Disconnect selected connection** is explicit; **Flow → Undo** can restore a
recorded disconnect. Escape clears selection. Shared pins and extreme zoom can
still coincide geometrically; the exact connection chooser is the reliable
alternative in those cases.

## Scope and honest boundaries

Help describes the installed implementation; it cannot establish user intent,
missing source history, dependency availability or execution admission. Arbitrary
user variable names and object member names remain program-defined, so the guide
explains declaration/scope rules and the current built-in result shapes rather
than pretending there is one global variable list. Current UI representability
is narrower than the full compiler: valid structures outside it remain in JSON.

Metadata inspection is separate from executable validation. CBOR-only values
outside the recipe can remain opaque in the attached template; a JSON download
cannot carry them. Imported CBOR normalizes JSON spelling and can change saved
identity. The guide explains these distinctions instead of silently rewriting
or hiding them.

This pass adds no denomination operations, themes, 0.8.1 modules, release or
deployment action. Live data acquisition and index execution are not part of the
Help workflow. The branching Wizard preview handoff and browser evidence are
in `build/recipe-wizard-r26/`.
