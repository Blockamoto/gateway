# Saved Bitcoin datasets

[Gateway RC10 review](README.md) · 22 of 52 · Bitcoin Table stores · **Optional Table storage**

A user can retain Bitcoin data as a Table source. A source may carry actual values, a checked header reference or a complete block for its range. It has a different lifetime from the four Timeline lookups.

## What may be stored

| Representation | Contents |
| --- | --- |
| bitcoin.bin | Bounded Bitcoin dataset. The selected groups determine which transaction, input, output, amount, script, witness and related rows are present. |
| Grouped records | Data records and variable bytes, including sorted row-number arrays where the full record format supports them. |
| Native columns | Specifically selected values, required counts and source receipt. The ordinary full-record search arrays are skipped. |
| Header or raw source | A header-only view may refer to the local chain. Selecting full source blocks can retain another copy of body bytes. |

## Where a calculation gets its input

The reader can use a compatible saved source. A source plan may also load checked block bytes temporarily for a calculation. Saving that calculation does not automatically preserve those source bytes.

An RC10 locator can open a specific position through its lookup path. The Table calculation engine does not universally replace all source reads with that path. A user should be told which source and range the calculation will need before approving work.

## Evidence in this profile

The reviewed Table tree contained the four locator folders. No materialized Bitcoin dataset, formula result or user-created search index contributed to the active byte totals. The following Table reviews cover available code paths and isolated examples.

## Review point

Before retaining full blocks inside a Table source, check whether an existing body owner or an independently retained column can meet the same lifetime requirement.

## Evidence

Gateway RC10 · [bitcoin_table_bitcoin.go](../../bitcoin_table_bitcoin.go) · [bitcoin_table_lookups.go](../../bitcoin_table_lookups.go) · [table_formula_inputs.go](../../table_formula_inputs.go) · [table-inputs.js](../../ui/shell/table-inputs.js)

## Related reading

[23  Table transaction ID order](23-table-tx.md) · [24  Table outpoint order](24-table-spend.md) · [25  Native Bitcoin columns](25-columns.md)
