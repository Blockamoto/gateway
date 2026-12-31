# Gateway 0.8.0 RC11 · Test guide

This is an unsigned release candidate for testing on Bitcoin mainnet. Keep your earlier client and its profile. Start with **Offline-sample** for the exercise below. There is no automatic upgrade or 0.7 import.

## Choose one package

| Package | First launch |
| --- | --- |
| Offline-sample | Contains public mainnet blocks 0–170 for a local practice run. Networking starts off in this fixture. |
| Fresh | Checks a bundled header snapshot locally, then connects to Bitcoin peers and follows headers. |
| Standard | Obtains headers from peers without a bundled snapshot. |

Extract to a new writable folder. Check the package digest against `SHA256SUMS.txt`. A checksum detects changes relative to that list. No package signature is supplied. Start `GatewayClient.exe` on Windows or `gateway-client` on Linux. Keep the separate **Gateway Data** directory beside this version. Quit the client before moving any files. Closing a browser tab can leave the client running.

### Reuse blocks without storing another chain

If you have an earlier, compatible Gateway archive, quit its writer and choose **Settings → Storage → Earlier Gateway blocks (read-only)**. Select its Gateway Data folder and save. Leave **Raw Blocks** unarmed when you only want to read that archive. Arming it requests storage in the current profile and can produce a second copy. An existing archive may end before the current header tip. Check the last locally available height and your permission for peer downloads at Play.

This build uses RC11 storage revision 7 and Transactions catalog format 2. Keep older profile markers intact. Changing a marker or moving a live database into another client can leave unrelated checkpoints, recovery logs and active runs pointing at the wrong data. A controlled offline transfer requires a separate inventory, compatibility check and rollback plan.

## First exercise · Find a script without changing the original

Use Offline-sample. In **Table**, open **Recipes → Index recipes**, or use the formula button on **Output Locators**. Select the reviewed Output Locators definition.

1. Open **Byte layout**. An output starts with eight amount bytes, followed by the script length and the script. Return to **Definition**.
2. Under **Try one local row**, choose block **170**, transaction **1**, output **1**. Choose **Preview row**. The original start is byte **410** within that block. Counting starts at zero.
3. Select **Make a copy**. Give it a distinct name such as *Script length position*. Add this line below the existing functions.

   ```text
   LENGTH_START(first) = first + 8
   ```

4. Wrap the existing `start` formula in `LENGTH_START(...)`. For this exercise you can also replace the field with the following complete expression.

   ```text
   LENGTH_START(OUTPUT_START(FIRST_OUTPUT(FIRST_INPUT(TX_START(header_bytes, transaction_count, prior_transactions_bytes), has_witness, input_count), inputs_bytes, output_count), prior_outputs_bytes))
   ```

5. Preview the same row. Byte **418** is the start of the length prefix. The actual script in this example starts at **419**. The prefix can take more than one byte, so adding nine to the output start is not a general rule. To locate script bytes directly in this sample, use the `script_offset` field.
6. Choose **Check formulas**, then **Save revision**. On **Run & look up** set the first and last blocks to **170**. Leave Live and peer downloads off. Choose **Review run**, check the destination, then **Start copy**.
7. Look up the same row on the copy. Expect **418**. Reopen the reviewed definition and preview it again. Expect **410**. Stop and reopen Gateway to confirm the copy still reads **418**. **Clear result** on the copy removes its results independently.

**What changed?** Only the copy's saved positions changed. Preview reads a checked local block. Saving preserves a definition. Running it writes the selected results. A script position should never be interpreted as an amount position.

## Build a state index from a blank page

In **Recipes → Index recipes**, choose **New state index…**. A state index keeps the latest entry for each key. You supply the rules for changing the entries. Gateway saves enough information to undo a block, even if several transactions change the same key.

### Start with a running total

1. Use **Offline-sample**. Name the index *Total created after genesis*. Leave **Inputs** and **Checks** blank.
2. Enter these four output formulas. The same key receives every payment, so each write adds to its earlier value.

   | Field | Formula |
   | --- | --- |
   | Process output if | `height > 0` |
   | Output key | `0` |
   | Output action | `write` |
   | Output value | `old_value + value_sats` |

3. Choose **Check formulas → Save revision**. On **Run & look up**, open **Undo**, set the limit to **12**, save it and close the dialog. The first run starts at block 0. Leave Live and peer downloads off. End at **170** and choose **Review run → Start index**.
4. Look up numeric key **0**. Expect **855000000000**. This counts newly created outputs including the payment in block 170. It includes amounts that were spent again.
5. Open **Undo**. With 12 saved changes the earliest restore point is 158. Enter **6**. The review should show six changes to discard and a new boundary of 164. Cancel to keep all twelve. If you confirm the reduction, the total stays the same. Increasing the limit again only affects future changes.

### Recreate unspent outputs

The four JSON files beside this guide are optional imports. Gateway leaves them alone until you choose **Import…** in a saved or reviewed definition. In a source checkout look in `examples/`. You can also type the same functions and field formulas into a blank state index.

- **rc11-keyed-unspent.json** processes ordinary spending inputs and eligible outputs in transaction order. Each key identifies an output by transaction ID and output number. Its entry holds the amount and script. The recipe includes maturity checks, amount checks and both historical duplicate coinbase exceptions.
- **rc11-keyed-totals.json** groups output totals by the first byte of each locking script. Empty scripts have their own key. It demonstrates repeated updates to a number without any UTXO-specific rule.

Inspect the unspent recipe, check it, save and run **0 through 170**. Expect **171 rows** with a total of **850000000000** satoshis. Select **Show keys** to browse. Try the transaction and output in the next exercise. The same amount and script should be available even when the built-in Transactions tracks have never run.

**Undo belongs to the saved revision.** Its default is 288 blocks, adjustable from 0 to 4,096. The control stays available during a Live run. Copied Chain State recipes use the same control. Position and reference indexes have no mutable entries and get no Undo control. One custom state recipe can run at a time. Stop it to run another. Saved results remain available.

A shared JSON file contains the definition and its fingerprint. It carries neither your data nor your personal recovery setting. An older RC11 build may skip newer recipes or reject a nonstandard recovery limit. Use a separate test profile when comparing builds. Keep the current build to read these results.

## Read Blockchain and Chain State

The **Table** workspace starts with two fixed tabs. **Blockchain** opens the block, transaction and output rows. **Chain State** lists unspent outputs derived from the Transactions index. Opening it reads existing results without starting a job.

1. In the offline sample, expand **Blocks → Transactions**. Select **Spends**, **Value** and **Locking Script**, choose blocks **0–170** and select **Play**. Check the range and start the run. The sample contains 171 unspent outputs worth 850,000,000,000 satoshis at that block.
2. Open **Chain State**. Use **Search** on a small screen. Enter transaction ID `f4184fc596403b9d638783cf57adfe4c75c605f6356fbc91338530e9831e9e16`. Leave the output number empty for both matches, then choose **1** for the 4,000,000,000 satoshi output.
3. Expand the script or transaction ID to read its full value. Choose the block number to open the corresponding local output in **Blockchain**. That jump can require local block data. The saved Chain State values remain readable without the block.

Each answer applies to the **checked block** shown. Later spends may be unknown. A missing entry alone cannot prove a spend. **Index details** shows retained fields and recovery depth. If a checkpoint changes while paging, refresh before continuing. A branch change can require recovery first.

### Give your own track a checkbox

Start at **Recipes → Index recipes → New state index**. You can use a checkbox in any condition. For example, a running total can include or skip coinbase outputs. In the functions editor, put each declaration on a separate line.

```text
OPTION_BOOL("prune", "Prune replaced totals?", false)
OPTION_BOOL("rewards", "Include coinbase outputs?", true)
INCLUDE(mined) = !mined || OPTION("rewards")
KEEP(on) = !on
```

Use these fields and leave the other event fields blank.

| Field | Formula |
| --- | --- |
| `output_when` | `height > 0 && INCLUDE(coinbase)` |
| `output_key` | `0` |
| `output_action` | `write` |
| `output_value` | `old_value + value_sats` |
| Keep previous entry if (`retain`) | `KEEP(OPTION("prune"))` |

1. Check and save. Select **Arm & review** and keep the defaults. Use an offline sample to run through block 170. Look up numeric key **0** with **Before change at block** set to **170**. Expect **845000000000** satoshis, the value before the first change in that block.
2. Open **Arm & review** again. Select pruning and untick coinbase rewards. Select **Use separate revision**, then review and run the new version from block 0. Its current key **0** shows **5000000000** satoshis. The same historical lookup finds no retained change. The first revision still has its own history.
3. For an unspent index, try **rc11-keyed-history.json**. Its checkbox keeps or skips the old entry when a spend removes a key. Both choices keep the same current coins and support Undo. **rc11-keyed-options.json** contains the running total above.

For a custom track, the formula decides whether to save an extra copy when a key changes. Leave the retention field blank for current entries and Undo alone. A lookup needs the exact block that changed the key. Options travel with the saved definition. A different answer selects a separate revision and can take additional disk space. It never silently clears an earlier revision.

### Set the Undo window

Expand **Blocks → Transactions**. The fourth row, **Undo**, follows Chain State automatically. Its number shows saved block changes divided by the limit. Open the row to see the earliest block Gateway can restore. The coloured span marks the blocks that can be reversed. A lane click moves the Timeline view only.

1. In a new offline sample, open **Undo**, enter **16** and select **Save limit**. This sets a preference without starting a scan.
2. Use the Transactions group to arm Spends, Value and Locking Script and run blocks **0–170**. Undo should show **16 / 16** and an earliest restore point of **154**.
3. In this disposable sample, enter **4**. Check the new boundary at **166**. Nothing is removed until you confirm the loss of 12 records and save.
4. Select **Use 288** and save. Only four changes remain. Future blocks extend the window. Check that Chain State still has all 171 outputs.

Choose a whole number from **0** to **4,096**. The default is **288**. Zero disables undo and removes the saved rollback records after confirmation. A reorganisation beyond the available window can require a rebuild. If another save or a new block changes the state, select **Refresh** and review the current figures. Closing the dialog without saving leaves the original limit in place.

The setting belongs to this Chain State database. It does not trim Transactions history, change Raw Blocks retention or change a recipe copy. Clearing Chain State also removes its saved limit.

When you upgrade an existing profile, let Transactions resume with its checked headers available. Gateway can then save the small header records needed to check a chunk that straddles a rollback. It leaves the original range files intact. A spend after the restored block stays outside the selected view.

**Returning to an earlier build**. An RC11 build from before the Undo row can report a custom limit as damaged data. Reopen the profile in the newer build before considering a rebuild. For a populated profile, use the newer build to restore the standard 288 setting before going back. Review any reduction first. A higher limit cannot recover changes that have already expired.

### Find the saved data

In the selected Table folder, open `timeline/table-fields-v1/transactions-v1/`. Each file in `ranges/` holds **Spends**, **Value** and **Locking Script** for one block range, according to the fields you selected. The numbers in a filename reserve a height interval. Check the Timeline for actual coverage. `transactions.idx` points to the committed sections. Chain State keeps its searchable list of unspent positions and recovery records in `unspent/`.

For example, the output created in block 170 keeps its value and script there. When an input in block 181 spends it, the link belongs to block 181. The spend removes the output from Chain State. By default, the original amount and script stay available in history.

Count the range files, catalog and Chain State together when measuring disk use. The Undo limit controls recovery records. Releasing spent output history is a separate action.

### Release old spent amounts and scripts

Gateway keeps **full output history** by default. The built-in Transactions choice applies to Value and Locking Script together. Spends keeps the link to the spending input. Unspent outputs, Undo, the block archive and locators stay in place.

1. When arming a transaction field, choose just that field or **Arm all Transactions tracks**. Use **Transactions → ⋯ → Output history** to revisit the shared choice. Saving **Prune spent output history?** only enables review.
2. Wait for Spends, Value, Locking Script and Chain State to cover the same blocks from genesis. Open **Output history**. Check the recovery boundary and number of eligible outputs. A spend is eligible only once the oldest recoverable state already includes that spend.
3. To release the displayed entries, confirm the count and select **Prune now**. Gateway checks the current block, protected positions and saved history before publishing the replacement files. If the review changed, refresh and read it again. Index updates wait during this operation. Allow space for temporary copies of the affected ranges.
4. Check that Chain State still shows the same live coins at the same block. An old spent output can now show a spending input with pruned fields. Run a fresh review to release later eligible spends. Switching to full history affects future retention. Previously removed fields require a rebuild from the original blocks.

For example, a coin created at block 170 and spent at block 181 must still be recoverable at block 468 with 288 changes saved. Undo can return to block 180. At block 469 the oldest available state is 181, so that coin is eligible for release.

Use a disposable profile to try this. An older build may reject a catalog with a saved history choice or pruned fields. Keep a verified copy before pruning if you need to go back. Custom track checkboxes only affect the recipe that defines them.

## Read one output across the Transactions tracks

Open **Blocks → Transactions → Output**. Enter the creation block height, transaction number and output number. Both numbers start at zero. Choose **Look up**. The result uses saved indexes only. Opening it leaves the scanner and network settings alone.

Try this with the offline sample after running **Spends**, **Value** and **Locking Script** from block 0 through 170. The same run also supplies Chain State.

| Block | Transaction | Output | What to look for |
| --- | --- | --- | --- |
| 9 | 0 | 0 | The original 5,000,000,000 sats and script are still there. The spend points to block 170, transaction 1, input 0. |
| 170 | 1 | 1 | This 4,000,000,000 sat output is unspent at the sample tip. With coverage through block 181, the spend points to transaction 1, input 0 there. |

Expand **How these fields are calculated** to see the actual position, field and spend formulas. Each track can run separately. A missing amount or script says **Not saved**. An actual zero or empty script still appears. **Unknown** means there is insufficient evidence to decide. **Unspent** requires eligibility and complete Spends coverage to the checked tip.

Keep permanent Transaction and Output Locators if Spends used them. Clearing them can remove the connection from a position to a spend. The original Spends search by transaction ID and output number still works. Older Spends ranges may need rebuilding to add that connection. Back up the previous profile before upgrading. Older clients cannot write the new Spends format.

## Use the Timeline

- **Blocks → Arm** controls the built-in child tracks together. **Live** controls whether they follow new heights. A mixed state means some children differ. Adjust a child individually for exceptions, including when you need to leave Raw Blocks off.
- **Block Headers** follows automatically on a fresh online profile. Moving it changes display order. Selected raw downloads wait for the initial header check. When offline, already checked local data remains usable.
- Expand **Blocks → Transactions** to find **Spends**, **Value** and **Locking Script**. Spends is the Timeline name of the TXO Spender Index. Its lookup finds the input that spent an output. The other two tracks save amounts in satoshis and locking scripts for spent and unspent outputs in the selected range. Use the group controls for all three, or arm individual tracks. **Play** lets you review storage before starting.
- **Chain State** follows the three fields automatically. There is no fourth Timeline track to arm. A row stores its position and reads its value and script from Transactions. Stopping one field can leave Chain State at an earlier height. Compare its checked block with the header tip.
- **Undo** keeps the last 288 block changes by default. Open the row to change the depth. Stopping Live leaves those records in place. Keep the three source fields and any referenced locators available for browsing and recovery.
- A missing spend in an incomplete range gives **unknown**. An entry absent from the current set might never have been eligible. Use the spender lookup for a positive historical spend.
- Limit the first test to a small range. The built-in indexes and their copies can share raw data, but their result folders and progress are independent. A full duplicate set can be large.

**Export JSON** includes the recipe and its fingerprints. It excludes block data, computed results and credentials. Inspect imported expressions before running. **Copy functions to Table** and **Add from Table** bridge the supported numeric expression subset. Workbook JavaScript remains in the workbook.

See [How the engine stores results](RC11-ENGINE.md) for contracts, validation boundaries, recovery and measurement details.
