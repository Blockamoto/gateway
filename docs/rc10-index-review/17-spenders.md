# TXO Spender Index

[Gateway RC10 review](README.md) · 17 of 52 · Locators and reverse lookups · **Optional track**

Start with an outpoint, the transaction ID and number of a previous output. This index finds the recorded input that spends it. It works in the opposite direction from reading an input’s previous-output reference.

## What one search row holds

| Component | Width | Function |
| --- | --- | --- |
| Previous transaction ID | 32 bytes | Exact funding transaction key |
| Previous output number | 0–4 bytes | Complete the key using the file’s chosen width |
| Spending height delta | 0–4 bytes | Resolve the spending block |
| Spending transaction and input numbers | 2 + 2 bytes | Identify the input within that block |

## What the lookup returns

The **36–44 byte** record gives the spending coordinates. It needs no separate input offset vector of its own. It omits the spender’s transaction ID, amount, script and custom results. The input position can come from Input Locators. Without it a reader can parse an available matching block.

Given the earlier output’s key directly, this track works alone. Starting from a displayed output can require first resolving its funding transaction ID. Table can independently search saved previous-output fields. A Table filter does not automatically use this index.

## Measured cost and limits

**213,011 ordinary inputs** produced 8,411,619 key bytes at 38–40 bytes per row. With 7,815,384 bytes of block records, 3,795,384 of file structures and a 6,466-byte manifest, the folder total was **20,028,853 bytes**. The special coinbase inputs supplied no spend keys.

## Review point

No hit means unknown in saved history. A hit survives loss of the body as a saved link. To check the original spending input, obtain its source bytes.

## Evidence

Gateway RC10 · [locator_runs.go](../../locator_runs.go) · [locator_http.go](../../locator_http.go) · [table-locators.js](../../ui/shell/table-locators.js) · [table-global.js](../../ui/shell/table-global.js)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[14  Input Locators](14-inputs.md) · [24  Table outpoint order](24-table-spend.md) · [35  UTXO Set](35-utxo.md)
