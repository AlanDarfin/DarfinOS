package suite

import (
 "bytes"
 "context"
 "fmt"
 "os"
 "os/exec"
 "path/filepath"
 "runtime"
 "strings"
 "time"
)
type Platform struct {
 ID, IDLike, Arch, Init, Session string
 Guest, Mobile bool
 Repositories []string
 Tools map[string]bool
}
type bounded struct { buf bytes.Buffer; max int; overflow bool }
func (b *bounded) Write(p []byte)(int,error){n:=len(p);left:=b.max-b.buf.Len();if left<n{b.overflow=true};if left>0{_,_=b.buf.Write(p[:min(left,n)])};return n,nil}
func command(ctx context.Context,limit int,name string,args ...string)([]byte,error){
 b:=&bounded{max:limit};c:=exec.CommandContext(ctx,name,args...);c.Stdout=b;c.Stderr=&bounded{max:8192};c.Stdin=nil
 if err:=c.Run();err!=nil{return nil,fmt.Errorf("operação %s falhou: %w",filepath.Base(name),err)}
 if b.overflow{return nil,fmt.Errorf("resposta excede limite")};return b.buf.Bytes(),nil
}
func Detect(ctx context.Context) Platform {
 p:=Platform{Arch:runtime.GOARCH,Tools:map[string]bool{},Session:os.Getenv("XDG_CURRENT_DESKTOP")}
 data,_:=os.ReadFile("/etc/os-release")
 for _,l:=range strings.Split(string(data),"\n"){k,v,ok:=strings.Cut(l,"=");if !ok{continue};v=strings.Trim(v,"\"'");switch k{case "ID":p.ID=v;case "ID_LIKE":p.IDLike=v}}
 prefix:=os.Getenv("PREFIX");p.Mobile=strings.HasPrefix(prefix,"/data/")&&strings.HasSuffix(prefix,"/files/usr")&&p.ID!="arch"&&p.ID!="cachyos"&&p.ID!="artix"
 container:=strings.ToLower(os.Getenv("container"));p.Guest=os.Getenv("PD_CONTAINER")!=""||os.Getenv("PROOT_TMP_DIR")!=""||os.Getenv("PROOT_LOADER")!=""||strings.Contains(container,"proot")||(!p.Mobile&&strings.HasPrefix(prefix,"/data/"))
 if p.ID=="arch"{for _,path:=range []string{"/usr/share/omarchy","/etc/omarchy-release",filepath.Join(os.Getenv("HOME"),".local/share/omarchy")}{if _,e:=os.Stat(path);e==nil{p.ID="omarchy"}};if _,e:=exec.LookPath("omarchy-update");e==nil{p.ID="omarchy"}}
 init,_:=os.ReadFile("/proc/1/comm");p.Init=strings.TrimSpace(string(init));if p.Guest{p.Init="none"}
 for _,t:=range []string{"pacman","pacman-conf","i3","i3status","dmenu_run","i3-sensible-terminal","chezmoi","chafa","sudo","python3","pkg","starship","polybar","polybar-msg","rofi","dunst","xterm","i3status-rs","xdotool","feh","wmaker"}{_,e:=exec.LookPath(t);p.Tools[t]=e==nil}
 if p.Tools["pacman-conf"]&&!p.Mobile{q,cancel:=context.WithTimeout(ctx,3*time.Second);defer cancel();if raw,e:=command(q,32768,"pacman-conf","--repo-list");e==nil{p.Repositories=strings.Fields(string(raw))}}
 return p
}
func (p Platform) OfficialArchHost() bool { return p.ID == "arch" && !p.Guest && !p.Mobile }
func (p Platform) HostEligible() error {
 if !p.OfficialArchHost(){return fmt.Errorf("DarfinOS estável suporta somente Arch Linux upstream; outras distribuições permanecem em trilhas beta separadas")}
 if !p.Tools["pacman"]||len(p.Repositories)==0{return fmt.Errorf("pacman e repositórios locais não confirmados")}
 return nil
}
func (p Platform) Eligible() error {return p.eligibleFor(ProfileID)}
func (p Platform) eligibleFor(id string) error {
 if e:=p.HostEligible();e!=nil{return e}
 return p.actionDependencies(id)
}
func (p Platform) appearanceEligibleFor(id string) error {
 if !p.OfficialArchHost(){return fmt.Errorf("aparência nativa disponível somente em Arch Linux upstream")}
 return p.actionDependencies(id)
}
func (p Platform) actionDependencies(id string) error {
 actions,ok:=Profile(id);if !ok{return fmt.Errorf("perfil indisponível")}
 for _,a:=range Catalog(){if a.ID==actions[0]{for _,t:=range a.Dependencies{if !p.Tools[t]{return fmt.Errorf("pré-requisito ausente: %s",t)}};return nil}}
 return fmt.Errorf("ação indisponível")
}
