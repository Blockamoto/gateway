# Custom-track preview, 31 October 2026

This local development preview centers the plus button below fixed and custom
timeline rows, retaining its text. It opens the top-left Tracks panel with Category
and New index choices. New index offers recipe authoring or a named saved recipe.
Custom categories and parent tracks use dark rows; child tracks use light rows,
with native disclosure arrows and reserved space for empty parents.

Every custom label is selectable. Categories and unresolved references open row
settings; saved recipes open real Arm, Live, rebuild and committed-output controls.
The row and panel controls share the existing run draft. Arm/Live use immutable
saved-recipe identity, preserve Live when disarmed and still require normal Start
review. Categories and unresolved references have no execution controls. No new
help or generated dependency UI was added; existing dependency checks remain.

Row settings support renaming and moving under any existing category or track,
with cycle prevention. Drag or Alt+Up/Down reorders siblings. Existing descendants
stay attached when their parent moves. Expected-revision writes reject conflicts
and preserve unsaved form edits. Placement and selection never start work.

Native references retain their actual coverage renderer. Saved-recipe rows do not
infer coverage from a run checkpoint: committed coverage is inspected through the
existing output controls. A continuous saved-recipe coverage lane is not supplied
by this preview. Selecting a saved recipe fetches its full definition, because the
list response deliberately contains only summaries. This restores accurate ordered
rebuild and projection filter controls without bulk-exporting all recipes.

The Recipe tab keeps guided editing, JSON import/export, starter documents,
validation and saving available. Starters are above the guided fields; saving
refreshes the saved-recipe choices. Built-in executable recipes can still be
copied into a separate draft. Existing hover/help and execution controls remain.
Tabs scroll horizontally on narrow screens instead of breaking their labels.

## Runtime and storage

The served address is http://127.0.0.1:62843/?resolve=indexes.gateway. The isolated
profile is C:/Users/camer/AppData/Local/Temp/gateway-080-network-tracks/profile.
The final package is build/portable-v0.8.0-interactive-tracks, with ZIP
build/Gateway-v0.8.0-interactive-tracks-preview-windows-amd64.zip.

Bitcoin peer networking was verified before the storage pause: three connected
peers and retained headers advancing from 388,000 through 730,000 to 973,976.
The last height matched the peers' advertised target, which is an unverified
estimate; this is not a full-block or script/UTXO consensus validation claim.
Peer timeout/disconnect statuses were also observed during synchronization.

The user temporarily requested that indexing and header sync stop because disk
space was critically low. After cache cleanup recovered space, the user explicitly
authorized building and resuming Bitcoin peer networking/header sync. The final
preview therefore has network access enabled and headers unpaused. No derived
index run is configured and its prepared consumer list is empty. Derived indexing
still requires the user to arm tracks and approve a reviewed Start.
Core, Core mounting, serving, sharing, LAN discovery and automatic graph indexing
remain disabled. No installed application data, integrations or release feed is
changed. Update delivery is disabled by the portable build.

Another chat recovered approximately 38 GiB by cleaning the identified Go build
cache. Old test artifact deletions were blocked by automatic approval review and
were not retried. The separate manual cleanup inventory preserves the preview
and profile; it records obsolete test paths, not source/worktrees.

## Verification and limitations

The recipe editor, presentation, saved-track and controller checks pass. The real
DOM workspace fixture covers adding a category, choosing a named saved recipe,
placing it inside the category, reopening it, opening authoring, keyboard tabs,
and narrow layouts. The next fixture additionally verifies category selection,
empty-parent space, keyboard and drag reordering, parent tracks containing nested
categories, cycle prevention, unresolved references, full-definition loading,
real recipe draft identity, Arm/Live persistence after reload, and row/panel state
agreement. It confirms no Start request from these interactions. User-profile
verification separately compares layout revision/nodes, all four recipe identities,
and the unconfigured run before and after restart.
The existing dependency setup and transaction workspace browser checks pass.
The hover/layout subset passes including purpose/dependency hover, keyboard
controls, dismissal, and short-frame positioning. The older full help fixture
still expects unsupported Parcel transaction-axis target rendering; that unrelated
target-cache assertion is excluded only by the explicit --hover-only option.

Visible Chrome verification remains blocked: the supported browser runtime fails
before initialization with "failed to write kernel assets: The system cannot find
the path specified. (os error 3)", including after reset. Headless source-identical
DOM checks and packaged process/API checks are separate evidence.

These design changes remain local on branch 0.8.0. No release is published and no
changes are pushed. The package manifest reports its base revision and dirty
source status; each packaged file has a recorded SHA-256.
