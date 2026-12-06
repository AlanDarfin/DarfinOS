import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

import darfinos_control as control
import darfinos_go_bridge as bridge
import darfinos_go_catalog as catalog
import darfinos_indie as indie
import darfinos_profiles as performance
import darfinos_recommended as recommended


class RoadmapTests(unittest.TestCase):
    def test_named_profile_review_recomputes_and_omits_authorization(self):
        st = bridge.state()
        st.distribution = "arch"
        st.blocked = {}
        st.warnings = {}
        with patch.object(bridge, "state", return_value=st), patch.object(
            bridge, "plan", return_value=({"steps": ["base"], "added": [], "warnings": {},
                                         "packages": {"base": ["base (pacman)"]}, "token": "private",
                                         "commands": ["example"]}, [])
        ) as planner:
            review = bridge.portable_preview("retro")
        self.assertIn("lab_chicago95", planner.call_args.args[0])
        self.assertNotIn("token", review)
        self.assertNotIn("commands", review)
        self.assertEqual(review["distribution"], "arch")
        st.distribution = "termux"
        with patch.object(bridge, "state", return_value=st):
            with self.assertRaises(ValueError):
                bridge.portable_preview("full")

    def test_explain_recommendations_without_crossing_guest_boundary(self):
        f = {"env": {"distribution":"arch", "guest":False, "init":"systemd", "arch":"x86_64"},
             "local":set(), "remotes":"", "zram":False, "zswap":"N", "ram_kib":"0",
             "swappiness":"60", "sched_ext":"", "disks":[], "battery":True, "multilib":None}
        rows = {row["id"]:row for row in recommended.entries(f)}
        self.assertIn("Bateria detectada", rows["laptop-tools"]["detected"])
        self.assertIn("AUR fora", rows["writing-tools"]["source"])
        self.assertIn("Flatpak:", rows["flathub"]["source"])
        f["env"]["guest"] = True
        self.assertEqual([x["id"] for x in recommended.entries(f)], ["host-policy"])

    def test_performance_status_respects_guest(self):
        with patch("darfinos_recommended.facts", return_value={"env":{"distribution":"arch","guest":True}}):
            self.assertFalse(performance.performance_status()["temporary_profile"])

    def test_restore_one_file_keeps_others_and_refuses_drift(self):
        with TemporaryDirectory() as temp:
            home = Path(temp)
            name = ".config/starship.toml"
            other = ".config/fish/conf.d/90-darfinos.fish"
            for path in (name, other):
                (home/path).parent.mkdir(parents=True, exist_ok=True)
                (home/path).write_bytes(b"before\n")
            result = control.style_apply("terminal", {name:(b"before\n",b"after\n"),
                other:(b"before\n",b"other\n")}, [name,other], home)
            run = result.split("Desfazer: ")[1].splitlines()[0]
            self.assertIn("-after", control.style_undo(run, home=home, only=name))
            with patch.object(control, "home_dir", return_value=home), patch("darfinos_suite.environment",
                    return_value={"distribution":"arch","guest":False}):
                self.assertEqual(catalog.undo_files(run),[other,name])
                self.assertFalse(catalog.undo_file_plan([run+":1"])[0]["denied"])
            control.style_undo(run, True, home, only=name)
            self.assertEqual((home/name).read_bytes(), b"before\n")
            self.assertEqual((home/other).read_bytes(), b"other\n")
            (home/name).write_bytes(b"local edit\n")
            self.assertIn("mantido", control.style_undo(run, True, home, only=name))
            with self.assertRaises(ValueError):
                control.style_undo(run, True, home, only=".config/fastfetch/logo.png")

    def test_new_tools_are_optional_and_do_not_bootstrap_shell_genie(self):
        items = {x["id"]:x for x in indie.catalog()["tools"]}
        self.assertEqual(items["shell-genie"]["mode"], "guide")
        self.assertEqual(items["shell-genie"]["arch"], [])
        self.assertEqual(items["trippy"]["termux"], [])
        self.assertEqual(items["lnav"]["termux"], ["lnav"])
        self.assertFalse(any(items[x]["aur"] for x in ("lnav","jless","gitui","trippy")))
