# One output, three ways to find it

[Gateway RC10 review](README.md) · 02 of 52 · Architecture · **Worked example**

In Bitcoin block **170**, the second transaction creates two outputs. Use transaction **1**, output **1** for the second one. Gateway counts from zero. This example follows that same output through the different stores.

## Read the amount by position

| Step | What Gateway knows | What happens next |
| --- | --- | --- |
| 1. Identify | Height 170 and the selected block hash | Match the saved group to this block. |
| 2. Choose | Transaction 1 begins at output row 1 | Add output number 1 to reach row 2. |
| 3. Locate | Output starts are 135, 334, 410 | Entry 2 gives byte 410 in the Bitcoin block. |
| 4. Read | The first eight output bytes hold the amount | Read bytes 410–417 to get 4,000,000,000 satoshis or 40 BTC. |

## Start from a transaction ID instead

Transaction ID search supplies the block and transaction number. The output number then selects the row as above. Given the coordinates already, the Output Locators track can work on its own.

## Start from the previous output

Input 0 of transaction 1 spends 50 BTC created at height 9. The TXO Spender Index can find that input from the earlier transaction ID and output number. It records the link. The input starts at byte 220, which the separate Input Locators track supplies.

## After discarding block 170

In an isolated restart test the three positions survived without a block. The transaction began at 215, the input at 220 and the selected output at 410. Supplying the matching block again restored the amount read.

## Review point

A stored position stays useful after pruning. Reading an amount offline also requires its bytes in some retained source.

## Evidence

Gateway RC10 · [locator_lookup.go](../../locator_lookup.go) · [locator_http.go](../../locator_http.go) · [RC10-ARCHITECTURE.md](../RC10-ARCHITECTURE.md)

## Related reading

[15  Output Locators](15-outputs.md) · [17  TXO Spender Index](17-spenders.md) · [38  Block 170, forward and backward](38-undo-example.md)
