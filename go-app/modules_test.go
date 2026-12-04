package main
import (
 "testing"
 "strings"
 tea "github.com/charmbracelet/bubbletea"
)
func TestModuleSelection(t *testing.T) {
 m:=newModules(".",40,12)
 m,_,_=m.update(catalogMsg{catalog:moduleCatalog{Schema:1,Distribution:"arch",Steps:[]moduleStep{{ID:"base",Title:"Base"},{ID:"blocked",Title:"Bloqueado",Blocked:"incompatível"}}}})
 m,_,_=m.update(tea.KeyMsg{Type:tea.KeySpace})
 if len(m.ids())!=1 { t.Fatal("not selected") }
 m,_,_=m.update(tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune{'b'}})
 m,_,_=m.update(tea.KeyMsg{Type:tea.KeyDown})
 m,_,_=m.update(tea.KeyMsg{Type:tea.KeySpace})
 if len(m.ids())!=1 { t.Fatal("blocked selected") }
 m.search="base";m.clamp()
 if len(m.visible())!=1 || m.cursor!=0 { t.Fatal("filter") }
 if !strings.Contains(m.view(),"Base") { t.Fatal("missing row") }
}
func TestEmptyPlan(t *testing.T) {
 m:=newModules(".",40,12);m.busy=false
 _,cmd,_:=m.update(tea.KeyMsg{Type:tea.KeyEnter})
 if cmd!=nil { t.Fatal("empty selection launched") }
}
