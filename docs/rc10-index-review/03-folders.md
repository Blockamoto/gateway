# Files, folders and ownership

[Gateway RC10 review](README.md) · 03 of 52 · Architecture · **Architecture**

A portable installation starts with **Gateway Data** beside the client. Unless changed in settings, the Index folder points there too. They can diverge. A physical folder name alone does not tell you who owns a file.

## Where to look

| Relative path | Owner and purpose |
| --- | --- |
| bootstrap/ | Optional Fresh package input beside the executable. |
| headers/headers.bin | Profile. Working header chain in height order. |
| indexes/blocks/segments-v3/ | Profile. Timeline’s raw payloads, height catalogue, hash shards and archive bookkeeping. |
| timeline/table-fields-v1/ | Index folder. Table data and the four separate lookup stores below. |
| locators-v1/ | Under the Table tree. Each track has its own head and immutable files. |
| segments/ and live/ | Table extracts, saved work and recovery information for different retention policies. |
| calculations/ | Table result files. Live results also have a separate location. |
| secondary-v1/ | Search keys and row references for specifically selected Table sources. |

## Two rules for review

**Ownership follows the manifest.** A locator file under the Table tree belongs to its track. Removing a Table result and releasing an Output Locator are separate operations.

**Location follows the selected root.** A configured external block archive is a possible source of data. Changing that path does not move Timeline segments. The older recipe-workbench path is a fallback for Table data, never a second tree to merge by hand.

## Review point

Keep the profile marker and use the application’s controls. Moving individual files can separate a checked manifest from its data.

## Evidence

Gateway RC10 · [timeline_storage.go](../../timeline_storage.go) · [locator_store.go](../../locator_store.go) · [RC10-ARCHITECTURE.md](../RC10-ARCHITECTURE.md)

## Related reading

[18  Locator manifests and block records](18-loc-files.md) · [40  What survives removal?](40-lifecycle.md) · [42  Progress, peers and profile records](42-support.md)
