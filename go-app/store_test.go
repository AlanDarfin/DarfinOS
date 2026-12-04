package main
import (
 "testing"
 tea "github.com/charmbracelet/bubbletea"
)
func TestStoreFilters(t *testing.T) {
 m:=newModules(".",50,15); m.kind="indie"
 m,_,_=m.update(catalogMsg{catalog:moduleCatalog{Schema:1,Distribution:"arch",Steps:[]moduleStep{{ID:"a",Group:"Terminal",Status:"installed"},{ID:"b",Group:"Gaming",Status:"not_detected"},{ID:"c",Group:"Gaming",Blocked:"blocked"}}}})
 m,_,_=m.update(tea.KeyMsg{Type:tea.KeyTab})
 if m.group!="Gaming" || len(m.visible())!=2 { t.Fatal("group filter") }
 m.group="";m.statusFilter=1
 if len(m.visible())!=1 || m.visible()[0].ID!="a" { t.Fatal("installed filter") }
 m.statusFilter=2
 if len(m.visible())!=1 || m.visible()[0].ID!="b" { t.Fatal("selectable filter") }
}
func TestDeniedStorePlan(t *testing.T) {
 m:=newModules(".",50,15);m.busy=false;m.kind="desktop"
 m.plan=&modulePlan{Denied:"missing"}
 _,cmd,_:=m.update(tea.KeyMsg{Type:tea.KeyEnter})
 if cmd!=nil { t.Fatal("blocked plan executed") }
}
