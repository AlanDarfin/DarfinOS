import sys
import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch
sys.path.insert(0,str(Path(__file__).resolve().parents[1]))
import darfinos_control as control

class TermuxStatusTests(unittest.TestCase):
    def test_native_inventory_not_truncated(self):
        packages = "".join(f"package{i}\tinstall ok installed\n" for i in range(1000))
        packages += "removed\tdeinstall ok config-files\n"
        with tempfile.TemporaryDirectory() as tmp, patch("darfinos_suite.environment",return_value={"distribution":"termux"}), patch("darfinos_suite.query",return_value=SimpleNamespace(returncode=0,stdout=packages)), patch.object(control,"_read_only",return_value={}):
            report=control.system_status(Path(tmp))
        self.assertEqual(report["packages_installed"],1000)
        self.assertEqual(report["package_manager"],"pkg / dpkg")
        self.assertNotIn("pacman",report["tools"])
