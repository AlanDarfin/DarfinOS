// Package packages owns read-only native pacman discovery and transaction previews.
// No method invokes a privileged or mutating command.
package packages

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "os/exec"
 "path/filepath"
 "regexp"
 "sort"
 "strings"
 "time"
 "unicode"

 "github.com/AlanDarfin/DarfinOS/go-app/internal/suite"
)

const Schema=1
const Limit=200
const maxOutput=16*1024*1024
type Mode string
const (Install Mode="install"; Upgrade Mode="upgrade"; Remove Mode="remove")
type Entry struct {ID, Name, Repository, Version, InstalledVersion string}
type Catalog struct {Schema int; Distribution string; Repositories []string; Entries []Entry; Total int; Locked bool; Snapshot string}
type Change struct {Name, Repository, Before, After, Kind, Depends, Conflicts, Replaces, Provides string; Requested bool}
type Plan struct {
 Schema int
 Mode Mode
 Distribution, Snapshot, Token string
 Targets []string
 Changes []Change
 Warnings []string
 Privilege, Risk, Recovery, Denied string
 Executable bool
}
type Output struct {Stdout, Stderr string}
type Query func(context.Context,string,...string)(Output,error)
type Service struct {Detect func(context.Context)suite.Platform; Query Query; Locked func(string)(bool,error)}
type inventory struct {platform suite.Platform; entries []Entry; installed map[string]string; fingerprint, configDigest string; locked bool}

func New() Service {return Service{Detect:suite.Detect,Query:query,Locked:lockExists}}
type capBuffer struct {buf bytes.Buffer; overflow bool; cap int}
func(b *capBuffer)Write(p []byte)(int,error){n:=len(p);left:=b.cap-b.buf.Len();if n>left{b.overflow=true};if left>0{_,_=b.buf.Write(p[:min(n,left)])};return n,nil}
func query(ctx context.Context,name string,args ...string)(Output,error){
 // Fixed executables/argv originate only in this package. No shell or stdin.
 ctx,cancel:=context.WithTimeout(ctx,45*time.Second);defer cancel()
 if name!="pacman"&&name!="pacman-conf"{return Output{},fmt.Errorf("executável não permitido")}
 c:=exec.CommandContext(ctx,"/usr/bin/"+name,args...)
 c.Env=[]string{"PATH=/usr/bin:/bin","LC_ALL=C","LANG=C","TERM=dumb"}
 out,errout:=&capBuffer{cap:maxOutput},&capBuffer{cap:64*1024}
 c.Stdout,c.Stderr=out,errout
 e:=c.Run()
 if out.overflow||errout.overflow{return Output{},fmt.Errorf("resposta do pacman excede o limite")}
 if ctx.Err()!=nil{return Output{},ctx.Err()}
 return Output{out.buf.String(),clean(errout.buf.String())},e
}
func clean(s string)string{return strings.Map(func(r rune)rune{if r=='\n'||r=='\t'||(!unicode.IsControl(r)&&!unicode.Is(unicode.Cf,r)){return r};return -1},s)}
var token=regexp.MustCompile(`^[A-Za-z0-9_@+.][A-Za-z0-9_@+.-]{0,127}$`)
var version=regexp.MustCompile(`^[A-Za-z0-9_+.:~%-][A-Za-z0-9_+.:~%-]{0,255}$`)
func validID(s string)bool{r,n,ok:=strings.Cut(s,"/");return ok&&token.MatchString(r)&&token.MatchString(n)}
func hash(v any)string{b,_:=json.Marshal(v);h:=sha256.Sum256(b);return hex.EncodeToString(h[:])}
func lockExists(db string)(bool,error){if !filepath.IsAbs(db){return false,fmt.Errorf("DBPath inválido")};_,e:=os.Lstat(filepath.Join(db,"db.lck"));if errors.Is(e,os.ErrNotExist){return false,nil};return e==nil,e}
func eligible(p suite.Platform)error{
 if p.Mobile||p.Guest||!(p.ID=="arch"||p.ID=="cachyos"){return fmt.Errorf("prévia disponível apenas no host Arch/CachyOS; demais ambientes em diagnóstico")}
 if !p.Tools["pacman"]||!p.Tools["pacman-conf"]||len(p.Repositories)==0{return fmt.Errorf("pacman, pacman-conf ou repositórios não confirmados")}
 return nil
}
func (s Service) read(ctx context.Context,bin string,args ...string)(string,error){
 v,e:=s.Query(ctx,bin,args...);if e!=nil{return "",fmt.Errorf("%s: %w",bin,e)}
 if len(v.Stdout)>maxOutput{return "",fmt.Errorf("resposta excede limite")};return v.Stdout,nil
}
func parseLocal(raw string)(map[string]string,error){
 out:=map[string]string{}
 for _,l:=range strings.Split(strings.TrimSpace(raw),"\n"){if l==""{continue};f:=strings.Fields(l);if len(f)!=2||!token.MatchString(f[0])||!version.MatchString(f[1]){return nil,fmt.Errorf("inventário local inválido")};if _,ok:=out[f[0]];ok{return nil,fmt.Errorf("pacote duplicado")};out[f[0]]=f[1]}
 return out,nil
}
func parseSync(raw string,repos []string,local map[string]string)([]Entry,error){
 allowed:=map[string]bool{};for _,r:=range repos{allowed[r]=true}
 seen:=map[string]bool{};var out []Entry
 for _,l:=range strings.Split(strings.TrimSpace(raw),"\n"){
  if l==""{continue};f:=strings.Fields(l)
  if len(f)<3||!allowed[f[0]]||!token.MatchString(f[0])||!token.MatchString(f[1])||!version.MatchString(f[2]){return nil,fmt.Errorf("índice sync inválido ou origem não configurada")}
  id:=f[0]+"/"+f[1];if seen[id]{return nil,fmt.Errorf("origem duplicada")};seen[id]=true
  out=append(out,Entry{id,f[1],f[0],f[2],local[f[1]]})
 }
 if len(out)==0{return nil,fmt.Errorf("índice sync vazio; use o atualizador nativo fora desta prévia")}
 return out,nil
}
func (s Service) inventory(ctx context.Context)(inventory,error){
 var v inventory
 v.platform=s.Detect(ctx);if e:=eligible(v.platform);e!=nil{return v,e}
 config,e:=s.read(ctx,"pacman-conf");if e!=nil{return v,e}
 db,e:=s.read(ctx,"pacman-conf","DBPath");if e!=nil{return v,e}
 db=strings.TrimSpace(db);if !filepath.IsAbs(db)||strings.ContainsAny(db,"\n\r"){return v,fmt.Errorf("DBPath inválido")}
 v.locked,e=s.Locked(db);if e!=nil{return v,e}
 if v.locked{return v,fmt.Errorf("pacman ocupado (db.lck); aguarde a transação, não remova o lock")}
 local,e:=s.read(ctx,"pacman","-Q","--color","never");if e!=nil{return v,e}
 sync,e:=s.read(ctx,"pacman","-Sl","--color","never");if e!=nil{return v,e}
 v.installed,e=parseLocal(local);if e!=nil{return v,e};v.entries,e=parseSync(sync,v.platform.Repositories,v.installed);if e!=nil{return v,e}
 // Config may contain credentials. Only its digest is exposed, never raw config.
 v.configDigest=hash(config)
 v.fingerprint=hash([]any{v.platform.ID,v.platform.Arch,v.platform.Repositories,hash(config),hash(local),hash(sync),db})
 v.locked,e=s.Locked(db);if e!=nil{return v,e};if v.locked{return v,fmt.Errorf("pacman iniciou transação; refaça a consulta")}
 return v,nil
}
// Lookup returns one consistent local snapshot for a bounded set of exact package names.
func (s Service) Lookup(ctx context.Context, names []string) (map[string]Entry, map[string]string, error) {
	if len(names) == 0 || len(names) > Limit {
		return nil, nil, fmt.Errorf("seleção de consulta inválida")
	}
	requested := make(map[string]bool, len(names))
	for _, name := range names {
		if !token.MatchString(name) || requested[name] {
			return nil, nil, fmt.Errorf("nome de pacote inválido ou repetido")
		}
		requested[name] = true
	}
	snapshot, err := s.inventory(ctx)
	if err != nil {
		return nil, nil, err
	}
	available := make(map[string]Entry, len(names))
	installed := make(map[string]string, len(names))
	for name := range requested {
		if version := snapshot.installed[name]; version != "" {
			installed[name] = version
		}
	}
	for _, entry := range snapshot.entries {
		if requested[entry.Name] {
			available[entry.Name] = entry
		}
	}
	return available, installed, nil
}

func (s Service) Search(ctx context.Context,mode Mode,q string)(Catalog,error){
 var c Catalog;if mode!=Install&&mode!=Remove{return c,fmt.Errorf("modo de catálogo inválido")}
 if len(q)>200{return c,fmt.Errorf("busca longa demais")}
 v,e:=s.inventory(ctx);if e!=nil{return c,e}
 c=Catalog{Schema:Schema,Distribution:v.platform.ID,Repositories:v.platform.Repositories,Snapshot:v.fingerprint}
 q=strings.ToLower(strings.TrimSpace(q))
 rows:=v.entries
 if mode==Remove{rows=nil;for n,ver:=range v.installed{rows=append(rows,Entry{ID:n,Name:n,Repository:"local",Version:ver,InstalledVersion:ver})}}
 for _,r:=range rows{if strings.Contains(strings.ToLower(r.ID),q){c.Entries=append(c.Entries,r)}}
 sort.Slice(c.Entries,func(i,j int)bool{a,b:=c.Entries[i],c.Entries[j];if (a.Name==q)!=(b.Name==q){return a.Name==q};if strings.HasPrefix(a.Name,q)!=strings.HasPrefix(b.Name,q){return strings.HasPrefix(a.Name,q)};if a.Name!=b.Name{return a.Name<b.Name};return a.ID<b.ID})
 c.Total=len(c.Entries);if c.Total>Limit{c.Entries=c.Entries[:Limit]};return c,nil
}
const formatSync="%r\t%n\t%v\t%D\t%H\t%R\t%P"
const formatRemove="%n\t%v"
func (s Service) Preview(ctx context.Context,mode Mode,targets []string)(Plan,error){
 var p Plan
 if mode!=Install&&mode!=Upgrade&&mode!=Remove{return p,fmt.Errorf("modo inválido")}
 if len(targets)>Limit||(mode==Upgrade&&len(targets)!=0)||(mode!=Upgrade&&len(targets)==0){return p,fmt.Errorf("seleção inválida")}
 targets=append([]string(nil),targets...);sort.Strings(targets)
 for i,id:=range targets{if (mode==Remove&&!token.MatchString(id))||(mode!=Remove&&!validID(id))||(i>0&&targets[i-1]==id){return p,fmt.Errorf("ID inválido ou repetido")}}
 before,e:=s.inventory(ctx);if e!=nil{return p,e}
 known:=map[string]Entry{};for _,r:=range before.entries{known[r.ID]=r}
 requested:=map[string]bool{};names:=map[string]bool{}
 for _,id:=range targets{
  if mode==Remove{if _,ok:=before.installed[id];!ok{return p,fmt.Errorf("pacote não instalado: %s",id)}}else{r,ok:=known[id];if !ok{return p,fmt.Errorf("pacote ausente do índice: %s",id)};if names[r.Name]{return p,fmt.Errorf("duas origens para o mesmo pacote")};names[r.Name]=true}
  requested[id]=true
 }
 // -Su --print always resolves upgrades alongside requested packages. No -y,
 // --noconfirm, --nodeps, force, recursive removal or download.
 args:=[]string{"-Su","--print","--print-format",formatSync,"--needed","--color","never","--"}
 if mode==Remove{args=[]string{"-R","--print","--print-format",formatRemove,"--color","never","--"}}
 args=append(args,targets...)
 out,e:=s.Query(ctx,"pacman",args...);if e!=nil{return p,fmt.Errorf("pacman não resolveu a prévia: %w; %s",e,clean(out.Stderr))}
 if len(out.Stdout)>maxOutput||len(out.Stderr)>64*1024{return p,fmt.Errorf("prévia excede limite")}
 p=Plan{Schema:Schema,Mode:mode,Distribution:before.platform.ID,Snapshot:before.fingerprint,Targets:targets,Privilege:"prévia sem privilégios; futura execução requer autenticação nativa",Risk:"pacotes e dependências podem afetar serviços, kernel e sessão",Recovery:"sem rollback automático; avaliar cache, snapshots e recuperação da distribuição",Denied:"Somente prévia: execução privilegiada e transação final ainda não homologadas.",Executable:false}
 seen:=map[string]bool{}
 for _,l:=range strings.Split(strings.TrimRight(out.Stdout,"\n"),"\n"){
  if l==""{continue};f:=strings.Split(l,"\t")
  if mode==Remove{
   if len(f)!=2||!requested[f[0]]||before.installed[f[0]]!=f[1]||seen[f[0]]{return Plan{},fmt.Errorf("remoção inesperada ou resposta incompatível")}
   seen[f[0]]=true;p.Changes=append(p.Changes,Change{Name:f[0],Repository:"local",Before:f[1],Kind:"remove",Requested:true});continue
  }
  if len(f)!=7{return Plan{},fmt.Errorf("formato de prévia incompatível; não interpretar saída interativa")}
  id:=f[0]+"/"+f[1];r,ok:=known[id];if !ok||r.Version!=f[2]||seen[f[1]]{return Plan{},fmt.Errorf("origem/versão não corresponde ao índice")}
  seen[f[1]]=true
  kind:="install";if r.InstalledVersion!=""{kind="upgrade-or-replace"}
  p.Changes=append(p.Changes,Change{Name:r.Name,Repository:r.Repository,Before:r.InstalledVersion,After:r.Version,Kind:kind,Depends:clean(f[3]),Conflicts:clean(f[4]),Replaces:clean(f[5]),Provides:clean(f[6]),Requested:requested[id]})
 }
 if mode==Remove&&len(seen)!=len(targets){return Plan{},fmt.Errorf("remoção incompleta; revise a seleção")}
 for _,id:=range targets{if mode!=Remove&&!seen[known[id].Name]&&known[id].InstalledVersion!=known[id].Version{return Plan{},fmt.Errorf("alvo solicitado ausente da prévia")}}
 if warn:=strings.TrimSpace(clean(out.Stderr));warn!=""{p.Warnings=append(p.Warnings,warn)}
 p.Warnings=append(p.Warnings,"Índices locais; não houve refresh, download nem alteração. Pacman --print não é uma transação preparada para commit. Remoções implícitas, conflitos de arquivos, escolhas de provedores, hooks, assinaturas e espaço final exigem resolução e revisão adicionais.")
 after,e:=s.inventory(ctx);if e!=nil{return Plan{},e};if before.fingerprint!=after.fingerprint{return Plan{},fmt.Errorf("inventário mudou durante a prévia; tente novamente")}
 p.Token=hash(p);return p,nil
}
