import sys
from pathlib import Path
import unittest
from unittest.mock import patch
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import darfinos_go_bridge as bridge

class GoBridgeTests(unittest.TestCase):
    def test_catalog(self):
        rows = bridge.catalog()
        self.assertEqual(rows["schema"], 1)
        self.assertTrue(rows["steps"])
        self.assertEqual(len(rows["steps"]), len({s["id"] for s in rows["steps"]}))

    def test_plan(self):
        steps = bridge.legacy.parse_script(bridge.SCRIPT)
        with patch.object(bridge.legacy, "distribution_compatibility", return_value=("arch", {}, {})):
            selected = steps[0].name
            plan, command = bridge.plan([selected])
            self.assertIn(selected, plan["steps"])
            self.assertEqual(command[2], "--only")
            self.assertNotIn("-y", command)
            self.assertEqual(plan["token"], bridge.plan([selected])[0]["token"])
            with self.assertRaises(ValueError):
                bridge.plan(["missing-id"])
            with self.assertRaises(ValueError):
                bridge.plan([])

    def test_apply_route_is_closed_without_legacy_curses(self):
        with patch.object(bridge.legacy, "stream_install_v4") as stream, \
             patch.object(bridge.legacy, "prepare_run") as prepare, \
             patch("sys.stderr"):
            with self.assertRaises(SystemExit) as rejected:
                bridge.main(["apply", "base", "--token", "x"])
        self.assertEqual(rejected.exception.code, 2)
        stream.assert_not_called()
        prepare.assert_not_called()

    def test_blocked(self):
        with patch.object(bridge.legacy, "distribution_compatibility", return_value=("arch", {"base": "blocked"}, {})):
            with self.assertRaises(ValueError):
                bridge.plan(["base"])

    def test_all_declared_presets_and_labs_visible(self):
        with patch.object(bridge.legacy, "distribution_compatibility", return_value=("arch", {}, {})), patch.object(bridge.legacy, "module_checks", return_value={}):
            catalog = bridge.catalog()
            self.assertEqual(set(catalog["presetInfo"]), set(bridge.legacy.PRESETS) | {"manual"})
            self.assertTrue(catalog["presetInfo"]["termux"]["blocked"])
            self.assertNotIn("termux", catalog["presets"])
            labs = bridge.labs_view()["steps"]
            self.assertEqual({x["id"] for x in labs}, {x["id"] for x in bridge.legacy.labs_catalog(bridge.SCRIPT)})
