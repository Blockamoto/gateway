#!/usr/bin/env python3
"""Run the Table smoke tests with repository fixtures only. No server or npm install."""

import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile

sys.dont_write_bytecode = True
from table_sample import materialize

ROOT = Path(__file__).resolve().parents[1]
NODE_TESTS = ("expressions", "bitcoin-formulas", "header-reference", "export",
              "match", "match-messages", "match-parcel", "state", "state-flows", "state-scan", "state-reference",
              "state-checkpoint", "continuous-audit", "find", "track-jobs", "index-definitions",
              "index-address", "index-issuance", "index-fields", "field-library", "block-totals",
              "scan-progress", "field-stream", "field-stream-run", "columns", "view-export")
GO_TESTS = (r"^Test(Secondary|ShellAssetRevalidation|SheetBlocks|BitcoinTable|BitcoinFields|Table(BlockHashes|Formula|FieldPoint|ScanSpace|Native|"
            r"Nested|Runs|Segments|Live|Peers|Checkpoint|Store|Workspace))")
NEEDS_ARCHIVE_OR_PEERS = (r"^Test(SecondaryBitcoinSealedPage|TablePeersProductionOptIn|BitcoinTableOriginalPositions|BitcoinFieldsMainnetWitness|"
                 r"Table(NativeWitness|BlockHashesCompetingHeader|SegmentsLongHeaders))$")


def run(cmd, env, cwd=ROOT):
    print("+", *cmd, flush=True)
    return subprocess.run(cmd, env=env, cwd=cwd, check=True)


def state_checkout(dest):
    # These two tests probe ../build/review/table-sample automatically.
    # Keep them on the two public fixture blocks even in a development checkout.
    files = ["scripts/test-table-state-" + s + ".js" for s in ("flows", "scan", "reference")]
    files += ["ui/shell/table-" + s + ".js" for s in ("expressions", "state", "scan")]
    files += ["experiment-b/fixtures/0.raw", "experiment-b/fixtures/1.raw",
              "testdata/table-header-reference-079.json"]
    files += list(Path("examples") / p.name for p in (ROOT / "examples").glob("table-state-*.json"))
    for path in files:
        (dest / path).parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(ROOT / path, dest / path)


def main():
    env = {k: v for k, v in os.environ.items()
           if not k.startswith("GATEWAY_") and k not in
           {"GOFLAGS", "GOOS", "GOARCH", "GOEXPERIMENT", "NODE_OPTIONS", "NODE_PATH"}}
    env.update(GO111MODULE="off", GOWORK="off", GOENV="off", GOTOOLCHAIN="local",
               GOPROXY="off", GOSUMDB="off", CGO_ENABLED="0")
    run(["go", "version"], env)
    run(["node", "--version"], env)
    with tempfile.TemporaryDirectory(prefix="gateway-table-smoke-") as folder:
        scratch = Path(folder)
        state_checkout(scratch)
        headers, sources = materialize(scratch / "build" / "review")
        sample = sources.rename(sources.with_name("table-sample"))
        env.update(GATEWAY_TABLE_TEST_HEADERS=str(headers), GATEWAY_TABLE_TEST_BODIES=str(sample))
        for test in NODE_TESTS:
            cwd = scratch if test in ("state-flows", "state-scan", "state-reference") else ROOT
            run(["node", f"scripts/test-table-{test}.js"], env, cwd)
        check_go(env)


def check_go(env):
    # Go returns success for an empty pattern match or skipped tests.
    cmd = ["go", "test", "-count=1", "-v", "-run", GO_TESTS, "-skip", NEEDS_ARCHIVE_OR_PEERS, "."]
    print("+", *cmd, flush=True)
    result = subprocess.run(cmd, cwd=ROOT, env=env, stdout=subprocess.PIPE,
                            stderr=subprocess.STDOUT, encoding="utf-8", errors="replace")
    print(result.stdout, end="")
    result.check_returncode()
    passed = re.findall(r"^--- PASS: (Test\w+) ", result.stdout, re.MULTILINE)
    if not passed or "--- SKIP:" in result.stdout:
        sys.exit("Offline tests missing or skipped. Check fixtures and the test selection.")
    print(f"Table offline smoke passed. {len(NODE_TESTS)} Node scripts and {len(passed)} Go tests.")


if __name__ == "__main__":
    try:
        main()
    except (OSError, subprocess.CalledProcessError) as exc:
        sys.exit(str(exc))
