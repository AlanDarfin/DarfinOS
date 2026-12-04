package main
import (
 "testing"
 "strings"
 tea "github.com/charmbracelet/bubbletea"
)
func TestNativePackagePreviewCannotApply(t *testing.T){
 m:=newModules(".",40,12);m.kind="native-packages";m.busy=false
 m.plan=&modulePlan{Schema:1,Token:"preview",Denied:"Somente prévia",Steps:[]string{"core/demo"}}
 if !strings.Contains(strings.Join(m.detailLines()," "),"Prévia nativa"){t.Fatal(m.detailLines())}
 _,cmd,_:=m.update(tea.KeyMsg{Type:tea.KeyEnter});if cmd!=nil{t.Fatal("preview executed")}
}
func TestNativePackageRoute(t *testing.T){found:=false;for _,r:=range routes(false){if len(r.args)>0&&r.args[0]=="native-packages"{found=true;if r.file!=""||r.interactive{t.Fatal(r)}}};if !found{t.Fatal("route absent")};for _,r:=range routes(true){if len(r.args)>0&&isPackageKind(r.args[0]){t.Fatal("host route in mobile")}}}

func TestUpgradeDoesNotIgnoreSelection(t *testing.T){m:=newModules(".",50,12);m.busy=false;m.kind="native-packages";m.selected["extra/demo"]=true;next,cmd,_:=m.update(tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune{'u'}});if cmd!=nil||!strings.Contains(next.notice,"Limpe"){t.Fatal("upgrade ignored selected targets")}}
