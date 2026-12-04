import unittest
from pathlib import Path
from unittest import mock
import indie_workflow as flow
import darfinos_indie as core

class IndieWorkflowTests(unittest.TestCase):
    def test_desktop_entry(self):
        data=flow.desktop_entry("/usr/bin/python3","/home/u/a b/darfinos_indie.py")
        self.assertIn('Exec="/usr/bin/python3" "/home/u/a b/darfinos_indie.py" hub',data)
        self.assertIn("Terminal=true",data)
        self.assertIn("[Desktop Action LosslessScaling]",data)
        self.assertIn("launch lsfg-vk --apply",data)
        self.assertIn("gaming-console",data)
        with self.assertRaises(ValueError): flow.desktop_entry("/bin/python","x\nExec=bad")

    def test_game_blocks_system_services(self):
        with mock.patch.object(core,"distro",return_value="arch"):
            with self.assertRaises(ValueError): flow.game_plan(["NetworkManager.service"],["game"])

    def test_game_preview_never_stops(self):
        result=mock.Mock(returncode=0,stdout="active\n")
        with mock.patch.object(core,"distro",return_value="arch"), mock.patch.object(flow.os,"geteuid",return_value=1000), mock.patch.object(flow,"service",return_value=result) as service:
            self.assertEqual(flow.game_run(["syncthing.service"],["game"],False),0)
        service.assert_called_once_with("syncthing.service","is-active")

    def test_game_restore_pending(self):
        with mock.patch.object(flow,"service",return_value=mock.Mock(returncode=0)) as service, mock.patch.object(flow,"save_state") as save:
            self.assertEqual(flow.restore_game(Path("journal"),["syncthing.service"]),[])
        service.assert_called_once_with("syncthing.service","start")
        save.assert_called_once_with(Path("journal"),{"pending":[]})

    def test_day_and_night(self):
        selection={"current":{"day":"monochrome","night":"midnight"}}
        with mock.patch.object(flow,"state",return_value=Path("theme.json")), mock.patch.object(flow,"read_state",return_value=selection):
            self.assertEqual(flow.current_theme(12)["name"],"monochrome")
            self.assertEqual(flow.current_theme(23)["name"],"midnight")

    def test_launch_fixed(self):
        with mock.patch.object(core,"distro",return_value="arch"), mock.patch.object(flow.shutil,"which",return_value="/usr/bin/glow"):
            self.assertEqual(flow.launch_plan("glow"),["/usr/bin/glow"])
            with self.assertRaises(ValueError): flow.launch_plan("sh -c evil")

    def test_native_index_batch(self):
        result=mock.Mock(returncode=0,stdout="extra atuin 1.0\n")
        with mock.patch.object(core,"distro",return_value="arch"), mock.patch.object(core,"installed",return_value=set()), mock.patch.object(core,"query",return_value=result) as query:
            report=flow.compatibility("Terminal")
        query.assert_called_once_with(["pacman","-Sl"],30)
        self.assertEqual(next(x for x in report["items"] if x["id"]=="atuin")["status"],"candidate")

    def test_dotfiles_preview_does_not_run_git_mutation(self):
        with mock.patch.object(flow,"sync_plan",return_value={"command":["git","push"]}), mock.patch.object(flow.subprocess,"run") as run:
            self.assertEqual(flow.dotfiles_sync(Path.home(),"push",False),0)
        run.assert_not_called()

    def test_sync_blocks_dirty_tracked(self):
        with mock.patch.object(flow,"dotfiles_review",return_value={"clean_tracked":False}), mock.patch.object(core,"query") as query:
            with self.assertRaises(ValueError): flow.sync_plan(Path.home(),"pull")
        query.assert_not_called()

    def test_hook_preview_never_writes(self):
        with mock.patch.object(flow.extras,"runtime_snapshot",return_value=(Path("/tmp/runtime"),{})), mock.patch.object(core,"safe_dir") as mkdir:
            self.assertEqual(flow.theme_hook(True,False),0)
        mkdir.assert_not_called()

    def test_fish_quote_rejects_multiline(self):
        with self.assertRaises(ValueError): flow.fish_quote("a\nb")

    def test_gaming_health_is_inspection_only(self):
        result=mock.Mock(returncode=0,stdout="ok",stderr="")
        with mock.patch.object(core,"distro",return_value="arch"), mock.patch.object(flow.shutil,"which",return_value="/usr/bin/tool"), mock.patch.object(core,"query",return_value=result) as query:
            report=flow.gaming_health()
        self.assertTrue(report["gui"])
        self.assertEqual([x.args[0] for x in query.call_args_list],[["vulkaninfo","--summary"],["lsfg-vk-cli","healthcheck"],["lsfg-vk-cli","validate"]])
