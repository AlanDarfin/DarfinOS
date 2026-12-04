package main
import (
 "testing"
 tea "github.com/charmbracelet/bubbletea"
)
func TestHiddenPlanCannotApply(t *testing.T) {
 m:=newModules(".",12,3);m.busy=false;m.plan=&modulePlan{Token:"token",Requested:[]string{"base"}}
 _,cmd,_:=m.update(tea.KeyMsg{Type:tea.KeyEnter})
 if cmd!=nil { t.Fatal("hidden plan applied") }
 _,cmd,_=m.update(tea.MouseMsg{X:0,Y:1,Button:tea.MouseButtonLeft,Action:tea.MouseActionPress})
 if cmd!=nil { t.Fatal("hidden plan touched") }
}
func TestSingleProfileSelection(t *testing.T) {
 m:=newModules(".",80,24);m.busy=false;m.kind="performance";m.catalog=moduleCatalog{Steps:[]moduleStep{{ID:"a"},{ID:"b"}}}
 m,_,_=m.update(tea.KeyMsg{Type:tea.KeySpace})
 m,_,_=m.update(tea.KeyMsg{Type:tea.KeyDown})
 m,_,_=m.update(tea.KeyMsg{Type:tea.KeySpace})
 if len(m.ids())!=1 || m.ids()[0]!="b" { t.Fatal(m.ids()) }
}
