import json
import subprocess
import tempfile
from pathlib import Path
import indie_extras as extras
import unittest
from unittest import mock
import darfinos_indie as indie


class IndieTests(unittest.TestCase):
    def test_catalog(self):
        data=indie.catalog()
        self.assertEqual(len(data["groups"]),9)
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
        self.assertIn("--scheduled",indie.timer_plan("backup")["service"])
        with self.assertRaises(ValueError): indie.timer_plan("../bad")

    def test_mcp_readonly(self):
        self.assertIsNone(indie.rpc({"jsonrpc":"2.0","method":"notifications/initialized"}))
        r=indie.rpc({"jsonrpc":"2.0","id":1,"method":"tools/list"})
        self.assertEqual(len(r["result"]["tools"]),10)
        self.assertTrue(all(t["annotations"]["readOnlyHint"] for t in r["result"]["tools"]))
        with mock.patch.object(indie,"plan",return_value={"items":[]}), mock.patch.object(indie,"install") as install:
            data=indie.mcp_call("darfinos_install_module",{"id":"atuin"})
        self.assertFalse(data["executed"])
        install.assert_not_called()

    def test_mcp_stdio(self):
        p=subprocess.run(["python3",str(indie.ROOT/"darfinos_indie.py"),"mcp"],input=json.dumps({"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}})+"\n",capture_output=True,text=True,timeout=10)
        self.assertEqual(p.returncode,0,p.stderr)
        self.assertEqual(json.loads(p.stdout)["result"]["serverInfo"]["name"],"DarfinOS Indie")

    def test_palettes(self):
        for name in extras.PALETTES:
            preview=extras.theme_preview(name)
            self.assertEqual(set(preview["files"]),{"starship.toml","fish-colors.fish","colors.properties"})
            self.assertIn("background=",preview["files"]["colors.properties"])
        with self.assertRaises(ValueError): extras.theme_preview("../bad")

    def test_foreign_files_and_symlinks(self):
        with tempfile.TemporaryDirectory() as tmp:
            path=Path(tmp)/"unit"
            path.write_text("foreign")
            with self.assertRaises(ValueError): extras.write_managed(path,"new",extras.MARKER)
            link=Path(tmp)/"link"
            link.symlink_to(path)
            with self.assertRaises(ValueError): extras.write_managed(link,"new",extras.MARKER)
            self.assertEqual(path.read_text(),"foreign")

    def test_schedule_preview_does_not_write_or_activate(self):
        with mock.patch.object(indie,"safe_dir") as mkdir, mock.patch.object(extras.subprocess,"run") as run:
            self.assertEqual(extras.schedule("storage","weekly",False),0)
        mkdir.assert_not_called()
        run.assert_not_called()

    def test_diagnostics_block_termux(self):
        with mock.patch.object(indie,"distro",return_value="termux"), mock.patch.object(indie,"query") as query:
            with self.assertRaises(ValueError): extras.diagnose("services")
        query.assert_not_called()

    def test_lsfg_installs_gui_dependencies(self):
        with mock.patch.object(indie,"installed",return_value=set()), mock.patch.object(indie,"available",return_value=True):
            report=indie.plan(["lsfg-vk"],platform="arch")
        self.assertEqual(indie.commands(report),[["sudo","pacman","-S","--needed","qt6-base","qt6-declarative","lsfg-vk"]])

    def test_lsfg_installed_aur_without_optin_still_gets_gui(self):
        with mock.patch.object(indie,"installed",return_value={"lsfg-vk-bin","qt6-base"}), mock.patch.object(indie,"available",return_value=True):
            report=indie.plan(["lsfg-vk"],platform="arch")
        self.assertEqual(report["items"][0]["status"],"installed")
        self.assertEqual(indie.commands(report),[["sudo","pacman","-S","--needed","qt6-declarative"]])

    def test_lsfg_never_termux(self):
        with mock.patch.object(indie,"installed",return_value=set()), mock.patch.object(indie,"available") as check:
            report=indie.plan(["lsfg-vk"],platform="termux")
        self.assertEqual(report["items"][0]["status"],"blocked")
        check.assert_not_called()

    def test_theme_fast_path_does_not_parse_catalog(self):
        import indie_workflow as workflow
        with mock.patch.object(indie,"catalog") as catalog, mock.patch.object(workflow,"theme_fish",return_value=0) as theme:
            self.assertEqual(indie.main(["theme-fish"]),0)
        catalog.assert_not_called()
        theme.assert_called_once_with()

    def test_mcp_gaming_health_only_calls_diagnostic(self):
        import indie_workflow as workflow
        with mock.patch.object(workflow,"gaming_health",return_value={"gui":False}) as check, mock.patch.object(indie,"install") as install:
            self.assertEqual(indie.mcp_call("darfinos_gaming_health",{}),{"gui":False})
        check.assert_called_once_with()
        install.assert_not_called()
