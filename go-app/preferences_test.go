package main
import (
 "testing"
 "strings"
 tea "github.com/charmbracelet/bubbletea"
)
func TestUIPrefs(t *testing.T) {
 t.Setenv("XDG_CONFIG_HOME",t.TempDir())
 p:=uiPrefs{Theme:"breeze",Layout:"compact",Icons:"ascii"}
 if err:=savePrefs(p);err!=nil { t.Fatal(err) }
 if got:=loadPrefs();got!=p { t.Fatal(got) }
 if err:=savePrefs(uiPrefs{Theme:"bad",Layout:"auto"});err==nil { t.Fatal("invalid theme") }
}
func TestCompactHeight(t *testing.T) {
 m:=model{items:routes(true),width:32,height:8,prefs:uiPrefs{Theme:"mono",Layout:"auto"}}
 if got:=len(strings.Split(m.View(),"\n"));got>8 { t.Fatal(got) }
 next,_:=m.Update(tea.KeyMsg{Type:tea.KeyEnd})
 if next.(model).cursor!=len(m.items)-1 { t.Fatal("end navigation") }
 c:=newModules(".",32,8);c.prefs=m.prefs;c.busy=false;c.catalog=moduleCatalog{Steps:[]moduleStep{{ID:"a",Title:"A"},{ID:"b",Title:"B"},{ID:"c",Title:"C"}}}
 if got:=len(strings.Split(c.view(),"\n"));got>8 { t.Fatal(got) }
}
func TestMouseSelection(t *testing.T) {
 m:=newModules(".",40,12);m.busy=false;m.catalog=moduleCatalog{Steps:[]moduleStep{{ID:"a",Title:"A"}}}
 m,_,_=m.update(tea.MouseMsg{X:3,Y:3,Button:tea.MouseButtonLeft,Action:tea.MouseActionPress})
 if !m.selected["a"] { t.Fatal("tap did not select") }
}

func TestTouchFooter(t *testing.T) {
 m:=newModules(".",40,12);m.busy=false;m.catalog=moduleCatalog{Steps:[]moduleStep{{ID:"a",Title:"A"}}}
 y:=len(strings.Split(m.view(),"\n"))-1
 m,_,_=m.update(tea.MouseMsg{X:23,Y:y,Button:tea.MouseButtonLeft,Action:tea.MouseActionPress})
 if !m.editing { t.Fatal("touch search not opened") }
}
