package main
import ("testing";tea "github.com/charmbracelet/bubbletea")
func TestNativePreset(t *testing.T){
 m:=newModules(".",45,16);m.defaultPreset=true
 m,_,_=m.update(catalogMsg{catalog:moduleCatalog{Schema:1,Distribution:"termux",DefaultPreset:"termux",Presets:map[string][]string{"manual":{},"termux":{"shells","blocked"}},Steps:[]moduleStep{{ID:"shells"},{ID:"blocked",Blocked:"incompatível"}}}})
 if len(m.ids())!=1 || m.ids()[0]!="shells"{t.Fatal(m.ids())}
 m,_,_=m.update(tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune{'o'}});if !m.presetMenu{t.Fatal("presets")}
 m,_,_=m.update(tea.KeyMsg{Type:tea.KeyEnter});if len(m.ids())!=0{t.Fatal("manual",m.ids())}
}
