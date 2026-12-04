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
        for step in ('fonts','cli_tools','dev_tools','shells','terminal_extras','base','sysupgrade','xlibre','sonicde','hardware','lab_i3_notebook'):
            result = subprocess.run(['bash','-c',POLICY + '\ncompatibility_reason termux "$1"','test',step], capture_output=True,text=True,check=True)
            self.assertEqual(not result.stdout.strip(), step in ('fonts','cli_tools','dev_tools','shells','terminal_extras'))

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

    def test_mobile_palette_assets(self):
        self.assertIn("starship preset gruvbox-rainbow", BACKEND)
        self.assertIn("themes/fish/DarfinOS.theme", BACKEND)
        self.assertTrue((ROOT / "themes/gruvbox-dark/gruvbox-starship.toml").is_file())
        self.assertIn("Hook Fastfetch personalizado preservado", BACKEND)

    def test_warm_shell_palette(self):
        theme = (ROOT / "themes/fish/DarfinOS.theme").read_text()
        for name, color in (("command","FF9400"),("keyword","FF9400"),("param","FFC000"),("option","FFC000"),("quote","BF9C30")):
            self.assertIn("set --global fish_color_" + name + " " + color, theme)
        self.assertIn("function __darfinos_termux_palette --on-event fish_prompt", BACKEND)
        self.assertIn("functions --erase __darfinos_termux_palette", BACKEND)
        self.assertIn("color11=#fabd2f", BACKEND)
        self.assertIn("color3=#d79921", BACKEND)

    def test_palette_after_config(self):
        import shutil
        fish = shutil.which("fish")
        if not fish:
            self.skipTest("fish unavailable")
        start = BACKEND.index("    function __darfinos_termux_palette")
        end = BACKEND.index("    for dir", start)
        hook = BACKEND[start:end]
        with tempfile.TemporaryDirectory() as tmp:
            home = pathlib.Path(tmp)
            dest = home / ".config/fish/themes/DarfinOS.theme"
            dest.parent.mkdir(parents=True)
            dest.write_bytes((ROOT / "themes/fish/DarfinOS.theme").read_bytes())
            code = hook + "\nset -g fish_color_command blue\nset -g fish_color_option white\nemit fish_prompt\necho $fish_color_command $fish_color_option\nset -g fish_color_command green\nemit fish_prompt\necho $fish_color_command"
            import os
            env = dict(os.environ, HOME=tmp, XDG_CONFIG_HOME=str(home / ".config"))
            result = subprocess.run([fish, "--no-config", "-c", code], env=env, capture_output=True, text=True, check=True)
            self.assertEqual(result.stdout.splitlines(), ["FF9400 FFC000", "green"])
