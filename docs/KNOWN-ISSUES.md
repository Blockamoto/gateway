# Known issues and limits

## Local Windows RC8 parallel download update

### Raw Blocks recovery after Bitcoin peers reconnect

Reported 18 December 2026 on Windows. A running Timeline job can stop with `WAITING_FOR_PEERS` if the network goes offline, peers are disabled, or no eligible peer supplies a block. After peers return, the warning can remain on screen and the run can stay idle, including after reopening Gateway. Users may have to press Play again.

**Observed case.** The saved range ended at 454,393. With ten peers connected, Gateway showed the old warning for block 454,394 and had no requests in flight. A single retry through Gateway verified and saved that block. The original cause of the interruption is unconfirmed.

**Expected recovery.** Remember that the run was waiting for peers. When peer access is enabled again and a suitable peer becomes available, automatically retry the first missing block within the approved range, including after reopening Gateway. Show the current waiting or retry state, clear the stale warning on success and continue without another Play click. Preserve saved progress and avoid duplicate downloads. Respect explicit Pause, Stop, offline and local-only choices. Keep validation failures separate from temporary peer failures.

**Regression check.** Interrupt an active run by disabling peer access. Restore peers both in the same session and after relaunch. Verify automatic continuation in both cases, then repeat with an explicit Pause or Stop and confirm the run stays idle.

**Local update.** A newly reviewed, standalone Raw Blocks run with Keep all and peer access now runs in Gateway. It checks the approved header boundaries and retained coverage before requesting missing blocks in parallel. Pending work retries on temporary peer failures and reopens with the same profile. Pause and Stop remain explicit. The older coordinated setup record and previous browser jobs do not grant a new download.

Compatible mixed Table fields catch up from their own first gaps and advance in bounded rounds with Raw Blocks first wherever armed. Temporary peer payloads can be shared across a 16-height window and are released at its end. The shared pool allows 64,000,000 bytes across windows and expires abandoned entries after ten idle minutes. The separate downloader reserves up to 64 MiB. No cap was added to deliberate Keep all storage. The general cache limit does not prune retained Raw Blocks.

**Scope.** Mixed and rolling jobs are still owned by the open browser page. Reopen their review after closing it. Stateful history, fixed dependencies, secondary construction, rolling windows and indivisible calculation receipts keep their own boundaries. A failure, a changed source, or withdrawal of temporary data may require another read. The six native Header fields remain in Table. Timeline shows one checked Headers row.

## Earlier release notes and limits

Gateway 0.7.1 is a public testing release. See [status](STATUS.md) for completed checks and hosted delivery acceptance.

The working 0.7.2 inscription build is separate from those published downloads. Its content viewport and Lean/Full indexing require their own validation. Related transaction locator construction and Gateway peers remain gated; a conventional inscription ID or recursive reference may have no known block location. Positional content retrieval does not prove global numbering, ownership or parent-child provenance. See [the new test guide](TESTING-0.7.2.md).

- **Two copies can compete for Bitcoin serving port 48333 in 0.7.1.** Close the other copy and retry serving in Settings. Source changes after this release choose an available port when the default is busy, report the actual port in Settings and Peers, and preserve your serving preference. These changes are not yet in the published 0.7.1 downloads. An explicitly configured listen address still requires that address to be available.
- **Windows binaries are unsigned.** Reputation and antivirus results can vary by product and definitions. If blocked, record the file name, SHA-256 and exact alert and stop that check. Do not disable protection to complete testing. A clean local scan or a verdict about another binary does not clear this release.
- **Browser setup is manual and Windows-specific.** The companion is loaded unpacked and must be approved in the profile you use. External apps cannot reliably open Chromium's internal Extensions page directly, so setup provides a copy-and-open flow.
- **Bare addresses can become searches.** Search-engine recovery depends on the browser/search page. A provider may see the query first. Compare with explicit `http://0.bitcoin/` and the companion popup. HTTPS-only behavior or another service using local ports 53/80 can interfere with routing.
- **Headers are not block bodies.** A header snapshot can be behind the network tip. Peers may not provide historical blocks; missing data is not proof of nonexistence.
- **Sparse lookup needs context.** A transaction ID alone may require a containing block. Address history, global spender/sat lookup and other extra-index features are locked.
- **Validation has a defined boundary.** Gateway checks block identity and commitments but does not replace Core's full script/UTXO validation. It is not a wallet, ownership oracle or anonymity service.
- **Live indexing can do substantial work.** The saved/default start may be genesis. Review a small bounded range before enabling Live.
- **Hosted delivery depends on valid metadata and availability.** Network failures must remain visible. Renewal and release-specific live acceptance are tracked in [status](STATUS.md); they are not established by a local build.
- **Source changes can wait for staged work.** An installer-selected publisher change defers while an earlier authenticated stage/recovery exists. This prevents applying a package under a different authority; review the state in Settings.

Use the [timeline tester guide](TESTING-0.7.1.md) and [setup/browser QA checklist](TESTING-0.7.0.md) to report reproducible problems with a version, platform and precise steps.
