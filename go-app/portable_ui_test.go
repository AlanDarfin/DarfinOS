package main
import("os";"path/filepath";"strings";"testing";tea "github.com/charmbracelet/bubbletea")
func TestNativePortableExportImport(t *testing.T){
 p:=newNativePanel(fakeNative{"success"},80,20,uiPrefs{Theme:"mono"});path:=filepath.Join(t.TempDir(),"profile.json")
 p,_,_=p.update(tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune{'e'}});p,_,_=p.update(tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune(path)});p,cmd,_:=p.update(tea.KeyMsg{Type:tea.KeyEnter});if cmd==nil{t.Fatal("export missing")}
 p,_,_=p.update(cmd());if p.busy||!strings.Contains(p.notice,"exportado"){t.Fatal(p.notice)};if _,e:=os.Stat(path);e!=nil{t.Fatal(e)}
 p,_,_=p.update(tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune{'i'}});p,_,_=p.update(tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune(path)});p,cmd,_=p.update(tea.KeyMsg{Type:tea.KeyEnter});p,_,_=p.update(cmd());if p.screen!="review"||!p.imported||p.running{t.Fatal("import did not review")}
 p.height=8;p.plan.Content=[]byte(strings.Repeat("config line\n",30));_,cmd,_=p.update(tea.KeyMsg{Type:tea.KeyEnter});if cmd!=nil{t.Fatal("review skipped")}
 p,_,_=p.update(tea.KeyMsg{Type:tea.KeyEnd});p,cmd,_=p.update(tea.KeyMsg{Type:tea.KeyEnter});if cmd==nil||!p.running{t.Fatal("review cannot apply")}
}
