package main

import (
 "context"
 "encoding/json"
 "fmt"
 "os"
 "path/filepath"
 "strings"
 "time"

 "github.com/AlanDarfin/DarfinOS/go-app/internal/workspace"
 tea "github.com/charmbracelet/bubbletea"
)

type workspaceSnapshot struct {
 Files workspace.Listing
 Git workspace.GitStatus
 Obsidian workspace.ObsidianStatus
}
func inspectWorkspace(dir, query string)(workspaceSnapshot,error){
 ctx,cancel:=context.WithTimeout(context.Background(),8*time.Second)
 defer cancel()
 list,err:=workspace.List(ctx,dir,query)
 if err!=nil{return workspaceSnapshot{},err}
 home,_:=os.UserHomeDir()
 return workspaceSnapshot{list,workspace.Git(ctx,list.Directory),workspace.Obsidian(home)},nil
}
type workspaceLoaded struct{ data workspaceSnapshot; err error }
type workspacePanel struct {
 width,height,cursor,top int
 prefs uiPrefs
 dir,query,input,notice string
 editing,busy bool
 data workspaceSnapshot
}
func newWorkspacePanel(w,h int,prefs uiPrefs)workspacePanel{
 dir,err:=os.Getwd()
 if err!=nil{dir,_=os.UserHomeDir()}
 return workspacePanel{width:w,height:h,prefs:prefs,dir:dir,busy:true}
}
func(p workspacePanel)load()tea.Cmd{
 return func()tea.Msg{data,err:=inspectWorkspace(p.dir,p.query);return workspaceLoaded{data,err}}
}
func(p workspacePanel)page()int{return max(1,p.height-8)}
func(p *workspacePanel)clamp(){
 p.cursor=max(0,min(p.cursor,len(p.data.Files.Entries)-1))
 if p.cursor<p.top{p.top=p.cursor}
 if p.cursor>=p.top+p.page(){p.top=p.cursor-p.page()+1}
}
func(p workspacePanel)reload(dir,query string)(workspacePanel,tea.Cmd,bool){
 p.dir,p.query,p.cursor,p.top,p.busy,p.notice=dir,query,0,0,true,""
 return p,p.load(),false
}
func(p workspacePanel)update(msg tea.Msg)(workspacePanel,tea.Cmd,bool){
 switch v:=msg.(type){
 case workspaceLoaded:
  p.busy=false
  if v.err!=nil{
   p.notice="Não foi possível listar: "+safeText(v.err.Error())
   if p.data.Files.Directory!=""{p.dir,p.query=p.data.Files.Directory,p.data.Files.Query}
  }else{p.data=v.data;p.dir=v.data.Files.Directory;p.clamp()}
 case tea.WindowSizeMsg:
  p.width,p.height=v.Width,v.Height;p.clamp()
 case tea.MouseMsg:
  if !p.busy&&!p.editing{
   switch v.Button{case tea.MouseButtonWheelUp:p.cursor-=3;case tea.MouseButtonWheelDown:p.cursor+=3}
   p.clamp()
  }
 case tea.KeyMsg:
  key:=v.String()
  if p.busy{return p,nil,false}
  if p.editing{
   switch v.Type{
   case tea.KeyEsc,tea.KeyCtrlC:p.editing=false
   case tea.KeyEnter:p.editing=false;return p.reload(p.dir,p.input)
   case tea.KeyBackspace:r:=[]rune(p.input);if len(r)>0{p.input=string(r[:len(r)-1])}
   case tea.KeyRunes:if len([]rune(p.input))+len(v.Runes)<=200{p.input+=string(v.Runes)}
   case tea.KeySpace:if len([]rune(p.input))<200{p.input+=" "}
   }
   return p,nil,false
  }
  switch key{
  case "esc","q","ctrl+c":return p,nil,true
  case "/":p.editing=true;p.input=p.query
  case "r":return p.reload(p.dir,p.query)
  case "backspace","left":
   if p.query!=""{return p.reload(p.dir,"")}
   return p.reload(filepath.Dir(p.dir),"")
  case "home":p.cursor=0
  case "end":p.cursor=len(p.data.Files.Entries)-1
  case "up","k":p.cursor--
  case "down","j":p.cursor++
  case "pgup":p.cursor-=p.page()
  case "pgdown":p.cursor+=p.page()
  case "enter","right":
   if p.cursor>=0&&p.cursor<len(p.data.Files.Entries){
    e:=p.data.Files.Entries[p.cursor]
    if e.Directory&&!e.Symlink{return p.reload(e.Path,"")}
    p.notice="Arquivo: "+safeText(strings.ReplaceAll(e.Path,"\n"," "))
   }
  }
  p.clamp()
 }
 return p,nil,false
}
func workspaceLine(s string)string{return safeText(strings.NewReplacer("\n"," ","\r"," ","\t"," ").Replace(s))}
func(p workspacePanel)view()string{
 w:=max(1,p.width);colors:=paletteFor(p.prefs.Theme)
 var b strings.Builder
 line:=func(s string){b.WriteString(fit(workspaceLine(s),w)+"\n")}
 b.WriteString(colors.title().Render(fit("DarfinOS | Workspace",w))+"\n")
 if p.height<5{return b.String()+fit("Amplie o terminal · Esc voltar",w)}
 line(p.dir)
 g:=p.data.Git
 git:="Git: "+g.State
 if g.State=="ok"{git=fmt.Sprintf("Git: %s · %d alterações",g.Branch,g.Changes)}
 line(git)
 o:=p.data.Obsidian
 obs:="Obsidian CLI: não detectado"
 if o.Registered!=""{obs="Obsidian CLI: registro detectado"}else if o.Executable!=""{obs="Obsidian: executável detectado (CLI não confirmado)"}
 line(obs)
 if p.editing{line("Busca: "+p.input+"▏")}else if p.busy{line("Consultando…")}else{line(fmt.Sprintf("%d itens · busca: %s",len(p.data.Files.Entries),p.query))}
 if p.height>=8{
  for i:=p.top;i<min(len(p.data.Files.Entries),p.top+p.page());i++{
   e:=p.data.Files.Entries[i];kind:="  "
   if e.Project{kind="G "}else if e.Directory{kind="/ "}else if e.Symlink{kind="@ "}
   label:=e.Name
   if p.query!=""{if rel,err:=filepath.Rel(p.dir,e.Path);err==nil{label=rel}}
   row:=fit(workspaceLine(p.prefs.cursorPrefix(i==p.cursor)+kind+label),w)
   if i==p.cursor{row=colors.selected().Render(row)}
   b.WriteString(row+"\n")
  }
  note:=p.notice
  if note==""&&(p.data.Files.Truncated||p.data.Files.Skipped>0){note="Busca limitada ou diretórios inacessíveis."}
  line(note)
  line("↑↓ Enter · / busca · ← pai · R atualizar")
 }
 return b.String()+fit("Esc voltar · sem execução de arquivos",w)
}
func workspaceObsidianReport()result{
 home,_:=os.UserHomeDir();o:=workspace.Obsidian(home)
 return result{text:fmt.Sprintf("Obsidian CLI\nRegistro: %s\nExecutável: %s\n%s",o.Registered,o.Executable,o.Note)}
}
func workspaceCLI(args []string)int{
 usage:=func(){fmt.Println("darfinos workspace list [DIR] | search QUERY [DIR] | git [DIR] | obsidian")}
 if len(args)==0||args[0]=="help"{usage();return 0}
 dir,err:=os.Getwd();if err!=nil{fmt.Fprintln(os.Stderr,err);return 1}
 var value any
 switch args[0]{
 case "list","search":
  query:="";rest:=args[1:]
  if args[0]=="search"{if len(rest)==0||strings.TrimSpace(rest[0])==""||len([]rune(rest[0]))>200{usage();return 2};query=rest[0];rest=rest[1:]}
  if len(rest)>1{usage();return 2};if len(rest)==1{dir=rest[0]}
  data,e:=inspectWorkspace(dir,query);if e!=nil{fmt.Fprintln(os.Stderr,e);return 1};value=data
 case "git":
  if len(args)>2{usage();return 2};if len(args)==2{dir=args[1]}
  dir,e:=filepath.Abs(dir);if e!=nil{fmt.Fprintln(os.Stderr,e);return 1}
  value=workspace.Git(context.Background(),dir)
 case "obsidian":
  if len(args)!=1{usage();return 2};home,_:=os.UserHomeDir();value=workspace.Obsidian(home)
 default:usage();return 2
 }
 enc:=json.NewEncoder(os.Stdout);enc.SetIndent("","  ")
 if err:=enc.Encode(value);err!=nil{fmt.Fprintln(os.Stderr,err);return 1};return 0
}
