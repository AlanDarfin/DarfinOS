package packages

import (
 "context"
 "fmt"
 "strings"
)

// ConfigReport is a redacted description of the effective pacman policy.
// It is not a libalpm configuration or an authorization to execute.
type ConfigReport struct {
 Schema int
 Distribution, Snapshot, ConfigDigest string
 Repositories []RepositoryPolicy
 GlobalDirectives []string
 Blockers []string
 ExecutionEnabled bool
}
type RepositoryPolicy struct {
 Name string
 ServerCount, CacheServerCount int
 SignaturePolicy, Usage []string
}
type section struct{values map[string][]string; keys []string}
func parseConfig(raw string)(map[string]*section,[]string,error){
 if len(raw)>maxOutput{return nil,nil,fmt.Errorf("configuração acima do limite")}
 out:=map[string]*section{};var order []string;var current *section
 for _,line:=range strings.Split(raw,"\n"){
  l:=strings.TrimSpace(line);if l==""||strings.HasPrefix(l,"#"){continue}
  if strings.HasPrefix(l,"[")&&strings.HasSuffix(l,"]"){
   name:=l[1:len(l)-1];if !token.MatchString(name)||out[name]!=nil{return nil,nil,fmt.Errorf("seção inválida ou duplicada")}
   current=&section{values:map[string][]string{}};out[name]=current;order=append(order,name);continue
  }
  if current==nil{return nil,nil,fmt.Errorf("configuração sem seção")}
  k,v,ok:=strings.Cut(l,"=");k=strings.TrimSpace(k)
  if !token.MatchString(k){return nil,nil,fmt.Errorf("diretiva inválida")}
  if !ok{v=""};if _,seen:=current.values[k];!seen{current.keys=append(current.keys,k)}
  current.values[k]=append(current.values[k],strings.TrimSpace(v))
 }
 if len(order)==0||order[0]!="options"{return nil,nil,fmt.Errorf("seção options ausente")}
 return out,order,nil
}
func words(values []string)[]string{var out []string;for _,v:=range values{out=append(out,strings.Fields(v)...)};return out}
func signature(values []string)([]string,bool){
 // Expose only documented tokens, never arbitrary values. Require explicit
 // package signatures and trusted keys before considering a future worker.
 known:=map[string]bool{}
 for _,prefix:=range []string{"","Package","Database"}{for _,kind:=range []string{"Never","Optional","Required","TrustedOnly","TrustAll"}{known[prefix+kind]=true}}
 fields:=words(values);safe:=len(fields)>0;required,trusted:=false,true
 var result []string
 for _,v:=range fields{
  if !known[v]{safe=false;continue};result=append(result,v)
  switch v{case "Required","PackageRequired":required=true;case "Never","Optional","PackageNever","PackageOptional":required=false;case "TrustAll","PackageTrustAll":trusted=false;case "TrustedOnly","PackageTrustedOnly":trusted=true}
 }
 return result,safe&&required&&trusted
}
func inspectConfig(raw string,repos []string)(ConfigReport,error){
 var r ConfigReport;r.Schema=Schema;r.ConfigDigest=hash(raw)
 sections,order,e:=parseConfig(raw);if e!=nil{return r,e}
 if len(order)!=len(repos)+1{return r,fmt.Errorf("ordem dos repositórios divergente")}
 for i,name:=range repos{if name!=order[i+1]{return r,fmt.Errorf("ordem dos repositórios divergente")}}
 global:=sections["options"];r.GlobalDirectives=append([]string(nil),global.keys...)
 // Retain all effective configuration in the digest, but never expose server
 // URLs, file paths, commands or other potentially sensitive values.
 _,ok:=signature(global.values["SigLevel"]);if !ok{r.Blockers=append(r.Blockers,"Política global de assinaturas não reconhecida como obrigatória e confiável.")}
 if v:=global.values["RootDir"];len(v)!=1||v[0]!="/"{r.Blockers=append(r.Blockers,"RootDir não confirmado como raiz padrão.")}
 for _,key:=range []string{"XferCommand","NoExtract","NoUpgrade","IgnorePkg","IgnoreGroup","DisableDownloadTimeout","DisableSandbox","DisableSandboxFilesystem","DisableSandboxSyscalls"}{
  if _,has:=global.values[key];has{r.Blockers=append(r.Blockers,"Diretiva requer suporte explícito do futuro worker: "+key)}
 }
 for _,name:=range repos{
  sec:=sections[name];rp:=RepositoryPolicy{Name:name,ServerCount:len(sec.values["Server"]),CacheServerCount:len(sec.values["CacheServer"])}
  sig:=global.values["SigLevel"];if v,has:=sec.values["SigLevel"];has{sig=append(append([]string(nil),sig...),v...)}
  rp.SignaturePolicy,ok=signature(sig);if !ok{r.Blockers=append(r.Blockers,"Assinaturas de pacotes não homologadas em "+name)}
  for _,v:=range words(sec.values["Usage"]){switch v{case "All","Sync","Search","Install","Upgrade":rp.Usage=append(rp.Usage,v);default:r.Blockers=append(r.Blockers,"Usage não reconhecido em "+name)}}
  for _,k:=range sec.keys{switch k{case "Server","CacheServer","SigLevel","Usage":default:r.Blockers=append(r.Blockers,"Diretiva de repositório não homologada em "+name)}}
  if rp.ServerCount==0{r.Blockers=append(r.Blockers,"Sem servidor configurado em "+name)}
  r.Repositories=append(r.Repositories,rp)
 }
 r.Blockers=append(r.Blockers,"Worker de produção e aplicação integral das opções da libalpm ainda não homologados.")
 return r,nil
}
func(s Service) Config(ctx context.Context)(ConfigReport,error){
 before,e:=s.inventory(ctx);if e!=nil{return ConfigReport{},e}
 raw,e:=s.read(ctx,"pacman-conf");if e!=nil{return ConfigReport{},e}
 r,e:=inspectConfig(raw,before.platform.Repositories);if e!=nil{return ConfigReport{},e}
 after,e:=s.inventory(ctx);if e!=nil{return ConfigReport{},e}
 if before.fingerprint!=after.fingerprint||before.configDigest!=r.ConfigDigest{return ConfigReport{},fmt.Errorf("configuração mudou durante a inspeção")}
 r.Distribution=before.platform.ID;r.Snapshot=before.fingerprint;return r,nil
}
