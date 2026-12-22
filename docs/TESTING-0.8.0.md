# Gateway 0.8.0 RC9 Windows test guide

## First checks

Use a fresh test profile. Leave old archives in their original folders. Check that the running version says **0.8.0 RC9**. The portable client needs its marker file to choose the adjacent Gateway Data folder. Older profile migration and a detailed UTXO review are scheduled separately.

1. Leave Blocks off. Select only **TX Count** over 168–170. Confirm the review lists three heights, then check that the saved counts are 1, 1 and 2. There should be no extra transaction search index.
2. Repeat with **Blocks** armed and expand **Outputs → Value (sats)**. With the parent Live, the field follows new blocks. Watch each track's own progress. Check the source for a full block and reopen it offline.
3. In a separate small extraction, choose value and locking script. Use a formula to add 20 to each value in sats. Save only that result, then use it in another formula. Check the five outputs in original order over 168–170. Keep the same approved definitions for the second run.
4. Open the global Outputs view. Add a lookup explicitly. Test **Build locally**, turn Live on and off, then remove that lookup. Recheck the five rows. A missing source range must stay missing.
5. Close a branch. There should be no deletion prompt. Disarm a saved track, try **Cancel**, and verify the choice is unchanged. Repeat with **Keep**. Test confirmed removal only with disposable data.
6. For rolling retention, try 5,000 recent blocks on a profile with enough history and storage. Review the estimate and cancel before Start if that cost is unacceptable. Check the index budget in Settings. Never fill a real drive to simulate low space.

## Global tables

1. Open **Table → Tables → Browse indexed data**. Choose **Headers**. Verify the latest height against the checked header progress. On an empty profile verify that Gateway explains how to collect data.
2. Follow the [spend and inscription exercises](GLOBAL-TABLES.md) using saved ranges. Check the original row positions after reversing order and paging. Confirm **Show all rows** removes a relationship.
3. Open a single field from a column heading. Search by exact value and range. Check an uncovered column, a saved empty value and a covered range with zero matches.
4. Restart Gateway with networking disabled in a test profile. Reopen the same tab. Check that an unavailable parent leaves its saved row intact and causes no peer fetch.

For automated offline checks, run `node scripts/test-table-global-packaged.js <exe>` and `node scripts/test-table-global-children-packaged.js <exe> <test-headers.bin>` from the repository with Chrome and Playwright. The second check needs a separate mainnet test header file through block 841,922. Both tests use temporary profiles. Do not add those profiles or header files to the release.

## Start with a separate profile

Extract the whole portable ZIP to a new folder. Run `GatewayClient.exe` and open the local address it displays in Chrome. A fresh portable profile uses `Gateway Data` beside the executable. A fresh Windows installation uses `%LOCALAPPDATA%\Gateway\Gateway Data`. Existing profiles can keep their previous locations. Use a new folder for each test so your everyday profile stays separate.

## Check setup and indexing

1. Choose Bitcoin peers in setup to test direct synchronization. Keep local Bitcoin Core RPC and block-file mounting disabled for this test. Check that switching setup sections changes the selection immediately.
2. Select **Headers only** and choose **Enter Gateway**. With networking enabled, indexing starts automatically. If you previously paused synchronization, use **Resume headers** in Gateway status when ready.
3. Open **Peers** and compare the estimated network height with the checked header count. The estimate can change as peers connect. Only verified progress should fill the timeline.
4. Open **Table** at a checked height. **Headers only** indexes the six header fields directly, beginning with **Version**, followed by the previous block hash, Merkle root, timestamp, difficulty bits and nonce. At height zero, check that Version is 1 and the previous block hash contains only zeros.
5. In a small window, check that the expanded timeline initially fits within the bottom third and leaves the peer list accessible. Drag its divider above halfway, then reduce it again.

## Check Timeline persistence

On first entry look for the **Blocks** parent. Its arm switch selects full retention. With Blocks off, child fields have independent arm and Live controls. With Blocks on, selected expansions inherit Live. Check that opening a group does not change any of these choices. Reload the same browser origin to check the layout.

Both setup modes read the six Header fields directly from the same verified 80-byte records. Coverage follows the verified prefix even while paused or offline. There is no second browser job. Existing manual saved sources remain readable. Reopening the profile rechecks the canonical headers. External changes can invalidate coverage.

## Check raw block storage

Use another fresh profile and select **Raw blocks** only when you are ready to download data. Gateway retains the exact block bytes after verification. This mode can consume substantial bandwidth and disk space. After **Enter Gateway**, watch checked headers and saved blocks separately. Saved blocks can lag behind headers. For a short test, pause indexing after the first few blocks and pause header synchronization separately. Exit Gateway when finished.

## Change settings

In **Settings**, use **Connection** to manage networking and header synchronization. **Connection** and **Storage** share **Save settings**. **Apply index folder** changes the selected location without moving existing indexes. Use **Resume guided setup** to revisit onboarding.

### Checking saved blocks and the configured source

Review a finite range before selecting Start. With direct Bitcoin peers selected during setup, Gateway reads local blocks first and may request missing blocks from Bitcoin peers. Peers can see the requested hashes and your IP address. The review shows the block count. Download size depends on the missing blocks. A live selection can continue past the current tip. Offline, Core-assisted and mounted-only configurations do not opt into this Table peer fallback. Header sync has a separate pause control.

Open Details for a retained height with networking disabled. Check the source, hash, transaction count and verification receipt. A block held only in a verified older Table segment should show Saved Table block. A manually retained native block should show Saved Raw Blocks.

## Child tables

Choose **Table → Tables**. Create a table under Blocks, Transactions, Inputs, Outputs, Witness items or Script tokens. Give it a name, a count expression and one formula per output field. Use **Functions for this table** to add JavaScript or copy visible workbook functions. A count of zero gives no rows. An unavailable count stops indexing. `occurrence` is the original zero-based position within the parent. `transaction_ordinal` counts across parents in their original transaction order.

Try a Blocks table called Parts. Enter `3` for the count and `Unit = height * 2 + occurrence` for a field. Save it, expand a block and open Parts. Export JSON to transfer the editable definition to another browser origin. Index tabs are part of the separate workbook. Saved rows and indexes stay in the Gateway profile.

### Inscriptions example

1. In **Tables**, choose the Inscriptions example. Inspect the count, fields and Functions, then save. It uses witness stack structure, control-block length and prefix and the optional annex. The example has no previous-output proof of the spending program. It is a structural interpretation of witness bytes.
2. In the sheet footer choose **+** to add an index tab. Select **Inscriptions → Inscription ID** and explicitly enable Live for this test.
3. In Timeline open **Blocks → Transactions → Inputs → Witness items → Inscriptions**. Select Inscription ID and optionally Script offset and Body bytes. For extraction, leave Blocks disarmed. Set both Global ends to a single available block. Review the source and selected fields, then press Start. Large or open-ended ranges can initiate downloads.
4. After completion use the Inscription ID tab, choose **Equals** and **Text**, and search for the full reveal transaction ID followed by i and the transaction-wide ordinal. Choose **Row** to inspect the saved values. **Show in Table** requires the parent data to be locally available. Only the projected outputs and row positions are saved in the result. The editor retains the complete definition and source dependencies.
5. For block 841922 the second envelope of transaction 2006 is `5955a1d5dc4492bbd68838df50447b0a010713c5d656536462b62441d964fa9bi1`. It occurs under input 0, witness item 1 and has a 365-byte body. The distribution contains no fixture or chain data.

Open **Tables → Inscriptions → Open table** to browse all compatible saved ranges in one tab. Check coverage by column before relying on an exact text search. Select **Show** to return to a specific parent and occurrence when the original data is available locally. The full table covers saved ranges only.

Finite independent child results automatically retry complete block prefixes at known output row or byte limits. Saved slices stay available if a subsequent block is too large. A single block cannot be split. Check your storage before starting a large range. A profile has 64 finite source slots and 128 finite calculation slots. Live windows and running calculations retain their separate limits. Results retain the existing 180,000-row and 48 MiB worker budgets. Inline previews show 25 rows per page and bound total expansion to 4,096 children. Recheck saved sources after restarting. Search results distinguish saved values from calculations replayed in this session.

## Reopening a portable profile

The first default desktop launch saves a loopback port and a random browser storage namespace in browser-origin.json inside Gateway Data. Open the same profile in the same browser to retain your child definitions, workbook and index tabs. Keep that file with the profile. If another process is using the address, Gateway reports the conflict and leaves the saved address intact. Close the conflicting listener and reopen Gateway. An explicit -http option still selects its requested address.

Definitions are browser-local. Changing the hostname, port or browser, using private browsing, or clearing site storage may hide them. Export both the child definition in Tables and the index tabs in Recipes before changing origins. Reimporting a definition does not grant network permission or automatically replay a saved calculation.
