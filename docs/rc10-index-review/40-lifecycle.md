# What survives removal?

[Gateway RC10 review](README.md) · 40 of 52 · Retention and release boundaries · **Architecture**

A single height can be covered by headers, the raw archive, selected lookup tracks, a retained Table source and a calculation. Removing one of those stores can change what is readable without changing what the others already hold.

## Read the rows independently

| Change | What can remain | What may need recovery |
| --- | --- | --- |
| Discard a raw body | Headers, positions, exact ID and spend links, independently retained values | Any unretained bytes and fresh body verification |
| Remove Transaction Locators | Input and output positions, spender links, raw archive | Search by transaction ID or finding a transaction’s start without parsing |
| Remove Input or Output Locators | Other lookup tracks and original bytes | Direct jumps for that child type |
| Remove TXO Spender | Positions and independently retained sources | Reverse spend lookup needs another source or a scan |
| Remove a Table source | Independently retained data and other owners’ files | Dependent searches, rechecks and unfinished jobs |
| Expire a rolling range | Other owners’ retained coverage | Rows available only through that window |
| Change the selected branch | Data that still matches the selected chain | Stale identities, positions, calculations and state after the fork |

## Source ownership matters

The table describes independent objects. Check dependencies before removing any of them. A pinned source may block a delete. Resolve every reference and include any temporary replacement cost in the review before applying a change.

## Review point

Use the app’s review and removal controls. Test interruption during staging, publication and cleanup on a disposable copy. Confirm the remaining owners still open after restart.

## Evidence

Gateway RC10 · [locator_store.go](../../locator_store.go) · [raw_segments_delete_v3.go](../../raw_segments_delete_v3.go) · [bitcoin_table_live_release.go](../../bitcoin_table_live_release.go)

## Related reading

[11  Raw coverage and writer state](11-coverage.md) · [34  Live and rolling coverage](34-live.md) · [50  Two raw archive discrepancies](50-recovery.md)
