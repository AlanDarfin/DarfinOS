import json
import subprocess
import unittest
from unittest import mock
import darfinos_indie as indie


class IndieTests(unittest.TestCase):
    def test_catalog(self):
        data=indie.catalog()
        self.assertEqual(len(data["groups"]),8)
        self.assertGreaterEqual(len(data["tools"]),60)
        self.assertEqual(len({x["id"] for x in data["tools"]}),len(data["tools"]))

    def test_termux_native(self):
        with mock.patch.object(indie,"installed",return_value=set()), mock.patch.object(indie,"available",return_value=True) as check:
            report=indie.plan(["atuin"],platform="termux",aur=True)
        check.assert_called_once_with("pkg","atuin")
        self.assertEqual(indie.commands(report),[["pkg","install","atuin"]])

    def test_unsupported_and_manual(self):
        with mock.patch.object(indie,"installed",return_value=set()), mock.patch.object(indie,"available") as check:
            for platform,ident in [("unsupported","atuin"),("arch","earlyoom")]:
                with self.assertRaises(ValueError): indie.commands(indie.plan([ident],platform=platform))
        check.assert_not_called()

    def test_no_aur_on_omarchy(self):
        with mock.patch.object(indie,"installed",return_value=set()), mock.patch.object(indie,"available",return_value=False) as check, mock.patch.object(indie.shutil,"which",return_value="/usr/bin/paru"):
            report=indie.plan(["television"],platform="omarchy",aur=True)
        self.assertEqual(report["items"][0]["status"],"unavailable")
        self.assertTrue(all(x.args[0]=="pacman" for x in check.call_args_list))

    def test_already_installed(self):
        with mock.patch.object(indie,"installed",return_value={"atuin"}), mock.patch.object(indie,"available") as check:
            self.assertEqual(indie.commands(indie.plan(["atuin"],platform="arch")),[])
        check.assert_not_called()

    def test_invalid_package(self):
        with self.assertRaises(ValueError):
            indie.commands({"distribution":"arch","aur_opt_in":False,"items":[{"status":"ready","manager":"pacman","package":"--noconfirm"}]})

    def test_timer_only_reports(self):
        result=indie.timer_plan("storage","weekly")
        self.assertIn("OnCalendar=weekly",result["timer"])
        self.assertNotIn("sudo",result["service"])
        with self.assertRaises(ValueError): indie.timer_plan("backup")

    def test_mcp_readonly(self):
        self.assertIsNone(indie.rpc({"jsonrpc":"2.0","method":"notifications/initialized"}))
        r=indie.rpc({"jsonrpc":"2.0","id":1,"method":"tools/list"})
        self.assertEqual(len(r["result"]["tools"]),9)
        self.assertTrue(all(t["annotations"]["readOnlyHint"] for t in r["result"]["tools"]))
        with mock.patch.object(indie,"plan",return_value={"items":[]}), mock.patch.object(indie,"install") as install:
            data=indie.mcp_call("darfinos_install_module",{"id":"atuin"})
        self.assertFalse(data["executed"])
        install.assert_not_called()

    def test_mcp_stdio(self):
        p=subprocess.run(["python3",str(indie.ROOT/"darfinos_indie.py"),"mcp"],input=json.dumps({"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}})+"\n",capture_output=True,text=True,timeout=10)
        self.assertEqual(p.returncode,0,p.stderr)
        self.assertEqual(json.loads(p.stdout)["result"]["serverInfo"]["name"],"DarfinOS Indie")
