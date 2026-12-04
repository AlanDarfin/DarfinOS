import sys
from pathlib import Path
import unittest
from unittest.mock import patch
sys.path.insert(0,str(Path(__file__).resolve().parents[1]))
import darfinos_profiles as p

def env(dist="arch",guest=False):
    return {"distribution":dist,"guest":guest,"init":"systemd","arch":"x86_64"}

class ProfileTests(unittest.TestCase):
    def test_profiles(self):
        with patch.object(p.suite,"environment",return_value=env()),patch("darfinos_go_catalog.local_packages",return_value=set()):
            rows=p.catalog("performance")["steps"]
            self.assertEqual({r["id"] for r in rows},set(p.PROFILES))
            self.assertTrue(all(not r["blocked"] for r in rows))
    def test_mobile(self):
        with patch.object(p.suite,"environment",return_value=env("termux")),patch("darfinos_go_catalog.local_packages",return_value=set()):
            rows=p.catalog("performance")["steps"]
            self.assertNotIn("gamemode",next(r for r in rows if r["id"]=="gaming")["packages"])
    def test_guest(self):
        with patch.object(p.suite,"environment",return_value=env(guest=True)):
            self.assertTrue(all(r["blocked"] for r in p.catalog("performance")["steps"]))
    def test_plan(self):
        with patch.object(p.suite,"environment",return_value=env("artix")),patch("darfinos_go_catalog.local_packages",return_value=set()),patch.object(p.suite,"inventory",return_value=({"htop":"world/htop","curl":"system/curl"},set())):
            report,cmds=p.plan("performance",["minimal"])
            self.assertEqual(cmds,[["sudo","pacman","-S","--needed","world/htop","system/curl"]])
            self.assertIn("ripgrep",report["packages"]["Indisponíveis"])
            with self.assertRaises(ValueError): p.plan("performance",["minimal","gaming"])
    def test_styles(self):
        with patch.object(p.suite,"environment",return_value=env("omarchy")):
            self.assertTrue(all(x["blocked"] for x in p.catalog("styles")["steps"] if x["id"]!="terminal"))
    def test_style_digest(self):
        with patch.object(p.control,"style_preview",return_value=({"x":(b"old",b"new")},"preview")):
            first=p.style_report("terminal")[2]
        with patch.object(p.control,"style_preview",return_value=({"x":(b"other",b"new")},"preview")):
            self.assertNotEqual(first,p.style_report("terminal")[2])

    def test_energy_command(self):
        from types import SimpleNamespace
        with patch.object(p.suite,"environment",return_value=env()),patch.object(p.os,"geteuid",return_value=1000),patch.object(p.shutil,"which",return_value="/usr/bin/powerprofilesctl"),patch.object(p.suite,"query",return_value=SimpleNamespace(returncode=0,stdout="* balanced:\n  power-saver:\n")):
            self.assertEqual(p.energy_command("power-saver",["sleep","10"]),["powerprofilesctl","launch","--profile","power-saver","--","sleep","10"])
            with self.assertRaises(ValueError): p.energy_command("performance",["sleep","10"])

    def test_user_style_apply_and_restore(self):
        import tempfile
        import os
        import darfinos_go_catalog as c
        with tempfile.TemporaryDirectory() as tmp, patch.dict(os.environ, {"HOME":tmp}), patch.object(p.suite,"environment",return_value=env()), patch.object(os,"geteuid",return_value=1000):
            report,_=c.plan("styles",["terminal"])
            with self.assertRaises(ValueError): c.apply_user_plan("styles",["terminal"],"invalid")
            self.assertFalse(p.control.style_history())
            result=c.apply_user_plan("styles",["terminal"],report["token"])
            self.assertIn("Perfil aplicado",result)
            run=p.control.style_history()[0]
            undo,_=c.plan("style-undo",[run])
            with self.assertRaises(ValueError): c.apply_user_plan("style-undo",[run],"invalid")
            self.assertIn("restaurado",c.apply_user_plan("style-undo",[run],undo["token"]))
            with self.assertRaises(ValueError): c.apply_user_plan("performance",["gaming"],"anything")
