#!/usr/bin/env python3
"""Package a trusted Windows Table development build with explicit public block data.

This local-only utility is independent of the release builder. Supply a client
compiled with -X main.portablePreviewBuild=0.8.0. It never launches the client.
"""
import argparse
from hashlib import sha256
import json
from pathlib import Path
import re
import sys
import zipfile

ROOT = Path(__file__).resolve().parents[1]
sys.dont_write_bytecode = True
sys.path.insert(0, str(ROOT / "experiment-b"))
from bitcoin import MAX_BLOCK_BYTES, check_pow, display_hash, hash256, parse_block

DATA = "blocks-on-demand-data"
GENESIS = "000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f"
OFFLINE = dict(onboarded=True, network_disabled=True, headers_paused=True,
               core_disabled=True, core_mount_disabled=True, privacy_mode=True,
               lan_discovery=False, serve_data=False, serve_gateway_data=False,
               share_cache=False, cache_blocks=False, ord_enabled=False,
               satline_use_peers=False, satline_serve_published=False)


# No wildcard copies. A draft, private profile or new example cannot enter a
# preview until explicitly reviewed and added here.
STATE_EXAMPLES = (
    "address", "colours", "counters", "custom-colours", "distribution",
    "mark", "movements", "ranges", "spent-mark", "utxo",
)
MATCH_EXAMPLES = (
    "brc2", "brc2-programs", "brc2-withdrawals", "brc20",
    "brc420", "brc420-deploy", "brc420-references", "districts",
    "inscriptions", "metadata", "parcels", "src20",
)
GUIDE = "examples/table-state-guide.md"
DOC_LIMIT = 2 * 1024 * 1024


def read_file(path, maximum):
    if not path.is_file() or path.is_symlink() or path.stat().st_size > maximum:
        raise ValueError(f"Missing, linked or oversized input: {path.name}")
    before = path.stat()
    with path.open("rb") as source:
        data = source.read(before.st_size + 1)
    after = path.stat()
    if (len(data) != before.st_size or before.st_size != after.st_size or
            before.st_mtime_ns != after.st_mtime_ns or before.st_ino != after.st_ino or path.is_symlink()):
        raise ValueError(f"Input changed during capture: {path.name}")
    return data


def verified_headers(path):
    pending = path.with_name(path.name + ".append-pending")
    if pending.exists():
        raise ValueError("Finish the pending header append before packaging")
    data = read_file(path, 2_000_000 * 80)
    if pending.exists() or not data or len(data) % 80:
        raise ValueError("Use a completed snapshot of whole mainnet headers")
    previous = bytes(32)
    for pos in range(0, len(data), 80):
        header = data[pos:pos + 80]
        if header[4:36] != previous:
            raise ValueError(f"Broken header link at height {pos // 80}")
        previous = hash256(header)
        identifier = display_hash(previous)
        if pos == 0 and identifier != GENESIS:
            raise ValueError("Expected Bitcoin mainnet Genesis")
        check_pow({"block_hash": identifier, "bits": int.from_bytes(header[72:76], "little")})
    return data


def package_files(client, headers, sources, heights, *, connected=False):
    binary = read_file(client, 128 * 1024 * 1024)
    if (not binary.startswith(b"MZ") or b"GatewayTableFormulas" not in binary
            or b"local portable development preview" not in binary):
        raise ValueError("Expected a Windows Gateway Table preview client")

    files, data, available = sample_files(headers, sources, heights)
    files = {"GatewayClient.exe": binary, "portable.marker": b"", **files}
    # Network permission applies to this new profile only. Rebuild settings
    # from the allowlist and preserve every other privacy and serving default.
    mode = "offline"
    notice = "Peer connections, serving and Bitcoin Core start disabled. Header sync is paused."
    if connected:
        mode = "peer-connected"
        settings = dict(OFFLINE, network_disabled=False, headers_paused=False)
        files[f"{DATA}/settings.json"] = (json.dumps(settings, indent=2) + "\n").encode()
        notice = ("Gateway connects to Bitcoin peers and syncs headers on launch.\n"
                  "Serving, LAN discovery, raw block caching and Bitcoin Core stay off.\n"
                  "See TABLE-TIMELINE.md to review a range before requesting missing blocks.")
    files["READ-ME.txt"] = f"""Gateway Table - {mode} development preview for Windows

Extract the entire ZIP to a short, new path before starting GatewayClient.exe.
Keep portable.marker and {DATA} next to the executable. Launching the
executable alone in another folder starts a different profile at Genesis.

For a laptop scan, see "Run a long scan on Windows" in TABLE-TIMELINE.md.
Try blocks 0 through 170 before committing disk space to a longer range.
Keep the same Through height when you resume a running total.
Use the plus beside Table to add a secondary index. See TABLE-SECONDARY-INDEXES.md.
For JSON or CSV, arrange the columns first. Hidden columns are left out.
Open Table. There are headers from 0 through {len(data) // 80 - 1}.
Full blocks available offline: {available}.
{notice}
To switch to a different Table address, export your recipe first and import it
in the new window.

In examples, .table.json files are formula workbooks. The table-state and
table-match JSON files are editable calculation rules. Read table-state-guide.md
for the block 9 to 170 demonstration. It requires complete saved Bitcoin fields
for blocks 0 through 170. Available full blocks are listed above. A gap does
not establish a zero balance or an unspent output.

This is a local development build. Its example data is separate from the
normal release process. Links to source and test scripts in the guides refer
to the source checkout. No personal settings or existing results are bundled.
""".encode()
    return files


def sample_files(headers, sources, heights):
    """Collect the reviewed offline data, examples and notices for any desktop."""
    if not 1 <= len(heights) <= 512 or len(set(heights)) != len(heights):
        raise ValueError("Choose 1 to 512 distinct sample heights")
    # Do not copy a user profile, its settings, peer history, locks or caches.
    data = verified_headers(headers)
    files = {
        f"{DATA}/settings.json": (json.dumps(OFFLINE, indent=2) + "\n").encode(),
        f"{DATA}/headers/headers.bin": data,
    }
    ranges = []
    body_bytes = 0
    for height in sorted(heights):
        if not ranges or ranges[-1][1] != height - 1:
            ranges.append([height, height])
        else:
            ranges[-1][1] = height
        if not 0 <= height < len(data) // 80:
            raise ValueError(f"Height {height} outside the supplied snapshot")
        header = data[height * 80:(height + 1) * 80]
        name = display_hash(hash256(header)) + ".block"
        raw = read_file(sources / name, MAX_BLOCK_BYTES)
        body_bytes += len(raw)
        if body_bytes > 64 * 1024 * 1024:
            raise ValueError("Limit this preview to 64 MiB of sample blocks")
        if raw[:80] != header:
            raise ValueError(f"Block does not match selected header at height {height}")
        # Verify exact framing, transaction Merkle root and witness commitment.
        parse_block(raw, selected_mainnet_height=height)
        files[f"{DATA}/indexes/sources/{name}"] = raw
    for name in ("LICENSE", "THIRD-PARTY-NOTICES.txt", "GO-LICENSE.txt", "COMPATIBILITY.json"):
        files[name] = read_file(ROOT / name, DOC_LIMIT)
    for name in ("TABLE-FORMULAS.md", "examples/bitcoin-fields.table.json",
                 "examples/block-rewards.table.json"):
        files[name] = read_file(ROOT / "docs" / name, DOC_LIMIT)
    for doc in ("TABLE-INDEXING.md", "TABLE-MATCH-REVIEW.md", "TABLE-TIMELINE.md", "TABLE-SECONDARY-INDEXES.md"):
        if (ROOT / "docs" / doc).is_file():
            files[doc] = read_file(ROOT / "docs" / doc, DOC_LIMIT)
    files[GUIDE] = read_file(ROOT / GUIDE, DOC_LIMIT)
    for category, allowed in (("state", STATE_EXAMPLES), ("match", MATCH_EXAMPLES)):
        for suffix in allowed:
            name = f"examples/table-{category}-{suffix}.json"
            raw = read_file(ROOT / name, DOC_LIMIT)
            definition = json.loads(raw)
            if not isinstance(definition, dict) or definition.get("format") != f"gateway.table-{category}/1":
                raise ValueError(f"Wrong example format: {name}")
            files[name] = raw
    available = ", ".join(str(a) if a == b else f"{a} through {b}" for a, b in ranges)
    return files, data, available


def verify_members(archive, expected):
    # Check the byte content, exact paths and normal file metadata. Text search
    # alone would miss an extra entry, an alternate path or a ZIP symlink.
    if (not archive.is_file() or archive.is_symlink() or
            archive.stat().st_size > sum(map(len, expected.values())) + 1_048_576):
        raise ValueError("Missing, linked or oversized preview archive")
    checksum = sha256()
    with archive.open("rb") as stream:
        with zipfile.ZipFile(stream) as target:
            if target.comment or sorted(target.namelist()) != sorted(expected):
                raise ValueError("Unexpected, missing or duplicate ZIP member")
            local_end = 0
            central_size = 0
            for info in target.infolist():
                name = info.filename
                if (info.orig_filename != name or info.comment or info.extra or info.flag_bits or
                        info.header_offset != local_end or info.compress_type != zipfile.ZIP_DEFLATED or
                        info.external_attr != 0o100644 << 16):
                    raise ValueError(f"Unexpected ZIP metadata: {name}")
                local_end += 30 + len(name) + info.compress_size
                central_size += 46 + len(name)
                if info.file_size != len(expected[name]) or target.read(info) != expected[name]:
                    raise ValueError(f"Mismatched ZIP member: {name}")
            stream.seek(0, 2)
            if target.start_dir != local_end or stream.tell() != local_end + central_size + 22:
                raise ValueError("Unexpected content outside the ZIP members")
        stream.seek(0)
        for chunk in iter(lambda: stream.read(1024 * 1024), b""):
            checksum.update(chunk)
    return checksum.hexdigest()


def package(client, headers, sources, heights, archive, verify=False, *, connected=False):
    if archive.suffix.lower() != ".zip" or not re.fullmatch(r"[A-Za-z0-9_-][A-Za-z0-9_.-]*", archive.stem):
        raise ValueError("Use a .zip filename with letters, digits, periods, underscores or dashes")
    if archive.stem.endswith(".") or archive.stem.split(".")[0].upper() in {
            "CON", "PRN", "AUX", "NUL", *(f"COM{n}" for n in range(1, 10)), *(f"LPT{n}" for n in range(1, 10))}:
        raise ValueError("Choose a safe Windows folder name")
    if not verify and (archive.exists() or archive.is_symlink()):
        raise FileExistsError(f"Refusing to overwrite {archive}")
    files = package_files(client, headers, sources, heights, connected=connected)
    members = {f"{archive.stem}/{name}": value for name, value in files.items()}
    if not verify:
        archive.parent.mkdir(parents=True, exist_ok=True)
        with zipfile.ZipFile(archive, "x", compression=zipfile.ZIP_DEFLATED) as target:
            for name, value in members.items():
                entry = zipfile.ZipInfo(name)  # Stable date, no source timestamps or private attributes.
                entry.create_system = 3
                entry.external_attr = 0o100644 << 16
                target.writestr(entry, value, compress_type=zipfile.ZIP_DEFLATED, compresslevel=2)
    return {"archive": str(archive), "sha256": verify_members(archive, members),
            "files": len(files), "headers": len(files[f"{DATA}/headers/headers.bin"]) // 80,
            "full_blocks": sorted(heights)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--client", required=True, type=Path, help="trusted preview GatewayClient.exe")
    parser.add_argument("--headers", required=True, type=Path, help="completed genesis-first headers.bin")
    parser.add_argument("--sources", required=True, type=Path, help="directory of <block hash>.block files")
    parser.add_argument("--heights", required=True, nargs="+", type=int)
    parser.add_argument("--archive", required=True, type=Path, help="new ZIP path, e.g. build/review/Table.zip")
    parser.add_argument("--connected", action="store_true", help="Enable Bitcoin peers and header sync on first launch")
    parser.add_argument("--verify", action="store_true", help="check an existing ZIP against these inputs")
    try:
        result = package(**vars(parser.parse_args()))
    except (ValueError, OSError, zipfile.BadZipFile) as error:
        parser.error(str(error))
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
