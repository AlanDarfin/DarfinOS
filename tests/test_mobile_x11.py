import unittest
from unittest import mock
import darfinos_mobile as mobile
import darfinos_suite as suite

class X11Tests(unittest.TestCase):
    def test_prefers_socket_only(self):
        self.assertEqual(mobile.x11_flags("--isolated --shared-x11 --shared-tmp",True),["--isolated","--shared-x11"])
        self.assertEqual(mobile.x11_flags("--isolated --shared-tmp",True),["--isolated","--shared-tmp"])
        with self.assertRaises(ValueError): mobile.x11_flags("--shared-tmp",True)
        with self.assertRaises(ValueError): mobile.x11_flags("--isolated",True)

    def test_display_validation(self):
        for value in (0,10,"1",True):
            with self.assertRaises(ValueError): mobile.x11_display(value)

    def test_guest_install_preview(self):
        base=["proot-distro","login","--isolated","archlinux","--"]
        with mock.patch.object(mobile,"guest_login",return_value=base),mock.patch.object(suite,"run") as run,mock.patch.object(mobile,"guest_identity") as ident:
            self.assertEqual(mobile.x11_guest_install("xfce"),0)
        run.assert_not_called()
        ident.assert_not_called()

    def test_guest_identity_accepts_arm_and_rejects_other_os(self):
        for ident,valid in (("arch",True),("archarm",True),("debian",False)):
            with mock.patch.object(suite,"query",return_value=mock.Mock(returncode=0,stdout="ID="+ident+"\n")):
                if valid: self.assertEqual(mobile.guest_identity(["guest"]),ident)
                else:
                    with self.assertRaises(ValueError): mobile.guest_identity(["guest"])

    def test_plan_has_no_tcp_or_home_binding(self):
        base=["proot-distro","login","--isolated","--shared-x11","archlinux","--"]
        with mock.patch.object(mobile,"guest_login",return_value=base):
            plan=mobile.x11_session_plan("i3",2,144,True,True)
        self.assertEqual(plan["client"][-1],"/usr/bin/i3")
        self.assertIn("-nolisten",plan["server"])
        self.assertIn("tcp",plan["server"])
        self.assertIn("-legacy-drawing",plan["server"])
        self.assertIn("-force-bgra",plan["server"])
        self.assertIn("DISPLAY=:2",plan["client"])
        self.assertNotIn("--shared-home",plan["client"])

    def test_failed_connection_never_launches_session(self):
        plan={"probe":["probe"],"client":["session"]}
        with mock.patch.object(mobile,"x11_session_plan",return_value=plan),mock.patch.object(mobile.shutil,"which",return_value="/bin/termux-x11"),mock.patch.object(mobile,"x11_socket",return_value=mock.Mock(is_socket=lambda:True)),mock.patch.object(suite,"confirm",return_value=True),mock.patch.object(mobile,"guest_login"),mock.patch.object(mobile,"guest_identity"),mock.patch.object(suite,"query",return_value=mock.Mock(returncode=1)),mock.patch.object(suite,"run") as run:
            with self.assertRaises(ValueError): mobile.x11_session("xfce",apply=True)
        run.assert_not_called()

    def test_host_preview_no_install(self):
        with mock.patch.object(suite,"mobile_only"),mock.patch.object(suite,"run") as run:
            self.assertEqual(mobile.x11_host_install(),0)
        run.assert_not_called()

    def test_server_preview_no_process(self):
        with mock.patch.object(suite,"mobile_only"),mock.patch.object(mobile.subprocess,"run") as run:
            self.assertEqual(mobile.x11_server(),0)
        run.assert_not_called()
