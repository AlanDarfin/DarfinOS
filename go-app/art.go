package main
import (
 "context"
 "os/exec"
 "path/filepath"
 "regexp"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"
 tea "github.com/charmbracelet/bubbletea"
 "github.com/charmbracelet/lipgloss"
)
type artMsg struct{text,small string}
var allowedSGR=regexp.MustCompile(`^\x1b\[[0-9;:]*m`)
func safeArt(s string)string{
 var b strings.Builder
 for len(s)>0{
  if s[0]==27{match:=allowedSGR.FindString(s);if match==""{return ""};b.WriteString(match);s=s[len(match):];continue}
  r,n:=utf8.DecodeRuneInString(s);if r==utf8.RuneError&&n==1{return ""}
  if r!='\n'&&unicode.IsControl(r){return ""}
  b.WriteRune(r);s=s[n:]
 }
 return b.String()
}
func renderArt(root,size string,w,h int)string{
 ctx,cancel:=context.WithTimeout(context.Background(),2*time.Second);defer cancel()
 raw,err:=exec.CommandContext(ctx,"chafa","--format","symbols","--colors","256","--size",size,"--animate","off",filepath.Join(root,"assets","darsh-banner.ppm")).Output()
 if err!=nil||len(raw)>65536{return ""}
 out:=safeArt(strings.TrimRight(string(raw),"\n"));if out==""{return ""}
 lines:=strings.Split(out,"\n");if len(lines)>h{return ""}
 for _,line:=range lines{if lipgloss.Width(line)>w{return ""}}
 return out+"\x1b[0m"
}
func loadArt(root string)tea.Cmd{return func()tea.Msg{
 if _,err:=exec.LookPath("chafa");err!=nil{return artMsg{}}
 small:=renderArt(root,"20x3",20,3)
 if small!=""{small+="\n"+strings.Repeat("\n",3-len(strings.Split(small,"\n")))}
 return artMsg{text:renderArt(root,"28x8",28,8),small:small}
}}
func(m model)showArt()bool{return !m.viewing&&m.width>=72&&m.height>=18&&m.prefs.Art!="off"&&m.prefs.Theme!="mono"&&m.art!=""}
func(m model)showSmallArt()bool{return m.grouped&&m.section<0&&!m.viewing&&!m.showArt()&&m.width>=44&&m.height>=18&&m.prefs.Art!="off"&&m.prefs.Theme!="mono"&&m.smallArt!=""}
