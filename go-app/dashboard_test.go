package main
import(
 "testing"
 "strings"
 "os"
 "path/filepath"
 tea "github.com/charmbracelet/bubbletea"
 "github.com/charmbracelet/lipgloss"
)
func TestSuiteDashboardNavigation(t *testing.T){
 for _,mobile:=range []bool{false,true}{
  m:=model{items:sectionRoutes(mobile),grouped:true,mobile:mobile,section:-1,width:48,height:20,prefs:uiPrefs{Theme:"gruvbox"}}
  if len(m.items)<4||len(m.items)>6{t.Fatal("section count",len(m.items))}
  next,cmd:=m.Update(tea.KeyMsg{Type:tea.KeyEnter});m=next.(model)
  if cmd!=nil||m.section!=0||len(m.items)<2{t.Fatal("submenu missing")}
  next,_=m.Update(tea.KeyMsg{Type:tea.KeyEsc});m=next.(model);if m.section!=-1{t.Fatal("back missing")}
  for _,size:=range [][2]int{{32,8},{48,20},{80,24},{120,40}}{
   m.width,m.height=size[0],size[1];m.smallArt="art\n\n\n";m.art="ART"
   lines:=strings.Split(m.View(),"\n")
   if len(lines)>m.height{t.Fatal("height",size,len(lines))}
   for _,line:=range lines{if lipgloss.Width(line)>m.width{t.Fatal("width",size,line)}}
   if size[0]==48&&!strings.Contains(m.View(),"art"){t.Fatal("compact art hidden")}
  }
 }
}
func TestPresetBlockedAndComparison(t *testing.T){
 m:=newModules(".",48,18);m.busy=false
 m.catalog=moduleCatalog{Presets:map[string][]string{"a":{"base"}},PresetInfo:map[string]struct{Description,Blocked string;Declared []string}{"b":{"B","unsupported",[]string{"base"}}},Steps:[]moduleStep{{ID:"base"}}}
 m.presetMenu=true;m.presetIndex=1
 next,cmd,_:=m.update(tea.KeyMsg{Type:tea.KeyEnter})
 if cmd!=nil||!next.presetMenu||len(next.ids())!=0{t.Fatal("blocked preset selected")}
 if !strings.Contains(m.comparePreset("a"),"base"){t.Fatal("comparison missing")}
}
func TestThemeReviewRequiresConfirmation(t *testing.T){
 m:=newModules(".",48,18);m.kind="styles";m.busy=false;m.plan=&modulePlan{Token:"token",Requested:[]string{"terminal"},Steps:[]string{"terminal"},Note:strings.Repeat("line\n",80)}
 _,cmd,_:=m.update(tea.KeyMsg{Type:tea.KeyEnter});if cmd!=nil{t.Fatal("unconfirmed apply")}
 m,_,_=m.update(tea.KeyMsg{Type:tea.KeyEnd})
 m,_,_=m.update(tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune{'a'}})
 if !m.userConfirm{t.Fatal("confirmation missing")}
 m,cmd,_=m.update(tea.KeyMsg{Type:tea.KeyEnter});if cmd==nil||!m.userRunning{t.Fatal("apply missing")}
 _,cmd,_=m.update(tea.KeyMsg{Type:tea.KeyCtrlC});if cmd!=nil{t.Fatal("write interrupted")}
}
func TestSavedSelectionsPreserveLegacy(t *testing.T){
 home:=t.TempDir();t.Setenv("HOME",home);t.Setenv("XDG_CONFIG_HOME",filepath.Join(home,"isolated"))
 old:=filepath.Join(home,".config/darfinos-tui/profiles");if e:=os.MkdirAll(old,0700);e!=nil{t.Fatal(e)}
 if e:=os.WriteFile(filepath.Join(old,"antigo.json"),[]byte(`{"selected":["base"],"yes":true,"version":1}`),0600);e!=nil{t.Fatal(e)}
 if e:=saveSelection("meu",[]string{"base"});e!=nil{t.Fatal(e)}
 if e:=saveSelection("meu",[]string{"other"});e==nil{t.Fatal("overwritten")}
 rows,e:=listSelections();if e!=nil||len(rows)!=2{t.Fatal(rows,e)}
 if !rows[1].Legacy||deleteSelection(rows[1])==nil{t.Fatal("legacy removed")}
 if e:=deleteSelection(rows[0]);e!=nil{t.Fatal(e)}
 if _,e:=os.Stat(filepath.Join(old,"antigo.json"));e!=nil{t.Fatal(e)}
}
func TestChafaReal(t *testing.T){
 if os.Getenv("DARFINOS_TEST_CHAFA")!="1"{t.Skip("requires chafa")}
 msg:=loadArt("..")().(artMsg)
 if !msg.chafa||msg.text==""||msg.small==""{t.Fatal("Chafa banner failed")}
 if len(strings.Split(msg.small,"\n"))!=4{t.Fatal("compact banner height")}
}
