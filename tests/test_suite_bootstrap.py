import hashlib
import io
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import unittest

SCRIPT = Path(__file__).resolve().parents[1] / "install-suite.sh"

class ParallelBootstrapTests(unittest.TestCase):
    def test_install_and_collision(self):
        if os.geteuid() == 0:
            self.skipTest("installer deliberately refuses root")
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            home = root / "home"
            bin_dir = home / ".local/bin"
            bin_dir.mkdir(parents=True)
            old = bin_dir / "darfinos"
            old.write_text("existing")
            cfg = home / ".config/darfinos-app/ui.json"
            cfg.parent.mkdir(parents=True)
            cfg.write_text("existing prefs")
            archive = root / "fixture.tar.gz"
            required = ("darfinos", "DarfinOSInstallScript.sh", "DarfinOSInstallScript-TUI.py",
                        "darfinos_suite.py", "darfinos_control.py", "darfinos_indie.py",
                        "darfinos_go_bridge.py", "darfinos_go_catalog.py", "darfinos_recommended.py",
                        "darfinos_update.py", "darfinos_profiles.py", "darfinos_integration.py",
                        "darfinos_workspace.py", "darfinos_native_bridge.py")
            with tarfile.open(archive, "w:gz") as tar:
                for name in required:
                    data = b'#!/bin/sh\nprintf "%s\\n" "$XDG_CONFIG_HOME"\n' if name == "darfinos" else b"fixture"
                    m = tarfile.TarInfo(name)
                    m.size = len(data)
                    m.mode = 0o755 if name == "darfinos" else 0o644
                    tar.addfile(m, io.BytesIO(data))
            import re
            script = re.sub(r"size=\d+; sha=[a-f0-9]{64}", f"size={archive.stat().st_size}; sha={hashlib.sha256(archive.read_bytes()).hexdigest()}", SCRIPT.read_text())
            fake = root / "fake"
            fake.mkdir()
            curl = fake / "curl"
            curl.write_text('#!/bin/bash\nwhile [[ $# -gt 0 ]]; do if [[ $1 == --output ]]; then cp "$FIXTURE" "$2"; exit; fi; shift; done\nexit 1\n')
            curl.chmod(0o755)
            env = dict(os.environ, HOME=str(home), PATH=str(fake)+":"+os.environ["PATH"], FIXTURE=str(archive), PREFIX="")
            corrupted = root / "corrupted.tar.gz"
            corrupted.write_bytes(archive.read_bytes()[:-1] + b"x")
            bad_env = dict(env, FIXTURE=str(corrupted))
            bad = subprocess.run(["bash"], input=script, text=True, env=bad_env, capture_output=True)
            self.assertNotEqual(bad.returncode, 0)
            self.assertFalse((bin_dir / "darfinos-suite").exists())
            self.assertFalse((home / ".local/share/darfinos-suite").exists())
            first = subprocess.run(["bash", "-s", "--", "--parallel"], input=script, text=True, env=env, capture_output=True)
            self.assertEqual(first.returncode, 0, first.stderr)
            launcher = bin_dir / "darfinos-suite"
            result = subprocess.check_output([str(launcher)], env=env, text=True).strip()
            self.assertEqual(result, str(home / ".local/share/darfinos-suite/config"))
            self.assertEqual(old.read_text(), "existing")
            self.assertEqual(cfg.read_text(), "existing prefs")
            second = subprocess.run(["bash"], input=script, text=True, env=env, capture_output=True)
            self.assertEqual(second.returncode, 0, second.stderr)
            backup = bin_dir / "darfinos.before-suite"
            self.assertEqual(backup.read_text(), "existing")
            self.assertFalse(launcher.is_symlink())
            self.assertTrue(old.is_symlink())
            self.assertEqual(subprocess.check_output([str(old)], env=env, text=True).strip(),
                             str(home / ".local/share/darfinos-suite/config"))
            self.assertEqual(cfg.read_text(), "existing prefs")
            third = subprocess.run(["bash"], input=script, text=True, env=env, capture_output=True)
            self.assertEqual(third.returncode, 0, third.stderr)
            self.assertEqual(backup.read_text(), "existing")
            rolled = subprocess.run(["bash", "-s", "--", "--rollback"], input=script, text=True, env=env, capture_output=True)
            self.assertEqual(rolled.returncode, 0, rolled.stderr)
            self.assertFalse(old.is_symlink())
            self.assertEqual(old.read_text(), "existing")
            self.assertFalse(backup.exists())
            self.assertTrue((home / ".local/share/darfinos-suite").is_dir())
            # A relative legacy symlink retains its exact target after rollback.
            old.unlink()
            (bin_dir / "legacy").write_text("legacy")
            old.symlink_to("legacy")
            again = subprocess.run(["bash"], input=script, text=True, env=env, capture_output=True)
            self.assertEqual(again.returncode, 0, again.stderr)
            self.assertEqual(os.readlink(backup), "legacy")
            rolled = subprocess.run(["bash", "-s", "--", "--rollback"], input=script, text=True, env=env, capture_output=True)
            self.assertEqual(rolled.returncode, 0, rolled.stderr)
            self.assertEqual(os.readlink(old), "legacy")
