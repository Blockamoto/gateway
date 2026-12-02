from tempfile import TemporaryDirectory
import unittest

from engine import Engine, MAX_STATE_UINT
from recipe_api import RecipeAPI


class StatefulTests(unittest.TestCase):
    def setUp(self):
        profile = TemporaryDirectory()
        self.addCleanup(profile.cleanup)
        self.engine = Engine(profile.name)
        self.single = {"mode":"single", "height":0}
        self.both = {"mode":"range", "start":0, "end":1}
        self.recipe = "blocks\nstate from 0\ntransactions\noutputs\n"

    def test_tutorial_preview_and_individual_transitions_agree(self):
        _, content, _ = RecipeAPI(self.engine.profile).handle("GET","/api/tutorials",{})
        tutorial = next(row for row in content["tutorials"] if row["group"] == "Stateful indexes")
        recipe = tutorial["recipe"]
        result = self.engine.run(recipe, tutorial["source"])
        first = self.engine.run(recipe, self.single)
        second = self.engine.run(recipe, {"mode":"single","height":1}, prior_state=first.payload["state"])
        self.assertEqual(result.rows, first.rows + second.rows)
        self.assertEqual(result.rows[0], tutorial["expect"]["first"])
        self.assertEqual(second.rows, [{"before_block":5000000000,"total_sats":10000000000,"value_sats":5000000000}])
        self.assertEqual(result.payload["state"], {"total_sats":10000000000})
        self.assertEqual(second.payload["state"], result.payload["state"])
        self.assertEqual(result.metrics["blocks_decoded"], 2)
        self.assertEqual(first.payload["state"], {"total_sats":5000000000})
        self.assertEqual(self.engine.producers(), [])

    def test_snapshot_read_last_write_and_empty_carry(self):
        recipe = self.recipe+"accumulate 1 as count\nremember value_sats as last\nprevious last as old\nprevious count as old_count\nselect count old old_count"
        self.assertEqual(self.engine.run(recipe,self.both).rows, [
            {"count":1,"old":0,"old_count":0}, {"count":2,"old":5000000000,"old_count":1}])
        empty = self.recipe+"where value_sats 0\naccumulate 1 as count\nremember value_sats as last\nselect count"
        state = {"count":4,"last":22}
        result = self.engine.run(empty,{"mode":"single","height":1},prior_state=state)
        self.assertEqual(result.rows, [])
        self.assertEqual(result.payload["state"], state)

    def test_scope_types_bounds_and_writer_validation(self):
        recipe = self.recipe+"accumulate 1 as count"
        fresh = self.engine.run(recipe.replace("state from 0","state from 1"), {"mode":"single","height":1})
        self.assertEqual(fresh.payload["state"], {"count":1})
        for source in ({"mode":"single","height":1}, {"mode":"paste","hex":"00"},
                       {"mode":"list","heights":[0,2]}):
            with self.subTest(source=source), self.assertRaises(ValueError):
                self.engine.run(recipe, source)
        for bad in ("blocks\naccumulate 1 as count", "blocks\nstate from 0", "blocks\nstate from -1\naccumulate 1 as count",
                    self.recipe+"accumulate script_pubkey as sum", self.recipe+"previous missing as old\naccumulate 1 as count",
                    self.recipe+"remember value_sats as value\naccumulate 1 as value",
                    self.recipe+"\n".join(f"remember value_sats as slot{i}" for i in range(17))):
            with self.subTest(recipe=bad), self.assertRaises(ValueError):
                self.engine.plan(bad,self.single)
        for state in ({"count":True}, {}, {"count":-1}, {"count":MAX_STATE_UINT+1}, {"count":MAX_STATE_UINT}):
            with self.subTest(state=state), self.assertRaises(ValueError):
                self.engine.run(recipe,{"mode":"single","height":1},prior_state=state)


if __name__ == "__main__":
    unittest.main()
