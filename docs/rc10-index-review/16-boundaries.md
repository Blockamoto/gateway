# Finding a child locator

[Gateway RC10 review](README.md) · 16 of 52 · Locators and reverse lookups · **Internal index**

A transaction’s ordinal tells Gateway which transaction you mean. To jump to its third input, Gateway must also know where that transaction’s input rows begin. Each child track keeps its own answers.

## Example with four transactions

| Transaction number | Inputs | First input row | Stored extra count |
| --- | --- | --- | --- |
| 0 | 1 | 0 | Implicit zero |
| 1 | 3 | 1 | 0 |
| 2 | 1 | 4 | 2 |
| 3 | 4 | 5 | 2 |
| End boundary | 9 in total | 9 | From group count |

## Read a child in constant steps

Every transaction contributes at least one input and one output. For a given child track, add the transaction number to the saved number of preceding extra children. That gives the start row. The next boundary gives the end. Check the child number, add it to the start row and read the three-byte position there.

Transaction 3’s input 2 is row **5 + 2 = 7**. Its position starts **21 bytes** into the position vector. Only the position is block-relative. The 21 describes a location inside the lookup file.

## How much space?

For N transactions and R child records in one block, store **N − 1** boundaries. The width is the smallest whole number of bytes that holds R − N, from zero to three. Every transaction having exactly one child means no boundary bytes. These four transactions need three one-byte entries for inputs.

## Review point

Child counts can differ between tracks. Their independence allows either lookup to run without Transaction Locators. Reducing repeated block details is a separate question.

## Evidence

Gateway RC10 · [locator_wire.go](../../locator_wire.go) · [locator_piece.go](../../locator_piece.go) · [RC10-ARCHITECTURE.md](../RC10-ARCHITECTURE.md)

## Related reading

[14  Input Locators](14-inputs.md) · [15  Output Locators](15-outputs.md) · [49  The cost of the four lookup stores](49-costs.md)
