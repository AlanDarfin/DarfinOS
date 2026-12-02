"""Pure, offline visual helpers: no terminal or package operations."""
import importlib.util
import sys
import unittest
from pathlib import Path
from unittest import mock

ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location('darfinos_visual_test', ROOT / 'DarfinOSInstallScript-TUI.py')
TUI = importlib.util.module_from_spec(SPEC)
sys.modules[SPEC.name] = TUI
SPEC.loader.exec_module(TUI)


class Screen:
    """Record terminal frames and apply resize events without a real session."""

    def __init__(self, size=(17, 54), keys=()):
        self.size = size
        self.keys = iter(keys)
        self.frames = []
        self.rows = {}

    def getmaxyx(self):
        return self.size

    def erase(self):
        self.rows = {}

    def addnstr(self, y, x, text, count, attr):
        row = self.rows.get(y, ' ' * self.size[1])
        value = text[:count]
        self.rows[y] = row[:x] + value + row[x + len(value):]

    def refresh(self):
        self.frames.append((self.size, dict(self.rows)))

    def getch(self):
        event = next(self.keys)
        if isinstance(event, tuple):
            self.size = event
            return TUI.curses.KEY_RESIZE
        return event

    def keypad(self, enabled):
        pass

    def body(self, frame):
        (height, _), rows = self.frames[frame]
        return [rows.get(y, '')[2:].rstrip() for y in range(2, height - 1)]


class VisualTests(unittest.TestCase):
    def test_meter_empty(self):
        self.assertEqual(TUI.progress_meter(0, 32, 10), '░' * 10)

    def test_meter_full(self):
        self.assertEqual(TUI.progress_meter(32, 32, 10), '█' * 10)

    def test_meter_bounds(self):
        self.assertEqual(TUI.progress_meter(50, 32, 8), '█' * 8)
        self.assertEqual(TUI.progress_meter(-1, 32, 8), '░' * 8)
        self.assertEqual(TUI.progress_meter(0, 0, 0), '')

    def test_visual_status(self):
        self.assertEqual(TUI.visual_status('DONE')[1], 'green')
        self.assertEqual(TUI.visual_status('FAIL')[1], 'red')
        self.assertEqual(TUI.visual_status('RUN')[1], 'blue')
        self.assertEqual(TUI.visual_status('UNKNOWN')[0], '?')


class DetailScreenTests(unittest.TestCase):
    def setUp(self):
        patch = mock.patch.object(TUI, 'colors', return_value=0)
        patch.start()
        self.addCleanup(patch.stop)

    def test_long_descriptions_and_urls_remain_readable_in_narrow_windows(self):
        content = 'Revisão de pacotes: ' + 'https://example.test/' + 'long-path/' * 12 + 'FINAL'
        for width in (54, 80, 100, 160):
            with self.subTest(width=width):
                screen = Screen((24, width), [ord('q')])
                TUI.scroll_screen(screen, 'INSPEÇÃO', content)
                shown = ''.join(screen.body(0)).replace(' ', '')
                self.assertEqual(shown, content.replace(' ', ''))
                self.assertTrue(all(len(row) <= width - 4 for row in screen.body(0)))

    def test_blank_lines_indentation_and_empty_content(self):
        screen = Screen(keys=[27])
        TUI.scroll_screen(screen, 'INSPEÇÃO', 'Etapa\n\n    pacote-a pacote-b')
        self.assertEqual(screen.body(0)[:3], ['Etapa', '', '    pacote-a pacote-b'])
        screen = Screen(keys=[ord('Q')])
        TUI.scroll_screen(screen, 'INSPEÇÃO', '')
        self.assertEqual(screen.body(0)[0], '(vazio)')

    def test_home_end_and_page_navigation_reach_both_ends(self):
        content = '\n'.join(f'Linha {i}' for i in range(40))
        keys = [TUI.curses.KEY_END, TUI.curses.KEY_HOME,
                TUI.curses.KEY_NPAGE, TUI.curses.KEY_PPAGE, ord('q')]
        screen = Screen(keys=keys)
        TUI.scroll_screen(screen, 'INSPEÇÃO', content)
        self.assertEqual(screen.body(0)[0], 'Linha 0')
        self.assertIn('Linha 39', screen.body(1))
        self.assertEqual(screen.body(2)[0], 'Linha 0')
        self.assertEqual(screen.body(3)[0], 'Linha 13')
        self.assertEqual(screen.body(4)[0], 'Linha 0')

    def test_arrow_and_letter_navigation_and_cancel(self):
        screen = Screen((8, 54), [TUI.curses.KEY_DOWN, ord('j'),
                                 TUI.curses.KEY_UP, ord('k'), 27])
        TUI.scroll_screen(screen, 'INSPEÇÃO', '\n'.join(str(i) for i in range(10)))
        self.assertEqual([screen.body(i)[0] for i in range(5)], ['0', '1', '2', '1', '0'])

    def test_reflow_preserves_the_top_source_position_after_width_changes(self):
        content = '\n'.join(char * 90 for char in 'ABC')
        screen = Screen((8, 54), [TUI.curses.KEY_NPAGE, (8, 30), (8, 54), ord('q')])
        TUI.scroll_screen(screen, 'INSPEÇÃO', content)
        self.assertTrue(screen.body(1)[0].startswith('B'))
        self.assertTrue(screen.body(2)[0].startswith('B'))
        self.assertTrue(screen.body(3)[0].startswith('B'))

    def test_growing_the_terminal_clamps_scroll_before_drawing(self):
        screen = Screen((8, 54), [TUI.curses.KEY_END, (40, 80), ord('q')])
        TUI.scroll_screen(screen, 'INSPEÇÃO', '\n'.join(f'Linha {i}' for i in range(30)))
        self.assertEqual(screen.body(2)[0], 'Linha 0')
        self.assertIn('Linha 29', screen.body(2))

    def test_details_shortcut_uses_the_filtered_step_without_changing_selection(self):
        base = TUI.Step('base', 'Fundação', 'Sistema')
        apps = TUI.Step('apps', 'Aplicativos', 'Desktop', ['base'], 'Descrição completa da etapa.')
        state = TUI.State([base, apps], 'local', selected={'apps'}, search='aplicativos')
        state.statuses['apps'] = 'partial: faltam pacotes'
        state.packages['apps'] = [('pacman', 'pacote-a'), ('flatpak', 'org.example.App')]
        screen = Screen(keys=[ord('?'), ord('q')])
        with mock.patch.object(TUI.curses, 'curs_set'), \
                mock.patch.object(TUI, 'init_darfinos_palette'), \
                mock.patch.object(TUI, 'draw_v3'), \
                mock.patch.object(TUI, 'scroll_screen') as details:
            self.assertEqual(TUI.ui_v3(screen, state, 'digest'), 'quit')
        details.assert_called_once_with(screen, 'INSPEÇÃO · apps', '\n'.join(TUI.inspection_lines(state, apps)))
        self.assertEqual(state.selected, {'apps'})
        self.assertFalse(state.yes)
        self.assertFalse(state.force_modules)

    def test_details_shortcut_with_an_empty_filter_is_a_noop(self):
        state = TUI.State([TUI.Step('base', 'Fundação', 'Sistema')], 'local', search='sem resultado')
        screen = Screen(keys=[ord('?'), ord('q')])
        with mock.patch.object(TUI.curses, 'curs_set'), \
                mock.patch.object(TUI, 'init_darfinos_palette'), \
                mock.patch.object(TUI, 'draw_v3'), \
                mock.patch.object(TUI, 'scroll_screen') as details:
            self.assertEqual(TUI.ui_v3(screen, state, 'digest'), 'quit')
        details.assert_not_called()

    def test_small_terminal_ignores_actions_while_allowing_quit(self):
        for size in ((15, 80), (24, 53)):
            with self.subTest(size=size):
                state = TUI.State([TUI.Step('base', 'Fundação', 'Sistema')], 'local', selected={'base'})
                screen = Screen(size, [ord('r'), 10, ord(' '), ord('y'), ord('/'), ord('t'), ord('q')])
                with mock.patch.object(TUI.curses, 'curs_set'), \
                        mock.patch.object(TUI, 'init_darfinos_palette'), \
                        mock.patch.object(TUI, 'draw_v3'), \
                        mock.patch.object(TUI, 'prompt') as prompt, \
                        mock.patch.object(TUI, 'launch_topgrade') as topgrade:
                    self.assertEqual(TUI.ui_v3(screen, state, 'digest'), 'quit')
                prompt.assert_not_called()
                topgrade.assert_not_called()
                self.assertEqual(state.selected, {'base'})
                self.assertFalse(state.yes)

    def test_review_resize_requires_restoring_a_readable_terminal_before_confirmation(self):
        state = TUI.State([TUI.Step('base', 'Fundação', 'Sistema')], 'local', selected={'base'})
        for finish, expected in (([27, ord('q')], 'quit'), ([10], 'run')):
            with self.subTest(expected=expected):
                screen = Screen((24, 80), [ord('r'), (10, 40), 10, (24, 80)] + finish)
                with mock.patch.object(TUI.curses, 'curs_set'), \
                        mock.patch.object(TUI, 'init_darfinos_palette'), \
                        mock.patch.object(TUI, 'draw_v3'):
                    self.assertEqual(TUI.ui_v3(screen, state, 'digest'), expected)
                self.assertEqual(screen.size, (24, 80))

    def test_compact_footer_shows_details_and_exit_keys(self):
        state = TUI.State([TUI.Step('base', 'Fundação', 'Sistema')], 'local')
        screen = Screen()
        TUI.draw_v3(screen, state, [0], 0, 0, 'list', 0, 'digest')
        footer = ' '.join(screen.frames[0][1].get(y, '') for y in (15, 16))
        self.assertIn('? detalhes', footer)
        self.assertIn('Q sair', footer)


if __name__ == '__main__':
    unittest.main()
