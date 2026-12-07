"""Exercise user-facing recipe boundaries without importing retired readers."""
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

import alchemy
import node_worker
from recipe_api import RecipeAPI


RETIRED = (
    "inputs", "outputs", "creation_status", "derive_address", "assign_ranges first first last",
    "remove_spent", "movements", "ledger utxo", "ledger satline", "track prevouts",
    "track inscriptions", "track brc20_events", "track brc20_balances", "resolve omni",
    "resolve references", "resolve stamps", "resolve counterparty", "resolve runes",
    "mark " + "ab"*32 + " 0 0 * blue", "propagate", "number_positions e30",
    "link_claims e30", "commit by district " + "ff"*32,
)


class RawRecipeBoundary(unittest.TestCase):
    def setUp(self):
        profile = tempfile.TemporaryDirectory()
        self.addCleanup(profile.cleanup)
        self.api = RecipeAPI(profile.name)

    def test_specialised_steps_fail_before_block_or_checkpoint_reads(self):
        self.assertEqual({step.split()[0] for step in RETIRED}, alchemy.RETIRED_STEPS)
        with patch("sources.load_height", side_effect=AssertionError("unexpected block read")), \
             patch("node_worker.write_frame", side_effect=AssertionError("unexpected worker I/O")):
            for step in RETIRED:
                text = f"blocks\nstate from 0\ningredient decoded_tx\n{step}\ncollect result"
                body = dict(recipe=text, source=dict(mode="single", height=0))
                error = f"Line 4: Retired Alchemy step '{step.split()[0]}'"
                for path in ("/api/validate", "/api/run", "/internal/track/plan",
                             "/internal/track/saved", "/internal/track/collection"):
                    with self.subTest(step=step, path=path), self.assertRaisesRegex(ValueError, error):
                        if path.startswith("/api/"):
                            self.api.handle("POST", path, body)
                        else:
                            node_worker.track_operation(self.api, path, body)
        self.assertFalse(self.api.results)

    def test_retired_producer_cannot_be_used_even_for_an_empty_block(self):
        revision = "a"*64
        body = dict(recipe=f"blocks\nsource a {revision} balances text tx\ningredient saved_tx_text\ncollect visible",
                    producer="blocks\nstate from 0\ningredient decoded_tx\ntrack brc20_balances\ncollect balances",
                    height=0, block_hash=revision, source_id="a", source_revision=revision,
                    bottle="balances", ingredient="saved_tx_text", rows=[], transactions=[])
        for path in ("/internal/track/plan", "/internal/track/collection"):
            with self.subTest(path=path), self.assertRaisesRegex(ValueError, "Retired Alchemy step 'track'"):
                node_worker.track_operation(self.api, path, body)

    def test_bitcoin_vectors_and_user_names_are_not_retired(self):
        for key in ("inputs", "outputs"):
            result = self.api.engine.run(f"blocks\ntransactions\n{key}", dict(mode="single",height=1))
            self.assertEqual(len(result.rows), 1)
        result = self.api.engine.run("blocks\ningredient value_sats\ncollect ledger\n"
                                     "branch ledger\nsum by tx\ncollect track",
                                     dict(mode="single", height=1))
        self.assertEqual([r["bottle"] for r in result.rows], ["ledger", "track"])
        self.assertEqual([r["value"] for r in result.rows], [5000000000, 5000000000])

    def test_worker_has_no_runtime_dependency_on_reference_readers(self):
        # Discovery can import historical vectors in this process. Start clean.
        script = """
import sys
import node_worker
retired = {'alchemy_ledger', 'alchemy_positions', 'alchemy_ord', 'alchemy_colour',
           'alchemy_address', 'alchemy_protocols', 'alchemy_brc20'}
assert not retired.intersection(sys.modules)
assert not any(n.startswith('legacy_reference') for n in sys.modules)
"""
        subprocess.run([sys.executable, "-c", script], cwd=Path(__file__).parent, check=True)
