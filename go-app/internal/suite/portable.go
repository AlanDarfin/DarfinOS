package suite

import (
 "bytes"
 "context"
 "encoding/json"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "reflect"
 "syscall"
)

const PortableSchema = 1
const maxPortableSize = 16 * 1024

// A portable profile describes intent, not a local plan or authorization.
// No machine identifiers, current file contents, absolute paths or secrets.
type PortableProfile struct {
 Schema int `json:"schema"`
 Kind string `json:"kind"`
 Profile string `json:"profile"`
 Revision int `json:"revision"`
 Compatible []string `json:"compatible"`
 Desktop string `json:"desktop"`
 Packages []string `json:"required_packages"`
 Services []string `json:"services"`
 Files []string `json:"managed_files"`
 Actions []string `json:"actions"`
}
// The legacy IDs describe intent only. Their steps and package sources are
// always resolved by the destination's existing catalog, never from JSON.
var legacyPortableIDs = []string{"termux", "cachyos", "omarchy", "minimal", "desktop", "i3", "retro", "workstation", "gaming", "safe", "full"}

func PortableIDs() []string { return append([]string{ProfileID, StarshipProfileID, NotebookProfileID}, legacyPortableIDs...) }

func Portable(id string)(PortableProfile,error){
 if id==NotebookProfileID{return PortableProfile{Schema:PortableSchema,Kind:"darfinos-profile",Profile:id,Revision:1,Compatible:[]string{"arch","cachyos"},Desktop:"i3",Packages:[]string{"i3-wm","polybar","rofi","dunst","xterm","python","i3status-rust","xdotool","feh"},Services:[]string{},Files:notebookPaths(),Actions:[]string{NotebookActionID}},nil}
 if id==StarshipProfileID{return PortableProfile{Schema:PortableSchema,Kind:"darfinos-profile",Profile:id,Revision:1,
  Compatible:[]string{"arch","cachyos"},Packages:[]string{"starship","python"},Services:[]string{},Files:[]string{".config/starship.toml"},Actions:[]string{StarshipActionID}},nil}

 if id!=ProfileID{
  for _, candidate := range legacyPortableIDs {
   if id != candidate { continue }
   compatible:=[]string{"arch","cachyos","omarchy","artix"}
   switch id {
   case "termux","cachyos","omarchy": compatible=[]string{id}
   case "safe": compatible=append(compatible,"termux")
   }
   return PortableProfile{Schema:PortableSchema,Kind:"darfinos-profile",Profile:id,Revision:1,
    Compatible:compatible,Packages:[]string{},Services:[]string{},Files:[]string{},Actions:[]string{"catalog.preset."+id}},nil
  }
  return PortableProfile{},fmt.Errorf("perfil portátil não suportado")
 }
 return PortableProfile{Schema:PortableSchema,Kind:"darfinos-profile",Profile:ProfileID,Revision:1,
 Compatible:[]string{"arch","cachyos"},Desktop:"i3",Packages:[]string{"i3-wm","i3status","dmenu"},
 Services:[]string{},Files:[]string{".config/i3/config"},Actions:[]string{ActionID}},nil
}
func ValidatePortable(p PortableProfile)error{
 expected,e:=Portable(p.Profile);if e!=nil{return e}
 if !reflect.DeepEqual(p,expected){return fmt.Errorf("perfil divergente ou versão incompatível; exporte novamente")}
 return nil
}
func EncodePortable(p PortableProfile)([]byte,error){
 if e:=ValidatePortable(p);e!=nil{return nil,e}
 b,e:=json.MarshalIndent(p,"","  ");if e!=nil{return nil,e};return append(b,'\n'),nil
}
func DecodePortable(b []byte)(PortableProfile,error){
 var p PortableProfile
 if len(b)==0||len(b)>maxPortableSize{return p,fmt.Errorf("tamanho de perfil inválido")}
 // Reject duplicate keys and nulls, including duplicate known fields. Flat
 // schema: every value is primitive or an array of strings.
 d:=json.NewDecoder(bytes.NewReader(b));start,e:=d.Token();if e!=nil||start!=json.Delim('{'){return p,fmt.Errorf("perfil JSON inválido")}
 fields:=map[string]json.RawMessage{}
 for d.More(){key,e:=d.Token();if e!=nil{return p,e};k,ok:=key.(string);if !ok{return p,fmt.Errorf("chave inválida")};if _,ok=fields[k];ok{return p,fmt.Errorf("chave duplicada: %s",k)};var raw json.RawMessage;if e=d.Decode(&raw);e!=nil{return p,e};if bytes.Equal(raw,[]byte("null")){return p,fmt.Errorf("campo nulo")};fields[k]=raw}
 if _,e=d.Token();e!=nil{return p,e};var trailing any;if d.Decode(&trailing)!=io.EOF{return p,fmt.Errorf("dados após perfil")}
 d=json.NewDecoder(bytes.NewReader(b));d.DisallowUnknownFields()
 if e=d.Decode(&p);e!=nil{return p,e};if len(fields)!=10{return p,fmt.Errorf("campos obrigatórios ausentes")};for _,key:=range []string{"schema","kind","profile","revision","compatible","desktop","required_packages","services","managed_files","actions"}{if _,ok:=fields[key];!ok{return p,fmt.Errorf("campo obrigatório ausente: %s",key)}}
 return p,ValidatePortable(p)
}
func ReadPortable(path string)(PortableProfile,error){
 abs,e:=filepath.Abs(path);if e!=nil{return PortableProfile{},e}
 fd,e:=openDirectory(filepath.Dir(abs),false);if e!=nil{return PortableProfile{},e};defer closeFD(fd)
 x,e:=syscall.Openat(fd,filepath.Base(abs),syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC,0);if e!=nil{return PortableProfile{},e}
 f:=os.NewFile(uintptr(x),abs);defer f.Close()
 st,e:=f.Stat();if e!=nil{return PortableProfile{},e};if !st.Mode().IsRegular()||st.Size()>maxPortableSize{return PortableProfile{},fmt.Errorf("perfil não regular ou acima do limite")}
 b,e:=io.ReadAll(io.LimitReader(f,maxPortableSize+1));if e!=nil{return PortableProfile{},e};return DecodePortable(b)
}
// Export uses exclusive creation in an existing directory. Never overwrite.
func WritePortable(path string,p PortableProfile)error{
 b,e:=EncodePortable(p);if e!=nil{return e};abs,e:=filepath.Abs(path);if e!=nil{return e}
 fd,e:=openDirectory(filepath.Dir(abs),false);if e!=nil{return e};defer closeFD(fd)
 name:=filepath.Base(abs);x,e:=syscall.Openat(fd,name,syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,0600);if e!=nil{return e}
 f:=os.NewFile(uintptr(x),abs)
 if _,e=f.Write(b);e==nil{e=f.Sync()};ce:=f.Close();if e==nil{e=ce};if e!=nil{return fmt.Errorf("exportação incompleta: %w",e)}
 return syscall.Fsync(fd)
}
func ReviewPortable(ctx context.Context,engine Engine,p PortableProfile)(Plan,error){
 if e:=ValidatePortable(p);e!=nil{return Plan{},e}
 // All applicability, file fingerprints, template, validation and token are
 // recalculated using the destination engine. Packages are prerequisites ONLY.
 if _,ok:=Profile(p.Profile);!ok { return Plan{},fmt.Errorf("perfil de catálogo: somente revisão; use review-profile") }
 return engine.Plan(ctx,p.Profile)
}
