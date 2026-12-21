# Table field library

Open **Fields → Field library** or **Recipes → Field library**. Choose a field at its original Table level. Open **ƒx** to read the expression, then expand the selection summary to see which other fields it needs. **Add selected** copies those field formulas into your current recipe. The editor leaves existing formulas and saved data in place. Adding fields does not start an index run.

## Try one output

1. Choose **Destination**. The library also selects **Script type**, **Payment address** and **Bare public key**. An empty workbook gains four fields. The six functions they call are already available, even before you choose a field.
2. Select **Add selected**. Expand block 0, Transactions, transaction 0 and Outputs. The Genesis output has a bare public key. Its **Payment address** has no value, and **Destination** shows that public key.
3. Select the **Destination** cell to see `Destination = COALESCE([Payment address], [Bare public key])`. Open **Functions** and inspect `COALESCE`. Use **Make a copy** to edit a function and refer to your copy by its new name.
4. For a block example, choose **First sat name**. Block 0 should display `nvtdijuwxlp`. A transaction example is **Output sats**. The Genesis transaction totals 5,000,000,000 sats.

## Selection and saving

- The five groups offer 67 additional fields. All [48 built-in functions](TABLE-FORMULAS.md#read-copy-and-change-a-function) are visible in an empty recipe. The library adds only field formulas. No extra field becomes visible or armed until you choose it. Indexing a field requires a separate decision on the [Timeline](TABLE-TIMELINE.md).
- **Select shown** includes visible matches, plus any dependencies. Open **Coordinates and lookup keys** first to include optional keys. Search includes field names, groups, scopes and formula text. **Clear** resets the selection without changing the recipe.
- A matching existing definition is reused. Conflicting code under the same name blocks the addition. Finish or cancel any draft first. A recipe can hold 128 definitions. The 67 library fields and 44 original Bitcoin formulas use 111 slots, leaving 17 for your own functions or fields. Built-in functions take no slots.
- **Output sats** reads serialized transaction bytes. A saved run that needs those bytes requires the raw block source. Retaining a full block is a separate storage choice. The result of a formula cannot restore missing source bytes.

## Field catalogue

Each group links to the exact source used in Table. Italic names are optional coordinates and lookup keys.

### [Payment destinations](../examples/table-index-address.json) · 9

Read mainnet addresses or valid bare public keys from locking scripts. A payment can still appear here after its output is spent.

| Table level | Fields |
| --- | --- |
| Outputs | Script type, Payment address, Bare public key, Destination, Payment sats, *Payment coordinate*, *Address history key*, *Payment position key*, *Address script key* |

Functions · `PAYMENT_HEX`, `PAYMENT_SCRIPT_TYPE`, `PAYMENT_BASE58`, `PAYMENT_WITNESS`, `PAYMENT_ADDRESS`, `PAYMENT_PUBLIC_KEY`, `PAYMENT_POSITION_KEY`.

### [Outpoints and UTXO inputs](../examples/table-index-outpoints.json) · 20

Original input and output coordinates, spend references, UTXO creation rules and lookup keys. An eligible output can still be spent. Only replaying history can establish current ownership.

| Table level | Fields |
| --- | --- |
| Transactions | Duplicate coinbase exception, *UTXO transaction key*, *UTXO bridge key* |
| Inputs | *Input coordinate*, Coinbase input, Coinbase hex, Coinbase text, Previous outpoint, *Spend lookup key*, *TXIO input key*, *Pending reference key* |
| Outputs | *Output coordinate*, Outpoint, *Output lookup key*, *TXIO output key*, *UTXO position key*, Coinbase output, Creation eligible, Eligible amount, Output sats so far |

Function · `COINBASE_TEXT`.

### [Blocks and transactions](../examples/table-index-chain.json) · 14

Block time and compact target, serialized transaction measurements and totals. **Block output sats** appears on the block row. **Cumulative output sats** adds that field from Genesis through the current block. See [worked example and history rules](TABLE-FORMULAS.md#add-transactions-and-carry-a-total-across-blocks). The block counts, weight and byte totals remain on the final transaction in the original order.

| Table level | Fields |
| --- | --- |
| Blocks | *Block coordinate*, Block time UTC, Bits hex, Block output sats, Cumulative output sats |
| Transactions | *TX coordinate*, Virtual bytes, Output sats, Block input count, Block output count, Block witness TX count, Block stripped bytes, Block weight, Block virtual bytes |

Functions · `UTC_BLOCK_TIME`, `READ_LE_UINT`, `READ_COMPACT_SIZE`, `OUTPUT_TOTAL`, `COUNT_FLAGS_BEFORE`, `SUM`, `SUM_BEFORE`.

### [Witness scripts and reveals](../examples/table-index-scripts.json) · 11

Inspect witness positions and complete ord envelopes. Choose an occurrence inside the formula, counting from zero. The script position follows the earlier reveal scan. Proving the spend type also needs the previous output.

| Table level | Fields |
| --- | --- |
| Witness items | Annex candidate, Reveal script index, Reveal script hash, Envelope count, First envelope offset, First content type hex, First body bytes, First content hash |
| Script tokens | Offset in script, Push offset in script, Ord marker |

Function · `READ_ORD_ENVELOPE`.

### [Sat issuance](../examples/table-index-issuance.json) · 13

Show the scheduled first and last sat of each subsidy and the first sat’s Ord properties. On coinbase outputs, count only newly issued sats and show their range with an exclusive end. Fees and later movements need separate history.

| Table level | Fields |
| --- | --- |
| Blocks | Sats issued before, First sat, Last sat, First sat rarity, First sat name, First sat decimal, First sat degree, First sat percentile |
| Outputs | Issued sats, Subsidy offset, Issued range start, Issued range end (exclusive), Issued range output offset |

Functions · `SATS_BEFORE_HEIGHT`, `SAT_RARITY`, `SAT_NAME`, `SAT_PERCENTILE`.

## Limits of a row

- **Creation eligible** applies the output creation rule. An eligible output can be spent later. Check **Find** for funding and spending references, including repeated transaction IDs. Calculate the unspent set or address balances against verified spending history.
- Sat issuance describes the subsidy. Tracing a sat through fees and spends requires prior allocations. A script marker alone cannot prove an inscription. A parsed BRC-20 message alone cannot prove a balance change.
- The existing **Calculate** views handle history, repeated matches and state. District and parcel winners require continuous evidence. Missing history can leave a result pending. [The 0.7.9 comparison](TABLE-079-FIELD-AUDIT.md) separates those cases from ordinary fields.

See [preview checks](TABLE-RELEASE-CHECKS.md) for the tested ranges and the remaining release work.
