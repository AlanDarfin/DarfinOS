package main

import (
 "encoding/json"
 "fmt"
 "os"
 "path/filepath"
 "sort"
 "strings"
 "unicode"
 "unicode/utf8"
 tea "github.com/charmbracelet/bubbletea"
)
type savedSelection struct {Version int `json:"version"`;Selected []string `json:"selected"`}
type profileEntry struct{Name,Path string;Legacy bool}
func validProfileName(name string)bool{
 if name==""||utf8.RuneCountInString(name)>40{return false}
 for _,r:=range name{if !(unicode.IsLetter(r)||unicode.IsDigit(r)||r=='_'||r=='-'){return false}}
 return true
}
func selectionDirectory()(string,error){p,e:=prefsPath();if e!=nil{return "",e};return filepath.Join(filepath.Dir(p),"profiles"),nil}
func listSelections()([]profileEntry,error){
 dir,e:=selectionDirectory();if e!=nil{return nil,e}
 home,e:=os.UserHomeDir();if e!=nil{return nil,e}
 var rows []profileEntry
 for _,source:=range []struct{dir string;legacy bool}{{dir,false},{filepath.Join(home,".config/darfinos-tui/profiles"),true}}{
  entries,e:=os.ReadDir(source.dir);if os.IsNotExist(e){continue};if e!=nil{return nil,e}
  for _,entry:=range entries{
   name:=strings.TrimSuffix(entry.Name(),".json");if len(rows)>=200||!strings.HasSuffix(entry.Name(),".json")||!validProfileName(name)||!entry.Type().IsRegular(){continue}
   rows=append(rows,profileEntry{name,filepath.Join(source.dir,entry.Name()),source.legacy})
  }
 }
 sort.SliceStable(rows,func(i,j int)bool{if rows[i].Legacy!=rows[j].Legacy{return !rows[i].Legacy};return rows[i].Name<rows[j].Name})
 return rows,nil
}
func readSelection(p profileEntry)(savedSelection,error){
 var result savedSelection
 st,e:=os.Lstat(p.Path);if e!=nil{return result,e};if !st.Mode().IsRegular()||st.Size()>128*1024{return result,fmt.Errorf("perfil inválido")}
 b,e:=os.ReadFile(p.Path);if e!=nil{return result,e};if e=json.Unmarshal(b,&result);e!=nil{return result,e}
 if result.Version!=1||len(result.Selected)>1000{return result,fmt.Errorf("perfil incompatível")}
 return result,nil
}
func saveSelection(name string,ids []string)error{
 if !validProfileName(name)||len(ids)==0||len(ids)>1000{return fmt.Errorf("nome ou seleção inválida")}
 dir,e:=selectionDirectory();if e!=nil{return e};if e=os.MkdirAll(dir,0700);e!=nil{return e}
 f,e:=os.CreateTemp(dir,".profile-");if e!=nil{return e};defer os.Remove(f.Name())
 if e=json.NewEncoder(f).Encode(savedSelection{1,ids});e!=nil{f.Close();return e};if e=f.Sync();e!=nil{f.Close();return e};if e=f.Close();e!=nil{return e}
 // Never replace an existing profile silently.
 return os.Link(f.Name(),filepath.Join(dir,name+".json"))
}
func deleteSelection(p profileEntry)error{
 if p.Legacy||!validProfileName(p.Name){return fmt.Errorf("perfis antigos são somente leitura")}
 dir,e:=selectionDirectory();if e!=nil{return e};if p.Path!=filepath.Join(dir,p.Name+".json"){return fmt.Errorf("perfil inválido")}
 if _,e=readSelection(p);e!=nil{return e};return os.Remove(p.Path)
}
func(m *moduleModel)openProfileList(){
 rows,e:=listSelections();if e!=nil{m.notice=e.Error();return}
 m.profileMode="list";m.profileRows=rows;m.profileIndex=0;m.profileDelete=false;m.notice=""
}
func(m *moduleModel)profileKey(v tea.KeyMsg){
 k:=v.String()
 if k=="esc"{m.profileMode="";m.profileDelete=false;return}
 if m.profileMode=="save"{
  switch k{case "backspace":if len(m.profileName)>0{_,n:=utf8.DecodeLastRuneInString(m.profileName);m.profileName=m.profileName[:len(m.profileName)-n]}
  case "enter":if e:=saveSelection(m.profileName,m.ids());e!=nil{m.notice=e.Error()}else{m.notice="Perfil salvo: "+m.profileName;m.profileMode=""}
  default:if v.Type==tea.KeyRunes{candidate:=m.profileName+string(v.Runes);if validProfileName(candidate){m.profileName=candidate}}
  };return
 }
 if len(m.profileRows)==0{return}
 switch k{
 case "up","k":m.profileIndex=max(0,m.profileIndex-1);m.profileDelete=false
 case "down","j":m.profileIndex=min(len(m.profileRows)-1,m.profileIndex+1);m.profileDelete=false
 case "x":
  if m.profileDelete{if e:=deleteSelection(m.profileRows[m.profileIndex]);e!=nil{m.notice=e.Error()}else{m.openProfileList();m.notice="Perfil excluído."};m.profileDelete=false
  }else if m.profileRows[m.profileIndex].Legacy{m.notice="Perfil antigo somente leitura."}else{m.profileDelete=true;m.notice="X novamente exclui apenas este perfil; Esc cancela."}
 case "enter":
  if m.profileDelete{return};saved,e:=readSelection(m.profileRows[m.profileIndex]);if e!=nil{m.notice=e.Error();return}
  allowed:=map[string]bool{};for _,row:=range m.catalog.Steps{allowed[row.ID]=row.Blocked==""}
  m.selected=map[string]bool{};for _,id:=range saved.Selected{if allowed[id]{m.selected[id]=true}}
  m.notice=fmt.Sprintf("Perfil carregado: %d módulos compatíveis; %d omitidos.",len(m.ids()),len(saved.Selected)-len(m.ids()));m.profileMode="";m.cursor,m.top=0,0
 }
}
func(m moduleModel)profileLines()[]string{
 if m.profileMode=="save"{return []string{"Salvar seleção · nome",m.profileName+"▏","Enter salva sem sobrescrever · Esc cancela"}}
 out:=[]string{"Perfis locais · Enter carregar · X excluir (duas vezes)"}
 if len(m.profileRows)==0{return append(out,"Nenhum perfil salvo.")}
 start:=max(0,m.profileIndex-max(1,m.page()-1)+1)
 for i:=start;i<min(len(m.profileRows),start+max(1,m.page()-1));i++{p:=m.profileRows[i];src:="Go";if p.Legacy{src="TUI anterior · leitura"};out=append(out,m.prefs.cursorPrefix(i==m.profileIndex)+p.Name+" · "+src)}
 return out
}
