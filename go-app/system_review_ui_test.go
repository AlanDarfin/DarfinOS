package main
import("testing";"strings";tea "github.com/charmbracelet/bubbletea")
func TestAuthorizedReviewExplicitAndReadOnly(t *testing.T){
 _,plan:=panelFixture();m:=newModules(".",40,12);m.kind="native-removal";m.busy=false;m.plan=&modulePlan{Native:&plan,Denied:"blocked",Steps:[]string{"fixture"},Note:strings.Repeat("long review\n",30)}
 key:=tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune{'h'}}
 next,cmd,_:=m.update(key);if cmd!=nil||next.reviewCancel!=nil{t.Fatal("unread preview authorized")}
 m,_,_=m.update(tea.KeyMsg{Type:tea.KeyEnd});m,cmd,_=m.update(key);if cmd==nil||m.reviewCancel==nil||!m.busy||m.tx!=nil{t.Fatal("missing review-only command")}
 m,cmd,_=m.update(tea.KeyMsg{Type:tea.KeyEsc});if cmd!=nil||!m.busy{t.Fatal("cancel did not wait for result")}
 m,_,_=m.update(systemReviewResult{});if m.busy||m.reviewCancel!=nil||m.tx!=nil{t.Fatal("review created transaction")}
}
