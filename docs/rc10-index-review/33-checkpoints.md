# Calculation checkpoints

[Gateway RC10 review](README.md) · 33 of 52 · Custom fields and search · **Recovery storage**

A checkpoint lets a partially completed calculation continue from a known state. It can be essential even if users never search by any field. The checkpoint is tied to the operation that produced it.

## Two checkpoint families

| Location under the segment root | What belongs there |
| --- | --- |
| fields/*.checkpoint | Progress and carried values for a running field, bound to the selected field, origin, end, committed height and chain. May include completed work. |
| fields/local.key | Local material for checking the exact saved field checkpoint. It is sensitive recovery material. |
| checkpoints/*.checkpoint | State checkpoints with their own validation, source and state identity. Their use depends on the state job. |

## What is safe to resume?

Check first that the plan still matches the stored definition, range and selected block. Reject an incompatible or damaged checkpoint. A formula’s display name by itself is insufficient. A valid resume point may still require access to the next source rows.

## What is safe to remove?

A saved result is a user artifact. A checkpoint supports continuation. The owner can release a superseded checkpoint once no in-progress job depends on it. Keeping a checkpoint does not guarantee that every historical output or intermediate calculation remains available.

## In this review

These are conditional stores. The observed profile’s four locator manifests have their own recovery protocol. They are separate from calculation checkpoints and from the proposed UTXO undo window.

## Review point

Test cancellation, a source revision change and a restart after releasing a dependency. Report which work can resume and which requires an earlier source.

## Evidence

Gateway RC10 · [bitcoin_table_field_checkpoints.go](../../bitcoin_table_field_checkpoints.go) · [bitcoin_table_checkpoint.go](../../bitcoin_table_checkpoint.go) · [table_field_books.go](../../table_field_books.go)

## Related reading

[34  Live and rolling coverage](34-live.md) · [18  Locator manifests and block records](18-loc-files.md) · [37  Undo and Live](37-undo.md)
