import sys,unittest,subprocess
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
    def test_manually_installed_browsh_is_detected(self):
        env={"distribution":"arch","guest":False}
        with patch.object(w.suite,"environment",return_value=env), \
             patch.object(w.suite,"inventory",return_value=({},set())), \
             patch.object(w.shutil,"which",return_value="/usr/bin/browsh"):
            row=next(x for x in w.catalog("workspace")["steps"] if x["id"]=="browsh")
            self.assertEqual(row["status"],"installed")
            self.assertFalse(row["blocked"])
            self.assertEqual(w.plan("workspace",["browsh"])[1],[])
    def test_browsh_manual_install_boundary_is_explained(self):
        env={"distribution":"arch","guest":False}
        with patch.object(w.suite,"environment",return_value=env), \
             patch.object(w.suite,"inventory",return_value=({},set())), \
             patch.object(w.shutil,"which",return_value=None):
            row=next(x for x in w.catalog("workspace")["steps"] if x["id"]=="browsh")
            self.assertEqual(row["status"],"blocked")
            self.assertIn("AUR",row["blocked"])
            self.assertIn("Firefox",row["blocked"])
    def test_darsh_dweb_rejects_non_web_and_credential_urls(self):
        import os,re,shutil,tempfile
        bash=shutil.which("bash")
        self.assertIsNotNone(bash,"Bash is required for this shell integration test")
        source=Path(__file__).resolve().parents[1].joinpath("shell","darsh.bash").read_text()
        match=re.search(r"(?ms)^dweb\(\) \{.*?^\}",source)
        self.assertIsNotNone(match)
        with tempfile.TemporaryDirectory() as tmp:
            for name in ("browsh","firefox"):
                exe=Path(tmp,name)
                exe.write_text("#!/bin/sh\nprintf 'BROWSH:%s\\n' \"$*\"\n")
                exe.chmod(0o700)
            env={**os.environ,"PATH":tmp+os.pathsep+os.environ.get("PATH","")}
            def run(url):
                return subprocess.run([bash,"-c",match.group(0)+"\ndweb \"$1\"","darsh-test",url],
                                      capture_output=True,text=True,env=env)
            valid=run("https://example.org/path?q=1")
            self.assertEqual(valid.returncode,0,valid.stderr)
            self.assertIn("BROWSH:--startup-url https://example.org/path?q=1",valid.stdout)
            for url in ("javascript:alert(1)","https://user:pass@example.org","https://example.org/a b","https://example.org/"+("x"*2050)):
                result=run(url)
                self.assertEqual(result.returncode,2,url)
                self.assertNotIn("BROWSH:",result.stdout)
    def test_mobile_notes(self):
        with patch.object(w,"inventory",return_value=("termux",{"bash":"bash"},set())):
            self.assertTrue(next(x for x in w.catalog("workspace")["steps"] if x["id"]=="notes")["blocked"])
            with self.assertRaises(ValueError): w.plan("workspace",["notes"])
