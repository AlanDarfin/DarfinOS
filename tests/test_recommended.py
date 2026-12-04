import sys
from pathlib import Path
import unittest
from unittest.mock import patch
sys.path.insert(0,str(Path(__file__).resolve().parents[1]))
import darfinos_recommended as r

def fact(dist="arch",guest=False):
    return {"env":{"distribution":dist,"guest":guest,"init":"systemd","arch":"x86_64"},"local":set(),"remotes":"","zram":False,"zswap":"N","ram_kib":"8192","swappiness":"60","disks":[],"battery":False,"sched_ext":"","multilib":""}

class RecommendationsTests(unittest.TestCase):
    def test_arch(self):
        rows={x["id"]:x for x in r.entries(fact())}
        self.assertFalse(rows["flathub"]["blocked"])
        self.assertTrue(rows["multilib"]["blocked"])
        self.assertIn("zram-tools",rows)
    def test_cachy(self):
        self.assertNotIn("zram-tools",{x["id"] for x in r.entries(fact("cachyos"))})
    def test_guest(self):
        self.assertTrue(all(x["blocked"] for x in r.entries(fact(guest=True))))
    def test_termux(self):
        self.assertNotIn("flathub",{x["id"] for x in r.entries(fact("termux"))})
    def test_plan(self):
        with patch.object(r,"facts",return_value=fact()),patch.object(r.suite,"inventory",return_value=({"flatpak":"flatpak"},set())):
            report,cmds=r.plan(["flathub"])
            self.assertEqual(cmds[0],["sudo","pacman","-S","--needed","flatpak"])
            self.assertEqual(cmds[1][0:4],["flatpak","remote-add","--user","--if-not-exists"])
            self.assertEqual(report["token"],r.plan(["flathub"])[0]["token"])
            with self.assertRaises(ValueError): r.plan(["multilib"])

    def test_multilib_edit(self):
        raw=b"[options]\nColor\n#[multilib]\n#Include = /etc/pacman.d/mirrorlist\n"
        self.assertEqual(r.multilib_edit(raw),b"[options]\nColor\n[multilib]\nInclude = /etc/pacman.d/mirrorlist\n")
        with self.assertRaises(ValueError): r.multilib_edit(b"#[multilib]\n#Include = /custom\n")
    def test_multilib_review(self):
        f=fact();f["multilib_digest"]="a"*64
        with patch.object(r,"facts",return_value=f):
            report,cmds=r.plan(["multilib"])
            self.assertIn("sudo pacman -Syu",report["commands"])
            self.assertEqual(cmds[0][-1],"a"*64)
            with self.assertRaises(ValueError): r.plan(["multilib","flathub"])
