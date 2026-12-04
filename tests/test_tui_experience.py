import importlib.util
from pathlib import Path
import sys
import unittest
import darfinos_indie as indie
ROOT=Path(__file__).resolve().parents[1]
spec=importlib.util.spec_from_file_location("tui_experience",ROOT/"DarfinOSInstallScript-TUI.py")
tui=importlib.util.module_from_spec(spec)
sys.modules[spec.name]=tui
spec.loader.exec_module(tui)

class TuiExperienceTests(unittest.TestCase):
    def test_metadata(self):
        for step in tui.parse_script(ROOT/"DarfinOSInstallScript.sh"):
            self.assertIn(step.name,tui.STEP_PRESENTATION)
            self.assertTrue(tui.step_explanation(step)[1])
        for item in indie.catalog()["tools"]:
            self.assertTrue(item["display_title"])
            self.assertTrue(item["example"])

    def test_accent_search(self):
        self.assertEqual(tui.normalize_search("TIPOGRAFÍA"),"tipografia")
        steps=tui.parse_script(ROOT/"DarfinOSInstallScript.sh")
        st=tui.State(steps,"test",search="gerenciador de pacotes")
        self.assertIn("pacman_conf",[steps[i].name for i in st.filtered()])

    def test_mouse_bounds(self):
        self.assertEqual(tui.mouse_list_action(("click",2,7),5,20,6,8,50),("toggle",6))
        self.assertEqual(tui.mouse_list_action(("click",12,7),5,20,6,8,50),("focus",6))
        self.assertEqual(tui.mouse_list_action(("double",12,7),5,20,6,8,50),("details",6))
        self.assertEqual(tui.mouse_list_action(("click",55,7),5,20,6,8,50),(None,None))
        self.assertEqual(tui.mouse_list_action(("click",2,14),5,20,6,8,50),(None,None))
        self.assertEqual(tui.mouse_list_action(("click",2,7),5,6,6,8,50),(None,None))
        self.assertEqual(tui.mouse_list_action(("down",2,7),5,20,6,8,50),("down",None))

    def test_footer_hitboxes(self):
        for width in (36,45,54,80,120):
            for row,left,right,label,key in tui.footer_controls(width):
                self.assertLess(right,width-1)
                self.assertEqual(tui.footer_key(("click",left,22+row),24,width),key)
                self.assertIsNone(tui.footer_key(("double",left,22+row),24,width))
        self.assertIsNone(tui.footer_key(("click",0,22),24,54))

    def test_mouse_install_opens_plan_only(self):
        for row,left,right,label,key in tui.indie_controls(80):
            if key==ord("x"):
                self.assertEqual(tui.indie_footer_key(("click",left,22+row),24,80),ord("r"))

    def test_layout_no_overlap(self):
        for h,w in ((14,36),(16,54),(24,45),(24,80),(24,120)):
            wide,pane,height=tui.dashboard_layout(h,w)
            self.assertLessEqual(6+height,h-(3 if wide else 6 if tui.installer_compact(h,w) else 8))

    def test_empty_margin_never_toggles(self):
        self.assertEqual(tui.mouse_list_action(('click',0,6),0,10,6,5,40),('focus',0))

    def test_termux_filter_and_labels(self):
        steps=tui.parse_script(ROOT/"DarfinOSInstallScript.sh")
        allowed={"fonts","cli_tools","dev_tools","shells","terminal_extras"}
        st=tui.State(steps,"test",distribution="termux",blocked={s.name:"Somente desktop" for s in steps if s.name not in allowed},selected={"fonts","shells"})
        self.assertEqual({steps[i].name for i in st.filtered()},allowed)
        self.assertEqual(len(st.selected),2)
        self.assertEqual(tui.display_title(st,st.lookup["shells"]),"Fish e Starship")
        self.assertNotIn("Steam"," ".join(tui.inspection_lines(st,st.lookup["pacman_conf"])))
        st.show_blocked=True
        self.assertEqual(len(st.filtered()),len(steps))
        st.show_selected=True
        self.assertEqual({steps[i].name for i in st.filtered()},st.selected)
        st.group_filter="grupo inexistente"
        self.assertEqual(st.filtered(),[])
    def test_installer_icons(self):
        self.assertEqual(tui.installer_marker("ascii",True,False,False),"[x]")
        self.assertEqual(tui.installer_marker("nerd",True,False,False),"")
        self.assertEqual(tui.installer_marker("nerd",True,True,False),"")
    def test_small_layout(self):
        self.assertFalse(tui.installer_small(14,36))
        self.assertTrue(tui.installer_small(13,36))
        self.assertTrue(tui.installer_small(14,35))
