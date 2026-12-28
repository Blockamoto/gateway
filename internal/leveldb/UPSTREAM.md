# leveldb

Source github.com/syndtr/goleveldb v1.0.0 from the local Go module cache.
Go module checksum h1:fBdIW9lB4Iz0n9khmH8w27SJ3QEJ7+IgjPEwGSZiFdE=

Only runtime source and license are included. Imports of these local packages use relative paths for Gateway’s offline build.

Gateway adds one optional flag in `opt/options.go` and checks it in `version.go`. `ReadOptions.NoSeekCompaction` keeps bulk outpoint probes from triggering seek-based table rewrites. Default callers, size-based compaction, the on-disk format and the read result are unchanged.

In `table/reader.go`, `find` and `OffsetOf` return malformed data block handle errors directly. Both hold shared read locks, so assigning a shared reader error there would race with other lookups. This also makes `OffsetOf` report the error on the failing call.
