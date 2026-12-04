import unittest
import sys
from pathlib import Path
import base64
from unittest.mock import patch
sys.path.insert(0,str(Path(__file__).resolve().parents[1]))
import darfinos_native_bridge as b
class NativeBridgeTests(unittest.TestCase):
    def test_template(self):
        with patch.object(b.control,"_render_style",side_effect=lambda template,accent: template.replace("{{ .accent }}",accent).encode()):
            r=b.response(1,"template.i3-compacto")
        self.assertEqual(r["schema"],1)
        self.assertIn(b"gaps inner 4",base64.b64decode(r["content"]))
        self.assertIn("template.i3-compacto",b.response(1,"capabilities")["operations"])
    def test_reject(self):
        for ver,action in [(2,"capabilities"),(1,"apply")]:
            with self.assertRaises(ValueError): b.response(ver,action)
