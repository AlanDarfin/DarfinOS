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
type artMsg struct{text string}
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
func loadArt(root string)tea.Cmd{
 return func()tea.Msg{
  if _,err:=exec.LookPath("chafa");err!=nil{return artMsg{}}
  ctx,cancel:=context.WithTimeout(context.Background(),2*time.Second);defer cancel()
  raw,err:=exec.CommandContext(ctx,"chafa","--format","symbols","--colors","256","--size","28x8","--animate","off",filepath.Join(root,"assets","darsh-banner.ppm")).Output()
  if err!=nil||len(raw)>65536{return artMsg{}}
  out:=safeArt(strings.TrimRight(string(raw),"\n"));if out==""{return artMsg{}}
  lines:=strings.Split(out,"\n");if len(lines)>8{return artMsg{}}
  for _,line:=range lines{if lipgloss.Width(line)>28{return artMsg{}}}
  return artMsg{out+"\x1b[0m"}
 }
}
func (m model)showArt()bool{return m.width>=92&&m.height>=18&&m.pageSize()>=8&&m.prefs.Theme!="mono"&&m.art!=""}
