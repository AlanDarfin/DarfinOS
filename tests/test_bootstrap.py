"""Offline integration tests for curl bootstrap with a local mock archive."""
import os
import pathlib
import subprocess
import tarfile
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]
BOOTSTRAP = ROOT / 'install.sh'

class BootstrapTests(unittest.TestCase):
    def test_help_needs_no_network(self):
        result = subprocess.run(['bash', str(BOOTSTRAP), '--help'], capture_output=True, text=True)
        self.assertEqual(result.returncode, 0)
        self.assertIn('--bash', result.stdout)

    def test_invalid_ref_rejected(self):
        result = subprocess.run(['bash', str(BOOTSTRAP), '--ref', '../bad'], capture_output=True, text=True)
        self.assertEqual(result.returncode, 2)

    def fixture(self, root):
        root = pathlib.Path(root)
        source = root / 'DarfinOS-test'
        source.mkdir()
        (source / 'DarfinOSInstallScript.sh').write_text('printf "%s\\n" "$@"\n')
        (source / 'DarfinOSInstallScript-TUI.py').write_text('print("TUI")\n')
        (source / 'darfinos_control.py').write_text('')
        (source / 'darfinos_indie.py').write_text('import sys\nprint("INDIE", *sys.argv[1:])\n')
        (source / 'indie_extras.py').write_text('')
        (source / 'indie_workflow.py').write_text('')
        (source / 'indie_tweaks.py').write_text('')
        (source / 'indie-catalog.json').write_text('{}')
        (source / 'darfinos_suite.py').write_text('import sys\nprint("SUITE", *sys.argv[1:])\n')
        (source / 'darfinos_mobile.py').write_text('')
        archive = root / 'fixture.tar.gz'
        with tarfile.open(archive, 'w:gz') as tar:
            tar.add(source, arcname=source.name)
        bin_dir = root / 'bin'
        bin_dir.mkdir()
        curl = bin_dir / 'curl'
        curl.write_text('#!/bin/bash\nwhile (($#)); do\n if [[ "$1" == --output ]]; then cp "$FIXTURE" "$2"; exit $?; fi\n shift\ndone\nexit 1\n')
        curl.chmod(0o755)
        return dict(os.environ, PATH=str(bin_dir) + ':' + os.environ['PATH'], FIXTURE=str(archive))

    def test_pipeline_forwards_backend_arguments(self):
        with tempfile.TemporaryDirectory() as root:
            env = self.fixture(root)
            result = subprocess.run(['bash', '-s', '--', '--bash', '--only', 'fonts'],
                                    input=BOOTSTRAP.read_text(), capture_output=True, text=True, env=env)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual(result.stdout.splitlines(), ['--only', 'fonts'])

    def test_missing_archive_stops(self):
        with tempfile.TemporaryDirectory() as root:
            env = self.fixture(root)
            env['FIXTURE'] += '.missing'
            result = subprocess.run(['bash', str(BOOTSTRAP), '--bash', '--distribution'],
                                    capture_output=True, text=True, env=env)
            self.assertNotEqual(result.returncode, 0)
            self.assertEqual(result.stdout, '')

    def test_indie_bootstrap_forwards_arguments(self):
        with tempfile.TemporaryDirectory() as root:
            env = self.fixture(root)
            result = subprocess.run(['bash', '-s', '--', '--indie', 'list', '--group', 'Terminal'],
                                    input=BOOTSTRAP.read_text(), capture_output=True, text=True, env=env)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual(result.stdout.strip(), 'INDIE list --group Terminal')

    def test_mcp_requires_persistent_checkout(self):
        result = subprocess.run(['bash', str(BOOTSTRAP), '--indie', 'mcp'],
                                capture_output=True, text=True)
        self.assertEqual(result.returncode, 2)
        self.assertIn('checkout persistente', result.stderr)

    def test_suite_bootstrap_forwards_arguments(self):
        with tempfile.TemporaryDirectory() as root:
            env=self.fixture(root)
            result=subprocess.run(['bash','-s','--','--suite','desktop','list'],input=BOOTSTRAP.read_text(),capture_output=True,text=True,env=env)
            self.assertEqual(result.returncode,0,result.stderr)
            self.assertEqual(result.stdout.strip(),'SUITE desktop list')
