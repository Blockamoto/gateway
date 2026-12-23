# Workbooks and saved views

[Gateway RC10 review](README.md) · 47 of 52 · Other sources and saved views · **Browser storage**

A user can design a Table, select columns, keep a view open and run an index. Those actions leave different records. A browser preference can survive even when the underlying source or search is gone.

## What belongs to the browser

| Saved item | What it describes |
| --- | --- |
| Workbook | Draft formulas, custom functions and the selected workbook definition. |
| Child table definitions | How child rows are defined. The saved definition is different from materialized child results. |
| Global Table views | Which views are open and which is active. Reopening one does not prove that a field index has been built. |
| Column preferences | Order and visibility for the selected scope. |
| Track overrides | Range and presentation preferences. A chosen range alone cannot establish committed coverage. |

## What belongs to the worker

The worker receives an isolated approved plan. An in-progress job can have its own durable state. A saved calculation lives under the Index folder. A requested search has its own source-bound manifest. These have independent lifetimes from browser drafts.

A new browser profile or changed local origin may show different preferences while the underlying index files still exist. An export should identify whether it carries a definition, a result or data sufficient to repeat the calculation.

## Review point

Include both browser state and disk ownership in a future export review. This audit examined the code paths and did not read personal browser data.

## Evidence

Gateway RC10 · [table-formulas.js](../../ui/shell/table-formulas.js) · [table-children.js](../../ui/shell/table-children.js) · [table-global.js](../../ui/shell/table-global.js) · [table-columns.js](../../ui/shell/table-columns.js) · [table-track-ranges.js](../../ui/shell/table-track-ranges.js)

## Related reading

[28  Custom field definitions and results](28-custom.md) · [30  Child rows and their indexes](30-child.md) · [31  User-created Table indexes](31-secondary.md)
