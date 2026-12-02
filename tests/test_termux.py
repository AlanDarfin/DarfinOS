import pathlib
import subprocess
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]
SOURCE = (ROOT / 'DarfinOSInstallScript.sh').read_text()
POLICY = SOURCE[SOURCE.index('compatibility_reason() {'):SOURCE.index('compatibility_warning() {')]
BACKEND = (ROOT / 'scripts/termux.sh').read_text()

class TermuxTests(unittest.TestCase):
    def test_allowlist(self):
        for step in ('fonts','cli_tools','dev_tools','shells','terminal_extras','termux_pyroclear','termux_ollama','termux_opencode','base','sysupgrade','xlibre','sonicde','hardware','lab_i3_notebook'):
            result = subprocess.run(['bash','-c',POLICY + '\ncompatibility_reason termux "$1"','test',step], capture_output=True,text=True,check=True)
            self.assertEqual(not result.stdout.strip(), step in ('fonts','cli_tools','dev_tools','shells','terminal_extras','termux_pyroclear','termux_ollama','termux_opencode'))

    def test_backend_syntax(self):
        subprocess.run(['bash','-n',str(ROOT / 'scripts/termux.sh')],check=True)

    def test_backup_idempotence(self):
        function = BACKEND[BACKEND.index('put_config() {'):BACKEND.index('reload_termux() {')]
        with tempfile.TemporaryDirectory() as tmp:
            home = pathlib.Path(tmp)
            dest = home / '.termux'
            dest.mkdir()
            (dest / 'colors.properties').write_text('original')
            src = home / 'new'
            src.write_text('first')
            cmd = ['bash','-c',function + '\nHOME="$1"; put_config "$2" .termux/colors.properties','test',tmp,str(src)]
            subprocess.run(cmd,check=True)
            src.write_text('second')
            subprocess.run(cmd,check=True)
            self.assertEqual((dest / 'colors.properties').read_text(),'second')
            self.assertEqual((dest / 'colors.properties.pre-darfinos').read_text(),'original')

    def test_symlink_refused(self):
        function = BACKEND[BACKEND.index('put_config() {'):BACKEND.index('reload_termux() {')]
        with tempfile.TemporaryDirectory() as tmp:
            home = pathlib.Path(tmp)
            (home / '.termux').symlink_to(home)
            src = home / 'new'
            src.write_text('test')
            result = subprocess.run(['bash','-c',function+'\nHOME="$1"; put_config "$2" .termux/colors.properties','test',tmp,str(src)])
            self.assertNotEqual(result.returncode,0)

    def test_shell_theme_matches_desktop(self):
        self.assertTrue((ROOT / 'themes/fish/DarfinOS.theme').is_file())
        self.assertIn('put_config "$theme_source" .config/fish/themes/DarfinOS.theme', BACKEND)
        self.assertIn('source "$HOME/.config/fish/themes/DarfinOS.theme"', BACKEND)
        self.assertIn('/themes/fish/DarfinOS.theme', BACKEND)

    def test_optional_tools_excluded_from_broad_modes(self):
        self.assertIn('dev_tools,termux_pyroclear,termux_ollama,termux_opencode', BACKEND)
        self.assertIn('cargo install --locked pyroclear', BACKEND)
        self.assertIn('packages ollama', BACKEND)
        self.assertIn('8d5dec3eca5e087df6fddc30d86dda58be4029b866d55e71bb10eb209d5eb6f5', BACKEND)
        self.assertIn('dpkg --print-architecture', BACKEND)
