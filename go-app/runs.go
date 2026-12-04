package main

import (
 "encoding/json"
 "fmt"
 "os"
 "path/filepath"
 "regexp"
 "strings"
 "time"
 tea "github.com/charmbracelet/bubbletea"
)

type runRecord struct {
 Schema int `json:"schema"`
 State string `json:"state"`
 Selected []string `json:"selected"`
 Statuses map[string]string `json:"statuses"`
 ExitCode *int `json:"exit_code"`
}
var journalName=regexp.MustCompile(`^run-[0-9TZ]+\.json$`)
func readRuns(dir string) ([]string,error) {
 entries,err:=os.ReadDir(dir)
 if os.IsNotExist(err) { return nil,nil }; if err!=nil { return nil,err }
 names:=[]string{}
 for i:=len(entries)-1;i>=0 && len(names)<100;i-- { e:=entries[i]; if e.Type().IsRegular() && journalName.MatchString(e.Name()) { names=append(names,e.Name()) } }
 return names,nil
}
func readRun(dir,name string)(runRecord,error) {
 var r runRecord
 if !journalName.MatchString(name) { return r,fmt.Errorf("registro inválido") }
 path:=filepath.Join(dir,name);st,err:=os.Lstat(path)
 if err!=nil { return r,err }; if !st.Mode().IsRegular() || st.Size()>4*1024*1024 { return r,fmt.Errorf("registro inválido ou muito grande") }
 raw,err:=os.ReadFile(path);if err!=nil{return r,err}
 if err=json.Unmarshal(raw,&r);err!=nil{return r,err}
 if r.Schema!=1 || len(r.Selected)>500 { return r,fmt.Errorf("registro incompatível") };return r,nil
}
type runTick struct { id int64 }
type runSnapshot struct { id int64; names []string; name string; record runRecord; err error }
type runMonitor struct { width,height,offset,index int; id int64; prefs uiPrefs; dir,name string; names []string; record runRecord; err error }
func newRunMonitor(w,h int,p uiPrefs) runMonitor {
 home,_:=os.UserHomeDir();return runMonitor{width:w,height:h,prefs:p,dir:filepath.Join(home,".local/state/darfinos-tui/runs"),id:time.Now().UnixNano()}
}
func (m runMonitor) refresh() tea.Cmd {
 return func() tea.Msg {
  names,err:=readRuns(m.dir);s:=runSnapshot{id:m.id,names:names,err:err}
  if err!=nil || len(names)==0 {return s}
  idx:=0
  if m.index>0 && m.name!="" { for i,n:=range names { if n==m.name { idx=i;break } } }
  s.name=names[idx];s.record,s.err=readRun(m.dir,s.name);return s
 }
}
func (m runMonitor) tick() tea.Cmd { return tea.Tick(time.Second,func(time.Time)tea.Msg{return runTick{m.id}}) }
func (m runMonitor) update(msg tea.Msg)(runMonitor,tea.Cmd,bool) {
 switch v:=msg.(type) {
 case tea.WindowSizeMsg: m.width,m.height=v.Width,v.Height
 case runTick: if v.id==m.id{return m,m.refresh(),false}
 case runSnapshot:
  if v.id!=m.id{return m,nil,false}
  m.names,m.name,m.record,m.err=v.names,v.name,v.record,v.err
  for i,n:=range m.names {if n==m.name {m.index=i;break}}
  return m,m.tick(),false
 case tea.KeyMsg:
  switch v.String(){
  case "esc","q","ctrl+c":return m,nil,true
  case "up","k":m.offset=max(0,m.offset-1)
  case "down","j":m.offset=min(max(0,len(m.record.Selected)-max(1,m.height-5)),m.offset+1)
  case "left","right":
   if len(m.names)>0 { if v.String()=="left" {m.index=min(len(m.names)-1,m.index+1)} else {m.index=max(0,m.index-1)};m.name=m.names[m.index];m.record,m.err=readRun(m.dir,m.name);m.offset=0 }
  }
 }
 return m,nil,false
}
func (m runMonitor) view() string {
 w:=max(1,m.width);p:=paletteFor(m.prefs.Theme)
 var b strings.Builder
 b.WriteString(p.title().Render(fit(m.prefs.iconPrefix("history")+"Progresso e histórico",w))+"\n")
 if m.height<5 {return b.String()+fit("Esc voltar",w)}
 if m.err!=nil{return b.String()+fit(safeText(m.err.Error()),w)+"\nEsc voltar"}
 if len(m.record.Selected)==0{return b.String()+fit("Nenhuma execução registrada.",w)+"\nEsc voltar"}
 done,failed:=0,0
 for _,name:=range m.record.Selected {switch m.record.Statuses[name]{case "DONE","ALREADY":done++;case "FAIL":failed++}}
 total:=len(m.record.Selected);barWidth:=max(1,min(18,w-10));filled:=done*barWidth/max(1,total)
 b.WriteString(fit(fmt.Sprintf("%s · %d/%d · %d falhas",m.record.State,done,total,failed),w)+"\n")
 b.WriteString(p.title().Render(fit(strings.Repeat("=",filled)+strings.Repeat("-",barWidth-filled),w))+"\n")
 start:=min(m.offset,max(0,total-max(1,m.height-5)))
 for _,name:=range m.record.Selected[start:min(total,start+max(1,m.height-5))]{
  b.WriteString(fit(m.prefs.iconPrefix(runIcon(m.record.Statuses[name]))+safeText(m.record.Statuses[name]+" "+name),w)+"\n")
 }
 b.WriteString(p.muted().Render(fit("←→ Execução · ↑↓ Rolar · Esc",w)))
 return b.String()
}
