# Table match review

**Release scope** — Twelve editable examples produce records from saved Bitcoin fields. The [0.7.9 parity plan](TABLE-PARITY-PLAN.md) covers reveals and Bitmap Standard. The [recipe inventory](TABLE-RECIPE-INVENTORY.md) also includes later projections. A start height below is the recipe’s scan threshold, not proof that a protocol launched there.

## Try a recorded block

Open **Table → Index → Bitcoin data**. Save Transactions, Inputs and Witness items for block 792435 if the body is available. For SRC-20, use Transactions, Inputs, Outputs and Locking scripts instead. Under **Calculate → Recipe → Parsed records**, choose **Reveal records**, set **As of block** to 792435 and select **Calculate**. Expect 877 rows for that single block. **Open rules…** and **Save rules** exchange the JSON definition. A later starting block can reproduce individual reveals but leaves earlier registration history unknown.

## What the examples establish

| Example | Start | Evidence and boundary |
| --- | ---: | --- |
| [Reveal records](../examples/table-match-inscriptions.json) | 767430 | Compared 1,011 reveals with isolated 0.7.9 helpers. Blocks 792435, 843701 and 908657 yielded 877, 78 and 56. Includes witness and script positions, transaction-wide occurrence, tags, content digest and flags. No global numbering or current location. |
| [District claims](../examples/table-match-districts.json) | 792435 | Standard origin. The first eligible `0.bitmap` was `953i0.792435`. Checks original bytes, media type, height and earlier winners. No full registry replay or development chain comparison. |
| [Parcel claims](../examples/table-match-parcels.json) | 792435 | Standard parent and target checks. At `1362i0.843701`, input 1 revealed `0.0.bitmap` and input 0 spent the tracked parent output. The bounded proof verifies that link. Registration remains pending. |
| [Metadata](../examples/table-match-metadata.json) | 767430 | Joins repeated tag 05 in order, then projects selected CBOR paths. Three rows at 835664, starting at `3437i0.835664`. The old helper comparison covers raw metadata. Decoding is a later projection. |
| [BRC-20 messages](../examples/table-match-brc20.json) | 767430 | Later JSON filter. At 792435, 394 messages across 31 tickers. At 835664, 3,251 messages. No supply, transfer settlement or balance validation. |
| [BRC-420 messages](../examples/table-match-brc420.json) | 767430 | Later combined projection. Synthetic deployment and reference rows retain their original occurrences. No deployment-to-mint link is established. |
| [BRC-420 deployments](../examples/table-match-brc420-deploy.json) | 767430 | Synthetic JSON with `p=brc-420` and `op=deploy` retained price text `0.50`. No deploy acceptance check. |
| [BRC-420 references](../examples/table-match-brc420-references.json) | 767430 | Synthetic exact `/content/<64 lowercase hex>i<index>` accepts 4294967295 and rejects overflow and trailing text. No ownership or payment proof. |
| [BRC-2 messages](../examples/table-match-brc2.json) | 767430 | Later projection combines the two filters below. A synthetic transaction retains occurrences 0 and 3. Both readers share one JSON decode per body. |
| [BRC-2 programs](../examples/table-match-brc2-programs.json) | 767430 | Synthetic `brc20-prog` call exposes the contract and data. No program execution. |
| [BRC-2 withdrawals](../examples/table-match-brc2-withdrawals.json) | 767430 | Synthetic `brc20-module` withdrawal requires `BRC20PROG`. A wrong module fails. A match does not settle funds. |
| [SRC-20 messages](../examples/table-match-src20.json) | 793068 | Later output projection. Four multisig messages at 835664. Synthetic P2WSH starts at 865000 and fails one block earlier. The 18-place quantity is a conversion, not a ledger. |

No positive BRC-420 or BRC-2 message appeared in the sampled blocks. Those examples have synthetic positive cases only. The [reader](../ui/shell/table-match.js) bounds document size, nesting and work. Missing bodies, incomplete history or a failed calculation cannot establish absence.

## Reproduce offline

Run from the repository root with Node. The first three checks use repository fixtures only.

```sh
node scripts/test-table-match.js
node scripts/test-table-match-messages.js
node scripts/test-table-match-parcel.js
```

For the historical comparison, also provide Go, Git objects for tag `v0.7.9` at `a9b1722aee6d150af96822da2329ae54bf178de0`, two local hash-named `.block` files for 792435 and 908657 from the [reference list](../testdata/table-header-reference-079.json), and a Genesis-first file of 80-byte headers through 843701. Substitute the local paths below.

```sh
node scripts/test-table-match-real.js path/to/indexes/sources --legacy
node scripts/test-table-match-parcel.js --legacy --headers path/to/headers.bin
```

The [comparison](../scripts/test-table-match-real.js) compiles selected parser and media helpers from the tagged source. It never runs the full old app. The [parcel test](../scripts/test-table-match-parcel.js) checks the pinned header prefix, hashes and commitments of [11 archived blocks](bitmap-evidence/parcel-0-0/source-manifest.json) totaling 17,303,589 bytes. It follows 11 positive spends and tests missing and conflicting evidence. Ordinary scans still need continuous registration history, a verified parent location and the target block’s transaction count to decide a claim.
