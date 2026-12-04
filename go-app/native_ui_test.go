package main
import (
 "context"
 "strings"
 "testing"
 "errors"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
 tea "github.com/charmbracelet/bubbletea"
)
type fakeNative struct{kind string}
func (f fakeNative)Plan(context.Context,string)(suite.Plan,error){return suite.Plan{Profile:suite.ProfileID,Target:"/home/test/.config/i3/config",Content:[]byte("set $mod Mod4")},nil}
func (f fakeNative)UndoPlan(context.Context,string)(suite.Plan,error){return suite.Plan{},nil}
func (f fakeNative)History()([]suite.Record,error){return nil,nil}
func (f fakeNative)Run(ctx context.Context,p suite.Plan,emit func(suite.Event))error{emit(suite.Event{Kind:"step",Message:"test",Progress:10});emit(suite.Event{Kind:f.kind,Message:f.kind,Final:true});if f.kind!="success"{return errors.New(f.kind)};return nil}
func TestNativeUIOutcomes(t *testing.T){
 for _,kind:=range []string{"success","error","cancelled","permission"}{t.Run(kind,func(t *testing.T){
  p:=newNativePanel(fakeNative{kind},36,10,uiPrefs{Theme:"mono",Icons:"ascii"})
  p,cmd,_:=p.update(tea.KeyMsg{Type:tea.KeyEnter});p,_,_=p.update(cmd());if p.screen!="review"{t.Fatal(p.screen)}
  p,cmd,_=p.update(tea.KeyMsg{Type:tea.KeyEnter});p,cmd,_=p.update(cmd())
  for cmd!=nil{p,cmd,_=p.update(cmd())}
  if p.running||p.screen!="result"||!strings.Contains(p.view(),kind){t.Fatal(p.view())}
 })}
}
func TestNativeResizeAndBack(t *testing.T){
 p:=newNativePanel(fakeNative{"success"},36,10,uiPrefs{Theme:"mono",Icons:"ascii"})
 p,cmd,_:=p.update(tea.KeyMsg{Type:tea.KeyEnter});p,_,_=p.update(cmd())
 p,_,_=p.update(tea.WindowSizeMsg{Width:15,Height:4});_,cmd,_=p.update(tea.KeyMsg{Type:tea.KeyEnter});if cmd!=nil{t.Fatal("hidden confirmation")}
 p,_,_=p.update(tea.WindowSizeMsg{Width:30,Height:8});p,_,closed:=p.update(tea.KeyMsg{Type:tea.KeyEsc});if closed||p.screen!="select"{t.Fatal(p.screen)}
 _,_,closed=p.update(tea.KeyMsg{Type:tea.KeyEsc});if !closed{t.Fatal("cannot return")}
}
func TestLegacyCannotApply(t *testing.T){
 m:=newModules(".",40,12);m.busy=false;m.plan=&modulePlan{Token:"x",Requested:[]string{"base"}}
 _,cmd,_:=m.update(tea.KeyMsg{Type:tea.KeyEnter});if cmd!=nil{t.Fatal("legacy apply opened")}
 for _,args:=range [][]string{{"legacy"},{"tui","--preset"},{"suite","menu"},{"indie","install","foo"},{"control","style","apply"},{"obsidian","create"}}{if legacyCLIAllowed(args){t.Fatal(args)}}
}

func TestInteractiveRoutesNeverHandoff(t *testing.T){for _,mobile:=range []bool{false,true}{items:=routes(mobile);for i,r:=range items{if !r.interactive{continue};m:=model{items:items,cursor:i,width:80,height:24};next,cmd:=m.Update(tea.KeyMsg{Type:tea.KeyEnter});if cmd!=nil||!strings.Contains(next.(model).notice,"Indisponível"){t.Fatal(r)}}}}
func TestNativeJobSurvivesPanelExit(t *testing.T){p:=newNativePanel(fakeNative{"success"},40,12,uiPrefs{Theme:"mono",Icons:"ascii"});p.running=true;p.screen="running";m:=model{native:&p,nativeOpen:true,items:routes(false),width:40,height:12};next,_:=m.Update(tea.KeyMsg{Type:tea.KeyEsc});m=next.(model);if m.nativeOpen||!m.native.running{t.Fatal("job lost")};ch:=make(chan suite.Event);close(ch);next,cmd:=m.Update(nativeEventMsg{event:suite.Event{Kind:"success",Final:true},events:ch});m=next.(model);next,_=m.Update(cmd());m=next.(model);if m.native.running||m.native.screen!="result"{t.Fatal("completion lost")}}
