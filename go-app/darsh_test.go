package main
import("testing";"strings";"github.com/AlanDarfin/DarfinOS/go-app/internal/suite";tea "github.com/charmbracelet/bubbletea")
func TestDarshEnvironment(t *testing.T){
 out:=strings.Join(darshEnv([]string{"PATH=/usr/bin","BASH_ENV=/tmp/x","BASH_FUNC_test%%=evil","HISTFILE=/tmp/legacy","_DARSH_INITIALIZED=1","DARSH_PROFILE=old"},"plain",""),"\n")
 if strings.Contains(out,"evil")||strings.Contains(out,"BASH_ENV")||strings.Contains(out,"HISTFILE")||strings.Contains(out,"old")||!strings.Contains(out,"DARSH_HISTORY=")||!strings.Contains(out,"DARSH_PROFILE=plain"){t.Fatal(out)}
}
func TestDarshPolicy(t *testing.T){
 for _,id:=range []string{"arch","cachyos","omarchy","artix"}{if !darshEligible(suite.Platform{ID:id,Tools:map[string]bool{"pacman":true}}){t.Fatal(id)}}
 if darshEligible(suite.Platform{ID:"arch",Guest:true,Tools:map[string]bool{"pacman":true}}){t.Fatal("guest")}
 if darshEligible(suite.Platform{ID:"ubuntu",Tools:map[string]bool{"pacman":true}}){t.Fatal("unsupported")}
 if !darshEligible(suite.Platform{Mobile:true,Tools:map[string]bool{"pkg":true}}){t.Fatal("mobile")}
}
func TestDarshRouteIsReport(t *testing.T){
 for _,mobile:=range []bool{true,false}{items:=routes(mobile);found:=false;for i,r:=range items{if len(r.args)==1&&r.args[0]=="darsh-status"{found=true;m:=model{items:items,cursor:i,width:80,height:24};next,cmd:=m.Update(tea.KeyMsg{Type:tea.KeyEnter});if r.interactive||cmd==nil||!next.(model).viewing{t.Fatal(r)}}};if !found{t.Fatal("missing Darsh")}}
}
