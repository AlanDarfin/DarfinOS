"""Testes de manifesto e presets, sem instalação nem rede."""
import importlib.util
import json
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location('darfinos_frontend_manifest', ROOT / 'DarfinOSInstallScript-TUI.py')
TUI = importlib.util.module_from_spec(SPEC)
sys.modules[SPEC.name] = TUI
SPEC.loader.exec_module(TUI)
BASH = ROOT / 'DarfinOSInstallScript.sh'


class ManifestPresetTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.steps = TUI.parse_script(BASH)

    def test_manifest_has_all_steps_and_sha(self):
        manifest = TUI.build_manifest(BASH)
        self.assertEqual(len(manifest['steps']), 65)
        self.assertEqual(manifest['script_sha256'], TUI.sha(BASH))
        self.assertEqual(manifest['accuracy'], 'partial_static')

    def test_manifest_packages_are_associated_with_step(self):
        manifest = TUI.build_manifest(BASH)
        base = next(step for step in manifest['steps'] if step['id'] == 'base')
        self.assertIn({'manager': 'pacman', 'name': 'git'}, base['packages'])

    def test_preset_names_and_risk(self):
        self.assertEqual(set(TUI.PRESETS), {'minimal', 'desktop', 'i3', 'retro', 'workstation', 'gaming', 'full', 'cachyos', 'omarchy', 'termux', 'safe'})
        for preset in ('desktop', 'i3', 'gaming', 'full'):
            self.assertIn('icons', TUI.preset_selection(preset, self.steps))
        self.assertNotIn('icons', TUI.preset_selection('retro', self.steps))
        self.assertNotIn('bedrock', TUI.preset_selection('minimal', self.steps))
        self.assertNotIn('bedrock', TUI.preset_selection('desktop', self.steps))
        self.assertNotIn('bedrock', TUI.preset_selection('gaming', self.steps))
        self.assertIn('bedrock', TUI.preset_selection('full', self.steps))

    def test_preset_preserves_dependency_metadata(self):
        st = TUI.State(self.steps, 'test', selected={'bedrock'})
        TUI.apply_preset(st, 'gaming')
        self.assertNotIn('bedrock', st.selected)
        self.assertIn('gaming', st.selected)
        self.assertFalse(st.missing(), 'Preset gaming deve incluir dependências declaradas')

    def test_preset_transition_plan_requires_review_without_installing(self):
        report = TUI.compare_presets(self.steps, 'minimal', 'gaming')
        self.assertEqual(report['source'], 'minimal')
        self.assertEqual(report['target'], 'gaming')
        self.assertIn('gaming', report['add'])
        self.assertIn('xlibre', report['review_required'])
        self.assertNotIn('bedrock', report['add'])
        self.assertEqual(report['remove'], [])

    def test_compare_presets_cli_does_not_need_terminal(self):
        result = subprocess.run([
            sys.executable, str(ROOT / 'DarfinOSInstallScript-TUI.py'),
            '--compare-presets', 'minimal', 'gaming'
        ], capture_output=True, text=True, check=True)
        report = json.loads(result.stdout)
        self.assertIn('gaming', report['add'])
        self.assertTrue(report['review_required'])

    def test_unknown_preset_is_rejected(self):
        with self.assertRaises(ValueError):
            TUI.preset_selection('unknown', self.steps)

    def test_full_and_i3_exclude_lab_aur(self):
        full = TUI.preset_selection('full', self.steps)
        self.assertFalse(any(name.startswith('lab_') for name in full))
        i3 = TUI.preset_selection('i3', self.steps)
        self.assertIn('i3', i3)
        self.assertIn('xlibre', i3)
        self.assertNotIn('sonicde', i3)

    def test_retro_preset_is_explicit_and_full_excludes_lab(self):
        plan = TUI.preset_selection('retro', self.steps)
        self.assertIn('xfce', plan)
        self.assertIn('lab_chicago95', plan)
        self.assertNotIn('lab_chicago95', TUI.preset_selection('full', self.steps))

    def test_manifest_cli_no_tty_required(self):
        result = subprocess.run([sys.executable, str(ROOT / 'DarfinOSInstallScript-TUI.py'), '--manifest'],
                                capture_output=True, text=True, check=True)
        self.assertEqual(len(json.loads(result.stdout)['steps']), 65)

    def test_list_presets_cli_no_tty_required(self):
        result = subprocess.run([sys.executable, str(ROOT / 'DarfinOSInstallScript-TUI.py'), '--list-presets'],
                                capture_output=True, text=True, check=True)
        self.assertIn('gaming', result.stdout)

    def test_safe_preset_excludes_warnings_and_risk(self):
        for distro in ('arch', 'cachyos', 'omarchy', 'termux'):
            with self.subTest(distro=distro):
                st = TUI.State(self.steps, 'test', distribution=distro,
                               blocked={'hardware': 'blocked'}, warnings={'fonts': 'warning'})
                TUI.apply_preset(st, 'safe')
                self.assertFalse(st.selected & (TUI.RISK_STEPS | st.blocked.keys() | st.warnings.keys()))
                self.assertFalse(st.missing())

    def test_inventory_cache_is_content_keyed(self):
        TUI._inventory_cached.cache_clear()
        TUI.inventory(BASH, {'base'})
        first = TUI._inventory_cached.cache_info()
        TUI.inventory(BASH, {'fonts'})
        second = TUI._inventory_cached.cache_info()
        self.assertEqual(first.misses, second.misses)
        self.assertEqual(second.hits, first.hits + 1)

    def test_termux_preview_uses_backend_metadata(self):
        st = TUI.State(self.steps, 'test', distribution='termux')
        TUI.load_package_preview(st, BASH)
        self.assertIn(('pkg', 'fish'), st.packages['shells'])
        self.assertIn(('pkg', 'fastfetch'), st.packages['cli_tools'])
        self.assertNotIn('base', st.packages)
