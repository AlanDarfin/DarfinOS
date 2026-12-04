import sys
from pathlib import Path
import unittest
from unittest.mock import patch
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import darfinos_go_catalog as c

class CatalogTests(unittest.TestCase):
    def test_indie_catalog(self):
        with patch.object(c.indie, "distro", return_value="arch"), patch.object(c, "local_packages", return_value={"atuin"}):
            rows = c.catalog("indie")["steps"]
            self.assertGreaterEqual(len(rows), 80)
            self.assertEqual(next(x for x in rows if x["id"]=="atuin")["status"], "installed")
    def test_unknown_inventory(self):
        with patch.object(c.indie, "distro", return_value="arch"), patch.object(c, "local_packages", return_value=None):
            self.assertEqual(next(x for x in c.catalog("indie")["steps"] if x["id"]=="atuin")["status"], "unknown")
    def test_omarchy_desktop(self):
        with patch.object(c.suite, "environment", return_value={"distribution":"omarchy","guest":False,"init":"systemd"}), patch.object(c, "local_packages", return_value=set()):
            self.assertTrue(all(x["blocked"] for x in c.catalog("desktop")["steps"]))
    def test_plan_token(self):
        report={"environment":{"distribution":"arch"},"profiles":["plasma"],"targets":["plasma-meta"],"installed":[],"missing":[],"note":"preview"}
        with patch.object(c.suite,"package_plan",return_value=report):
            first, cmds=c.plan("desktop",["plasma"])
            self.assertEqual(cmds,[["sudo","pacman","-S","--needed","plasma-meta"]])
            self.assertEqual(first["token"],c.plan("desktop",["plasma"])[0]["token"])
            report["missing"]=["konsole"]
            second,cmds=c.plan("desktop",["plasma"])
            self.assertNotEqual(first["token"],second["token"])
            self.assertTrue(second["denied"])
            self.assertEqual(cmds,[])
    def test_duplicate(self):
        with self.assertRaises(ValueError):
            c.plan("indie",["atuin","atuin"])
