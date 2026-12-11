import subprocess
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / "scripts" / "install-go-app.sh"


class InstallGoAppCliTests(unittest.TestCase):
    def run_installer(self, *args):
        return subprocess.run(
            ["bash", str(SCRIPT), *args],
            cwd=ROOT,
            text=True,
            capture_output=True,
            check=False,
        )

    def test_help_documents_parallel_launcher(self):
        result = self.run_installer("--help")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("--parallel", result.stdout)
        self.assertIn("darfinos-dev", result.stdout)
        self.assertIn("preserva", result.stdout)

    def test_unknown_option_fails_before_dependency_checks(self):
        result = self.run_installer("--not-a-real-option")
        self.assertEqual(result.returncode, 2)
        self.assertIn("Uso:", result.stderr)
        self.assertNotIn("Falta:", result.stderr)


if __name__ == "__main__":
    unittest.main()
