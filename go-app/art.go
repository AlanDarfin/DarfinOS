package main
import (
 "context"
 "bufio"
 "fmt"
 "image"
 "image/color"
 "image/png"
 "os"
 "io"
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
type artMsg struct{text,small string;chafa bool}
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
// The bundled P3 image is static. Convert it to PNG for older Chafa builds
// with limited image loaders. Never run a shell or relax the SGR allowlist.
func bannerImage(root string)(image.Image,error){
 f,e:=os.Open(filepath.Join(root,"assets","darsh-banner.ppm"));if e!=nil{return nil,e};defer f.Close()
 rd:=bufio.NewReader(io.LimitReader(f,128*1024));var magic string;var w,h,maxValue int
 if _,e=fmt.Fscan(rd,&magic,&w,&h,&maxValue);e!=nil||magic!="P3"||w<1||h<1||w>256||h>256||maxValue!=255{return nil,fmt.Errorf("banner inválido")}
 img:=image.NewRGBA(image.Rect(0,0,w,h))
 for y:=0;y<h;y++{for x:=0;x<w;x++{var r,g,b int;if _,e=fmt.Fscan(rd,&r,&g,&b);e!=nil||r<0||r>255||g<0||g>255||b<0||b>255{return nil,fmt.Errorf("pixel inválido")};img.SetRGBA(x,y,color.RGBA{uint8(r),uint8(g),uint8(b),255})}}
 return img,nil
}
func renderArt(path,size string,w,h int)string{
 ctx,cancel:=context.WithTimeout(context.Background(),2*time.Second);defer cancel()
 raw,err:=exec.CommandContext(ctx,"chafa","--format","symbols","--colors","256","--size",size,"--polite","on","--relative","off","-O","0",path).Output()
 if err!=nil||len(raw)>65536{return ""}
 out:=safeArt(strings.TrimRight(strings.ReplaceAll(string(raw),"\r\n","\n"),"\n"));if out==""{return ""}
 lines:=strings.Split(out,"\n");if len(lines)>h{return ""}
 for _,line:=range lines{if lipgloss.Width(line)>w{return ""}}
 return out+"\x1b[0m"
}
func fallbackBanner(img image.Image,w,h int)string{
 var out strings.Builder;b:=img.Bounds()
 for y:=0;y<h;y++{if y>0{out.WriteByte('\n')};for x:=0;x<w;x++{
  r,g,b1,_:=img.At(b.Min.X+x*b.Dx()/w,b.Min.Y+y*b.Dy()/h).RGBA()
  // Monochrome-compatible luminance silhouette, no terminal control codes.
  levels:=" .:-=+*#%@";v:=(int(r>>8)*3+int(g>>8)*6+int(b1>>8))/10
  out.WriteByte(levels[v*(len(levels)-1)/255])
 }}
 return out.String()
}
func loadArt(root string)tea.Cmd{return func()tea.Msg{
 img,e:=bannerImage(root);if e!=nil{return artMsg{}}
 large,small:="","";used:=false
 if _,err:=exec.LookPath("chafa");err==nil{
  f,e:=os.CreateTemp("","darfinos-banner-*.png");if e==nil{
   defer os.Remove(f.Name());e=png.Encode(f,img);ce:=f.Close()
   if e==nil&&ce==nil{large=renderArt(f.Name(),"28x8",28,8);small=renderArt(f.Name(),"20x3",20,3);used=large!=""&&small!=""}
  }
 }
 if large==""{large=fallbackBanner(img,28,8)};if small==""{small=fallbackBanner(img,20,3)}
 small+=strings.Repeat("\n",4-len(strings.Split(small,"\n")))
 return artMsg{text:large,small:small,chafa:used}
}}
func(m model)showArt()bool{return !m.mobile&&!m.viewing&&m.width>=72&&m.height>=18&&m.prefs.Art!="off"&&m.prefs.Theme!="mono"&&m.art!=""}
func(m model)showSmallArt()bool{
 if !m.grouped||m.section!=-1||m.viewing||m.prefs.Art=="off"||m.prefs.Theme=="mono"||m.smallArt=="" { return false }
 if m.mobile { return m.width>=32&&m.height>=12 }
 return !m.showArt()&&m.width>=44&&m.height>=18
}
