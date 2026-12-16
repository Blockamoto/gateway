# Gateway 0.8.0 Windows test guide

## Start with a separate profile

Extract the whole portable ZIP to a new folder. Run `GatewayClient.exe` and open the local address it displays in Chrome. A fresh portable profile uses `Gateway Data` beside the executable. A fresh Windows installation uses `%LOCALAPPDATA%\Gateway\Gateway Data`. Existing profiles can keep their previous locations. Use a new folder for each test so your everyday profile stays separate.

## Check setup and indexing

1. Choose Bitcoin peers in setup to test direct synchronization. Keep local Bitcoin Core RPC and block-file mounting disabled for this test. Check that switching setup sections changes the selection immediately.
2. Select **Headers only** and choose **Enter Gateway**. With networking enabled, indexing starts automatically. If you previously paused synchronization, use **Resume headers** in Gateway status when ready.
3. Open **Peers** and compare the estimated network height with the checked header count. The estimate can change as peers connect. Only verified progress should fill the timeline.
4. Open **Table** at a checked height. **Headers only** indexes the six header fields directly, beginning with **Version**, followed by the previous block hash, Merkle root, timestamp, difficulty bits and nonce. At height zero, check that Version is 1 and the previous block hash contains only zeros.
5. In a small window, check that the expanded timeline initially fits within the bottom third and leaves the peer list accessible. Drag its divider above halfway, then reduce it again.

## Check Timeline persistence

On first entry, look for one **Raw Blocks** row above the Blocks group. It starts unarmed for Headers Only and armed for Raw Blocks. Moving it changes the layout. Arming it stages a selection. Existing downloads keep their original selection until stopped. Reload the same browser origin to check your saved layout.

Both setup modes read the six Header fields directly from the same verified 80-byte records. Coverage follows the verified prefix even while paused or offline. There is no second browser job. Existing manual saved sources remain readable. Reopening the profile rechecks the canonical headers. External changes can invalidate coverage.

## Check raw block storage

Use another fresh profile and select **Raw blocks** only when you are ready to download data. Gateway retains the exact block bytes after verification. This mode can consume substantial bandwidth and disk space. After **Enter Gateway**, watch checked headers and saved blocks separately. Saved blocks can lag behind headers. For a short test, pause indexing after the first few blocks and pause header synchronization separately. Exit Gateway when finished.

## Change settings

In **Settings**, use **Connection** to manage networking and header synchronization. **Connection** and **Storage** share **Save settings**. **Apply index folder** changes the selected location without moving existing indexes. Use **Resume guided setup** to revisit onboarding.

### Checking saved blocks and the configured source

Review a finite range before selecting Start. With direct Bitcoin peers selected during setup, Gateway reads local blocks first and may request missing blocks from Bitcoin peers. Peers can see the requested hashes and your IP address. The review shows the block count. Download size depends on the missing blocks. A live selection can continue past the current tip. Offline, Core-assisted and mounted-only configurations do not opt into this Table peer fallback. Header sync has a separate pause control.

Open Details for a retained height with networking disabled. Check the source, hash, transaction count and verification receipt. A block held only in a verified older Table segment should show Saved Table block. A manually retained native block should show Saved Raw Blocks.
