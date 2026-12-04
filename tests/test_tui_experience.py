import importlib.util
from pathlib import Path
import sys
import unittest
import darfinos_indie as indie
ROOT=Path(__file__).resolve().parents[1]
spec=importlib.util.spec_from_file_location("tui_experience",ROOT/"DarfinOSInstallScript-TUI.py")
tui=importlib.util.module_from_spec(spec)
sys.modules[spec.name]=tui
spec.loader.exec_module(tui)

class TuiExperienceTests(unittest.TestCase):
    def test_metadata(self):
        for step in tui.parse_script(ROOT/"DarfinOSInstallScript.sh"):
            self.assertIn(step.name,tui.STEP_PRESENTATION)
            self.assertTrue(tui.step_explanation(step)[1])
        for item in indie.catalog()["tools"]:
            self.assertTrue(item["display_title"])
            self.assertTrue(item["example"])

    def test_accent_search(self):
        self.assertEqual(tui.normalize_search("TIPOGRAFÍA"),"tipografia")
        steps=tui.parse_script(ROOT/"DarfinOSInstallScript.sh")
        st=tui.State(steps,"test",search="gerenciador de pacotes")
        self.assertIn("pacman_conf",[steps[i].name for i in st.filtered()])
