# Gateway Table on Android

This ARM64 development preview requires Android 9 or newer and a current Android System WebView. It is a locally signed APK, separate from a store release. Keep device protections enabled. If Android blocks the installation, record the displayed error and the device model.

## First launch

1. Open Gateway Table. Before the engine starts, review **Connect to Bitcoin peers** and **Sync Bitcoin headers**. Both start selected.
2. Use **Enter Gateway** to apply your choice. Outbound peers can see your IP address. Sync can use mobile data. Clearing the peers option keeps the bundled 0–170 sample offline. Clearing only the headers option leaves outbound peers enabled.
3. Finish guided setup with **Headers only** and enter the workspace. Look for connections and an advancing header height in Network. Header synchronization does not download every historical block body. Review your choices later in **Settings → Connection**. Background operation depends on Android process management.
4. For a bounded test, open **Table → Index → Bitcoin data**, choose **All fields**, set 0–170 and save. Try the [block 9 spend](TABLE-INDEXING.md). Export outputs at 170 in JSON and CSV using the system document picker. This bridge limits each export to 8 MiB.
5. Close and reopen the app. Check connection settings, the saved range and the three outputs again. Android removes private profile data on uninstall. Save exports first.

## Android Preview 6

On phones the workspace tabs sit below the timeline. In portrait tap **Explorer** above Table to show the current block or transaction. Close the visualization to reclaim the space. Rotate to landscape for side-by-side views. Use the arrow handle to expand or collapse the timeline and swipe across its controls when space is tight.

On all platforms the Table toolbar now reads **Functions · Fields · Recipes · Index**. Open **Fields** to create a field, edit a calculated field or choose which columns appear. The formula bar stays visible while you work.

## Storage and setup since Preview 5

If setup is already complete, open **Settings → More options → Resume guided setup**. Android uses Gateway directly. The source card explains peer connections. Desktop Core switching and browser companion setup are hidden. Startup remains unavailable.

Keep the app folder or tap **Choose index folder**. Android opens its system folder picker. Choose a local folder on the drive you want, including a mounted SD card. Review the actual app directory and available space before confirming **Use drive**. The index needs ordinary filesystem operations, so Gateway uses the drive’s app directory and leaves the picked folder untouched. It takes no persistent document permission. Cloud document providers are unsupported. Restart after inserting a card. Uninstalling can remove app data.

You can also use **Settings → Storage → Recipe index folder** before indexing. Existing indexes are never moved. The location covers Table data and recipe results. Network headers, configuration and the starting sample stay in the private profile. Keep the selected drive mounted.

Both recipe choices compare available index space with the estimated full-chain Bitcoin data size. This is a planning warning. Index overhead, encoding and growth require extra space. A smaller reviewed range may still fit. Saving the recipe does not start a full download.

## Upgrading from Preview 3

Choose **Update** to retain the existing connection choice, headers and saved fields. The native connection screen and guided setup have separate completion records. If guided setup is unfinished, complete the carousel. Check for **Base recipe** on the timeline. A fresh Headers only track starts armed with Live selected. Table reads verified headers directly as they arrive. Press Play and review the range to store recipe results. Saved field ranges remain unchanged when new headers arrive.

Preview 4 handles the system alias above Android’s private files directory and retains link checks inside it. The two fixed Base recipe choices work without Python on the selected chain. Custom Workbench recipes still require Python. Test on a phone before relying on background synchronization or exports.

## Build from a neutral checkout

Use Go 1.23+, Python 3.12+, JDK 17 or 21, Android SDK Platform 36 and Build Tools 36.0.0. The script uses the SDK tools directly on Linux. It creates a private local preview signing identity on the first build. Keep the key directory outside the checkout and downloads. Protect it, use it again to upgrade the same preview, and never distribute it. Increase the manifest version code for updates.

```sh
python3 scripts/build-table-android.py \
  --tools "$ANDROID_HOME/build-tools/36.0.0" \
  --jar "$ANDROID_HOME/platforms/android-36/android.jar" \
  --key-dir "$PRIVATE_PREVIEW_KEYS" \
  --out build/Gateway-Table-Android-06.apk
GO111MODULE=off CGO_ENABLED=0 go test -count=1 -run '^TestTable(Mobile|DesktopProfile)' .
```

The activity starts the packaged Go executable from Android's native library directory. The first launch uses a checksum-pinned sample in app storage. A private loopback WebView session requires a fresh cookie on each launch. Android's INTERNET permission covers both loopback and outbound peers. No broad storage permission is needed. DNS bootstrap uses Android's resolver via the child process pipes. Closing the parent pipe requests shutdown. The Android bridge only sends Table export text to a user-confirmed document picker.

The builder checks the APK signing certificate, alignment and packaged bytes. The Go tests use local fixtures. Native install, process startup, peer connectivity, header progress, document picker and lifecycle still require device acceptance. An actual device test should also cover airplane mode, reconnecting, screen rotation and reopening after process reclamation.
