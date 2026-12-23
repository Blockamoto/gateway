# Live and rolling coverage

[Gateway RC10 review](README.md) · 34 of 52 · Custom fields and search · **Retention policy**

**Live** asks a track to follow new blocks. A rolling window sets how much recent coverage an owner wants to keep. These are different choices. A stored source can also have a separate permanent owner.

## How the choices affect data

| Choice | Consequence |
| --- | --- |
| Fixed range | Work can finish at its chosen height and stay available until explicitly removed. |
| Live tracking | Continue toward the moving tip, publishing checked progress as new data arrives. |
| Rolling ownership | Expire older owned pieces when the window advances. Check for other owners and pinned results first. |
| Pause or disarm | Stops scheduling work according to the control. A pause is not authorization to erase a retained store. |

## Table and locator behavior

Table has a distinct Live area and Live calculation receipts. Releasing an old window must consider the pieces and results still referenced. Locator tracks can similarly have permanent and rolling ownership over the same height. Their search files use different ownership rules to permit expiry.

A saved row may become unavailable after its owner expires. The index that pointed at it then needs compatible coverage or a clear unavailable result. A formula that reads earlier history may need a longer window or a checkpoint.

## The proposed current coin set

A live coin can be much older than a rolling window. Keep every eligible unspent output at the chosen tip. Apply a separate depth to recent reversible transitions, whether or not the track is currently Live.

## Review point

Keep “follow new blocks”, “retain recent source data” and “allow rollback” as three decisions. Show the effective coverage and the earliest recoverable height.

## Evidence

Gateway RC10 · [bitcoin_table_live_window.go](../../bitcoin_table_live_window.go) · [bitcoin_table_live_release.go](../../bitcoin_table_live_release.go) · [bitcoin_table_live_calculations.go](../../bitcoin_table_live_calculations.go) · [locator_store.go](../../locator_store.go)

## Related reading

[33  Calculation checkpoints](33-checkpoints.md) · [40  What survives removal?](40-lifecycle.md) · [37  Undo and Live](37-undo.md)
