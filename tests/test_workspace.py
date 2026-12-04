import sys,unittest
from pathlib import Path
from unittest.mock import patch
sys.path.insert(0,str(Path(__file__).resolve().parents[1]))
import darfinos_workspace as w
class WorkspaceTests(unittest.TestCase):
    def test_search_and_plan(self):
        with patch.object(w,"inventory",return_value=("artix",{"chafa":"world/chafa","bash":"system/bash"},{"bash"})):
            rows=w.catalog("repository","chafa")["steps"]
            self.assertEqual(rows[0]["id"],"chafa")
            self.assertEqual(w.plan("repository",["chafa"])[1],[["sudo","pacman","-S","--needed","world/chafa"]])
            self.assertEqual(w.plan("repository",["bash"])[1],[])
            with self.assertRaises(ValueError): w.plan("repository",["--unsafe"])
    def test_mobile_notes(self):
        with patch.object(w,"inventory",return_value=("termux",{"bash":"bash"},set())):
            self.assertTrue(next(x for x in w.catalog("workspace")["steps"] if x["id"]=="notes")["blocked"])
            with self.assertRaises(ValueError): w.plan("workspace",["notes"])
