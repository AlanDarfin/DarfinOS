package main

import (
 "strings"
 "testing"
 tea "github.com/charmbracelet/bubbletea"
)

func TestRoutes(t *testing.T) {
 for _,mobile:=range []bool{false,true} {
  found:=false
  for _,r:=range routes(mobile) { if len(r.args)>0 && r.args[0]=="mobile-home" { found=true } }
  if found!=mobile { t.Fatal("mobile route mismatch") }
 }
}
func TestSafeText(t *testing.T) {
 if strings.Contains(safeText("\x1b[31mhello"),"\x1b") { t.Fatal("escape leaked") }
}
func TestNavigation(t *testing.T) {
 m:=model{items:routes(false),width:30,height:8}
 for i:=0;i<50;i++ {
  next,_:=m.Update(tea.KeyMsg{Type:tea.KeyDown})
  m=next.(model)
 }
 if m.cursor!=len(m.items)-1 || m.top>m.cursor { t.Fatal("cursor bounds") }
 if !strings.Contains(m.View(),"Manutenção") { t.Fatal("selected entry hidden") }
}
func TestCommandNoShell(t *testing.T) {
 r:=route{"","darfinos_indie.py",[]string{"plan","a; echo b"},false}
 cmd:=command("/tmp/backend",r)
 if cmd.Args[3]!="a; echo b" || cmd.Dir!="/tmp/backend" { t.Fatal("argument changed") }
}
