package suite

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "fmt"
 "os"
 "path/filepath"
 "slices"
 "time"
)
const maxConfig=1024*1024
type Plan struct {
 Schema int
 Profile, Action, Target, Origin, Risk, Recovery, Before, After, Token string
 Platform Platform
 Mode uint32
 Content []byte `json:"-"`
 UndoID string
 Files []FileChange `json:",omitempty"`
}
type Service struct {
 Root, Home, State string
 Detect func(context.Context) Platform
 Template func(context.Context)([]byte,error)
 Validate func(context.Context,[]byte)error
 notebookLoad func(context.Context)(map[string][]byte,error)
 notebookCheck func(context.Context,map[string][]byte)error
 notebookWrite func(string,[]byte,uint32,string,bool)error
}
func New(root string)(Service,error){
 home,e:=os.UserHomeDir();if e!=nil{return Service{},e}
 state:=os.Getenv("XDG_STATE_HOME");if state==""{state=filepath.Join(home,".local/state")};if !filepath.IsAbs(state){return Service{},fmt.Errorf("XDG_STATE_HOME inválido")}
 s:=Service{Root:root,Home:home,State:filepath.Join(state,"darfinos","native"),Detect:Detect}
 s.Template=func(ctx context.Context)([]byte,error){return s.i3CompactTemplate(ctx)}
 s.Validate=validateI3
 return s,nil
}
func hash(b []byte)string{h:=sha256.Sum256(b);return hex.EncodeToString(h[:])}
func fingerprint(b []byte,exists bool)string{if !exists{return "absent"};return hash(b)}
func template(ctx context.Context,root string)([]byte,error){
 type reply struct{Schema int; Action string; Operations []string; Content []byte}
 ctx,cancel:=context.WithTimeout(ctx,30*time.Second);defer cancel()
 read:=func(op string)(reply,error){var r reply;raw,e:=command(ctx,2*maxConfig,"python3",filepath.Join(root,"darfinos_native_bridge.py"),"--protocol","1",op);if e!=nil{return r,e};e=json.Unmarshal(raw,&r);if e!=nil||r.Schema!=1{return r,fmt.Errorf("protocolo incompatível")};return r,nil}
 cap,e:=read("capabilities");if e!=nil{return nil,e};if !slices.Contains(cap.Operations,"template.i3-compacto"){return nil,fmt.Errorf("capacidade indisponível")}
 r,e:=read("template.i3-compacto");if e!=nil{return nil,e};if r.Action!="template.i3-compacto"||len(r.Content)==0||len(r.Content)>maxConfig{return nil,fmt.Errorf("template inválido")};return r.Content,nil
}
func validateI3(ctx context.Context,body []byte)error{
 dir,e:=os.MkdirTemp("","darfinos-check-");if e!=nil{return e};defer os.RemoveAll(dir)
 path:=filepath.Join(dir,"config");if e=os.WriteFile(path,body,0600);e!=nil{return e}
 ctx,cancel:=context.WithTimeout(ctx,10*time.Second);defer cancel()
 _,e=command(ctx,8192,"i3","-C","-c",path);if e!=nil{return fmt.Errorf("i3 rejeitou a configuração: %w",e)};return nil
}
func (s Service) target()(string,error){return s.profileTarget(ProfileID)}
func (s Service) profileTarget(id string)(string,error){
 if !filepath.IsAbs(s.Home){return "",fmt.Errorf("HOME inválido")}
 // Deliberately preserve the existing legacy preset's target. Do not silently
 // write a different XDG config or overwrite a symlink/dotfile manager.
 if x:=os.Getenv("XDG_CONFIG_HOME");x!=""&&filepath.Clean(x)!=filepath.Join(s.Home,".config"){return "",fmt.Errorf("XDG_CONFIG_HOME não padrão: perfil legado não homologado")}
 switch id {
 case ProfileID:return filepath.Join(s.Home,".config","i3","config"),nil
 case StarshipProfileID:
  target:=filepath.Join(s.Home,".config","starship.toml")
  if x:=os.Getenv("STARSHIP_CONFIG");x!=""&&filepath.Clean(x)!=target{return "",fmt.Errorf("STARSHIP_CONFIG personalizado; nenhuma configuração será substituída")}
  return target,nil
 case WorkstationProfileID:
  return filepath.Join(s.Home,"GNUstep","Library","WindowMaker","Styles","DarfinOS-1995.style"),nil
 default:return "",fmt.Errorf("perfil sem alvo conhecido")
 }
}
func safePath(path string)error{
 for p:=path;;p=filepath.Dir(p){st,e:=os.Lstat(p);if e==nil&&st.Mode()&os.ModeSymlink!=0{return fmt.Errorf("link simbólico recusado: %s",p)};if e!=nil&&!os.IsNotExist(e){return e};if filepath.Dir(p)==p{break}}
 return nil
}
func readConfig(path string)([]byte,bool,uint32,error){
 fd,e:=openDirectory(filepath.Dir(path),false);if os.IsNotExist(e){return nil,false,0600,nil};if e!=nil{return nil,false,0,e};defer closeFD(fd)
 return readAt(fd,filepath.Base(path))
}
func seal(p Plan)string{p.Token="";raw,_:=json.Marshal(p);return hash(raw)}
func (s Service) Plan(ctx context.Context,id string)(Plan,error){
 actions,ok:=Profile(id);if !ok{return Plan{},fmt.Errorf("perfil ainda indisponível")}
 platform:=s.Detect(ctx);if e:=platform.eligibleFor(id);e!=nil{return Plan{},e}
 if id==NotebookProfileID{return s.notebookPlan(ctx,platform)}
 target,e:=s.profileTarget(id);if e!=nil{return Plan{},e}
 old,exists,mode,e:=readConfig(target);if e!=nil{return Plan{},e}
 load,validate:=s.Template,s.Validate
 risk:="substitui configuração i3; não recarrega sessão"
 if id==StarshipProfileID{load=s.starshipTemplate;validate=validateStarship;risk="altera somente starship.toml; não edita a inicialização do shell"}
 if id==WorkstationProfileID{load=s.workstationTemplate;validate=validateWindowMaker;risk="altera somente o arquivo de estilo do Window Maker; não recarrega a sessão"}
 body,e:=load(ctx);if e!=nil{return Plan{},e}
 if e=validate(ctx,body);e!=nil{return Plan{},e}
 p:=Plan{Schema:1,Profile:id,Action:actions[0],Target:target,Origin:"preset "+id+" do repositório local",Risk:risk,Recovery:"backup privado; restauração revisada se o arquivo não divergir",Before:fingerprint(old,exists),After:hash(body),Platform:platform,Mode:mode,Content:body}
 p.Token=seal(p);return p,nil
}
