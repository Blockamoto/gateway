# Gateway 0.8.0 portable preview

## Settings

Settings opens on **Connection**. Select an illustration or use the left and right arrow keys while a section is focused. Moving between sections leaves changes pending. Connection and Storage share **Save settings**. Advanced connection settings include Core folders, mounted files and RPC authentication. Storage has a separate **Apply index folder** action that does not move existing indexes.

**Base recipe** saves independently. Choosing full blocks changes what the recipe will collect when you run it on Timeline. Saving the choice does not start a download. Startup and Appearance apply their own changes immediately. Browser opens the companion setup and approval flow. Updates keeps its existing verification and installation controls.

Under **More options**, choose **Legacy settings** to compare the menu layout using the same controls and edits, or **Resume guided setup** to revisit onboarding. Unavailable sharing controls stay hidden. Visited-block retention defaults to off. Its switch is hidden in both layouts, and existing preferences and retained blocks are preserved.

## Open the Table

Extract the complete Windows archive into a new folder and run `Start-Preview.cmd`. Keep the bootstrap folder beside `GatewayClient.exe`. The Recipe editor and **Save fields for this block** use Python 3.10 or newer. Gateway uses the `python` executable on Windows, or the executable named by `GATEWAY_B_PYTHON`.

1. Open **Indexes → Table**. Enter **908657** in **From**, choose **Apply**, and expand the row at that height. The endpoints of each range are inclusive. A blank end leaves the range open. The timing beside each grid covers the request through the next browser frame.
2. If the block bytes are missing, choose **Fetch block bytes**. Gateway gets the block from an available source, checks its header hash against the selected hash, and verifies the transaction and witness commitments as applicable.
3. Set the transaction range to **1** through **3**. Click the Transaction heading to reverse their order. Expand transaction **2**. On output **1**, tick **Value (sats)** and **Locking script**. The recipe appears beneath that row.
4. Choose **Save fields for this block**. Under **Saved fields at block 908657** you should see one row worth **100,000,000 sats**, the locking script, the transaction ID and the original output number. The same recipe can be opened in the editor.
5. Stop the preview with `Stop-Preview.cmd`, then launch it again. Open the same height to see the saved fields even when the full block is unavailable. **Recipe coverage** shows which recipes checked the block, including those with zero matches.

In a fresh profile, finish setup with **Enter Gateway**. Timeline expands to show one **Base recipe** track for your chosen headers or full blocks. Press Play separately to begin indexing. Independent header sync starts paused on a new profile, even after **Set up later** or saving a recipe. Choose **Resume headers** in Gateway status or enable **Sync Bitcoin headers** under Settings → Bitcoin connection to fetch and verify new headers. Existing headers and Bitcoin Core remain available while paused. With Raw Blocks off, a block fetched in the Table is held temporarily. Published recipe results use files covering 32 block heights.

Each field selection starts at the exact position you opened. Choose the broader scope in **Apply to** to save matching fields across rows of the same kind. New runnable recipes saved from Table or Alchemy appear on Timeline. In Alchemy, press Enter in the recipe name to save. Editing a saved recipe preserves its existing placement. Use **Add to timeline** to restore a removed track.

## Preview profiles

`Preview.ps1 -NoOpen` prints the local browser URL and profile path. Add `-ProfilePath` to use a separate profile. Add `-Offline` when creating a profile to keep Bitcoin networking off. The default profile is `blocks-on-demand-data` beside the preview.

`artifact-manifest.json` records the source revision, snapshot metadata and SHA-256 digest of each packaged file. The local preview launches independently of an installed Gateway and uses its own profile by default.
