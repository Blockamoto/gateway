# Gateway 0.8.0 RC10 · Engine 5.1 | Testing guide

[Engine and retention](RC10-ENGINE.md) · [Storage summary](RC10-STORAGE.md) · [File map](RC10-ARCHITECTURE.md)

**Use a separate test folder.** If you test with a previous RC10 profile, use a disposable copy with its own index folder. Opening that copy for writing marks it for storage revision 5. Earlier RC10 executables will refuse the marked copy. Existing block and lookup files stay readable without a bulk rewrite.

**Fresh installation only.** Keep earlier Gateway clients, profiles and archives intact. RC10 requires a new empty folder or a profile it created. A separate migration tool is planned. This unsigned candidate has no automatic upgrade, browser registration or legacy importer.

## Pick a starting point

| Package | What you get | Best first test |
| --- | --- | --- |
| Fresh | A checked mainnet header snapshot, no profile, no saved block bodies or indexes | Start with **Headers only** and choose small ranges in Timeline |
| Standard | The same client without a snapshot or profile | Start a new header sync from your selected source |
| Offline sample | A separate test profile with public Bitcoin blocks 0–170 and networking off | Try the exercise below without syncing |

Use a different writable folder for each package. Extract the **whole** ZIP before launching. Windows users run `GatewayClient.exe`. On Linux x64, run `./gateway-client` from the extracted folder. If the ZIP tool dropped execute permissions, use `chmod +x gateway-client` first.

For a normal first run, keep the default **Gateway Data** beside the executable. Fresh and Standard start with outbound networking enabled and **Block Headers** armed and Live. Fresh checks its bundled snapshot before catching up with Bitcoin peers. Gateway keeps explicit pause and offline choices across restarts.

On **Timeline → Blocks**, arm **Block Headers** to sync once. Use **Live** to keep following new headers, even with the browser closed. Turning Live off finishes the current sync and pauses. Disarming pauses immediately. All checked headers stay available. Turning on header sync in Settings also enables Live.

To move **Block Headers**, drag its six-dot handle, click it to choose a destination, or focus it and press **Alt + ↑** or **Alt + ↓**. The browser remembers the placement. Moving a row leaves sync priority, ranges, Arm and Live unchanged.

Choose **Headers only** in setup to avoid a full block download. **Raw Blocks** requests full history and can use hundreds of gigabytes. Downloads wait for the first header sync to finish. Checked local blocks remain available offline.

### When a run needs a missing block

In direct Bitcoin peer mode, **Play** shows the current source and expected downloads. The run follows **Settings → Bitcoin connection → Disable outbound networking**. While offline it uses local data and waits at a gap. Clear that setting and save to resume missing block downloads automatically, even if you started the run offline or restarted the app. An explicitly paused run still needs **Resume**.

An older run marked **local only** keeps its original restriction. To change it, enable Bitcoin peers, choose **Stop indexing**, then **Play**, review the source and choose **Start** once. Saved blocks and indexes stay in place. Runs reviewed for Bitcoin Core or mounted files keep their local source policy.

Closing the browser leaves Gateway running. Use Gateway’s Quit command when testing a restart. Keep each candidate in its own folder. The included checksums describe the original files before first launch.

## Use an earlier Gateway archive in place

1. Quit the older client and leave its files where they are. Use a separate RC10 profile with its own headers. A fresh install can start with **Headers only**.
2. In **Settings > Storage**, find **Earlier Gateway blocks (read-only)**. Choose **Browse source**, select the earlier **Gateway Data** folder, then **Save settings**. The release folder and its `indexes/blocks/segments-v3` folder also work. **Check source** refreshes the catalog count and ranges.
3. In **Timeline > Blocks**, leave **Raw Blocks** off. Arm the locators, TXO Spender Index or UTXO Set you want. Press **Play** and check the estimated local coverage before **Start**. For an offline trial use heights **0–170** with peers off. The checks in the exercises below work without arming Raw Blocks if your source covers that range.
4. On **Overview**, **Available raw blocks** counts each matching height once across this profile and the read-only archive. The line below separates the two counts. The first check runs in the background. Purple on **Timeline** shows blocks available read-only. Click **Raw Blocks** for the source ranges in **Track Inspector**. Arming Raw Blocks saves a separate local copy and can consume substantial space.
5. To disconnect, pause indexing, choose **Disconnect** and **Save settings**. Both profiles and the newly built indexes stay in place. A lookup that needs the original bytes will need that archive or another source again.

This connection reads compatible mainnet segment catalogs, including RC8 and RC9. RC10 reconstructs expanded records in memory. It leaves the earlier settings, locators and other indexes alone. Keep the old client closed during use. There is no snapshot lock across two running versions.

The count describes catalog entries. Gateway checks the selected header, digest and block contents during indexing. Missing or pruned heights may use other approved sources. A disconnected drive or a failed archive check stops that read. Reconnect or detach the source before retrying. The UTXO Set needs an unbroken history from genesis through the requested height.

## Timeline and Table

Open **Blocks** to see **Block Headers**, **Raw Blocks**, **Transaction Locators**, **Input Locators**, **Output Locators**, **TXO Spender Index** and **UTXO Set**. Collapsing the group leaves every track running as before. **Block Headers** shows sync progress. Use **Table** to browse header fields, transactions, inputs, outputs, scripts and witnesses.

Arm **Raw Blocks** to keep complete blocks on this device. Choose its range and Live setting on that row. Click the track name to inspect retained coverage. The locator tracks can run independently. With Raw Blocks off, a later lookup may need to fetch a block again.

To save an individual field, open **Table → Fields**, find the field and choose **Add track**. Arm the new row and press **Play** to review the range. The checkbox beside a field only changes column visibility. **Hide track** removes an idle row from view. **View track** takes you to work already selected or saved. Custom fields appear when you create them. User-defined search indexes stay under **Indexes**.

## First exercise | Trace one real spend offline

1. Launch the **Offline sample**. Open **Table**, expand Timeline at the bottom and open **Blocks**.
2. Set the global range to **0–170**, inclusive. Arm **Raw Blocks**, **Transaction Locators**, **Input Locators**, **Output Locators** and **TXO Spender Index**. Leave Live off.
3. Press **Play**, review the local coverage and press **Start**. The 171 source blocks are already in the example. Wait for the selected tracks to finish.
4. Click the **Output Locators** name. Choose **Output amount**. Enter height **170**, transaction **1**, output **1**. Click **Look up**. Positions start at zero.
5. Expect **4,000,000,000 sats** at byte **410** within the block. Choose **Verify full block** to check the underlying bytes. A missing spending match here means **unknown**. This sample ends at block 170.
6. In the same panel, choose **Input**. Look up height **170**, transaction **1**, input **0**. Choose **Find previous transaction** and **Read previous output 0**. The previous output is in block **9**, transaction **0** and holds **5,000,000,000 sats**.
7. Choose **Find spending input**. Expect block **170**, transaction **1**, input **0**. Choose **Read spending input** to inspect it.
8. Quit Gateway and reopen the same copy. Repeat step 4 without pressing Play. The value and byte position should agree.

The sample contains public data and offline settings. It has no saved locators, historical user data or credentials. Extract a new copy to repeat from scratch.

## Second exercise | Check the live set

1. Use the **Offline sample**. Leave the local block source available. Disarm the other tracks and arm **UTXO Set**. Leave Live off. Choose a final block of **170**.
2. Press **Play**. The range starts at genesis regardless of Global In. Leave **Amounts** on and select **Locking scripts** for this exercise. Press **Start**.
3. Open **UTXO Set**. Expect **171** entries, **850,000,000,000 sats** and **170** reversible block changes. These are results for the sample’s last block.
4. Open transaction `1.170.bitcoin` in Explorer and select **Check UTXO** on output 1. The saved amount is **4,000,000,000 sats**. If you kept the locators from the first exercise, **Check UTXO** is also available from that output lookup.
5. Compare block 9’s first output. It has left this set. A missing entry by itself gives no reason. Use the separate spender lookup from the first exercise to identify the spending input.
6. Quit and reopen. Query an output using its transaction ID and output number. Membership and the chosen facts are available from the checkpoint even if you later release the raw block.

For membership only, clear both options on the first run of a new set. Changing the selection requires reviewing removal of that set and building it again. Each set has one continuous history and one saved height. Leave Live off to stop at the chosen block. Turn it on to follow new blocks. The most recent 288 changes remain reversible either way, subject to the available history.

## More checks

- **Independent tracks.** In a new sample, arm only Output Locators at height 170. The amount should resolve from the supplied block. Transaction, input and spender tracks should stay empty.
- **Raw Blocks only.** In a separate offline sample, save only height 170. The Raw Blocks row and the Timeline summary should both finish, with all four lookups still empty. Quit and reopen to check the saved range.
- **Sparse coverage.** Select two small, separated ranges. Check that the coverage display preserves the gap. A missing result in a gap gives no spend conclusion.
- **Headers.** Compare Overview, Timeline and Track Inspector while headers are arriving. Once the source reports a target, progress should advance against that target. Block hashes are computed from headers. There is no separate Block Hashes progress task.
- **Live and restart.** With an available source, start a short range, stop it, arm another track and press Play. Verify both tracks reach their own selected ends. Enable Live only for tracks that should follow new blocks.
- **Space and deletion.** Open an individual track to see position and search storage. Use the deletion review before removing test data. Removing a locator track should leave retained blocks intact. Removing all raw blocks invalidates local byte access until a matching source is available. The offline sample has a separate source copy.
- **On demand.** With a position saved and no matching local source, the panel shows the block identity and byte position. **Fetch block and verify** requests the full block from an available provider. This can require a network connection. A saved position alone cannot supply the amount or script.

## What the results mean

| Result | What was checked |
| --- | --- |
| Saved position | Gateway matched its saved position to the selected header. The requested bytes may be elsewhere. |
| Direct local read | Gateway checked the locator data, matching archive record and block header, then read the requested bytes. |
| Full block checked | Gateway also verified the body, compared its saved digest and confirmed the position against a full parse. |

Use full verification when checking data integrity. Gateway does not independently validate all Bitcoin consensus rules. A spend match identifies a particular input in the indexed ranges. The absence of a match is never a claim that an output is unspent.

## Data locations

**Gateway data folder** holds the profile, headers and Timeline’s own retained raw blocks. **Index folder** holds Table columns, locators, the spender index and the optional UTXO Set with its recovery data. **Gateway archive** configures a separate block source. Changing the archive selection does not move already retained blocks. Leave an earlier client’s folders alone.

The candidate keeps native Bitcoin fields, user-defined formulas, child tables and optional indexes. Earlier custom field libraries, protocol presets and prepared indexes are excluded. Witnesses are readable in the transaction. Direct witness-stack and individual-item indexes are deferred.

See [RC10 architecture](RC10-ARCHITECTURE.md) for the exact files, indexing costs and boundaries.
