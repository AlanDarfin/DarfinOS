import unittest
from unittest import mock
import darfinos_indie as core
import indie_tweaks as tweaks

class IndieTweakTests(unittest.TestCase):
    def test_bbr_preserves_cachyos(self):
        with mock.patch.object(core,"query") as query:
            with self.assertRaises(ValueError): tweaks.guard("bbr","bbr","cachyos")
        query.assert_not_called()

    def test_bbr_checks_kernel(self):
        result=mock.Mock(returncode=0,stdout="reno cubic\n")
        with mock.patch.object(core,"query",return_value=result):
            with self.assertRaises(ValueError): tweaks.guard("bbr","bbr","arch")

    def test_power_conflict(self):
        result=mock.Mock(returncode=0,stdout="active\n")
        with mock.patch.object(core,"query",return_value=result):
            with self.assertRaises(ValueError): tweaks.guard("power-profiles","balanced","arch")

    def test_preview_never_writes_or_runs(self):
        with mock.patch.object(tweaks,"plan",return_value={"before":"cubic","after":"bbr"}), mock.patch.object(tweaks,"save_journal") as write, mock.patch.object(tweaks.subprocess,"run") as run:
            self.assertEqual(tweaks.apply("bbr","bbr",False),0)
        write.assert_not_called()
        run.assert_not_called()

    def test_rollback_refuses_external_changes(self):
        with mock.patch.object(tweaks,"read_journal",return_value={"distribution":"arch","before":"cubic","after":"bbr"}), mock.patch.object(core,"distro",return_value="arch"), mock.patch.object(tweaks,"read_current",return_value="reno"):
            with self.assertRaisesRegex(ValueError,"externamente"): tweaks.rollback("bbr",True)

    def test_no_arbitrary_sysctl(self):
        with self.assertRaises(ValueError): tweaks.command("bbr","net.ipv4.ip_forward=1")

    def test_all_tweaks_have_inspection(self):
        self.assertEqual(set(tweaks.INSPECT),{x["id"] for x in core.filtered("Tweaks")})
