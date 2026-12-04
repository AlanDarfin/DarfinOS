package main

import (
 "context"
 "os"
 "path/filepath"
 "testing"
 "github.com/AlanDarfin/DarfinOS/go-app/internal/workspace"
 tea "github.com/charmbracelet/bubbletea"
)
func TestWorkspaceRouteAndNavigation(t *testing.T){
 for _,mobile:=range []bool{false,true}{
  items:=routes(mobile);found:=false
  for i,r:=range items{if len(r.args)==1&&r.args[0]=="workspace-native"{
   found=true;m:=model{items:items,cursor:i,width:80,height:24}
   next,cmd:=m.Update(tea.KeyMsg{Type:tea.KeyEnter})
   if cmd==nil||next.(model).workspace==nil||next.(model).modules!=nil{t.Fatal("not native")}
  }}
  if !found{t.Fatal("missing workspace")}
 }
 dir:=t.TempDir();child:=filepath.Join(dir,"project")
 if e:=os.Mkdir(child,0700);e!=nil{t.Fatal(e)}
 listing,e:=workspace.List(context.Background(),dir,"");if e!=nil{t.Fatal(e)}
 p:=newWorkspacePanel(80,24,uiPrefs{})
 p,_,_=p.update(workspaceLoaded{data:workspaceSnapshot{Files:listing}})
 p,cmd,closed:=p.update(tea.KeyMsg{Type:tea.KeyEnter})
 if closed||cmd==nil||p.dir!=child||!p.busy{t.Fatal("navigation failed")}
 p,_,_=p.update(tea.WindowSizeMsg{Width:32,Height:10})
 p,_,_=p.update(cmd())
 if p.busy||p.data.Files.Directory!=child{t.Fatal("load failed")}
 p,_,_=p.update(tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune{'/'}})
 if !p.editing{t.Fatal("search not focused")}
 p,_,_=p.update(tea.KeyMsg{Type:tea.KeyRunes,Runes:[]rune("notes")})
 p,cmd,_=p.update(tea.KeyMsg{Type:tea.KeyEnter})
 if p.query!="notes"||cmd==nil{t.Fatal("search not submitted")}
 p,_,_=p.update(cmd())
 _,_,closed=p.update(tea.KeyMsg{Type:tea.KeyEsc});if !closed{t.Fatal("return failed")}
}
