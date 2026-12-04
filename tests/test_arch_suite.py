import unittest
from unittest import mock
import darfinos_suite as suite

class SuiteTests(unittest.TestCase):
    def env(self,dist="arch",init="systemd",guest=False):
        return {"distribution":dist,"init":init,"arch":"aarch64","guest":guest}

    def test_arch_proot_arm_hash(self):
        p=suite.proot_install_plan("aarch64",True)
        self.assertEqual(p["arch"],"aarch64")
        self.assertEqual(len(p["sha256"]),64)
        self.assertIn("archlinux-aarch64",p["url"])
        self.assertEqual(suite.proot_install_plan("armv7l",False)["command"],["proot-distro","install","archlinux"])

    def test_native_profiles(self):
        p=suite.package_plan("mobile",["proot"],self.env("termux","android"),({"proot":"proot","proot-distro":"proot-distro"},set()))
        self.assertEqual(p["targets"],["proot","proot-distro"])
        self.assertEqual(p["missing"],[])
        with self.assertRaises(ValueError): suite.package_plan("desktop",["xfce"],self.env("termux","android"),({},set()))

    def test_artix_native_repositories(self):
        result=mock.Mock(returncode=0,stdout="world xfce4-session 1\nextra gnome-shell 1\nsystem dbus 1\n")
        installed=mock.Mock(returncode=0,stdout="dbus\n")
        with mock.patch.object(suite,"query",side_effect=[result,installed]):
            available,local=suite.inventory(self.env("artix","openrc"))
        self.assertEqual(available,{"xfce4-session":"world/xfce4-session","dbus":"system/dbus"})
        self.assertEqual(local,{"dbus"})

    def test_init_adapters(self):
        for init,cmd in (("openrc","rc-service"),("runit","sv"),("s6","s6-rc"),("dinit","dinitctl")):
            self.assertEqual(suite.init_commands(init,"sshd")["status"][0],cmd)
        with self.assertRaises(ValueError): suite.init_commands("unknown","sshd")

    def test_guest_no_host_profiles(self):
        with self.assertRaises(ValueError): suite.package_plan("setup",["kernel-linux"],self.env(guest=True),({},set()))
        with self.assertRaises(ValueError): suite.package_plan("desktop",["xfce"],self.env("omarchy"),({},set()))

    def test_no_automatic_apply(self):
        with mock.patch.object(suite,"package_plan",return_value={"missing":[],"targets":["xfce4"]}),mock.patch.object(suite,"run") as run:
            self.assertEqual(suite.install_profiles("desktop",["xfce"],False),0)
        run.assert_not_called()

    def test_all_profiles_have_names(self):
        self.assertGreaterEqual(len(suite.profiles("desktop")),20)
        self.assertGreaterEqual(len(suite.profiles("setup")),20)
        self.assertGreaterEqual(len(suite.profiles("mobile")),8)

    def test_mobile_keys_preserve_other_settings(self):
        text="# user\nterminal-margin-horizontal=5\nextra-keys = [['ESC']]\n"
        new=suite.merge_mobile_keys(text)
        self.assertIn("terminal-margin-horizontal=5",new)
        self.assertEqual(new.count("extra-keys ="),1)
        self.assertEqual(suite.merge_mobile_keys(new),new)
        with self.assertRaises(ValueError): suite.merge_mobile_keys("extra-keys = [\\\n['ESC']]\n")

    def test_settings_block_artix_guest_and_omarchy(self):
        for env in (self.env("artix","openrc"),self.env("arch","none",True),self.env("omarchy")):
            with self.assertRaises(ValueError): suite.settings_plan("hostname","test",env)
        with self.assertRaises(ValueError): suite.settings_plan("hostname","bad;name",self.env())

    def test_settings_preview_no_mutation(self):
        with mock.patch.object(suite,"settings_plan",return_value={"command":["sudo","hostnamectl","set-hostname","new"]}),mock.patch.object(suite,"run") as run:
            self.assertEqual(suite.settings_apply("hostname","new",False),0)
        run.assert_not_called()

    def test_service_action_blocks_network_and_login(self):
        for service in ("networkmanager","sddm","gdm","lightdm"):
            with self.assertRaises(ValueError): suite.service_action_plan(service,"stop",self.env("artix","openrc"))

    def test_native_openrc_and_s6(self):
        with mock.patch.object(suite,"query",return_value=mock.Mock(returncode=0,stdout="sshd\n")):
            self.assertEqual(suite.service_action_plan("sshd","start",self.env("artix","openrc"))["command"],["sudo","rc-service","sshd","start"])
            self.assertEqual(suite.service_action_plan("sshd","stop",self.env("artix","s6"))["command"],["sudo","s6-rc","-d","change","sshd"])

    def test_comment_continuation_preserved(self):
        old="# extra-keys = [\\\n#   ['ESC']]\n"
        self.assertTrue(suite.merge_mobile_keys(old).startswith(old))
