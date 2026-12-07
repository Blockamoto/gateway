# Gateway

Gateway is a Bitcoin block explorer that retrieves the blocks you ask for. Explore blocks, transactions, inputs, outputs and positions within outputs without downloading the whole blockchain. Bitcoin Core is optional.

## Experimental 0.8.0 preview

This branch develops the Alchemy bench. Start with the [two-block Memory walkthrough](docs/ALCHEMY-MEMORY.md) to test a running total and inspect a saved value. All 22 active examples use editable steps. See the [24 retired examples](docs/ALCHEMY-RECIPE-PARITY.md) and the [plan for joining fields](docs/ALCHEMY-FIELD-JOINS.md).

Use Alchemy’s Bitmap presets to inspect districts and parcel candidates. The experimental explorer and browser companion no longer route Bitmap names. Existing saved indexes remain in place.

The experimental branch is separate from the 0.8.0 fallback. For packaged builds, check the [release status](docs/STATUS.md) and the instructions for your installed version.

## Earlier portable builds

The [0.7.8 portable testing guide](docs/TESTING-0.7.8.md) and [0.7.7 Sats feature breakdown](docs/SATS-FEATURES-0.7.7.md) describe earlier releases.

TXIO connects inputs to their original outputs and outputs to their spending inputs. Blocks retain compact transaction order metadata and verified durable serialized bodies; compatible legacy conversion keeps the old copies and does not immediately reclaim their disk space. Addresses provides balances at the saved UTXO checkpoint and optional sparse output history, using shared output facts. Sats adds individual locations, address UTXO ranges and known inscription holdings at compatible checkpoints, with explicit coverage limits. See [Sats](docs/SATS-INDEX.md), [Addresses](docs/ADDRESSES-INDEX.md), [UTXO state](docs/UTXO-INDEX.md) and [indexing](docs/INDEXING.md).

## Start here

Use the Windows installer for a managed installation, or extract a Windows/Linux **fresh** ZIP for a portable first run. On Windows, launch **Gateway On Demand**; `GatewayClient.exe` is the application, not the installer. Fresh packages include a validated header snapshot separately from the executable.

The installer has a dedicated Updates page. The default checks Gateway's hosted service automatically and lets you choose when to install. You can instead choose manual checks or explicitly enable automatic download and installation. Advanced source settings are optional.

Read [Getting started](docs/GETTING-STARTED.md) for setup, browser address entry and your first block. Packages are distributed through [GitHub Releases](https://github.com/Blockamoto/gateway/releases). Review [known issues](docs/KNOWN-ISSUES.md) before testing.

## Explore Bitcoin

Try `0.bitcoin` in Gateway's address field. It opens the genesis block. `0.0.bitcoin` selects its first transaction and `0.0.0.bitcoin` its first output. Positions are zero-based; suffix addresses put the containing block height on the right.

Headers establish the selected proof-of-work chain; they do not contain block bodies. Gateway fetches blocks from ordinary Bitcoin peers or optional local sources. Transactions inside a known block need no additional index. An unknown transaction ID may require a containing-block hint.

The Indexes workspace combines a zoomable timeline with context-aware Details, an Inspector and a shared viewport. The playhead controls exploration; selected ranges prepare indexing work for explicit review and start. The schema, bounded Blocks jobs, source retention, peer controls and optional Windows browser integration remain available. [Indexing](docs/INDEXING.md) explains coverage and storage. [CLI.txt](CLI.txt) lists supported command-line examples.

## Connections and privacy

Ordinary Bitcoin serving is separate from Gateway-to-Gateway sharing. Bitcoin serving is disabled in this preview pending separate validation. Outbound Bitcoin peers can still supply headers and blocks. Gateway sharing remains locked. Private cached objects are not made public by turning Private cache off later.

The Peers page uses aliases until you reveal an address. Aliases are a display convenience: direct peers can still see your IP address and requests. Browser search providers can receive bare `.bitcoin` text before the companion redirects it. See [Privacy](docs/PRIVACY.md).

## Scope and limits

Gateway verifies block identity, proof of work, transaction and witness commitments and selected-chain context. It does not replace Bitcoin Core's full script and UTXO consensus validation. Missing data is not proof of nonexistence, and a position inside an output is not proof of current ownership.

Lean positional inscription records and optional Full reveal records alone do not infer global inscription numbers, sat identity, current ownership or parent-child provenance. Sats supplies additional identity and location evidence; known inscription joins still disclose their coverage. Transaction-ID lookup uses available locators; missing locations remain unresolved. TXIO unknown results do not prove an output is unspent. Historical received totals are not current balances. Sats is enabled in this development source. Satline history tracing is deferred; saved Sat locations and ranges remain available. Gateway peerhood, Bitmap Parcels and **Bitmap: Terrain Claim Chains** remain gated; Bitmap Districts Standard V1 is available. The [roadmap](docs/GATEWAY-ROADMAP.md) separates available work from future work without promising release dates.

## Test, contribute and build

- [Sats tester guide](docs/TESTING-0.7.7.md), plus the [setup and browser QA checklist](docs/TESTING-0.7.0.md) for installation, browser registration and real `.bitcoin` address entry.
- [Sats preview notes](docs/RELEASE-NOTES-v0.7.7.md), [updates](docs/UPDATES.md) and [header delivery](docs/HEADER-BASELINE.md).
- [Building](BUILDING.md), [development](DEVELOPMENT.md) and [contributing](CONTRIBUTING.md).
- [Security reporting](SECURITY.md).

Gateway is licensed under [MIT](LICENSE). Included third-party material retains its own terms in [Third-party notices](THIRD-PARTY-NOTICES.md).
