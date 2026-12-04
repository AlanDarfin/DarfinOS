package main

import (
 "context"
 "encoding/json"
 "fmt"
 "os/exec"
 "sort"
 "strings"
 "time"
 "unicode/utf8"

 tea "github.com/charmbracelet/bubbletea"
 "github.com/charmbracelet/lipgloss"
)

type moduleStep struct {
 ID, Title, Description, Group, Blocked, Warning string
 Dependencies, Packages []string
}
type moduleCatalog struct {
 Schema int
 Distribution string
 Steps []moduleStep
}
type modulePlan struct {
 Schema int
 Distribution, Token, Note string
 Requested, Steps, Added []string
 Warnings map[string]string
 Packages map[string][]string
}
type catalogMsg struct { catalog moduleCatalog; err error }
type planMsg struct { plan modulePlan; err error }
type moduleExit struct { err error }

func bridge(root string,args ...string) ([]byte,error) {
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second)
 defer cancel()
 cmd:=exec.CommandContext(ctx,"python3",append([]string{"darfinos_go_bridge.py"},args...)...)
 cmd.Dir=root
 raw,err:=cmd.Output()
 if err!=nil {
  if e,ok:=err.(*exec.ExitError);ok { return nil,fmt.Errorf("%w: %s",err,safeText(string(e.Stderr))) }
  return nil,err
 }
 if len(raw)>4*1024*1024 { return nil,fmt.Errorf("resposta muito grande") }
 return raw,nil
}
func loadModules(root string) tea.Cmd {
 return func() tea.Msg {
  var c moduleCatalog
  raw,err:=bridge(root,"catalog")
  if err==nil { err=json.Unmarshal(raw,&c) }
  if err==nil && (c.Schema!=1 || len(c.Steps)==0) { err=fmt.Errorf("catálogo incompatível") }
  return catalogMsg{c,err}
 }
}
func requestPlan(root string,ids []string) tea.Cmd {
 return func() tea.Msg {
  var p modulePlan
  raw,err:=bridge(root,append([]string{"plan"},ids...)...)
  if err==nil { err=json.Unmarshal(raw,&p) }
  if err==nil && (p.Schema!=1 || p.Token=="" || len(p.Steps)==0) { err=fmt.Errorf("plano incompatível") }
  return planMsg{p,err}
 }
}
type moduleModel struct {
 root string
 width,height,cursor,top,offset int
 catalog moduleCatalog
 selected map[string]bool
 search, notice, detail string
 editing,onlySelected,busy bool
 plan *modulePlan
}
func newModules(root string,w,h int) moduleModel {
 return moduleModel{root:root,width:w,height:h,selected:map[string]bool{},busy:true,notice:"Carregando módulos..."}
}
func (m moduleModel) visible() []moduleStep {
 var out []moduleStep
 q:=strings.ToLower(strings.TrimSpace(m.search))
 for _,s:=range m.catalog.Steps {
  if m.onlySelected && !m.selected[s.ID] { continue }
  if strings.Contains(strings.ToLower(s.ID+" "+s.Title+" "+s.Description+" "+s.Group+" "+strings.Join(s.Packages," ")),q) { out=append(out,s) }
 }
 return out
}
func (m moduleModel) ids() []string {
 var ids []string
 for id,yes:=range m.selected { if yes { ids=append(ids,id) } }
 sort.Strings(ids)
 return ids
}
func (m moduleModel) page() int { return max(1,m.height-7) }
func (m *moduleModel) clamp() {
 m.cursor=min(max(0,m.cursor),max(0,len(m.visible())-1))
 m.top=min(m.top,m.cursor)
 if m.cursor>=m.top+m.page() { m.top=m.cursor-m.page()+1 }
}
func (m moduleModel) update(msg tea.Msg) (moduleModel,tea.Cmd,bool) {
 switch v:=msg.(type) {
 case tea.WindowSizeMsg:
  m.width,m.height=v.Width,v.Height
 case catalogMsg:
  m.busy=false; m.notice=""
  if v.err!=nil { m.notice=v.err.Error() } else { m.catalog=v.catalog }
 case planMsg:
  m.busy=false; m.notice=""
  if v.err!=nil { m.notice=v.err.Error() } else { m.plan=&v.plan; m.offset=0 }
 case moduleExit:
  m.busy=false; m.plan=nil; m.offset=0
  if v.err!=nil { m.notice=v.err.Error() } else { m.notice="Processo encerrado; consulte histórico para confirmar o resultado." }
 case tea.KeyMsg:
  k:=v.String()
  if m.busy { return m,nil,false }
  if m.editing {
   switch k {
   case "esc","enter": m.editing=false
   case "backspace": if len(m.search)>0 { _,n:=utf8.DecodeLastRuneInString(m.search);m.search=m.search[:len(m.search)-n] }
   default: if v.Type==tea.KeyRunes && len(m.search)<200 { m.search+=string(v.Runes) }
   }
   m.cursor,m.top=0,0
  } else if m.plan!=nil || m.detail!="" {
   switch k {
   case "esc","backspace": m.plan=nil; m.detail=""; m.offset=0
   case "up","k": m.offset=max(0,m.offset-1)
   case "down","j": m.offset=min(max(0,len(m.detailLines())-m.page()),m.offset+1)
   case "pgup": m.offset=max(0,m.offset-m.page())
   case "pgdown": m.offset=min(max(0,len(m.detailLines())-m.page()),m.offset+m.page())
   case "enter":
    if m.plan!=nil {
     args:=append([]string{"darfinos_go_bridge.py","apply","--token",m.plan.Token},m.plan.Requested...)
     cmd:=exec.Command("python3",args...);cmd.Dir=m.root
     m.busy=true
     return m,tea.ExecProcess(cmd,func(err error) tea.Msg{return moduleExit{err}}),false
    }
   }
  } else {
   rows:=m.visible()
   switch k {
   case "esc","q","ctrl+c": return m,nil,true
   case "/": m.editing=true
   case "s": m.onlySelected=!m.onlySelected;m.cursor,m.top=0,0
   case "up","k": m.cursor--
   case "down","j": m.cursor++
   case "pgup": m.cursor-=m.page()
   case "pgdown": m.cursor+=m.page()
   case "r": m.busy=true; m.selected=map[string]bool{}; return m,loadModules(m.root),false
   case " ":
    if len(rows)>0 {
     step:=rows[m.cursor]
     if step.Blocked!="" { m.notice=step.Blocked } else { m.selected[step.ID]=!m.selected[step.ID];m.notice="" }
    }
   case "i":
    if len(rows)>0 {
     s:=rows[m.cursor]
     m.detail=s.Title+" ["+s.ID+"]\n"+s.Description+"\nGrupo: "+s.Group+"\nDependências: "+strings.Join(s.Dependencies,", ")+"\nBloqueio: "+s.Blocked+"\nAviso: "+s.Warning+"\nPacotes (prévia parcial):\n"+strings.Join(s.Packages,"\n")
     m.offset=0
    }
   case "enter","p":
    ids:=m.ids()
    if len(ids)==0 { m.notice="Selecione ao menos um módulo com Espaço." } else { m.busy=true;m.notice="Calculando plano...";return m,requestPlan(m.root,ids),false }
   }
  }
 }
 m.clamp()
 return m,nil,false
}
func (m moduleModel) detailLines() []string {
 s:=m.detail
 if m.plan!=nil {
  p:=m.plan
  var b strings.Builder
  fmt.Fprintf(&b,"Plano · %s\n%s\nDependências adicionadas: %s\n",p.Distribution,p.Note,strings.Join(p.Added,", "))
  for _,id:=range p.Steps {
   fmt.Fprintf(&b,"\n• %s\n",id)
   if warning:=p.Warnings[id];warning!="" { fmt.Fprintf(&b,"  Aviso: %s\n",warning) }
   for _,pkg:=range p.Packages[id] { fmt.Fprintf(&b,"  %s\n",pkg) }
  }
  s=b.String()
 }
 return model{width:m.width,output:safeText(s)}.lines()
}
func (m moduleModel) view() string {
 w:=max(1,m.width)
 title:=lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#fabd2f"))
 muted:=lipgloss.NewStyle().Foreground(lipgloss.Color("#a89984"))
 var b strings.Builder
 b.WriteString(title.Render(fit("ϟ DarfinOS | Módulos",w))+"\n")
 if m.height<6 { return b.String()+fit("Amplie o terminal",w) }
 b.WriteString(fit(fmt.Sprintf("%s · %d selecionados",m.catalog.Distribution,len(m.ids())),w)+"\n")
 if m.plan!=nil || m.detail!="" {
  lines:=m.detailLines()
  start:=min(m.offset,max(0,len(lines)-m.page()))
  for _,line:=range lines[start:min(len(lines),start+m.page())] { b.WriteString(fit(line,w)+"\n") }
 } else {
  search:=m.search
  if m.editing { search+="▏" }
  b.WriteString(fit("Busca: "+safeText(search),w)+"\n")
  rows:=m.visible()
  start:=min(m.top,len(rows))
  for i:=start;i<min(len(rows),start+m.page());i++ {
   s:=rows[i]; mark:="[ ]"
   if m.selected[s.ID] { mark="[x]" }
   if s.Blocked!="" { mark="[-]" }
   prefix:="  ";if i==m.cursor { prefix="› " }
   line:=fit(prefix+mark+" "+safeText(s.Title),w)
   if i==m.cursor { line=title.Render(line) }
   b.WriteString(line+"\n")
  }
 }
 b.WriteString(muted.Render(fit(safeText(strings.ReplaceAll(m.notice,"\n"," ")),w))+"\n")
 footer:="Espaço marcar · / busca · I info · Enter plano"
 if m.plan!=nil { footer="Enter confirmar no backend · Esc voltar" } else if m.detail!="" { footer="↑↓ rolar · Esc voltar" }
 b.WriteString(muted.Render(fit(footer,w))+"\n"+muted.Render(fit("S selecionados · R recarregar · Esc voltar",w)))
 return b.String()
}
