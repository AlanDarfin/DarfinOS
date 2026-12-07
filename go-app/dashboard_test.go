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

func TestActionPalette(t *testing.T){
 m:=model{items:sectionRoutes(false),grouped:true,section:-1,width:80,height:24,prefs:uiPrefs{Theme:"gruvbox"}}
 n,_:=m.Update(tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune{'/'}});m=n.(model)
 n,_=m.Update(tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune("obsidian")});m=n.(model)
 if m.section!=-2||len(m.items)!=1||m.items[0].args[0]!="workspace-obsidian"{t.Fatal(m.items)}
 n,_=m.Update(tea.KeyMsg{Type:tea.KeyEsc});m=n.(model);if m.section!=-1{t.Fatal("palette back")}
}
func TestModuleInspectionPane(t *testing.T){
 m:=newModules(".",96,24);m.prefs=uiPrefs{Theme:"gruvbox"};m.busy=false;m.catalog=moduleCatalog{Steps:[]moduleStep{{ID:"base",Title:"Base",Description:"Descrição contextual",Packages:[]string{"git"}}}}
 view:=m.view();if !strings.Contains(view,"INSPEÇÃO")||!strings.Contains(view,"Descrição contextual"){t.Fatal(view)}
 for _,l:=range strings.Split(view,"\n"){if lipgloss.Width(l)>m.width{t.Fatal("pane overflow",l)}}
 m.width=48;if strings.Contains(m.view(),"INSPEÇÃO"){t.Fatal("narrow layout")}
}
func TestDarshLauncherReview(t *testing.T){
 t.Setenv("HOME",t.TempDir())
 r:=darshReport{Distribution:"arch",Eligible:true,Launcher:"ausente"}
 p,e:=launcherPlanFrom(".",[]string{"install"},r);if e!=nil||p.Token==""{t.Fatal(p,e)}
 if _,e=launcherPlanFrom(".",[]string{"uninstall"},r);e==nil{t.Fatal("invalid action")}
 r.Launcher="externo; preservado";if _,e=launcherPlanFrom(".",[]string{"install"},r);e==nil{t.Fatal("external launcher allowed")}
}
func TestBannerWithoutChafa(t *testing.T){
 t.Setenv("PATH",t.TempDir());msg:=loadArt("..")().(artMsg)
 if msg.chafa||msg.text==""||msg.small==""{t.Fatal("fallback missing")}
}

func TestTermuxDashboardFooterStaysNavigationFocused(t *testing.T) {
	m := model{
		items: sectionRoutes(true), grouped: true, mobile: true, section: -1,
		width: 56, height: 22, prefs: uiPrefs{Theme: "gruvbox"},
	}
	view := m.View()
	if !strings.Contains(view, "↑↓ mover") || !strings.Contains(view, "Esc voltar") {
		t.Fatalf("mobile footer missing: %q", view)
	}
	if strings.Contains(view, "T/B/A/C/I") {
		t.Fatalf("desktop shortcuts leaked into Termux footer: %q", view)
	}
	for _, line := range strings.Split(view, "\n") {
		if lipgloss.Width(line) > m.width {
			t.Fatalf("mobile line exceeds terminal width: %q", line)
		}
	}
}

func TestTermuxUsesCompactLayoutEvenWhenTerminalReportsDesktopWidth(t *testing.T) {
	m := model{
		items: sectionRoutes(true), grouped: true, mobile: true, section: -1,
		width: 80, height: 24,
		prefs: uiPrefs{Theme: "gruvbox", Layout: "auto", Art: "off"},
	}
	view := m.View()
	if strings.Contains(view, "Seu Arch, minhas regras.") {
		t.Fatalf("Termux rendered the desktop subtitle: %q", view)
	}
	if got, want := m.pageSize(), 20; got != want {
		t.Fatalf("mobile page size = %d, want %d", got, want)
	}
	for _, line := range strings.Split(view, "\n") {
		if lipgloss.Width(line) > m.width {
			t.Fatalf("mobile line exceeds terminal width: %q", line)
		}
	}
}
