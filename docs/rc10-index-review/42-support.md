# Progress, peers and profile records

[Gateway RC10 review](README.md) · 42 of 52 · Retention and release boundaries · **Supporting files**

Several files describe a job or its environment. These can be important for restart or network access without being additional indexes of historical Bitcoin outputs.

## Profile inventory by purpose

| Name or group | Role in the reviewed client |
| --- | --- |
| indexes/baseline-run.json | Progress and control information for the baseline workflow. |
| indexes/raw-range.json | Saved raw range work. Check body directories to establish availability. |
| indexes/table-field-run.json | Table or track job information. Approved plans can carry dependencies. Check the actual store to establish published results. |
| bitcoin-peers-v2.json | Network peer address book. These addresses identify network endpoints, separate from Bitcoin output scripts and address history. |
| gateway-profile-rc10.json and ownership records | Recognize the profile type and owner. The profile lock coordinates access. |
| settings, setup, browser origin and runtime files | Configuration and local operational information. Not included in the byte ledger. |

## Current profile boundary

The tested RC10 startup recognizes its own profile and rejects a nonempty earlier profile without the required marker. Automatic migration is outside this review. Existing 0.7.x directories need a separately designed detection and import process.

## What was left out

Private peer addresses, settings, local credentials, browser contents and raw user data are outside the review pack. The recorded size totals use selected data stores and their active manifests. They do not report the full installation size.

## Review point

Keep job progress out of coverage calculations. A stopped or failed job can report a different last target from the last verified record on disk.

## Evidence

Gateway RC10 · [network_bitcoin.go](../../network_bitcoin.go) · [table_field_books.go](../../table_field_books.go) · [RC10-ARCHITECTURE.md](../RC10-ARCHITECTURE.md)

[Profile measurement method](51-methods.md) · [Ledger](measured-bytes.csv) · 23 December 2026

## Related reading

[41  Older cache maps](41-cache.md) · [03  Files, folders and ownership](03-folders.md) · [51  Evidence and limits](51-methods.md)
