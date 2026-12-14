# Gateway Table desktop previews

These are offline development packages. Each starts with Genesis through block 170, with serving, peer connections and application updates disabled. Keep production profiles separate. See the [sample walkthrough](TABLE-INDEXING.md) for the field selection and block 9 spend.

| System | Installer | Run without installation |
| --- | --- | --- |
| Linux x64 or ARM64 | Open the matching Debian or Ubuntu `.deb` in the software installer. Launch Gateway Table Preview from Applications. | Extract the entire matching `.tar.gz` to a new writable folder. Run `./gateway-client` there. |
| Mac, Intel or Apple Silicon | Extract the universal installer ZIP. Run `Install Gateway Table.command` to copy the app to your own Applications folder. The installer refuses to replace an existing app. | Extract the universal ZIP and open Gateway Table Preview.app in Finder. |
| Windows x64 | The existing [Windows installer](../packaging/windows-installer/README.txt) belongs to the regular client build. | Use the [Windows Table ZIP](TABLE-OFFLINE-TESTS.md) for the compact offline sample. |

The Mac archive includes a single app with both processor architectures. The per-user installer uses system tools and needs no administrator rights. Mac builds also produce an unsigned system installer with Apple’s pkgbuild. These previews have no Developer ID signature or notarization. If macOS blocks the app or installer, wait for a signed build. Never disable system protections.

## Profiles and removal

The desktop client opens a local browser page. Closing the tab leaves the process running. Stop gateway-client in the system process monitor before moving, replacing or removing it.

- The installed Linux preview keeps data in `$XDG_DATA_HOME/gateway-table-preview/blocks-on-demand-data` or `~/.local/share/gateway-table-preview/blocks-on-demand-data`. Remove the package with the same software manager used to install it.
- The Linux portable client keeps data beside the executable. Keep `portable.marker` and `sample.zip` with the program. Back up the data folder before removing the portable directory.
- The Mac app always uses `~/Library/Application Support/Gateway Table Preview/blocks-on-demand-data`, including when opened in place. Move the app to Trash to remove the program.

Installed profiles survive removal. On first launch, the client checks the bundled sample against the SHA-256 embedded in the binary. It extracts into a temporary sibling directory before renaming it into place. Later runs reuse the profile, including saved fields. Back up existing data before replacing a preview. Never pass an existing production profile with `-data`.

## Build and test locally

Use a neutral checkout outside the home directory and GOPATH. Use Go 1.23 or later, Python 3.12 or later and a fresh output directory. Linux packaging needs GNU tar and dpkg-deb. The builder runs locally without package downloads.

```sh
python3 scripts/build-table-desktop.py --out build/table-desktop
python3 scripts/test-table-desktop.py build/table-desktop
```

On a Mac, add `--target macos` to the build command. This builds both ZIPs and runs ditto and pkgbuild for a system-wide installation in /Applications. On Linux, `--target linux` selects just the two Linux architectures. The default builds both platforms and emits the extra native .pkg only on macOS. The output directory includes SHA256SUMS.

The test command executes binaries. Use only trusted outputs you built locally. It checks the manifest, package layouts, executable architectures, offline flags, all 171 headers and bodies, and the Mac bundle and installer script. On the matching host it launches the extracted client in a temporary home on loopback, saves all fields, quits, restarts and verifies the original revision and spend. It does not perform a system installation.

Before distribution, test a clean install, relaunch, upgrade, removal and retained data on each target OS and architecture. Test macOS Gatekeeper on a downloaded, signed and notarized build. Keep these preview packages out of the production update feed.
