import unittest
from unittest import mock
import darfinos_mobile as mobile
import darfinos_suite as suite

class MobileHomeTests(unittest.TestCase):
    def test_installed_apps_only(self):
        with mock.patch.object(mobile.shutil,"which",side_effect=lambda x: "/bin/fish" if x=="fish" else None):
            self.assertEqual([x["id"] for x in mobile.apps()],["fish"])

    def test_features_do_not_query_api(self):
        with mock.patch.object(suite,"mobile_only"), mock.patch.object(mobile.shutil,"which",return_value="/bin/tool"), mock.patch.object(suite,"query") as query:
            result=mobile.features()
        self.assertTrue(all(x["status"]=="unknown" for x in result["features"].values()))
        query.assert_not_called()

    def test_device_requires_real_response(self):
        with mock.patch.object(suite,"mobile_only"), mock.patch.object(mobile.shutil,"which",return_value="/bin/tool"), mock.patch.object(suite,"query",return_value=mock.Mock(returncode=0,stdout='{"percentage":64}')):
            self.assertEqual(mobile.device("battery")["status"],"available")
        with mock.patch.object(suite,"mobile_only"), mock.patch.object(mobile.shutil,"which",return_value="/bin/tool"), mock.patch.object(suite,"query",return_value=mock.Mock(returncode=0,stdout='{"error":"permission"}')):
            self.assertEqual(mobile.device("battery")["status"],"unknown")

    def test_mouse_bounds(self):
        self.assertEqual(mobile.hit_test("click",2,2,3,10,5,40),("focus",3))
        self.assertEqual(mobile.hit_test("double",2,3,3,10,5,40),("open",4))
        self.assertEqual(mobile.hit_test("click",2,7,3,10,5,40),(None,None))
        self.assertEqual(mobile.hit_test("click",2,4,3,4,5,40),(None,None))

    def test_mode_uses_existing_planner(self):
        with mock.patch.object(suite,"mobile_only"), mock.patch.object(suite,"install_profiles",return_value=0) as install:
            self.assertEqual(mobile.mode("developer"),0)
        install.assert_called_once_with("mobile",mobile.MODES["developer"],False)
        self.assertTrue(all(set(ids)<=set(suite.MOBILE) for ids in mobile.MODES.values()))

    def test_no_arbitrary_launch(self):
        with mock.patch.object(suite,"mobile_only"):
            with self.assertRaises(ValueError): mobile.launch("sh -c arbitrary")
