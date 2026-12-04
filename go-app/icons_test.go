package main
import (
 "strings"
 "testing"
 "github.com/charmbracelet/lipgloss"
 tea "github.com/charmbracelet/bubbletea"
)
func TestIconModes(t *testing.T) {
 p:=uiPrefs{Icons:"nerd"}
 if p.iconPrefix("home")!="\uf015 " {t.Fatal("missing Nerd glyph")}
 p.Icons="ascii";if p.iconPrefix("home")!="H " || p.selectionMark(true,false)!="[x]" {t.Fatal("ascii fallback")}
 p.Icons="off";if p.iconPrefix("home")!="" {t.Fatal("icons not hidden")}
 for _,mobile:=range []bool{true,false}{for _,r:=range routes(mobile){if _,ok:=uiIcons[routeIcon(r)];!ok{t.Fatal(r.title)}}}
}
func TestIconPreferencesAndCompactRendering(t *testing.T){
 t.Setenv("XDG_CONFIG_HOME",t.TempDir())
 m:=model{width:32,height:10,items:routes(true),prefs:loadPrefs()}
 if m.prefs.iconMode()!="nerd"{t.Fatal("default")}
 next,_:=m.Update(tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune{'i'}})
 m=next.(model)
 if loadPrefs().Icons!="ascii"{t.Fatal("preference not persisted")}
 for _,mode:=range iconModes {
  m.prefs.Icons=mode
  view:=m.View()
  for _,line:=range strings.Split(view,"\n"){if lipgloss.Width(line)>m.width {t.Fatal(mode,line)}}
  if mode!="nerd" {for _,r:=range view{if r>=0xe000&&r<=0xf8ff{t.Fatal("private-use glyph in fallback")}}}
 }
}
