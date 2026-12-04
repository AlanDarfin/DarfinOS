import pathlib
import subprocess
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]
SOURCE = (ROOT / 'DarfinOSInstallScript.sh').read_text()
POLICY = SOURCE[SOURCE.index('detect_distribution() {'):SOURCE.index('while [[ $# -gt 0 ]]; do')]

class DistributionTests(unittest.TestCase):
    def run_policy(self, command, *args):
        return subprocess.run(['bash', '-c', 'set -eu\n' + POLICY + '\n' + command, 'test', *args],
                              check=True, capture_output=True, text=True).stdout.strip()

    def test_detection(self):
        with tempfile.TemporaryDirectory() as root:
            release = pathlib.Path(root) / 'os-release'
            for distro, marker, expected in [('arch','no','arch'), ('arch','yes','omarchy'), ('cachyos','no','cachyos'), ('omarchy','no','omarchy'), ('artix','no','artix'), ('manjaro','no','unsupported')]:
                release.write_text('ID="' + distro + '"\nNAME="$(exit 99)"\n')
                self.assertEqual(self.run_policy('detect_distribution "$1" "$2"', str(release), marker), expected)

    def test_protected_steps(self):
        for distro, steps in [('omarchy', ('xlibre','sonicde','repo_xlibre','repo_sonicde','mirrors','pacman_conf','bedrock','lab_i3_notebook','shells')), ('cachyos', ('pacman_conf','mirrors','repo_cachyos','hardware','bedrock'))]:
            for step in steps:
                self.assertTrue(self.run_policy('compatibility_reason "$1" "$2"', distro, step))
            self.assertEqual(self.run_policy('compatibility_reason "$1" fonts', distro), '')
        self.assertTrue(self.run_policy('compatibility_warning cachyos sonicde'))
        self.assertTrue(self.run_policy('compatibility_reason unsupported fonts'))

    def test_report(self):
        report = subprocess.run(['bash', str(ROOT / 'DarfinOSInstallScript.sh'), '--distribution'],
                                check=True, capture_output=True, text=True).stdout.splitlines()
        self.assertTrue(report[0].startswith('distribution\t'))
        self.assertTrue(any(line.startswith('fonts\t') for line in report))

    def test_artix_and_proot_legacy_blocked(self):
        for distro in ("artix","proot"):
            for step in ("fonts","hardware","maintenance","repo_chaotic","gaming"):
                self.assertTrue(self.run_policy('compatibility_reason "$1" "$2"',distro,step))
