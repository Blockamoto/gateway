#!/usr/bin/env python3
"""Offline portable packaging checks. Uses two public fixtures and never starts a client."""
import json
from pathlib import Path
import runpy
from shutil import copyfile
from unittest.mock import patch
from tempfile import TemporaryDirectory
import unittest
import zipfile

module = runpy.run_path(str(Path(__file__).with_name("package-table-preview.py")))
package = module["package"]


class PortableTableTest(unittest.TestCase):
    def setUp(self):
        temp = TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        self.client = root / "GatewayClient.exe"
        self.client.write_bytes(b"MZ GatewayTableFormulas local portable development preview")
        self.headers = root / "headers.bin"
        self.blocks = [Path(module["ROOT"], "experiment-b", "fixtures", f"{n}.raw").read_bytes()
                       for n in (0, 1)]
        self.data = b"".join(b[:80] for b in self.blocks)
        self.headers.write_bytes(self.data)
        self.samples = []
        for raw in self.blocks:
            name = module["hash256"](raw[:80])[::-1].hex() + ".block"
            self.samples.append(root / name)
            self.samples[-1].write_bytes(raw)
        self.archive = root / "out" / "Table.zip"

    def build(self, heights=(0, 1), **kwargs):
        return package(self.client, self.headers, self.headers.parent, heights, self.archive, **kwargs)

    def test_only_requested_data_in_double_click_layout(self):
        for name in ("settings.json", "runtime.json", "bitcoin-peers-v2.json", "other.block", "draft.json"):
            (self.headers.parent / name).write_text("private demo", encoding="utf-8")
        result = self.build([1])
        self.assertEqual(result, self.build([1], verify=True))
        with zipfile.ZipFile(self.archive) as z:
            prefix = "Table/blocks-on-demand-data/"
            self.assertEqual(z.read("Table/portable.marker"), b"")
            self.assertEqual(z.read("Table/GatewayClient.exe"), self.client.read_bytes())
            self.assertEqual(z.read(prefix + "headers/headers.bin"), self.data)
            self.assertEqual(z.read(prefix + "indexes/sources/" + self.samples[1].name), self.blocks[1])
            self.assertEqual({n[len(prefix):] for n in z.namelist() if n.startswith(prefix)},
                             {"settings.json", "headers/headers.bin", "indexes/sources/" + self.samples[1].name})
            self.assertIn("Table/examples/bitcoin-fields.table.json", z.namelist())
            self.assertIn("Table/examples/block-rewards.table.json", z.namelist())
            settings = json.loads(z.read(prefix + "settings.json"))
            self.assertTrue(all(settings[k] for k in ("headers_paused", "core_disabled", "network_disabled",
                                                       "privacy_mode", "core_mount_disabled")))
            self.assertFalse(any(settings[k] for k in ("share_cache", "serve_data", "serve_gateway_data",
                                                       "lan_discovery", "ord_enabled")))
            self.assertFalse(any(b"private demo" in z.read(n) for n in z.namelist()))

    def test_connected_profile_only_changes_network_and_sync(self):
        result = self.build(connected=True)
        self.assertEqual(result, self.build(connected=True, verify=True))
        with self.assertRaises(ValueError):
            self.build(verify=True)
        with zipfile.ZipFile(self.archive) as z:
            raw = z.read("Table/blocks-on-demand-data/settings.json")
            self.assertEqual(json.loads(raw), dict(module["OFFLINE"], network_disabled=False, headers_paused=False))
            self.assertIn(b"connects to Bitcoin peers", z.read("Table/READ-ME.txt"))
            self.assertIn("Table/TABLE-TIMELINE.md", z.namelist())
            self.assertIn("Table/TABLE-SECONDARY-INDEXES.md", z.namelist())
            self.assertIn(b"Secondary indexes", z.read("Table/READ-ME.txt"))
        self.assertTrue(module["OFFLINE"]["network_disabled"] and module["OFFLINE"]["headers_paused"])

    def test_only_reviewed_rules_and_optional_index_guide(self):
        root = self.headers.parent / "example-checkout"
        names = [f"examples/table-{kind}-{name}.json" for kind, names in (
                 ("state", module["STATE_EXAMPLES"]), ("match", module["MATCH_EXAMPLES"])) for name in names]
        self.assertEqual(len(set(names)), 22)
        for name in ["LICENSE", "THIRD-PARTY-NOTICES.txt", "GO-LICENSE.txt", "COMPATIBILITY.json",
                     "docs/TABLE-FORMULAS.md", "docs/examples/bitcoin-fields.table.json",
                     "docs/examples/block-rewards.table.json", module["GUIDE"], *names]:
            (root / name).parent.mkdir(parents=True, exist_ok=True)
            copyfile(module["ROOT"] / name, root / name)
        for extra in ("table-match-local.json", "table-state-private.json", "settings.json"):
            (root / "examples" / extra).write_text("private demo", encoding="utf-8")
        doc = root / "docs" / "TABLE-INDEXING.md"
        with patch.dict(package.__globals__, ROOT=root):
            self.build()
            with zipfile.ZipFile(self.archive) as z:
                self.assertNotIn("Table/TABLE-INDEXING.md", z.namelist())
                for name in [module["GUIDE"], *names]:
                    self.assertEqual(z.read("Table/" + name), (root / name).read_bytes())
                self.assertFalse(any(b"private demo" in z.read(n) for n in z.namelist()))
            doc.write_text("Offline test instructions", encoding="utf-8")
            self.archive = self.archive.with_name("Index.zip")
            self.build()
            with zipfile.ZipFile(self.archive) as z:
                self.assertEqual(z.read("Index/TABLE-INDEXING.md"), doc.read_bytes())
            (root / names[0]).write_text('{"format":"gateway.table-state/1"}', encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "Mismatched"):
                self.build(verify=True)
            (root / names[0]).write_text('{"format":"private"}', encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "Wrong example format"):
                self.build(verify=True)

    def test_tampered_sample_even_with_recomputed_crc(self):
        self.build()
        with zipfile.ZipFile(self.archive) as z:
            members = [(entry, z.read(entry)) for entry in z.infolist()]
        with zipfile.ZipFile(self.archive, "w") as z:
            for entry, data in members:
                if entry.filename.endswith(self.samples[1].name):
                    data = data[:-1] + bytes([data[-1] ^ 1])
                z.writestr(entry, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=2)
        with zipfile.ZipFile(self.archive) as z:
            self.assertIsNone(z.testzip())
        with self.assertRaisesRegex(ValueError, "Mismatched ZIP member"):
            self.build(verify=True)

    def test_changed_fixture_and_appended_data(self):
        self.build()
        self.samples[1].write_bytes(self.blocks[0])
        with self.assertRaisesRegex(ValueError, "selected header"):
            self.build(verify=True)
        self.samples[1].write_bytes(self.blocks[1])
        with self.archive.open("ab") as stream:
            stream.write(b"private trailing bytes")
        with self.assertRaisesRegex(ValueError, "outside the ZIP members"):
            self.build(verify=True)

    def test_reproducibility_and_unsafe_folder_names(self):
        first = self.build()
        self.archive = self.archive.parent / "other" / "Table.zip"
        self.assertEqual(self.build()["sha256"], first["sha256"])
        for unsafe in ("AUX.zip", "com1.foo.zip", "test..zip", ".hidden.zip"):
            self.archive = self.archive.with_name(unsafe)
            with self.assertRaises(ValueError):
                self.build()

    def test_bad_header_chain_or_height(self):
        for heights in ((1, 1), (), (-1,), (2,)):
            with self.assertRaises(ValueError):
                self.build(heights)
        for data in (b"", self.data[:-1], self.data[80:], self.data[:80] * 2,
                     self.data[:-1] + bytes([self.data[-1] ^ 1])):
            self.headers.write_bytes(data)
            with self.assertRaises(ValueError):
                self.build()
        self.headers.write_bytes(self.data)
        self.headers.with_suffix(".bin.append-pending").touch()
        with self.assertRaisesRegex(ValueError, "pending"):
            self.build()
        self.assertFalse(self.archive.exists())

    def test_wrong_sample_or_damaged_body(self):
        self.samples[1].rename(self.samples[1].with_suffix(".wrong"))
        with self.assertRaises(ValueError):
            self.build()
        for raw in (self.blocks[0], self.blocks[1] + b"extra", self.blocks[1][:-1] + b"\xff"):
            self.samples[1].write_bytes(raw)
            with self.assertRaises(ValueError):
                self.build()
        self.assertFalse(self.archive.exists())

    def test_no_overwrite_and_recheck_archive(self):
        self.build()
        saved = self.archive.read_bytes()
        with self.assertRaises(FileExistsError):
            self.build()
        self.assertEqual(self.archive.read_bytes(), saved)
        self.client.write_bytes(self.client.read_bytes() + b"changed")
        with self.assertRaisesRegex(ValueError, "Mismatched"):
            self.build(verify=True)
        with zipfile.ZipFile(self.archive, "a") as z:
            z.writestr("unexpected", b"other")
        with self.assertRaisesRegex(ValueError, "Unexpected"):
            self.build(verify=True)


if __name__ == "__main__":
    unittest.main()
