# Gateway improvement loop

## Branches and limits

Record the verified GitHub 0.8.0 commit as the fixed fallback. Work exclusively on codex/0.8.0-recursive. Leave main, 0.8.0, 0.8.0-F, signing keys, public releases, update feeds and installed profiles untouched. This is a plan. Start only when requested, with an end time, iteration cap and available budget. Use one writer and independent read-only reviewers. Serialize performance tests and browser jobs.

## Each pass

1. Check branch, GitHub tip, worktree, available space and remaining budget. Stop on unexplained changes. Use isolated profiles and loopback ports.
2. Rotate Setup, navigation, Timeline, Table, Alchemy, indexing and storage, settings and recovery. Prioritize data integrity and incorrect results, blocked interactions, repeatable performance problems, confusing workflows and simplification, in that order.
3. Select one reproducible problem. Record a failing check, fixture, expected outcome and baseline. Confirm dynamic references, embedded assets and old saved recipes before removing apparently unused code. Skip speculative churn.
4. Fix the cause. Recheck the problem, adjacent flows and compatibility. For UI changes check keyboard, mouse and narrow touch emulation. For data changes compare values, order, offsets, gaps, restart and resume. Blocked tests remain unverified.
5. Compare against the last accepted build and periodically the original 0.8.0 baseline. Use identical settings, fixture and range, with cold and warm caches measured separately. Reject incorrect output. Repeat noisy regressions in isolation. Withhold changes that repeatedly regress beyond baseline variation. If two attempts fail, preserve the evidence, isolate the candidate and return to the last verified build.
6. Inspect the diff for unrelated files, private data and generated output. Commit passing changes locally. Record the next area even when no change was warranted.

## Disk space and test cleanup

Check free space and the size of this run’s files before each pass and before any large build, replay or fixture copy. Estimate peak space including temporary files. Reduce the fixture or defer the job if it would leave too little room for the system, the working preview and recovery. Record free space, bytes reclaimed and anything deferred in the morning report and recovery manifest.

After verification, remove redundant Gateway test files from this experiment. Start with archive intermediates, duplicate source exports, disposable benchmark copies and completed test scratch directories. Verify the exact commit is recoverable on GitHub before retiring a local build. Keep the current and previous working previews, compact evidence, recovery records and any unique fixtures or unpublished work. Older versions can be rebuilt from verified GitHub commits.

Confirm every cleanup target resolves inside this worktree’s ignored review directory, belongs to this run and is no longer in use. Skip links, unknown files, live processes’ directories, credentials, installed data, other previews and other checkouts. Recheck the working link after cleanup.

## Performance evidence

Track startup to interactive, navigation and input latency, scroll stalls, recipe test time, blocks per second, status latency, peak memory, allocations, disk growth and read volume where relevant. Log medians and spread. A single executable smoke test cannot establish a speedup.

- Status sampling — `node scripts/profile-index-status.js --url <loopback-url> --out <directory> --samples 20`
- Index replay — `python scripts/benchmark-index-replay.py --baseline <old> --candidate <new> --fixture <fixture> --out <new-directory> --count <fixed-count> --repetitions 3`
- Go — `go test -run '^$' -bench 'BenchmarkRecipeRegistryReadiness080|BenchmarkRecipeDurableReceiptReads' -benchmem -count=5 .`
- Alchemy — run relevant scripts/test-alchemy-*.js checks for stages, script-bench, text, fingerprint, tubes and vial-reuse. Include Go collection tests for saved inputs.

## Hourly publication and recovery

Every hour with accepted changes, and once at the end, build a Windows client and launcher from a clean export. Verify bootstrap, serve a versioned isolated local preview and exercise affected workflows. Confirm the fallback SHA is unchanged and the prior recursive tip is an ancestor of the candidate. Push only the tested commit to codex/0.8.0-recursive by normal fast-forward. Verify the GitHub SHA before recording promotion. Never force push. Keep the prior good build available. Roll back published changes with a reviewed revert on the recursive branch.

Atomically replace a manifest in ignored build/review/<run>/ recording branch, fallback SHA, remote tip, candidate SHA, diff fingerprint, fixture, settings, last good binary and URL, current task, checks, results, attempts, next area, deadline and budget. After restart verify it against Git and disk, check the port and rerun interrupted checks. Stop on uncertain state, time, iteration, disk or credit limits, repeated infrastructure failures or exhausted backlog. Report accepted commits, measured deltas, unresolved blockers and the working preview link.

## Initial timeline audit

- At full-chain scale In and Out at heights 20 and 80 overlap. Separate targets while preserving exact block positions.
- Compact playback currently hides Pause and Stop during indexing. Make active controls discoverable.
- At 320 pixels wide nine buttons leave roughly 44 pixels for scrubbing. Trial a separate ruler row and group history apart from stepping.
- Preserve magnifiers and shortcuts. Clarify range labels. Update the compact Play fixture to check both a fresh timeline and a runnable track.
