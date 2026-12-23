# Which fields need positions?

[Gateway RC10 review](README.md) · 04 of 52 · Architecture · **Architecture**

A position is the start of an object in the original Bitcoin block. Gateway can often find several fields from that one position. A field with a fixed size may still have a variable starting point.

## Reading the hierarchy

| Object | What RC10 saves | What can be derived |
| --- | --- | --- |
| Block header | Header by height | Version, previous hash, Merkle root, time, bits and nonce start at 0, 4, 36, 68, 72 and 76. |
| Block body | File and frame position | Header begins after 52 Gateway bytes. Transaction count begins at Bitcoin byte 80. Read its CompactSize length. |
| Transaction | Optional start | Version is first. Account for the optional witness marker and flag before input count. |
| Transaction end | Next transaction start or end of the block | The final four bytes are locktime. |
| Input | Optional start | Previous transaction ID at +0, output number at +32, script length at +36. Skip its prefix and script to reach sequence. |
| Output | Optional start | Amount at +0, script length at +8. Read the length prefix to find the locking script. |
| Witnesses | No direct witness positions | Witness stacks follow the outputs when present. Read the item counts and lengths in order. |

## What changes when only some tracks exist

An output count in the raw transaction follows all its inputs. With output boundaries the count is the difference between two successive boundaries. Without boundaries or a saved count, finding it can require parsing the inputs. Scripts and witness items remain readable without their own offset tables.

## Review point

Revisit per-input witness starts and finer item or script positions separately if direct lookups justify their cost. Both questions remain open.

## Evidence

Gateway RC10 · [locator_wire.go](../../locator_wire.go) · [locator_lookup.go](../../locator_lookup.go) · [RC10-ARCHITECTURE.md](../RC10-ARCHITECTURE.md)

## Related reading

[16  Finding a child locator](16-boundaries.md) · [14  Input Locators](14-inputs.md) · [15  Output Locators](15-outputs.md)
